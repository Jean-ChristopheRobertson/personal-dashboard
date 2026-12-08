package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	errTaskNotFound         = errors.New("task not found")
	errTaskNotRecurring     = errors.New("task is not recurring")
	errCategoryNotFound     = errors.New("category not found")
	errTaskCategoryNotFound = errors.New("task category not found")
	errCategoryNameConflict = errors.New("category name already exists")
)

type task struct {
	ID              string  `json:"id"`
	Title           string  `json:"title"`
	Description     string  `json:"description"`
	DueDate         *string `json:"dueDate"`
	Importance      string  `json:"importance"`
	ImportanceColor string  `json:"importanceColor"`
	Recurrence      *string `json:"recurrence"`
	RecurrenceDay   int     `json:"-"`
	CategoryID      *string `json:"categoryId"`
	CategoryName    *string `json:"categoryName"`
	CreatedAt       string  `json:"createdAt"`
	UpdatedAt       string  `json:"updatedAt"`
}

type taskInput struct {
	Title       string  `json:"title"`
	Description string  `json:"description"`
	DueDate     *string `json:"dueDate"`
	Importance  string  `json:"importance"`
	Recurrence  *string `json:"recurrence"`
	CategoryID  *string `json:"categoryId"`
}

type taskCategory struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type categoryInput struct {
	Name string `json:"name"`
}

type taskStore interface {
	ListTasks(context.Context) ([]task, error)
	CreateTask(context.Context, taskInput) (task, error)
	UpdateTask(context.Context, string, taskInput) (task, error)
	CompleteTask(context.Context, string) (task, error)
	DeleteTask(context.Context, string) error
	ListCategories(context.Context) ([]taskCategory, error)
	CreateCategory(context.Context, categoryInput) (taskCategory, error)
	UpdateCategory(context.Context, string, categoryInput) (taskCategory, error)
	DeleteCategory(context.Context, string) error
}

type postgresTaskStore struct {
	db *sql.DB
}

type rowScanner interface {
	Scan(...any) error
}

const taskSelect = `
	SELECT t.id::text, t.title, t.description, t.due_date, t.importance, t.recurrence,
	       t.recurrence_anchor_day,
	       t.category_id::text, c.name, t.created_at, t.updated_at
	FROM tasks t
	LEFT JOIN task_categories c ON c.id = t.category_id`

