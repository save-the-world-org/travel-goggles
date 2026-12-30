// Command travel-goggles serves gate-to-gate walking directions to Ray-Ban Display glasses.
//
//	travel-goggles          serve the API and the UI on $PORT (8080)
//	travel-goggles openapi  print the API's OpenAPI document as YAML
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"strconv"
	"syscall"
	"time"

	"github.com/save-the-world-org/travel-goggles/internal/airports"
	"github.com/save-the-world-org/travel-goggles/internal/osmmap"
	"github.com/save-the-world-org/travel-goggles/internal/server"
	"github.com/save-the-world-org/travel-goggles/web"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(os.Args[1:], log); err != nil {
		log.Error("exit", "error", err.Error())
		os.Exit(1)
	}
}

func run(args []string, log *slog.Logger) error {
	all, err := airports.Load()
	if err != nil {
		return err
	}
	if len(args) > 0 && args[0] == "openapi" {
		b, err := server.NewAPI(http.NewServeMux(), version, all, server.Features{}, nil).OpenAPI().YAML()
		if err != nil {
			return err
		}
		_, err = os.Stdout.Write(b)
		return err
	}
	if len(args) > 0 {
		return fmt.Errorf("unknown command %q; run with no arguments to serve, or openapi", args[0])
	}

	// MEMORY_LIMIT is the container's memory limit in bytes; leave the collector 10% of headroom below it.
	if v, err := strconv.ParseInt(os.Getenv("MEMORY_LIMIT"), 10, 64); err == nil && v > 0 {
		debug.SetMemoryLimit(v / 10 * 9)
	}
	ui, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		return err
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	f := features(os.Getenv)
	all = served(all, f)
	var maps server.OpenMap
	if f.OpenMap {
		// OVERPASS_URL is the Overpass instance the real map comes from; fetch it now so no traveler waits on it.
		src := osmmap.New(os.Getenv("OVERPASS_URL"), log)
		for _, a := range all {
			go func() { _, _ = src.Get(context.Background(), a) }()
		}
		maps = src
	}
	srv := &http.Server{
		Addr: ":" + port,
		Handler: server.New(server.Options{
			Version: version, Zone: os.Getenv("ZONE"), UI: ui, Log: log, Features: f, OpenMap: maps,
		}, all),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("serving", "port", port, "version", version)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	// Stop taking requests, finish those in flight, then exit.
	shut, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := srv.Shutdown(shut); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// features reads the release flags, each off unless its variable parses as true. They are read here and nowhere
// else.
//
//	TRIP_CARD       the trip card on the glasses; retire by 2027-03-31, two weeks after it is on in production
//	OPEN_MAP        the real airport map from OpenStreetMap; retire by 2027-04-30, two weeks after it is on in
//	                production
//	WALKING_VIEW    the walking view with the next turn; retire by 2027-05-31, two weeks after it is on in
//	                production
//	PHONE_LOCATION  sharing the phone's location with the glasses; retire by 2027-04-30, two weeks after it is on in
//	                production
//	START_FROM_HERE directions from where the phone is, which needs PHONE_LOCATION too; retire by 2027-06-30, two
//	                weeks after it is on in production
//	TURN_BY_LOCATION  the walking view following the shared location from turn to turn; needs OPEN_MAP and
//	                  PHONE_LOCATION; retire by 2027-06-30, two weeks after it is on in production
//	DFW_DIRECTIONS  directions at Dallas/Fort Worth; retire by 2027-07-31, two weeks after it is on in production
//	WAITING_VIEW    the waiting view with only the gate and boarding time; retire by 2027-06-30, two weeks after it
//	                is on in production
//	BNE_DIRECTIONS  directions at Brisbane; retire by 2027-08-31, two weeks after it is on in production
//	BOARDING_VIEW   the boarding view with the gate, flight, seat and group, which needs TRIP_CARD too; retire by
//	                2027-07-31, two weeks after it is on in production
//	CABIN_OVERVIEW  the cabin outline with the seat marked on the boarding view, which needs BOARDING_VIEW and
//	                TRIP_CARD too; retire by 2027-08-31, two weeks after it is on in production
//	OPEN_MAP_ROUTE  the route, its distance and turns on the gates where OpenStreetMap puts them, which needs OPEN_MAP
//	                too; retire by 2027-09-30, two weeks after it is on in production
//	OPEN_MAP_PLACES the route starting, boarding and leaving the train at the checkpoints and stations where
//	                OpenStreetMap puts them, which needs OPEN_MAP_ROUTE and OPEN_MAP too; retire by 2027-09-30, two
//	                weeks after it is on in production
//	OPEN_MAP_CORRIDORS  the route's walks along OpenStreetMap's indoor corridors where they fit, which needs
//	                    OPEN_MAP_PLACES, OPEN_MAP_ROUTE and OPEN_MAP too; retire by 2027-09-30, two weeks after it is
//	                    on in production
//	START_ON_CORRIDORS  directions from where the phone is starting on OpenStreetMap's corridors, the position placed
//	                    by the real map's gate fit, which needs START_FROM_HERE, PHONE_LOCATION, OPEN_MAP_CORRIDORS,
//	                    OPEN_MAP_PLACES, OPEN_MAP_ROUTE and OPEN_MAP too; retire by 2027-09-30, two weeks after it is
//	                    on in production
func features(getenv func(string) string) server.Features {
	on := func(name string) bool {
		v, err := strconv.ParseBool(getenv(name))
		return err == nil && v
	}
	return server.Features{
		TripCard:       on("TRIP_CARD"),
		OpenMap:        on("OPEN_MAP"),
		OpenMapRoute:   on("OPEN_MAP_ROUTE") && on("OPEN_MAP"),
		WalkingView:    on("WALKING_VIEW"),
		PhoneLocation:  on("PHONE_LOCATION"),
		StartFromHere:  on("START_FROM_HERE") && on("PHONE_LOCATION"),
		TurnByLocation: on("TURN_BY_LOCATION"),
		DFWDirections:  on("DFW_DIRECTIONS"),
		WaitingView:    on("WAITING_VIEW"),
		BNEDirections:  on("BNE_DIRECTIONS"),
		BoardingView:   on("BOARDING_VIEW") && on("TRIP_CARD"),
		CabinOverview:  on("CABIN_OVERVIEW") && on("BOARDING_VIEW") && on("TRIP_CARD"),
		OpenMapPlaces:  on("OPEN_MAP_PLACES") && on("OPEN_MAP_ROUTE") && on("OPEN_MAP"),
		OpenMapCorridors: on("OPEN_MAP_CORRIDORS") && on("OPEN_MAP_PLACES") && on("OPEN_MAP_ROUTE") &&
			on("OPEN_MAP"),
		StartOnCorridors: on("START_ON_CORRIDORS") && on("START_FROM_HERE") && on("PHONE_LOCATION") &&
			on("OPEN_MAP_CORRIDORS") && on("OPEN_MAP_PLACES") && on("OPEN_MAP_ROUTE") && on("OPEN_MAP"),
	}
}

// served answers the airports to serve: all of them but those whose flag is off.
func served(all map[string]*airports.Airport, f server.Features) map[string]*airports.Airport {
	out := make(map[string]*airports.Airport, len(all))
	for code, a := range all {
		if code == "DFW" && !f.DFWDirections || code == "BNE" && !f.BNEDirections {
			continue
		}
		out[code] = a
	}
	return out
}
