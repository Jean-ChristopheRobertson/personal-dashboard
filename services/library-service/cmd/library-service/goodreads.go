package main

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxGoodreadsBytes = 5 << 20
const maxGoodreadsRows = 10000

type goodreadsRow struct {
	Row         int              `json:"row"`
	Title       string           `json:"title"`
	Authors     string           `json:"authors"`
	Status      string           `json:"status"`
	Outcome     string           `json:"outcome"`
	Reason      string           `json:"reason,omitempty"`
	Input       ReadingItemInput `json:"item"`
	GoodreadsID string           `json:"-"`
	ISBNs       []string         `json:"-"`
	DateAdded   *string          `json:"-"`
}

type goodreadsReport struct {
	Total    int            `json:"total"`
	Imported int            `json:"imported"`
	Skipped  int            `json:"skipped"`
	Errors   int            `json:"errors"`
	Rows     []goodreadsRow `json:"rows"`
}

type goodreadsHistory struct {
	FileName string `json:"fileName"`
	Total    int    `json:"total"`
	Imported int    `json:"imported"`
	Skipped  int    `json:"skipped"`
	Errors   int    `json:"errors"`
	Date     string `json:"date"`
}

type goodreadsStore interface {
	PreviewGoodreads(context.Context, []goodreadsRow) (goodreadsReport, error)
	ImportGoodreads(context.Context, string, []goodreadsRow) (goodreadsReport, error)
	GoodreadsHistory(context.Context) ([]goodreadsHistory, error)
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func goodreadsWholeNumber(value string, max int) (int, error) {
	whole, fraction, hasFraction := strings.Cut(value, ".")
	if whole == "" || strings.Trim(whole, "0123456789") != "" ||
		(hasFraction && (fraction == "" || strings.Trim(fraction, "0") != "")) {
		return 0, errors.New("not a whole number")
	}
	number, err := strconv.ParseUint(whole, 10, 31)
	if err != nil || number > uint64(max) {
		return 0, errors.New("number out of range")
	}
	return int(number), nil
}

// ISBN-10 and its corresponding 978 ISBN-13 identify the same edition.
func isbnKey(value string) string {
	value = strings.ToUpper(strings.NewReplacer("-", "", " ", "", `"`, "", "=", "").Replace(strings.TrimSpace(value)))
	if len(value) == 10 {
		sum := 0
		for i, char := range value {
			digit := int(char - '0')
			if i == 9 && char == 'X' {
				digit = 10
			} else if digit < 0 || digit > 9 {
				return value
			}
			sum += digit * (10 - i)
		}
		if sum%11 == 0 {
			base := "978" + value[:9]
			sum = 0
			for i, char := range base {
				multiplier := 1
				if i%2 == 1 {
					multiplier = 3
				}
				sum += int(char-'0') * multiplier
			}
			return base + strconv.Itoa((10-sum%10)%10)
		}
	}
	return value
}

func parseGoodreads(reader io.Reader) ([]goodreadsRow, error) {
	return parseGoodreadsWithShelf(reader, "", "")
}

func parseGoodreadsWithShelf(reader io.Reader, customShelf, customStatus string) ([]goodreadsRow, error) {
	csvReader := csv.NewReader(reader)
	csvReader.FieldsPerRecord = -1
	header, err := csvReader.Read()
	if err != nil {
		return nil, fmt.Errorf("read CSV header: %w", err)
	}
	columns := make(map[string]int, len(header))
	for i, name := range header {
		name = strings.TrimSpace(strings.TrimPrefix(name, "\ufeff"))
		if _, exists := columns[name]; exists {
			return nil, fmt.Errorf("duplicate CSV column %q", name)
		}
		columns[name] = i
	}
	for _, required := range []string{"Book Id", "Title", "Author", "Exclusive Shelf"} {
		if _, ok := columns[required]; !ok {
			return nil, fmt.Errorf("missing Goodreads column %q", required)
		}
	}
	rows := make([]goodreadsRow, 0)
	for {
		record, err := csvReader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("invalid CSV: %w", err)
		}
		if len(rows) >= maxGoodreadsRows {
			return nil, fmt.Errorf("CSV exceeds %d records", maxGoodreadsRows)
		}
		line, _ := csvReader.FieldPos(0)
		row := goodreadsRow{Row: line}
		if len(record) != len(header) {
			row.Outcome, row.Reason = "error", "Column count does not match the header"
			rows = append(rows, row)
			continue
		}
		value := func(name string) string {
			if index, ok := columns[name]; ok {
				return strings.TrimSpace(record[index])
			}
			return ""
		}
		for _, field := range record {
			if strings.ContainsRune(field, '\x00') {
				row.Outcome, row.Reason = "error", "CSV row contains a null character"
				break
			}
		}
		row.Title, row.Authors = value("Title"), value("Author")
		if additional := value("Additional Authors"); additional != "" {
			row.Authors += ", " + additional
		}
		row.GoodreadsID = value("Book Id")
		shelf := strings.ToLower(value("Exclusive Shelf"))
		switch shelf {
		case "to-read":
			row.Status = "want_to_read"
		case "currently-reading":
			row.Status = "currently_reading"
		case "read":
			row.Status = "completed"
		case "abandoned", "did-not-finish":
			row.Status = "abandoned"
		default:
			if shelf != "" && shelf == strings.ToLower(customShelf) {
				row.Status = customStatus
			} else {
				row.Outcome, row.Reason = "error", "Unknown exclusive shelf: "+shelf
			}
		}
		row.Input = ReadingItemInput{ItemType: "book", Title: row.Title, Authors: row.Authors, Status: row.Status, Publisher: optionalString(value("Publisher"))}
		if row.Outcome == "" && (strings.TrimSpace(value("Author")) == "" || row.Title == "" || utf8.RuneCountInString(row.Title) > 500) {
			row.Outcome, row.Reason = "error", "Title and author are required; title must be at most 500 characters"
		}
		for _, column := range []string{"ISBN13", "ISBN"} {
			isbn := isbnKey(value(column))
			if isbn != "" {
				row.ISBNs = append(row.ISBNs, isbn)
			}
		}
		if len(row.ISBNs) > 0 {
			row.Input.ISBN = &row.ISBNs[0]
			if isbnPattern.MatchString(row.ISBNs[0]) {
				cover := "https://covers.openlibrary.org/b/isbn/" + row.ISBNs[0] + "-M.jpg?default=false"
				row.Input.CoverImageURL = &cover
			}
		}
		var ratingNote string
		for _, field := range []struct {
			name string
			dest **string
		}{{"Date Read", &row.Input.DateCompleted}, {"Date Started", &row.Input.DateStarted}, {"Date Added", &row.DateAdded}} {
			if date := value(field.name); date != "" {
				parsed, dateErr := time.Parse("2006/01/02", date)
				if dateErr != nil {
					row.Outcome, row.Reason = "error", "Invalid "+field.name+": "+date
				} else {
					formatted := parsed.Format("2006-01-02")
					*field.dest = &formatted
				}
			}
		}
		for _, field := range []struct {
			name string
			dest **int
			max  int
		}{{"My Rating", &row.Input.Rating, 5}, {"Number of Pages", &row.Input.PageCount, 2147483647}} {
			if raw := value(field.name); raw != "" {
				number, numberErr := goodreadsWholeNumber(raw, field.max)
				if numberErr != nil {
					whole, fraction, hasFraction := strings.Cut(raw, ".")
					base, baseErr := goodreadsWholeNumber(whole, 4)
					if field.name == "My Rating" && hasFraction && baseErr == nil && strings.TrimRight(fraction, "0") == "5" {
						ratingNote = "Goodreads rating: " + strconv.Itoa(base) + ".5/5"
						if row.Outcome != "error" {
							row.Reason = "Half-star rating retained in notes; rating left unset"
						}
					} else {
						row.Outcome, row.Reason = "error", "Invalid "+field.name+": "+raw
					}
				} else if number > 0 {
					*field.dest = &number
				}
			}
		}
		row.Input.Review = optionalString(value("My Review"))
		notes := value("Private Notes")
		if ratingNote != "" {
			if notes != "" {
				notes += "\n"
			}
			notes += ratingNote
		}
		for _, column := range []string{"Year Published", "Original Publication Year"} {
			if year := value(column); year != "" {
				negative := strings.HasPrefix(year, "-")
				number, yearErr := goodreadsWholeNumber(strings.TrimPrefix(year, "-"), 9999)
				if yearErr != nil {
					row.Outcome, row.Reason = "error", "Invalid "+column+": "+year
				} else {
					if notes != "" {
						notes += "\n"
					}
					if negative {
						number = -number
					}
					notes += column + ": " + strconv.Itoa(number)
				}
			}
		}
		for _, column := range []string{"Binding", "Read Count", "Owned Copies"} {
			if extra := value(column); extra != "" {
				if notes != "" {
					notes += "\n"
				}
				notes += column + ": " + extra
			}
		}
		row.Input.Notes = optionalString(notes)
		if utf8.RuneCountInString(value("My Review")) > 10000 || utf8.RuneCountInString(notes) > 10000 {
			row.Outcome, row.Reason = "error", "Review or notes exceed 10,000 characters"
		}
		tags := map[string]bool{}
		for _, tag := range strings.Split(value("Bookshelves"), ",") {
			tag = strings.TrimSpace(tag)
			key := strings.ToLower(tag)
			if tag == "" || key == "read" || key == "to-read" || key == "currently-reading" || tags[key] {
				continue
			}
			if utf8.RuneCountInString(tag) > 100 {
				row.Outcome, row.Reason = "error", "Bookshelf name exceeds 100 characters"
				continue
			}
			tags[key] = true
			row.Input.Tags = append(row.Input.Tags, tag)
		}
		if row.Outcome == "" {
			row.Outcome = "ready"
		}
		rows = append(rows, row)
	}
	return rows, nil
}

