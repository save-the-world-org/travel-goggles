package route

import (
	"fmt"
	"math"
	"strings"
	"testing"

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

func pathLength(p []airports.Point) float64 {
	var m float64
	for i := 1; i < len(p); i++ {
		m += math.Hypot(p[i][0]-p[i-1][0], p[i][1]-p[i-1][1])
	}
	return m
}

func TestFind(t *testing.T) {
	a := iad(t)
	tests := []struct {
		from, to  string
		wantStep  string
		wantTrain bool
	}{
		{from: "sec-east", to: "gate-b41", wantStep: "Take the AeroTrain to Concourse B", wantTrain: true},
		{from: "sec-west", to: "gate-d12", wantStep: "Take the AeroTrain to Concourse C", wantTrain: true},
		{from: "st-a", to: "gate-a20", wantStep: "to Gate A20"},
		{from: "gate-b10", to: "gate-a1", wantStep: "Walk"},
	}
	for _, tt := range tests {
		t.Run(tt.from+"→"+tt.to, func(t *testing.T) {
			r, err := Find(a, tt.from, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			var steps []string
			train := false
			for _, l := range r.Legs {
				steps = append(steps, l.Step)
				train = train || l.Train
			}
			if !strings.Contains(strings.Join(steps, "\n"), tt.wantStep) {
				t.Errorf("steps %q lack %q", steps, tt.wantStep)
			}
			if train != tt.wantTrain {
				t.Errorf("train = %v, want %v", train, tt.wantTrain)
			}
		})
	}
}

// At every airport the binary carries, every gate is reachable from every starting point, the distance shown is the
// walking legs' length to within 1%, and the time is that distance at 1.3 m/s rounded up to the minute plus the
// train legs' ride time.
func TestEveryRouteAddsUp(t *testing.T) {
	all, err := airports.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"IAD", "DFW", "BNE"} {
		if all[code] == nil {
			t.Fatalf("%s is not loaded", code)
		}
	}
	for code, a := range all {
		t.Run(code, func(t *testing.T) { everyRouteAddsUp(t, a) })
	}
	// Placed by OpenStreetMap, every gate stays routable and the figures add up in real metres.
	placed := all["IAD"].Placed(map[string]airports.Point{"gate-b30": {-230, 640}, "gate-b41": {-330, 650}, "gate-c5": {900, 1500}}, 1.25)
	t.Run("IAD placed", func(t *testing.T) { everyRouteAddsUp(t, placed) })
}

func everyRouteAddsUp(t *testing.T, a *airports.Airport) {
	for _, from := range a.Places() {
		for _, to := range a.Places() {
			if to.Kind != airports.KindGate {
				continue
			}
			r, err := Find(a, from.ID, to.ID)
			if err != nil {
				t.Fatalf("%s → %s: %v", from.Name, to.Name, err)
			}
			var walked float64
			ride := 0
			for _, l := range r.Legs {
				if l.Train {
					ride += l.RideMinutes
				} else {
					walked += pathLength(l.Path) * a.MetresPer()
				}
			}
			if math.Abs(r.WalkMetres-walked) > 0.01*walked+1e-9 {
				t.Fatalf("%s → %s: distance %.1f m, path %.1f m", from.Name, to.Name, r.WalkMetres, walked)
			}
			if want := int(math.Ceil(walked/1.3/60)) + ride; r.Minutes != want {
				t.Fatalf("%s → %s: %d min, want %d", from.Name, to.Name, r.Minutes, want)
			}
			if math.Abs(r.WalkFeet-r.WalkMetres*3.28084) > 0.01 {
				t.Fatalf("%s → %s: %.1f ft for %.1f m", from.Name, to.Name, r.WalkFeet, r.WalkMetres)
			}
			var feet float64
			for _, tn := range r.Turns {
				feet += tn.Feet
			}
			if math.Abs(feet-r.WalkFeet) > 1 {
				t.Fatalf("%s → %s: turns add up to %.1f ft, route walks %.1f ft", from.Name, to.Name, feet, r.WalkFeet)
			}
			if n := len(r.Turns); n == 0 || r.Turns[n-1].Direction != "arrive" || r.Turns[n-1].Step != to.Name {
				t.Fatalf("%s → %s: turns %+v do not end arriving at the gate", from.Name, to.Name, r.Turns)
			}
		}
	}
}

func TestSnap(t *testing.T) {
	a := iad(t)
	tests := []struct {
		name   string
		p      airports.Point
		ok     bool
		at     airports.Point
		metres float64
	}{
		{"the middle of a walkway", airports.Point{55, 17.5}, true, airports.Point{55, 17.5}, 0},
		{"50 m off Concourse B", airports.Point{-500, 650}, true, airports.Point{-500, 600}, 50},
		// On the AeroTrain line to Concourse B, near the Main Terminal: the train is never a start.
		{"on the AeroTrain line", airports.Point{-30, 127}, true, airports.Point{0, 127}, 30},
		{"150 m off the end of Concourse D", airports.Point{650, 1150}, false, airports.Point{}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, ok := Snap(a, tt.p)
			if ok != tt.ok {
				t.Fatalf("Snap(%v) = %+v %v, want ok %v", tt.p, s, ok, tt.ok)
			}
			if !ok {
				return
			}
			if s.Edge.Train {
				t.Fatalf("snapped onto the train edge %+v", s.Edge)
			}
			if math.Hypot(s.At[0]-tt.at[0], s.At[1]-tt.at[1]) > 0.01 || math.Abs(s.Metres-tt.metres) > 0.01 {
				t.Fatalf("Snap(%v) = %+v, want at %v, %.1f m off", tt.p, s, tt.at, tt.metres)
			}
		})
	}
}

