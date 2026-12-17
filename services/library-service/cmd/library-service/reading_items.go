package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

var (
	errReadingItemNotFound      = errors.New("reading item not found")
	errCategoryNotFound         = errors.New("category not found")
	errTagNotFound              = errors.New("tag not found")
	errCategoryNameConflict     = errors.New("category name already exists")
	errTagNameConflict          = errors.New("tag name already exists")
	errInvalidReadingItemType   = errors.New("invalid reading item type")
	errInvalidReadingItemStatus = errors.New("invalid reading item status")
)

type ReadingItem struct {
	ID               string    `json:"id"`
	ItemType         string    `json:"itemType"`
	Title            string    `json:"title"`
	Authors          string    `json:"authors"`
	Description      string    `json:"description"`
	Publisher        *string   `json:"publisher"`
	PublicationDate  *string   `json:"publicationDate"`
	ISBN             *string   `json:"isbn"`
	DOI              *string   `json:"doi"`
	URL              *string   `json:"url"`
	PageCount        *int      `json:"pageCount"`
	PagesRead        int       `json:"pagesRead"`
	CoverImageURL    *string   `json:"coverImageUrl"`
	Status           string    `json:"status"`
	DateStarted      *string   `json:"dateStarted"`
	DateCompleted    *string   `json:"dateCompleted"`
	Rating           *int      `json:"rating"`
	Review           *string   `json:"review"`
	Notes            *string   `json:"notes"`
	GoodreadsID      *string   `json:"goodreadsId"`
	OpenalexID       *string   `json:"openalexId"`
	Categories       []string  `json:"categories"`
	Tags             []string  `json:"tags"`
	CreatedAt        string    `json:"createdAt"`
	UpdatedAt        string    `json:"updatedAt"`
}

type ReadingItemInput struct {
	ItemType        string    `json:"itemType"`
	Title           string    `json:"title"`
	Authors         string    `json:"authors"`
	Description     string    `json:"description"`
	Publisher       *string   `json:"publisher"`
	PublicationDate *string   `json:"publicationDate"`
	ISBN            *string   `json:"isbn"`
	DOI             *string   `json:"doi"`
	URL             *string   `json:"url"`
	PageCount       *int      `json:"pageCount"`
	PagesRead       int       `json:"pagesRead"`
	CoverImageURL   *string   `json:"coverImageUrl"`
	Status          string    `json:"status"`
	DateStarted     *string   `json:"dateStarted"`
	DateCompleted   *string   `json:"dateCompleted"`
	Rating          *int      `json:"rating"`
	Review          *string   `json:"review"`
	Notes           *string   `json:"notes"`
	Categories      []string  `json:"categories"`
	Tags            []string  `json:"tags"`
}

type ReadingCategory struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	DisplayOrder *int   `json:"displayOrder"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

type CategoryInput struct {
	Name         string `json:"name"`
	DisplayOrder *int   `json:"displayOrder"`
}

type ReadingTag struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
}

type TagInput struct {
	Name string `json:"name"`
}

type ReadingItemStats struct {
	TotalItems      int `json:"totalItems"`
	WantToRead      int `json:"wantToRead"`
	CurrentlyReading int `json:"currentlyReading"`
	Completed       int `json:"completed"`
	Abandoned       int `json:"abandoned"`
	AverageRating   *float64 `json:"averageRating"`
}

type readingItemStore interface {
	ListReadingItems(context.Context) ([]ReadingItem, error)
	CreateReadingItem(context.Context, ReadingItemInput) (ReadingItem, error)
	GetReadingItem(context.Context, string) (ReadingItem, error)
	UpdateReadingItem(context.Context, string, ReadingItemInput) (ReadingItem, error)
	DeleteReadingItem(context.Context, string) error
	GetReadingItemStats(context.Context) (ReadingItemStats, error)

	ListCategories(context.Context) ([]ReadingCategory, error)
	CreateCategory(context.Context, CategoryInput) (ReadingCategory, error)
	UpdateCategory(context.Context, string, CategoryInput) (ReadingCategory, error)
	DeleteCategory(context.Context, string) error

	ListTags(context.Context) ([]ReadingTag, error)
	CreateTag(context.Context, TagInput) (ReadingTag, error)
	DeleteTag(context.Context, string) error
}

type postgresReadingItemStore struct {
	db *sql.DB
}

type rowScanner interface {
	Scan(...any) error
}

const readingItemSelect = `
	SELECT ri.id::text, ri.item_type, ri.title, ri.authors, ri.description,
	       ri.publisher, ri.publication_date, ri.isbn, ri.doi, ri.url,
	       ri.page_count, ri.pages_read, ri.cover_image_url,
	       ri.status, ri.date_started, ri.date_completed,
	       ri.rating, ri.review, ri.notes,
	       ri.goodreads_id, ri.openalex_id,
	       ri.created_at, ri.updated_at
	FROM reading_items ri`

func (s postgresReadingItemStore) ListReadingItems(ctx context.Context) ([]ReadingItem, error) {
	rows, err := s.db.QueryContext(ctx, readingItemSelect+`
		ORDER BY ri.status DESC,
		         ri.date_started DESC NULLS LAST,
		         ri.created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("query reading items: %w", err)
	}
	defer rows.Close()

	items := make([]ReadingItem, 0)
	for rows.Next() {
		item, err := scanReadingItem(rows, s.db, ctx)
		if err != nil {
			return nil, fmt.Errorf("scan reading item: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate reading items: %w", err)
	}
	return items, nil
}

