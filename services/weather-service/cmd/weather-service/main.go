package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jean-christopherobertson/personal-dashboard/services/shared/telemetry"
)

const openMeteoURL = "https://api.open-meteo.com/v1/forecast"

type summary struct {
	Status  string `json:"status"`
	Service string `json:"service"`
	Message string `json:"message"`
}

type weatherData struct {
	Location                string  `json:"location"`
	TemperatureC            float64 `json:"temperatureC"`
	ApparentTemperatureC    float64 `json:"apparentTemperatureC"`
	RelativeHumidityPercent int     `json:"relativeHumidityPercent"`
	WindSpeedKmh            float64 `json:"windSpeedKmh"`
	WeatherCode             int     `json:"weatherCode"`
	IsDay                   bool    `json:"isDay"`
	ObservedAt              string  `json:"observedAt"`
}

type weatherProviderResponse struct {
	Current *struct {
		Temperature         float64 `json:"temperature_2m"`
		ApparentTemperature float64 `json:"apparent_temperature"`
		RelativeHumidity    int     `json:"relative_humidity_2m"`
		WindSpeed           float64 `json:"wind_speed_10m"`
		WeatherCode         int     `json:"weather_code"`
		IsDay               int     `json:"is_day"`
		Time                string  `json:"time"`
	} `json:"current"`
}

func main() {
	if err := run(); err != nil {
		slog.Error("API stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	logger, shutdownLogger, err := telemetry.NewLogger("weather-service")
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
		return errors.New("DATABASE_URL must be set to start the dashboard API")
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

	addr := ":" + envOr("PORT", "8080")
	server := &http.Server{
		Addr:              addr,
		Handler:           newHandlerWithHabitStore(postgresHabitStore{db: db}),
		ReadHeaderTimeout: 5 * time.Second,
	}
	slog.Info("API listening", "address", addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("API server stopped", "error", err)
		return err
	}
	return nil
}

func newHandler() http.Handler {
	return newHandlerWithWeatherProvider(&http.Client{Timeout: 5 * time.Second}, openMeteoURL)
}

func newHandlerWithWeatherProvider(client *http.Client, providerURL string) http.Handler {
	return newHandlerWithWeatherProviderAndStore(client, providerURL, nil)
}

func newHandlerWithHabitStore(store habitStore) http.Handler {
	return newHandlerWithWeatherProviderAndStore(&http.Client{Timeout: 5 * time.Second}, openMeteoURL, store)
}

func newHandlerWithWeatherProviderAndStore(client *http.Client, providerURL string, store habitStore) http.Handler {
	metrics := telemetry.NewHTTPMetrics("weather-service", "/healthz", "/api/v1/summary", "/api/v1/weather", "/metrics")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("GET /api/v1/summary", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, summary{
			Status:  "ok",
			Service: "personal-dashboard-weather-service",
			Message: "Habit tracking is available; other dashboard data endpoints are coming next.",
		})
	})
	mux.HandleFunc("GET /api/v1/weather", weatherHandler(client, providerURL))
	if store != nil {
		mux.Handle("/", habitHandler(store))
	}
	mux.Handle("GET /metrics", metrics)

	return metrics.Middleware(mux)
}

func weatherHandler(client *http.Client, providerURL string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		providerRequest, err := http.NewRequestWithContext(r.Context(), http.MethodGet, providerURL, nil)
		if err != nil {
			slog.Error("create weather provider request", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not create weather request"})
			return
		}

		query := url.Values{
			"latitude":  {"45.4215"},
			"longitude": {"-75.6972"},
			"current":   {"temperature_2m,apparent_temperature,relative_humidity_2m,wind_speed_10m,weather_code,is_day"},
			"timezone":  {"America/Toronto"},
		}
		providerRequest.URL.RawQuery = query.Encode()

		response, err := client.Do(providerRequest)
		if err != nil {
			slog.Error("fetch weather from provider", "error", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "weather provider is temporarily unavailable"})
			return
		}
		defer response.Body.Close()

		if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
			slog.Error("weather provider returned an error status", "status_code", response.StatusCode)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "weather provider is temporarily unavailable"})
			return
		}

		var providerData weatherProviderResponse
		if err := json.NewDecoder(response.Body).Decode(&providerData); err != nil {
			slog.Error("decode weather provider response", "error", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "weather provider returned an invalid response"})
			return
		}
		if providerData.Current == nil || providerData.Current.Time == "" {
			slog.Error("weather provider response is missing current conditions")
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "weather provider returned an invalid response"})
			return
		}

		current := providerData.Current
		writeJSON(w, http.StatusOK, weatherData{
			Location:                "Ottawa, Ontario",
			TemperatureC:            current.Temperature,
			ApparentTemperatureC:    current.ApparentTemperature,
			RelativeHumidityPercent: current.RelativeHumidity,
			WindSpeedKmh:            current.WindSpeed,
			WeatherCode:             current.WeatherCode,
			IsDay:                   current.IsDay == 1,
			ObservedAt:              current.Time,
		})
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		slog.Error("encode response", "error", err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