func TestFindFrom(t *testing.T) {
	a := iad(t)
	// Every walking edge, snapped at a third of the way along, routes to every gate and adds up as Find's do.
	for _, e := range a.Edges {
		if e.Train {
			continue
		}
		u, v := a.Node(e.From).At, a.Node(e.To).At
		p := airports.Point{u[0] + (v[0]-u[0])/3, u[1] + (v[1]-u[1])/3}
		s, ok := Snap(a, p)
		if !ok || s.Metres > 1e-9 {
			t.Fatalf("%v on %s-%s did not snap onto it: %+v", p, e.From, e.To, s)
		}
		for _, to := range []string{"gate-b41", "gate-a1", "gate-d30"} {
			r, err := FindFrom(a, s, to)
			if err != nil {
				t.Fatalf("from %v to %s: %v", p, to, err)
			}
			if r.From != HereName || r.Legs[0].Train || r.Legs[0].Path[0] != s.At {
				t.Fatalf("from %v to %s: from %q, first leg %+v, want a walk from the snapped point", p, to, r.From, r.Legs[0])
			}
			if !strings.HasPrefix(r.Legs[0].Step, "Walk ") {
				t.Fatalf("first step %q", r.Legs[0].Step)
			}
			var feet, walked float64
			for _, tn := range r.Turns {
				feet += tn.Feet
			}
			for _, l := range r.Legs {
				if !l.Train {
					walked += pathLength(l.Path)
				}
			}
			if math.Abs(feet-r.WalkFeet) > 1 || math.Abs(walked-r.WalkMetres) > 0.01 {
				t.Fatalf("from %v to %s: turns %.1f ft, path %.1f m, route %.1f ft / %.1f m", p, to, feet, walked, r.WalkFeet, r.WalkMetres)
			}
		}
	}
}

func TestFindFromMeasuresFromTheSnappedPoint(t *testing.T) {
	a := iad(t)
	// 30 m short of the east checkpoint on its walkway to the Main Terminal hub.
	u, v := a.Node("sec-east").At, a.Node("mt-hub").At
	f := 30 / math.Hypot(v[0]-u[0], v[1]-u[1])
	s, ok := Snap(a, airports.Point{u[0] + f*(v[0]-u[0]), u[1] + f*(v[1]-u[1])})
	if !ok {
		t.Fatal("no snap")
	}
	r, err := FindFrom(a, s, "sec-east")
	if err != nil {
		t.Fatal(err)
	}
	if want := "Walk 98 ft (30 m) to Main Terminal security (East)"; len(r.Legs) != 1 || r.Legs[0].Step != want {
		t.Fatalf("legs %+v, want one step %q", r.Legs, want)
	}
}

// corridorStart is IAD on a map of 1.25 real metres to its metre with the walkway from East security to the Main
// Terminal hub along a corridor that jogs east, runs north and turns west (START_ON_CORRIDORS).
func corridorStart(t *testing.T) *airports.Airport {
	return iad(t).Placed(nil, 1.25).WithPaths(map[[2]string][]airports.Point{
		{"sec-east", "mt-hub"}: {{110, 0}, {120, 10}, {120, 35}, {0, 35}},
	})
}

