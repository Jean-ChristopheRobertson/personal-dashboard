package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jean-christopherobertson/personal-dashboard/services/shared/telemetry"
)

func main() {
	if err := run(); err != nil {
		slog.Error("library service stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	logger, shutdownLogger, err := telemetry.NewLogger("library-service")
	if err != nil {
		return err
	}
	slog.SetDefault(logger)
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdownLogger(ctx); err != nil {
			slog.Error("shut down telemetry logger", "error", err)
		}
	}()

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return errors.New("DATABASE_URL must be set to start the library service")
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			slog.Error("close database connection", "error", err)
		}
	}()

	pingCtx, cancelPing := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelPing()
	if err := db.PingContext(pingCtx); err != nil {
		return errors.New("connect to PostgreSQL: " + err.Error())
	}

	addr := ":" + envOr("PORT", "8083")
	server := &http.Server{
		Addr:              addr,
		Handler:           newHandlerWithStore(postgresReadingItemStore{db: db}),
		ReadHeaderTimeout: 5 * time.Second,
	}
	slog.Info("library service listening", "address", addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("library service stopped", "error", err)
		return err
	}
	return nil
}

func newHandler() http.Handler {
	return newHandlerWithStore(nil)
}

func newHandlerWithStore(store readingItemStore) http.Handler {
	metrics := telemetry.NewHTTPMetrics(
		"library-service",
		"/healthz",
		"/api/v1/reading-items",
		"/api/v1/reading-categories",
		"/api/v1/reading-tags",
		"/api/v1/metadata",
		"/api/v1/goodreads",
		"/api/v1/nobel/laureates",
		"/metrics",
	)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	if store != nil {
		mux.Handle("/", readingItemHandler(store))
		mux.HandleFunc("GET /api/v1/metadata", newMetadataLookup().serveHTTP)
		mux.HandleFunc("GET /api/v1/nobel/laureates", newNobelBrowser().serveHTTP)
		if imports, ok := store.(goodreadsStore); ok {
			mux.HandleFunc("POST /api/v1/goodreads/import-preview", goodreadsHandler(imports, false))
			mux.HandleFunc("POST /api/v1/goodreads/import", goodreadsHandler(imports, true))
			mux.HandleFunc("GET /api/v1/goodreads/imports", func(w http.ResponseWriter, r *http.Request) {
				history, err := imports.GoodreadsHistory(r.Context())
				if err != nil {
					slog.Error("list Goodreads imports", "error", err)
					http.Error(w, `{"error":"Could not load import history"}`, http.StatusInternalServerError)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(history)
			})
		}
	}
	mux.Handle("GET /metrics", metrics)
	return metrics.Middleware(mux)
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
