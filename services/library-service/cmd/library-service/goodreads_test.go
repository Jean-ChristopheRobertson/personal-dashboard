package main

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
)

const goodreadsCSV = "\ufeffBook Id,Title,Author,Additional Authors,ISBN,ISBN13,My Rating,Publisher,Number of Pages,Year Published,Original Publication Year,Date Read,Date Added,Bookshelves,Exclusive Shelf,My Review,Private Notes\n" +
	"42,\"A, book\",Author,Coauthor,\"=\"\"0618968636\"\"\",\"=\"\"9780618968633\"\"\",5,Publisher,320,2012,1937,2025/03/04,2024/01/02,\"read, science, favorites\",read,\"Good\nbook\",Private\n" +
	"43,Another,Writer,,,,0,,,,,,2024/01/03,,to-read,,\n" +
	"44,Wrong,Writer,,,,9,,,,,,,,read,,\n"

func TestParseGoodreads(t *testing.T) {
	rows, err := parseGoodreads(strings.NewReader(goodreadsCSV))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0].Title != "A, book" || rows[0].Authors != "Author, Coauthor" || rows[0].Status != "completed" {
		t.Fatalf("unexpected rows: %+v", rows)
	}
	first := rows[0]
	if first.Input.ISBN == nil || *first.Input.ISBN != "9780618968633" || first.Input.Rating == nil || *first.Input.Rating != 5 ||
		first.Input.DateCompleted == nil || *first.Input.DateCompleted != "2025-03-04" || first.DateAdded == nil || *first.DateAdded != "2024-01-02" ||
		first.Input.Review == nil || *first.Input.Review != "Good\nbook" || first.Input.Notes == nil || !strings.Contains(*first.Input.Notes, "Original Publication Year: 1937") ||
		len(first.Input.Tags) != 2 || first.Input.Tags[0] != "science" {
		t.Fatalf("incorrect mapping: %+v", first)
	}
	if rows[1].Input.Rating != nil || rows[1].Status != "want_to_read" || rows[2].Outcome != "error" {
		t.Fatalf("invalid zero rating or error handling: %+v", rows)
	}
	if _, err := parseGoodreads(strings.NewReader("Title,Author\nExample,Writer\n")); err == nil {
		t.Fatal("expected missing header error")
	}
}

