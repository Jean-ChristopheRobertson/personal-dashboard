package main

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
)

func readingItemHandler(store readingItemStore) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/v1/reading-items", func(w http.ResponseWriter, r *http.Request) {
		items, err := store.ListReadingItems(r.Context())
		if err != nil {
			slog.Error("list reading items", "error", err)
			http.Error(w, `{"error":"could not list reading items"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if items == nil {
			items = make([]ReadingItem, 0)
		}
		json.NewEncoder(w).Encode(items)
	})

	mux.HandleFunc("POST /api/v1/reading-items", func(w http.ResponseWriter, r *http.Request) {
		var input ReadingItemInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, `{"error":"invalid request body"}`, http.StatusBadRequest)
			return
		}

		item, err := store.CreateReadingItem(r.Context(), input)
		if err != nil {
			status := http.StatusInternalServerError
			message := err.Error()
			if errors.Is(err, errInvalidReadingItemType) || errors.Is(err, errInvalidReadingItemStatus) {
				status = http.StatusBadRequest
			}
			slog.Error("create reading item", "error", err)
			http.Error(w, `{"error":"`+message+`"}`, status)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(item)
	})

	mux.HandleFunc("GET /api/v1/reading-items/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		item, err := store.GetReadingItem(r.Context(), id)
		if err != nil {
			status := http.StatusInternalServerError
			message := "could not get reading item"
			if errors.Is(err, errReadingItemNotFound) {
				status = http.StatusNotFound
				message = "reading item not found"
			}
			slog.Error("get reading item", "id", id, "error", err)
			http.Error(w, `{"error":"`+message+`"}`, status)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(item)
	})

	mux.HandleFunc("PUT /api/v1/reading-items/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		var input ReadingItemInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, `{"error":"invalid request body"}`, http.StatusBadRequest)
			return
		}

		item, err := store.UpdateReadingItem(r.Context(), id, input)
		if err != nil {
			status := http.StatusInternalServerError
			message := err.Error()
			if errors.Is(err, errReadingItemNotFound) {
				status = http.StatusNotFound
				message = "reading item not found"
			} else if errors.Is(err, errInvalidReadingItemType) || errors.Is(err, errInvalidReadingItemStatus) {
				status = http.StatusBadRequest
			}
			slog.Error("update reading item", "id", id, "error", err)
			http.Error(w, `{"error":"`+message+`"}`, status)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(item)
	})

	mux.HandleFunc("DELETE /api/v1/reading-items/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		err := store.DeleteReadingItem(r.Context(), id)
		if err != nil {
			status := http.StatusInternalServerError
			message := "could not delete reading item"
			if errors.Is(err, errReadingItemNotFound) {
				status = http.StatusNotFound
				message = "reading item not found"
			}
			slog.Error("delete reading item", "id", id, "error", err)
			http.Error(w, `{"error":"`+message+`"}`, status)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /api/v1/reading-items/stats/summary", func(w http.ResponseWriter, r *http.Request) {
		stats, err := store.GetReadingItemStats(r.Context())
		if err != nil {
			slog.Error("get reading item stats", "error", err)
			http.Error(w, `{"error":"could not get stats"}`, http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(stats)
	})

	mux.HandleFunc("GET /api/v1/reading-categories", func(w http.ResponseWriter, r *http.Request) {
		categories, err := store.ListCategories(r.Context())
		if err != nil {
			slog.Error("list reading categories", "error", err)
			http.Error(w, `{"error":"could not list categories"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if categories == nil {
			categories = make([]ReadingCategory, 0)
		}
		json.NewEncoder(w).Encode(categories)
	})

	mux.HandleFunc("POST /api/v1/reading-categories", func(w http.ResponseWriter, r *http.Request) {
		var input CategoryInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, `{"error":"invalid request body"}`, http.StatusBadRequest)
			return
		}

		if strings.TrimSpace(input.Name) == "" {
			http.Error(w, `{"error":"category name cannot be empty"}`, http.StatusBadRequest)
			return
		}

		category, err := store.CreateCategory(r.Context(), input)
		if err != nil {
			status := http.StatusInternalServerError
			message := err.Error()
			if errors.Is(err, errCategoryNameConflict) {
				status = http.StatusConflict
				message = "category name already exists"
			}
			slog.Error("create reading category", "error", err)
			http.Error(w, `{"error":"`+message+`"}`, status)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(category)
	})

	mux.HandleFunc("PUT /api/v1/reading-categories/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		var input CategoryInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, `{"error":"invalid request body"}`, http.StatusBadRequest)
			return
		}

		if strings.TrimSpace(input.Name) == "" {
			http.Error(w, `{"error":"category name cannot be empty"}`, http.StatusBadRequest)
			return
		}

		category, err := store.UpdateCategory(r.Context(), id, input)
		if err != nil {
			status := http.StatusInternalServerError
			message := err.Error()
			if errors.Is(err, errCategoryNotFound) {
				status = http.StatusNotFound
				message = "category not found"
			} else if errors.Is(err, errCategoryNameConflict) {
				status = http.StatusConflict
				message = "category name already exists"
			}
			slog.Error("update reading category", "id", id, "error", err)
			http.Error(w, `{"error":"`+message+`"}`, status)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(category)
	})

	mux.HandleFunc("DELETE /api/v1/reading-categories/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		err := store.DeleteCategory(r.Context(), id)
		if err != nil {
			status := http.StatusInternalServerError
			message := "could not delete category"
			if errors.Is(err, errCategoryNotFound) {
				status = http.StatusNotFound
				message = "category not found"
			}
			slog.Error("delete reading category", "id", id, "error", err)
			http.Error(w, `{"error":"`+message+`"}`, status)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /api/v1/reading-tags", func(w http.ResponseWriter, r *http.Request) {
		tags, err := store.ListTags(r.Context())
		if err != nil {
			slog.Error("list reading tags", "error", err)
			http.Error(w, `{"error":"could not list tags"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if tags == nil {
			tags = make([]ReadingTag, 0)
		}
		json.NewEncoder(w).Encode(tags)
	})

	mux.HandleFunc("POST /api/v1/reading-tags", func(w http.ResponseWriter, r *http.Request) {
		var input TagInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, `{"error":"invalid request body"}`, http.StatusBadRequest)
			return
		}

		if strings.TrimSpace(input.Name) == "" {
			http.Error(w, `{"error":"tag name cannot be empty"}`, http.StatusBadRequest)
			return
		}

		tag, err := store.CreateTag(r.Context(), input)
		if err != nil {
			status := http.StatusInternalServerError
			message := err.Error()
			if errors.Is(err, errTagNameConflict) {
				status = http.StatusConflict
				message = "tag name already exists"
			}
			slog.Error("create reading tag", "error", err)
			http.Error(w, `{"error":"`+message+`"}`, status)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(tag)
	})

	mux.HandleFunc("DELETE /api/v1/reading-tags/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		err := store.DeleteTag(r.Context(), id)
		if err != nil {
			status := http.StatusInternalServerError
			message := "could not delete tag"
			if errors.Is(err, errTagNotFound) {
				status = http.StatusNotFound
				message = "tag not found"
			}
			slog.Error("delete reading tag", "id", id, "error", err)
			http.Error(w, `{"error":"`+message+`"}`, status)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	})

	return mux
}
