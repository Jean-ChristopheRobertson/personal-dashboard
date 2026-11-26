package telemetry

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPMetricsTrackRequestsWithBoundedRoutes(t *testing.T) {
	metrics := NewHTTPMetrics("test", "/api/v1/items", "/metrics")
	handler := metrics.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))

	for _, path := range []string{"/api/v1/items", "/users/123"} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, path, nil)
		handler.ServeHTTP(recorder, request)
		if recorder.Header().Get("X-Request-ID") == "" {
			t.Fatal("request ID response header is missing")
		}
	}

	recorder := httptest.NewRecorder()
	metrics.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body := recorder.Body.String()
	for _, expected := range []string{
		`dashboard_http_requests_total{service="test",method="GET",route="/api/v1/items",status_code="201"} 1`,
		`dashboard_http_requests_total{service="test",method="GET",route="unmatched",status_code="201"} 1`,
		`dashboard_http_request_duration_seconds_bucket{service="test",method="GET",route="/api/v1/items",status_code="201",le="+Inf"} 1`,
	} {
		if !strings.Contains(body, expected) {
			t.Errorf("metrics output missing %q:\n%s", expected, body)
		}
	}
	if strings.Contains(body, `route="/users/123"`) {
		t.Fatal("metrics included a raw user path and could create high-cardinality labels")
	}
}

func TestHTTPMetricsKeepAPIStarterMetrics(t *testing.T) {
	metrics := NewHTTPMetrics("weather-service", "/metrics")
	recorder := httptest.NewRecorder()

	metrics.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))

	for _, expected := range []string{"dashboard_api_requests_total 0", "dashboard_api_uptime_seconds"} {
		if !strings.Contains(recorder.Body.String(), expected) {
			t.Errorf("metrics output missing legacy metric %q", expected)
		}
	}
}
