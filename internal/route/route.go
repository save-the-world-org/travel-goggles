// Package route finds the quickest way between two places of an airport and describes it.
package route

import (
	"container/heap"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/save-the-world-org/travel-goggles/internal/airports"
)

// WalkSpeed is the walking speed the times assume, in metres per second.
const WalkSpeed = 1.3

// FeetPerMetre converts metres to feet.
const FeetPerMetre = 3.28084

// ErrNoRoute says the two places are not joined.
var ErrNoRoute = errors.New("no route between the places")

// Leg is a run of the route walked, or ridden on one train.
type Leg struct {
	Train       bool             `json:"train" doc:"True for an AeroTrain ride, false for a walk."`
	Metres      float64          `json:"metres" doc:"Length of the leg, in metres."`
	RideMinutes int              `json:"rideMinutes,omitempty" doc:"For a train leg, the ride time the data gives, wait included."`
	Path        []airports.Point `json:"path" doc:"The leg's line, in metres from the airport's centre point."`
	Step        string           `json:"step" doc:"The direction for this leg."`
}

// Route is the quickest way from one place to another.
type Route struct {
	From         string  `json:"from" doc:"Name of the starting point."`
	To           string  `json:"to" doc:"Name of the destination."`
	WalkMetres   float64 `json:"walkMetres" doc:"Distance walked, in metres: the length of the walking legs."`
	WalkFeet     float64 `json:"walkFeet" doc:"Distance walked, in feet."`
	WalkMinutes  int     `json:"walkMinutes" doc:"Walking time at 1.3 m/s, rounded up to the next minute."`
	TrainMinutes int     `json:"trainMinutes" doc:"AeroTrain ride time of all the train legs."`
	Minutes      int     `json:"minutes" doc:"About how long the route takes: walking time plus train time."`
	Legs         []Leg   `json:"legs" doc:"The route's legs, in order."`
}

// Find answers the quickest route from node from to node to, by walking time plus train ride time.
func Find(a *airports.Airport, from, to string) (*Route, error) {
	src, dst := a.Node(from), a.Node(to)
	if src == nil || dst == nil {
		return nil, fmt.Errorf("unknown place %q or %q", from, to)
	}
	adj := map[string][]airports.Edge{}
	for _, e := range a.Edges {
		adj[e.From] = append(adj[e.From], e)
		adj[e.To] = append(adj[e.To], airports.Edge{From: e.To, To: e.From, Via: e.Via, Train: e.Train, RideMinutes: e.RideMinutes})
	}
	cost := func(e airports.Edge) float64 {
		if e.Train {
			return float64(e.RideMinutes) * 60
		}
		return a.Length(e) / WalkSpeed
	}

	dist := map[string]float64{from: 0}
	prev := map[string]airports.Edge{}
	q := &queue{{from, 0}}
	for q.Len() > 0 {
		cur := heap.Pop(q).(item)
		if cur.cost > dist[cur.id] {
			continue
		}
		if cur.id == to {
			break
		}
		for _, e := range adj[cur.id] {
			c := cur.cost + cost(e)
			if d, ok := dist[e.To]; !ok || c < d {
				dist[e.To] = c
				prev[e.To] = e
				heap.Push(q, item{e.To, c})
			}
		}
	}
	if _, ok := dist[to]; !ok {
		return nil, ErrNoRoute
	}
	var edges []airports.Edge
	for id := to; id != from; id = prev[id].From {
		edges = append([]airports.Edge{prev[id]}, edges...)
	}
	return describe(a, src, dst, edges), nil
}

// describe groups the edges into legs, each walk or one train ride, and sums the figures.
func describe(a *airports.Airport, src, dst *airports.Node, edges []airports.Edge) *Route {
	r := &Route{From: src.Name, To: dst.Name, Legs: []Leg{}}
	for i := 0; i < len(edges); {
		j := i
		for j < len(edges) && edges[j].Train == edges[i].Train {
			j++
		}
		leg := Leg{Train: edges[i].Train, Path: []airports.Point{a.Node(edges[i].From).At}}
		via := ""
		for _, e := range edges[i:j] {
			leg.Metres += a.Length(e)
			leg.RideMinutes += e.RideMinutes
			leg.Path = append(leg.Path, a.Node(e.To).At)
			if via == "" {
				via = e.Via
			}
		}
		end := a.Node(edges[j-1].To)
		if leg.Train {
			leg.Step = fmt.Sprintf("Take the AeroTrain to %s (about %d min)", end.Area, leg.RideMinutes)
			r.TrainMinutes += leg.RideMinutes
		} else {
			var b strings.Builder
			fmt.Fprintf(&b, "Walk %s ft (%s m)", Round(leg.Metres*FeetPerMetre), Round(leg.Metres))
			if via != "" {
				b.WriteString(" through " + via)
			}
			name := end.Name
			if name == "" {
				name = end.Area
			}
			b.WriteString(" to " + name)
			leg.Step = b.String()
			r.WalkMetres += leg.Metres
		}
		r.Legs = append(r.Legs, leg)
		i = j
	}
	r.WalkFeet = r.WalkMetres * FeetPerMetre
	r.WalkMinutes = int(math.Ceil(r.WalkMetres / WalkSpeed / 60))
	r.Minutes = r.WalkMinutes + r.TrainMinutes
	return r
}

// Round writes a distance as whole units with thousands separators.
func Round(v float64) string {
	s := fmt.Sprintf("%d", int(math.Round(v)))
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

type item struct {
	id   string
	cost float64
}

type queue []item

func (q queue) Len() int           { return len(q) }
func (q queue) Less(i, j int) bool { return q[i].cost < q[j].cost }
func (q queue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *queue) Push(x any)        { *q = append(*q, x.(item)) }
func (q *queue) Pop() any {
	old := *q
	it := old[len(old)-1]
	*q = old[:len(old)-1]
	return it
}