func (s postgresTaskStore) ListTasks(ctx context.Context) ([]task, error) {
	rows, err := s.db.QueryContext(ctx, taskSelect+`
		ORDER BY t.due_date ASC NULLS LAST,
		         CASE t.importance WHEN 'high' THEN 0 WHEN 'medium' THEN 1 ELSE 2 END,
		         t.created_at DESC, t.id`)
	if err != nil {
		return nil, fmt.Errorf("query tasks: %w", err)
	}
	defer rows.Close()

	items := make([]task, 0)
	for rows.Next() {
		item, err := scanTask(rows)
		if err != nil {
			return nil, fmt.Errorf("scan task: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tasks: %w", err)
	}
	return items, nil
}

func (s postgresTaskStore) CreateTask(ctx context.Context, input taskInput) (task, error) {
	var id string
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO tasks (title, description, due_date, importance, recurrence, recurrence_anchor_day, category_id)
		VALUES ($1, $2, $3::date, $4, $5::text,
		        CASE WHEN $5::text IS NULL THEN NULL ELSE EXTRACT(DAY FROM $3::date)::smallint END,
		        $6::uuid)
		RETURNING id::text`,
		input.Title, input.Description, input.DueDate, input.Importance, input.Recurrence, input.CategoryID,
	).Scan(&id)
	if err != nil {
		return task{}, taskWriteError("insert task", err)
	}
	return s.getTask(ctx, id)
}

func (s postgresTaskStore) UpdateTask(ctx context.Context, id string, input taskInput) (task, error) {
	result, err := s.db.ExecContext(ctx, `
		UPDATE tasks
		SET title = $2, description = $3, due_date = $4::date, importance = $5,
		    recurrence_anchor_day = CASE
		        WHEN $6::text IS NULL THEN NULL
		        WHEN recurrence IS DISTINCT FROM $6::text OR due_date IS DISTINCT FROM $4::date
		            THEN EXTRACT(DAY FROM $4::date)::smallint
		        ELSE recurrence_anchor_day
		    END,
		    recurrence = $6::text, category_id = $7::uuid, updated_at = NOW()
		WHERE id = $1::uuid`,
		id, input.Title, input.Description, input.DueDate, input.Importance, input.Recurrence, input.CategoryID,
	)
	if err != nil {
		return task{}, taskWriteError("update task", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return task{}, fmt.Errorf("check updated task: %w", err)
	}
	if count == 0 {
		return task{}, errTaskNotFound
	}
	return s.getTask(ctx, id)
}

func (s postgresTaskStore) CompleteTask(ctx context.Context, id string) (task, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return task{}, fmt.Errorf("begin task completion: %w", err)
	}
	defer func() {
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			slog.Error("roll back task completion", "error", err)
		}
	}()

	var dueDate sql.NullTime
	var recurrence sql.NullString
	var recurrenceDay sql.NullInt64
	err = tx.QueryRowContext(ctx, `
		SELECT due_date, recurrence, recurrence_anchor_day
		FROM tasks
		WHERE id = $1::uuid
		FOR UPDATE`, id).Scan(&dueDate, &recurrence, &recurrenceDay)
	if errors.Is(err, sql.ErrNoRows) {
		return task{}, errTaskNotFound
	}
	if err != nil {
		return task{}, fmt.Errorf("load recurring task: %w", err)
	}
	if !recurrence.Valid || !dueDate.Valid || !recurrenceDay.Valid {
		return task{}, errTaskNotRecurring
	}
	nextDate, err := nextDueDate(dueDate.Time.Format("2006-01-02"), recurrence.String, int(recurrenceDay.Int64))
	if err != nil {
		return task{}, fmt.Errorf("calculate next task due date: %w", err)
	}
	var updatedID string
	err = tx.QueryRowContext(ctx, `
		UPDATE tasks
		SET due_date = $2::date, updated_at = NOW()
		WHERE id = $1::uuid
		RETURNING id::text`, id, nextDate).Scan(&updatedID)
	if err != nil {
		return task{}, fmt.Errorf("advance recurring task: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return task{}, fmt.Errorf("commit recurring task: %w", err)
	}
	return s.getTask(ctx, updatedID)
}

func (s postgresTaskStore) DeleteTask(ctx context.Context, id string) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM tasks WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("delete task: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check deleted task: %w", err)
	}
	if count == 0 {
		return errTaskNotFound
	}
	return nil
}

func (s postgresTaskStore) getTask(ctx context.Context, id string) (task, error) {
	item, err := scanTask(s.db.QueryRowContext(ctx, taskSelect+` WHERE t.id = $1::uuid`, id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return task{}, errTaskNotFound
		}
		return task{}, fmt.Errorf("get task: %w", err)
	}
	return item, nil
}

func scanTask(row rowScanner) (task, error) {
	var item task
	var dueDate sql.NullTime
	var recurrence, categoryID, categoryName sql.NullString
	var recurrenceDay sql.NullInt64
	var createdAt, updatedAt time.Time
	if err := row.Scan(
		&item.ID,
		&item.Title,
		&item.Description,
		&dueDate,
		&item.Importance,
		&recurrence,
		&recurrenceDay,
		&categoryID,
		&categoryName,
		&createdAt,
		&updatedAt,
	); err != nil {
		return task{}, err
	}
	item.ImportanceColor = importanceColor(item.Importance)
	if recurrence.Valid {
		item.Recurrence = &recurrence.String
	}
	if recurrenceDay.Valid {
		item.RecurrenceDay = int(recurrenceDay.Int64)
	}
	if dueDate.Valid {
		date := dueDate.Time.Format("2006-01-02")
		item.DueDate = &date
	}
	if categoryID.Valid {
		item.CategoryID = &categoryID.String
	}
	if categoryName.Valid {
		item.CategoryName = &categoryName.String
	}
	item.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	item.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return item, nil
}

func (s postgresTaskStore) ListCategories(ctx context.Context) ([]taskCategory, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id::text, name, created_at, updated_at
		FROM task_categories
		ORDER BY lower(name), id`)
	if err != nil {
		return nil, fmt.Errorf("query task categories: %w", err)
	}
	defer rows.Close()

	items := make([]taskCategory, 0)
	for rows.Next() {
		item, err := scanCategory(rows)
		if err != nil {
			return nil, fmt.Errorf("scan task category: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate task categories: %w", err)
	}
	return items, nil
}

func (s postgresTaskStore) CreateCategory(ctx context.Context, input categoryInput) (taskCategory, error) {
	item, err := scanCategory(s.db.QueryRowContext(ctx, `
		INSERT INTO task_categories (name)
		VALUES ($1)
		RETURNING id::text, name, created_at, updated_at`, input.Name))
	if err != nil {
		return taskCategory{}, categoryWriteError("insert task category", err)
	}
	return item, nil
}

func (s postgresTaskStore) UpdateCategory(ctx context.Context, id string, input categoryInput) (taskCategory, error) {
	item, err := scanCategory(s.db.QueryRowContext(ctx, `
		UPDATE task_categories
		SET name = $2, updated_at = NOW()
		WHERE id = $1::uuid
		RETURNING id::text, name, created_at, updated_at`, id, input.Name))
	if errors.Is(err, sql.ErrNoRows) {
		return taskCategory{}, errCategoryNotFound
	}
	if err != nil {
		return taskCategory{}, categoryWriteError("update task category", err)
	}
	return item, nil
}

func (s postgresTaskStore) DeleteCategory(ctx context.Context, id string) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM task_categories WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("delete task category: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check deleted task category: %w", err)
	}
	if count == 0 {
		return errCategoryNotFound
	}
	return nil
}

