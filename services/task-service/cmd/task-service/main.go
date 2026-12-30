package main

import (
	"context"
	"database/sql"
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
		slog.Error("task service stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	logger, shutdownLogger, err := telemetry.NewLogger("task-service")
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
		return errors.New("DATABASE_URL must be set to start the task service")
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

	addr := ":" + envOr("PORT", "8082")
	server := &http.Server{
		Addr:              addr,
		Handler:           newHandlerWithStores(postgresTaskStore{db: db}, postgresHealthStore{db: db}),
		ReadHeaderTimeout: 5 * time.Second,
	}
	slog.Info("task service listening", "address", addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("task service stopped", "error", err)
		return err
	}
	return nil
}

func newHandler() http.Handler {
	return newHandlerWithTaskStore(nil)
}

func newHandlerWithTaskStore(store taskStore) http.Handler {
	return newHandlerWithStores(store, nil)
}

func newHandlerWithStores(tasks taskStore, health healthStore) http.Handler {
	metrics := telemetry.NewHTTPMetrics(
		"task-service",
		"/healthz",
		"/api/v1/tasks",
		"/api/v1/task-categories",
		"/api/v1/health",
		"/metrics",
	)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	if tasks != nil {
		mux.Handle("/", taskHandler(tasks))
	}
	if health != nil {
		mux.Handle("/api/v1/health/", healthHandler(health))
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