func TestSnapAlongPath(t *testing.T) {
	a := corridorStart(t)
	jog := math.Hypot(10, 10)
	tests := []struct {
		name     string
		p        airports.Point
		ok       bool
		at       airports.Point
		metres   float64 // real metres
		edge     string
		seg      int
		fraction float64
	}{
		// 4 map metres east of the corridor's middle segment; the straight line from East security to the hub would
		// put it at about (100, 3).
		{"5 m off the corridor's middle segment", airports.Point{124, 20}, true, airports.Point{120, 20}, 5, "sec-east-mt-hub", 1, (jog + 10) / (jog + 25 + 120)},
		{"past the corridor's corner", airports.Point{60, 38}, true, airports.Point{60, 35}, 3.75, "sec-east-mt-hub", 2, (jog + 25 + 60) / (jog + 25 + 120)},
		// 40 map metres off Concourse B's walkway, which has no corridor: its straight line.
		{"off a walkway without a corridor", airports.Point{-500, 640}, true, airports.Point{-500, 600}, 50, "", 0, -1},
		// 90 map metres off the end of Concourse D is 112.5 real metres: out of reach.
		{"112.5 real metres off the end of Concourse D", airports.Point{590, 1150}, false, airports.Point{}, 0, "", 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, ok := SnapAlong(a, tt.p)
			if ok != tt.ok {
				t.Fatalf("SnapAlong(%v) = %+v %v, want ok %v", tt.p, s, ok, tt.ok)
			}
			if !ok {
				return
			}
			if math.Hypot(s.At[0]-tt.at[0], s.At[1]-tt.at[1]) > 0.01 || math.Abs(s.Metres-tt.metres) > 0.01 || s.Seg != tt.seg {
				t.Fatalf("SnapAlong(%v) = %+v, want at %v on segment %d, %.2f m off", tt.p, s, tt.at, tt.seg, tt.metres)
			}
			if got := s.Edge.From + "-" + s.Edge.To; tt.edge != "" && got != tt.edge {
				t.Fatalf("snapped onto %s, want %s", got, tt.edge)
			}
			if tt.fraction >= 0 && math.Abs(s.Fraction-tt.fraction) > 1e-9 {
				t.Fatalf("fraction %v, want %v", s.Fraction, tt.fraction)
			}
		})
	}
	// Snap, as with the flag off, keeps the straight line and map metres.
	if s, ok := Snap(a, airports.Point{124, 20}); !ok || s.Path != nil || math.Hypot(s.At[0]-120, s.At[1]-20) < 1 {
		t.Errorf("Snap = %+v %v, want the straight line's point", s, ok)
	}
	if _, ok := Snap(a, airports.Point{590, 1150}); !ok {
		t.Error("Snap 90 map metres off: want ok, as today")
	}
}

func TestFindFromAlongPath(t *testing.T) {
	a := corridorStart(t)
	s, ok := SnapAlong(a, airports.Point{124, 20})
	if !ok {
		t.Fatal("no snap")
	}
	b41 := airports.Point{-300 - 350.0/39, 600}
	tests := []struct {
		name, to  string
		path      []airports.Point // the first leg's
		walk      float64          // real metres
		first     string
		firstAt   airports.Point
		firstRun  float64
		turnsSeen int
	}{
		// 15 + 120 map metres of corridor to the hub, 35 on to the station, then 40 + 350/39 from Concourse B's
		// station to B41: (135 + 35 + 40 + 350/39) × 1.25.
		{"to B41", "gate-b41", []airports.Point{{120, 20}, {120, 35}, {0, 35}, {0, 70}}, (135 + 35 + 40 + 350.0/39) * 1.25, "left", airports.Point{120, 35}, 15 * 1.25, 5},
		// Back down the corridor, round the jog, to East security: (10 + √200) × 1.25.
		{"to East security", "sec-east", []airports.Point{{120, 20}, {120, 10}, {110, 0}}, (10 + math.Hypot(10, 10)) * 1.25, "straight", airports.Point{}, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := FindFrom(a, s, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if fmt.Sprint(r.Legs[0].Path) != fmt.Sprint(tt.path) {
				t.Errorf("first leg %v, want %v", r.Legs[0].Path, tt.path)
			}
			if math.Abs(r.WalkMetres-tt.walk) > 0.1 {
				t.Errorf("walkMetres = %.3f, want %.3f", r.WalkMetres, tt.walk)
			}
			var feet float64
			for _, tn := range r.Turns {
				feet += tn.Feet
			}
			if math.Abs(feet-r.WalkFeet) > 0.01 {
				t.Errorf("turns add up to %.3f ft, route walks %.3f ft", feet, r.WalkFeet)
			}
			if tt.turnsSeen == 0 {
				return
			}
			if tn := r.Turns[0]; tn.Direction != tt.first || tn.At != tt.firstAt || math.Abs(tn.Metres-tt.firstRun) > 0.1 {
				t.Errorf("first turn %+v, want %s at %v after %.2f m", tn, tt.first, tt.firstAt, tt.firstRun)
			}
			if len(r.Turns) != tt.turnsSeen || r.Turns[len(r.Turns)-1].At != b41 {
				t.Errorf("turns %+v, want %d ending at B41", r.Turns, tt.turnsSeen)
			}
		})
	}

	// A walkway without a corridor splits straight, as Snap's does.
	s, ok = SnapAlong(a, airports.Point{-500, 640})
	if !ok {
		t.Fatal("no snap")
	}
	r, err := FindFrom(a, s, "gate-b41")
	if err != nil {
		t.Fatal(err)
	}
	if p := r.Legs[0].Path; len(p) < 2 || p[0] != s.At || a.Node(s.Edge.From).At != p[1] && a.Node(s.Edge.To).At != p[1] {
		t.Errorf("first leg %v, want straight from %v to an end of %+v", p, s.At, s.Edge)
	}
}

