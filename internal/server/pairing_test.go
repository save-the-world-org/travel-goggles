package server

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/save-the-world-org/travel-goggles/internal/airports"
	"github.com/save-the-world-org/travel-goggles/internal/pairing"
)

func do(t *testing.T, h http.Handler, method, path, body string, header map[string]string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func pair(t *testing.T, h http.Handler) NewPairing {
	t.Helper()
	status, body := do(t, h, http.MethodPost, "/v1/pairings", "", nil)
	if status != http.StatusCreated {
		t.Fatalf("POST /v1/pairings: %d %s", status, body)
	}
	var p NewPairing
	if err := json.Unmarshal([]byte(body), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPairingsOffAnswer404(t *testing.T) {
	h := handler(t)
	status, body := get(t, h, "/v1/features")
	if !strings.Contains(body, `"phoneLocation":false`) {
		t.Fatalf("features %d %s, want phoneLocation false", status, body)
	}
	tests := []struct{ method, path, body string }{
		{http.MethodPost, "/v1/pairings", ""},
		{http.MethodPut, "/v1/pairings/ABCDEF/position", `{"lat":38.9531,"lon":-77.4565,"accuracy":10}`},
		{http.MethodDelete, "/v1/pairings/ABCDEF/position", ""},
		{http.MethodGet, "/v1/pairing/position", ""},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			status, body := do(t, h, tt.method, tt.path, tt.body, map[string]string{"X-Pairing-Token": "x"})
			if status != http.StatusNotFound || !strings.Contains(body, "PHONE_LOCATION") {
				t.Fatalf("%d %s, want 404 naming PHONE_LOCATION", status, body)
			}
		})
	}
}

func TestPairingRelay(t *testing.T) {
	h := handlerWith(t, Features{PhoneLocation: true})
	p := pair(t, h)
	t.Logf("POST /v1/pairings: code %s, a %d-character token, expires %s", p.Code, len(p.Token), p.ExpiresAt)
	if len(p.Code) != 6 || len(p.Token) != 32 {
		t.Fatalf("pairing %+v", p)
	}
	put := `{"lat":38.9531,"lon":-77.4565,"accuracy":12}`
	tok := map[string]string{"X-Pairing-Token": p.Token}
	steps := []struct {
		name, method, path, body string
		header                   map[string]string
		status                   int
		has                      string
	}{
		{"nothing shared yet", http.MethodGet, "/v1/pairing/position", "", tok, 404, "not sharing"},
		{"phone shares", http.MethodPut, "/v1/pairings/" + p.Code + "/position", put, nil, 204, ""},
		{"glasses read it", http.MethodGet, "/v1/pairing/position", "", tok, 200, `"lat":38.9531`},
		{"no token", http.MethodGet, "/v1/pairing/position", "", nil, 401, "X-Pairing-Token"},
		{"the code as the token", http.MethodGet, "/v1/pairing/position", "", map[string]string{"X-Pairing-Token": p.Code}, 401, "code alone"},
		{"latitude past 90", http.MethodPut, "/v1/pairings/" + p.Code + "/position", `{"lat":91,"lon":0,"accuracy":1}`, nil, 422, "lat"},
		{"longitude past 180", http.MethodPut, "/v1/pairings/" + p.Code + "/position", `{"lat":0,"lon":-181,"accuracy":1}`, nil, 422, "lon"},
		{"negative accuracy", http.MethodPut, "/v1/pairings/" + p.Code + "/position", `{"lat":0,"lon":0,"accuracy":-1}`, nil, 422, "accuracy"},
		{"unknown code", http.MethodPut, "/v1/pairings/ZZZZZZ/position", put, nil, 404, "not open"},
		{"phone stops", http.MethodDelete, "/v1/pairings/" + p.Code + "/position", "", nil, 204, ""},
		{"glasses see it off", http.MethodGet, "/v1/pairing/position", "", tok, 404, "not sharing"},
		{"stop an unknown code", http.MethodDelete, "/v1/pairings/ZZZZZZ/position", "", nil, 404, "not open"},
	}
	for _, s := range steps {
		status, body := do(t, h, s.method, s.path, s.body, s.header)
		t.Logf("%s: %s %s: %d %s", s.name, s.method, s.path, status, body)
		if status != s.status || !strings.Contains(body, s.has) {
			t.Fatalf("%s: %d %s, want %d with %q", s.name, status, body, s.status, s.has)
		}
	}
}

// The request log records the path, so the position and the token must never be in one.
func TestRequestLogHoldsNoPositionOrToken(t *testing.T) {
	all, err := airports.Load()
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	h := New(Options{Version: "test", UI: fstest.MapFS{}, Log: slog.New(slog.NewJSONHandler(&logs, nil)),
		Features: Features{PhoneLocation: true}}, all)
	p := pair(t, h)
	do(t, h, http.MethodPut, "/v1/pairings/"+p.Code+"/position", `{"lat":38.9531,"lon":-77.4565,"accuracy":12}`, nil)
	do(t, h, http.MethodGet, "/v1/pairing/position", "", map[string]string{"X-Pairing-Token": p.Token})
	do(t, h, http.MethodGet, "/v1/airports?lat=38.9531&lon=-77.4565", "", nil)
	_, metrics := get(t, h, "/metrics")
	for name, out := range map[string]string{"log": logs.String(), "metrics": metrics} {
		for _, secret := range []string{"38.9531", "77.4565", p.Token} {
			if strings.Contains(out, secret) {
				t.Errorf("the %s holds %s:\n%s", name, secret, out)
			}
		}
	}
	if !strings.Contains(logs.String(), `"route":"GET /v1/pairing/position"`) {
		t.Fatalf("the log lacks the pairing call:\n%s", logs.String())
	}
}

func TestCreatePairingAnswers503WhenFull(t *testing.T) {
	h := handlerWith(t, Features{PhoneLocation: true})
	for range pairing.MaxOpen {
		pair(t, h)
	}
	status, body := do(t, h, http.MethodPost, "/v1/pairings", "", nil)
	if status != http.StatusServiceUnavailable || !strings.Contains(body, "too many pairings") {
		t.Fatalf("pairing %d: %d %s, want 503 saying too many pairings", pairing.MaxOpen+1, status, body)
	}
}

// NaN passes the minimum and maximum checks, and a NaN distance cannot be written as JSON, so the handler panicked.
func TestAirportsRejectNaN(t *testing.T) {
	h := handler(t)
	for _, q := range []string{"?lat=NaN&lon=0", "?lat=0&lon=nan", "?lat=Inf&lon=0"} {
		if status, body := get(t, h, "/v1/airports"+q); status != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s, want 422", q, status, body)
		}
	}
}

