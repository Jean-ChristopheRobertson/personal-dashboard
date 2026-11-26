package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthEndpoint(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)

	newHandler().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if recorder.Body.String() != "ok\n" {
		t.Fatalf("body = %q, want %q", recorder.Body.String(), "ok\n")
	}
}

func TestSummaryEndpoint(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/summary", nil)

	newHandler().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	var got summary
	if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Status != "ok" || got.Service != "personal-dashboard-weather-service" {
		t.Fatalf("unexpected summary response: %+v", got)
	}
}

func TestWeatherEndpoint(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if query.Get("latitude") != "45.4215" || query.Get("longitude") != "-75.6972" {
			t.Errorf("coordinates = (%q, %q), want Ottawa coordinates", query.Get("latitude"), query.Get("longitude"))
		}
		if query.Get("timezone") != "America/Toronto" {
			t.Errorf("timezone = %q, want %q", query.Get("timezone"), "America/Toronto")
		}
		if query.Get("current") != "temperature_2m,apparent_temperature,relative_humidity_2m,wind_speed_10m,weather_code,is_day" {
			t.Errorf("current = %q, want all displayed weather fields", query.Get("current"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"current":{"temperature_2m":18.5,"apparent_temperature":17.2,"relative_humidity_2m":62,"wind_speed_10m":12.3,"weather_code":2,"is_day":1,"time":"2026-11-19T13:00"}}`))
	}))
	defer provider.Close()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/weather", nil)

	newHandlerWithWeatherProvider(provider.Client(), provider.URL).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var got weatherData
	if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Location != "Ottawa, Ontario" ||
		got.TemperatureC != 18.5 ||
		got.ApparentTemperatureC != 17.2 ||
		got.RelativeHumidityPercent != 62 ||
		got.WindSpeedKmh != 12.3 ||
		got.WeatherCode != 2 ||
		!got.IsDay ||
		got.ObservedAt != "2026-11-19T13:00" {
		t.Fatalf("unexpected weather response: %+v", got)
	}
}

func TestWeatherEndpointProviderFailure(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer provider.Close()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/weather", nil)

	newHandlerWithWeatherProvider(provider.Client(), provider.URL).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadGateway)
	}
	var got map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if got["error"] != "weather provider is temporarily unavailable" {
		t.Fatalf("unexpected error response: %+v", got)
	}
}

func TestWeatherEndpointRejectsMissingCurrentConditions(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"current":{}}`))
	}))
	defer provider.Close()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/weather", nil)

	newHandlerWithWeatherProvider(provider.Client(), provider.URL).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadGateway)
	}
	var got map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if got["error"] != "weather provider returned an invalid response" {
		t.Fatalf("unexpected error response: %+v", got)
	}
}
