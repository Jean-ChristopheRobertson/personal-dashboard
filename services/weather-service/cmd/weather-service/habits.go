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
)

var errHabitNotFound = errors.New("habit not found")

type habit struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	Priority       string   `json:"priority"`
	WeeklyGoal     int      `json:"weeklyGoal"`
	CreatedAt      string   `json:"createdAt"`
	UpdatedAt      string   `json:"updatedAt"`
	CompletionDays []string `json:"completionDays"`
}

type habitInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Priority    string `json:"priority"`
	WeeklyGoal  int    `json:"weeklyGoal"`
}

type habitStore interface {
	List(context.Context, time.Time, time.Time) ([]habit, error)
	Create(context.Context, habitInput) (habit, error)
	Update(context.Context, string, habitInput) (habit, error)
	Delete(context.Context, string) error
	SetCompletion(context.Context, string, time.Time, bool) error
}

type postgresHabitStore struct {
	db *sql.DB
}

func (s postgresHabitStore) List(ctx context.Context, from, to time.Time) ([]habit, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id::text, name, description, priority, weekly_goal,
		       created_at, updated_at
		FROM habits
		ORDER BY CASE priority WHEN 'high' THEN 0 WHEN 'medium' THEN 1 ELSE 2 END,
		         created_at, id`)
	if err != nil {
		return nil, fmt.Errorf("query habits: %w", err)
	}
	defer rows.Close()

	habits := make([]habit, 0)
	byID := make(map[string]int)
	for rows.Next() {
		var item habit
		var createdAt, updatedAt time.Time
		if err := rows.Scan(
			&item.ID,
			&item.Name,
			&item.Description,
			&item.Priority,
			&item.WeeklyGoal,
			&createdAt,
			&updatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan habit: %w", err)
		}
		item.CreatedAt = createdAt.UTC().Format(time.RFC3339)
		item.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
		item.CompletionDays = make([]string, 0)
		byID[item.ID] = len(habits)
		habits = append(habits, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate habits: %w", err)
	}

	completions, err := s.db.QueryContext(ctx, `
		SELECT habit_id::text, completed_on
		FROM habit_completions
		WHERE completed_on BETWEEN $1 AND $2
		ORDER BY completed_on`, from, to)
	if err != nil {
		return nil, fmt.Errorf("query habit completions: %w", err)
	}
	defer completions.Close()
	for completions.Next() {
		var id string
		var completedOn time.Time
		if err := completions.Scan(&id, &completedOn); err != nil {
			return nil, fmt.Errorf("scan habit completion: %w", err)
		}
		if index, ok := byID[id]; ok {
			habits[index].CompletionDays = append(habits[index].CompletionDays, completedOn.Format("2006-01-02"))
		}
	}
	if err := completions.Err(); err != nil {
		return nil, fmt.Errorf("iterate habit completions: %w", err)
	}
	return habits, nil
}

func (s postgresHabitStore) Create(ctx context.Context, input habitInput) (habit, error) {
	var item habit
	var createdAt, updatedAt time.Time
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO habits (name, description, priority, weekly_goal)
		VALUES ($1, $2, $3, $4)
		RETURNING id::text, name, description, priority, weekly_goal, created_at, updated_at`,
		input.Name, input.Description, input.Priority, input.WeeklyGoal,
	).Scan(
		&item.ID,
		&item.Name,
		&item.Description,
		&item.Priority,
		&item.WeeklyGoal,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return habit{}, fmt.Errorf("insert habit: %w", err)
	}
	item.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	item.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	item.CompletionDays = make([]string, 0)
	return item, nil
}

func (s postgresHabitStore) Update(ctx context.Context, id string, input habitInput) (habit, error) {
	var item habit
	var createdAt, updatedAt time.Time
	err := s.db.QueryRowContext(ctx, `
		UPDATE habits
		SET name = $2, description = $3, priority = $4, weekly_goal = $5, updated_at = NOW()
		WHERE id = $1::uuid
		RETURNING id::text, name, description, priority, weekly_goal, created_at, updated_at`,
		id, input.Name, input.Description, input.Priority, input.WeeklyGoal,
	).Scan(
		&item.ID,
		&item.Name,
		&item.Description,
		&item.Priority,
		&item.WeeklyGoal,
		&createdAt,
		&updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return habit{}, errHabitNotFound
	}
	if err != nil {
		return habit{}, fmt.Errorf("update habit: %w", err)
	}
	item.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	item.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	item.CompletionDays = make([]string, 0)
	return item, nil
}

func (s postgresHabitStore) Delete(ctx context.Context, id string) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM habits WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("delete habit: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check deleted habit: %w", err)
	}
	if count == 0 {
		return errHabitNotFound
	}
	return nil
}

