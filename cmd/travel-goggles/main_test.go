package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/save-the-world-org/travel-goggles/internal/airports"
	"github.com/save-the-world-org/travel-goggles/internal/server"
)

func TestFeatures(t *testing.T) {
	tests := []struct {
		tripCard string
		want     bool
	}{
		{"", false},
		{"false", false},
		{"nonsense", false},
		{"true", true},
		{"1", true},
	}
	for _, tt := range tests {
		t.Run(tt.tripCard, func(t *testing.T) {
			got := features(func(k string) string {
				if k == "TRIP_CARD" {
					return tt.tripCard
				}
				return ""
			})
			if got.TripCard != tt.want {
				t.Fatalf("TRIP_CARD=%q: TripCard = %v, want %v", tt.tripCard, got.TripCard, tt.want)
			}
		})
	}
}

func TestFeaturesPhoneLocation(t *testing.T) {
	tests := []struct {
		env  map[string]string
		want server.Features
	}{
		{map[string]string{}, server.Features{}},
		{map[string]string{"PHONE_LOCATION": "false"}, server.Features{}},
		{map[string]string{"PHONE_LOCATION": "true"}, server.Features{PhoneLocation: true}},
		{map[string]string{"PHONE_LOCATION": "1", "TRIP_CARD": "true"}, server.Features{PhoneLocation: true, TripCard: true}},
	}
	for _, tt := range tests {
		if got := features(func(k string) string { return tt.env[k] }); got != tt.want {
			t.Errorf("features(%v) = %+v, want %+v", tt.env, got, tt.want)
		}
	}
}

func TestFeaturesStartFromHere(t *testing.T) {
	tests := []struct {
		env  map[string]string
		want server.Features
	}{
		{map[string]string{}, server.Features{}},
		{map[string]string{"START_FROM_HERE": "true"}, server.Features{}},
		{map[string]string{"START_FROM_HERE": "false", "PHONE_LOCATION": "true"}, server.Features{PhoneLocation: true}},
		{map[string]string{"START_FROM_HERE": "1", "PHONE_LOCATION": "true"}, server.Features{PhoneLocation: true, StartFromHere: true}},
	}
	for _, tt := range tests {
		if got := features(func(k string) string { return tt.env[k] }); got != tt.want {
			t.Errorf("features(%v) = %+v, want %+v", tt.env, got, tt.want)
		}
	}
}

func TestFeaturesOpenMap(t *testing.T) {
	tests := []struct {
		openMap string
		want    bool
	}{
		{"", false},
		{"false", false},
		{"nonsense", false},
		{"true", true},
		{"1", true},
	}
	for _, tt := range tests {
		t.Run(tt.openMap, func(t *testing.T) {
			got := features(func(k string) string {
				if k == "OPEN_MAP" {
					return tt.openMap
				}
				return ""
			})
			if got.OpenMap != tt.want || got.TripCard {
				t.Fatalf("OPEN_MAP=%q: features = %+v, want OpenMap %v and nothing else", tt.openMap, got, tt.want)
			}
		})
	}
}

func TestFeaturesWalkingView(t *testing.T) {
	tests := []struct {
		walkingView string
		want        bool
	}{
		{"", false},
		{"false", false},
		{"nonsense", false},
		{"true", true},
		{"1", true},
	}
	for _, tt := range tests {
		t.Run(tt.walkingView, func(t *testing.T) {
			got := features(func(k string) string {
				if k == "WALKING_VIEW" {
					return tt.walkingView
				}
				return ""
			})
			if got.WalkingView != tt.want || got.TripCard || got.OpenMap {
				t.Fatalf("WALKING_VIEW=%q: features = %+v, want WalkingView %v and nothing else", tt.walkingView, got, tt.want)
			}
		})
	}
}

