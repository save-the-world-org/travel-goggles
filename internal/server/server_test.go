package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"math"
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

// fakeMap answers a map of n points without asking OpenStreetMap, or err. With placed, its gates sit there and the
// map is 1.25 real metres to its metre.
type fakeMap struct {
	n      int
	err    error
	placed map[string]airports.Point
	// places are checkpoints and stations placed too, in the map's WithPlaces.
	places map[string]airports.Point
	// corridors are walking edges' polylines, in the map's WithCorridors (with places).
	corridors map[[2]string][]airports.Point
}

func (f fakeMap) Get(_ context.Context, a *airports.Airport) (*osmmap.Map, error) {
	if f.err != nil {
		return nil, f.err
	}
	// A metre east or north is a millionth of a degree from 38.95, -77.45.
	m := &osmmap.Map{
		LatLon: func(p airports.Point) (float64, float64) { return 38.95 + p[1]/1e6, -77.45 + p[0]/1e6 },
		ToMap:  func(lat, lon float64) airports.Point { return airports.Point{(lon + 77.45) * 1e6, (lat - 38.95) * 1e6} },
	}
	if f.placed != nil {
		m.Placed, m.MetresPer, m.Airport = f.placed, 1.25, a.Placed(f.placed, 1.25)
		if f.places != nil {
			all := maps.Clone(f.placed)
			maps.Copy(all, f.places)
			m.Places, m.WithPlaces = f.places, a.Placed(all, 1.25)
			if f.corridors != nil {
				m.WithCorridors = m.WithPlaces.WithPaths(f.corridors)
			}
		}
	}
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

// With OPEN_MAP_ROUTE and OPEN_MAP on and the map lined up, the route runs through the gates where OpenStreetMap puts
// them and measures them in real metres; otherwise it keeps today's schematic figures.
func TestRoutePlacement(t *testing.T) {
	b41 := airports.Point{-330, 650}
	lined := fakeMap{n: 100, placed: map[string]airports.Point{"gate-b30": {-230, 640}, "gate-b41": b41, "gate-c5": {900, 1500}}}
	both := Features{OpenMap: true, OpenMapRoute: true}
	tests := []struct {
		name   string
		f      Features
		maps   OpenMap
		placed bool
	}{
		{"off", Features{OpenMap: true}, lined, false},
		{"on without the open map", Features{OpenMapRoute: true}, lined, false},
		{"on, map failing", both, fakeMap{err: errors.New("down")}, false},
		{"on, too few gates placed", both, fakeMap{n: 100}, false},
		{"on, map lined up", both, lined, true},
		{"on with turn by location", Features{OpenMap: true, OpenMapRoute: true, TurnByLocation: true}, lined, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := handlerOpts(t, Options{Features: tt.f, OpenMap: tt.maps})
			status, body := get(t, h, "/v1/airports/IAD/route?from=sec-east&to=gate-b41")
			if status != http.StatusOK {
				t.Fatalf("status %d: %s", status, body)
			}
			var r struct {
				WalkMetres float64 `json:"walkMetres"`
				WalkFeet   float64 `json:"walkFeet"`
				Placement  string  `json:"placement"`
				Legs       []struct {
					Train bool             `json:"train"`
					Path  []airports.Point `json:"path"`
				} `json:"legs"`
				Turns []struct {
					Feet     float64        `json:"feet"`
					At       airports.Point `json:"at"`
					Lat, Lon float64
				} `json:"turns"`
			}
			if err := json.Unmarshal([]byte(body), &r); err != nil {
				t.Fatal(err)
			}
			t.Logf("GET route: walkMetres %.3f, walkFeet %.3f, placement %s, %d legs, %d turns", r.WalkMetres, r.WalkFeet, r.Placement, len(r.Legs), len(r.Turns))
			var walked, feet float64
			for _, l := range r.Legs {
				for i := 1; !l.Train && i < len(l.Path); i++ {
					walked += math.Hypot(l.Path[i][0]-l.Path[i-1][0], l.Path[i][1]-l.Path[i-1][1])
				}
			}
			for _, tn := range r.Turns {
				feet += tn.Feet
			}
			last := r.Turns[len(r.Turns)-1]
			_, ab := get(t, h, "/v1/airports/IAD")
			if !tt.placed {
				if r.Placement != "schematic" || math.Abs(r.WalkMetres-199.408) > 0.001 || math.Abs(r.WalkFeet-654.227) > 0.001 || len(r.Legs) != 3 || len(r.Turns) != 4 {
					t.Fatalf("want today's schematic route (199.408 m, 654.227 ft, 3 legs, 4 turns), got %s", body)
				}
				if strings.Contains(ab, `"at":[-330,650]`) {
					t.Fatalf("the airport answers B41 at its placed spot: %.300s", ab)
				}
				return
			}
			if r.Placement != "openstreetmap" || last.At != b41 {
				t.Fatalf("placement %q, arrival at %v; want openstreetmap and the placed B41 %v", r.Placement, last.At, b41)
			}
			if math.Abs(r.WalkMetres-walked*1.25) > 1 || math.Abs(r.WalkMetres-199.408) < 1 {
				t.Fatalf("walkMetres = %.1f, want the placed path's %.1f real metres, not the schematic's", r.WalkMetres, walked*1.25)
			}
			if math.Abs(feet-r.WalkFeet) > 1 {
				t.Fatalf("turns add up to %.1f ft, route walks %.1f ft", feet, r.WalkFeet)
			}
			if !strings.Contains(ab, `"id":"gate-b41","name":"Gate B41","kind":"gate","area":"Concourse B","at":[-330,650]`) {
				t.Fatalf("the airport does not answer B41 at its placed spot: %s", ab)
			}
			if tt.f.TurnByLocation {
				// The fake map is a millionth of a degree to the metre, so 1 m is 1e-6.
				if math.Abs(last.Lat-(38.95+b41[1]/1e6)) > 1e-6 || math.Abs(last.Lon-(-77.45+b41[0]/1e6)) > 1e-6 {
					t.Fatalf("arrival at %v,%v, want where OpenStreetMap holds B41", last.Lat, last.Lon)
				}
			}
		})
	}
	if _, body := get(t, handlerWith(t, both), "/v1/features"); !strings.Contains(body, `"openMapRoute":true`) {
		t.Fatalf("with OPEN_MAP_ROUTE on, GET /v1/features = %s", body)
	}
}

