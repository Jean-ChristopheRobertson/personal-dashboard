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
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type nobelLaureate struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Year         int    `json:"year"`
	Category     string `json:"category"`
	Contribution string `json:"contribution"`
	PrizeURL     string `json:"prizeUrl"`
}

type nobelCatalog struct {
	StartYear int             `json:"startYear"`
	EndYear   int             `json:"endYear"`
	FetchedAt string          `json:"fetchedAt"`
	Stale     bool            `json:"stale"`
	Laureates []nobelLaureate `json:"laureates"`
}

type nobelAPIResponse struct {
	Prizes []struct {
		Year     json.Number `json:"awardYear"`
		Category struct {
			English string `json:"en"`
		} `json:"category"`
		TopMotivation struct {
			English string `json:"en"`
		} `json:"topMotivation"`
		Laureates []struct {
			ID        json.Number `json:"id"`
			KnownName struct {
				English string `json:"en"`
			} `json:"knownName"`
			FullName struct {
				English string `json:"en"`
			} `json:"fullName"`
			Name struct {
				English string `json:"en"`
			} `json:"name"`
			Motivation struct {
				English string `json:"en"`
			} `json:"motivation"`
		} `json:"laureates"`
	} `json:"nobelPrizes"`
	Meta struct {
		Count *int `json:"count"`
	} `json:"meta"`
}

type nobelBrowser struct {
	client   *http.Client
	endpoint string
	now      func() time.Time

	mu         sync.Mutex
	cached     *nobelCatalog
	expires    time.Time
	inflight   chan struct{}
	lastError  error
	retryAfter time.Time
}

func newNobelBrowser() *nobelBrowser {
	return &nobelBrowser{
		client:   &http.Client{Timeout: 15 * time.Second},
		endpoint: "https://api.nobelprize.org/2.1/nobelPrizes",
		now:      time.Now,
	}
}

var nobelCategories = map[string]string{
	"Physics":                "physics",
	"Chemistry":              "chemistry",
	"Physiology or Medicine": "medicine",
	"Economic Sciences":      "economic-sciences",
}

