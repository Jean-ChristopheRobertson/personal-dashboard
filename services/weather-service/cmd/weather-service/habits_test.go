package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const testHabitID = "7f70d6b7-9e0a-46a9-9b43-2292c16d6245"

type memoryHabitStore struct {
	habits      map[string]habit
	completions map[string]map[string]bool
}

func newMemoryHabitStore() *memoryHabitStore {
	return &memoryHabitStore{
		habits:      make(map[string]habit),
		completions: make(map[string]map[string]bool),
	}
}

func (s *memoryHabitStore) List(_ context.Context, from, to time.Time) ([]habit, error) {
	result := make([]habit, 0, len(s.habits))
	for _, item := range s.habits {
		item.CompletionDays = make([]string, 0)
		for date := range s.completions[item.ID] {
			parsed, err := time.Parse("2006-01-02", date)
			if err == nil && !parsed.Before(from) && !parsed.After(to) {
				item.CompletionDays = append(item.CompletionDays, date)
			}
		}
		result = append(result, item)
	}
	return result, nil
}

func (s *memoryHabitStore) Create(_ context.Context, input habitInput) (habit, error) {
	item := habit{
		ID:             testHabitID,
		Name:           input.Name,
		Description:    input.Description,
		Priority:       input.Priority,
		WeeklyGoal:     input.WeeklyGoal,
		CreatedAt:      "2026-01-01T00:00:00Z",
		UpdatedAt:      "2026-01-01T00:00:00Z",
		CompletionDays: make([]string, 0),
	}
	s.habits[item.ID] = item
	s.completions[item.ID] = make(map[string]bool)
	return item, nil
}

func (s *memoryHabitStore) Update(_ context.Context, id string, input habitInput) (habit, error) {
	item, ok := s.habits[id]
	if !ok {
		return habit{}, errHabitNotFound
	}
	item.Name = input.Name
	item.Description = input.Description
	item.Priority = input.Priority
	item.WeeklyGoal = input.WeeklyGoal
	s.habits[id] = item
	return item, nil
}

func (s *memoryHabitStore) Delete(_ context.Context, id string) error {
	if _, ok := s.habits[id]; !ok {
		return errHabitNotFound
	}
	delete(s.habits, id)
	delete(s.completions, id)
	return nil
}

func (s *memoryHabitStore) SetCompletion(_ context.Context, id string, date time.Time, complete bool) error {
	if _, ok := s.habits[id]; !ok {
		return errHabitNotFound
	}
	key := date.Format("2006-01-02")
	if complete {
		s.completions[id][key] = true
	} else {
		delete(s.completions[id], key)
	}
	return nil
}

func TestHabitCRUDAndCompletion(t *testing.T) {
	store := newMemoryHabitStore()
	handler := newHandlerWithHabitStore(store)

	create := httptest.NewRequest(http.MethodPost, "/api/v1/habits", strings.NewReader(
		`{"name":" Morning walk ","description":"Walk outside","priority":"high","weeklyGoal":5}`,
	))
	created := httptest.NewRecorder()
	handler.ServeHTTP(created, create)
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d; body = %s", created.Code, http.StatusCreated, created.Body.String())
	}
	var item habit
	if err := json.Unmarshal(created.Body.Bytes(), &item); err != nil {
		t.Fatalf("decode created habit: %v", err)
	}
	if item.Name != "Morning walk" || item.WeeklyGoal != 5 || item.Priority != "high" {
		t.Fatalf("unexpected created habit: %+v", item)
	}

	update := httptest.NewRequest(http.MethodPut, "/api/v1/habits/"+testHabitID, strings.NewReader(
		`{"name":"Walk","description":"","priority":"medium","weeklyGoal":3}`,
	))
	updated := httptest.NewRecorder()
	handler.ServeHTTP(updated, update)
	if updated.Code != http.StatusOK {
		t.Fatalf("update status = %d, want %d; body = %s", updated.Code, http.StatusOK, updated.Body.String())
	}

	today := time.Now().UTC().Format("2006-01-02")
	complete := httptest.NewRequest(http.MethodPut, "/api/v1/habits/"+testHabitID+"/completions/"+today, nil)
	completed := httptest.NewRecorder()
	handler.ServeHTTP(completed, complete)
	if completed.Code != http.StatusNoContent {
		t.Fatalf("completion status = %d, want %d", completed.Code, http.StatusNoContent)
	}

	list := httptest.NewRequest(http.MethodGet, "/api/v1/habits?from="+today+"&to="+today, nil)
	listed := httptest.NewRecorder()
	handler.ServeHTTP(listed, list)
	if listed.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d; body = %s", listed.Code, http.StatusOK, listed.Body.String())
	}
	var habits []habit
	if err := json.Unmarshal(listed.Body.Bytes(), &habits); err != nil {
		t.Fatalf("decode habits: %v", err)
	}
	if len(habits) != 1 || len(habits[0].CompletionDays) != 1 || habits[0].CompletionDays[0] != today {
		t.Fatalf("unexpected habit completion history: %+v", habits)
	}

	deleteRequest := httptest.NewRequest(http.MethodDelete, "/api/v1/habits/"+testHabitID, nil)
	deleted := httptest.NewRecorder()
	handler.ServeHTTP(deleted, deleteRequest)
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want %d", deleted.Code, http.StatusNoContent)
	}
}

func TestHabitEndpointsRejectInvalidInputs(t *testing.T) {
	handler := newHandlerWithHabitStore(newMemoryHabitStore())
	tests := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{
			name:   "weekly goal outside range",
			method: http.MethodPost,
			path:   "/api/v1/habits",
			body:   `{"name":"Read","priority":"low","weeklyGoal":8}`,
		},
		{
			name:   "invalid date",
			method: http.MethodPut,
			path:   "/api/v1/habits/" + testHabitID + "/completions/2026-02-30",
		},
		{
			name:   "invalid ID",
			method: http.MethodDelete,
			path:   "/api/v1/habits/not-a-uuid",
		},
		{
			name:   "unknown field",
			method: http.MethodPost,
			path:   "/api/v1/habits",
			body:   `{"name":"Read","priority":"low","weeklyGoal":2,"unexpected":true}`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, test.path, strings.NewReader(test.body))
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d; body = %s", recorder.Code, http.StatusBadRequest, recorder.Body.String())
			}
		})
	}
}

func TestHabitCompletionNotFoundAndCanBeRemoved(t *testing.T) {
	store := newMemoryHabitStore()
	_, err := store.Create(context.Background(), habitInput{Name: "Read", Priority: "low", WeeklyGoal: 2})
	if err != nil {
		t.Fatal(err)
	}
	handler := newHandlerWithHabitStore(store)
	date := time.Now().UTC().Format("2006-01-02")

	remove := httptest.NewRequest(http.MethodDelete, "/api/v1/habits/"+testHabitID+"/completions/"+date, nil)
	removed := httptest.NewRecorder()
	handler.ServeHTTP(removed, remove)
	if removed.Code != http.StatusNoContent {
		t.Fatalf("remove status = %d, want %d", removed.Code, http.StatusNoContent)
	}

	missing := httptest.NewRequest(http.MethodPut, "/api/v1/habits/0f760f9d-a40c-41d7-9bc7-4279a2c91c92/completions/"+date, nil)
	notFound := httptest.NewRecorder()
	handler.ServeHTTP(notFound, missing)
	if notFound.Code != http.StatusNotFound {
		t.Fatalf("missing habit status = %d, want %d", notFound.Code, http.StatusNotFound)
	}
}
