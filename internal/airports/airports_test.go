package airports

import (
	"math"
	"slices"
	"strings"
	"testing"
)

func iad(t *testing.T) *Airport {
	t.Helper()
	all, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	a := all["IAD"]
	if a == nil {
		t.Fatal("IAD is not loaded")
	}
	return a
}

// Placed moves the gates OpenStreetMap holds, spaces the rest of their row between them by number, and scales every
// length, leaving the airport it came from as it was.
func TestPlaced(t *testing.T) {
	a := iad(t)
	b41, b50 := Point{-320, 640}, Point{-420, 660}
	end, b45, b20 := a.Node("b-end").At, a.Node("gate-b45").At, a.Node("gate-b20").At
	p := a.Placed(map[string]Point{"gate-b41": b41, "gate-b50": b50}, 1.25)
	lerp := func(u, v Point, f float64) Point { return Point{u[0] + f*(v[0]-u[0]), u[1] + f*(v[1]-u[1])} }
	tests := []struct {
		id   string
		want Point
	}{
		{"gate-b41", b41},
		{"gate-b50", b50},
		{"gate-b45", lerp(b41, b50, 4.0/9)},
		{"gate-b51", lerp(b50, end, 1.0/29)},
		{"gate-b78", lerp(b50, end, 28.0/29)},
		{"gate-b20", b20},
		{"b-mid", a.Node("b-mid").At},
	}
	for _, tt := range tests {
		if got := p.Node(tt.id).At; math.Hypot(got[0]-tt.want[0], got[1]-tt.want[1]) > 1e-9 {
			t.Errorf("%s at %v, want %v", tt.id, got, tt.want)
		}
	}
	e := Edge{From: "b-mid", To: "gate-b41"}
	if got, want := p.Length(e), math.Hypot(20, 40)*1.25; math.Abs(got-want) > 1e-9 || p.MetresPer() != 1.25 {
		t.Errorf("placed length = %v, want %v; metres per map metre %v", got, want, p.MetresPer())
	}
	if a.Node("gate-b41").At == b41 || a.Node("gate-b45").At != b45 || a.MetresPer() != 1 || math.Abs(a.Length(e)-350.0/39) > 1e-9 {
		t.Errorf("the original moved: b41 %v, b45 %v, scale %v, length %v", a.Node("gate-b41").At, a.Node("gate-b45").At, a.MetresPer(), a.Length(e))
	}
	if len(p.Nodes) != len(a.Nodes) || len(p.Edges) != len(a.Edges) || p.Places()[0] != a.Places()[0] {
		t.Errorf("placed airport has %d nodes and %d edges, want %d and %d", len(p.Nodes), len(p.Edges), len(a.Nodes), len(a.Edges))
	}
}

// Placed moves checkpoints and stations too, but never a hub.
func TestPlacedCheckpointsAndStations(t *testing.T) {
	a := iad(t)
	pos := map[string]Point{"sec-east": {125, -12}, "st-mt": {8, 82}, "mt-hub": {50, 50}}
	p := a.Placed(pos, 1.25)
	tests := []struct {
		id   string
		want Point
	}{
		{"sec-east", pos["sec-east"]},
		{"st-mt", pos["st-mt"]},
		{"mt-hub", a.Node("mt-hub").At},
		{"sec-west", a.Node("sec-west").At},
	}
	for _, tt := range tests {
		if got := p.Node(tt.id).At; got != tt.want {
			t.Errorf("%s at %v, want %v", tt.id, got, tt.want)
		}
	}
	if a.Node("sec-east").At != (Point{110, 0}) {
		t.Errorf("the original's East security moved to %v", a.Node("sec-east").At)
	}
}

// Every checkpoint and station of the airports carries a matcher, marked estimated.
func TestOSMMatchers(t *testing.T) {
	all, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for code, a := range all {
		if !strings.Contains(a.OSMPlacesSource, "Estimated") {
			t.Errorf("%s osmPlacesSource %q, want one marked estimated", code, a.OSMPlacesSource)
		}
		for _, n := range a.Places() {
			if n.Kind != KindGate && n.OSM == nil {
				t.Errorf("%s %s has no osm matcher", code, n.ID)
			}
		}
	}
	m := &OSMMatch{Tags: map[string]string{"railway": "station"}, Name: "main terminal"}
	tests := []struct {
		tags map[string]string
		want bool
	}{
		{map[string]string{"railway": "station", "name": "AeroTrain Main Terminal"}, true},
		{map[string]string{"railway": "station", "name": "Concourse B"}, false},
		{map[string]string{"railway": "halt", "name": "Main Terminal"}, false},
		{map[string]string{"name": "Main Terminal"}, false},
	}
	for _, tt := range tests {
		if got := m.Matches(tt.tags); got != tt.want {
			t.Errorf("Matches(%v) = %v, want %v", tt.tags, got, tt.want)
		}
	}
}

