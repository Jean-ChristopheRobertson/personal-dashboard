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

const (
	testTaskID     = "b83d07d5-f323-43c0-9abe-116438b22fe9"
	testCategoryID = "7e8d53a4-f497-45dc-87f2-7f571658ef0a"
)

type memoryTaskStore struct {
	tasks      map[string]task
	categories map[string]taskCategory
}

func newMemoryTaskStore() *memoryTaskStore {
	return &memoryTaskStore{
		tasks:      make(map[string]task),
		categories: make(map[string]taskCategory),
	}
}

func (s *memoryTaskStore) ListTasks(context.Context) ([]task, error) {
	items := make([]task, 0, len(s.tasks))
	for _, item := range s.tasks {
		items = append(items, item)
	}
	return items, nil
}

func (s *memoryTaskStore) CreateTask(_ context.Context, input taskInput) (task, error) {
	if input.CategoryID != nil {
		if _, ok := s.categories[*input.CategoryID]; !ok {
			return task{}, errTaskCategoryNotFound
		}
	}
	item := task{
		ID:          testTaskID,
		Title:       input.Title,
		Description: input.Description,
		DueDate:     input.DueDate,
		Importance:  input.Importance,
		Recurrence:  input.Recurrence,
		CategoryID:  input.CategoryID,
		CreatedAt:   "2026-01-01T00:00:00Z",
		UpdatedAt:   "2026-01-01T00:00:00Z",
	}
	item.ImportanceColor = importanceColor(item.Importance)
	if item.Recurrence != nil && item.DueDate != nil {
		dueDate, _ := time.Parse("2006-01-02", *item.DueDate)
		item.RecurrenceDay = dueDate.Day()
	}
	if item.CategoryID != nil {
		category := s.categories[*item.CategoryID]
		item.CategoryName = &category.Name
	}
	s.tasks[item.ID] = item
	return item, nil
}

func (s *memoryTaskStore) UpdateTask(_ context.Context, id string, input taskInput) (task, error) {
	item, ok := s.tasks[id]
	if !ok {
		return task{}, errTaskNotFound
	}
	if input.CategoryID != nil {
		if _, ok := s.categories[*input.CategoryID]; !ok {
			return task{}, errTaskCategoryNotFound
		}
	}
	resetRecurrenceDay := input.Recurrence != nil &&
		(item.Recurrence == nil || *item.Recurrence != *input.Recurrence ||
			item.DueDate == nil || input.DueDate == nil || *item.DueDate != *input.DueDate)
	item.Title = input.Title
	item.Description = input.Description
	item.DueDate = input.DueDate
	item.Importance = input.Importance
	item.ImportanceColor = importanceColor(item.Importance)
	item.Recurrence = input.Recurrence
	if input.Recurrence == nil {
		item.RecurrenceDay = 0
	} else if resetRecurrenceDay {
		dueDate, _ := time.Parse("2006-01-02", *input.DueDate)
		item.RecurrenceDay = dueDate.Day()
	}
	item.CategoryID = input.CategoryID
	item.CategoryName = nil
	if item.CategoryID != nil {
		category := s.categories[*item.CategoryID]
		item.CategoryName = &category.Name
	}
	s.tasks[id] = item
	return item, nil
}

func (s *memoryTaskStore) CompleteTask(_ context.Context, id string) (task, error) {
	item, ok := s.tasks[id]
	if !ok {
		return task{}, errTaskNotFound
	}
	if item.Recurrence == nil || item.DueDate == nil {
		return task{}, errTaskNotRecurring
	}
	nextDate, err := nextDueDate(*item.DueDate, *item.Recurrence, item.RecurrenceDay)
	if err != nil {
		return task{}, err
	}
	item.DueDate = &nextDate
	s.tasks[id] = item
	return item, nil
}

func (s *memoryTaskStore) DeleteTask(_ context.Context, id string) error {
	if _, ok := s.tasks[id]; !ok {
		return errTaskNotFound
	}
	delete(s.tasks, id)
	return nil
}

func (s *memoryTaskStore) ListCategories(context.Context) ([]taskCategory, error) {
	items := make([]taskCategory, 0, len(s.categories))
	for _, item := range s.categories {
		items = append(items, item)
	}
	return items, nil
}

func (s *memoryTaskStore) CreateCategory(_ context.Context, input categoryInput) (taskCategory, error) {
	item := taskCategory{
		ID:        testCategoryID,
		Name:      input.Name,
		CreatedAt: "2026-01-01T00:00:00Z",
		UpdatedAt: "2026-01-01T00:00:00Z",
	}
	s.categories[item.ID] = item
	return item, nil
}

func (s *memoryTaskStore) UpdateCategory(_ context.Context, id string, input categoryInput) (taskCategory, error) {
	item, ok := s.categories[id]
	if !ok {
		return taskCategory{}, errCategoryNotFound
	}
	item.Name = input.Name
	s.categories[id] = item
	return item, nil
}

