// Package server serves the /v1 API and the glasses' UI.
package server

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"reflect"
	"sort"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/save-the-world-org/travel-goggles/internal/airports"
	"github.com/save-the-world-org/travel-goggles/internal/osmmap"
	"github.com/save-the-world-org/travel-goggles/internal/pairing"
	"github.com/save-the-world-org/travel-goggles/internal/route"
)

// AirportSummary is one airport the app covers.
type AirportSummary struct {
	Code string `json:"code" example:"IAD"`
	Name string `json:"name" example:"Washington Dulles International"`
	City string `json:"city" example:"Dulles, Virginia"`
}

// NearAirport is an airport in a list sorted by distance from a given point.
type NearAirport struct {
	AirportSummary
	DistanceKm *float64 `json:"distanceKm,omitempty" doc:"Great-circle distance from lat and lon to the airport's reference point, to 0.1 km. Only when lat and lon are given."`
}

// Place is a point a traveler can pick: a gate, a security checkpoint or a station of the airport's train.
type Place struct {
	ID   string         `json:"id" example:"gate-b41"`
	Name string         `json:"name" example:"Gate B41"`
	Kind string         `json:"kind" enum:"gate,checkpoint,station"`
	Area string         `json:"area" example:"Concourse B"`
	At   airports.Point `json:"at" doc:"Position in metres from the airport's centre point."`
}

// AirportDetail is an airport's map and the places on it.
type AirportDetail struct {
	AirportSummary
	Source      string             `json:"source" doc:"Where the map and walkways come from."`
	TrainSource string             `json:"trainSource" doc:"Where the train ride times come from."`
	Outlines    []airports.Outline `json:"outlines" doc:"Building footprints, in metres from the airport's centre point."`
	MapSource   string             `json:"mapSource" enum:"schematic,openstreetmap" doc:"Where the outlines come from: the hand-traced schematic, or OpenStreetMap lined up with it (OPEN_MAP)."`
	MapCredit   string             `json:"mapCredit,omitempty" doc:"The credit to show with the map, when its data asks for one." example:"© OpenStreetMap contributors"`
	MapGates    []airports.Point   `json:"mapGates,omitempty" doc:"Gates as OpenStreetMap places them, in metres from the airport's centre point."`
	Places      []Place            `json:"places"`
}

// OpenMap answers an airport's real map, lined up with its schematic; osmmap.Source is one.
type OpenMap interface {
	Get(ctx context.Context, a *airports.Airport) (*osmmap.Map, error)
}

// GateNotFound is the problem detail of a gate the airport doesn't have, with the closest names.
type GateNotFound struct {
	huma.ErrorModel
	Suggestions []string `json:"suggestions" doc:"The closest gate names the airport has."`
}

