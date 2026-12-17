package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type metadataResult struct {
	Title            string `json:"title"`
	Authors          string `json:"authors"`
	Publisher        string `json:"publisher"`
	PublicationDate  string `json:"publicationDate"`
	PublicationLabel string `json:"publicationLabel"`
	ISBN             string `json:"isbn"`
	DOI              string `json:"doi"`
	URL              string `json:"url"`
	PageCount        int    `json:"pageCount"`
	CoverImageURL    string `json:"coverImageUrl"`
	Description      string `json:"description"`
	EditionKey       string `json:"editionKey"`
	WorkKey          string `json:"workKey"`
	Source           string `json:"source"`
}

type metadataCacheEntry struct {
	data    []byte
	expires time.Time
}

type metadataLookup struct {
	client    *http.Client
	openURL   string
	crossURL  string
	mu        sync.Mutex
	cache     map[string]metadataCacheEntry
	nextFetch time.Time
}

func newMetadataLookup() *metadataLookup {
	return &metadataLookup{
		client:   &http.Client{Timeout: 10 * time.Second},
		openURL:  "https://openlibrary.org",
		crossURL: "https://api.crossref.org",
		cache:    make(map[string]metadataCacheEntry),
	}
}

var (
	openWorkKey    = regexp.MustCompile(`^/works/OL[0-9]+W$`)
	openEditionKey = regexp.MustCompile(`^/books/OL[0-9]+M$`)
	isbnPattern    = regexp.MustCompile(`^(?:[0-9]{9}[0-9X]|[0-9]{13})$`)
	doiPattern     = regexp.MustCompile(`(?i)^10\.[0-9]{4,9}/\S+$`)
)

type providerError struct {
	status int
}

func (e providerError) Error() string {
	return fmt.Sprintf("metadata provider returned HTTP %d", e.status)
}

var errMetadataBusy = errors.New("metadata lookup queue is full")

func (m *metadataLookup) fetch(ctx context.Context, address string, result any) error {
	m.mu.Lock()
	if entry, ok := m.cache[address]; ok && time.Now().Before(entry.expires) {
		m.mu.Unlock()
		return json.Unmarshal(entry.data, result)
	}
	wait := time.Until(m.nextFetch)
	if wait < 0 {
		wait = 0
	}
	if wait > 8*time.Second {
		m.mu.Unlock()
		return errMetadataBusy
	}
	m.nextFetch = time.Now().Add(wait + time.Second)
	m.mu.Unlock()

	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "personal-dashboard-library/1.0")
	req.Header.Set("Accept", "application/json")
	resp, err := m.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return providerError{status: resp.StatusCode}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20+1))
	if err != nil {
		return err
	}
	if len(data) > 2<<20 {
		return errors.New("metadata response too large")
	}
	if err := json.Unmarshal(data, result); err != nil {
		return fmt.Errorf("decode metadata response: %w", err)
	}
	m.mu.Lock()
	if len(m.cache) >= 100 {
		clear(m.cache)
	}
	m.cache[address] = metadataCacheEntry{data: data, expires: time.Now().Add(15 * time.Minute)}
	m.mu.Unlock()
	return nil
}

type openEdition struct {
	Key         string          `json:"key"`
	Title       string          `json:"title"`
	Publishers  []string        `json:"publishers"`
	PublishDate string          `json:"publish_date"`
	Pages       int             `json:"number_of_pages"`
	ISBN10      []string        `json:"isbn_10"`
	ISBN13      []string        `json:"isbn_13"`
	Covers      []int           `json:"covers"`
	Description json.RawMessage `json:"description"`
}

func first(values []string) string {
	if len(values) > 0 {
		return values[0]
	}
	return ""
}

func exactDate(value string) string {
	for _, layout := range []string{"2006-01-02", "January 2, 2006", "Jan 2, 2006", "2 January 2006", "2 Jan 2006"} {
		if date, err := time.Parse(layout, strings.TrimSpace(value)); err == nil {
			return date.Format("2006-01-02")
		}
	}
	return ""
}