func (s *memoryTaskStore) DeleteCategory(_ context.Context, id string) error {
	if _, ok := s.categories[id]; !ok {
		return errCategoryNotFound
	}
	delete(s.categories, id)
	for id, item := range s.tasks {
		if item.CategoryID != nil && *item.CategoryID == testCategoryID {
			item.CategoryID = nil
			item.CategoryName = nil
			s.tasks[id] = item
		}
	}
	return nil
}

func TestTaskAndCategoryCRUD(t *testing.T) {
	store := newMemoryTaskStore()
	handler := newHandlerWithTaskStore(store)

	categoryCreated := performJSONRequest(handler, http.MethodPost, "/api/v1/task-categories", `{"name":" Projects "}`)
	if categoryCreated.Code != http.StatusCreated {
		t.Fatalf("create category status = %d, want %d; body = %s", categoryCreated.Code, http.StatusCreated, categoryCreated.Body.String())
	}
	var category taskCategory
	if err := json.Unmarshal(categoryCreated.Body.Bytes(), &category); err != nil {
		t.Fatalf("decode created category: %v", err)
	}
	if category.Name != "Projects" {
		t.Fatalf("category name = %q, want normalized name", category.Name)
	}

	taskCreated := performJSONRequest(handler, http.MethodPost, "/api/v1/tasks",
		`{"title":" Ship feature ","description":"Release it","dueDate":"2026-12-31","importance":"high","recurrence":"weekly","categoryId":"`+testCategoryID+`"}`)
	if taskCreated.Code != http.StatusCreated {
		t.Fatalf("create task status = %d, want %d; body = %s", taskCreated.Code, http.StatusCreated, taskCreated.Body.String())
	}
	var item task
	if err := json.Unmarshal(taskCreated.Body.Bytes(), &item); err != nil {
		t.Fatalf("decode created task: %v", err)
	}
	if item.Title != "Ship feature" || item.DueDate == nil || *item.DueDate != "2026-12-31" ||
		item.Importance != "high" || item.ImportanceColor != "#ef4444" ||
		item.Recurrence == nil || *item.Recurrence != "weekly" ||
		item.CategoryName == nil || *item.CategoryName != "Projects" {
		t.Fatalf("unexpected created task: %+v", item)
	}

	completed := performJSONRequest(handler, http.MethodPost, "/api/v1/tasks/"+testTaskID+"/complete", "")
	if completed.Code != http.StatusOK {
		t.Fatalf("complete recurring task status = %d, want %d; body = %s", completed.Code, http.StatusOK, completed.Body.String())
	}
	if err := json.Unmarshal(completed.Body.Bytes(), &item); err != nil {
		t.Fatalf("decode completed recurring task: %v", err)
	}
	if item.DueDate == nil || *item.DueDate != "2027-01-07" || item.Recurrence == nil || *item.Recurrence != "weekly" {
		t.Fatalf("completion should advance the due date and keep the recurrence: %+v", item)
	}

	categoryUpdated := performJSONRequest(handler, http.MethodPut, "/api/v1/task-categories/"+testCategoryID, `{"name":"Work"}`)
	if categoryUpdated.Code != http.StatusOK {
		t.Fatalf("update category status = %d, want %d; body = %s", categoryUpdated.Code, http.StatusOK, categoryUpdated.Body.String())
	}
	taskUpdated := performJSONRequest(handler, http.MethodPut, "/api/v1/tasks/"+testTaskID,
		`{"title":"Ship feature","description":"","dueDate":null,"importance":"low","recurrence":null,"categoryId":"`+testCategoryID+`"}`)
	if taskUpdated.Code != http.StatusOK {
		t.Fatalf("update task status = %d, want %d; body = %s", taskUpdated.Code, http.StatusOK, taskUpdated.Body.String())
	}
	if err := json.Unmarshal(taskUpdated.Body.Bytes(), &item); err != nil {
		t.Fatalf("decode updated task: %v", err)
	}
	if item.DueDate != nil || item.ImportanceColor != "#22c55e" || item.CategoryName == nil || *item.CategoryName != "Work" {
		t.Fatalf("updated task should clear its due date and reflect updated importance/category: %+v", item)
	}
	notRecurring := performJSONRequest(handler, http.MethodPost, "/api/v1/tasks/"+testTaskID+"/complete", "")
	if notRecurring.Code != http.StatusBadRequest {
		t.Fatalf("complete non-recurring task status = %d, want %d", notRecurring.Code, http.StatusBadRequest)
	}

	categoryDeleted := httptest.NewRecorder()
	handler.ServeHTTP(categoryDeleted, httptest.NewRequest(http.MethodDelete, "/api/v1/task-categories/"+testCategoryID, nil))
	if categoryDeleted.Code != http.StatusNoContent {
		t.Fatalf("delete category status = %d, want %d", categoryDeleted.Code, http.StatusNoContent)
	}
	listed := httptest.NewRecorder()
	handler.ServeHTTP(listed, httptest.NewRequest(http.MethodGet, "/api/v1/tasks", nil))
	if listed.Code != http.StatusOK {
		t.Fatalf("list tasks status = %d, want %d; body = %s", listed.Code, http.StatusOK, listed.Body.String())
	}
	var tasks []task
	if err := json.Unmarshal(listed.Body.Bytes(), &tasks); err != nil {
		t.Fatalf("decode task list: %v", err)
	}
	if len(tasks) != 1 || tasks[0].CategoryID != nil || tasks[0].CategoryName != nil {
		t.Fatalf("category deletion should retain tasks and clear category references: %+v", tasks)
	}

	deleted := httptest.NewRecorder()
	handler.ServeHTTP(deleted, httptest.NewRequest(http.MethodDelete, "/api/v1/tasks/"+testTaskID, nil))
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("delete task status = %d, want %d", deleted.Code, http.StatusNoContent)
	}
	missing := httptest.NewRecorder()
	handler.ServeHTTP(missing, httptest.NewRequest(http.MethodDelete, "/api/v1/tasks/"+testTaskID, nil))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("delete missing task status = %d, want %d", missing.Code, http.StatusNotFound)
	}
}

