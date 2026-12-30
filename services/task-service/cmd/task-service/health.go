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
	"regexp"
	"strings"
	"time"
)

var healthIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

var errHealthNotFound = errors.New("health record not found")

type healthRun struct {
	ID              string  `json:"id"`
	Date            string  `json:"date"`
	Distance        float64 `json:"distance"`
	DistanceUnit    string  `json:"distanceUnit"`
	DurationSeconds int     `json:"durationSeconds"`
	Route           string  `json:"route"`
	Notes           string  `json:"notes"`
}

type healthSet struct {
	Reps       int     `json:"reps"`
	Weight     float64 `json:"weight"`
	WeightUnit string  `json:"weightUnit"`
}

type healthExercise struct {
	Name string      `json:"name"`
	Sets []healthSet `json:"sets"`
}

type healthWorkout struct {
	ID        string           `json:"id"`
	Date      string           `json:"date"`
	Notes     string           `json:"notes"`
	Exercises []healthExercise `json:"exercises"`
}

type healthBodyweight struct {
	ID         string  `json:"id"`
	Date       string  `json:"date"`
	Weight     float64 `json:"weight"`
	WeightUnit string  `json:"weightUnit"`
	Notes      string  `json:"notes"`
}

type healthRecord struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Value     float64 `json:"value"`
	Unit      string  `json:"unit"`
	Date      string  `json:"date"`
	Notes     string  `json:"notes"`
	Automatic bool    `json:"automatic"`
}

type healthGoal struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	GoalType    string  `json:"goalType"`
	TargetValue float64 `json:"targetValue"`
	Unit        string  `json:"unit"`
	TargetDate  *string `json:"targetDate"`
	Notes       string  `json:"notes"`
	Completed   bool    `json:"completed"`
}

type healthStore interface {
	listRuns(context.Context) ([]healthRun, error)
	createRun(context.Context, healthRun) (healthRun, error)
	deleteRun(context.Context, string) error
	listWorkouts(context.Context) ([]healthWorkout, error)
	createWorkout(context.Context, healthWorkout) (healthWorkout, error)
	deleteWorkout(context.Context, string) error
	listBodyweight(context.Context) ([]healthBodyweight, error)
	createBodyweight(context.Context, healthBodyweight) (healthBodyweight, error)
	deleteBodyweight(context.Context, string) error
	listHealthRecords(context.Context) ([]healthRecord, error)
	createHealthRecord(context.Context, healthRecord) (healthRecord, error)
	deleteHealthRecord(context.Context, string) error
	listHealthGoals(context.Context) ([]healthGoal, error)
	createHealthGoal(context.Context, healthGoal) (healthGoal, error)
	updateHealthGoal(context.Context, string, healthGoal) (healthGoal, error)
	deleteHealthGoal(context.Context, string) error
}

type postgresHealthStore struct {
	db *sql.DB
}

