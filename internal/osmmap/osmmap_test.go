package osmmap

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/save-the-world-org/travel-goggles/internal/airports"
)

func iad(t *testing.T) *airports.Airport {
	t.Helper()
	all, err := airports.Load()
	if err != nil {
		t.Fatal(err)
	}
	return all["IAD"]
}

func near(p, q airports.Point, d float64) bool { return math.Hypot(p[0]-q[0], p[1]-q[1]) <= d }

func TestProjectRoundTrip(t *testing.T) {
	tests := []struct{ lat, lon float64 }{{38.9531, -77.4565}, {38.94, -77.47}, {38.968, -77.431}}
	for _, tt := range tests {
		p := project(tt.lat, tt.lon, 38.9525, -77.455)
		lat, lon := unproject(p, 38.9525, -77.455)
		if math.Abs(lat-tt.lat) > 1e-9 || math.Abs(lon-tt.lon) > 1e-9 {
			t.Errorf("round trip of %v,%v = %v,%v", tt.lat, tt.lon, lat, lon)
		}
	}
	// A thousandth of a degree north is about 111 m.
	if p := project(38.9535, -77.455, 38.9525, -77.455); math.Abs(p[1]-111.2) > 0.5 || p[0] != 0 {
		t.Errorf("0.001° north = %v, want about 111 m north", p)
	}
}

func TestFit(t *testing.T) {
	want := similarity{c: math.Cos(0.6) * 1.02, s: math.Sin(0.6) * 1.02, tx: 120, ty: -340}
	src := []airports.Point{{0, 0}, {500, 30}, {-200, 900}, {700, 1100}}
	dst := func(jitter float64) []airports.Point {
		var out []airports.Point
		for i, p := range src {
			q := want.apply(p)
			out = append(out, airports.Point{q[0] + jitter*float64(i%2*2-1), q[1]})
		}
		return out
	}
	tests := []struct {
		name    string
		src     []airports.Point
		dst     []airports.Point
		wantErr string
	}{
		{"recovers a known rotation, scale and offset", src, dst(0), ""},
		{"accepts small residuals", src, dst(20), ""},
		{"refuses a residual over 60 m", src, dst(90), "on average"},
		{"refuses fewer than 3 gates", src[:2], dst(0)[:2], "need 3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := fit(tt.src, tt.dst)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want one saying %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tt.name == "recovers a known rotation, scale and offset" {
				for _, d := range []float64{got.c - want.c, got.s - want.s, got.tx - want.tx, got.ty - want.ty} {
					if math.Abs(d) > 1e-6 {
						t.Fatalf("fit = %+v, want %+v", got, want)
					}
				}
			}
		})
	}
}

func TestSimplify(t *testing.T) {
	circle := make([]airports.Point, 1001)
	for i := range circle {
		a := 2 * math.Pi * float64(i) / 1000
		circle[i] = airports.Point{100 * math.Cos(a), 100 * math.Sin(a)}
	}
	tests := []struct {
		name string
		in   []airports.Point
		max  int
	}{
		{"a 1000-point circle of 100 m", circle, 30},
		{"a straight line", []airports.Point{{0, 0}, {1, 0.1}, {2, -0.1}, {3, 0}}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := simplify(tt.in, tolerance)
			if len(got) > tt.max || got[0] != tt.in[0] || got[len(got)-1] != tt.in[len(tt.in)-1] {
				t.Fatalf("simplify kept %d points (want at most %d, ends kept): %v", len(got), tt.max, got)
			}
			for _, p := range tt.in {
				d := math.Inf(1)
				for i := 1; i < len(got); i++ {
					d = min(d, segmentDistance(p, got[i-1], got[i]))
				}
				if d > tolerance+1e-9 {
					t.Fatalf("%v strays %.2f m from the simplified line", p, d)
				}
			}
		})
	}
}

