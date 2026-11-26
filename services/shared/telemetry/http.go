package telemetry

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var durationBuckets = [...]float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

type requestLabels struct {
	method string
	route  string
	status string
}

type durationStats struct {
	count   uint64
	sum     float64
	buckets []uint64
}

type HTTPMetrics struct {
	service   string
	startedAt time.Time
	routes    map[string]struct{}
	mu        sync.RWMutex
	requests  map[requestLabels]uint64
	durations map[requestLabels]*durationStats
	total     uint64
}

func NewHTTPMetrics(service string, routes ...string) *HTTPMetrics {
	knownRoutes := make(map[string]struct{}, len(routes))
	for _, route := range routes {
		knownRoutes[route] = struct{}{}
	}
	return &HTTPMetrics{
		service:   service,
		startedAt: time.Now(),
		routes:    knownRoutes,
		requests:  make(map[requestLabels]uint64),
		durations: make(map[requestLabels]*durationStats),
	}
}

func (m *HTTPMetrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID, err := newRequestID()
		if err != nil {
			slog.Error("generate request ID", "error", err)
			requestID = "unavailable"
		}
		w.Header().Set("X-Request-ID", requestID)

		route := "unmatched"
		if _, ok := m.routes[r.URL.Path]; ok {
			route = r.URL.Path
		}
		method := normalizedMethod(r.Method)

		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(recorder, r)
		duration := time.Since(start)
		status := strconv.Itoa(recorder.status)
		m.observe(requestLabels{method: method, route: route, status: status}, duration.Seconds())

		if route == "/healthz" || route == "/metrics" {
			return
		}
		attributes := []any{
			"request_id", requestID,
			"method", method,
			"route", route,
			"status_code", recorder.status,
			"duration_ms", float64(duration.Microseconds()) / 1000,
		}
		if recorder.status >= http.StatusInternalServerError {
			slog.Error("HTTP request completed", attributes...)
		} else {
			slog.Info("HTTP request completed", attributes...)
		}
	})
}

func (m *HTTPMetrics) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var body strings.Builder
	fmt.Fprintln(&body, "# HELP dashboard_service_uptime_seconds Service process uptime in seconds.")
	fmt.Fprintln(&body, "# TYPE dashboard_service_uptime_seconds gauge")
	fmt.Fprintf(&body, "dashboard_service_uptime_seconds{service=%q} %d\n", m.service, int64(time.Since(m.startedAt).Seconds()))
	fmt.Fprintln(&body, "# HELP dashboard_http_requests_total Total HTTP requests handled.")
	fmt.Fprintln(&body, "# TYPE dashboard_http_requests_total counter")
	fmt.Fprintln(&body, "# HELP dashboard_http_request_duration_seconds HTTP request duration in seconds.")
	fmt.Fprintln(&body, "# TYPE dashboard_http_request_duration_seconds histogram")

	keys := make([]requestLabels, 0, len(m.requests))
	for key := range m.requests {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].route != keys[j].route {
			return keys[i].route < keys[j].route
		}
		if keys[i].method != keys[j].method {
			return keys[i].method < keys[j].method
		}
		return keys[i].status < keys[j].status
	})

	for _, key := range keys {
		labels := fmt.Sprintf("service=%s,method=%s,route=%s,status_code=%s",
			strconv.Quote(m.service), strconv.Quote(key.method), strconv.Quote(key.route), strconv.Quote(key.status))
		fmt.Fprintf(&body, "dashboard_http_requests_total{%s} %d\n", labels, m.requests[key])
		stats := m.durations[key]
		for i, bucket := range durationBuckets {
			fmt.Fprintf(&body, "dashboard_http_request_duration_seconds_bucket{%s,le=%q} %d\n",
				labels, strconv.FormatFloat(bucket, 'g', -1, 64), stats.buckets[i])
		}
		fmt.Fprintf(&body, "dashboard_http_request_duration_seconds_bucket{%s,le=\"+Inf\"} %d\n",
			labels, stats.count)
		fmt.Fprintf(&body, "dashboard_http_request_duration_seconds_sum{%s} %s\n",
			labels, strconv.FormatFloat(stats.sum, 'g', -1, 64))
		fmt.Fprintf(&body, "dashboard_http_request_duration_seconds_count{%s} %d\n",
			labels, stats.count)
	}

	if m.service == "weather-service" {
		fmt.Fprintln(&body, "# HELP dashboard_api_requests_total Total HTTP requests handled by the API (legacy metric).")
		fmt.Fprintln(&body, "# TYPE dashboard_api_requests_total counter")
		fmt.Fprintf(&body, "dashboard_api_requests_total %d\n", m.total)
		fmt.Fprintln(&body, "# HELP dashboard_api_uptime_seconds API process uptime in seconds.")
		fmt.Fprintln(&body, "# TYPE dashboard_api_uptime_seconds gauge")
		fmt.Fprintf(&body, "dashboard_api_uptime_seconds %d\n", int64(time.Since(m.startedAt).Seconds()))
	}

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	if _, err := w.Write([]byte(body.String())); err != nil {
		slog.Error("write Prometheus metrics", "error", err)
	}
}

func (m *HTTPMetrics) observe(labels requestLabels, seconds float64) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.requests[labels]++
	m.total++

	stats, ok := m.durations[labels]
	if !ok {
		stats = &durationStats{buckets: make([]uint64, len(durationBuckets))}
		m.durations[labels] = stats
	}
	stats.count++
	stats.sum += seconds
	for i, bucket := range durationBuckets {
		if seconds <= bucket {
			stats.buckets[i]++
		}
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (r *statusRecorder) WriteHeader(status int) {
	if r.wroteHeader {
		return
	}
	r.wroteHeader = true
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(body []byte) (int, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	return r.ResponseWriter.Write(body)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func normalizedMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return method
	default:
		return "OTHER"
	}
}

func newRequestID() (string, error) {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}