func TestTaskAndCategoryEndpointsRejectInvalidInputs(t *testing.T) {
	handler := newHandlerWithTaskStore(newMemoryTaskStore())
	tests := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{
			name:   "invalid importance",
			method: http.MethodPost,
			path:   "/api/v1/tasks",
			body:   `{"title":"Read","importance":"urgent"}`,
		},
		{
			name:   "invalid due date",
			method: http.MethodPost,
			path:   "/api/v1/tasks",
			body:   `{"title":"Read","importance":"low","dueDate":"2026-02-30"}`,
		},
		{
			name:   "invalid category ID",
			method: http.MethodPost,
			path:   "/api/v1/tasks",
			body:   `{"title":"Read","importance":"low","categoryId":"not-a-uuid"}`,
		},
		{
			name:   "unsupported recurrence",
			method: http.MethodPost,
			path:   "/api/v1/tasks",
			body:   `{"title":"Read","importance":"low","dueDate":"2026-12-31","recurrence":"yearly"}`,
		},
		{
			name:   "recurrence requires due date",
			method: http.MethodPost,
			path:   "/api/v1/tasks",
			body:   `{"title":"Read","importance":"low","recurrence":"weekly"}`,
		},
		{
			name:   "unknown task field",
			method: http.MethodPost,
			path:   "/api/v1/tasks",
			body:   `{"title":"Read","importance":"low","unexpected":true}`,
		},
		{
			name:   "empty category name",
			method: http.MethodPost,
			path:   "/api/v1/task-categories",
			body:   `{"name":"  "}`,
		},
		{
			name:   "invalid task ID",
			method: http.MethodDelete,
			path:   "/api/v1/tasks/not-a-uuid",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := performJSONRequest(handler, test.method, test.path, test.body)
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d; body = %s", recorder.Code, http.StatusBadRequest, recorder.Body.String())
			}
		})
	}
}

func TestTaskEndpointsReportMissingCategories(t *testing.T) {
	handler := newHandlerWithTaskStore(newMemoryTaskStore())
	recorder := performJSONRequest(handler, http.MethodPost, "/api/v1/tasks",
		`{"title":"Read","importance":"low","categoryId":"`+testCategoryID+`"}`)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body = %s", recorder.Code, http.StatusBadRequest, recorder.Body.String())
	}
}

func TestNextDueDateCadencesAndMonthEnd(t *testing.T) {
	tests := []struct {
		name          string
		current       string
		recurrence    string
		recurrenceDay int
		want          string
	}{
		{name: "daily", current: "2026-12-04", recurrence: "daily", recurrenceDay: 4, want: "2026-12-05"},
		{name: "weekly", current: "2026-12-04", recurrence: "weekly", recurrenceDay: 4, want: "2026-12-11"},
		{name: "monthly", current: "2026-12-04", recurrence: "monthly", recurrenceDay: 4, want: "2027-01-04"},
		{name: "month end", current: "2026-02-28", recurrence: "monthly", recurrenceDay: 31, want: "2026-03-31"},
		{name: "leap year month end", current: "2024-02-29", recurrence: "monthly", recurrenceDay: 31, want: "2024-03-31"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := nextDueDate(test.current, test.recurrence, test.recurrenceDay)
			if err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Fatalf("nextDueDate() = %q, want %q", got, test.want)
			}
		})
	}
}

func performJSONRequest(handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	handler.ServeHTTP(recorder, request)
	return recorder
}
