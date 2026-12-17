package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestMetadataLookupSearchAndCache(t *testing.T) {
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/search.json" || r.URL.Query().Get("isbn") != "9780618968633" {
			t.Errorf("unexpected provider request: %s", r.URL)
		}
		fmt.Fprint(w, `{"docs":[{"key":"/works/OL1W","author_name":["An Author"],"editions":{"docs":[{"key":"/books/OL1M","title":"A Book","isbn":["9780618968633"],"publish_date":["2012"]}]}}]}`)
	}))
	defer provider.Close()
	lookup := newMetadataLookup()
	lookup.openURL = provider.URL
	for i := 0; i < 2; i++ {
		recorder := httptest.NewRecorder()
		lookup.serveHTTP(recorder, httptest.NewRequest(http.MethodGet, "/?mode=isbn&q=978-0-618-96863-3", nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
		}
		var results []metadataResult
		if err := json.Unmarshal(recorder.Body.Bytes(), &results); err != nil {
			t.Fatal(err)
		}
		if len(results) != 1 || results[0].Authors != "An Author" || results[0].ISBN != "9780618968633" || results[0].PublicationDate != "" {
			t.Fatalf("unexpected results: %+v", results)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("provider calls = %d, want 1", calls.Load())
	}
}

func TestMetadataLookupEditionAndDOI(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/books/OL1M.json":
			fmt.Fprint(w, `{"key":"/books/OL1M","title":"Edition","publish_date":"May 3, 2020","number_of_pages":320,"isbn_13":["9780618968633"],"covers":[42],"description":{"value":"Description"}}`)
		case strings.HasPrefix(r.URL.Path, "/works/10.1234/"):
			fmt.Fprint(w, `{"message":{"title":["Paper"],"DOI":"10.1234/example","author":[{"given":"Jane","family":"Doe"}],"published":{"date-parts":[[2021,5]]}}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()
	lookup := newMetadataLookup()
	lookup.openURL, lookup.crossURL = provider.URL, provider.URL
	for _, test := range []struct {
		path string
		want metadataResult
	}{
		{"/?mode=edition&q=%2Fbooks%2FOL1M", metadataResult{Title: "Edition", PageCount: 320, PublicationDate: "2020-05-03", ISBN: "9780618968633", CoverImageURL: "https://covers.openlibrary.org/b/id/42-L.jpg", Description: "Description"}},
		{"/?mode=doi&q=10.1234%2Fexample", metadataResult{Title: "Paper", Authors: "Jane Doe", DOI: "10.1234/example"}},
	} {
		recorder := httptest.NewRecorder()
		lookup.serveHTTP(recorder, httptest.NewRequest(http.MethodGet, test.path, nil))
		var results []metadataResult
		if recorder.Code != http.StatusOK || json.Unmarshal(recorder.Body.Bytes(), &results) != nil || len(results) != 1 {
			t.Fatalf("request %s: status = %d, body = %s", test.path, recorder.Code, recorder.Body.String())
		}
		got := results[0]
		if got.Title != test.want.Title || got.Authors != test.want.Authors || got.PageCount != test.want.PageCount || got.PublicationDate != test.want.PublicationDate || got.ISBN != test.want.ISBN || got.DOI != test.want.DOI || got.CoverImageURL != test.want.CoverImageURL || got.Description != test.want.Description {
			t.Fatalf("request %s: got %+v, want %+v", test.path, got, test.want)
		}
	}
}

func TestMetadataLookupErrors(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer provider.Close()
	lookup := newMetadataLookup()
	lookup.openURL = provider.URL
	for _, test := range []struct {
		path string
		want int
	}{
		{"/?mode=edition&q=%2Fbooks%2F..%2Fsecret", http.StatusBadRequest},
		{"/?mode=isbn&q=not-an-isbn", http.StatusBadRequest},
		{"/?mode=title&q=book", http.StatusTooManyRequests},
	} {
		recorder := httptest.NewRecorder()
		lookup.serveHTTP(recorder, httptest.NewRequest(http.MethodGet, test.path, nil))
		if recorder.Code != test.want {
			t.Fatalf("request %s: status = %d, want %d", test.path, recorder.Code, test.want)
		}
	}

}

func TestMetadataLookupEditionsAndMissingDOI(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/works/OL1W/editions.json":
			if r.URL.Query().Get("offset") != "20" {
				t.Errorf("offset = %q, want 20", r.URL.Query().Get("offset"))
			}
			fmt.Fprint(w, `{"entries":[{"key":"/books/OL2M","title":"Other edition","publish_date":"2022","number_of_pages":150,"isbn_10":["0618968636"]}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()
	lookup := newMetadataLookup()
	lookup.openURL, lookup.crossURL = provider.URL, provider.URL
	recorder := httptest.NewRecorder()
	lookup.serveHTTP(recorder, httptest.NewRequest(http.MethodGet, "/?mode=editions&q=%2Fworks%2FOL1W&offset=20", nil))
	var results []metadataResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &results); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != http.StatusOK || len(results) != 1 || results[0].PageCount != 150 || results[0].PublicationDate != "" || results[0].PublicationLabel != "2022" || results[0].ISBN != "0618968636" {
		t.Fatalf("unexpected editions: status=%d results=%+v", recorder.Code, results)
	}
	recorder = httptest.NewRecorder()
	lookup.serveHTTP(recorder, httptest.NewRequest(http.MethodGet, "/?mode=doi&q=10.1234%2Fmissing", nil))
	if recorder.Code != http.StatusOK || strings.TrimSpace(recorder.Body.String()) != "[]" {
		t.Fatalf("missing DOI: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}