func (s postgresReadingItemStore) CreateReadingItem(ctx context.Context, input ReadingItemInput) (ReadingItem, error) {
	if err := validateReadingItemInput(input); err != nil {
		return ReadingItem{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ReadingItem{}, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			slog.Error("roll back reading item creation", "error", err)
		}
	}()

	var id string
	err = tx.QueryRowContext(ctx, `
		INSERT INTO reading_items (
			item_type, title, authors, description,
			publisher, publication_date, isbn, doi, url,
			page_count, pages_read, cover_image_url,
			status, date_started, date_completed,
			rating, review, notes,
			goodreads_id, openalex_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20)
		RETURNING id::text`,
		input.ItemType, input.Title, input.Authors, input.Description,
		input.Publisher, input.PublicationDate, input.ISBN, input.DOI, input.URL,
		input.PageCount, input.PagesRead, input.CoverImageURL,
		input.Status, input.DateStarted, input.DateCompleted,
		input.Rating, input.Review, input.Notes,
		nil, nil,
	).Scan(&id)
	if err != nil {
		return ReadingItem{}, readingItemWriteError("insert reading item", err)
	}

	if err := addItemCategories(ctx, tx, id, input.Categories); err != nil {
		return ReadingItem{}, fmt.Errorf("add categories: %w", err)
	}
	if err := addItemTags(ctx, tx, id, input.Tags); err != nil {
		return ReadingItem{}, fmt.Errorf("add tags: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return ReadingItem{}, fmt.Errorf("commit reading item creation: %w", err)
	}

	return s.GetReadingItem(ctx, id)
}

func (s postgresReadingItemStore) GetReadingItem(ctx context.Context, id string) (ReadingItem, error) {
	row := s.db.QueryRowContext(ctx, readingItemSelect+` WHERE ri.id = $1::uuid`, id)
	item, err := scanReadingItem(row, s.db, ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ReadingItem{}, errReadingItemNotFound
		}
		return ReadingItem{}, fmt.Errorf("get reading item: %w", err)
	}
	return item, nil
}

func (s postgresReadingItemStore) UpdateReadingItem(ctx context.Context, id string, input ReadingItemInput) (ReadingItem, error) {
	if err := validateReadingItemInput(input); err != nil {
		return ReadingItem{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ReadingItem{}, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			slog.Error("roll back reading item update", "error", err)
		}
	}()

	result, err := tx.ExecContext(ctx, `
		UPDATE reading_items
		SET item_type = $2, title = $3, authors = $4, description = $5,
		    publisher = $6, publication_date = $7, isbn = $8, doi = $9, url = $10,
		    page_count = $11, pages_read = $12, cover_image_url = $13,
		    status = $14, date_started = $15, date_completed = $16,
		    rating = $17, review = $18, notes = $19,
		    updated_at = NOW()
		WHERE id = $1::uuid`,
		id, input.ItemType, input.Title, input.Authors, input.Description,
		input.Publisher, input.PublicationDate, input.ISBN, input.DOI, input.URL,
		input.PageCount, input.PagesRead, input.CoverImageURL,
		input.Status, input.DateStarted, input.DateCompleted,
		input.Rating, input.Review, input.Notes,
	)
	if err != nil {
		return ReadingItem{}, readingItemWriteError("update reading item", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return ReadingItem{}, fmt.Errorf("check updated reading item: %w", err)
	}
	if count == 0 {
		return ReadingItem{}, errReadingItemNotFound
	}

	if err := removeItemCategories(ctx, tx, id); err != nil {
		return ReadingItem{}, fmt.Errorf("remove categories: %w", err)
	}
	if err := addItemCategories(ctx, tx, id, input.Categories); err != nil {
		return ReadingItem{}, fmt.Errorf("add categories: %w", err)
	}

	if err := removeItemTags(ctx, tx, id); err != nil {
		return ReadingItem{}, fmt.Errorf("remove tags: %w", err)
	}
	if err := addItemTags(ctx, tx, id, input.Tags); err != nil {
		return ReadingItem{}, fmt.Errorf("add tags: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return ReadingItem{}, fmt.Errorf("commit reading item update: %w", err)
	}

	return s.GetReadingItem(ctx, id)
}

func (s postgresReadingItemStore) DeleteReadingItem(ctx context.Context, id string) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM reading_items WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("delete reading item: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check deleted reading item: %w", err)
	}
	if count == 0 {
		return errReadingItemNotFound
	}
	return nil
}