func scanCategory(row rowScanner) (taskCategory, error) {
	var item taskCategory
	var createdAt, updatedAt time.Time
	if err := row.Scan(&item.ID, &item.Name, &createdAt, &updatedAt); err != nil {
		return taskCategory{}, err
	}
	item.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	item.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return item, nil
}

func taskWriteError(operation string, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return fmt.Errorf("%w: %v", errTaskCategoryNotFound, err)
	}
	return fmt.Errorf("%s: %w", operation, err)
}

func categoryWriteError(operation string, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return fmt.Errorf("%w: %v", errCategoryNameConflict, err)
	}
	return fmt.Errorf("%s: %w", operation, err)
}

func taskHandler(store taskStore) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/tasks", func(w http.ResponseWriter, r *http.Request) {
		items, err := store.ListTasks(r.Context())
		if err != nil {
			slog.Error("list tasks", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not load tasks"})
			return
		}
		writeJSON(w, http.StatusOK, items)
	})
	mux.HandleFunc("POST /api/v1/tasks", func(w http.ResponseWriter, r *http.Request) {
		input, ok := decodeInput[taskInput](w, r)
		if !ok {
			return
		}
		if message := validateTaskInput(input); message != "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": message})
			return
		}
		created, err := store.CreateTask(r.Context(), normalizeTaskInput(input))
		if errors.Is(err, errTaskCategoryNotFound) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "categoryId does not refer to an existing category"})
			return
		}
		if err != nil {
			slog.Error("create task", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not create task"})
			return
		}
		w.Header().Set("Location", "/api/v1/tasks/"+created.ID)
		writeJSON(w, http.StatusCreated, created)
	})
	mux.HandleFunc("PUT /api/v1/tasks/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID(w, r)
		if !ok {
			return
		}
		input, ok := decodeInput[taskInput](w, r)
		if !ok {
			return
		}
		if message := validateTaskInput(input); message != "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": message})
			return
		}
		updated, err := store.UpdateTask(r.Context(), id, normalizeTaskInput(input))
		if errors.Is(err, errTaskNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "task not found"})
			return
		}
		if errors.Is(err, errTaskCategoryNotFound) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "categoryId does not refer to an existing category"})
			return
		}
		if err != nil {
			slog.Error("update task", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not update task"})
			return
		}
		writeJSON(w, http.StatusOK, updated)
	})
	mux.HandleFunc("DELETE /api/v1/tasks/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID(w, r)
		if !ok {
			return
		}
		if err := store.DeleteTask(r.Context(), id); errors.Is(err, errTaskNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "task not found"})
		} else if err != nil {
			slog.Error("delete task", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not delete task"})
		} else {
			w.WriteHeader(http.StatusNoContent)
		}
	})
	mux.HandleFunc("POST /api/v1/tasks/{id}/complete", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID(w, r)
		if !ok {
			return
		}
		updated, err := store.CompleteTask(r.Context(), id)
		if errors.Is(err, errTaskNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "task not found"})
			return
		}
		if errors.Is(err, errTaskNotRecurring) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "task must have a recurrence and due date to complete"})
			return
		}
		if err != nil {
			slog.Error("complete recurring task", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not complete recurring task"})
			return
		}
		writeJSON(w, http.StatusOK, updated)
	})
	mux.HandleFunc("GET /api/v1/task-categories", func(w http.ResponseWriter, r *http.Request) {
		items, err := store.ListCategories(r.Context())
		if err != nil {
			slog.Error("list task categories", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not load task categories"})
			return
		}
		writeJSON(w, http.StatusOK, items)
	})
	mux.HandleFunc("POST /api/v1/task-categories", func(w http.ResponseWriter, r *http.Request) {
		input, ok := decodeInput[categoryInput](w, r)
		if !ok {
			return
		}
		if message := validateCategoryInput(input); message != "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": message})
			return
		}
		created, err := store.CreateCategory(r.Context(), normalizeCategoryInput(input))
		if errors.Is(err, errCategoryNameConflict) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "task category name already exists"})
			return
		}
		if err != nil {
			slog.Error("create task category", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not create task category"})
			return
		}
		w.Header().Set("Location", "/api/v1/task-categories/"+created.ID)
		writeJSON(w, http.StatusCreated, created)
	})
	mux.HandleFunc("PUT /api/v1/task-categories/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID(w, r)
		if !ok {
			return
		}
		input, ok := decodeInput[categoryInput](w, r)
		if !ok {
			return
		}
		if message := validateCategoryInput(input); message != "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": message})
			return
		}
		updated, err := store.UpdateCategory(r.Context(), id, normalizeCategoryInput(input))
		if errors.Is(err, errCategoryNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "task category not found"})
			return
		}
		if errors.Is(err, errCategoryNameConflict) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "task category name already exists"})
			return
		}
		if err != nil {
			slog.Error("update task category", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not update task category"})
			return
		}
		writeJSON(w, http.StatusOK, updated)
	})
	mux.HandleFunc("DELETE /api/v1/task-categories/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID(w, r)
		if !ok {
			return
		}
		if err := store.DeleteCategory(r.Context(), id); errors.Is(err, errCategoryNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "task category not found"})
		} else if err != nil {
			slog.Error("delete task category", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not delete task category"})
		} else {
			w.WriteHeader(http.StatusNoContent)
		}
	})
	return mux
}