func TestGate(t *testing.T) {
	a := iad(t)
	tests := []struct {
		typed   string
		want    string
		suggest string
	}{
		{typed: "B41", want: "Gate B41"},
		{typed: "b 41", want: "Gate B41"},
		{typed: "D32", want: "Gate D32"},
		{typed: "Z99", suggest: "B69"},
		{typed: "B4l", suggest: "B41"},
		{typed: "A43", suggest: "A42"},
	}
	for _, tt := range tests {
		t.Run(tt.typed, func(t *testing.T) {
			g, sugg := a.Gate(tt.typed)
			if tt.want != "" {
				if g == nil || g.Name != tt.want {
					t.Fatalf("Gate(%q) = %v, want %s", tt.typed, g, tt.want)
				}
				return
			}
			if g != nil {
				t.Fatalf("Gate(%q) = %s, want unknown", tt.typed, g.Name)
			}
			if len(sugg) == 0 || len(sugg) > 3 || !slices.Contains(sugg, tt.suggest) {
				t.Fatalf("Gate(%q) suggests %v, want up to 3 including %s", tt.typed, sugg, tt.suggest)
			}
		})
	}
}

// The gate comes from the URL of a public endpoint, up to the server's 1 MB header limit: a long name must not
// make the lookup's edit distances cost per character typed.
func TestGateLongInputIsBounded(t *testing.T) {
	a := iad(t)
	long := strings.Repeat("B", 100_000)
	allocs := testing.AllocsPerRun(1, func() {
		if g, sugg := a.Gate(long); g != nil || len(sugg) == 0 {
			t.Fatalf("Gate(long) = %v, %v", g, sugg)
		}
	})
	if allocs > 20_000 {
		t.Fatalf("Gate(long) made %.0f allocations, want the work bounded", allocs)
	}
}

func TestPlaces(t *testing.T) {
	a := iad(t)
	kinds := map[string]int{}
	for _, p := range a.Places() {
		kinds[p.Kind]++
	}
	if kinds[KindCheckpoint] != 3 || kinds[KindStation] != 4 || kinds[KindGate] < 150 {
		t.Fatalf("places by kind = %v", kinds)
	}
	if a.Places()[0].Name != "Main Terminal security (East)" {
		t.Fatalf("first place = %s, want East security", a.Places()[0].Name)
	}
}

// DFW's starting points are its checkpoints and Skylink stations, each named with its terminal, and D99 suggests
// DFW's closest D gates.
func TestDFW(t *testing.T) {
	all, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	a := all["DFW"]
	if a == nil || a.TrainName != "Skylink" {
		t.Fatalf("DFW = %+v, want it loaded with the Skylink", a)
	}
	kinds := map[string]int{}
	for _, p := range a.Places() {
		kinds[p.Kind]++
		if p.Kind != KindGate && !strings.Contains(p.Name, p.Area) {
			t.Errorf("%s does not name its terminal, %s", p.Name, p.Area)
		}
	}
	if kinds[KindCheckpoint] != 5 || kinds[KindStation] != 10 || kinds[KindGate] < 150 {
		t.Fatalf("places by kind = %v", kinds)
	}
	if g, _ := a.Gate("d20"); g == nil || g.Area != "Terminal D" {
		t.Fatalf("Gate(d20) = %+v", g)
	}
	if g, sugg := a.Gate("D99"); g != nil || !slices.Equal(sugg, []string{"D39", "D29", "D19"}) {
		t.Fatalf("Gate(D99) = %v, suggests %v; want DFW's closest D gates", g, sugg)
	}
	if !strings.Contains(a.Source, "Estimated") || !strings.Contains(a.TrainSource, "estimates") || !strings.Contains(a.AnchorSource, "Estimated") {
		t.Fatal("DFW's hand-traced data is not marked estimated")
	}
}