func (n *nobelBrowser) fetch(ctx context.Context) (nobelCatalog, error) {
	year := n.now().UTC().Year()
	params := url.Values{
		"nobelPrizeYear": {strconv.Itoa(year - 15)},
		"yearTo":         {strconv.Itoa(year)},
		"limit":          {"100"},
		"sort":           {"desc"},
	}
	laureates := make([]nobelLaureate, 0)
	latest, offset := 0, 0
	for {
		params.Set("offset", strconv.Itoa(offset))
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, n.endpoint+"?"+params.Encode(), nil)
		if err != nil {
			return nobelCatalog{}, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "personal-dashboard-library/1.0")
		resp, err := n.client.Do(req)
		if err != nil {
			return nobelCatalog{}, err
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20+1))
		closeErr := resp.Body.Close()
		if readErr != nil {
			return nobelCatalog{}, readErr
		}
		if closeErr != nil {
			return nobelCatalog{}, closeErr
		}
		if resp.StatusCode != http.StatusOK {
			return nobelCatalog{}, fmt.Errorf("Nobel API returned HTTP %d", resp.StatusCode)
		}
		if len(data) > 2<<20 {
			return nobelCatalog{}, errors.New("Nobel API response too large")
		}
		var response nobelAPIResponse
		if err := json.Unmarshal(data, &response); err != nil {
			return nobelCatalog{}, fmt.Errorf("decode Nobel API response: %w", err)
		}
		if response.Meta.Count == nil || *response.Meta.Count < 0 || *response.Meta.Count > 1000 {
			return nobelCatalog{}, errors.New("Nobel API returned an invalid result count")
		}
		if len(response.Prizes) == 0 && offset < *response.Meta.Count {
			return nobelCatalog{}, errors.New("Nobel API returned an incomplete page")
		}
		for _, prize := range response.Prizes {
			slug, included := nobelCategories[prize.Category.English]
			if !included {
				continue
			}
			awardYear, err := strconv.Atoi(string(prize.Year))
			if err != nil || awardYear < year-15 || awardYear > year {
				return nobelCatalog{}, errors.New("Nobel API returned an invalid award year")
			}
			if len(prize.Laureates) == 0 {
				return nobelCatalog{}, fmt.Errorf("Nobel API returned no laureates for %s %d", prize.Category.English, awardYear)
			}
			if awardYear > latest {
				latest = awardYear
			}
			for _, person := range prize.Laureates {
				name := strings.TrimSpace(person.KnownName.English)
				if name == "" {
					name = strings.TrimSpace(person.FullName.English)
				}
				if name == "" {
					name = strings.TrimSpace(person.Name.English)
				}
				id := string(person.ID)
				if name == "" || id == "" {
					return nobelCatalog{}, errors.New("Nobel API returned a laureate without a name or ID")
				}
				motivation := person.Motivation.English
				if motivation == "" && prize.TopMotivation.English != "" {
					motivation = "Prize motivation: " + prize.TopMotivation.English
				}
				laureates = append(laureates, nobelLaureate{
					ID: id, Name: name, Year: awardYear, Category: prize.Category.English,
					Contribution: motivation,
					PrizeURL:     fmt.Sprintf("https://www.nobelprize.org/prizes/%s/%d/summary/", slug, awardYear),
				})
			}
		}
		offset += len(response.Prizes)
		if offset >= *response.Meta.Count {
			break
		}
	}
	if latest == 0 {
		return nobelCatalog{}, errors.New("Nobel API returned no prizes in the requested period")
	}
	if latest < year-1 {
		return nobelCatalog{}, errors.New("Nobel API did not return recent prize years")
	}
	start := latest - 14
	filtered := make([]nobelLaureate, 0, len(laureates))
	for _, laureate := range laureates {
		if laureate.Year >= start {
			filtered = append(filtered, laureate)
		}
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		if filtered[i].Year != filtered[j].Year {
			return filtered[i].Year > filtered[j].Year
		}
		if filtered[i].Category != filtered[j].Category {
			return filtered[i].Category < filtered[j].Category
		}
		return filtered[i].Name < filtered[j].Name
	})
	return nobelCatalog{StartYear: start, EndYear: latest, FetchedAt: n.now().UTC().Format(time.RFC3339), Laureates: filtered}, nil
}

func (n *nobelBrowser) catalog(ctx context.Context) (nobelCatalog, error) {
	for {
		n.mu.Lock()
		if n.cached != nil && n.now().Before(n.expires) {
			result := *n.cached
			n.mu.Unlock()
			return result, nil
		}
		if n.lastError != nil && n.now().Before(n.retryAfter) {
			err := n.lastError
			n.mu.Unlock()
			return nobelCatalog{}, err
		}
		if n.inflight != nil {
			wait := n.inflight
			n.mu.Unlock()
			select {
			case <-wait:
				continue
			case <-ctx.Done():
				return nobelCatalog{}, ctx.Err()
			}
		}
		wait := make(chan struct{})
		n.inflight = wait
		n.mu.Unlock()

		fetchCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		result, err := n.fetch(fetchCtx)
		cancel()

		n.mu.Lock()
		if err == nil {
			n.cached = &result
			n.expires = n.now().Add(24 * time.Hour)
			n.lastError = nil
		} else if n.cached != nil && ctx.Err() == nil {
			slog.Warn("Nobel API unavailable; serving cached catalog", "error", err)
			result = *n.cached
			result.Stale = true
			n.cached = &result
			err = nil
			n.expires = n.now().Add(5 * time.Minute)
		} else if ctx.Err() == nil {
			n.lastError = err
			n.retryAfter = n.now().Add(time.Minute)
		}
		n.inflight = nil
		close(wait)
		n.mu.Unlock()
		return result, err
	}
}

func (n *nobelBrowser) serveHTTP(w http.ResponseWriter, r *http.Request) {
	catalog, err := n.catalog(r.Context())
	if err != nil {
		slog.Error("fetch Nobel laureates", "error", err)
		http.Error(w, `{"error":"Nobel Prize data is unavailable. Please try again later."}`, http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(catalog); err != nil {
		slog.Error("write Nobel catalog", "error", err)
	}
}
