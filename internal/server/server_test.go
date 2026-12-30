package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/save-the-world-org/travel-goggles/internal/airports"
	"github.com/save-the-world-org/travel-goggles/internal/osmmap"
)

func handler(t *testing.T) http.Handler {
	t.Helper()
	return handlerWith(t, Features{})
}

func handlerWith(t *testing.T, f Features) http.Handler {
	t.Helper()
	return handlerOpts(t, Options{Features: f})
}

func handlerOpts(t *testing.T, o Options) http.Handler {
	t.Helper()
	all, err := airports.Load()
	if err != nil {
		t.Fatal(err)
	}
	ui := fstest.MapFS{
		"index.html": {Data: []byte(`<meta name="mrbd-web-app-capable" content="yes">`)},
		".well-known/meta-wearables-manifest.json": {Data: []byte(`{"version":1,"name":"Travel Goggles"}`)},
	}
	o.Version, o.UI, o.Log = "test", ui, slog.New(slog.NewJSONHandler(io.Discard, nil))
	return New(o, all)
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
	if _, body := get(t, handlerWith(t, Features{OpenMap: true}), "/v1/features"); !strings.Contains(body, `"openMap":true`) {
		t.Fatalf("with OPEN_MAP on, GET /v1/features = %s", body)
	}
	if _, body := get(t, handlerWith(t, Features{}), "/v1/features"); !strings.Contains(body, `"openMap":false`) {
		t.Fatalf("with OPEN_MAP off, GET /v1/features = %s", body)
	}
	if _, body := get(t, handlerWith(t, Features{WalkingView: true}), "/v1/features"); !strings.Contains(body, `"walkingView":true`) {
		t.Fatalf("with WALKING_VIEW on, GET /v1/features = %s", body)
	}
	if _, body := get(t, handlerWith(t, Features{}), "/v1/features"); !strings.Contains(body, `"walkingView":false`) {
		t.Fatalf("with WALKING_VIEW off, GET /v1/features = %s", body)
	}
	if _, body := get(t, handlerWith(t, Features{TurnByLocation: true}), "/v1/features"); !strings.Contains(body, `"turnByLocation":true`) {
		t.Fatalf("with TURN_BY_LOCATION on, GET /v1/features = %s", body)
	}
	if _, body := get(t, handlerWith(t, Features{}), "/v1/features"); !strings.Contains(body, `"turnByLocation":false`) {
		t.Fatalf("with TURN_BY_LOCATION off, GET /v1/features = %s", body)
	}
	if _, body := get(t, handlerWith(t, Features{WaitingView: true}), "/v1/features"); !strings.Contains(body, `"waitingView":true`) {
		t.Fatalf("with WAITING_VIEW on, GET /v1/features = %s", body)
	}
	if _, body := get(t, handlerWith(t, Features{}), "/v1/features"); !strings.Contains(body, `"waitingView":false`) {
		t.Fatalf("with WAITING_VIEW off, GET /v1/features = %s", body)
	}
	if _, body := get(t, handlerWith(t, Features{BoardingView: true}), "/v1/features"); !strings.Contains(body, `"boardingView":true`) {
		t.Fatalf("with BOARDING_VIEW on, GET /v1/features = %s", body)
	}
	if _, body := get(t, handlerWith(t, Features{}), "/v1/features"); !strings.Contains(body, `"boardingView":false`) {
		t.Fatalf("with BOARDING_VIEW off, GET /v1/features = %s", body)
	}
	if _, body := get(t, handlerWith(t, Features{CabinOverview: true}), "/v1/features"); !strings.Contains(body, `"cabinOverview":true`) {
		t.Fatalf("with CABIN_OVERVIEW on, GET /v1/features = %s", body)
	}
	if _, body := get(t, handlerWith(t, Features{}), "/v1/features"); !strings.Contains(body, `"cabinOverview":false`) {
		t.Fatalf("with CABIN_OVERVIEW off, GET /v1/features = %s", body)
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

// fakeMap answers a map of n points without asking OpenStreetMap, or err.
type fakeMap struct {
	n   int
	err error
}

func (f fakeMap) Get(context.Context, *airports.Airport) (*osmmap.Map, error) {
	if f.err != nil {
		return nil, f.err
	}
	// A metre east or north is a millionth of a degree from 38.95, -77.45.
	m := &osmmap.Map{LatLon: func(p airports.Point) (float64, float64) { return 38.95 + p[1]/1e6, -77.45 + p[0]/1e6 }}
	// IAD has under 200 gates.
	for i := range max(1, f.n/10) {
		m.Gates = append(m.Gates, airports.Point{-1309 + float64(i), 1600})
	}
	for len(m.Outlines)*100 < f.n {
		o := airports.Outline{Name: "Concourse B"}
		for i := range 100 {
			o.Points = append(o.Points, airports.Point{-1234 + float64(i), 1234 - float64(len(m.Outlines))})
		}
		m.Outlines = append(m.Outlines, o)
	}
	return m, nil
}

func TestAirportMap(t *testing.T) {
	tests := []struct {
		name       string
		f          Features
		maps       OpenMap
		wantSource string
	}{
		{"off: the schematic", Features{}, fakeMap{n: 100}, "schematic"},
		{"on: OpenStreetMap", Features{OpenMap: true}, fakeMap{n: 100}, "openstreetmap"},
		{"on, map failing: the schematic", Features{OpenMap: true}, fakeMap{err: errors.New("down")}, "schematic"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := get(t, handlerOpts(t, Options{Features: tt.f, OpenMap: tt.maps}), "/v1/airports/IAD")
			if status != http.StatusOK {
				t.Fatalf("status %d: %s", status, body)
			}
			var got AirportDetail
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatal(err)
			}
			if got.MapSource != tt.wantSource {
				t.Fatalf("mapSource = %q, want %q", got.MapSource, tt.wantSource)
			}
			if tt.wantSource == "schematic" {
				if got.MapCredit != "" || len(got.MapGates) != 0 || len(got.Outlines) != 3 || got.Outlines[0].Name != "Main Terminal" {
					t.Fatalf("want the schematic and no credit, got %+v", got)
				}
				return
			}
			if got.MapCredit != "© OpenStreetMap contributors" || len(got.Outlines) != 1 || len(got.MapGates) != 10 {
				t.Fatalf("want the real outlines and the credit, got %+v", got)
			}
		})
	}
}

