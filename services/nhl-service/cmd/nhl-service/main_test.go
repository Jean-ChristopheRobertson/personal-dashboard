package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestScoresEndpointReturnsTodaysGames(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/score/now" {
			t.Errorf("provider path = %q, want %q", r.URL.Path, "/v1/score/now")
		}
		_, _ = w.Write([]byte(`{
			"currentDate":"2026-11-25",
			"games":[{
				"id":2026020386,
				"startTimeUTC":"2026-11-26T00:00:00Z",
				"gameState":"OFF",
				"period":3,
				"periodDescriptor":{"periodType":"REG"},
				"clock":{"timeRemaining":"00:00"},
				"awayTeam":{"name":{"default":"Jets"},"abbrev":"WPG","score":4},
				"homeTeam":{"name":{"default":"Bruins"},"abbrev":"BOS","score":2}
			}]
		}`))
	}))
	defer provider.Close()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/scores", nil)
	newHandler(provider.Client(), provider.URL+"/v1/score").ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var got scoreboard
	if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Date != "2026-11-25" || got.IsUpcoming || len(got.Games) != 1 {
		t.Fatalf("unexpected scoreboard: %+v", got)
	}
	match := got.Games[0]
	if match.AwayTeam.Name != "Jets" || match.AwayTeam.Abbreviation != "WPG" ||
		match.AwayTeam.Score == nil || *match.AwayTeam.Score != 4 ||
		match.HomeTeam.Name != "Bruins" || match.HomeTeam.Score == nil || *match.HomeTeam.Score != 2 ||
		match.State != "OFF" {
		t.Fatalf("unexpected game: %+v", match)
	}
}

func TestScoresEndpointFallsBackToNextGameDay(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/score/now":
			_, _ = w.Write([]byte(`{
				"currentDate":"2026-11-26",
				"nextDate":"2026-11-27",
				"gameWeek":[
					{"date":"2026-11-26","numberOfGames":0},
					{"date":"2026-11-27","numberOfGames":1}
				],
				"games":[]
			}`))
		case "/v1/score/2026-11-27":
			_, _ = w.Write([]byte(`{
				"currentDate":"2026-11-27",
				"games":[{
					"id":2026020400,
					"startTimeUTC":"2026-11-27T18:00:00Z",
					"gameState":"FUT",
					"awayTeam":{"name":{"default":"Maple Leafs"},"abbrev":"TOR"},
					"homeTeam":{"name":{"default":"Bruins"},"abbrev":"BOS"}
				}]
			}`))
		default:
			t.Errorf("unexpected provider path %q", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/scores", nil)
	newHandler(provider.Client(), provider.URL+"/v1/score").ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var got scoreboard
	if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Date != "2026-11-27" || !got.IsUpcoming || len(got.Games) != 1 {
		t.Fatalf("unexpected upcoming scoreboard: %+v", got)
	}
	if got.Games[0].AwayTeam.Score != nil || got.Games[0].HomeTeam.Score != nil {
		t.Fatalf("scheduled game unexpectedly includes scores: %+v", got.Games[0])
	}
}

func TestScoresEndpointReportsProviderFailure(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer provider.Close()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/scores", nil)
	newHandler(provider.Client(), provider.URL).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadGateway)
	}
}
