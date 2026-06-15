// Package emsc is the library behind the emsc command line:
// the HTTP client, request shaping, and the typed data models for the
// EMSC FDSN event web service at seismicportal.eu.
//
// The Client sets a real User-Agent, paces requests so a busy session stays
// polite, and retries transient failures (429 and 5xx). Build your endpoint
// calls on top of it.
package emsc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"
)

// Host is the site this client talks to.
const Host = "www.seismicportal.eu"

// BaseURL is the root every request is built from.
const BaseURL = "https://www.seismicportal.eu/fdsnws/event/1"

// Config holds client settings.
type Config struct {
	BaseURL   string
	Rate      time.Duration
	Retries   int
	Timeout   time.Duration
	UserAgent string
}

// DefaultConfig returns sensible defaults.
func DefaultConfig() Config {
	return Config{
		BaseURL:   BaseURL,
		Rate:      500 * time.Millisecond,
		Retries:   3,
		Timeout:   30 * time.Second,
		UserAgent: "emsc-cli/0.1.0 (github.com/tamnd/emsc-cli)",
	}
}

// Client talks to the EMSC FDSN event web service over HTTP.
type Client struct {
	cfg  Config
	http *http.Client
	last time.Time
}

// NewClient returns a Client with DefaultConfig.
func NewClient() *Client {
	cfg := DefaultConfig()
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

// NewClientAt returns a Client with a custom base URL, useful for tests.
func NewClientAt(baseURL string) *Client {
	cfg := DefaultConfig()
	cfg.BaseURL = baseURL
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

// --- wire types (unexported) ---

type wireProperties struct {
	LastUpdate    string  `json:"lastupdate"`
	MagType       string  `json:"magtype"`
	EvType        string  `json:"evtype"`
	Lon           float64 `json:"lon"`
	Auth          string  `json:"auth"`
	Lat           float64 `json:"lat"`
	Depth         float64 `json:"depth"`
	Mag           float64 `json:"mag"`
	Time          string  `json:"time"`
	SourceID      string  `json:"source_id"`
	SourceCatalog string  `json:"source_catalog"`
	FlynnRegion   string  `json:"flynn_region"`
	UnID          string  `json:"unid"`
}

type wireFeature struct {
	Type       string         `json:"type"`
	ID         string         `json:"id"`
	Properties wireProperties `json:"properties"`
}

type wireFeatureCollection struct {
	Type     string        `json:"type"`
	Features []wireFeature `json:"features"`
}

// --- public types ---

// Event is one seismic event from the EMSC catalogue.
type Event struct {
	ID            string  `json:"id"             kit:"id"` // = unid
	Time          string  `json:"time,omitempty"`
	Magnitude     float64 `json:"magnitude,omitempty"`
	MagType       string  `json:"mag_type,omitempty"`
	Depth         float64 `json:"depth_km,omitempty"`
	Latitude      float64 `json:"latitude,omitempty"`
	Longitude     float64 `json:"longitude,omitempty"`
	Region        string  `json:"region,omitempty"`
	Auth          string  `json:"auth,omitempty"`
	EventType     string  `json:"event_type,omitempty"`
	SourceCatalog string  `json:"source_catalog,omitempty"`
}

// EventCount is the output type for the count operation.
type EventCount struct {
	Total int `json:"total"`
}

// --- client methods ---

var countRE = regexp.MustCompile(`<Events>(\d+)</Events>`)

// SearchEvents queries /query with the given filters and returns matching events.
func (c *Client) SearchEvents(ctx context.Context, minMag, maxMag float64, startTime, endTime string, limit, offset int) ([]*Event, error) {
	return c.SearchEventsAt(ctx, c.cfg.BaseURL, minMag, maxMag, startTime, endTime, limit, offset)
}

// SearchEventsAt is like SearchEvents but uses a custom base URL; useful for tests.
func (c *Client) SearchEventsAt(ctx context.Context, baseURL string, minMag, maxMag float64, startTime, endTime string, limit, offset int) ([]*Event, error) {
	q := url.Values{}
	q.Set("format", "json")
	q.Set("limit", strconv.Itoa(limit))
	q.Set("offset", strconv.Itoa(offset))
	if minMag > 0 {
		q.Set("minmag", strconv.FormatFloat(minMag, 'f', -1, 64))
	}
	if maxMag > 0 {
		q.Set("maxmag", strconv.FormatFloat(maxMag, 'f', -1, 64))
	}
	if startTime != "" {
		q.Set("starttime", startTime)
	}
	if endTime != "" {
		q.Set("endtime", endTime)
	}

	endpoint := baseURL + "/query?" + q.Encode()
	body, err := c.get(ctx, endpoint)
	if err != nil {
		return nil, err
	}

	var fc wireFeatureCollection
	if err := json.Unmarshal(body, &fc); err != nil {
		return nil, fmt.Errorf("decode events: %w", err)
	}

	events := make([]*Event, 0, len(fc.Features))
	for _, f := range fc.Features {
		p := f.Properties
		id := p.UnID
		if id == "" {
			id = f.ID
		}
		events = append(events, &Event{
			ID:            id,
			Time:          p.Time,
			Magnitude:     p.Mag,
			MagType:       p.MagType,
			Depth:         p.Depth,
			Latitude:      p.Lat,
			Longitude:     p.Lon,
			Region:        p.FlynnRegion,
			Auth:          p.Auth,
			EventType:     p.EvType,
			SourceCatalog: p.SourceCatalog,
		})
	}
	return events, nil
}

// GetCount returns the total number of events matching minMag.
func (c *Client) GetCount(ctx context.Context, minMag float64) (int, error) {
	return c.GetCountAt(ctx, c.cfg.BaseURL, minMag)
}

// GetCountAt is like GetCount but uses a custom base URL; useful for tests.
func (c *Client) GetCountAt(ctx context.Context, baseURL string, minMag float64) (int, error) {
	q := url.Values{}
	if minMag > 0 {
		q.Set("minmag", strconv.FormatFloat(minMag, 'f', -1, 64))
	}
	endpoint := baseURL + "/count?" + q.Encode()
	body, err := c.get(ctx, endpoint)
	if err != nil {
		return 0, err
	}

	m := countRE.FindSubmatch(body)
	if m == nil {
		return 0, fmt.Errorf("count: unexpected response: %s", body)
	}
	n, err := strconv.Atoi(string(m[1]))
	if err != nil {
		return 0, fmt.Errorf("count: parse %q: %w", m[1], err)
	}
	return n, nil
}

// --- low-level HTTP ---

func (c *Client) get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", rawURL, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

func (c *Client) pace() {
	if c.cfg.Rate <= 0 {
		return
	}
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}
