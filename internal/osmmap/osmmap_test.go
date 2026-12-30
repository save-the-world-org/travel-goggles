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
	"github.com/save-the-world-org/travel-goggles/internal/route"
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
	return overpassBent(t, a, 1, nil, gates...)
}

// overpassBent is overpass with the real airport scale times the schematic's size, and each gate in bend moved off
// its schematic spot by that many schematic metres.
func overpassBent(t *testing.T, a *airports.Airport, scale float64, bend map[string]airports.Point, gates ...string) []byte {
	t.Helper()
	b := a.OSMBounds
	lat0, lon0 := (b[0]+b[2])/2, (b[1]+b[3])/2
	turn := similarity{c: math.Cos(0.44) * scale, s: math.Sin(0.44) * scale, tx: 35, ty: -60}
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
		at[0], at[1] = at[0]+bend[ref][0], at[1]+bend[ref][1]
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
				// ToMap undoes LatLon: the position comes back to the same schematic point within 0.01 m.
				if back := m.ToMap(lat, lon); !near(back, g.At, 0.01) {
					t.Errorf("gate %s: ToMap(LatLon) = %v, want %v", ref, back, g.At)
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

// getBent fetches IAD from an Overpass answering overpassBent, and answers the map and what was logged.
func getBent(t *testing.T, a *airports.Airport, scale float64, bend map[string]airports.Point, gates ...string) (*Map, string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(overpassBent(t, a, scale, bend, gates...))
	}))
	defer srv.Close()
	var logs bytes.Buffer
	m, err := New(srv.URL, slog.New(slog.NewJSONHandler(&logs, nil))).Get(context.Background(), a)
	if err != nil {
		t.Fatalf("%v; logged %s", err, logs.String())
	}
	return m, logs.String()
}

// The map keeps each gate where OpenStreetMap puts it, lined up like the outlines, with the fit's scale in real
// metres per map metre, and the airport placed on them.
func TestGetPlaced(t *testing.T) {
	a := iad(t)
	exact := []string{"A6", "A20", "C10", "C20", "D5", "D20"}

	t.Run("scaled 1.25", func(t *testing.T) {
		m, _ := getBent(t, a, 1.25, nil, append(exact, "B41")...)
		if math.Abs(m.MetresPer-1.25) > 1e-6 || len(m.Placed) != 7 || m.Airport == nil {
			t.Fatalf("metres per map metre %v, %d placed, airport %v; want 1.25, 7 and one", m.MetresPer, len(m.Placed), m.Airport != nil)
		}
		for id, p := range m.Placed {
			if !near(p, a.Node(id).At, 0.01) {
				t.Errorf("%s placed at %v, want %v", id, p, a.Node(id).At)
			}
		}
		if m.Airport.MetresPer() != m.MetresPer {
			t.Errorf("placed airport is %v real metres per map metre, want %v", m.Airport.MetresPer(), m.MetresPer)
		}
	})

	t.Run("concourse B bent", func(t *testing.T) {
		bend := map[string]airports.Point{"B41": {0, 25}, "B50": {0, 40}, "B70": {0, 25}}
		m, _ := getBent(t, a, 1.25, bend, append(exact, "B41", "B50", "B70")...)
		b := a.OSMBounds
		lat0, lon0 := (b[0]+b[2])/2, (b[1]+b[3])/2
		turn := similarity{c: math.Cos(0.44) * 1.25, s: math.Sin(0.44) * 1.25, tx: 35, ty: -60}
		for ref, d := range bend {
			g, _ := a.Gate(ref)
			want := airports.Point{g.At[0] + d[0], g.At[1] + d[1]}
			got := m.Placed[g.ID]
			t.Logf("%s placed at %v, bent schematic spot %v", ref, got, want)
			// The fit takes up some of the bend, but the gate leaves the schematic's straight line at y = 600.
			if got[1]-g.At[1] < 3 {
				t.Errorf("%s placed at %v, want it off the schematic's line through %v", ref, got, g.At)
			}
			if m.Airport.Node(g.ID).At != got {
				t.Errorf("placed airport has %s at %v, want %v", ref, m.Airport.Node(g.ID).At, got)
			}
			// Where the placed gate sits in the real world is where OpenStreetMap holds it.
			lat, lon := m.LatLon(got)
			if real := project(lat, lon, lat0, lon0); !near(real, turn.apply(want), 1) {
				t.Errorf("%s at %v m in the real world, OpenStreetMap holds it at %v", ref, real, turn.apply(want))
			}
		}
		if a.Node("gate-b41").At == m.Placed["gate-b41"] {
			t.Errorf("the schematic's gate B41 moved")
		}
	})

	t.Run("a gate 250 m off is not placed", func(t *testing.T) {
		gates := []string{"A1", "A5", "A10", "A15", "A20", "A25", "A30", "A35", "C1", "C5", "C10", "C15", "C20", "C25", "D1", "D5", "D10", "D15", "D20", "D25", "B41", "B60"}
		m, logs := getBent(t, a, 1, map[string]airports.Point{"B60": {0, 250}}, gates...)
		if _, ok := m.Placed["gate-b60"]; ok || len(m.Placed) != len(gates)-1 || m.Airport == nil {
			t.Fatalf("placed %d gates (B60 among them: %v), want all %d but B60", len(m.Placed), ok, len(gates)-1)
		}
		if n := strings.Count(logs, "too far"); n != 1 || !strings.Contains(logs, `"gate":"Gate B60"`) {
			t.Fatalf("want one line naming Gate B60, logged: %s", logs)
		}
		// B60 is spaced between B41 and the row's end like a gate OpenStreetMap lacks.
		b41, end, b60 := m.Placed["gate-b41"], a.Node("b-end").At, m.Airport.Node("gate-b60").At
		f := 19.0 / 38
		if want := (airports.Point{b41[0] + f*(end[0]-b41[0]), b41[1] + f*(end[1]-b41[1])}); !near(b60, want, 1e-9) {
			t.Errorf("B60 at %v, want %v", b60, want)
		}
	})
}