func (s postgresHabitStore) SetCompletion(ctx context.Context, id string, date time.Time, complete bool) error {
	var result sql.Result
	var err error
	if complete {
		result, err = s.db.ExecContext(ctx, `
			INSERT INTO habit_completions (habit_id, completed_on)
			SELECT id, $2::date FROM habits WHERE id = $1::uuid
			ON CONFLICT (habit_id, completed_on) DO NOTHING`, id, date)
	} else {
		result, err = s.db.ExecContext(ctx, `
			DELETE FROM habit_completions
			WHERE habit_id = $1::uuid AND completed_on = $2::date`, id, date)
	}
	if err != nil {
		return fmt.Errorf("save habit completion: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check saved habit completion: %w", err)
	}
	if count == 0 {
		var exists bool
		if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM habits WHERE id = $1::uuid)`, id).Scan(&exists); err != nil {
			return fmt.Errorf("check habit exists: %w", err)
		}
		if !exists {
			return errHabitNotFound
		}
	}
	return nil
}

func habitHandler(store habitStore) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/habits", func(w http.ResponseWriter, r *http.Request) {
		from, to, ok := parseHabitRange(w, r)
		if !ok {
			return
		}
		habits, err := store.List(r.Context(), from, to)
		if err != nil {
			slog.Error("list habits", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not load habits"})
			return
		}
		writeJSON(w, http.StatusOK, habits)
	})
	mux.HandleFunc("POST /api/v1/habits", func(w http.ResponseWriter, r *http.Request) {
		input, ok := decodeHabitInput(w, r)
		if !ok {
			return
		}
		if message := validateHabitInput(input); message != "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": message})
			return
		}
		created, err := store.Create(r.Context(), normalizeHabitInput(input))
		if err != nil {
			slog.Error("create habit", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not create habit"})
			return
		}
		w.Header().Set("Location", "/api/v1/habits/"+created.ID)
		writeJSON(w, http.StatusCreated, created)
	})
	mux.HandleFunc("PUT /api/v1/habits/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseHabitID(w, r)
		if !ok {
			return
		}
		input, ok := decodeHabitInput(w, r)
		if !ok {
			return
		}
		if message := validateHabitInput(input); message != "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": message})
			return
		}
		updated, err := store.Update(r.Context(), id, normalizeHabitInput(input))
		if errors.Is(err, errHabitNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "habit not found"})
			return
		}
		if err != nil {
			slog.Error("update habit", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not update habit"})
			return
		}
		writeJSON(w, http.StatusOK, updated)
	})
	mux.HandleFunc("DELETE /api/v1/habits/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseHabitID(w, r)
		if !ok {
			return
		}
		if err := store.Delete(r.Context(), id); errors.Is(err, errHabitNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "habit not found"})
		} else if err != nil {
			slog.Error("delete habit", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not delete habit"})
		} else {
			w.WriteHeader(http.StatusNoContent)
		}
	})
	mux.HandleFunc("PUT /api/v1/habits/{id}/completions/{date}", func(w http.ResponseWriter, r *http.Request) {
		setCompletionHandler(store, true)(w, r)
	})
	mux.HandleFunc("DELETE /api/v1/habits/{id}/completions/{date}", func(w http.ResponseWriter, r *http.Request) {
		setCompletionHandler(store, false)(w, r)
	})
	return mux
}

func setCompletionHandler(store habitStore, complete bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseHabitID(w, r)
		if !ok {
			return
		}
		date, err := time.Parse("2006-01-02", r.PathValue("date"))
		if err != nil || date.Format("2006-01-02") != r.PathValue("date") {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "date must use YYYY-MM-DD format"})
			return
		}
		if date.After(time.Now().UTC().AddDate(0, 0, 1).Truncate(24 * time.Hour)) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "future dates cannot be completed"})
			return
		}
		if err := store.SetCompletion(r.Context(), id, date, complete); errors.Is(err, errHabitNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "habit not found"})
			return
		} else if err != nil {
			slog.Error("save habit completion", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not save habit completion"})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func parseHabitRange(w http.ResponseWriter, r *http.Request) (time.Time, time.Time, bool) {
	fromText, toText := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	from, fromErr := time.Parse("2006-01-02", fromText)
	to, toErr := time.Parse("2006-01-02", toText)
	if fromErr != nil || toErr != nil || from.Format("2006-01-02") != fromText || to.Format("2006-01-02") != toText {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "from and to must use YYYY-MM-DD format"})
		return time.Time{}, time.Time{}, false
	}
	if to.Before(from) || to.Sub(from) > 90*24*time.Hour {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "date range must be ordered and no longer than 91 days"})
		return time.Time{}, time.Time{}, false
	}
	return from, to, true
}

func parseHabitID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "habit id must be a UUID"})
		return "", false
	}
	return id, true
}

func decodeHabitInput(w http.ResponseWriter, r *http.Request) (habitInput, bool) {
	var input habitInput
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "request body must contain valid habit JSON"})
		return habitInput{}, false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "request body must contain one JSON object"})
		return habitInput{}, false
	}
	return input, true
}

func validateHabitInput(input habitInput) string {
	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > 100 {
		return "name is required and must be 100 characters or fewer"
	}
	if len([]rune(strings.TrimSpace(input.Description))) > 500 {
		return "description must be 500 characters or fewer"
	}
	if input.Priority != "low" && input.Priority != "medium" && input.Priority != "high" {
		return "priority must be low, medium, or high"
	}
	if input.WeeklyGoal < 1 || input.WeeklyGoal > 7 {
		return "weeklyGoal must be between 1 and 7"
	}
	return ""
}

func normalizeHabitInput(input habitInput) habitInput {
	input.Name = strings.TrimSpace(input.Name)
	input.Description = strings.TrimSpace(input.Description)
	return input
}