func healthHandler(store healthStore) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health/runs", func(w http.ResponseWriter, r *http.Request) {
		rows, err := store.listRuns(r.Context())
		respondHealthResult(w, rows, err, "Could not load runs")
	})
	mux.HandleFunc("POST /api/v1/health/runs", func(w http.ResponseWriter, r *http.Request) {
		var run healthRun
		if !decodeHealthJSON(w, r, &run) {
			return
		}
		if err := validateHealthRun(run); err != nil {
			writeHealthError(w, http.StatusBadRequest, err.Error())
			return
		}
		created, err := store.createRun(r.Context(), run)
		respondHealthCreated(w, created, err, "Could not save run")
	})
	mux.HandleFunc("DELETE /api/v1/health/runs/{id}", func(w http.ResponseWriter, r *http.Request) {
		deleteHealthRecord(w, r, store.deleteRun)
	})
	mux.HandleFunc("GET /api/v1/health/workouts", func(w http.ResponseWriter, r *http.Request) {
		rows, err := store.listWorkouts(r.Context())
		respondHealthResult(w, rows, err, "Could not load workouts")
	})
	mux.HandleFunc("POST /api/v1/health/workouts", func(w http.ResponseWriter, r *http.Request) {
		var workout healthWorkout
		if !decodeHealthJSON(w, r, &workout) {
			return
		}
		if err := validateHealthWorkout(workout); err != nil {
			writeHealthError(w, http.StatusBadRequest, err.Error())
			return
		}
		created, err := store.createWorkout(r.Context(), workout)
		respondHealthCreated(w, created, err, "Could not save workout")
	})
	mux.HandleFunc("DELETE /api/v1/health/workouts/{id}", func(w http.ResponseWriter, r *http.Request) {
		deleteHealthRecord(w, r, store.deleteWorkout)
	})
	mux.HandleFunc("GET /api/v1/health/bodyweight", func(w http.ResponseWriter, r *http.Request) {
		rows, err := store.listBodyweight(r.Context())
		respondHealthResult(w, rows, err, "Could not load bodyweight entries")
	})
	mux.HandleFunc("POST /api/v1/health/bodyweight", func(w http.ResponseWriter, r *http.Request) {
		var entry healthBodyweight
		if !decodeHealthJSON(w, r, &entry) {
			return
		}
		if err := validateHealthBodyweight(entry); err != nil {
			writeHealthError(w, http.StatusBadRequest, err.Error())
			return
		}
		created, err := store.createBodyweight(r.Context(), entry)
		respondHealthCreated(w, created, err, "Could not save bodyweight entry")
	})
	mux.HandleFunc("DELETE /api/v1/health/bodyweight/{id}", func(w http.ResponseWriter, r *http.Request) {
		deleteHealthRecord(w, r, store.deleteBodyweight)
	})
	mux.HandleFunc("GET /api/v1/health/prs", func(w http.ResponseWriter, r *http.Request) {
		rows, err := store.listHealthRecords(r.Context())
		respondHealthResult(w, rows, err, "Could not load personal records")
	})
	mux.HandleFunc("POST /api/v1/health/prs", func(w http.ResponseWriter, r *http.Request) {
		var record healthRecord
		if !decodeHealthJSON(w, r, &record) {
			return
		}
		if err := validateHealthRecord(record); err != nil {
			writeHealthError(w, http.StatusBadRequest, err.Error())
			return
		}
		created, err := store.createHealthRecord(r.Context(), record)
		respondHealthCreated(w, created, err, "Could not save personal record")
	})
	mux.HandleFunc("DELETE /api/v1/health/prs/{id}", func(w http.ResponseWriter, r *http.Request) {
		deleteHealthRecord(w, r, store.deleteHealthRecord)
	})
	mux.HandleFunc("GET /api/v1/health/goals", func(w http.ResponseWriter, r *http.Request) {
		rows, err := store.listHealthGoals(r.Context())
		respondHealthResult(w, rows, err, "Could not load goals")
	})
	mux.HandleFunc("POST /api/v1/health/goals", func(w http.ResponseWriter, r *http.Request) {
		var goal healthGoal
		if !decodeHealthJSON(w, r, &goal) {
			return
		}
		if err := validateHealthGoal(goal); err != nil {
			writeHealthError(w, http.StatusBadRequest, err.Error())
			return
		}
		created, err := store.createHealthGoal(r.Context(), goal)
		respondHealthCreated(w, created, err, "Could not save goal")
	})
	mux.HandleFunc("PUT /api/v1/health/goals/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := healthRequestID(w, r)
		if !ok {
			return
		}
		var goal healthGoal
		if !decodeHealthJSON(w, r, &goal) {
			return
		}
		if err := validateHealthGoal(goal); err != nil {
			writeHealthError(w, http.StatusBadRequest, err.Error())
			return
		}
		updated, err := store.updateHealthGoal(r.Context(), id, goal)
		if errors.Is(err, errHealthNotFound) {
			writeHealthError(w, http.StatusNotFound, "Goal not found")
			return
		}
		respondHealthResult(w, updated, err, "Could not update goal")
	})
	mux.HandleFunc("DELETE /api/v1/health/goals/{id}", func(w http.ResponseWriter, r *http.Request) {
		deleteHealthRecord(w, r, store.deleteHealthGoal)
	})
	return mux
}

