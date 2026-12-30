// Package route finds the quickest way between two places of an airport and describes it.
package route

import (
	"container/heap"
	"errors"
	"fmt"
	"math"
	"slices"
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
	Train       bool             `json:"train" doc:"True for a ride on the airport's train, false for a walk."`
	Metres      float64          `json:"metres" doc:"Length of the leg, in metres."`
	RideMinutes int              `json:"rideMinutes,omitempty" doc:"For a train leg, the ride time the data gives, wait included."`
	Path        []airports.Point `json:"path" doc:"The leg's line, in metres from the airport's centre point."`
	Step        string           `json:"step" doc:"The direction for this leg."`
	area        string           // the area the leg ends in
}

// The kinds of turn.
const (
	TurnLeft     = "left"
	TurnRight    = "right"
	TurnStraight = "straight"
	TurnTrain    = "train"
	TurnArrive   = "arrive"
)

// A heading change under turnDegrees is not a turn; a corner shorter than minRunMetres between two turns is a jog.
const (
	turnDegrees  = 30
	minRunMetres = 10
)

// Turn is the next thing to do on the route and how far to walk to it.
type Turn struct {
	Direction   string         `json:"direction" enum:"left,right,straight,train,arrive" doc:"What to do at the turn: turn left or right, go straight on through a jog, board the airport's train, or arrive."`
	Metres      float64        `json:"metres" doc:"Distance to walk to the turn from the one before, in metres."`
	Feet        float64        `json:"feet" doc:"Distance to walk to the turn from the one before, in feet."`
	RideMinutes int            `json:"rideMinutes,omitempty" doc:"For a train turn, the ride time the data gives, wait included."`
	Step        string         `json:"step" doc:"The turn in words." example:"Turn left"`
	At          airports.Point `json:"at" doc:"Where the turn happens, in metres from the airport's centre point: the corner, the station the train leaves from, or the gate."`
	Lat         float64        `json:"lat,omitempty" doc:"Where the turn happens in the real world, when the map is lined up with it (TURN_BY_LOCATION)."`
	Lon         float64        `json:"lon,omitempty" doc:"Where the turn happens in the real world, when the map is lined up with it (TURN_BY_LOCATION)."`
}

// Route is the quickest way from one place to another.
type Route struct {
	From         string  `json:"from" doc:"Name of the starting point."`
	To           string  `json:"to" doc:"Name of the destination."`
	WalkMetres   float64 `json:"walkMetres" doc:"Distance walked, in metres: the length of the walking legs."`
	WalkFeet     float64 `json:"walkFeet" doc:"Distance walked, in feet."`
	WalkMinutes  int     `json:"walkMinutes" doc:"Walking time at 1.3 m/s, rounded up to the next minute."`
	TrainMinutes int     `json:"trainMinutes" doc:"Ride time on the airport's train of all the train legs."`
	Minutes      int     `json:"minutes" doc:"About how long the route takes: walking time plus train time."`
	Legs         []Leg   `json:"legs" doc:"The route's legs, in order."`
	Turns        []Turn  `json:"turns" doc:"The route's turns, in order, each with the walk to it; the last is the arrival. The feet add up to walkFeet."`
	Placement    string  `json:"placement" enum:"schematic,openstreetmap" doc:"Where the places the route runs through sit: on the hand-traced schematic, or where OpenStreetMap puts the gates, with distances in real metres (OPEN_MAP_ROUTE)."`
}

// MaxSnapMetres is how far from a walkway a position may be and still snap to it.
const MaxSnapMetres = 100

// HereID is the id of the start FindFrom adds at a snapped position; HereName is its name.
const (
	HereID   = "here"
	HereName = "Where you are"
)

// Snapped is a position moved onto the nearest walking edge.
type Snapped struct {
	At       airports.Point // the point on the edge
	Area     string         // the area of the edge's nearer end
	Edge     airports.Edge  // the edge, as the airport lists it
	Fraction float64        // how far along the edge At is, from 0 at its From to 1 at its To
	Metres   float64        // the distance from the position to At
	// Path is the edge's line from its From to its To that SnapAlong snapped onto, and Seg the index of its segment At
	// lies on; Path is nil for Snap, whose split halves walk straight.
	Path []airports.Point
	Seg  int
}

// Snap moves p onto the nearest walking edge, never a train edge. It answers false when every walkway is more
// than MaxSnapMetres away.
func Snap(a *airports.Airport, p airports.Point) (Snapped, bool) {
	best := Snapped{Metres: math.Inf(1)}
	for _, e := range a.Edges {
		if e.Train {
			continue
		}
		from, to := a.Node(e.From), a.Node(e.To)
		f, at := nearest(p, from.At, to.At)
		if d := math.Hypot(p[0]-at[0], p[1]-at[1]); d < best.Metres {
			area := from.Area
			if f > 0.5 {
				area = to.Area
			}
			best = Snapped{At: at, Area: area, Edge: e, Fraction: f, Metres: d}
		}
	}
	return best, best.Metres <= MaxSnapMetres
}

