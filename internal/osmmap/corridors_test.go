package osmmap

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/save-the-world-org/travel-goggles/internal/airports"
	"github.com/save-the-world-org/travel-goggles/internal/route"
)

// corridorWays are IAD-like indoor walkways in schematic metres, each a way's tags and its node ids and points. The
// Main Terminal's corridor runs north from East security, west along the hall and north past the hub to the
// station; Concourse B's runs from its station east, south and west along the concourse 10 m from the gates; a
// loop from the mezzanine checkpoint is a long way round to the hub.
var corridorWays = []struct {
	tags  map[string]string
	nodes []int64
	pts   []airports.Point
}{
	{map[string]string{"highway": "corridor", "level": "1"}, []int64{1, 2, 3}, []airports.Point{{110, 0}, {110, 30}, {0, 30}}},
	{map[string]string{"indoor": "corridor"}, []int64{3, 4}, []airports.Point{{0, 30}, {0, 70}}},
	{map[string]string{"highway": "footway", "indoor": "yes"}, []int64{5, 6, 7, 8}, []airports.Point{{-300, 640}, {-280, 640}, {-280, 610}, {-400, 610}}},
	{map[string]string{"highway": "footway", "location": "indoor"}, []int64{9, 10, 11, 3}, []airports.Point{{0, 15}, {40, 15}, {40, 30}, {0, 30}}},
	// An outdoor footway is no corridor.
	{map[string]string{"highway": "footway"}, []int64{12, 13}, []airports.Point{{-110, 0}, {-110, 30}}},
}

// getCorridors fetches IAD, scaled 1.25 with gates enough to line up, from an Overpass answering the ways too, and
// answers the map, the query asked and what was logged.
func getCorridors(t *testing.T, a *airports.Airport, ways bool) (*Map, string, string) {
	t.Helper()
	turn := similarity{c: math.Cos(0.44) * 1.25, s: math.Sin(0.44) * 1.25, tx: 35, ty: -60}
	b := a.OSMBounds
	lat0, lon0 := (b[0]+b[2])/2, (b[1]+b[3])/2
	var query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.FormValue("data")
		var body struct {
			Elements []map[string]any `json:"elements"`
		}
		if err := json.Unmarshal(overpassBent(t, a, 1.25, nil, "A6", "A20", "C10", "C20", "D5", "D20", "B41"), &body); err != nil {
			t.Error(err)
		}
		for _, w := range corridorWays {
			if !ways {
				break
			}
			var geom []map[string]float64
			for _, p := range w.pts {
				lat, lon := unproject(turn.apply(p), lat0, lon0)
				geom = append(geom, map[string]float64{"lat": lat, "lon": lon})
			}
			body.Elements = append(body.Elements, map[string]any{"type": "way", "tags": w.tags, "nodes": w.nodes, "geometry": geom})
		}
		_ = json.NewEncoder(w).Encode(body)
	}))
	defer srv.Close()
	var logs bytes.Buffer
	m, err := New(srv.URL, slog.New(slog.NewJSONHandler(&logs, nil))).Get(context.Background(), a)
	if err != nil {
		t.Fatalf("%v; logged %s", err, logs.String())
	}
	return m, query, logs.String()
}