func parseID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id must be a UUID"})
		return "", false
	}
	return id, true
}

func decodeInput[T any](w http.ResponseWriter, r *http.Request) (T, bool) {
	var input T
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "request body must contain valid JSON"})
		return input, false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "request body must contain one JSON object"})
		return input, false
	}
	return input, true
}

func validateTaskInput(input taskInput) string {
	title := strings.TrimSpace(input.Title)
	if title == "" || len([]rune(title)) > 200 {
		return "title is required and must be 200 characters or fewer"
	}
	if len([]rune(strings.TrimSpace(input.Description))) > 1000 {
		return "description must be 1000 characters or fewer"
	}
	if input.Importance != "low" && input.Importance != "medium" && input.Importance != "high" {
		return "importance must be low, medium, or high"
	}
	if input.Recurrence != nil &&
		*input.Recurrence != "daily" &&
		*input.Recurrence != "weekly" &&
		*input.Recurrence != "monthly" {
		return "recurrence must be daily, weekly, monthly, or null"
	}
	if input.Recurrence != nil && input.DueDate == nil {
		return "recurring tasks must have a dueDate"
	}
	if input.DueDate != nil {
		date, err := time.Parse("2006-01-02", *input.DueDate)
		if err != nil || date.Format("2006-01-02") != *input.DueDate {
			return "dueDate must use YYYY-MM-DD format"
		}
	}
	if input.CategoryID != nil {
		if _, err := uuid.Parse(*input.CategoryID); err != nil {
			return "categoryId must be a UUID or null"
		}
	}
	return ""
}

func nextDueDate(current, recurrence string, recurrenceDay int) (string, error) {
	date, err := time.Parse("2006-01-02", current)
	if err != nil {
		return "", fmt.Errorf("parse current due date: %w", err)
	}
	switch recurrence {
	case "daily":
		date = date.AddDate(0, 0, 1)
	case "weekly":
		date = date.AddDate(0, 0, 7)
	case "monthly":
		year, month, day := date.Date()
		if recurrenceDay < 1 || recurrenceDay > 31 {
			recurrenceDay = day
		}
		firstOfNextMonth := time.Date(year, month+1, 1, 0, 0, 0, 0, time.UTC)
		lastDayOfNextMonth := firstOfNextMonth.AddDate(0, 1, -1).Day()
		if recurrenceDay > lastDayOfNextMonth {
			recurrenceDay = lastDayOfNextMonth
		}
		date = time.Date(firstOfNextMonth.Year(), firstOfNextMonth.Month(), recurrenceDay, 0, 0, 0, 0, time.UTC)
	default:
		return "", fmt.Errorf("unsupported recurrence %q", recurrence)
	}
	return date.Format("2006-01-02"), nil
}

func validateCategoryInput(input categoryInput) string {
	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > 50 {
		return "name is required and must be 50 characters or fewer"
	}
	return ""
}

func normalizeTaskInput(input taskInput) taskInput {
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)
	return input
}

func normalizeCategoryInput(input categoryInput) categoryInput {
	input.Name = strings.TrimSpace(input.Name)
	return input
}

func importanceColor(importance string) string {
	switch importance {
	case "low":
		return "#22c55e"
	case "medium":
		return "#f59e0b"
	default:
		return "#ef4444"
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		slog.Error("encode response", "error", err)
	}
}
