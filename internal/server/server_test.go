package server

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/save-the-world-org/travel-goggles/internal/airports"
)

func handler(t *testing.T) http.Handler {
	t.Helper()
	return handlerWith(t, Features{})
}

func handlerWith(t *testing.T, f Features) http.Handler {
	t.Helper()
	all, err := airports.Load()
	if err != nil {
		t.Fatal(err)
	}
	ui := fstest.MapFS{
		"index.html": {Data: []byte(`<meta name="mrbd-web-app-capable" content="yes">`)},
		".well-known/meta-wearables-manifest.json": {Data: []byte(`{"version":1,"name":"Travel Goggles"}`)},
	}
	return New(Options{Version: "test", UI: ui, Log: slog.New(slog.NewJSONHandler(io.Discard, nil)), Features: f}, all)
}

func TestFeatures(t *testing.T) {
	tests := []struct {
		name string
		f    Features
		want bool
	}{
		{"off by default", Features{}, false},
		{"trip card on", Features{TripCard: true}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := get(t, handlerWith(t, tt.f), "/v1/features")
			if status != http.StatusOK {
				t.Fatalf("status %d: %s", status, body)
			}
			t.Logf("GET /v1/features: %d %s", status, body)
			var got Features
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatal(err)
			}
			if got.TripCard != tt.want {
				t.Fatalf("body = %s, want tripCard %v", body, tt.want)
			}
		})
	}
}

func get(t *testing.T, h http.Handler, path string) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec.Code, rec.Body.String()
}

func TestEndpoints(t *testing.T) {
	h := handler(t)
	tests := []struct {
		path   string
		status int
		has    []string
	}{
		{"/", 200, []string{"mrbd-web-app-capable"}},
		{"/.well-known/meta-wearables-manifest.json", 200, []string{`"name":"Travel Goggles"`}},
		{"/v1/airports", 200, []string{`"code":"IAD"`}},
		{"/v1/airports/iad", 200, []string{`"Main Terminal security (East)"`, `"outlines"`}},
		{"/v1/airports/XXX", 404, []string{"airport XXX is not covered"}},
		{"/v1/airports/IAD/gates/b41", 200, []string{`"id":"gate-b41"`}},
		{"/v1/airports/IAD/route?from=sec-east&to=gate-b41", 200, []string{"Take the AeroTrain to Concourse B", `"walkMetres"`}},
		{"/v1/airports/IAD/route?from=sec-east&to=mt-hub", 404, []string{"place mt-hub is not known"}},
		{"/v1/airports/IAD/route?from=sec-east", 422, nil},
		{"/metrics", 200, []string{`travel_goggles_build_info{version="test"} 1`}},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			status, body := get(t, h, tt.path)
			if status != tt.status {
				t.Fatalf("status %d, want %d: %s", status, tt.status, body)
			}
			for _, s := range tt.has {
				if !strings.Contains(body, s) {
					t.Errorf("body lacks %s: %s", s, body)
				}
			}
		})
	}
}

func TestUnknownGateSuggests(t *testing.T) {
	status, body := get(t, handler(t), "/v1/airports/IAD/gates/Z99")
	if status != http.StatusNotFound {
		t.Fatalf("status %d: %s", status, body)
	}
	var p GateNotFound
	if err := json.Unmarshal([]byte(body), &p); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.Detail, "gate Z99 is not known at IAD") || len(p.Suggestions) == 0 || !slices.Contains(p.Suggestions, "B69") {
		t.Fatalf("problem = %+v", p)
	}
}

// openapi.yaml is generated from the code (make openapi); this fails when the two drift.
func TestOpenAPIMatchesCode(t *testing.T) {
	all, err := airports.Load()
	if err != nil {
		t.Fatal(err)
	}
	want, err := NewAPI(http.NewServeMux(), "dev", all, Features{}).OpenAPI().YAML()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatal("openapi.yaml is out of date: run make openapi")
	}
}