// The route's turns carry a real-world position only with TURN_BY_LOCATION and OPEN_MAP on and the map lined up.
func TestRouteTurnPositions(t *testing.T) {
	tests := []struct {
		name    string
		f       Features
		maps    OpenMap
		wantGeo bool
	}{
		{"off", Features{OpenMap: true}, fakeMap{n: 100}, false},
		{"on without the open map", Features{TurnByLocation: true}, fakeMap{n: 100}, false},
		{"on, map failing", Features{TurnByLocation: true, OpenMap: true}, fakeMap{err: errors.New("down")}, false},
		{"on, map lined up", Features{TurnByLocation: true, OpenMap: true}, fakeMap{n: 100}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := get(t, handlerOpts(t, Options{Features: tt.f, OpenMap: tt.maps}), "/v1/airports/IAD/route?from=sec-east&to=gate-b41")
			if status != http.StatusOK {
				t.Fatalf("status %d: %s", status, body)
			}
			if i := strings.Index(body, `"turns":`); i >= 0 {
				t.Logf("GET route: %d %s", status, body[i:])
			}
			if got := strings.Contains(body, `"lat":`) || strings.Contains(body, `"lon":`); got != tt.wantGeo {
				t.Fatalf("lat/lon in the answer = %v, want %v: %s", got, tt.wantGeo, body)
			}
			var r struct {
				Turns []struct {
					At       airports.Point `json:"at"`
					Lat, Lon float64
				} `json:"turns"`
			}
			if err := json.Unmarshal([]byte(body), &r); err != nil {
				t.Fatal(err)
			}
			last := r.Turns[len(r.Turns)-1]
			if last.At == (airports.Point{}) {
				t.Fatalf("arrival has no position: %+v", last)
			}
			if !tt.wantGeo {
				return
			}
			for i, tn := range r.Turns {
				if tn.Lat != 38.95+tn.At[1]/1e6 || tn.Lon != -77.45+tn.At[0]/1e6 {
					t.Errorf("turn %d at %v is %v,%v", i, tn.At, tn.Lat, tn.Lon)
				}
			}
		})
	}
}

// With OPEN_MAP on and Overpass failing, the airport falls back to the schematic and one warning says why.
func TestAirportMapFallsBackWithOneWarning(t *testing.T) {
	overpass := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusGatewayTimeout)
	}))
	defer overpass.Close()
	var logs bytes.Buffer
	h := handlerOpts(t, Options{Features: Features{OpenMap: true}, OpenMap: osmmap.New(overpass.URL, slog.New(slog.NewJSONHandler(&logs, nil)))})
	for range 3 {
		if status, body := get(t, h, "/v1/airports/IAD"); status != http.StatusOK || !strings.Contains(body, `"mapSource":"schematic"`) {
			t.Fatalf("status %d: %s", status, body)
		}
	}
	t.Logf("logged: %s", logs.String())
	if n := strings.Count(logs.String(), `"level":"WARN"`); n != 1 || !strings.Contains(logs.String(), "overpass answered 504") {
		t.Fatalf("want one warning naming the failure, logged: %s", logs.String())
	}
}