func TestAirportsNearestFirst(t *testing.T) {
	all := map[string]*airports.Airport{
		"DFW": {Code: "DFW", Name: "Dallas Fort Worth International", City: "Dallas", Location: airports.LatLon{Lat: 32.8968, Lon: -97.0380}},
		"IAD": {Code: "IAD", Name: "Washington Dulles International", City: "Dulles", Location: airports.LatLon{Lat: 38.9445, Lon: -77.4558}},
		"BNE": {Code: "BNE", Name: "Brisbane", City: "Brisbane", Location: airports.LatLon{Lat: -27.3842, Lon: 153.1175}},
	}
	h := New(Options{Version: "test", UI: fstest.MapFS{}, Log: slog.New(slog.DiscardHandler)}, all)
	tests := []struct {
		name, query string
		status      int
		want        []string
		distance    bool
	}{
		{"no point: by code", "", 200, []string{"BNE", "DFW", "IAD"}, false},
		{"near IAD", "?lat=38.9531&lon=-77.4565", 200, []string{"IAD", "DFW", "BNE"}, true},
		{"near Dallas", "?lat=32.9&lon=-97", 200, []string{"DFW", "IAD", "BNE"}, true},
		{"near Brisbane", "?lat=-27.4&lon=153", 200, []string{"BNE", "DFW", "IAD"}, true},
		{"lat alone", "?lat=38.9", 422, nil, false},
		{"lat past 90", "?lat=95&lon=0", 422, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := get(t, h, "/v1/airports"+tt.query)
			if status != tt.status {
				t.Fatalf("%d %s, want %d", status, body, tt.status)
			}
			if tt.want == nil {
				return
			}
			var out struct{ Items []NearAirport }
			if err := json.Unmarshal([]byte(body), &out); err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, a := range out.Items {
				got = append(got, a.Code)
				if (a.DistanceKm != nil) != tt.distance {
					t.Fatalf("%s distanceKm = %v, want it given: %v", a.Code, a.DistanceKm, tt.distance)
				}
			}
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Fatalf("order %v, want %v", got, tt.want)
			}
			if tt.distance && *out.Items[0].DistanceKm > 2000 {
				t.Fatalf("nearest is %.1f km away", *out.Items[0].DistanceKm)
			}
		})
	}
}