func validateHealthRun(run healthRun) error {
	if !validHealthDate(run.Date) {
		return errors.New("date must be a valid calendar date")
	}
	if run.Distance <= 0 || run.Distance > 10000 {
		return errors.New("distance must be greater than 0 and no more than 10000")
	}
	if run.DistanceUnit != "km" && run.DistanceUnit != "mi" {
		return errors.New("distance unit must be km or mi")
	}
	if run.DurationSeconds <= 0 || run.DurationSeconds > 7*24*60*60 {
		return errors.New("duration must be greater than 0 and no more than 7 days")
	}
	if len(run.Route) > 200 || len(run.Notes) > 2000 {
		return errors.New("route or notes exceed the allowed length")
	}
	return nil
}

func validateHealthWorkout(workout healthWorkout) error {
	if !validHealthDate(workout.Date) {
		return errors.New("date must be a valid calendar date")
	}
	if len(workout.Notes) > 2000 {
		return errors.New("notes must be no more than 2000 characters")
	}
	if len(workout.Exercises) == 0 || len(workout.Exercises) > 30 {
		return errors.New("a workout must contain between 1 and 30 exercises")
	}
	totalSets := 0
	for _, exercise := range workout.Exercises {
		name := strings.TrimSpace(exercise.Name)
		if len(name) == 0 || len(name) > 100 {
			return errors.New("exercise names must be between 1 and 100 characters")
		}
		if len(exercise.Sets) == 0 {
			return fmt.Errorf("%s must contain at least one set", name)
		}
		totalSets += len(exercise.Sets)
		for _, set := range exercise.Sets {
			if set.Reps < 1 || set.Reps > 1000 || set.Weight < 0 || set.Weight > 10000 {
				return errors.New("sets require 1-1000 reps and a weight from 0 to 10000")
			}
			if set.WeightUnit != "kg" && set.WeightUnit != "lb" {
				return errors.New("weight unit must be kg or lb")
			}
		}
	}
	if totalSets > 100 {
		return errors.New("a workout can contain no more than 100 sets")
	}
	return nil
}

func validateHealthBodyweight(entry healthBodyweight) error {
	if !validHealthDate(entry.Date) {
		return errors.New("date must be a valid calendar date")
	}
	if entry.Weight <= 0 || entry.Weight > 1000 {
		return errors.New("weight must be greater than 0 and no more than 1000")
	}
	if entry.WeightUnit != "kg" && entry.WeightUnit != "lb" {
		return errors.New("weight unit must be kg or lb")
	}
	if len(entry.Notes) > 1000 {
		return errors.New("notes must be no more than 1000 characters")
	}
	return nil
}

func validateHealthRecord(record healthRecord) error {
	if len(strings.TrimSpace(record.Name)) == 0 || len(record.Name) > 100 {
		return errors.New("record name must be between 1 and 100 characters")
	}
	if record.Value <= 0 || record.Value > 100000 {
		return errors.New("record value must be greater than 0 and no more than 100000")
	}
	if !validHealthUnit(record.Unit) {
		return errors.New("unit must be kg, lb, km, mi, or min")
	}
	if !validHealthDate(record.Date) {
		return errors.New("date must be a valid calendar date")
	}
	if len(record.Notes) > 1000 {
		return errors.New("notes must be no more than 1000 characters")
	}
	return nil
}

func validateHealthGoal(goal healthGoal) error {
	if len(strings.TrimSpace(goal.Title)) == 0 || len(goal.Title) > 200 {
		return errors.New("goal title must be between 1 and 200 characters")
	}
	switch goal.GoalType {
	case "run_distance":
		if goal.Unit != "km" && goal.Unit != "mi" {
			return errors.New("run distance goals must use km or mi")
		}
	case "run_duration":
		if goal.Unit != "min" {
			return errors.New("run duration goals must use min")
		}
	case "lift_weight", "bodyweight":
		if goal.Unit != "kg" && goal.Unit != "lb" {
			return errors.New("lifting and bodyweight goals must use kg or lb")
		}
	default:
		return errors.New("goal type must be run_distance, run_duration, lift_weight, or bodyweight")
	}
	if goal.TargetValue <= 0 || goal.TargetValue > 100000 {
		return errors.New("target value must be greater than 0 and no more than 100000")
	}
	if goal.TargetDate != nil && *goal.TargetDate != "" && !validHealthDate(*goal.TargetDate) {
		return errors.New("target date must be a valid calendar date")
	}
	if len(goal.Notes) > 1000 {
		return errors.New("notes must be no more than 1000 characters")
	}
	return nil
}