// BNE's starting points are each terminal's checkpoint and Airtrain station, named with the terminal; its gates are
// plain numbers, 99 suggests the closest of them, and no walking edge joins the two terminals.
func TestBNE(t *testing.T) {
	all, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	a := all["BNE"]
	if a == nil || a.Name != "Brisbane" || a.TrainName != "Airtrain" {
		t.Fatalf("BNE = %+v, want Brisbane loaded with the Airtrain", a)
	}
	kinds := map[string]int{}
	areas := map[string]int{}
	for _, p := range a.Places() {
		kinds[p.Kind]++
		areas[p.Area]++
		if p.Kind != KindGate && !strings.Contains(p.Name, p.Area) {
			t.Errorf("%s does not name its terminal, %s", p.Name, p.Area)
		}
	}
	if kinds[KindCheckpoint] != 2 || kinds[KindStation] != 2 || kinds[KindGate] < 40 {
		t.Fatalf("places by kind = %v", kinds)
	}
	if len(areas) != 2 || areas["International Terminal"] == 0 || areas["Domestic Terminal"] == 0 {
		t.Fatalf("places by terminal = %v", areas)
	}
	if g, _ := a.Gate("78"); g == nil || g.ID != "gate-78" || g.Name != "Gate 78" || g.Area != "International Terminal" {
		t.Fatalf("Gate(78) = %+v", g)
	}
	if g, _ := a.Gate("5"); g == nil || g.Area != "Domestic Terminal" {
		t.Fatalf("Gate(5) = %+v", g)
	}
	if g, sugg := a.Gate("99"); g != nil || !slices.Equal(sugg, []string{"91", "90", "89"}) {
		t.Fatalf("Gate(99) = %v, suggests %v; want BNE's closest gates", g, sugg)
	}
	trains := 0
	for _, e := range a.Edges {
		if e.Train {
			trains++
			continue
		}
		if from, to := a.Node(e.From), a.Node(e.To); from.Area != to.Area {
			t.Errorf("walking edge %s-%s joins %s and %s", e.From, e.To, from.Area, to.Area)
		}
	}
	if trains != 1 {
		t.Fatalf("%d train edges, want the one Airtrain transfer", trains)
	}
	if !strings.Contains(a.Source, "Estimated") || !strings.Contains(a.TrainSource, "estimates") || !strings.Contains(a.AnchorSource, "Estimated") {
		t.Fatal("BNE's hand-traced data is not marked estimated")
	}
}

func TestDistanceKm(t *testing.T) {
	near := LatLon{Lat: 38.9531, Lon: -77.4565}
	tests := []struct {
		name     string
		a, b     LatLon
		min, max float64
	}{
		{"same point", near, near, 0, 0},
		{"IAD's point to a spot near IAD", iad(t).Location, near, 0.5, 1.5},
		{"Dulles to Dallas Fort Worth", LatLon{Lat: 38.9445, Lon: -77.4558}, LatLon{Lat: 32.8968, Lon: -97.0380}, 1800, 1900},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if d := DistanceKm(tt.a, tt.b); d < tt.min || d > tt.max {
				t.Fatalf("DistanceKm = %.3f, want %.0f to %.0f", d, tt.min, tt.max)
			}
		})
	}
}

func TestToMap(t *testing.T) {
	origin := LatLon{Lat: 38.95, Lon: -77.45}
	// metres moves a point d metres along a compass bearing from origin.
	metres := func(bearing, d float64) LatLon {
		r := bearing * math.Pi / 180
		k := math.Pi / 180 * earthMetres
		return LatLon{Lat: origin.Lat + d*math.Cos(r)/k, Lon: origin.Lon + d*math.Sin(r)/(k*math.Cos(origin.Lat*math.Pi/180))}
	}
	tests := []struct {
		name     string
		rotation float64
		at       LatLon
		want     Point
	}{
		{"the anchor is the centre", 0, origin, Point{0, 0}},
		{"unturned: north is +y", 0, metres(0, 100), Point{0, 100}},
		{"unturned: east is +x", 0, metres(90, 100), Point{100, 0}},
		{"100 m along the rotation is +y", 30, metres(30, 100), Point{0, 100}},
		{"turned west: west is +y", 270, metres(270, 100), Point{0, 100}},
		{"turned west: north is +x", 270, metres(0, 100), Point{100, 0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := &Airport{Anchor: &Anchor{LatLon: origin, RotationDeg: tt.rotation}}
			got, ok := a.ToMap(tt.at)
			if !ok || math.Hypot(got[0]-tt.want[0], got[1]-tt.want[1]) > 0.01 {
				t.Fatalf("ToMap(%v) = %v %v, want %v", tt.at, got, ok, tt.want)
			}
		})
	}
	if _, ok := (&Airport{}).ToMap(origin); ok {
		t.Fatal("an airport with no anchor placed a point")
	}
	if a := iad(t); a.Anchor == nil || !strings.Contains(a.AnchorSource, "Estimated") {
		t.Fatalf("IAD anchor %+v, source %q: want one marked estimated", a.Anchor, a.AnchorSource)
	}
}