type goodreadsKeys struct {
	ids   map[string]bool
	isbns map[string]bool
}

func (keys goodreadsKeys) classify(rows []goodreadsRow) goodreadsReport {
	report := goodreadsReport{Total: len(rows), Rows: rows}
	for i := range report.Rows {
		row := &report.Rows[i]
		if row.Outcome == "error" {
			report.Errors++
			continue
		}
		duplicate := row.GoodreadsID != "" && keys.ids[row.GoodreadsID]
		for _, isbn := range row.ISBNs {
			duplicate = duplicate || keys.isbns[isbn]
		}
		if duplicate {
			row.Outcome, row.Reason = "skipped", "Matches a Goodreads ID or ISBN already in the Library or this file"
			report.Skipped++
			continue
		}
		row.Outcome = "ready"
		if row.GoodreadsID == "" && len(row.ISBNs) == 0 {
			if row.Reason != "" {
				row.Reason += ". "
			}
			row.Reason += "No Goodreads ID or ISBN; duplicates cannot be detected"
		}
		if row.GoodreadsID != "" {
			keys.ids[row.GoodreadsID] = true
		}
		for _, isbn := range row.ISBNs {
			keys.isbns[isbn] = true
		}
		report.Imported++
	}
	return report
}

type goodreadsQuery interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func loadGoodreadsKeys(ctx context.Context, db goodreadsQuery) (goodreadsKeys, error) {
	keys := goodreadsKeys{ids: map[string]bool{}, isbns: map[string]bool{}}
	rows, err := db.QueryContext(ctx, `SELECT goodreads_id, isbn FROM reading_items WHERE goodreads_id IS NOT NULL OR isbn IS NOT NULL`)
	if err != nil {
		return keys, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, isbn sql.NullString
		if err := rows.Scan(&id, &isbn); err != nil {
			return keys, err
		}
		if id.Valid && id.String != "" {
			keys.ids[id.String] = true
		}
		if isbn.Valid && isbn.String != "" {
			keys.isbns[isbnKey(isbn.String)] = true
		}
	}
	return keys, rows.Err()
}