func validHealthDate(value string) bool {
	parsed, err := time.Parse("2006-01-02", value)
	return err == nil && parsed.Format("2006-01-02") == value
}

func validHealthUnit(unit string) bool {
	switch unit {
	case "kg", "lb", "km", "mi", "min":
		return true
	default:
		return false
	}
}

func decodeHealthJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeHealthError(w, http.StatusBadRequest, "Invalid request body")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeHealthError(w, http.StatusBadRequest, "Request body must contain one JSON object")
		return false
	}
	return true
}

func healthRequestID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.PathValue("id")
	if !healthIDPattern.MatchString(id) {
		writeHealthError(w, http.StatusBadRequest, "Invalid record ID")
		return "", false
	}
	return id, true
}

func deleteHealthRecord(w http.ResponseWriter, r *http.Request, deleteRecord func(context.Context, string) error) {
	id, ok := healthRequestID(w, r)
	if !ok {
		return
	}
	err := deleteRecord(r.Context(), id)
	if errors.Is(err, errHealthNotFound) {
		writeHealthError(w, http.StatusNotFound, "Record not found")
		return
	}
	if err != nil {
		slog.Error("delete health record", "error", err)
		writeHealthError(w, http.StatusInternalServerError, "Could not delete record")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func respondHealthResult(w http.ResponseWriter, result any, err error, message string) {
	if err != nil {
		slog.Error(message, "error", err)
		writeHealthError(w, http.StatusInternalServerError, message)
		return
	}
	writeHealthJSON(w, http.StatusOK, result)
}

func respondHealthCreated(w http.ResponseWriter, result any, err error, message string) {
	if err != nil {
		slog.Error(message, "error", err)
		writeHealthError(w, http.StatusInternalServerError, message)
		return
	}
	writeHealthJSON(w, http.StatusCreated, result)
}

func writeHealthError(w http.ResponseWriter, status int, message string) {
	writeHealthJSON(w, status, map[string]string{"error": message})
}

func writeHealthJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		slog.Error("encode health API response", "error", err)
	}
}

func (s postgresHealthStore) listRuns(ctx context.Context) ([]healthRun, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id::text, to_char(run_date, 'YYYY-MM-DD'), distance, distance_unit,
		       duration_seconds, route, notes
		FROM health_runs ORDER BY run_date DESC, created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("query runs: %w", err)
	}
	defer rows.Close()
	result := make([]healthRun, 0)
	for rows.Next() {
		var run healthRun
		if err := rows.Scan(&run.ID, &run.Date, &run.Distance, &run.DistanceUnit,
			&run.DurationSeconds, &run.Route, &run.Notes); err != nil {
			return nil, fmt.Errorf("scan run: %w", err)
		}
		result = append(result, run)
	}
	return result, rows.Err()
}

