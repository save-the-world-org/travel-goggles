package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/save-the-world-org/travel-goggles/internal/airports"
	"github.com/save-the-world-org/travel-goggles/internal/route"
)

// Positions the phone might share. mainTerminal is about 100 m north of IAD's estimated anchor, in the Main
// Terminal; the others are far from every walkway.
const (
	mainTerminal = `{"lat":38.9540,"lon":-77.4480,"accuracy":10}`
	iadReference = `{"lat":38.9445,"lon":-77.4558,"accuracy":10}`
	downtownDC   = `{"lat":38.8977,"lon":-77.0365,"accuracy":10}`
)

func TestStartFromHereOff(t *testing.T) {
	h := handlerWith(t, Features{PhoneLocation: true})
	if _, body := get(t, h, "/v1/features"); !strings.Contains(body, `"startFromHere":false`) {
		t.Fatalf("GET /v1/features = %s, want startFromHere false", body)
	}
	p := pair(t, h)
	tok := map[string]string{"X-Pairing-Token": p.Token}
	do(t, h, http.MethodPut, "/v1/pairings/"+p.Code+"/position", mainTerminal, nil)
	for _, path := range []string{"/v1/airports/IAD/here", "/v1/airports/IAD/route?from=here&to=gate-b41"} {
		if status, body := do(t, h, http.MethodGet, path, "", tok); status != http.StatusNotFound {
			t.Errorf("GET %s: %d %s, want 404", path, status, body)
		}
	}
	// Named places route as before.
	if status, body := do(t, h, http.MethodGet, "/v1/airports/IAD/route?from=sec-east&to=gate-b41", "", tok); status != http.StatusOK {
		t.Fatalf("named route: %d %s", status, body)
	}
}

func TestStartFromHere(t *testing.T) {
	h := handlerWith(t, Features{PhoneLocation: true, StartFromHere: true})
	if _, body := get(t, h, "/v1/features"); !strings.Contains(body, `"startFromHere":true`) {
		t.Fatalf("GET /v1/features = %s, want startFromHere true", body)
	}
	p := pair(t, h)
	tok := map[string]string{"X-Pairing-Token": p.Token}
	put := func(body string) { do(t, h, http.MethodPut, "/v1/pairings/"+p.Code+"/position", body, nil) }
	steps := []struct {
		name   string
		before func()
		path   string
		header map[string]string
		status int
		has    string
	}{
		{"nothing shared yet", nil, "/v1/airports/IAD/here", tok, 404, "not sharing"},
		{"unknown token", nil, "/v1/airports/IAD/here", map[string]string{"X-Pairing-Token": "nope"}, 401, "X-Pairing-Token"},
		{"no token", nil, "/v1/airports/IAD/here", nil, 401, "X-Pairing-Token"},
		{"at the reference point on the airfield", func() { put(iadReference) }, "/v1/airports/IAD/here", tok, 404, "100 m"},
		{"downtown Washington", func() { put(downtownDC) }, "/v1/airports/IAD/here", tok, 404, "100 m"},
		{"route from downtown", nil, "/v1/airports/IAD/route?from=here&to=gate-b41", tok, 404, "100 m"},
		{"in the Main Terminal", func() { put(mainTerminal) }, "/v1/airports/IAD/here", tok, 200, `"area":"Main Terminal"`},
		{"route from there", nil, "/v1/airports/IAD/route?from=here&to=gate-b41", tok, 200, `"from":"Where you are"`},
		{"route with an unknown token", nil, "/v1/airports/IAD/route?from=here&to=gate-b41", map[string]string{"X-Pairing-Token": "nope"}, 401, "X-Pairing-Token"},
		{"route to an unknown gate", nil, "/v1/airports/IAD/route?from=here&to=nowhere", tok, 404, "nowhere"},
		{"phone stops", func() { do(t, h, http.MethodDelete, "/v1/pairings/"+p.Code+"/position", "", nil) }, "/v1/airports/IAD/here", tok, 404, "not sharing"},
	}
	for _, s := range steps {
		if s.before != nil {
			s.before()
		}
		status, body := do(t, h, http.MethodGet, s.path, "", s.header)
		t.Logf("%s: GET %s: %d %s", s.name, s.path, status, body)
		if status != s.status || !strings.Contains(body, s.has) {
			t.Fatalf("%s: %d %s, want %d with %q", s.name, status, body, s.status, s.has)
		}
		for _, secret := range []string{"lat", "lon", "38.9", "77.4"} {
			if status == http.StatusOK && strings.Contains(body, secret) {
				t.Fatalf("%s: the response holds %q: %s", s.name, secret, body)
			}
		}
	}
}

