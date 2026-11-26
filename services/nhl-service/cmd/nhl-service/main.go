package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/jean-christopherobertson/personal-dashboard/services/shared/telemetry"
)

const nhlScoreURL = "https://api-web.nhle.com/v1/score"

type team struct {
	Name         string `json:"name"`
	Abbreviation string `json:"abbreviation"`
	Score        *int   `json:"score,omitempty"`
}

type game struct {
	ID            int    `json:"id"`
	StartTimeUTC  string `json:"startTimeUtc"`
	State         string `json:"state"`
	Period        int    `json:"period,omitempty"`
	PeriodType    string `json:"periodType,omitempty"`
	TimeRemaining string `json:"timeRemaining,omitempty"`
	AwayTeam      team   `json:"awayTeam"`
	HomeTeam      team   `json:"homeTeam"`
}

type scoreboard struct {
	Date       string `json:"date"`
	IsUpcoming bool   `json:"isUpcoming"`
	Games      []game `json:"games"`
}

type providerTeam struct {
	Name struct {
		Default string `json:"default"`
	} `json:"name"`
	Abbreviation string `json:"abbrev"`
	Score        *int   `json:"score"`
}

type providerGame struct {
	ID               int    `json:"id"`
	StartTimeUTC     string `json:"startTimeUTC"`
	GameState        string `json:"gameState"`
	Period           int    `json:"period"`
	PeriodDescriptor struct {
		PeriodType string `json:"periodType"`
	} `json:"periodDescriptor"`
	Clock struct {
		TimeRemaining string `json:"timeRemaining"`
	} `json:"clock"`
	AwayTeam providerTeam `json:"awayTeam"`
	HomeTeam providerTeam `json:"homeTeam"`
}

type scoreProviderResponse struct {
	CurrentDate string `json:"currentDate"`
	NextDate    string `json:"nextDate"`
	GameWeek    []struct {
		Date          string `json:"date"`
		NumberOfGames int    `json:"numberOfGames"`
	} `json:"gameWeek"`
	Games []providerGame `json:"games"`
}

func main() {
	if err := run(); err != nil {
		slog.Error("NHL scores service stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	logger, shutdownLogger, err := telemetry.NewLogger("nhl-service")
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

	addr := ":" + envOr("PORT", "8081")
	server := &http.Server{
		Addr:              addr,
		Handler:           newHandler(&http.Client{Timeout: 5 * time.Second}, nhlScoreURL),
		ReadHeaderTimeout: 5 * time.Second,
	}
	slog.Info("NHL scores service listening", "address", addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("NHL scores service stopped", "error", err)
		return err
	}
	return nil
}

func newHandler(client *http.Client, scoreURL string) http.Handler {
	metrics := telemetry.NewHTTPMetrics("nhl-service", "/healthz", "/api/v1/scores", "/metrics")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("GET /api/v1/scores", scoresHandler(client, scoreURL))
	mux.Handle("GET /metrics", metrics)
	return metrics.Middleware(mux)
}

func scoresHandler(client *http.Client, scoreURL string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		today, err := fetchScoreDay(r.Context(), client, scoreURL+"/now")
		if err != nil {
			slog.Error("fetch NHL scoreboard", "error", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "NHL scoreboard is temporarily unavailable"})
			return
		}

		if len(today.Games) > 0 {
			writeJSON(w, http.StatusOK, scoreboard{Date: today.CurrentDate, Games: mapGames(today.Games)})
			return
		}

		nextDate := nextGameDate(today)
		if nextDate == "" {
			writeJSON(w, http.StatusOK, scoreboard{Date: today.CurrentDate, Games: []game{}})
			return
		}

		upcoming, err := fetchScoreDay(r.Context(), client, scoreURL+"/"+nextDate)
		if err != nil {
			slog.Error("fetch next NHL game day", "error", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "NHL scoreboard is temporarily unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, scoreboard{
			Date:       upcoming.CurrentDate,
			IsUpcoming: true,
			Games:      mapGames(upcoming.Games),
		})
	}
}

func fetchScoreDay(ctx context.Context, client *http.Client, endpoint string) (scoreProviderResponse, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return scoreProviderResponse{}, fmt.Errorf("create request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "personal-dashboard/nhl-service")

	response, err := client.Do(request)
	if err != nil {
		return scoreProviderResponse{}, fmt.Errorf("request provider: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return scoreProviderResponse{}, fmt.Errorf("provider returned status %d", response.StatusCode)
	}

	var data scoreProviderResponse
	if err := json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&data); err != nil {
		return scoreProviderResponse{}, fmt.Errorf("decode provider response: %w", err)
	}
	if data.CurrentDate == "" {
		return scoreProviderResponse{}, fmt.Errorf("provider response is missing currentDate")
	}
	return data, nil
}

func nextGameDate(data scoreProviderResponse) string {
	for _, day := range data.GameWeek {
		if day.Date > data.CurrentDate && day.NumberOfGames > 0 {
			return day.Date
		}
	}
	if data.NextDate > data.CurrentDate {
		return data.NextDate
	}
	return ""
}

func mapGames(providerGames []providerGame) []game {
	games := make([]game, 0, len(providerGames))
	for _, providerGame := range providerGames {
		games = append(games, game{
			ID:            providerGame.ID,
			StartTimeUTC:  providerGame.StartTimeUTC,
			State:         providerGame.GameState,
			Period:        providerGame.Period,
			PeriodType:    providerGame.PeriodDescriptor.PeriodType,
			TimeRemaining: providerGame.Clock.TimeRemaining,
			AwayTeam: team{
				Name:         providerGame.AwayTeam.Name.Default,
				Abbreviation: providerGame.AwayTeam.Abbreviation,
				Score:        providerGame.AwayTeam.Score,
			},
			HomeTeam: team{
				Name:         providerGame.HomeTeam.Name.Default,
				Abbreviation: providerGame.HomeTeam.Abbreviation,
				Score:        providerGame.HomeTeam.Score,
			},
		})
	}
	return games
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