func (s postgresReadingItemStore) GetReadingItemStats(ctx context.Context) (ReadingItemStats, error) {
	var stats ReadingItemStats
	var avgRating sql.NullFloat64

	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*),
		       COUNT(*) FILTER (WHERE status = 'want_to_read'),
		       COUNT(*) FILTER (WHERE status = 'currently_reading'),
		       COUNT(*) FILTER (WHERE status = 'completed'),
		       COUNT(*) FILTER (WHERE status = 'abandoned'),
		       AVG(rating) FILTER (WHERE rating IS NOT NULL)
		FROM reading_items`).Scan(
		&stats.TotalItems,
		&stats.WantToRead,
		&stats.CurrentlyReading,
		&stats.Completed,
		&stats.Abandoned,
		&avgRating,
	)
	if err != nil {
		return ReadingItemStats{}, fmt.Errorf("get reading item stats: %w", err)
	}
	if avgRating.Valid {
		stats.AverageRating = &avgRating.Float64
	}
	return stats, nil
}

func (s postgresReadingItemStore) ListCategories(ctx context.Context) ([]ReadingCategory, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id::text, name, display_order, created_at, updated_at
		FROM reading_categories
		ORDER BY COALESCE(display_order, 999), name`)
	if err != nil {
		return nil, fmt.Errorf("query reading categories: %w", err)
	}
	defer rows.Close()

	items := make([]ReadingCategory, 0)
	for rows.Next() {
		item, err := scanCategory(rows)
		if err != nil {
			return nil, fmt.Errorf("scan reading category: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate reading categories: %w", err)
	}
	return items, nil
}

func (s postgresReadingItemStore) CreateCategory(ctx context.Context, input CategoryInput) (ReadingCategory, error) {
	item, err := scanCategory(s.db.QueryRowContext(ctx, `
		INSERT INTO reading_categories (name, display_order)
		VALUES ($1, $2)
		RETURNING id::text, name, display_order, created_at, updated_at`, input.Name, input.DisplayOrder))
	if err != nil {
		return ReadingCategory{}, categoryWriteError("insert reading category", err)
	}
	return item, nil
}

func (s postgresReadingItemStore) UpdateCategory(ctx context.Context, id string, input CategoryInput) (ReadingCategory, error) {
	item, err := scanCategory(s.db.QueryRowContext(ctx, `
		UPDATE reading_categories
		SET name = $2, display_order = $3, updated_at = NOW()
		WHERE id = $1::uuid
		RETURNING id::text, name, display_order, created_at, updated_at`, id, input.Name, input.DisplayOrder))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ReadingCategory{}, errCategoryNotFound
		}
		return ReadingCategory{}, categoryWriteError("update reading category", err)
	}
	return item, nil
}

func (s postgresReadingItemStore) DeleteCategory(ctx context.Context, id string) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM reading_categories WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("delete reading category: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check deleted reading category: %w", err)
	}
	if count == 0 {
		return errCategoryNotFound
	}
	return nil
}

