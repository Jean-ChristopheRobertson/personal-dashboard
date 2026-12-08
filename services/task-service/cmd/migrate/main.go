package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const migrationLock int64 = 722804506593532780

var migrationName = regexp.MustCompile(`^[0-9]{3}_[a-z0-9_]+\.sql$`)

type migration struct {
	name     string
	sql      string
	checksum string
}

func main() {
	if err := run(); err != nil {
		log.Printf("migration failed: %v", err)
		os.Exit(1)
	}
}

func run() error {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return errors.New("DATABASE_URL must be set")
	}
	dir := os.Getenv("MIGRATIONS_DIR")
	if dir == "" {
		dir = "/migrations"
	}
	migrations, err := loadMigrations(dir)
	if err != nil {
		return err
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return migrate(ctx, db, migrations)
}

func loadMigrations(dir string) ([]migration, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read migrations directory: %w", err)
	}
	var migrations []migration
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		if !migrationName.MatchString(entry.Name()) {
			return nil, fmt.Errorf("invalid migration filename %q", entry.Name())
		}
		content, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("read migration %q: %w", entry.Name(), err)
		}
		content = []byte(strings.ReplaceAll(string(content), "\r\n", "\n"))
		sum := sha256.Sum256(content)
		migrations = append(migrations, migration{name: entry.Name(), sql: string(content), checksum: hex.EncodeToString(sum[:])})
	}
	sort.Slice(migrations, func(i, j int) bool { return migrations[i].name < migrations[j].name })
	if len(migrations) == 0 {
		return nil, errors.New("no migration files found")
	}
	for i := 1; i < len(migrations); i++ {
		if strings.SplitN(migrations[i-1].name, "_", 2)[0] == strings.SplitN(migrations[i].name, "_", 2)[0] {
			return nil, fmt.Errorf("duplicate migration version: %s and %s", migrations[i-1].name, migrations[i].name)
		}
	}
	return migrations, nil
}

func migrate(ctx context.Context, db *sql.DB, migrations []migration) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, migrationLock); err != nil {
		return fmt.Errorf("acquire migration lock: %w", err)
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := conn.ExecContext(unlockCtx, `SELECT pg_advisory_unlock($1)`, migrationLock); err != nil {
			log.Printf("release migration lock: %v", err)
		}
	}()

	if _, err := conn.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			name TEXT PRIMARY KEY,
			checksum TEXT NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`); err != nil {
		return fmt.Errorf("create migration ledger: %w", err)
	}
	rows, err := conn.QueryContext(ctx, `SELECT name, checksum FROM schema_migrations ORDER BY name`)
	if err != nil {
		return fmt.Errorf("read migration ledger: %w", err)
	}
	applied := make(map[string]string)
	for rows.Next() {
		var name, checksum string
		if err := rows.Scan(&name, &checksum); err != nil {
			rows.Close()
			return fmt.Errorf("scan migration ledger: %w", err)
		}
		applied[name] = checksum
	}
	err = rows.Err()
	if closeErr := rows.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("read migration ledger: %w", err)
	}
	pending, err := pendingMigrations(migrations, applied)
	if err != nil {
		return err
	}
	for _, migration := range pending {
		log.Printf("applying migration %s", migration.name)
		if err := applyMigration(ctx, conn, migration); err != nil {
			return err
		}
		log.Printf("applied migration %s", migration.name)
	}
	log.Printf("migration check complete: %d applied, %d already present", len(pending), len(applied))
	return nil
}

func pendingMigrations(migrations []migration, applied map[string]string) ([]migration, error) {
	available := make(map[string]bool, len(migrations))
	pending := make([]migration, 0)
	sawPending := false
	for _, migration := range migrations {
		available[migration.name] = true
		checksum, exists := applied[migration.name]
		if !exists {
			sawPending = true
			pending = append(pending, migration)
		} else if checksum != migration.checksum {
			return nil, fmt.Errorf("checksum mismatch for applied migration %s", migration.name)
		} else if sawPending {
			return nil, fmt.Errorf("migration %s was applied after a missing earlier migration", migration.name)
		}
	}
	for name := range applied {
		if !available[name] {
			return nil, fmt.Errorf("applied migration %s is missing from this release", name)
		}
	}
	return pending, nil
}

func applyMigration(ctx context.Context, conn *sql.Conn, migration migration) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migration %s: %w", migration.name, err)
	}
	defer func() {
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			log.Printf("rollback migration %s: %v", migration.name, err)
		}
	}()
	if _, err := tx.ExecContext(ctx, migration.sql); err != nil {
		return fmt.Errorf("execute migration %s: %w", migration.name, err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (name, checksum) VALUES ($1, $2)`, migration.name, migration.checksum); err != nil {
		return fmt.Errorf("record migration %s: %w", migration.name, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migration %s: %w", migration.name, err)
	}
	return nil
}