// On the schematic the route to B41 keeps today's figures; on an airport Placed by OpenStreetMap, where Concourse
// B's gates sit off the schematic's line and the map is 1.25 real metres to its metre, the walk runs through the
// moved gates and measures their path in real metres.
func TestB41Placed(t *testing.T) {
	a := iad(t)
	r, err := Find(a, "sec-east", "gate-b41")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("schematic: %.3f m, %.3f ft, %d legs, %d turns", r.WalkMetres, r.WalkFeet, len(r.Legs), len(r.Turns))
	if math.Abs(r.WalkMetres-199.408) > 0.001 || math.Abs(r.WalkFeet-654.227) > 0.001 || len(r.Legs) != 3 || len(r.Turns) != 4 {
		t.Fatalf("schematic route = %.3f m, %.3f ft, %d legs, %d turns; want 199.408 m, 654.227 ft, 3 legs, 4 turns", r.WalkMetres, r.WalkFeet, len(r.Legs), len(r.Turns))
	}

	b30, b41 := airports.Point{-230, 640}, airports.Point{-330, 650}
	p := a.Placed(map[string]airports.Point{"gate-b30": b30, "gate-b41": b41}, 1.25)
	pr, err := Find(p, "sec-east", "gate-b41")
	if err != nil {
		t.Fatal(err)
	}
	var walked float64
	through := map[airports.Point]bool{}
	for _, l := range pr.Legs {
		if !l.Train {
			walked += pathLength(l.Path) * 1.25
			for _, q := range l.Path {
				through[q] = true
			}
		}
	}
	var feet float64
	for _, tn := range pr.Turns {
		feet += tn.Feet
	}
	t.Logf("placed: %.3f m, %.3f ft, %d legs, %d turns, turns add up to %.3f ft", pr.WalkMetres, pr.WalkFeet, len(pr.Legs), len(pr.Turns), feet)
	if !through[b41] || through[a.Node("gate-b41").At] {
		t.Errorf("the walk does not pass through the placed gate B41 %v: %+v", b41, pr.Legs)
	}
	if math.Abs(pr.WalkMetres-walked) > 1 || math.Abs(pr.WalkMetres-r.WalkMetres) < 1 {
		t.Errorf("walkMetres = %.1f, want the placed path's %.1f real metres, not the schematic's %.1f", pr.WalkMetres, walked, r.WalkMetres)
	}
	if math.Abs(feet-pr.WalkFeet) > 1 {
		t.Errorf("turns add up to %.1f ft, route walks %.1f ft", feet, pr.WalkFeet)
	}
	if last := pr.Turns[len(pr.Turns)-1]; last.At != b41 {
		t.Errorf("arrival at %v, want the placed B41 at %v", last.At, b41)
	}
}

// With East security and the Main Terminal and Concourse B stations placed too (OPEN_MAP_PLACES), the walk starts at
// the placed checkpoint, boards and leaves the train at the placed stations, and measures that path in real metres.
func TestSecEastPlaced(t *testing.T) {
	a := iad(t)
	pos := map[string]airports.Point{
		"gate-b30": {-230, 640}, "gate-b41": {-330, 650},
		"sec-east": {125, -12}, "st-mt": {6, 84}, "st-b": {-309, 656},
	}
	r, err := Find(a.Placed(pos, 1.25), "sec-east", "gate-b41")
	if err != nil {
		t.Fatal(err)
	}
	var walked, legs, feet float64
	for _, l := range r.Legs {
		if !l.Train {
			walked += pathLength(l.Path) * 1.25
			legs += l.Metres
		}
	}
	for _, tn := range r.Turns {
		feet += tn.Feet
	}
	t.Logf("placed: %.3f m, %.3f ft, %d legs, %d turns, turns add up to %.3f ft", r.WalkMetres, r.WalkFeet, len(r.Legs), len(r.Turns), feet)
	if math.Abs(r.WalkMetres-372.423) > 0.001 || math.Abs(r.WalkFeet-1221.859) > 0.001 || len(r.Legs) != 3 || len(r.Turns) != 4 {
		t.Errorf("route = %.3f m, %.3f ft, %d legs, %d turns; want 372.423 m, 1221.859 ft, 3 legs, 4 turns", r.WalkMetres, r.WalkFeet, len(r.Legs), len(r.Turns))
	}
	if math.Abs(r.WalkMetres-walked) > 1 || math.Abs(r.WalkMetres-legs) > 1 || math.Abs(r.WalkFeet-r.WalkMetres*3.28084) > 0.01 || math.Abs(feet-r.WalkFeet) > 1 {
		t.Errorf("walk %.3f m, %.3f ft; path %.3f m, legs %.3f m, turns %.3f ft: want them to agree", r.WalkMetres, r.WalkFeet, walked, legs, feet)
	}
	walk, ride := r.Legs[0].Path, r.Legs[1].Path
	if walk[0] != pos["sec-east"] || walk[len(walk)-1] != pos["st-mt"] || ride[0] != pos["st-mt"] || ride[len(ride)-1] != pos["st-b"] || r.Legs[2].Path[0] != pos["st-b"] {
		t.Errorf("legs %+v, want them to start at the placed East security and change at the placed stations", r.Legs)
	}
	if train := r.Turns[1]; train.Direction != "train" || train.At != pos["st-mt"] {
		t.Errorf("turns %+v, want the second to board the train at the placed Main Terminal station %v", r.Turns, pos["st-mt"])
	}
}