// SnapAlong moves p onto the nearest point of a walking edge's Path, its corridor where it has one, never a train
// edge, measuring in real metres (START_ON_CORRIDORS). Fraction is how far along the path At is. It answers false when
// every walkway is more than MaxSnapMetres real metres away.
func SnapAlong(a *airports.Airport, p airports.Point) (Snapped, bool) {
	best := Snapped{Metres: math.Inf(1)}
	scale := a.MetresPer()
	for _, e := range a.Edges {
		if e.Train {
			continue
		}
		line := a.Path(e.From, e.To)
		total, along := airports.PathLength(line), 0.0
		for i := 1; i < len(line); i++ {
			f, at := nearest(p, line[i-1], line[i])
			seg := math.Hypot(line[i][0]-line[i-1][0], line[i][1]-line[i-1][1])
			if d := math.Hypot(p[0]-at[0], p[1]-at[1]) * scale; d < best.Metres {
				frac := 0.0
				if total > 0 {
					frac = (along + f*seg) / total
				}
				area := a.Node(e.From).Area
				if frac > 0.5 {
					area = a.Node(e.To).Area
				}
				best = Snapped{At: at, Area: area, Edge: e, Fraction: frac, Metres: d, Path: line, Seg: i - 1}
			}
			along += seg
		}
	}
	return best, best.Metres <= MaxSnapMetres
}

// nearest answers the point of the segment u-v closest to p, and how far along the segment it is.
func nearest(p, u, v airports.Point) (float64, airports.Point) {
	dx, dy := v[0]-u[0], v[1]-u[1]
	l2 := dx*dx + dy*dy
	if l2 == 0 {
		return 0, u
	}
	f := math.Max(0, math.Min(1, ((p[0]-u[0])*dx+(p[1]-u[1])*dy)/l2))
	return f, airports.Point{u[0] + f*dx, u[1] + f*dy}
}

// graph is the walkway graph a search runs on: the airport's own, or one with a start split into an edge.
type graph struct {
	node  func(id string) *airports.Node
	edges []airports.Edge
	train string  // the airport's train name, for the steps
	scale float64 // real metres per map metre, the airport's MetresPer
	// path answers the line walked from one node to the other, the airport's Path; nil walks straight.
	path func(from, to string) []airports.Point
}

// line answers the points walked along e from its From to its To.
func (g graph) line(e airports.Edge) []airports.Point {
	if g.path != nil && !e.Train {
		return g.path(e.From, e.To)
	}
	return []airports.Point{g.node(e.From).At, g.node(e.To).At}
}

func (g graph) length(e airports.Edge) float64 {
	return airports.PathLength(g.line(e)) * g.scale
}

// Find answers the quickest route from node from to node to, by walking time plus train ride time.
func Find(a *airports.Airport, from, to string) (*Route, error) {
	src, dst := a.Node(from), a.Node(to)
	if src == nil || dst == nil {
		return nil, fmt.Errorf("unknown place %q or %q", from, to)
	}
	return search(graph{a.Node, a.Edges, a.TrainName, a.MetresPer(), a.Path}, src, dst)
}

// FindFrom answers the quickest route from the snapped position s to node to. The start is a point named HereName
// that splits s's edge in two.
func FindFrom(a *airports.Airport, s Snapped, to string) (*Route, error) {
	dst := a.Node(to)
	if dst == nil {
		return nil, fmt.Errorf("unknown place %q", to)
	}
	here := &airports.Node{ID: HereID, Name: HereName, Area: s.Area, At: s.At}
	edges := make([]airports.Edge, 0, len(a.Edges)+1)
	for _, e := range a.Edges {
		if e == s.Edge {
			edges = append(edges, airports.Edge{From: e.From, To: HereID, Via: e.Via}, airports.Edge{From: HereID, To: e.To, Via: e.Via})
			continue
		}
		edges = append(edges, e)
	}
	node := func(id string) *airports.Node {
		if id == HereID {
			return here
		}
		return a.Node(id)
	}
	// The split edge's halves walk its Path on either side of the snapped point, or straight when s has none; every
	// other edge keeps its path.
	path := func(from, to string) []airports.Point {
		if from != HereID && to != HereID {
			return a.Path(from, to)
		}
		if s.Path == nil {
			return []airports.Point{node(from).At, node(to).At}
		}
		end := from // the split edge's end this half reaches
		if from == HereID {
			end = to
		}
		var half []airports.Point // the half as the edge runs, From to here or here to To
		if end == s.Edge.From {
			half = append(slices.Clone(s.Path[:s.Seg+1]), s.At)
		} else {
			half = append([]airports.Point{s.At}, s.Path[s.Seg+1:]...)
		}
		if (end == s.Edge.From) != (to == HereID) {
			slices.Reverse(half)
		}
		return half
	}
	return search(graph{node, edges, a.TrainName, a.MetresPer(), path}, here, dst)
}