func (s postgresHealthStore) createRun(ctx context.Context, run healthRun) (healthRun, error) {
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO health_runs (run_date, distance, distance_unit, duration_seconds, route, notes)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id::text`,
		run.Date, run.Distance, run.DistanceUnit, run.DurationSeconds, strings.TrimSpace(run.Route), strings.TrimSpace(run.Notes),
	).Scan(&run.ID)
	return run, err
}

func (s postgresHealthStore) deleteRun(ctx context.Context, id string) error {
	return deleteHealthRow(ctx, s.db, "health_runs", id)
}

func (s postgresHealthStore) listWorkouts(ctx context.Context) ([]healthWorkout, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id::text, to_char(workout_date, 'YYYY-MM-DD'), notes
		FROM health_workouts ORDER BY workout_date DESC, created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("query workouts: %w", err)
	}
	workouts := make([]healthWorkout, 0)
	workoutIndices := make(map[string]int)
	for rows.Next() {
		var workout healthWorkout
		if err := rows.Scan(&workout.ID, &workout.Date, &workout.Notes); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan workout: %w", err)
		}
		workout.Exercises = make([]healthExercise, 0)
		workoutIndices[workout.ID] = len(workouts)
		workouts = append(workouts, workout)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate workouts: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close workouts: %w", err)
	}
	if len(workouts) == 0 {
		return workouts, nil
	}

	exerciseRows, err := s.db.QueryContext(ctx, `
		SELECT id::text, workout_id::text, exercise_name
		FROM health_workout_exercises ORDER BY exercise_order`)
	if err != nil {
		return nil, fmt.Errorf("query workout exercises: %w", err)
	}
	type exerciseLocation struct {
		workoutIndex  int
		exerciseIndex int
	}
	exerciseIndices := make(map[string]exerciseLocation)
	for exerciseRows.Next() {
		var id, workoutID, name string
		if err := exerciseRows.Scan(&id, &workoutID, &name); err != nil {
			exerciseRows.Close()
			return nil, fmt.Errorf("scan workout exercise: %w", err)
		}
		workoutIndex, ok := workoutIndices[workoutID]
		if !ok {
			continue
		}
		workout := &workouts[workoutIndex]
		workout.Exercises = append(workout.Exercises, healthExercise{Name: name, Sets: make([]healthSet, 0)})
		exerciseIndices[id] = exerciseLocation{workoutIndex: workoutIndex, exerciseIndex: len(workout.Exercises) - 1}
	}
	if err := exerciseRows.Err(); err != nil {
		exerciseRows.Close()
		return nil, fmt.Errorf("iterate workout exercises: %w", err)
	}
	if err := exerciseRows.Close(); err != nil {
		return nil, fmt.Errorf("close workout exercises: %w", err)
	}

	setRows, err := s.db.QueryContext(ctx, `
		SELECT exercise_id::text, reps, weight, weight_unit
		FROM health_workout_sets ORDER BY set_order`)
	if err != nil {
		return nil, fmt.Errorf("query workout sets: %w", err)
	}
	defer setRows.Close()
	for setRows.Next() {
		var exerciseID string
		var set healthSet
		if err := setRows.Scan(&exerciseID, &set.Reps, &set.Weight, &set.WeightUnit); err != nil {
			return nil, fmt.Errorf("scan workout set: %w", err)
		}
		location, ok := exerciseIndices[exerciseID]
		if ok {
			workouts[location.workoutIndex].Exercises[location.exerciseIndex].Sets =
				append(workouts[location.workoutIndex].Exercises[location.exerciseIndex].Sets, set)
		}
	}
	return workouts, setRows.Err()
}

func (s postgresHealthStore) createWorkout(ctx context.Context, workout healthWorkout) (healthWorkout, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return healthWorkout{}, fmt.Errorf("begin workout transaction: %w", err)
	}
	defer tx.Rollback()
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO health_workouts (workout_date, notes) VALUES ($1, $2)
		RETURNING id::text`, workout.Date, strings.TrimSpace(workout.Notes)).Scan(&workout.ID); err != nil {
		return healthWorkout{}, fmt.Errorf("insert workout: %w", err)
	}
	for exerciseIndex, exercise := range workout.Exercises {
		var exerciseID string
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO health_workout_exercises (workout_id, exercise_name, exercise_order)
			VALUES ($1, $2, $3) RETURNING id::text`,
			workout.ID, strings.TrimSpace(exercise.Name), exerciseIndex+1,
		).Scan(&exerciseID); err != nil {
			return healthWorkout{}, fmt.Errorf("insert workout exercise: %w", err)
		}
		for setIndex, set := range exercise.Sets {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO health_workout_sets (exercise_id, set_order, reps, weight, weight_unit)
				VALUES ($1, $2, $3, $4, $5)`,
				exerciseID, setIndex+1, set.Reps, set.Weight, set.WeightUnit,
			); err != nil {
				return healthWorkout{}, fmt.Errorf("insert workout set: %w", err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return healthWorkout{}, fmt.Errorf("commit workout: %w", err)
	}
	workout.Notes = strings.TrimSpace(workout.Notes)
	for i := range workout.Exercises {
		workout.Exercises[i].Name = strings.TrimSpace(workout.Exercises[i].Name)
	}
	return workout, nil
}