func TestRouteFromHereStartsOnTheWalkway(t *testing.T) {
	h := handlerWith(t, Features{PhoneLocation: true, StartFromHere: true})
	p := pair(t, h)
	do(t, h, http.MethodPut, "/v1/pairings/"+p.Code+"/position", mainTerminal, nil)
	tok := map[string]string{"X-Pairing-Token": p.Token}
	_, body := do(t, h, http.MethodGet, "/v1/airports/IAD/here", "", tok)
	var here Here
	if err := json.Unmarshal([]byte(body), &here); err != nil {
		t.Fatal(err)
	}
	_, body = do(t, h, http.MethodGet, "/v1/airports/IAD/route?from=here&to=gate-b41", "", tok)
	var r route.Route
	if err := json.Unmarshal([]byte(body), &r); err != nil {
		t.Fatal(err)
	}
	if r.Legs[0].Path[0] != here.At || !strings.HasPrefix(r.Legs[0].Step, "Walk ") || !strings.Contains(r.Legs[0].Step, " to ") {
		t.Fatalf("here %+v, first leg %+v: want a walk from the snapped point", here, r.Legs[0])
	}
	var feet float64
	for _, tn := range r.Turns {
		feet += tn.Feet
	}
	if feet-r.WalkFeet > 1 || r.WalkFeet-feet > 1 {
		t.Fatalf("turns add up to %.1f ft, route walks %.1f ft", feet, r.WalkFeet)
	}
}

// With START_ON_CORRIDORS and the map lined up, the shared position is placed by the map's gate fit, not the estimated
// anchor, and snaps onto the corridor; here and the route from here agree, and the first turn is the corridor's.
func TestStartOnCorridors(t *testing.T) {
	east := airports.Point{125, -12}
	fm := fakeMap{n: 100,
		placed: map[string]airports.Point{"gate-b30": {-230, 640}, "gate-b41": {-330, 650}, "gate-c5": {900, 1500}},
		places: map[string]airports.Point{"sec-east": east, "st-mt": {6, 84}, "st-b": {-309, 656}},
		corridors: map[[2]string][]airports.Point{
			{"sec-east", "mt-hub"}: {east, {125, 35}, {0, 35}},
		}}
	on := Features{OpenMap: true, OpenMapRoute: true, OpenMapPlaces: true, OpenMapCorridors: true,
		PhoneLocation: true, StartFromHere: true, StartOnCorridors: true}
	// 4 map metres (5 real) east of the corridor's first segment, by the fake map's fit.
	onCorridor := `{"lat":38.95001,"lon":-77.449871,"accuracy":10}`
	h := handlerOpts(t, Options{Features: on, OpenMap: fm})
	p := pair(t, h)
	do(t, h, http.MethodPut, "/v1/pairings/"+p.Code+"/position", onCorridor, nil)
	tok := map[string]string{"X-Pairing-Token": p.Token}

	status, body := do(t, h, http.MethodGet, "/v1/airports/IAD/here", "", tok)
	t.Logf("GET /here: %d %s", status, body)
	var here Here
	if err := json.Unmarshal([]byte(body), &here); err != nil || status != http.StatusOK {
		t.Fatalf("GET /here: %d %s", status, body)
	}
	if math.Hypot(here.At[0]-125, here.At[1]-10) > 0.01 || here.WalkwayMetres != 5 {
		t.Fatalf("here %+v, want (125, 10) on the corridor, 5 m off", here)
	}
	status, body = do(t, h, http.MethodGet, "/v1/airports/IAD/route?from=here&to=gate-b41", "", tok)
	t.Logf("GET /route?from=here: %d %s", status, body)
	var r route.Route
	if err := json.Unmarshal([]byte(body), &r); err != nil || status != http.StatusOK {
		t.Fatalf("route from here: %d %s", status, body)
	}
	if want := []airports.Point{here.At, {125, 35}, {0, 35}}; len(r.Legs[0].Path) < 3 || fmt.Sprint(r.Legs[0].Path[:3]) != fmt.Sprint(want) {
		t.Fatalf("first leg %v, want it to start %v", r.Legs[0].Path, want)
	}
	if tn := r.Turns[0]; tn.Direction != route.TurnLeft || tn.At != (airports.Point{125, 35}) || math.Abs(tn.Metres-25*1.25) > 0.01 {
		t.Fatalf("first turn %+v, want left at the corridor's corner after 31.25 m", tn)
	}
	if r.Placement != "openstreetmap" {
		t.Fatalf("placement %q", r.Placement)
	}
}

