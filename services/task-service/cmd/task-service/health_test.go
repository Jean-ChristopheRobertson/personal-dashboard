package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type testHealthStore struct {
	healthStore
	createdRun        healthRun
	createdWorkout    healthWorkout
	createdBodyweight healthBodyweight
	createdRecord     healthRecord
	createdGoal       healthGoal
	updatedGoal       healthGoal
}

func (s *testHealthStore) listRuns(context.Context) ([]healthRun, error) {
	return []healthRun{}, nil
}

func (s *testHealthStore) createRun(_ context.Context, run healthRun) (healthRun, error) {
	run.ID = "1a000000-0000-4000-8000-000000000001"
	s.createdRun = run
	return run, nil
}

func (s *testHealthStore) createWorkout(_ context.Context, workout healthWorkout) (healthWorkout, error) {
	workout.ID = "2a000000-0000-4000-8000-000000000002"
	s.createdWorkout = workout
	return workout, nil
}

func (s *testHealthStore) createBodyweight(_ context.Context, entry healthBodyweight) (healthBodyweight, error) {
	entry.ID = "3a000000-0000-4000-8000-000000000003"
	s.createdBodyweight = entry
	return entry, nil
}

func (s *testHealthStore) createHealthRecord(_ context.Context, record healthRecord) (healthRecord, error) {
	record.ID = "4a000000-0000-4000-8000-000000000004"
	s.createdRecord = record
	return record, nil
}

func (s *testHealthStore) createHealthGoal(_ context.Context, goal healthGoal) (healthGoal, error) {
	goal.ID = "5a000000-0000-4000-8000-000000000005"
	s.createdGoal = goal
	return goal, nil
}

func (s *testHealthStore) updateHealthGoal(_ context.Context, id string, goal healthGoal) (healthGoal, error) {
	goal.ID = id
	s.updatedGoal = goal
	return goal, nil
}

func (s *testHealthStore) listWorkouts(context.Context) ([]healthWorkout, error) {
	return []healthWorkout{}, nil
}

func (s *testHealthStore) listBodyweight(context.Context) ([]healthBodyweight, error) {
	return []healthBodyweight{}, nil
}

func (s *testHealthStore) listHealthRecords(context.Context) ([]healthRecord, error) {
	return []healthRecord{}, nil
}

func (s *testHealthStore) listHealthGoals(context.Context) ([]healthGoal, error) {
	return []healthGoal{}, nil
}

func healthRequest(handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(method, path, strings.NewReader(body)))
	return response
}

func TestHealthRunValidation(t *testing.T) {
	valid := healthRun{
		Date: "2026-06-12", Distance: 5, DistanceUnit: "km", DurationSeconds: 1800,
	}
	tests := []struct {
		name string
		run  healthRun
		want bool
	}{
		{name: "valid metric run", run: valid, want: true},
		{name: "valid imperial run", run: healthRun{Date: valid.Date, Distance: 3.1, DistanceUnit: "mi", DurationSeconds: 1800}, want: true},
		{name: "invalid calendar date", run: healthRun{Date: "2026-02-30", Distance: 5, DistanceUnit: "km", DurationSeconds: 1800}},
		{name: "zero distance", run: healthRun{Date: valid.Date, Distance: 0, DistanceUnit: "km", DurationSeconds: 1800}},
		{name: "unsupported unit", run: healthRun{Date: valid.Date, Distance: 5, DistanceUnit: "m", DurationSeconds: 1800}},
		{name: "zero duration", run: healthRun{Date: valid.Date, Distance: 5, DistanceUnit: "km", DurationSeconds: 0}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateHealthRun(test.run)
			if (err == nil) != test.want {
				t.Fatalf("validateHealthRun() error = %v, wantValid %t", err, test.want)
			}
		})
	}
}

func TestHealthRunHandlerRejectsInvalidAndCreatesValidRuns(t *testing.T) {
	store := &testHealthStore{}
	handler := healthHandler(store)

	invalid := httptest.NewRecorder()
	handler.ServeHTTP(invalid, httptest.NewRequest(http.MethodPost, "/api/v1/health/runs",
		strings.NewReader(`{"date":"2026-06-12","distance":5,"distanceUnit":"meters","durationSeconds":1800}`)))
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid run status = %d, want %d", invalid.Code, http.StatusBadRequest)
	}

	created := httptest.NewRecorder()
	handler.ServeHTTP(created, httptest.NewRequest(http.MethodPost, "/api/v1/health/runs",
		strings.NewReader(`{"date":"2026-06-12","distance":3.1,"distanceUnit":"mi","durationSeconds":1800}`)))
	if created.Code != http.StatusCreated {
		t.Fatalf("valid run status = %d, want %d; body: %s", created.Code, http.StatusCreated, created.Body)
	}
	if store.createdRun.DistanceUnit != "mi" || store.createdRun.Distance != 3.1 {
		t.Fatalf("run saved with unexpected units/value: %+v", store.createdRun)
	}
}

func TestHealthHandlerMountedAtServiceRoute(t *testing.T) {
	handler := newHandlerWithStores(nil, &testHealthStore{})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/health/runs", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("health route status = %d, want %d; body: %s", response.Code, http.StatusOK, response.Body)
	}
}