// With OPEN_MAP_PLACES on too, the route starts at the checkpoint and changes at the stations where OpenStreetMap puts
// them; off, or without OPEN_MAP_ROUTE or the map, every answer is what it was.
func TestRoutePlaces(t *testing.T) {
	east, mt, b := airports.Point{125, -12}, airports.Point{6, 84}, airports.Point{-309, 656}
	gates := map[string]airports.Point{"gate-b30": {-230, 640}, "gate-b41": {-330, 650}, "gate-c5": {900, 1500}}
	lined := fakeMap{n: 100, placed: gates, places: map[string]airports.Point{"sec-east": east, "st-mt": mt, "st-b": b}}
	on := Features{OpenMap: true, OpenMapRoute: true, OpenMapPlaces: true}
	tests := []struct {
		name               string
		f                  Features
		maps               OpenMap
		wantMetres, wantFt float64
		wantStart          airports.Point
	}{
		{"off", Features{OpenMap: true, OpenMapRoute: true}, lined, 310.929, 1020.109, airports.Point{110, 0}},
		{"on without the open map route", Features{OpenMap: true, OpenMapPlaces: true}, lined, 199.408, 654.227, airports.Point{110, 0}},
		{"on, map failing", on, fakeMap{err: errors.New("down")}, 199.408, 654.227, airports.Point{110, 0}},
		{"on, too few gates placed", on, fakeMap{n: 100}, 199.408, 654.227, airports.Point{110, 0}},
		{"on, gates placed but no places", on, fakeMap{n: 100, placed: gates}, 310.929, 1020.109, airports.Point{110, 0}},
		{"on, places lined up", on, lined, 372.423, 1221.859, east},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := handlerOpts(t, Options{Features: tt.f, OpenMap: tt.maps})
			status, body := get(t, h, "/v1/airports/IAD/route?from=sec-east&to=gate-b41")
			if status != http.StatusOK {
				t.Fatalf("status %d: %s", status, body)
			}
			var r struct {
				WalkMetres float64 `json:"walkMetres"`
				WalkFeet   float64 `json:"walkFeet"`
				Legs       []struct {
					Train bool             `json:"train"`
					Path  []airports.Point `json:"path"`
				} `json:"legs"`
				Turns []struct {
					Direction string         `json:"direction"`
					Metres    float64        `json:"metres"`
					At        airports.Point `json:"at"`
				} `json:"turns"`
			}
			if err := json.Unmarshal([]byte(body), &r); err != nil {
				t.Fatal(err)
			}
			t.Logf("GET route: walkMetres %.3f, walkFeet %.3f, starts at %v, turns %+v", r.WalkMetres, r.WalkFeet, r.Legs[0].Path[0], r.Turns)
			// The first turn, at the Main Terminal hub, is measured from where the walk starts.
			hub, scale := airports.Point{0, 35}, 1.25
			if tt.wantMetres == 199.408 {
				scale = 1
			}
			if r.Turns[0].At != hub || math.Abs(r.Turns[0].Metres-math.Hypot(tt.wantStart[0]-hub[0], tt.wantStart[1]-hub[1])*scale) > 1 {
				t.Fatalf("first turn %+v, want it at the hub %v measured from %v", r.Turns[0], hub, tt.wantStart)
			}
			if math.Abs(r.WalkMetres-tt.wantMetres) > 0.001 || math.Abs(r.WalkFeet-tt.wantFt) > 0.001 || r.Legs[0].Path[0] != tt.wantStart {
				t.Fatalf("route %.3f m, %.3f ft from %v; want %.3f m, %.3f ft from %v", r.WalkMetres, r.WalkFeet, r.Legs[0].Path[0], tt.wantMetres, tt.wantFt, tt.wantStart)
			}
			_, ab := get(t, h, "/v1/airports/IAD")
			placed := strings.Contains(ab, `"id":"sec-east","name":"Main Terminal security (East)","kind":"checkpoint","area":"Main Terminal","at":[125,-12]`)
			if placed != (tt.wantStart == east) {
				t.Fatalf("the airport answers East security placed: %v, want %v: %.400s", placed, tt.wantStart == east, ab)
			}
			if tt.wantStart != east {
				return
			}
			if train := r.Turns[1]; train.Direction != "train" || train.At != mt || !r.Legs[1].Train || r.Legs[1].Path[0] != mt || r.Legs[2].Path[0] != b {
				t.Fatalf("want the train boarded at the placed Main Terminal station %v and left at Concourse B's %v: %s", mt, b, body)
			}
		})
	}
}

