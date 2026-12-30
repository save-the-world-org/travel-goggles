package main

import (
	"io"
	"log/slog"
	"strings"
	"testing"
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
			if got.TurnByLocation != tt.want || got.TripCard || got.OpenMap || got.WalkingView {
				t.Fatalf("TURN_BY_LOCATION=%q: features = %+v, want TurnByLocation %v and nothing else", tt.turnByLocation, got, tt.want)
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