// With START_ON_CORRIDORS on but OPEN_MAP_CORRIDORS off, or no map lined up, here and the route from here answer
// byte for byte as they do with it off; with it off they are the answers TestStartFromHere pins.
func TestStartOnCorridorsOff(t *testing.T) {
	fm := fakeMap{n: 100,
		placed: map[string]airports.Point{"gate-b30": {-230, 640}, "gate-b41": {-330, 650}, "gate-c5": {900, 1500}},
		places: map[string]airports.Point{"sec-east": {125, -12}, "st-mt": {6, 84}, "st-b": {-309, 656}},
		corridors: map[[2]string][]airports.Point{
			{"sec-east", "mt-hub"}: {{125, -12}, {125, 35}, {0, 35}},
		}}
	all := Features{OpenMap: true, OpenMapRoute: true, OpenMapPlaces: true, OpenMapCorridors: true,
		PhoneLocation: true, StartFromHere: true}
	noCorridors := all
	noCorridors.OpenMapCorridors = false
	answers := func(f Features, m OpenMap, position string) []string {
		h := handlerOpts(t, Options{Features: f, OpenMap: m})
		p := pair(t, h)
		do(t, h, http.MethodPut, "/v1/pairings/"+p.Code+"/position", position, nil)
		tok := map[string]string{"X-Pairing-Token": p.Token}
		var out []string
		for _, path := range []string{"/v1/airports/IAD/here", "/v1/airports/IAD/route?from=here&to=gate-b41"} {
			status, body := do(t, h, http.MethodGet, path, "", tok)
			out = append(out, fmt.Sprint(status, " ", body))
		}
		return out
	}
	with := func(f Features) Features { f.StartOnCorridors = true; return f }
	for _, tt := range []struct {
		name string
		f    Features
		m    OpenMap
	}{
		{"OPEN_MAP_CORRIDORS off", noCorridors, fm},
		{"the map does not line up", all, fakeMap{n: 100}},
		{"the map cannot be had", all, fakeMap{err: errors.New("down")}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, position := range []string{mainTerminal, `{"lat":38.95001,"lon":-77.449871,"accuracy":10}`} {
				want := answers(tt.f, tt.m, position)
				got := answers(with(tt.f), tt.m, position)
				if fmt.Sprint(got) != fmt.Sprint(want) {
					t.Fatalf("at %s:\n got %v\nwant %v", position, got, want)
				}
				if position == mainTerminal && !strings.HasPrefix(want[0], "200 ") {
					t.Fatalf("GET /here = %s, want 200", want[0])
				}
			}
		})
	}
}

// An airport whose data has no anchor never offers a start from here.
func TestStartFromHereNeedsAnAnchor(t *testing.T) {
	all, err := airports.Load()
	if err != nil {
		t.Fatal(err)
	}
	unanchored := *all["IAD"]
	unanchored.Anchor = nil
	h := New(Options{Version: "test", UI: fstest.MapFS{}, Log: slog.New(slog.DiscardHandler),
		Features: Features{PhoneLocation: true, StartFromHere: true}}, map[string]*airports.Airport{"IAD": &unanchored})
	p := pair(t, h)
	do(t, h, http.MethodPut, "/v1/pairings/"+p.Code+"/position", mainTerminal, nil)
	status, body := do(t, h, http.MethodGet, "/v1/airports/IAD/here", "", map[string]string{"X-Pairing-Token": p.Token})
	if status != http.StatusNotFound || !strings.Contains(body, "not tied") {
		t.Fatalf("%d %s, want 404 saying the map is not tied to the Earth", status, body)
	}
}

func TestStartFromHereLogsNoPosition(t *testing.T) {
	all, err := airports.Load()
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	h := New(Options{Version: "test", UI: fstest.MapFS{}, Log: slog.New(slog.NewJSONHandler(&logs, nil)),
		Features: Features{PhoneLocation: true, StartFromHere: true}}, all)
	p := pair(t, h)
	do(t, h, http.MethodPut, "/v1/pairings/"+p.Code+"/position", mainTerminal, nil)
	tok := map[string]string{"X-Pairing-Token": p.Token}
	do(t, h, http.MethodGet, "/v1/airports/IAD/here", "", tok)
	do(t, h, http.MethodGet, "/v1/airports/IAD/route?from=here&to=gate-b41", "", tok)
	for _, secret := range []string{"38.954", "77.448", p.Token} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("the log holds %s:\n%s", secret, logs.String())
		}
	}
	if !strings.Contains(logs.String(), `"route":"GET /v1/airports/{code}/here"`) {
		t.Fatalf("the log lacks the here call:\n%s", logs.String())
	}
}
