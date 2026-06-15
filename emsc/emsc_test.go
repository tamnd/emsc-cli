package emsc

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const sampleGeoJSON = `{
  "type": "FeatureCollection",
  "features": [
    {
      "type": "Feature",
      "id": "20230131_0000095",
      "geometry": {"type": "Point", "coordinates": [125.87, 7.08, 10.0]},
      "properties": {
        "lastupdate": "2023-01-31T20:10:00.0Z",
        "magtype": "mb",
        "evtype": "ke",
        "lon": 125.87,
        "auth": "EMSC",
        "lat": 7.08,
        "depth": 10.0,
        "mag": 5.0,
        "time": "2023-01-31T20:04:35.0Z",
        "source_id": "123",
        "source_catalog": "EMSC-RTS",
        "flynn_region": "PHILIPPINE ISLANDS REGION",
        "unid": "20230131_0000095"
      }
    },
    {
      "type": "Feature",
      "id": "20230201_0000012",
      "geometry": {"type": "Point", "coordinates": [36.21, 38.51, 7.0]},
      "properties": {
        "lastupdate": "2023-02-01T10:00:00.0Z",
        "magtype": "Mw",
        "evtype": "ke",
        "lon": 36.21,
        "auth": "EMSC",
        "lat": 38.51,
        "depth": 7.0,
        "mag": 7.8,
        "time": "2023-02-01T01:17:35.0Z",
        "source_id": "456",
        "source_catalog": "EMSC-RTS",
        "flynn_region": "TURKEY",
        "unid": "20230201_0000012"
      }
    }
  ]
}`

const sampleCountXML = `<?xml version="1.0"?><Counts><Events>1510843</Events></Counts>`

func TestSearchEvents(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(sampleGeoJSON))
	}))
	defer srv.Close()

	c := NewClientAt(srv.URL)
	c.cfg.Rate = 0

	events, err := c.SearchEventsAt(context.Background(), srv.URL, 0, 0, "", "", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("len(events) = %d, want 2", len(events))
	}
	first := events[0]
	if first.ID != "20230131_0000095" {
		t.Errorf("ID = %q, want 20230131_0000095", first.ID)
	}
	if first.Magnitude != 5.0 {
		t.Errorf("Magnitude = %v, want 5.0", first.Magnitude)
	}
	if !strings.Contains(first.Region, "PHILIPPINE") {
		t.Errorf("Region = %q, want to contain PHILIPPINE", first.Region)
	}
}

func TestGetCount(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(sampleCountXML))
	}))
	defer srv.Close()

	c := NewClientAt(srv.URL)
	c.cfg.Rate = 0

	count, err := c.GetCountAt(context.Background(), srv.URL, 1)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1510843 {
		t.Errorf("count = %d, want 1510843", count)
	}
}

func TestRetryOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(sampleGeoJSON))
	}))
	defer srv.Close()

	c := NewClientAt(srv.URL)
	c.cfg.Rate = 0
	c.cfg.Retries = 5

	start := time.Now()
	events, err := c.SearchEventsAt(context.Background(), srv.URL, 0, 0, "", "", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) == 0 {
		t.Error("expected events after recovery")
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

func TestBackoff(t *testing.T) {
	if got := backoff(1); got != 500*time.Millisecond {
		t.Errorf("backoff(1) = %v, want 500ms", got)
	}
	if got := backoff(10); got != 5*time.Second {
		t.Errorf("backoff(10) = %v, want 5s", got)
	}
}