func TestGoodreadsDecimalValuesAndNotes(t *testing.T) {
	input := "Book Id,Title,Author,Exclusive Shelf,My Rating,Number of Pages,Year Published,Original Publication Year,Binding,Read Count,Owned Copies,ISBN13\n" +
		"1,Example,Author,read,5.0,226.0,1998.0,1988,Paperback,1,0,9780553380163\n" +
		"2,Invalid,Author,read,4.3,,,,,,,\n" +
		"3,No ISBN,Author,to-read,0.0,,,,,,,\n"
	rows, err := parseGoodreads(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	item := rows[0].Input
	if rows[0].Outcome != "ready" || item.Rating == nil || *item.Rating != 5 || item.PageCount == nil || *item.PageCount != 226 ||
		item.Notes == nil || strings.Count(*item.Notes, "Binding: Paperback") != 1 || !strings.Contains(*item.Notes, "Year Published: 1998") ||
		item.CoverImageURL == nil || *item.CoverImageURL != "https://covers.openlibrary.org/b/isbn/9780553380163-M.jpg?default=false" {
		t.Fatalf("decimal mapping: %+v", rows[0])
	}
	if rows[1].Outcome != "error" || rows[2].Outcome != "ready" || rows[2].Input.Rating != nil || rows[2].Input.CoverImageURL != nil {
		t.Fatalf("fraction or empty ISBN handling: %+v", rows)
	}
}

func TestGoodreadsHalfStarsBCEAndCustomShelf(t *testing.T) {
	input := "Book Id,Title,Author,Exclusive Shelf,My Rating,Original Publication Year\n1,Example,Author,brb,2.5,-1800.0\n"
	unmapped, err := parseGoodreads(strings.NewReader(input))
	if err != nil || unmapped[0].Outcome != "error" || !strings.Contains(unmapped[0].Reason, "Unknown exclusive shelf") {
		t.Fatalf("unmapped shelf: %+v error=%v", unmapped, err)
	}
	rows, err := parseGoodreadsWithShelf(strings.NewReader(input), "BRB", "abandoned")
	if err != nil {
		t.Fatal(err)
	}
	row := rows[0]
	if row.Outcome != "ready" || row.Status != "abandoned" || row.Input.Rating != nil || row.Input.Notes == nil ||
		!strings.Contains(*row.Input.Notes, "Goodreads rating: 2.5/5") || !strings.Contains(*row.Input.Notes, "Original Publication Year: -1800") {
		t.Fatalf("custom shelf or metadata: %+v", row)
	}
}

func TestGoodreadsDuplicateClassification(t *testing.T) {
	rows, err := parseGoodreads(strings.NewReader(goodreadsCSV))
	if err != nil {
		t.Fatal(err)
	}
	keys := goodreadsKeys{ids: map[string]bool{}, isbns: map[string]bool{isbnKey("0-618-96863-6"): true}}
	report := keys.classify(rows)
	if report.Skipped != 1 || report.Imported != 1 || report.Errors != 1 || report.Rows[0].Outcome != "skipped" {
		t.Fatalf("unexpected report: %+v", report)
	}
	rows, err = parseGoodreads(strings.NewReader("Book Id,Title,Author,Exclusive Shelf,ISBN\n1,First,A,read,0618968636\n2,Second,B,read,9780618968633\n"))
	if err != nil {
		t.Fatal(err)
	}
	report = (goodreadsKeys{ids: map[string]bool{}, isbns: map[string]bool{}}).classify(rows)
	if report.Imported != 1 || report.Skipped != 1 {
		t.Fatalf("duplicate within file not detected: %+v", report)
	}
}

func TestGoodreadsImportPostgres(t *testing.T) {
	databaseURL := os.Getenv("LIBRARY_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set LIBRARY_TEST_DATABASE_URL to run PostgreSQL integration test")
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	schema := "goodreads_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := db.ExecContext(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := db.ExecContext(ctx, `DROP SCHEMA `+schema+` CASCADE`); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	}()
	if _, err := db.ExecContext(ctx, `SET search_path TO `+schema); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "db", "migrations", "005_reading_library.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	store := postgresReadingItemStore{db: db}
	rows, err := parseGoodreads(strings.NewReader(goodreadsCSV))
	if err != nil {
		t.Fatal(err)
	}
	preview, err := store.PreviewGoodreads(ctx, rows)
	if err != nil || preview.Imported != 2 || preview.Errors != 1 {
		t.Fatalf("preview = %+v, error = %v", preview, err)
	}
	// A different edition format added after preview must be rechecked at commit.
	if _, err := db.ExecContext(ctx, `INSERT INTO reading_items (item_type,title,authors,isbn) VALUES ('book','Existing','Writer','0-618-96863-6')`); err != nil {
		t.Fatal(err)
	}
	rows, _ = parseGoodreads(strings.NewReader(goodreadsCSV))
	report, err := store.ImportGoodreads(ctx, "export.csv", rows)
	if err != nil || report.Imported != 1 || report.Skipped != 1 || report.Errors != 1 {
		t.Fatalf("import = %+v, error = %v", report, err)
	}
	rows, _ = parseGoodreads(strings.NewReader(goodreadsCSV))
	report, err = store.ImportGoodreads(ctx, "again.csv", rows)
	if err != nil || report.Imported != 0 || report.Skipped != 2 || report.Errors != 1 {
		t.Fatalf("reimport = %+v, error = %v", report, err)
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM reading_items`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("count = %d, error = %v", count, err)
	}
	history, err := store.GoodreadsHistory(ctx)
	if err != nil || len(history) != 2 {
		t.Fatalf("history = %+v, error = %v", history, err)
	}

	rows, _ = parseGoodreads(strings.NewReader(goodreadsCSV))
	rows = rows[:2]
	rows[0].GoodreadsID, rows[0].ISBNs, rows[0].Input.ISBN = "new", nil, nil
	rows[1].GoodreadsID = "another-new"
	rows[1].Title = strings.Repeat("x", 501)
	if _, err := store.ImportGoodreads(ctx, "failure.csv", rows); err == nil {
		t.Fatal("expected transactional failure")
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM reading_items WHERE goodreads_id = 'new'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("partial import persisted: count=%d error=%v", count, err)
	}

	alternative := strings.ReplaceAll(strings.ReplaceAll(goodreadsCSV, "0618968636", "0306406152"), "9780618968633", "9780306406157")
	rows, _ = parseGoodreads(strings.NewReader(alternative))
	rows = rows[:1]
	rows[0].GoodreadsID = "third"
	if _, err := store.ImportGoodreads(ctx, "full.csv", rows); err != nil {
		t.Fatal(err)
	}
	var review, notes, date, created, cover string
	var rating int
	err = db.QueryRowContext(ctx, `SELECT review, notes, date_completed::text, created_at::date::text, rating, cover_image_url FROM reading_items WHERE goodreads_id='third'`).Scan(&review, &notes, &date, &created, &rating, &cover)
	if err != nil || review != "Good\nbook" || !strings.Contains(notes, "Year Published: 2012") || date != "2025-03-04" || created != "2024-01-02" || rating != 5 || cover != "https://covers.openlibrary.org/b/isbn/9780306406157-M.jpg?default=false" {
		t.Fatalf("saved metadata review=%q notes=%q date=%q created=%q rating=%d cover=%q error=%v", review, notes, date, created, rating, cover, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM reading_item_tags it JOIN reading_items i ON i.id=it.reading_item_id WHERE i.goodreads_id='third'`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("bookshelf tags: count=%d error=%v", count, err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/v1/goodreads/import-preview", strings.NewReader("Title,Author\n"))
	response := httptest.NewRecorder()
	goodreadsHandler(store, false)(response, request)
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "missing Goodreads column") {
		t.Fatalf("bad CSV: status=%d body=%s", response.Code, response.Body.String())
	}
}