func TestGetCorridors(t *testing.T) {
	a := iad(t)
	m, query, logs := getCorridors(t, a, true)
	if !strings.Contains(query, `way["highway"="corridor"](38.935,-77.48,38.97,-77.43);`) || !strings.Contains(query, `way["highway"="footway"]["indoor"="yes"](38.935,-77.48,38.97,-77.43);`) {
		t.Errorf("query %s lacks the walkways", query)
	}
	c := m.WithCorridors
	if c == nil || m.Route(true, true) != c || m.Route(true, false) != m.WithPlaces || m.Route(false, true) != m.Airport {
		t.Fatalf("Route does not pick the airport with corridors only with places and corridors on: %+v", m)
	}
	if c.Node("gate-b41").At != m.WithPlaces.Node("gate-b41").At || c.MetresPer() != m.MetresPer {
		t.Errorf("the corridors moved a place or the scale")
	}
	b41 := c.Node("gate-b41").At
	if !near(b41, airports.Point{-300 - 350.0/39, 600}, 0.01) {
		t.Fatalf("B41 at %v", b41)
	}

	// Each edge along the corridors, lined up by the gates' fit, from its end to its end.
	for _, tt := range []struct {
		from, to string
		want     []airports.Point
	}{
		{"sec-east", "mt-hub", []airports.Point{{110, 0}, {110, 30}, {0, 30}, {0, 35}}},
		{"mt-hub", "st-mt", []airports.Point{{0, 35}, {0, 70}}},
		// b-mid sits 12.5 m from the corridor: it steps onto it.
		{"b-mid", "st-b", []airports.Point{{-300, 600}, {-300, 610}, {-280, 610}, {-280, 640}, {-300, 640}}},
		{"b-mid", "gate-b41", []airports.Point{{-300, 600}, {-300, 610}, {-309, 610}, b41}},
	} {
		got := c.Path(tt.from, tt.to)
		ok := len(got) == len(tt.want)
		for i := 0; ok && i < len(got); i++ {
			ok = near(got[i], tt.want[i], 1e-6)
		}
		if !ok {
			t.Errorf("%s to %s along %v, want %v", tt.from, tt.to, got, tt.want)
		}
	}
	// West security is 110 m from a corridor (the footway outdoors is none), and the mezzanine's corridor goes five
	// times the straight way round: both stay straight, and one warning names them.
	for _, e := range [][2]string{{"sec-west", "mt-hub"}, {"sec-ab", "mt-hub"}, {"ab-hub", "a-start"}} {
		if got, want := c.Path(e[0], e[1]), []airports.Point{c.Node(e[0]).At, c.Node(e[1]).At}; fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s to %s along %v, want it straight", e[0], e[1], got)
		}
	}
	if n := strings.Count(logs, "walking straight where no corridor fits"); n != 1 {
		t.Errorf("want one line naming the straight edges, logged %s", logs)
	}
	for _, s := range []string{"sec-west to mt-hub: an end sits 139 m from a corridor, over 30 m", "sec-ab to mt-hub: the corridors walk 5.0 times its straight line, over 2.5", `"walkways":4`} {
		if !strings.Contains(logs, s) {
			t.Errorf("logs lack %q: %s", s, logs)
		}
	}

	// The routes walk the corridors: lengths in real metres (1.25 per map metre), turns on their corners.
	for _, tt := range []struct {
		from, to string
		metres   float64
		turns    string
		at       []airports.Point
	}{
		// (145 + 35) + (20 + 30 + 20 + 9 + 10) map metres.
		{"sec-east", "gate-b41", 336.25, "[left right train right right left arrive]",
			[]airports.Point{{110, 30}, {0, 30}, {0, 70}, {-280, 640}, {-280, 610}, {-309, 610}, b41}},
		{"sec-east", "st-mt", 225, "[left right arrive]", []airports.Point{{110, 30}, {0, 30}, {0, 70}}},
		{"st-b", "gate-b41", 111.25, "[right right left arrive]", []airports.Point{{-280, 640}, {-280, 610}, {-309, 610}, b41}},
	} {
		r, err := route.Find(c, tt.from, tt.to)
		if err != nil {
			t.Fatal(err)
		}
		var dirs []string
		var at []airports.Point
		var feet float64
		for _, tn := range r.Turns {
			dirs, at, feet = append(dirs, tn.Direction), append(at, tn.At), feet+tn.Feet
		}
		if math.Abs(r.WalkMetres-tt.metres) > 0.5 || fmt.Sprint(dirs) != tt.turns || math.Abs(feet-r.WalkFeet) > 0.01 {
			t.Errorf("%s to %s: %.3f m, turns %v adding up to %.1f of %.1f ft; want %.3f m, %s", tt.from, tt.to, r.WalkMetres, dirs, feet, r.WalkFeet, tt.metres, tt.turns)
		}
		for i := range tt.at {
			if i >= len(at) || !near(at[i], tt.at[i], 0.01) {
				t.Errorf("%s to %s: turns at %v, want %v", tt.from, tt.to, at, tt.at)
				break
			}
		}
	}
}

// Without walkways in the answer there is no airport with corridors, and the route runs as with places alone.
func TestGetNoCorridors(t *testing.T) {
	m, _, logs := getCorridors(t, iad(t), false)
	if m.WithCorridors != nil || m.Route(true, true) != m.WithPlaces || m.WithPlaces == nil {
		t.Fatalf("with no walkways, Route(true, true) = %p, want WithPlaces %p", m.Route(true, true), m.WithPlaces)
	}
	if !strings.Contains(logs, `"walkways":0`) || strings.Contains(logs, "walking straight") {
		t.Errorf("logged %s", logs)
	}
}