// With corridor paths (OPEN_MAP_CORRIDORS), each walking edge is measured and drawn along its polyline, walked
// backwards when the route takes the edge from its To end, and the turns sit on the polylines' corners.
func TestCorridorPaths(t *testing.T) {
	a := iad(t).Placed(nil, 1.25).WithPaths(map[[2]string][]airports.Point{
		{"sec-east", "mt-hub"}: {{110, 0}, {110, 35}, {0, 35}},
		{"sec-west", "mt-hub"}: {{-110, 0}, {-110, 35}, {0, 35}},
		// Listed from b-mid to st-b; the routes below walk it from st-b.
		{"b-mid", "st-b"}: {{-300, 600}, {-280, 600}, {-280, 640}, {-300, 640}},
	})
	b41 := airports.Point{-300 - 350.0/39, 600}
	// B Mid sits 14 m off the corridor, reached by a spur from it: the walk to B41 goes on past it.
	spur := iad(t).Placed(nil, 1.25).WithPaths(map[[2]string][]airports.Point{
		{"b-mid", "st-b"}:     {{-300, 600}, {-290, 610}, {-290, 640}, {-300, 640}},
		{"b-mid", "gate-b41"}: {{-300, 600}, {-290, 610}, {b41[0], 610}, b41},
	})
	tests := []struct {
		name, from, to string
		metres         float64 // (145 + 35) + (80 + 350/39) map metres, and so on, times 1.25
		path           []airports.Point
		turns          []string
		at             []airports.Point
		a              *airports.Airport // a when nil
	}{
		{"Concourse B station to B41 past a spur", "st-b", "gate-b41", 86.218,
			[]airports.Point{{-300, 640}, {-290, 640}, {-290, 610}, {b41[0], 610}, b41},
			[]string{"right", "right", "left", "arrive"},
			[]airports.Point{{-290, 640}, {-290, 610}, {b41[0], 610}, b41}, spur},
		{"East security to B41", "sec-east", "gate-b41", 336.218,
			[]airports.Point{{110, 0}, {110, 35}, {0, 35}, {0, 70}, {-300, 640}, {-280, 640}, {-280, 600}, {-300, 600}, b41},
			[]string{"left", "right", "train", "right", "right", "arrive"},
			[]airports.Point{{110, 35}, {0, 35}, {0, 70}, {-280, 640}, {-280, 600}, b41}, nil},
		{"West security to the Main Terminal station", "sec-west", "st-mt", 225,
			[]airports.Point{{-110, 0}, {-110, 35}, {0, 35}, {0, 70}},
			[]string{"right", "left", "arrive"},
			[]airports.Point{{-110, 35}, {0, 35}, {0, 70}}, nil},
		{"Concourse B station to B41", "st-b", "gate-b41", 111.218,
			[]airports.Point{{-300, 640}, {-280, 640}, {-280, 600}, {-300, 600}, b41},
			[]string{"right", "right", "arrive"},
			[]airports.Point{{-280, 640}, {-280, 600}, b41}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			on := tt.a
			if on == nil {
				on = a
			}
			r, err := Find(on, tt.from, tt.to)
			if err != nil {
				t.Fatal(err)
			}
			if math.Abs(r.WalkMetres-tt.metres) > 0.5 {
				t.Errorf("walkMetres = %.3f, want %.3f ± 0.5", r.WalkMetres, tt.metres)
			}
			var path []airports.Point
			for _, l := range r.Legs {
				if len(path) > 0 {
					l.Path = l.Path[1:]
				}
				path = append(path, l.Path...)
			}
			if fmt.Sprint(path) != fmt.Sprint(tt.path) {
				t.Errorf("path %v, want %v", path, tt.path)
			}
			var dirs []string
			var at []airports.Point
			var feet float64
			for _, tn := range r.Turns {
				dirs, at, feet = append(dirs, tn.Direction), append(at, tn.At), feet+tn.Feet
			}
			if fmt.Sprint(dirs) != fmt.Sprint(tt.turns) || fmt.Sprint(at) != fmt.Sprint(tt.at) {
				t.Errorf("turns %v at %v, want %v at %v", dirs, at, tt.turns, tt.at)
			}
			if math.Abs(feet-r.WalkFeet) > 0.01 {
				t.Errorf("turns add up to %.3f ft, route walks %.3f ft", feet, r.WalkFeet)
			}
		})
	}
	// Edge lengths are the polylines', and every route still adds up.
	if got := a.Length(airports.Edge{From: "mt-hub", To: "sec-east"}); math.Abs(got-145*1.25) > 1e-9 {
		t.Errorf("length mt-hub to sec-east = %v, want %v", got, 145*1.25)
	}
	everyRouteAddsUp(t, a)
}