func editionResult(e openEdition) metadataResult {
	r := metadataResult{
		Title: e.Title, Publisher: first(e.Publishers), PublicationDate: exactDate(e.PublishDate), PublicationLabel: e.PublishDate,
		ISBN: first(e.ISBN13), PageCount: e.Pages, EditionKey: e.Key, Source: "Open Library",
	}
	if r.ISBN == "" {
		r.ISBN = first(e.ISBN10)
	}
	if openEditionKey.MatchString(e.Key) {
		r.URL = "https://openlibrary.org" + e.Key
	}
	if len(e.Covers) > 0 && e.Covers[0] > 0 {
		r.CoverImageURL = fmt.Sprintf("https://covers.openlibrary.org/b/id/%d-L.jpg", e.Covers[0])
	}
	if len(e.Description) > 0 {
		if err := json.Unmarshal(e.Description, &r.Description); err != nil {
			var description struct {
				Value string `json:"value"`
			}
			if json.Unmarshal(e.Description, &description) == nil {
				r.Description = description.Value
			}
		}
	}
	return r
}

func (m *metadataLookup) serveHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	query := r.URL.Query()
	mode := query.Get("mode")
	value := strings.TrimSpace(query.Get("q"))
	author := strings.TrimSpace(query.Get("author"))
	if len(value) > 200 || len(author) > 200 {
		http.Error(w, `{"error":"Lookup query is too long"}`, http.StatusBadRequest)
		return
	}
	results := make([]metadataResult, 0)
	var err error
	switch mode {
	case "title", "isbn":
		params := url.Values{"fields": {"key,title,author_name,editions,editions.key,editions.title,editions.isbn,editions.publisher,editions.publish_date,editions.cover_i"}, "limit": {"10"}}
		if mode == "isbn" {
			value = strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(value))
			if !isbnPattern.MatchString(value) {
				http.Error(w, `{"error":"Enter a valid ISBN-10 or ISBN-13"}`, http.StatusBadRequest)
				return
			}
			params.Set("isbn", value)
		} else {
			if value == "" {
				http.Error(w, `{"error":"Enter a title"}`, http.StatusBadRequest)
				return
			}
			params.Set("title", value)
			if author != "" {
				params.Set("author", author)
			}
		}
		var response struct {
			Docs []struct {
				Key      string   `json:"key"`
				Title    string   `json:"title"`
				Authors  []string `json:"author_name"`
				Editions struct {
					Docs []struct {
						Key         string   `json:"key"`
						Title       string   `json:"title"`
						ISBN        []string `json:"isbn"`
						Publisher   []string `json:"publisher"`
						PublishDate []string `json:"publish_date"`
						Cover       int      `json:"cover_i"`
					} `json:"docs"`
				} `json:"editions"`
			} `json:"docs"`
		}
		err = m.fetch(r.Context(), m.openURL+"/search.json?"+params.Encode(), &response)
		if err == nil {
			for _, work := range response.Docs {
				if len(work.Editions.Docs) == 0 {
					continue
				}
				edition := work.Editions.Docs[0]
				result := metadataResult{
					Title: edition.Title, Authors: strings.Join(work.Authors, ", "), Publisher: first(edition.Publisher),
					PublicationDate: exactDate(first(edition.PublishDate)), ISBN: first(edition.ISBN),
					PublicationLabel: first(edition.PublishDate),
					EditionKey:       edition.Key, WorkKey: work.Key, Source: "Open Library",
				}
				if result.Title == "" {
					result.Title = work.Title
				}
				if mode == "isbn" {
					found := false
					for _, isbn := range edition.ISBN {
						if strings.EqualFold(isbn, value) {
							found = true
							break
						}
					}
					if !found {
						continue
					}
					result.ISBN = value
				}
				if edition.Cover > 0 {
					result.CoverImageURL = fmt.Sprintf("https://covers.openlibrary.org/b/id/%d-L.jpg", edition.Cover)
				}
				results = append(results, result)
			}
		}
	case "editions":
		if !openWorkKey.MatchString(value) {
			http.Error(w, `{"error":"Invalid Open Library work"}`, http.StatusBadRequest)
			return
		}
		var response struct {
			Entries []openEdition `json:"entries"`
		}
		offset := 0
		if query.Get("offset") != "" {
			offset, err = strconv.Atoi(query.Get("offset"))
			if err != nil || offset < 0 || offset > 10000 {
				http.Error(w, `{"error":"Invalid editions offset"}`, http.StatusBadRequest)
				return
			}
		}
		err = m.fetch(r.Context(), m.openURL+value+"/editions.json?"+url.Values{"limit": {"20"}, "offset": {strconv.Itoa(offset)}}.Encode(), &response)
		if err == nil {
			for _, edition := range response.Entries {
				result := editionResult(edition)
				result.WorkKey = value
				results = append(results, result)
			}
		}
	case "edition":
		if !openEditionKey.MatchString(value) {
			http.Error(w, `{"error":"Invalid Open Library edition"}`, http.StatusBadRequest)
			return
		}
		var edition openEdition
		err = m.fetch(r.Context(), m.openURL+value+".json", &edition)
		if err == nil {
			results = append(results, editionResult(edition))
		}
	case "doi":
		value = strings.TrimPrefix(strings.TrimPrefix(value, "https://doi.org/"), "http://doi.org/")
		if !doiPattern.MatchString(value) || len(value) > 200 {
			http.Error(w, `{"error":"Enter a valid DOI"}`, http.StatusBadRequest)
			return
		}
		var response struct {
			Message struct {
				Title     []string `json:"title"`
				DOI       string   `json:"DOI"`
				URL       string   `json:"URL"`
				Publisher string   `json:"publisher"`
				ISBN      []string `json:"ISBN"`
				Author    []struct {
					Given  string `json:"given"`
					Family string `json:"family"`
					Name   string `json:"name"`
				} `json:"author"`
				Published struct {
					DateParts [][]int `json:"date-parts"`
				} `json:"published"`
			} `json:"message"`
		}
		err = m.fetch(r.Context(), m.crossURL+"/works/"+url.PathEscape(value), &response)
		if err == nil {
			work := response.Message
			result := metadataResult{Title: first(work.Title), DOI: work.DOI, URL: work.URL, Publisher: work.Publisher, ISBN: first(work.ISBN), Source: "Crossref"}
			var authors []string
			for _, author := range work.Author {
				name := strings.TrimSpace(author.Given + " " + author.Family)
				if name == "" {
					name = author.Name
				}
				if name != "" {
					authors = append(authors, name)
				}
			}
			result.Authors = strings.Join(authors, ", ")
			if len(work.Published.DateParts) > 0 && len(work.Published.DateParts[0]) == 3 {
				parts := work.Published.DateParts[0]
				result.PublicationDate = exactDate(fmt.Sprintf("%04d-%02d-%02d", parts[0], parts[1], parts[2]))
			}
			results = append(results, result)
		}
	default:
		http.Error(w, `{"error":"Invalid lookup mode"}`, http.StatusBadRequest)
		return
	}
	if err != nil {
		var provider providerError
		if errors.As(err, &provider) && provider.status == http.StatusNotFound {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(results)
			return
		}
		slog.Error("metadata lookup failed", "error", err)
		status := http.StatusBadGateway
		message := "Metadata provider unavailable. Please try again or enter details manually."
		if errors.Is(err, errMetadataBusy) || (errors.As(err, &provider) && provider.status == http.StatusTooManyRequests) {
			status = http.StatusTooManyRequests
			message = "Metadata provider rate limit reached. Please try again later."
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(results)
}
