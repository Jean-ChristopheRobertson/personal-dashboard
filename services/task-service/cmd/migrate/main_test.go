package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestLoadMigrationsNormalizesLineEndings(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "001_example.sql")
	if err := os.WriteFile(path, []byte("SELECT 1;\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	first, err := loadMigrations(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("SELECT 1;\n"), 0600); err != nil {
		t.Fatal(err)
	}
	second, err := loadMigrations(dir)
	if err != nil {
		t.Fatal(err)
	}
	if first[0].checksum != second[0].checksum {
		t.Fatal("line endings changed the migration checksum")
	}
}

func TestPendingMigrationsDetectsHistoryChanges(t *testing.T) {
	migrations := []migration{{name: "001_first.sql", checksum: "one"}, {name: "002_second.sql", checksum: "two"}}
	tests := []struct {
		name    string
		applied map[string]string
		wantErr string
	}{
		{"changed", map[string]string{"001_first.sql": "changed"}, "checksum mismatch"},
		{"missing from release", map[string]string{"003_old.sql": "old"}, "missing from this release"},
		{"out of order", map[string]string{"002_second.sql": "two"}, "missing earlier migration"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := pendingMigrations(migrations, test.applied)
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("error = %v, want %q", err, test.wantErr)
			}
		})
	}
}

func TestMigrationsPostgres(t *testing.T) {
	databaseURL := os.Getenv("MIGRATION_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set MIGRATION_TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	migrations, err := loadMigrations(filepath.Join("..", "..", "..", "..", "db", "migrations"))
	if err != nil {
		t.Fatal(err)
	}
	lastVersion, err := strconv.Atoi(strings.SplitN(migrations[len(migrations)-1].name, "_", 2)[0])
	if err != nil || lastVersion >= 999 {
		t.Fatal("cannot allocate a test migration version")
	}
	testVersion := fmt.Sprintf("%03d", lastVersion+1)
	t.Run("upgrade existing database to reading library", func(t *testing.T) {
		db := testDatabase(t, databaseURL)
		ctx := context.Background()
		libraryIndex := -1
		for i, item := range migrations {
			if item.name == "005_reading_library.sql" {
				libraryIndex = i
				break
			}
		}
		if libraryIndex < 0 {
			t.Fatal("reading library migration not found")
		}
		if err := migrate(ctx, db, migrations[:libraryIndex]); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO task_categories (name) VALUES ('preserved')`); err != nil {
			t.Fatal(err)
		}
		if err := migrate(ctx, db, migrations[:libraryIndex+1]); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO reading_categories (name) VALUES ('science')`); err != nil {
			t.Fatal(err)
		}
		if err := migrate(ctx, db, migrations); err != nil {
			t.Fatal(err)
		}
		var count int
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM task_categories WHERE name = 'preserved'`).Scan(&count); err != nil || count != 1 {
			t.Fatalf("existing data not preserved: count=%d, error=%v", count, err)
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO reading_items (item_type, title, authors) VALUES ('book', 'Test book', 'Test author')`); err != nil {
			t.Fatalf("cannot create reading item after upgrade: %v", err)
		}
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM reading_categories WHERE lower(name) = 'science'`).Scan(&count); err != nil || count != 1 {
			t.Fatalf("existing reading category not preserved: count=%d, error=%v", count, err)
		}
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM reading_categories`).Scan(&count); err != nil || count != 8 {
			t.Fatalf("default reading categories count=%d, error=%v", count, err)
		}
	})
	for _, legacy := range []bool{false, true} {
		t.Run(map[bool]string{false: "fresh", true: "existing schema"}[legacy], func(t *testing.T) {
			db := testDatabase(t, databaseURL)
			ctx := context.Background()
			if legacy {
				for _, item := range migrations {
					if _, err := db.ExecContext(ctx, item.sql); err != nil {
						t.Fatalf("prepare existing schema using %s: %v", item.name, err)
					}
				}
				if _, err := db.ExecContext(ctx, `INSERT INTO task_categories (name) VALUES ('preserved')`); err != nil {
					t.Fatal(err)
				}
			}

			var wg sync.WaitGroup
			errs := make(chan error, 2)
			for i := 0; i < 2; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					errs <- migrate(ctx, db, migrations)
				}()
			}
			wg.Wait()
			close(errs)
			for err := range errs {
				if err != nil {
					t.Fatal(err)
				}
			}
			var count int
			if err := db.QueryRowContext(ctx, `SELECT count(*) FROM schema_migrations`).Scan(&count); err != nil {
				t.Fatal(err)
			}
			if count != len(migrations) {
				t.Fatalf("recorded migrations = %d, want %d", count, len(migrations))
			}
			if legacy {
				if err := db.QueryRowContext(ctx, `SELECT count(*) FROM task_categories WHERE name = 'preserved'`).Scan(&count); err != nil || count != 1 {
					t.Fatalf("existing data not preserved: count=%d, error=%v", count, err)
				}
			}
			changed := append([]migration(nil), migrations...)
			changed[0].checksum = "modified"
			if err := migrate(ctx, db, changed); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
				t.Fatalf("modified migration error = %v", err)
			}
			broken := append(append([]migration(nil), migrations...), migration{
				name: testVersion + "_broken.sql", checksum: "broken",
				sql: `CREATE TABLE should_roll_back (id integer); SELECT missing_column FROM should_roll_back;`,
			})
			if err := migrate(ctx, db, broken); err == nil {
				t.Fatal("expected invalid migration to fail")
			}
			var exists bool
			if err := db.QueryRowContext(ctx, `SELECT to_regclass('should_roll_back') IS NOT NULL`).Scan(&exists); err != nil || exists {
				t.Fatalf("failed migration was not rolled back: exists=%v, error=%v", exists, err)
			}
			next := append(append([]migration(nil), migrations...), migration{
				name: testVersion + "_extra.sql", checksum: "extra", sql: `CREATE TABLE extra_feature (id integer);`,
			})
			if err := migrate(ctx, db, next); err != nil {
				t.Fatalf("apply new migration: %v", err)
			}
			if err := migrate(ctx, db, next); err != nil {
				t.Fatalf("rerun new migration: %v", err)
			}
			if err := db.QueryRowContext(ctx, `SELECT count(*) FROM schema_migrations`).Scan(&count); err != nil || count != len(next) {
				t.Fatalf("new migration ledger count=%d, error=%v", count, err)
			}
		})
	}
}

func testDatabase(t *testing.T, databaseURL string) *sql.DB {
	t.Helper()
	admin, err := sql.Open("pgx", databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	schema := "migration_test_" + hex.EncodeToString(random[:])
	if _, err := admin.Exec(`CREATE SCHEMA ` + schema); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(`DROP SCHEMA ` + schema + ` CASCADE`); err != nil {
			t.Errorf("remove test schema %s: %v", schema, err)
		}
		if err := admin.Close(); err != nil {
			t.Errorf("close test database: %v", err)
		}
	})
	parsed, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	db, err := sql.Open("pgx", parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close test connections: %v", err)
		}
	})
	return db
}