// Features are the release flags the UI shows or hides behaviour by. They carry no traveler data.
type Features struct {
	TripCard       bool `json:"tripCard" doc:"The trip card: departure time, confirmation code and boarding countdowns, kept on the glasses (TRIP_CARD)."`
	OpenMap        bool `json:"openMap" doc:"The airport's real outlines from OpenStreetMap under the route, with its credit (OPEN_MAP)."`
	OpenMapRoute   bool `json:"openMapRoute" doc:"The route, its distance and turns worked out on the gates where OpenStreetMap puts them, in real metres (OPEN_MAP_ROUTE, with OPEN_MAP)."`
	WalkingView    bool `json:"walkingView" doc:"The walking view: the next turn and the feet to it, opened when a route starts (WALKING_VIEW)."`
	PhoneLocation  bool `json:"phoneLocation" doc:"Sharing the phone's location with the glasses through a pairing, held in memory only (PHONE_LOCATION)."`
	StartFromHere  bool `json:"startFromHere" doc:"Directions from where the paired phone is, snapped to the nearest walkway (START_FROM_HERE, with PHONE_LOCATION)."`
	TurnByLocation bool `json:"turnByLocation" doc:"The walking view counts down to and moves on at each turn by the shared location; the route's turns carry lat and lon (TURN_BY_LOCATION)."`
	WaitingView    bool `json:"waitingView" doc:"The waiting view: only the gate and boarding time, chosen by hand or opened on reaching the gate (WAITING_VIEW)."`
	BoardingView   bool `json:"boardingView" doc:"The boarding view: the gate and flight, and the seat and group kept on the glasses, opened when boarding starts (BOARDING_VIEW, with TRIP_CARD)."`
	CabinOverview  bool `json:"cabinOverview" doc:"An outline of the cabin on the boarding view with the trip card's seat marked (CABIN_OVERVIEW, with BOARDING_VIEW and TRIP_CARD)."`
	// DFWDirections serves DFW (DFW_DIRECTIONS). The binary drops DFW from the airports it serves when it is off, so
	// the UI never needs it.
	DFWDirections bool `json:"-"`
	// BNEDirections serves BNE (BNE_DIRECTIONS), dropped by the binary while off in the same way.
	BNEDirections bool `json:"-"`
	// OpenMapPlaces runs the route on the checkpoints and stations where OpenStreetMap puts them too
	// (OPEN_MAP_PLACES, with OPEN_MAP_ROUTE). The UI does not branch on it.
	OpenMapPlaces bool `json:"-"`
	// OpenMapCorridors walks the route along OpenStreetMap's indoor corridors where they fit (OPEN_MAP_CORRIDORS,
	// with OPEN_MAP_PLACES). The UI does not branch on it.
	OpenMapCorridors bool `json:"-"`
	// StartOnCorridors places the shared position by the real map's gate fit and snaps it along the corridors, so a
	// route from where you are starts on them (START_ON_CORRIDORS, with START_FROM_HERE and OPEN_MAP_CORRIDORS). The
	// UI does not branch on it.
	StartOnCorridors bool `json:"-"`
}

type featuresOutput struct{ Body Features }

type listAirportsInput struct {
	Lat  float64 `query:"lat" minimum:"-90" maximum:"90" doc:"Latitude to sort the airports by distance from; give it with lon." example:"38.9531"`
	Lon  float64 `query:"lon" minimum:"-180" maximum:"180" doc:"Longitude to sort the airports by distance from; give it with lat." example:"-77.4565"`
	near bool
}

// Resolve tells a point given from none, and refuses half of one, or NaN, which passes the range checks.
func (in *listAirportsInput) Resolve(ctx huma.Context) []error {
	u := ctx.URL()
	q := u.Query()
	if q.Has("lat") != q.Has("lon") {
		return []error{&huma.ErrorDetail{Message: "give lat and lon together, or neither", Location: "query.lat", Value: q.Get("lat")}}
	}
	if math.IsNaN(in.Lat) || math.IsNaN(in.Lon) {
		return []error{&huma.ErrorDetail{Message: "lat and lon must be numbers", Location: "query.lat"}}
	}
	in.near = q.Has("lat")
	return nil
}

type listAirportsOutput struct {
	Body struct {
		Items []NearAirport `json:"items"`
	}
}

type airportInput struct {
	Code string `path:"code" example:"IAD"`
}

type airportOutput struct{ Body AirportDetail }

type gateInput struct {
	Code string `path:"code" example:"IAD"`
	Gate string `path:"gate" example:"B41"`
}

type gateOutput struct{ Body Place }

type routeInput struct {
	Code  string `path:"code" example:"IAD"`
	From  string `query:"from" required:"true" doc:"Id of the starting place, or here for where the paired phone is (START_FROM_HERE)." example:"sec-east"`
	To    string `query:"to" required:"true" doc:"Id of the destination place." example:"gate-b41"`
	Token string `header:"X-Pairing-Token" doc:"With from=here, the token the glasses got when they made the pairing."`
}

type routeOutput struct{ Body route.Route }

func place(n airports.Node) Place {
	return Place{ID: n.ID, Name: n.Name, Kind: n.Kind, Area: n.Area, At: n.At}
}