// With the map cached, the airport answers within a second and under 60 KB, even at the most outline points osmmap
// sends (2000).
func TestAirportMapSizeAndTime(t *testing.T) {
	h := handlerOpts(t, Options{Features: Features{OpenMap: true}, OpenMap: fakeMap{n: 2000}})
	for _, code := range []string{"IAD", "DFW", "BNE"} {
		start := time.Now()
		status, body := get(t, h, "/v1/airports/"+code)
		took := time.Since(start)
		t.Logf("GET /v1/airports/%s: %d, %d bytes, %s", code, status, len(body), took)
		if status != http.StatusOK || len(body) >= 60<<10 || took >= time.Second {
			t.Fatalf("%s: status %d, %d bytes, %s; want 200, under 60 KB, under 1 s", code, status, len(body), took)
		}
		if !strings.Contains(body, `"mapSource":"openstreetmap"`) || !strings.Contains(body, `"mapCredit":"© OpenStreetMap contributors"`) {
			t.Fatalf("%s: want the real map and its credit: %.300s", code, body)
		}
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
		{"/v1/airports/IAD/route?from=sec-east&to=gate-b41", 200, []string{"Take the AeroTrain to Concourse B", `"walkMetres"`, `"turns":[`, `"direction":"train"`, `"direction":"arrive"`}},
		{"/v1/airports/IAD/route?from=sec-east&to=mt-hub", 404, []string{"place mt-hub is not known"}},
		{"/v1/airports/IAD/route?from=sec-east", 422, nil},
		{"/v1/airports", 200, []string{`"code":"DFW"`, `"name":"Dallas/Fort Worth International"`}},
		{"/v1/airports/DFW", 200, []string{`"Terminal A security"`, `"Skylink, Terminal D north"`, `"kind":"station"`}},
		{"/v1/airports/DFW/gates/d20", 200, []string{`"id":"gate-d20"`, `"area":"Terminal D"`}},
		{"/v1/airports/DFW/route?from=sec-a&to=gate-d20", 200, []string{"Take the Skylink to Terminal D (about ", "Train to Terminal D, about ", `"walkMetres"`, `"direction":"arrive"`}},
		{"/v1/airports?lat=-27.4&lon=153", 200, []string{`"items":[{"code":"BNE","name":"Brisbane"`}},
		{"/v1/airports/BNE", 200, []string{`"International Terminal security"`, `"Airtrain, Domestic Terminal"`, `"kind":"checkpoint"`, `"kind":"station"`}},
		{"/v1/airports/BNE/gates/78", 200, []string{`"id":"gate-78"`, `"area":"International Terminal"`}},
		{"/v1/airports/BNE/route?from=sec-intl&to=gate-78", 200, []string{"through International Terminal security to Gate 78", `"walkMetres"`, `"direction":"arrive"`}},
		{"/v1/airports/BNE/route?from=sec-intl&to=gate-5", 200, []string{"Take the Airtrain to Domestic Terminal (about 10 min)", "Train to Domestic Terminal, about 10 min", "through Domestic Terminal security to Gate 5"}},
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
	status, body = get(t, handler(t), "/v1/airports/DFW/gates/D99")
	p = GateNotFound{}
	if err := json.Unmarshal([]byte(body), &p); err != nil {
		t.Fatal(err)
	}
	if status != http.StatusNotFound || !strings.Contains(p.Detail, "gate D99 is not known at DFW") || !slices.Contains(p.Suggestions, "D39") {
		t.Fatalf("DFW D99: status %d, problem = %+v", status, p)
	}
	status, body = get(t, handler(t), "/v1/airports/BNE/gates/99")
	p = GateNotFound{}
	if err := json.Unmarshal([]byte(body), &p); err != nil {
		t.Fatal(err)
	}
	if status != http.StatusNotFound || !strings.Contains(p.Detail, "gate 99 is not known at BNE") || !slices.Equal(p.Suggestions, []string{"91", "90", "89"}) {
		t.Fatalf("BNE 99: status %d, problem = %+v", status, p)
	}
}

// openapi.yaml is generated from the code (make openapi); this fails when the two drift.
func TestOpenAPIMatchesCode(t *testing.T) {
	all, err := airports.Load()
	if err != nil {
		t.Fatal(err)
	}
	want, err := NewAPI(http.NewServeMux(), "dev", all, Features{}, nil).OpenAPI().YAML()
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
