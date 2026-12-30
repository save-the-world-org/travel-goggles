package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/save-the-world-org/travel-goggles/internal/airports"
	"github.com/save-the-world-org/travel-goggles/internal/pairing"
	"github.com/save-the-world-org/travel-goggles/internal/route"
)

// NewPairing is what the glasses get when they make a pairing.
type NewPairing struct {
	Code      string    `json:"code" example:"K7M3QX" doc:"Six characters the glasses show and the phone types. It lets the phone send a position, never read one."`
	Token     string    `json:"token" doc:"The secret only the glasses hold, sent in X-Pairing-Token to read the position."`
	ExpiresAt time.Time `json:"expiresAt" doc:"When the pairing expires unless it is used; each use moves this 15 minutes on."`
}

// SharedPosition is a phone's position as the glasses read it.
type SharedPosition struct {
	Lat      float64   `json:"lat" minimum:"-90" maximum:"90" example:"38.9531"`
	Lon      float64   `json:"lon" minimum:"-180" maximum:"180" example:"-77.4565"`
	Accuracy float64   `json:"accuracy" minimum:"0" maximum:"100000" doc:"Radius of uncertainty in metres, as the phone reports it." example:"12"`
	At       time.Time `json:"at" doc:"When the phone sent it. It expires 2 minutes later."`
}

type createPairingOutput struct{ Body NewPairing }

type putPositionInput struct {
	Code string `path:"code" example:"K7M3QX"`
	Body struct {
		Lat      float64 `json:"lat" minimum:"-90" maximum:"90" example:"38.9531"`
		Lon      float64 `json:"lon" minimum:"-180" maximum:"180" example:"-77.4565"`
		Accuracy float64 `json:"accuracy" minimum:"0" maximum:"100000" doc:"Radius of uncertainty in metres." example:"12"`
	}
}

type codeInput struct {
	Code string `path:"code" example:"K7M3QX"`
}

type getPositionInput struct {
	Token string `header:"X-Pairing-Token" doc:"The token the glasses got when they made the pairing."`
}

type getPositionOutput struct{ Body SharedPosition }

// Here is where the paired phone is on an airport's map, moved onto the nearest walkway. It carries no latitude or
// longitude.
type Here struct {
	At            airports.Point `json:"at" doc:"The point on the nearest walkway, in metres from the airport's centre point."`
	Area          string         `json:"area" example:"Main Terminal" doc:"The area the walkway is in."`
	WalkwayMetres float64        `json:"walkwayMetres" example:"12" doc:"How far the phone is from that walkway, to the metre."`
}

type hereInput struct {
	Code  string `path:"code" example:"IAD"`
	Token string `header:"X-Pairing-Token" doc:"The token the glasses got when they made the pairing."`
}

type hereOutput struct{ Body Here }

// snapHere reads the position of the pairing with token, places it on a's map and snaps it to the nearest walkway.
// With toMap, the real map's gate fit, it places it by that and snaps it along a's corridors (START_ON_CORRIDORS);
// without, by a's estimated anchor onto the straight walkways. The position is used for this call and dropped.
func snapHere(store *pairing.Store, a *airports.Airport, token string, toMap func(lat, lon float64) airports.Point) (route.Snapped, error) {
	p, err := store.Get(token)
	if errors.Is(err, pairing.ErrUnauthorized) {
		return route.Snapped{}, huma.Error401Unauthorized("send the token the glasses got when they made the pairing in X-Pairing-Token")
	}
	if err != nil {
		return route.Snapped{}, huma.Error404NotFound("the phone is not sharing its location")
	}
	snap := route.Snap
	at, ok := a.ToMap(airports.LatLon{Lat: p.Lat, Lon: p.Lon})
	if toMap != nil {
		snap, at, ok = route.SnapAlong, toMap(p.Lat, p.Lon), true
	}
	if !ok {
		return route.Snapped{}, huma.Error404NotFound(fmt.Sprintf("%s's map is not tied to the Earth yet; pick a starting point", a.Code))
	}
	s, ok := snap(a, at)
	if !ok {
		return route.Snapped{}, huma.Error404NotFound(fmt.Sprintf("the phone is more than %d m from every walkway at %s; pick a starting point", route.MaxSnapMetres, a.Code))
	}
	return s, nil
}

// registerPairings adds the pairing operations, which relay a phone's position to the glasses in memory only. They
// answer 404 while on is false.
func registerPairings(api huma.API, on bool, store *pairing.Store) {
	off := func() error {
		return huma.Error404NotFound("sharing the phone's location is not on here (PHONE_LOCATION)")
	}
	notFound := func(code string) error {
		return huma.Error404NotFound("pairing " + code + " is not open or has expired; make a new one on the glasses")
	}

	huma.Register(api, huma.Operation{
		OperationID: "create-pairing", Method: http.MethodPost, Path: "/v1/pairings",
		Summary:       "Make a pairing the phone can share its location through",
		Description:   "Answers 503 when too many pairings are open. Nothing is stored: a restart forgets every pairing.",
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, _ *struct{}) (*createPairingOutput, error) {
		if !on {
			return nil, off()
		}
		p, err := store.Create()
		if errors.Is(err, pairing.ErrFull) {
			return nil, huma.Error503ServiceUnavailable("too many pairings are open; try again in a few minutes")
		}
		if err != nil {
			return nil, err
		}
		return &createPairingOutput{Body: NewPairing{Code: p.Code, Token: p.Token, ExpiresAt: p.ExpiresAt}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "put-pairing-position", Method: http.MethodPut, Path: "/v1/pairings/{code}/position",
		Summary:       "Share the phone's position with the paired glasses",
		Description:   "The position is held in memory only and expires 2 minutes after the last one sent.",
		DefaultStatus: http.StatusNoContent,
		MaxBodyBytes:  1024,
	}, func(ctx context.Context, in *putPositionInput) (*struct{}, error) {
		if !on {
			return nil, off()
		}
		if err := store.Put(in.Code, in.Body.Lat, in.Body.Lon, in.Body.Accuracy); err != nil {
			return nil, notFound(in.Code)
		}
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "delete-pairing-position", Method: http.MethodDelete, Path: "/v1/pairings/{code}/position",
		Summary:       "Stop sharing the phone's position",
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *codeInput) (*struct{}, error) {
		if !on {
			return nil, off()
		}
		if err := store.Clear(in.Code); err != nil {
			return nil, notFound(in.Code)
		}
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-pairing-position", Method: http.MethodGet, Path: "/v1/pairing/position",
		Summary:     "Read the position the paired phone shares",
		Description: "Needs the pairing's token in X-Pairing-Token, never in the address. Answers 401 for a missing or unknown token and 404 while no fresh position is shared.",
	}, func(ctx context.Context, in *getPositionInput) (*getPositionOutput, error) {
		if !on {
			return nil, off()
		}
		p, err := store.Get(in.Token)
		if errors.Is(err, pairing.ErrUnauthorized) {
			return nil, huma.Error401Unauthorized("send the token the glasses got when they made the pairing in X-Pairing-Token; the code alone cannot read a position")
		}
		if err != nil {
			return nil, huma.Error404NotFound("the phone is not sharing its location")
		}
		return &getPositionOutput{Body: SharedPosition{Lat: p.Lat, Lon: p.Lon, Accuracy: p.Accuracy, At: p.At}}, nil
	})
}
