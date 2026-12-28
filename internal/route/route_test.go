package route

import (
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

// Every gate is reachable from every starting point, the distance shown is the walking legs' length to within 1%,
// and the time is that distance at 1.3 m/s rounded up to the minute plus the train legs' ride time.
func TestEveryRouteAddsUp(t *testing.T) {
	a := iad(t)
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
					walked += pathLength(l.Path)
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
		}
	}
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

func TestRound(t *testing.T) {
	tests := map[float64]string{0: "0", 999.4: "999", 1234.5: "1,235", 1234567: "1,234,567"}
	for in, want := range tests {
		if got := Round(in); got != want {
			t.Errorf("Round(%v) = %s, want %s", in, got, want)
		}
	}
}

func TestFindUnknownPlace(t *testing.T) {
	if _, err := Find(iad(t), "sec-east", "nowhere"); err == nil {
		t.Fatal("Find accepted an unknown place")
	}
}
