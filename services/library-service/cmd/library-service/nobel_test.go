package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestNobelCatalogPaginationAndAwardWindow(t *testing.T) {
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Query().Get("nobelPrizeYear") != "2011" || r.URL.Query().Get("yearTo") != "2026" {
			t.Errorf("unexpected year range: %s", r.URL.RawQuery)
		}
		switch r.URL.Query().Get("offset") {
		case "0":
			fmt.Fprint(w, `{"meta":{"count":4},"nobelPrizes":[
				{"awardYear":"2026","category":{"en":"Physics"},"laureates":[{"id":"1","knownName":{"en":"Example A"},"motivation":{"en":"For a discovery"}}]},
				{"awardYear":"2026","category":{"en":"Peace"},"laureates":[{"id":"2","knownName":{"en":"Not included"}}]}]}`)
		case "2":
			fmt.Fprint(w, `{"meta":{"count":4},"nobelPrizes":[
				{"awardYear":"2012","category":{"en":"Economic Sciences"},"topMotivation":{"en":"For research"},"laureates":[{"id":"3","fullName":{"en":"Example B"}}]},
				{"awardYear":"2011","category":{"en":"Chemistry"},"laureates":[{"id":"4","knownName":{"en":"Too old"}}]}]}`)
		default:
			t.Errorf("unexpected offset: %s", r.URL.Query().Get("offset"))
			http.Error(w, "bad offset", http.StatusBadRequest)
		}
	}))
	defer provider.Close()
	browser := newNobelBrowser()
	browser.endpoint = provider.URL
	browser.now = func() time.Time { return time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC) }
	for i := 0; i < 2; i++ {
		recorder := httptest.NewRecorder()
		browser.serveHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
		var catalog nobelCatalog
		if recorder.Code != http.StatusOK || json.Unmarshal(recorder.Body.Bytes(), &catalog) != nil {
			t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
		}
		if catalog.StartYear != 2012 || catalog.EndYear != 2026 || len(catalog.Laureates) != 2 ||
			catalog.Laureates[0].Name != "Example A" || catalog.Laureates[1].Contribution != "Prize motivation: For research" ||
			catalog.Laureates[1].PrizeURL != "https://www.nobelprize.org/prizes/economic-sciences/2012/summary/" {
			t.Fatalf("unexpected catalog: %+v", catalog)
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("provider calls=%d, want 2 pages and a cached response", calls.Load())
	}
}

func TestNobelStaleCacheAndFailureCooldown(t *testing.T) {
	var fail atomic.Bool
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		if fail.Load() {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprint(w, `{"meta":{"count":1},"nobelPrizes":[{"awardYear":"2025","category":{"en":"Chemistry"},"laureates":[{"id":"7","knownName":{"en":"Example"}}]}]}`)
	}))
	defer provider.Close()
	now := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	browser := newNobelBrowser()
	browser.endpoint = provider.URL
	browser.now = func() time.Time { return now }
	first, err := browser.catalog(context.Background())
	if err != nil || first.StartYear != 2011 || first.EndYear != 2025 || first.Stale {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	now = now.Add(25 * time.Hour)
	fail.Store(true)
	for i := 0; i < 2; i++ {
		cached, err := browser.catalog(context.Background())
		if err != nil || !cached.Stale || cached.FetchedAt != first.FetchedAt {
			t.Fatalf("stale=%+v err=%v", cached, err)
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("provider calls=%d, want 2", calls.Load())
	}
	empty := newNobelBrowser()
	empty.endpoint, empty.now = provider.URL, browser.now
	for i := 0; i < 2; i++ {
		recorder := httptest.NewRecorder()
		empty.serveHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
		if recorder.Code != http.StatusBadGateway || !strings.Contains(recorder.Body.String(), "unavailable") {
			t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
		}
	}
	if calls.Load() != 3 {
		t.Fatalf("provider calls=%d, want failure cooldown", calls.Load())
	}
}

func TestNobelRejectsIncompleteProviderResults(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"meta":{"count":1},"nobelPrizes":[]}`)
	}))
	defer provider.Close()
	browser := newNobelBrowser()
	browser.endpoint = provider.URL
	if _, err := browser.fetch(context.Background()); err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("error=%v, want incomplete page", err)
	}
}