// search runs Dijkstra from src to dst over g and describes the route.
func search(g graph, src, dst *airports.Node) (*Route, error) {
	from, to := src.ID, dst.ID
	adj := map[string][]airports.Edge{}
	for _, e := range g.edges {
		adj[e.From] = append(adj[e.From], e)
		adj[e.To] = append(adj[e.To], airports.Edge{From: e.To, To: e.From, Via: e.Via, Train: e.Train, RideMinutes: e.RideMinutes})
	}
	cost := func(e airports.Edge) float64 {
		if e.Train {
			return float64(e.RideMinutes) * 60
		}
		return g.length(e) / WalkSpeed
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
	return describe(g, src, dst, edges), nil
}

// describe groups the edges into legs, each walk or one train ride, and sums the figures.
func describe(g graph, src, dst *airports.Node, edges []airports.Edge) *Route {
	r := &Route{From: src.Name, To: dst.Name, Legs: []Leg{}}
	for i := 0; i < len(edges); {
		j := i
		for j < len(edges) && edges[j].Train == edges[i].Train {
			j++
		}
		leg := Leg{Train: edges[i].Train, Path: []airports.Point{g.node(edges[i].From).At}}
		via := ""
		for _, e := range edges[i:j] {
			leg.Metres += g.length(e)
			leg.RideMinutes += e.RideMinutes
			line := g.line(e)
			// A node off the corridors is reached and left by one spur: walk on past it instead.
			if n := len(leg.Path); n > 1 && len(line) > 2 && leg.Path[n-2] == line[1] {
				spur := leg.Path[n-1]
				leg.Metres -= 2 * math.Hypot(spur[0]-line[1][0], spur[1]-line[1][1]) * g.scale
				leg.Path, line = leg.Path[:n-1], line[1:]
			}
			leg.Path = append(leg.Path, line[1:]...)
			if via == "" {
				via = e.Via
			}
		}
		end := g.node(edges[j-1].To)
		leg.area = end.Area
		if leg.Train {
			leg.Step = fmt.Sprintf("Take the %s to %s (about %d min)", g.train, end.Area, leg.RideMinutes)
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
	r.Turns = turns(r.Legs, dst.Name, g.scale)
	return r
}

// turns reads the turns off the legs' paths, measuring each run in real metres at scale real metres per map metre.
// Points have X east and Y toward the concourses, so a positive cross product of two headings is a left turn.
// Heading changes under turnDegrees add to the run, measured from the heading the run started on; a corner shorter
// than minRunMetres that comes back to that heading is straight on.
func turns(legs []Leg, dest string, scale float64) []Turn {
	out := []Turn{}
	var run float64
	var end airports.Point // the last point walked or ridden to
	emit := func(dir, step string, ride int, at airports.Point) {
		out = append(out, Turn{Direction: dir, Metres: run, Feet: run * FeetPerMetre, RideMinutes: ride, Step: step, At: at})
		run = 0
	}
	side := func(deg float64) string {
		if deg > 0 {
			return TurnLeft
		}
		return TurnRight
	}
	for _, l := range legs {
		if len(l.Path) > 0 {
			end = l.Path[len(l.Path)-1]
		}
		if l.Train {
			var station airports.Point
			if len(l.Path) > 0 {
				station = l.Path[0]
			}
			emit(TurnTrain, fmt.Sprintf("Train to %s, about %d min", l.area, l.RideMinutes), l.RideMinutes, station)
			continue
		}
		// segs[i] runs from corner[i] to the next point.
		var segs, corner []airports.Point
		for i := 1; i < len(l.Path); i++ {
			if s := (airports.Point{l.Path[i][0] - l.Path[i-1][0], l.Path[i][1] - l.Path[i-1][1]}); s != (airports.Point{}) {
				segs, corner = append(segs, s), append(corner, l.Path[i-1])
			}
		}
		var ref airports.Point
		for i := 0; i < len(segs); i++ {
			s, n := segs[i], math.Hypot(segs[i][0], segs[i][1])*scale
			if i == 0 {
				ref, run = s, run+n
				continue
			}
			deg := angle(ref, s)
			switch {
			case math.Abs(deg) < turnDegrees:
				run += n
			case n < minRunMetres && i+1 < len(segs):
				next := angle(ref, segs[i+1])
				if math.Abs(next) < turnDegrees {
					emit(TurnStraight, "Go straight on", 0, corner[i])
				} else {
					emit(side(next), "Turn "+side(next), 0, corner[i])
					ref = segs[i+1]
				}
				run = n
			default:
				emit(side(deg), "Turn "+side(deg), 0, corner[i])
				ref, run = s, n
			}
		}
	}
	emit(TurnArrive, dest, 0, end)
	return out
}

// angle is the signed change of heading from a to b, in degrees: positive turns left.
func angle(a, b airports.Point) float64 {
	return math.Atan2(a[0]*b[1]-a[1]*b[0], a[0]*b[0]+a[1]*b[1]) * 180 / math.Pi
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