func (s postgresReadingItemStore) ListTags(ctx context.Context) ([]ReadingTag, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id::text, name, created_at
		FROM reading_tags
		ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("query reading tags: %w", err)
	}
	defer rows.Close()

	items := make([]ReadingTag, 0)
	for rows.Next() {
		item, err := scanTag(rows)
		if err != nil {
			return nil, fmt.Errorf("scan reading tag: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate reading tags: %w", err)
	}
	return items, nil
}

func (s postgresReadingItemStore) CreateTag(ctx context.Context, input TagInput) (ReadingTag, error) {
	item, err := scanTag(s.db.QueryRowContext(ctx, `
		INSERT INTO reading_tags (name)
		VALUES ($1)
		RETURNING id::text, name, created_at`, input.Name))
	if err != nil {
		return ReadingTag{}, tagWriteError("insert reading tag", err)
	}
	return item, nil
}

func (s postgresReadingItemStore) DeleteTag(ctx context.Context, id string) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM reading_tags WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("delete reading tag: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check deleted reading tag: %w", err)
	}
	if count == 0 {
		return errTagNotFound
	}
	return nil
}

func scanReadingItem(row rowScanner, db *sql.DB, ctx context.Context) (ReadingItem, error) {
	var item ReadingItem
	var publicationDate, dateStarted, dateCompleted sql.NullTime
	var publisher, isbn, doi, url, review, notes, goodreadsID, openalexID sql.NullString
	var pageCount, rating sql.NullInt64
	var coverImageURL sql.NullString
	var createdAt, updatedAt time.Time

	if err := row.Scan(
		&item.ID, &item.ItemType, &item.Title, &item.Authors, &item.Description,
		&publisher, &publicationDate, &isbn, &doi, &url,
		&pageCount, &item.PagesRead, &coverImageURL,
		&item.Status, &dateStarted, &dateCompleted,
		&rating, &review, &notes,
		&goodreadsID, &openalexID,
		&createdAt, &updatedAt,
	); err != nil {
		return ReadingItem{}, err
	}

	if publisher.Valid {
		item.Publisher = &publisher.String
	}
	if publicationDate.Valid {
		date := publicationDate.Time.Format("2006-01-02")
		item.PublicationDate = &date
	}
	if isbn.Valid {
		item.ISBN = &isbn.String
	}
	if doi.Valid {
		item.DOI = &doi.String
	}
	if url.Valid {
		item.URL = &url.String
	}
	if pageCount.Valid {
		pc := int(pageCount.Int64)
		item.PageCount = &pc
	}
	if coverImageURL.Valid {
		item.CoverImageURL = &coverImageURL.String
	}
	if dateStarted.Valid {
		date := dateStarted.Time.Format("2006-01-02")
		item.DateStarted = &date
	}
	if dateCompleted.Valid {
		date := dateCompleted.Time.Format("2006-01-02")
		item.DateCompleted = &date
	}
	if rating.Valid {
		r := int(rating.Int64)
		item.Rating = &r
	}
	if review.Valid {
		item.Review = &review.String
	}
	if notes.Valid {
		item.Notes = &notes.String
	}
	if goodreadsID.Valid {
		item.GoodreadsID = &goodreadsID.String
	}
	if openalexID.Valid {
		item.OpenalexID = &openalexID.String
	}

	item.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	item.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)

	// Load categories and tags
	categories, err := getItemCategories(ctx, db, item.ID)
	if err != nil {
		return ReadingItem{}, fmt.Errorf("get item categories: %w", err)
	}
	item.Categories = categories

	tags, err := getItemTags(ctx, db, item.ID)
	if err != nil {
		return ReadingItem{}, fmt.Errorf("get item tags: %w", err)
	}
	item.Tags = tags

	return item, nil
}

func scanCategory(row rowScanner) (ReadingCategory, error) {
	var category ReadingCategory
	var displayOrder sql.NullInt64
	var createdAt, updatedAt time.Time

	if err := row.Scan(&category.ID, &category.Name, &displayOrder, &createdAt, &updatedAt); err != nil {
		return ReadingCategory{}, err
	}

	if displayOrder.Valid {
		do := int(displayOrder.Int64)
		category.DisplayOrder = &do
	}

	category.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	category.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return category, nil
}

func scanTag(row rowScanner) (ReadingTag, error) {
	var tag ReadingTag
	var createdAt time.Time

	if err := row.Scan(&tag.ID, &tag.Name, &createdAt); err != nil {
		return ReadingTag{}, err
	}

	tag.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	return tag, nil
}