func TestB41FromEastSecurity(t *testing.T) {
	r, err := Find(iad(t), "sec-east", "gate-b41")
	if err != nil {
		t.Fatal(err)
	}
	if r.From != "Main Terminal security (East)" || r.To != "Gate B41" {
		t.Fatalf("route %s → %s", r.From, r.To)
	}
	if r.TrainMinutes != 3 || r.Minutes != r.WalkMinutes+3 {
		t.Fatalf("minutes = %d walk + %d train = %d", r.WalkMinutes, r.TrainMinutes, r.Minutes)
	}
}

func TestTurns(t *testing.T) {
	walk := func(p ...airports.Point) Leg { return Leg{Path: p, Metres: pathLength(p)} }
	train := Leg{Train: true, RideMinutes: 3, area: "Concourse B", Step: "Take the AeroTrain to Concourse B (about 3 min)", Path: []airports.Point{{0, 70}, {-300, 640}}}
	type want struct {
		dir  string
		feet float64
	}
	ft := func(m float64) float64 { return m * FeetPerMetre }
	tests := []struct {
		name string
		legs []Leg
		want []want
	}{
		{"straight run", []Leg{walk(airports.Point{0, 0}, airports.Point{0, 50}, airports.Point{0, 100})}, []want{{"arrive", ft(100)}}},
		{"left", []Leg{walk(airports.Point{0, 0}, airports.Point{0, 40}, airports.Point{-30, 40})}, []want{{"left", ft(40)}, {"arrive", ft(30)}}},
		{"right", []Leg{walk(airports.Point{0, 0}, airports.Point{0, 40}, airports.Point{30, 40})}, []want{{"right", ft(40)}, {"arrive", ft(30)}}},
		{"west then north is right", []Leg{walk(airports.Point{110, 0}, airports.Point{0, 35}, airports.Point{0, 70})}, []want{{"right", ft(math.Hypot(110, 35))}, {"arrive", ft(35)}}},
		{"kink under the threshold", []Leg{walk(airports.Point{0, 0}, airports.Point{0, 50}, airports.Point{10, 100})}, []want{{"arrive", ft(50 + math.Hypot(10, 50))}}},
		{"jog is straight on", []Leg{walk(airports.Point{0, 0}, airports.Point{0, 40}, airports.Point{5, 40}, airports.Point{5, 80})}, []want{{"straight", ft(40)}, {"arrive", ft(45)}}},
		{"train then walk", []Leg{walk(airports.Point{0, 35}, airports.Point{0, 70}), train, walk(airports.Point{-300, 640}, airports.Point{-300, 600}, airports.Point{-400, 600})},
			[]want{{"train", ft(35)}, {"right", ft(40)}, {"arrive", ft(100)}}},
		{"no legs", []Leg{}, []want{{"arrive", 0}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := turns(tt.legs, "Gate B41", 1)
			if len(got) != len(tt.want) {
				t.Fatalf("turns = %+v, want %+v", got, tt.want)
			}
			for i, w := range tt.want {
				if got[i].Direction != w.dir || math.Abs(got[i].Feet-w.feet) > 0.01 {
					t.Errorf("turn %d = %s %.1f ft, want %s %.1f ft", i, got[i].Direction, got[i].Feet, w.dir, w.feet)
				}
				if math.Abs(got[i].Feet-got[i].Metres*FeetPerMetre) > 0.01 {
					t.Errorf("turn %d: %.1f ft for %.1f m", i, got[i].Feet, got[i].Metres)
				}
			}
			last := got[len(got)-1]
			if last.Step != "Gate B41" {
				t.Errorf("arrival step = %q, want Gate B41", last.Step)
			}
			for _, tn := range got {
				if tn.Direction == "train" && (tn.RideMinutes != 3 || tn.Step != "Train to Concourse B, about 3 min") {
					t.Errorf("train turn = %+v", tn)
				}
			}
		})
	}
}