func TestParseRejectsBadData(t *testing.T) {
	// at is a valid location, so each case fails for its own reason.
	const at = `"location":{"lat":1,"lon":2},"locationSource":"s",`
	tests := map[string]string{
		"unknown edge end":   `{"code":"X",` + at + `"nodes":[{"id":"a"}],"edges":[{"from":"a","to":"b"}]}`,
		"train no time":      `{"code":"X",` + at + `"trainName":"T","nodes":[{"id":"a"},{"id":"b"}],"edges":[{"from":"a","to":"b","train":true}]}`,
		"train no name":      `{"code":"X",` + at + `"nodes":[{"id":"a"},{"id":"b"}],"edges":[{"from":"a","to":"b","train":true,"rideMinutes":2}]}`,
		"duplicate node":     `{"code":"X",` + at + `"nodes":[{"id":"a"},{"id":"a"}]}`,
		"unknown row end":    `{"code":"X",` + at + `"nodes":[{"id":"a"}],"gateRows":[{"prefix":"A","first":1,"last":2,"from":"a","to":"z"}]}`,
		"no location":        `{"code":"X","nodes":[{"id":"a"}]}`,
		"location no source": `{"code":"X","location":{"lat":1,"lon":2},"nodes":[{"id":"a"}]}`,
		"latitude past 90":   `{"code":"X","location":{"lat":91,"lon":2},"locationSource":"s","nodes":[{"id":"a"}]}`,
		"anchor past 90":     `{"code":"X",` + at + `"anchor":{"lat":95,"lon":2},"anchorSource":"s","nodes":[{"id":"a"}]}`,
		"anchor past 360°":   `{"code":"X",` + at + `"anchor":{"lat":1,"lon":2,"rotationDeg":400},"anchorSource":"s","nodes":[{"id":"a"}]}`,
		"anchor no source":   `{"code":"X",` + at + `"anchor":{"lat":1,"lon":2},"nodes":[{"id":"a"}]}`,
		"osm on a hub":       `{"code":"X",` + at + `"osmPlacesSource":"s","nodes":[{"id":"a","osm":{"name":"Hub"}}]}`,
		"osm on a gate":      `{"code":"X",` + at + `"osmPlacesSource":"s","nodes":[{"id":"a","kind":"gate","osm":{"name":"Gate"}}]}`,
		"osm no source":      `{"code":"X",` + at + `"nodes":[{"id":"a","kind":"station","osm":{"name":"Main"}}]}`,
		"osm matches all":    `{"code":"X",` + at + `"osmPlacesSource":"s","nodes":[{"id":"a","kind":"station","osm":{}}]}`,
		"osm name quoted":    `{"code":"X",` + at + `"osmPlacesSource":"s","nodes":[{"id":"a","kind":"station","osm":{"name":"Main\""}}]}`,
		"osm tag quoted":     `{"code":"X",` + at + `"osmPlacesSource":"s","nodes":[{"id":"a","kind":"station","osm":{"tags":{"railway":"st\"ation"},"name":"Main"}}]}`,
	}
	for name, in := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := parse([]byte(in)); err == nil {
				t.Fatal("parse accepted bad data")
			}
		})
	}
	for _, good := range []string{
		`{"code":"X",` + at + `"nodes":[{"id":"a"}]}`,
		`{"code":"X",` + at + `"trainName":"T","nodes":[{"id":"a"},{"id":"b"}],"edges":[{"from":"a","to":"b","train":true,"rideMinutes":2}]}`,
		`{"code":"X",` + at + `"osmPlacesSource":"s","nodes":[{"id":"a","kind":"station","osm":{"tags":{"railway":"station"},"name":"Main Terminal"}}]}`,
	} {
		if _, err := parse([]byte(good)); err != nil {
			t.Fatalf("parse rejected good data %s: %v", good, err)
		}
	}
}