func (s postgresHealthStore) deleteWorkout(ctx context.Context, id string) error {
	return deleteHealthRow(ctx, s.db, "health_workouts", id)
}

func (s postgresHealthStore) listBodyweight(ctx context.Context) ([]healthBodyweight, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id::text, to_char(measured_on, 'YYYY-MM-DD'), weight, weight_unit, notes
		FROM health_bodyweight_entries ORDER BY measured_on DESC, created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("query bodyweight entries: %w", err)
	}
	defer rows.Close()
	result := make([]healthBodyweight, 0)
	for rows.Next() {
		var entry healthBodyweight
		if err := rows.Scan(&entry.ID, &entry.Date, &entry.Weight, &entry.WeightUnit, &entry.Notes); err != nil {
			return nil, fmt.Errorf("scan bodyweight entry: %w", err)
		}
		result = append(result, entry)
	}
	return result, rows.Err()
}

func (s postgresHealthStore) createBodyweight(ctx context.Context, entry healthBodyweight) (healthBodyweight, error) {
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO health_bodyweight_entries (measured_on, weight, weight_unit, notes)
		VALUES ($1, $2, $3, $4) RETURNING id::text`,
		entry.Date, entry.Weight, entry.WeightUnit, strings.TrimSpace(entry.Notes),
	).Scan(&entry.ID)
	entry.Notes = strings.TrimSpace(entry.Notes)
	return entry, err
}

func (s postgresHealthStore) deleteBodyweight(ctx context.Context, id string) error {
	return deleteHealthRow(ctx, s.db, "health_bodyweight_entries", id)
}

func (s postgresHealthStore) listHealthRecords(ctx context.Context) ([]healthRecord, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id::text, name, value, unit, to_char(achieved_on, 'YYYY-MM-DD'), notes, FALSE
		FROM health_personal_records
		UNION ALL
		SELECT 'lift:' || LOWER(e.exercise_name), e.exercise_name, e.weight, e.weight_unit,
		       to_char(e.workout_date, 'YYYY-MM-DD'), '', TRUE
		FROM (
			SELECT DISTINCT ON (LOWER(e.exercise_name))
			       e.exercise_name, s.weight, s.weight_unit, w.workout_date
			FROM health_workout_exercises e
			JOIN health_workout_sets s ON s.exercise_id = e.id
			JOIN health_workouts w ON w.id = e.workout_id
			WHERE s.weight > 0
			ORDER BY LOWER(e.exercise_name),
			         s.weight * CASE WHEN s.weight_unit = 'lb' THEN 0.45359237 ELSE 1 END DESC,
			         w.workout_date DESC
		) e
		ORDER BY 5 DESC, 2`)
	if err != nil {
		return nil, fmt.Errorf("query personal records: %w", err)
	}
	defer rows.Close()
	result := make([]healthRecord, 0)
	for rows.Next() {
		var record healthRecord
		if err := rows.Scan(&record.ID, &record.Name, &record.Value, &record.Unit, &record.Date, &record.Notes, &record.Automatic); err != nil {
			return nil, fmt.Errorf("scan personal record: %w", err)
		}
		result = append(result, record)
	}
	return result, rows.Err()
}