// Each turn is placed where it happens: the corner, the station the train leaves from, or the gate.
func TestTurnsAt(t *testing.T) {
	walk := func(p ...airports.Point) Leg { return Leg{Path: p, Metres: pathLength(p)} }
	train := Leg{Train: true, RideMinutes: 3, area: "Concourse B", Path: []airports.Point{{0, 70}, {-300, 640}}}
	tests := []struct {
		name string
		legs []Leg
		want []airports.Point
	}{
		{"straight run", []Leg{walk(airports.Point{0, 0}, airports.Point{0, 50}, airports.Point{0, 100})}, []airports.Point{{0, 100}}},
		{"left at the corner", []Leg{walk(airports.Point{0, 0}, airports.Point{0, 40}, airports.Point{-30, 40})}, []airports.Point{{0, 40}, {-30, 40}}},
		{"jog at its first corner", []Leg{walk(airports.Point{0, 0}, airports.Point{0, 40}, airports.Point{5, 40}, airports.Point{5, 80})}, []airports.Point{{0, 40}, {5, 80}}},
		{"repeated point skipped", []Leg{walk(airports.Point{0, 0}, airports.Point{0, 40}, airports.Point{0, 40}, airports.Point{30, 40})}, []airports.Point{{0, 40}, {30, 40}}},
		{"train at its station", []Leg{walk(airports.Point{0, 35}, airports.Point{0, 70}), train, walk(airports.Point{-300, 640}, airports.Point{-300, 600}, airports.Point{-400, 600})},
			[]airports.Point{{0, 70}, {-300, 600}, {-400, 600}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := turns(tt.legs, "Gate B41", 1)
			if len(got) != len(tt.want) {
				t.Fatalf("turns = %+v, want %d", got, len(tt.want))
			}
			for i, w := range tt.want {
				if got[i].At != w {
					t.Errorf("turn %d (%s) at %v, want %v", i, got[i].Direction, got[i].At, w)
				}
			}
		})
	}
	// On a real route the arrival is at the gate's node.
	a := iad(t)
	r, err := Find(a, "sec-east", "gate-b41")
	if err != nil {
		t.Fatal(err)
	}
	if last := r.Turns[len(r.Turns)-1]; last.At != a.Node("gate-b41").At {
		t.Errorf("arrival at %v, want gate B41 at %v", last.At, a.Node("gate-b41").At)
	}
}

func TestRound(t *testing.T) {
	tests := map[float64]string{0: "0", 999.4: "999", 1234.5: "1,235", 1234567: "1,234,567"}
	for in, want := range tests {
		if got := Round(in); got != want {
			t.Errorf("Round(%v) = %s, want %s", in, got, want)
		}
	}
}

// At DFW, from Terminal A security to gate D20 takes the Skylink: the terminals are joined airside only by it.
func TestDFWAToD20(t *testing.T) {
	all, err := airports.Load()
	if err != nil {
		t.Fatal(err)
	}
	a := all["DFW"]
	if a == nil {
		t.Fatal("DFW is not loaded")
	}
	r, err := Find(a, "sec-a", "gate-d20")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s → %s: %.0f m, %d min", r.From, r.To, r.WalkMetres, r.Minutes)
	for _, l := range r.Legs {
		t.Logf("  %s", l.Step)
	}
	if r.From != "Terminal A security" || r.To != "Gate D20" || r.WalkMetres <= 0 || r.TrainMinutes <= 0 || r.Minutes != r.WalkMinutes+r.TrainMinutes {
		t.Fatalf("route %+v", r)
	}
	var trains []string
	for _, l := range r.Legs {
		if l.Train {
			trains = append(trains, l.Step)
		}
	}
	if want := fmt.Sprintf("Take the Skylink to Terminal D (about %d min)", r.TrainMinutes); len(trains) != 1 || trains[0] != want {
		t.Fatalf("train steps %q, want one %q", trains, want)
	}
	var turn *Turn
	for i := range r.Turns {
		if r.Turns[i].Direction == TurnTrain {
			turn = &r.Turns[i]
		}
	}
	if want := fmt.Sprintf("Train to Terminal D, about %d min", r.TrainMinutes); turn == nil || turn.Step != want {
		t.Fatalf("train turn %+v, want %q", turn, want)
	}
}