// overpass answers a hand-built map of IAD: the schematic's gates and outlines turned by 25° and shifted, as
// OpenStreetMap might hold them, so the fit has to undo it. gates names the gates it holds.
func overpass(t *testing.T, a *airports.Airport, gates ...string) []byte {
	t.Helper()
	b := a.OSMBounds
	lat0, lon0 := (b[0]+b[2])/2, (b[1]+b[3])/2
	turn := similarity{c: math.Cos(0.44), s: math.Sin(0.44), tx: 35, ty: -60}
	geo := func(p airports.Point) map[string]float64 {
		lat, lon := unproject(turn.apply(p), lat0, lon0)
		return map[string]float64{"lat": lat, "lon": lon}
	}
	var els []map[string]any
	for _, ref := range gates {
		// A gate the schematic lacks sits anywhere; the fit must skip it.
		at := airports.Point{0, 300}
		if g, _ := a.Gate(ref); g != nil {
			at = g.At
		}
		ll := geo(at)
		els = append(els, map[string]any{"type": "node", "lat": ll["lat"], "lon": ll["lon"], "tags": map[string]string{"aeroway": "gate", "ref": ref}})
	}
	for _, o := range a.Outlines {
		var ring []map[string]float64
		for _, p := range append(o.Points, o.Points[0]) {
			ring = append(ring, geo(p))
		}
		els = append(els, map[string]any{"type": "way", "tags": map[string]string{"aeroway": "terminal", "name": o.Name}, "geometry": ring})
	}
	out, err := json.Marshal(map[string]any{"elements": els})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestGet(t *testing.T) {
	a := iad(t)
	tests := []struct {
		name    string
		status  int
		gates   []string
		wantErr string
	}{
		{"lines the outlines up with the schematic", 200, []string{"A6", "B41", "B 62", "C10", "D20", "Z99"}, ""},
		{"too few gates to line up", 200, []string{"B41", "C10"}, "need 3"},
		{"overpass is down", 504, nil, "504"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls atomic.Int32
			var query string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				query = r.FormValue("data")
				if r.UserAgent() == "" || !strings.HasPrefix(r.UserAgent(), "travel-goggles") {
					t.Errorf("User-Agent = %q", r.UserAgent())
				}
				w.WriteHeader(tt.status)
				_, _ = w.Write(overpass(t, a, tt.gates...))
			}))
			defer srv.Close()
			var logs bytes.Buffer
			s := New(srv.URL, slog.New(slog.NewJSONHandler(&logs, nil)))
			now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
			s.now = func() time.Time { return now }

			m, err := s.Get(context.Background(), a)
			if !strings.Contains(query, `node["aeroway"="gate"]["ref"](38.935,-77.48,38.97,-77.43)`) {
				t.Errorf("query = %s", query)
			}
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want one saying %q", err, tt.wantErr)
				}
				if n := strings.Count(logs.String(), `"level":"WARN"`); n != 1 || !strings.Contains(logs.String(), tt.wantErr) {
					t.Fatalf("want one warning saying why, logged: %s", logs.String())
				}
				// Within 5 minutes the failure is served from memory; after them Overpass is asked again.
				now = now.Add(4 * time.Minute)
				_, _ = s.Get(context.Background(), a)
				if calls.Load() != 1 || strings.Count(logs.String(), `"level":"WARN"`) != 1 {
					t.Fatalf("asked Overpass %d times within the backoff; logs: %s", calls.Load(), logs.String())
				}
				now = now.Add(2 * time.Minute)
				_, _ = s.Get(context.Background(), a)
				if calls.Load() != 2 {
					t.Fatalf("asked Overpass %d times after the backoff, want 2", calls.Load())
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(m.Outlines) != len(a.Outlines) || len(m.Gates) != 5 {
				t.Fatalf("map = %+v", m)
			}
			// The fit undoes the turn: each outline lands back on the schematic's, and gate B41 on its node.
			for i, o := range m.Outlines {
				if o.Name != a.Outlines[i].Name || len(o.Points) != 4 {
					t.Fatalf("outline %d = %+v", i, o)
				}
				for j, p := range o.Points {
					if !near(p, a.Outlines[i].Points[j], 1.5) {
						t.Errorf("%s point %d = %v, want about %v", o.Name, j, p, a.Outlines[i].Points[j])
					}
				}
			}
			if !near(m.Gates[1], a.Node("gate-b41").At, 1.5) {
				t.Errorf("gate B41 at %v, want about %v", m.Gates[1], a.Node("gate-b41").At)
			}
			// LatLon undoes the fit: each schematic gate lands within 0.5 m of where OpenStreetMap holds it.
			b := a.OSMBounds
			lat0, lon0 := (b[0]+b[2])/2, (b[1]+b[3])/2
			turn := similarity{c: math.Cos(0.44), s: math.Sin(0.44), tx: 35, ty: -60}
			for _, ref := range []string{"A6", "B41", "C10", "D20"} {
				g, _ := a.Gate(ref)
				lat, lon := m.LatLon(g.At)
				if d := project(lat, lon, lat0, lon0); !near(d, turn.apply(g.At), 0.5) {
					t.Errorf("gate %s at %v,%v: %v m, want about %v", ref, lat, lon, d, turn.apply(g.At))
				}
			}
			// Served from memory for a day, then fetched again.
			now = now.Add(23 * time.Hour)
			if _, err := s.Get(context.Background(), a); err != nil || calls.Load() != 1 {
				t.Fatalf("second Get: %v, %d calls", err, calls.Load())
			}
			now = now.Add(2 * time.Hour)
			_, _ = s.Get(context.Background(), a)
			if calls.Load() != 2 {
				t.Fatalf("asked Overpass %d times after a day, want 2", calls.Load())
			}
		})
	}
}

// BNE's gates are plain numbers across two terminals 2 km apart: OpenStreetMap's refs match them, the box spans
// both terminals, and the fit lines both terminals' outlines up with the schematic.
func TestGetBNE(t *testing.T) {
	all, err := airports.Load()
	if err != nil {
		t.Fatal(err)
	}
	a := all["BNE"]
	if a == nil || a.OSMBounds == nil {
		t.Fatalf("BNE = %+v, want it loaded with OpenStreetMap bounds", a)
	}
	var query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.FormValue("data")
		_, _ = w.Write(overpass(t, a, "5", "14", "40", "78", "85", "99"))
	}))
	defer srv.Close()
	m, err := New(srv.URL, slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))).Get(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(query, `node["aeroway"="gate"]["ref"](-27.412,153.105,-27.377,153.133)`) {
		t.Errorf("query = %s", query)
	}
	if len(m.Outlines) != len(a.Outlines) || len(m.Gates) != 5 {
		t.Fatalf("map = %+v", m)
	}
	for i, o := range m.Outlines {
		for j, p := range o.Points {
			if !near(p, a.Outlines[i].Points[j], 1.5) {
				t.Errorf("%s point %d = %v, want about %v", o.Name, j, p, a.Outlines[i].Points[j])
			}
		}
	}
	if !near(m.Gates[3], a.Node("gate-78").At, 1.5) {
		t.Errorf("gate 78 at %v, want about %v", m.Gates[3], a.Node("gate-78").At)
	}
}

func TestGetWithoutBounds(t *testing.T) {
	var logs bytes.Buffer
	s := New("http://127.0.0.1:0", slog.New(slog.NewJSONHandler(&logs, nil)))
	if _, err := s.Get(context.Background(), &airports.Airport{Code: "XXX"}); err == nil || !strings.Contains(err.Error(), "no OpenStreetMap bounds") {
		t.Fatalf("err = %v", err)
	}
}