// Register adds the /v1 operations to api, with pairings relayed through store. maps serves the real map while
// f.OpenMap is on; nil leaves the schematic.
func Register(api huma.API, all map[string]*airports.Airport, f Features, maps OpenMap, store *pairing.Store) {
	registerPairings(api, f.PhoneLocation, store)

	lookup := func(code string) (*airports.Airport, error) {
		if a := all[strings.ToUpper(code)]; a != nil {
			return a, nil
		}
		return nil, huma.Error404NotFound(fmt.Sprintf("airport %s is not covered; GET /v1/airports lists those that are", code))
	}

	// onMap answers the airport a route at a runs on, the real map when it could be had, and the route's placement.
	// With the real map lined up the route runs through the gates where OpenStreetMap puts them (and its checkpoints
	// and stations, with OPEN_MAP_PLACES, and along its corridors, with OPEN_MAP_CORRIDORS), in real metres; otherwise
	// on the schematic. osmmap logs why a map cannot be had.
	onMap := func(ctx context.Context, a *airports.Airport) (*airports.Airport, *osmmap.Map, string) {
		var m *osmmap.Map
		if f.OpenMap && maps != nil && (f.OpenMapRoute || f.TurnByLocation) {
			if got, err := maps.Get(ctx, a); err == nil {
				m = got
			}
		}
		if f.OpenMapRoute && m != nil && m.Route(f.OpenMapPlaces, f.OpenMapCorridors) != nil {
			return m.Route(f.OpenMapPlaces, f.OpenMapCorridors), m, "openstreetmap"
		}
		return a, m, "schematic"
	}
	// alongOn answers how to place a shared position on the lined-up map m, by its gate fit, when START_ON_CORRIDORS
	// is on; nil keeps the airport's estimated anchor and the straight walkways.
	alongOn := func(m *osmmap.Map, placement string) func(lat, lon float64) airports.Point {
		if !f.StartOnCorridors || !f.OpenMapCorridors || placement != "openstreetmap" || m == nil {
			return nil
		}
		return m.ToMap
	}

	huma.Register(api, huma.Operation{
		OperationID: "get-features", Method: http.MethodGet, Path: "/v1/features",
		Summary: "Get the release flags that are on",
	}, func(ctx context.Context, _ *struct{}) (*featuresOutput, error) {
		return &featuresOutput{Body: f}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-airports", Method: http.MethodGet, Path: "/v1/airports",
		Summary:     "List the airports the app covers",
		Description: "In order of code, or nearest first with each one's distance when lat and lon are given.",
	}, func(ctx context.Context, in *listAirportsInput) (*listAirportsOutput, error) {
		out := &listAirportsOutput{}
		out.Body.Items = []NearAirport{}
		for _, a := range all {
			n := NearAirport{AirportSummary: AirportSummary{a.Code, a.Name, a.City}}
			if in.near {
				d := math.Round(airports.DistanceKm(airports.LatLon{Lat: in.Lat, Lon: in.Lon}, a.Location)*10) / 10
				n.DistanceKm = &d
			}
			out.Body.Items = append(out.Body.Items, n)
		}
		items := out.Body.Items
		sort.Slice(items, func(i, j int) bool {
			if in.near && *items[i].DistanceKm != *items[j].DistanceKm {
				return *items[i].DistanceKm < *items[j].DistanceKm
			}
			return items[i].Code < items[j].Code
		})
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-airport", Method: http.MethodGet, Path: "/v1/airports/{code}",
		Summary: "Get an airport's map and the places a traveler can pick",
	}, func(ctx context.Context, in *airportInput) (*airportOutput, error) {
		a, err := lookup(in.Code)
		if err != nil {
			return nil, err
		}
		out := &airportOutput{Body: AirportDetail{
			AirportSummary: AirportSummary{a.Code, a.Name, a.City},
			Source:         a.Source, TrainSource: a.TrainSource, Outlines: a.Outlines, MapSource: "schematic", Places: []Place{},
		}}
		// When the real map cannot be had, the schematic stays; osmmap logs why.
		places := a
		if f.OpenMap && maps != nil {
			if m, err := maps.Get(ctx, a); err == nil {
				out.Body.Outlines, out.Body.MapGates = m.Outlines, m.Gates
				out.Body.MapSource, out.Body.MapCredit = "openstreetmap", osmmap.Credit
				if p := m.Route(f.OpenMapPlaces, f.OpenMapCorridors); f.OpenMapRoute && p != nil {
					places = p
				}
			}
		}
		for _, n := range places.Places() {
			out.Body.Places = append(out.Body.Places, place(n))
		}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-gate", Method: http.MethodGet, Path: "/v1/airports/{code}/gates/{gate}",
		Summary:     "Look up a gate by the name the traveler typed",
		Description: "Answers 404 with the closest gate names in suggestions when the airport has no such gate.",
		Responses: map[string]*huma.Response{"404": {
			Description: "The airport has no such gate.",
			Content: map[string]*huma.MediaType{"application/problem+json": {
				Schema: api.OpenAPI().Components.Schemas.Schema(reflect.TypeFor[GateNotFound](), true, ""),
			}},
		}},
	}, func(ctx context.Context, in *gateInput) (*gateOutput, error) {
		a, err := lookup(in.Code)
		if err != nil {
			return nil, err
		}
		g, sugg := a.Gate(in.Gate)
		if g == nil {
			return nil, &GateNotFound{
				ErrorModel: huma.ErrorModel{
					Status: http.StatusNotFound, Title: "Not Found",
					Detail: fmt.Sprintf("gate %s is not known at %s; did you mean %s?", in.Gate, a.Code, strings.Join(sugg, ", ")),
				},
				Suggestions: sugg,
			}
		}
		return &gateOutput{Body: place(*g)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-route", Method: http.MethodGet, Path: "/v1/airports/{code}/route",
		Summary:     "Get walking directions between two places",
		Description: "The quickest route by walking time (1.3 m/s) plus the airport's train ride time.",
	}, func(ctx context.Context, in *routeInput) (*routeOutput, error) {
		a, err := lookup(in.Code)
		if err != nil {
			return nil, err
		}
		fromHere := f.StartFromHere && in.From == route.HereID
		for _, id := range []string{in.From, in.To} {
			if fromHere && id == in.From {
				continue
			}
			if n := a.Node(id); n == nil || n.Kind == "" {
				return nil, huma.Error404NotFound(fmt.Sprintf("place %s is not known at %s; GET /v1/airports/%s lists the places", id, a.Code, a.Code))
			}
		}
		a, m, placement := onMap(ctx, a)
		var r *route.Route
		if fromHere {
			s, herr := snapHere(store, a, in.Token, alongOn(m, placement))
			if herr != nil {
				return nil, herr
			}
			r, err = route.FindFrom(a, s, in.To)
		} else {
			r, err = route.Find(a, in.From, in.To)
		}
		if errors.Is(err, route.ErrNoRoute) {
			return nil, huma.Error422UnprocessableEntity(fmt.Sprintf("no walking route from %s to %s at %s", in.From, in.To, a.Code))
		}
		if err != nil {
			return nil, err
		}
		r.Placement = placement
		// Without the real map lined up the turns have no real-world position, and the walking view stays on taps.
		if f.TurnByLocation && m != nil && m.LatLon != nil {
			for i := range r.Turns {
				r.Turns[i].Lat, r.Turns[i].Lon = m.LatLon(r.Turns[i].At)
			}
		}
		return &routeOutput{Body: *r}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-here", Method: http.MethodGet, Path: "/v1/airports/{code}/here",
		Summary:     "Get where the paired phone is, snapped to the nearest walkway",
		Description: "Needs the pairing's token in X-Pairing-Token, never in the address. Answers 401 for a missing or unknown token, and 404 while the phone is not sharing, when the airport's map is not tied to the Earth, or when the phone is more than 100 m from every walkway. The position is used for this request only and never answered.",
	}, func(ctx context.Context, in *hereInput) (*hereOutput, error) {
		if !f.StartFromHere {
			return nil, huma.Error404NotFound("directions from where you are are not on here (START_FROM_HERE)")
		}
		a, err := lookup(in.Code)
		if err != nil {
			return nil, err
		}
		// With START_ON_CORRIDORS the point answered is the one the route from here starts at, on the route's map.
		var toMap func(lat, lon float64) airports.Point
		if f.StartOnCorridors {
			if on, m, placement := onMap(ctx, a); alongOn(m, placement) != nil {
				a, toMap = on, alongOn(m, placement)
			}
		}
		s, err := snapHere(store, a, in.Token, toMap)
		if err != nil {
			return nil, err
		}
		return &hereOutput{Body: Here{At: s.At, Area: s.Area, WalkwayMetres: math.Round(s.Metres)}}, nil
	})
}