func (s postgresHealthStore) createHealthRecord(ctx context.Context, record healthRecord) (healthRecord, error) {
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO health_personal_records (name, value, unit, achieved_on, notes)
		VALUES ($1, $2, $3, $4, $5) RETURNING id::text`,
		strings.TrimSpace(record.Name), record.Value, record.Unit, record.Date, strings.TrimSpace(record.Notes),
	).Scan(&record.ID)
	record.Name = strings.TrimSpace(record.Name)
	record.Notes = strings.TrimSpace(record.Notes)
	return record, err
}

func (s postgresHealthStore) deleteHealthRecord(ctx context.Context, id string) error {
	return deleteHealthRow(ctx, s.db, "health_personal_records", id)
}

func (s postgresHealthStore) listHealthGoals(ctx context.Context) ([]healthGoal, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id::text, title, goal_type, target_value, unit,
		       CASE WHEN target_date IS NULL THEN NULL ELSE to_char(target_date, 'YYYY-MM-DD') END,
		       notes, completed
		FROM health_goals ORDER BY completed, target_date NULLS LAST, created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("query goals: %w", err)
	}
	defer rows.Close()
	result := make([]healthGoal, 0)
	for rows.Next() {
		var goal healthGoal
		var date sql.NullString
		if err := rows.Scan(&goal.ID, &goal.Title, &goal.GoalType, &goal.TargetValue,
			&goal.Unit, &date, &goal.Notes, &goal.Completed); err != nil {
			return nil, fmt.Errorf("scan goal: %w", err)
		}
		if date.Valid {
			goal.TargetDate = &date.String
		}
		result = append(result, goal)
	}
	return result, rows.Err()
}

func (s postgresHealthStore) createHealthGoal(ctx context.Context, goal healthGoal) (healthGoal, error) {
	var targetDate any
	if goal.TargetDate != nil && *goal.TargetDate != "" {
		targetDate = *goal.TargetDate
	} else {
		goal.TargetDate = nil
	}
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO health_goals (title, goal_type, target_value, unit, target_date, notes, completed)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id::text`,
		strings.TrimSpace(goal.Title), goal.GoalType, goal.TargetValue, goal.Unit, targetDate,
		strings.TrimSpace(goal.Notes), goal.Completed,
	).Scan(&goal.ID)
	goal.Title = strings.TrimSpace(goal.Title)
	goal.Notes = strings.TrimSpace(goal.Notes)
	return goal, err
}

func (s postgresHealthStore) updateHealthGoal(ctx context.Context, id string, goal healthGoal) (healthGoal, error) {
	var targetDate any
	if goal.TargetDate != nil && *goal.TargetDate != "" {
		targetDate = *goal.TargetDate
	} else {
		goal.TargetDate = nil
	}
	result, err := s.db.ExecContext(ctx, `
		UPDATE health_goals SET title = $2, goal_type = $3, target_value = $4, unit = $5,
			target_date = $6, notes = $7, completed = $8
		WHERE id = $1`,
		id, strings.TrimSpace(goal.Title), goal.GoalType, goal.TargetValue, goal.Unit,
		targetDate, strings.TrimSpace(goal.Notes), goal.Completed,
	)
	if err != nil {
		return healthGoal{}, fmt.Errorf("update goal: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return healthGoal{}, fmt.Errorf("check updated goal: %w", err)
	}
	if affected == 0 {
		return healthGoal{}, errHealthNotFound
	}
	goal.ID = id
	goal.Title = strings.TrimSpace(goal.Title)
	goal.Notes = strings.TrimSpace(goal.Notes)
	return goal, nil
}

func (s postgresHealthStore) deleteHealthGoal(ctx context.Context, id string) error {
	return deleteHealthRow(ctx, s.db, "health_goals", id)
}

func deleteHealthRow(ctx context.Context, db *sql.DB, table, id string) error {
	switch table {
	case "health_runs", "health_workouts", "health_bodyweight_entries", "health_personal_records", "health_goals":
	default:
		return fmt.Errorf("unsupported health table %q", table)
	}
	result, err := db.ExecContext(ctx, "DELETE FROM "+table+" WHERE id = $1", id)
	if err != nil {
		return fmt.Errorf("delete from %s: %w", table, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check deleted %s: %w", table, err)
	}
	if affected == 0 {
		return errHealthNotFound
	}
	return nil
}