// DFW_DIRECTIONS off: DFW is neither listed nor answered, as before it was added. On: it is both.
func TestDFWDirections(t *testing.T) {
	all, err := airports.Load()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		env        string
		wantStatus int
	}{
		{"", http.StatusNotFound},
		{"false", http.StatusNotFound},
		{"nonsense", http.StatusNotFound},
		{"true", http.StatusOK},
		{"1", http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.env, func(t *testing.T) {
			f := features(func(k string) string {
				if k == "DFW_DIRECTIONS" {
					return tt.env
				}
				return ""
			})
			if f.DFWDirections != (tt.wantStatus == http.StatusOK) || f.TripCard || f.OpenMap || f.WalkingView {
				t.Fatalf("DFW_DIRECTIONS=%q: features = %+v", tt.env, f)
			}
			h := server.New(server.Options{UI: fstest.MapFS{}, Log: slog.New(slog.NewJSONHandler(io.Discard, nil)), Features: f}, served(all, f))
			get := func(path string) (int, string) {
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
				return rec.Code, rec.Body.String()
			}
			if status, body := get("/v1/airports/DFW"); status != tt.wantStatus {
				t.Fatalf("GET /v1/airports/DFW = %d, want %d: %s", status, tt.wantStatus, body)
			}
			_, list := get("/v1/airports")
			if strings.Contains(list, `"code":"DFW"`) != (tt.wantStatus == http.StatusOK) || !strings.Contains(list, `"code":"IAD"`) {
				t.Fatalf("GET /v1/airports = %s", list)
			}
			if _, body := get("/v1/features"); strings.Contains(body, "DFW") || strings.Contains(body, "dfw") {
				t.Fatalf("GET /v1/features = %s, want no DFW flag", body)
			}
			status, body := get("/v1/airports/DFW/route?from=sec-a&to=gate-d20")
			t.Logf("GET /v1/airports: %s", list)
			t.Logf("GET /v1/airports/DFW/route?from=sec-a&to=gate-d20: %d %s", status, body)
			if status != tt.wantStatus || (status == http.StatusOK && !strings.Contains(body, "Take the Skylink to Terminal D")) {
				t.Fatalf("route: %d %s", status, body)
			}
		})
	}
	if len(all) < 2 || all["DFW"] == nil {
		t.Fatal("served changed the airports it was given")
	}
}

func TestFeaturesTurnByLocation(t *testing.T) {
	tests := []struct {
		turnByLocation string
		want           bool
	}{
		{"", false},
		{"false", false},
		{"nonsense", false},
		{"true", true},
		{"1", true},
	}
	for _, tt := range tests {
		t.Run(tt.turnByLocation, func(t *testing.T) {
			got := features(func(k string) string {
				if k == "TURN_BY_LOCATION" {
					return tt.turnByLocation
				}
				return ""
			})
			if got.TurnByLocation != tt.want || got.TripCard || got.OpenMap || got.WalkingView || got.PhoneLocation || got.StartFromHere {
				t.Fatalf("TURN_BY_LOCATION=%q: features = %+v, want TurnByLocation %v and nothing else", tt.turnByLocation, got, tt.want)
			}
		})
	}
}

func TestFeaturesWaitingView(t *testing.T) {
	tests := []struct {
		waitingView string
		want        bool
	}{
		{"", false},
		{"false", false},
		{"nonsense", false},
		{"true", true},
		{"1", true},
	}
	for _, tt := range tests {
		t.Run(tt.waitingView, func(t *testing.T) {
			got := features(func(k string) string {
				if k == "WAITING_VIEW" {
					return tt.waitingView
				}
				return ""
			})
			if got.WaitingView != tt.want || got.TripCard || got.OpenMap || got.WalkingView || got.PhoneLocation || got.StartFromHere || got.TurnByLocation {
				t.Fatalf("WAITING_VIEW=%q: features = %+v, want WaitingView %v and nothing else", tt.waitingView, got, tt.want)
			}
		})
	}
}

func TestFeaturesBoardingView(t *testing.T) {
	tests := []struct {
		boardingView, tripCard string
		want                   bool
	}{
		{"", "", false},
		{"true", "", false},
		{"", "true", false},
		{"nonsense", "true", false},
		{"false", "true", false},
		{"true", "true", true},
		{"1", "1", true},
	}
	for _, tt := range tests {
		t.Run(tt.boardingView+"/"+tt.tripCard, func(t *testing.T) {
			got := features(func(k string) string {
				switch k {
				case "BOARDING_VIEW":
					return tt.boardingView
				case "TRIP_CARD":
					return tt.tripCard
				}
				return ""
			})
			if got.BoardingView != tt.want || got.OpenMap || got.WalkingView || got.PhoneLocation || got.StartFromHere || got.TurnByLocation || got.WaitingView {
				t.Fatalf("BOARDING_VIEW=%q TRIP_CARD=%q: features = %+v, want BoardingView %v and no other view", tt.boardingView, tt.tripCard, got, tt.want)
			}
		})
	}
}

func TestRunRejectsUnknownCommand(t *testing.T) {
	err := run([]string{"bogus"}, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if err == nil || !strings.Contains(err.Error(), `unknown command "bogus"`) {
		t.Fatalf("run(bogus) = %v, want an unknown command error naming it", err)
	}
}