// With OPEN_MAP_CORRIDORS on too, the walks bend along the corridors and are measured along them; off, or with no
// corridors, every answer is what it was with OPEN_MAP_PLACES alone, and the map still credits OpenStreetMap.
func TestRouteCorridors(t *testing.T) {
	east, mt, b := airports.Point{125, -12}, airports.Point{6, 84}, airports.Point{-309, 656}
	gates := map[string]airports.Point{"gate-b30": {-230, 640}, "gate-b41": {-330, 650}, "gate-c5": {900, 1500}}
	places := map[string]airports.Point{"sec-east": east, "st-mt": mt, "st-b": b}
	plain := fakeMap{n: 100, placed: gates, places: places}
	walked := fakeMap{n: 100, placed: gates, places: places, corridors: map[[2]string][]airports.Point{
		{"sec-east", "mt-hub"}: {east, {125, 35}, {0, 35}},
		{"b-mid", "st-b"}:      {{-300, 600}, {-300, 656}, b},
	}}
	placesOn := Features{OpenMap: true, OpenMapRoute: true, OpenMapPlaces: true}
	on := placesOn
	on.OpenMapCorridors = true
	const q = "/v1/airports/IAD/route?from=sec-east&to=gate-b41"
	routeOn := Features{OpenMap: true, OpenMapRoute: true}

	for _, tt := range []struct {
		name string
		f    Features
		maps OpenMap
		same Features // the flags, on the map without corridors, whose answer this one is
	}{
		{"off", placesOn, walked, placesOn},
		{"on, no corridors", on, plain, placesOn},
		{"on without places", Features{OpenMap: true, OpenMapRoute: true, OpenMapCorridors: true}, walked, routeOn},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := handlerOpts(t, Options{Features: tt.f, OpenMap: tt.maps})
			_, want := get(t, handlerOpts(t, Options{Features: tt.same, OpenMap: plain}), q)
			if _, got := get(t, h, q); got != want {
				t.Fatalf("route = %s\nwant %s", got, want)
			}
			if _, ab := get(t, h, "/v1/airports/IAD"); !strings.Contains(ab, `"mapCredit":"© OpenStreetMap contributors"`) {
				t.Fatalf("the airport does not credit OpenStreetMap: %.300s", ab)
			}
		})
	}

	t.Run("on", func(t *testing.T) {
		h := handlerOpts(t, Options{Features: on, OpenMap: walked})
		status, body := get(t, h, q)
		if status != http.StatusOK {
			t.Fatalf("status %d: %s", status, body)
		}
		var r struct {
			WalkMetres float64 `json:"walkMetres"`
			Placement  string  `json:"placement"`
			Legs       []struct {
				Path []airports.Point `json:"path"`
			} `json:"legs"`
			Turns []struct {
				Feet float64        `json:"feet"`
				At   airports.Point `json:"at"`
			} `json:"turns"`
			WalkFeet float64 `json:"walkFeet"`
		}
		if err := json.Unmarshal([]byte(body), &r); err != nil {
			t.Fatal(err)
		}
		t.Logf("GET route: %s", body)
		// (172 along the Main Terminal's corridor + the hub to the station) + (65 along Concourse B's + B Mid to B41).
		metres := (172 + math.Hypot(6, 49) + 65 + math.Hypot(30, 50)) * 1.25
		if math.Abs(r.WalkMetres-metres) > 0.5 || r.Placement != "openstreetmap" {
			t.Fatalf("walkMetres %.3f, placement %s; want %.3f along the corridors, openstreetmap", r.WalkMetres, r.Placement, metres)
		}
		if len(r.Legs) != 3 || fmt.Sprint(r.Legs[0].Path) != "[[125 -12] [125 35] [0 35] [6 84]]" || fmt.Sprint(r.Legs[2].Path) != "[[-309 656] [-300 656] [-300 600] [-330 650]]" {
			t.Fatalf("legs %+v, want the walks bent along the corridors", r.Legs)
		}
		var feet float64
		for _, tn := range r.Turns {
			feet += tn.Feet
		}
		if r.Turns[0].At != (airports.Point{125, 35}) || math.Abs(feet-r.WalkFeet) > 1 {
			t.Fatalf("turns %+v adding up to %.1f ft of %.1f; want the first at the corridor's corner", r.Turns, feet, r.WalkFeet)
		}
	})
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