func bne(t *testing.T) *airports.Airport {
	t.Helper()
	all, err := airports.Load()
	if err != nil {
		t.Fatal(err)
	}
	a := all["BNE"]
	if a == nil {
		t.Fatal("BNE is not loaded")
	}
	return a
}

// At BNE, from International Terminal security to an International gate is a walk through security, with no
// Airtrain leg.
func TestBNEInternationalToInternational(t *testing.T) {
	r, err := Find(bne(t), "sec-intl", "gate-78")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range r.Legs {
		t.Logf("  %s", l.Step)
	}
	if r.From != "International Terminal security" || r.To != "Gate 78" || r.WalkMetres <= 0 || r.WalkFeet <= 0 || r.Minutes <= 0 {
		t.Fatalf("route %+v", r)
	}
	if r.TrainMinutes != 0 || len(r.Legs) != 1 || r.Legs[0].Train {
		t.Fatalf("legs %+v, want one walk", r.Legs)
	}
	if want := "through International Terminal security to Gate 78"; !strings.Contains(r.Legs[0].Step, want) {
		t.Fatalf("step %q lacks %q", r.Legs[0].Step, want)
	}
	if n := len(r.Turns); n == 0 || r.Turns[n-1].Direction != TurnArrive {
		t.Fatalf("turns %+v, want an arrival", r.Turns)
	}
}

// At BNE, any route from one terminal to a gate in the other rides the Airtrain once, and the walk after it passes
// through the arriving terminal's security: no walk joins the terminals.
func TestBNEInternationalToDomestic(t *testing.T) {
	a := bne(t)
	r, err := Find(a, "sec-intl", "gate-5")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range r.Legs {
		t.Logf("  %s", l.Step)
	}
	if len(r.Legs) != 3 || r.Legs[0].Train || !r.Legs[1].Train || r.Legs[2].Train {
		t.Fatalf("legs %+v, want walk, Airtrain, walk", r.Legs)
	}
	if want := fmt.Sprintf("Take the Airtrain to Domestic Terminal (about %d min)", r.TrainMinutes); r.TrainMinutes <= 0 || r.Legs[1].Step != want {
		t.Fatalf("train step %q, want %q", r.Legs[1].Step, want)
	}
	if want := "through Domestic Terminal security to Gate 5"; !strings.Contains(r.Legs[2].Step, want) {
		t.Fatalf("step after the train %q lacks %q", r.Legs[2].Step, want)
	}
	var trainTurns []string
	for _, tn := range r.Turns {
		if tn.Direction == TurnTrain {
			trainTurns = append(trainTurns, tn.Step)
		}
	}
	if want := fmt.Sprintf("Train to Domestic Terminal, about %d min", r.TrainMinutes); len(trainTurns) != 1 || trainTurns[0] != want {
		t.Fatalf("train turns %q, want one %q", trainTurns, want)
	}

	// Every place in one terminal to every gate in the other: exactly one transfer leg.
	for _, from := range a.Places() {
		for _, to := range a.Places() {
			if to.Kind != airports.KindGate || to.Area == from.Area {
				continue
			}
			r, err := Find(a, from.ID, to.ID)
			if err != nil {
				t.Fatalf("%s → %s: %v", from.Name, to.Name, err)
			}
			trains := 0
			for _, l := range r.Legs {
				if l.Train {
					trains++
				}
			}
			if trains != 1 || !strings.Contains(r.Legs[len(r.Legs)-1].Step, "through "+to.Area+" security") {
				t.Fatalf("%s → %s: legs %+v, want one Airtrain leg then a walk through %s security", from.Name, to.Name, r.Legs, to.Area)
			}
		}
	}
}

// The train step names the airport's own train, not IAD's.
func TestTrainStepNamesTheAirportsTrain(t *testing.T) {
	a := iad(t)
	if r, err := Find(a, "sec-east", "gate-b41"); err != nil || !strings.Contains(r.Legs[1].Step, "Take the AeroTrain to Concourse B (about 3 min)") {
		t.Fatalf("IAD route %+v, %v: want the AeroTrain", r, err)
	}
	other := *a
	other.TrainName = "Skylink"
	r, err := Find(&other, "sec-east", "gate-b41")
	if err != nil {
		t.Fatal(err)
	}
	if want := "Take the Skylink to Concourse B (about 3 min)"; r.Legs[1].Step != want {
		t.Fatalf("train step = %q, want %q", r.Legs[1].Step, want)
	}
}

func TestFindUnknownPlace(t *testing.T) {
	if _, err := Find(iad(t), "sec-east", "nowhere"); err == nil {
		t.Fatal("Find accepted an unknown place")
	}
}