// Checkpoints and stations OpenStreetMap holds are lined up through the gates' fit and placed at the candidate nearest
// their schematic spot; one it lacks, or holds more than 150 m off, keeps its schematic spot with a warning naming it.
func TestGetPlacesCheckpointsAndStations(t *testing.T) {
	a := iad(t)
	gates := []string{"A6", "A20", "C10", "C20", "D5", "D20", "B41"}
	b := a.OSMBounds
	lat0, lon0 := (b[0]+b[2])/2, (b[1]+b[3])/2
	turn := similarity{c: math.Cos(0.44) * 1.25, s: math.Sin(0.44) * 1.25, tx: 35, ty: -60}
	geo := func(p airports.Point) map[string]float64 {
		lat, lon := unproject(turn.apply(p), lat0, lon0)
		return map[string]float64{"lat": lat, "lon": lon}
	}
	off := func(id string, d airports.Point) airports.Point {
		at := a.Node(id).At
		return airports.Point{at[0] + d[0], at[1] + d[1]}
	}
	node := func(p airports.Point, tags map[string]string) map[string]any {
		ll := geo(p)
		return map[string]any{"type": "node", "lat": ll["lat"], "lon": ll["lon"], "tags": tags}
	}
	// The Main Terminal station is a closed way, a 20 m square around its spot; its middle is the spot.
	mt := off("st-mt", airports.Point{6, 14})
	var square []map[string]float64
	for _, d := range []airports.Point{{-10, -10}, {10, -10}, {10, 10}, {-10, 10}, {-10, -10}} {
		square = append(square, geo(airports.Point{mt[0] + d[0], mt[1] + d[1]}))
	}
	want := map[string]airports.Point{
		"sec-east": off("sec-east", airports.Point{18, -12}),
		"st-mt":    mt,
		"st-b":     off("st-b", airports.Point{-9, 16}),
	}
	extra := []map[string]any{
		node(want["sec-east"], map[string]string{"name": "East Security Checkpoint"}),
		{"type": "way", "tags": map[string]string{"railway": "station", "name": "AeroTrain Main Terminal"}, "geometry": square},
		// A second Main Terminal station 300 m off loses to the nearer one.
		node(off("st-mt", airports.Point{300, 0}), map[string]string{"railway": "station", "name": "Main Terminal Parking"}),
		node(want["st-b"], map[string]string{"railway": "station", "name": "Concourse B"}),
		// West security sits 200 m off: kept on the schematic.
		node(off("sec-west", airports.Point{0, -200}), map[string]string{"name": "West Security"}),
		// Concourse A's station has the wrong tag; the mezzanine checkpoint and Concourse C's station are missing.
		node(a.Node("st-a").At, map[string]string{"railway": "halt", "name": "Concourse A"}),
	}
	var query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.FormValue("data")
		var body struct {
			Elements []map[string]any `json:"elements"`
		}
		if err := json.Unmarshal(overpassBent(t, a, 1.25, nil, gates...), &body); err != nil {
			t.Error(err)
		}
		body.Elements = append(body.Elements, extra...)
		_ = json.NewEncoder(w).Encode(body)
	}))
	defer srv.Close()
	var logs bytes.Buffer
	m, err := New(srv.URL, slog.New(slog.NewJSONHandler(&logs, nil))).Get(context.Background(), a)
	if err != nil {
		t.Fatalf("%v; logged %s", err, logs.String())
	}
	t.Logf("logged: %s", logs.String())
	for _, q := range []string{
		`nw["name"~"East Security",i](38.935,-77.48,38.97,-77.43);`,
		`nw["railway"="station"]["name"~"Main Terminal",i](38.935,-77.48,38.97,-77.43);`,
	} {
		if !strings.Contains(query, q) {
			t.Errorf("query %s lacks %s", query, q)
		}
	}

	if len(m.Places) != len(want) {
		t.Errorf("placed %v, want %v", m.Places, want)
	}
	for id, w := range want {
		if got, ok := m.Places[id]; !ok || !near(got, w, 0.01) {
			t.Errorf("%s placed at %v (%v), want %v", id, got, ok, w)
		}
		if got := m.WithPlaces.Node(id).At; got != m.Places[id] {
			t.Errorf("airport with places has %s at %v, want %v", id, got, m.Places[id])
		}
		if got := m.Airport.Node(id).At; got != a.Node(id).At {
			t.Errorf("gate-only airport moved %s to %v", id, got)
		}
	}
	for _, id := range []string{"sec-west", "sec-ab", "st-a", "st-c", "mt-hub", "ab-hub"} {
		if got := m.WithPlaces.Node(id).At; got != a.Node(id).At {
			t.Errorf("%s at %v, want its schematic spot %v", id, got, a.Node(id).At)
		}
	}
	if m.WithPlaces.Node("gate-b41").At != m.Placed["gate-b41"] {
		t.Errorf("airport with places lost the placed B41")
	}
	// The gates' fit is unchanged: the same scale, and the station's way is no outline.
	if math.Abs(m.MetresPer-1.25) > 1e-6 || m.WithPlaces.MetresPer() != m.MetresPer || len(m.Outlines) != len(a.Outlines) {
		t.Errorf("metres per map metre %v, %d outlines; want 1.25 and %d", m.MetresPer, len(m.Outlines), len(a.Outlines))
	}
	// Where the placed checkpoint sits in the real world is where OpenStreetMap holds it.
	lat, lon := m.LatLon(m.Places["sec-east"])
	if real := project(lat, lon, lat0, lon0); !near(real, turn.apply(want["sec-east"]), 1) {
		t.Errorf("East security at %v m in the real world, OpenStreetMap holds it at %v", real, turn.apply(want["sec-east"]))
	}
	l := logs.String()
	if n := strings.Count(l, "keeping the schematic"); n != 4 {
		t.Errorf("want 4 warnings, one per place kept on the schematic; logged %s", l)
	}
	for _, name := range []string{"Main Terminal security (West)", "A/B security (mezzanine)", "AeroTrain, Concourse A station", "AeroTrain, Concourse C station"} {
		if !strings.Contains(l, `"place":"`+name+`"`) {
			t.Errorf("no warning names %s; logged %s", name, l)
		}
	}
	if !strings.Contains(l, "sits 200 m") {
		t.Errorf("West security's warning does not say how far off it sits; logged %s", l)
	}
	if m.Route(false, false) != m.Airport || m.Route(true, false) != m.WithPlaces || m.Route(true, true) != m.WithPlaces {
		t.Errorf("Route(false) is not the gate-only airport, or Route(true) not the one with places")
	}

	// From East security to B41 the walk starts at the placed checkpoint and changes trains at the placed stations.
	r, err := route.Find(m.WithPlaces, "sec-east", "gate-b41")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Legs) != 3 || !r.Legs[1].Train {
		t.Fatalf("legs %+v, want walk, train, walk", r.Legs)
	}
	walk, ride := r.Legs[0].Path, r.Legs[1].Path
	if walk[0] != m.Places["sec-east"] || walk[len(walk)-1] != m.Places["st-mt"] || ride[0] != m.Places["st-mt"] || ride[len(ride)-1] != m.Places["st-b"] || r.Legs[2].Path[0] != m.Places["st-b"] {
		t.Errorf("legs %+v, want them to start at East security %v and change at the stations %v and %v", r.Legs, m.Places["sec-east"], m.Places["st-mt"], m.Places["st-b"])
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