func (s postgresReadingItemStore) PreviewGoodreads(ctx context.Context, rows []goodreadsRow) (goodreadsReport, error) {
	keys, err := loadGoodreadsKeys(ctx, s.db)
	if err != nil {
		return goodreadsReport{}, err
	}
	return keys.classify(rows), nil
}

func (s postgresReadingItemStore) ImportGoodreads(ctx context.Context, filename string, rows []goodreadsRow) (goodreadsReport, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return goodreadsReport{}, err
	}
	defer func() {
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			slog.Error("roll back Goodreads import", "error", err)
		}
	}()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(1834386802)`); err != nil {
		return goodreadsReport{}, err
	}
	keys, err := loadGoodreadsKeys(ctx, tx)
	if err != nil {
		return goodreadsReport{}, err
	}
	report := keys.classify(rows)
	for i := range report.Rows {
		row := &report.Rows[i]
		if row.Outcome != "ready" {
			continue
		}
		var id string
		err := tx.QueryRowContext(ctx, `
			INSERT INTO reading_items (item_type, title, authors, publisher, isbn, page_count, status,
				date_started, date_completed, rating, review, notes, goodreads_id, created_at, cover_image_url)
			VALUES ('book', $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, COALESCE($13::date::timestamptz, NOW()), $14)
			RETURNING id::text`, row.Title, row.Authors, row.Input.Publisher, row.Input.ISBN, row.Input.PageCount,
			row.Status, row.Input.DateStarted, row.Input.DateCompleted, row.Input.Rating, row.Input.Review,
			row.Input.Notes, optionalString(row.GoodreadsID), row.DateAdded, row.Input.CoverImageURL).Scan(&id)
		if err != nil {
			return goodreadsReport{}, fmt.Errorf("insert CSV row %d: %w", row.Row, err)
		}
		for _, tag := range row.Input.Tags {
			var tagID string
			err := tx.QueryRowContext(ctx, `SELECT id::text FROM reading_tags WHERE lower(name) = lower($1) ORDER BY created_at LIMIT 1`, tag).Scan(&tagID)
			if errors.Is(err, sql.ErrNoRows) {
				err = tx.QueryRowContext(ctx, `INSERT INTO reading_tags (name) VALUES ($1) ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name RETURNING id::text`, tag).Scan(&tagID)
			}
			if err != nil {
				return goodreadsReport{}, fmt.Errorf("create bookshelf tag for CSV row %d: %w", row.Row, err)
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO reading_item_tags (reading_item_id, tag_id) VALUES ($1::uuid, $2::uuid) ON CONFLICT DO NOTHING`, id, tagID); err != nil {
				return goodreadsReport{}, fmt.Errorf("assign bookshelf tag for CSV row %d: %w", row.Row, err)
			}
		}
		row.Outcome = "imported"
	}
	errorRows := make([]goodreadsRow, 0)
	for _, row := range report.Rows {
		if row.Outcome == "error" {
			errorRows = append(errorRows, row)
		}
	}
	details, err := json.Marshal(errorRows)
	if err != nil {
		return goodreadsReport{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO goodreads_imports (file_name, total_records, imported_records, skipped_records, error_records, errors_json) VALUES ($1, $2, $3, $4, $5, $6::jsonb)`,
		filename, report.Total, report.Imported, report.Skipped, report.Errors, string(details))
	if err != nil {
		return goodreadsReport{}, fmt.Errorf("record import history: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return goodreadsReport{}, fmt.Errorf("commit import: %w", err)
	}
	return report, nil
}

func (s postgresReadingItemStore) GoodreadsHistory(ctx context.Context) ([]goodreadsHistory, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT file_name, total_records, imported_records, skipped_records, error_records, imported_at FROM goodreads_imports ORDER BY imported_at DESC LIMIT 20`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	history := make([]goodreadsHistory, 0)
	for rows.Next() {
		var item goodreadsHistory
		var date time.Time
		if err := rows.Scan(&item.FileName, &item.Total, &item.Imported, &item.Skipped, &item.Errors, &date); err != nil {
			return nil, err
		}
		item.Date = date.UTC().Format(time.RFC3339)
		history = append(history, item)
	}
	return history, rows.Err()
}

func goodreadsHandler(store goodreadsStore, commit bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(io.LimitReader(r.Body, maxGoodreadsBytes+1))
		if err != nil {
			http.Error(w, `{"error":"Could not read CSV"}`, http.StatusBadRequest)
			return
		}
		if len(body) > maxGoodreadsBytes {
			http.Error(w, `{"error":"CSV exceeds the 5 MB limit"}`, http.StatusRequestEntityTooLarge)
			return
		}
		if !utf8.Valid(body) {
			http.Error(w, `{"error":"CSV must be UTF-8 encoded"}`, http.StatusBadRequest)
			return
		}
		customShelf := strings.TrimSpace(r.URL.Query().Get("shelf"))
		customStatus := r.URL.Query().Get("shelfStatus")
		if customShelf != "" {
			validStatuses := map[string]bool{"want_to_read": true, "currently_reading": true, "completed": true, "abandoned": true}
			if utf8.RuneCountInString(customShelf) > 100 || !validStatuses[customStatus] {
				http.Error(w, `{"error":"Invalid custom shelf mapping"}`, http.StatusBadRequest)
				return
			}
		} else if customStatus != "" {
			http.Error(w, `{"error":"Enter a custom shelf name"}`, http.StatusBadRequest)
			return
		}
		rows, err := parseGoodreadsWithShelf(strings.NewReader(string(body)), customShelf, customStatus)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		var report goodreadsReport
		if commit {
			filename := strings.TrimSpace(r.URL.Query().Get("filename"))
			filename = strings.ReplaceAll(filename, `\`, "/")
			if index := strings.LastIndex(filename, "/"); index >= 0 {
				filename = filename[index+1:]
			}
			if filename == "" || utf8.RuneCountInString(filename) > 255 {
				http.Error(w, `{"error":"A filename of at most 255 characters is required"}`, http.StatusBadRequest)
				return
			}
			report, err = store.ImportGoodreads(r.Context(), filename, rows)
		} else {
			report, err = store.PreviewGoodreads(r.Context(), rows)
		}
		if err != nil {
			slog.Error("Goodreads import", "error", err)
			http.Error(w, `{"error":"Could not complete the request. Check import history before retrying."}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(report)
	}
}