func getItemCategories(ctx context.Context, db *sql.DB, itemID string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT c.name
		FROM reading_item_categories ric
		JOIN reading_categories c ON ric.category_id = c.id
		WHERE ric.reading_item_id = $1::uuid
		ORDER BY c.name`, itemID)
	if err != nil {
		return nil, fmt.Errorf("query item categories: %w", err)
	}
	defer rows.Close()

	categories := make([]string, 0)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("scan category: %w", err)
		}
		categories = append(categories, name)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate item categories: %w", err)
	}
	return categories, nil
}

func getItemTags(ctx context.Context, db *sql.DB, itemID string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT t.name
		FROM reading_item_tags rit
		JOIN reading_tags t ON rit.tag_id = t.id
		WHERE rit.reading_item_id = $1::uuid
		ORDER BY t.name`, itemID)
	if err != nil {
		return nil, fmt.Errorf("query item tags: %w", err)
	}
	defer rows.Close()

	tags := make([]string, 0)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("scan tag: %w", err)
		}
		tags = append(tags, name)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate item tags: %w", err)
	}
	return tags, nil
}

func addItemCategories(ctx context.Context, tx interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, itemID string, categoryNames []string) error {
	if len(categoryNames) == 0 {
		return nil
	}

	for _, name := range categoryNames {
		var categoryID string
		err := tx.QueryRowContext(ctx, `
			SELECT id::text FROM reading_categories WHERE lower(name) = lower($1)`, name).Scan(&categoryID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("category %q not found", name)
			}
			return fmt.Errorf("query category: %w", err)
		}

		_, err = tx.ExecContext(ctx, `
			INSERT INTO reading_item_categories (reading_item_id, category_id)
			VALUES ($1::uuid, $2::uuid)
			ON CONFLICT DO NOTHING`, itemID, categoryID)
		if err != nil {
			return fmt.Errorf("add category: %w", err)
		}
	}
	return nil
}

func addItemTags(ctx context.Context, tx interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, itemID string, tagNames []string) error {
	if len(tagNames) == 0 {
		return nil
	}

	for _, name := range tagNames {
		var tagID string
		err := tx.QueryRowContext(ctx, `
			SELECT id::text FROM reading_tags WHERE lower(name) = lower($1)`, name).Scan(&tagID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("tag %q not found", name)
			}
			return fmt.Errorf("query tag: %w", err)
		}

		_, err = tx.ExecContext(ctx, `
			INSERT INTO reading_item_tags (reading_item_id, tag_id)
			VALUES ($1::uuid, $2::uuid)
			ON CONFLICT DO NOTHING`, itemID, tagID)
		if err != nil {
			return fmt.Errorf("add tag: %w", err)
		}
	}
	return nil
}

func removeItemCategories(ctx context.Context, tx interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, itemID string) error {
	_, err := tx.ExecContext(ctx, `
		DELETE FROM reading_item_categories WHERE reading_item_id = $1::uuid`, itemID)
	return err
}

func removeItemTags(ctx context.Context, tx interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, itemID string) error {
	_, err := tx.ExecContext(ctx, `
		DELETE FROM reading_item_tags WHERE reading_item_id = $1::uuid`, itemID)
	return err
}

func validateReadingItemInput(input ReadingItemInput) error {
	validTypes := map[string]bool{"book": true, "article": true, "paper": true}
	if !validTypes[input.ItemType] {
		return errInvalidReadingItemType
	}

	validStatuses := map[string]bool{
		"want_to_read": true,
		"currently_reading": true,
		"completed": true,
		"abandoned": true,
	}
	if !validStatuses[input.Status] {
		return errInvalidReadingItemStatus
	}

	if strings.TrimSpace(input.Title) == "" {
		return errors.New("title cannot be empty")
	}
	if strings.TrimSpace(input.Authors) == "" {
		return errors.New("authors cannot be empty")
	}

	return nil
}

func readingItemWriteError(operation string, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		if pgErr.Code == "23505" {
			return errors.New("duplicate reading item")
		}
	}
	return fmt.Errorf("%s: %w", operation, err)
}

func categoryWriteError(operation string, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		if pgErr.Code == "23505" {
			return errCategoryNameConflict
		}
	}
	return fmt.Errorf("%s: %w", operation, err)
}

func tagWriteError(operation string, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		if pgErr.Code == "23505" {
			return errTagNameConflict
		}
	}
	return fmt.Errorf("%s: %w", operation, err)
}