func TestValidateHealthWorkout(t *testing.T) {
	workout := healthWorkout{
		Date: "2026-06-12",
		Exercises: []healthExercise{{
			Name: "Squat",
			Sets: []healthSet{{Reps: 5, Weight: 100, WeightUnit: "kg"}},
		}},
	}
	if err := validateHealthWorkout(workout); err != nil {
		t.Fatalf("valid workout rejected: %v", err)
	}
	workout.Exercises[0].Sets[0].WeightUnit = "stone"
	if err := validateHealthWorkout(workout); err == nil {
		t.Fatal("invalid weight unit accepted")
	}
}

func TestHealthWorkoutEndpointCreatesSets(t *testing.T) {
	store := &testHealthStore{}
	handler := healthHandler(store)
	response := healthRequest(handler, http.MethodPost, "/api/v1/health/workouts",
		`{"date":"2026-06-12","notes":"Heavy day","exercises":[{"name":"Squat","sets":[{"reps":5,"weight":100,"weightUnit":"kg"},{"reps":5,"weight":225,"weightUnit":"lb"}]}]}`)
	if response.Code != http.StatusCreated {
		t.Fatalf("workout status = %d, want %d; body: %s", response.Code, http.StatusCreated, response.Body)
	}
	if len(store.createdWorkout.Exercises) != 1 || len(store.createdWorkout.Exercises[0].Sets) != 2 {
		t.Fatalf("workout exercises/sets were not preserved: %+v", store.createdWorkout)
	}
	if store.createdWorkout.Exercises[0].Sets[1].WeightUnit != "lb" {
		t.Fatalf("set unit = %q, want lb", store.createdWorkout.Exercises[0].Sets[1].WeightUnit)
	}
}

func TestHealthBodyweightEndpointAcceptsWholeAndDecimalWeights(t *testing.T) {
	store := &testHealthStore{}
	handler := healthHandler(store)
	for _, weight := range []string{"295", "295.25"} {
		response := healthRequest(handler, http.MethodPost, "/api/v1/health/bodyweight",
			`{"date":"2026-06-12","weight":`+weight+`,"weightUnit":"lb","notes":""}`)
		if response.Code != http.StatusCreated {
			t.Fatalf("bodyweight %s status = %d, want %d; body: %s", weight, response.Code, http.StatusCreated, response.Body)
		}
		if store.createdBodyweight.WeightUnit != "lb" {
			t.Fatalf("bodyweight unit = %q, want lb", store.createdBodyweight.WeightUnit)
		}
	}

	invalid := healthRequest(handler, http.MethodPost, "/api/v1/health/bodyweight",
		`{"date":"2026-06-12","weight":295,"weightUnit":"stone"}`)
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid bodyweight status = %d, want %d", invalid.Code, http.StatusBadRequest)
	}
}

func TestHealthPersonalRecordEndpointCreatesRecord(t *testing.T) {
	store := &testHealthStore{}
	response := healthRequest(healthHandler(store), http.MethodPost, "/api/v1/health/prs",
		`{"name":"Deadlift","value":405,"unit":"lb","date":"2026-06-12","notes":"Gym PR"}`)
	if response.Code != http.StatusCreated {
		t.Fatalf("record status = %d, want %d; body: %s", response.Code, http.StatusCreated, response.Body)
	}
	if store.createdRecord.Name != "Deadlift" || store.createdRecord.Value != 405 || store.createdRecord.Unit != "lb" {
		t.Fatalf("record fields not preserved: %+v", store.createdRecord)
	}
}

func TestHealthGoalsEndpointCreatesAndUpdatesGoal(t *testing.T) {
	store := &testHealthStore{}
	handler := healthHandler(store)
	created := healthRequest(handler, http.MethodPost, "/api/v1/health/goals",
		`{"title":"Run a 10K","goalType":"run_distance","targetValue":10,"unit":"km","targetDate":"2026-10-01","notes":"","completed":false}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("goal create status = %d, want %d; body: %s", created.Code, http.StatusCreated, created.Body)
	}
	if store.createdGoal.GoalType != "run_distance" || store.createdGoal.TargetValue != 10 {
		t.Fatalf("goal fields not preserved: %+v", store.createdGoal)
	}

	updated := healthRequest(handler, http.MethodPut, "/api/v1/health/goals/5a000000-0000-4000-8000-000000000005",
		`{"title":"Run a 10K","goalType":"run_distance","targetValue":10,"unit":"km","targetDate":"2026-10-01","notes":"","completed":true}`)
	if updated.Code != http.StatusOK {
		t.Fatalf("goal update status = %d, want %d; body: %s", updated.Code, http.StatusOK, updated.Body)
	}
	if !store.updatedGoal.Completed {
		t.Fatal("goal completion state was not persisted")
	}
}

func TestHealthValidationRejectsInvalidBodyweightRecordAndGoal(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{name: "bodyweight unit", err: validateHealthBodyweight(healthBodyweight{Date: "2026-06-12", Weight: 295, WeightUnit: "stone"})},
		{name: "record date", err: validateHealthRecord(healthRecord{Name: "Deadlift", Value: 405, Unit: "lb", Date: "2026-02-30"})},
		{name: "goal unit", err: validateHealthGoal(healthGoal{Title: "Run", GoalType: "run_distance", TargetValue: 10, Unit: "lb"})},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.err == nil {
				t.Fatal("invalid health data was accepted")
			}
		})
	}
}
