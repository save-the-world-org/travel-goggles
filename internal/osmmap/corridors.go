package osmmap

import (
	"container/heap"
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/save-the-world-org/travel-goggles/internal/airports"
)

const (
	maxSnap   = 30.0 // real metres an edge's end may sit from a walkway and still walk along it
	maxDetour = 2.5  // times its straight length a walkway path may be and still replace the straight line
	minStep   = 10.0 // real metres under which an edge's end steps onto the walkway without a corner
)

// walkwaysQuery answers the Overpass statements asking for the indoor walkways inside box.
func walkwaysQuery(box string) string {
	return fmt.Sprintf(`way["highway"="corridor"](%[1]s);way["indoor"="corridor"](%[1]s);way["highway"="footway"]["indoor"="yes"](%[1]s);way["highway"="footway"]["location"="indoor"](%[1]s);`, box)
}

// walkway answers whether a way with these tags is an indoor walkway the route may follow.
func walkway(tags map[string]string) bool {
	switch {
	case tags["highway"] == "corridor", tags["indoor"] == "corridor":
		return true
	case tags["highway"] == "footway":
		return tags["indoor"] == "yes" || tags["location"] == "indoor"
	}
	return false
}

// walkGraph is the walkways lined up on the map: their points, joined along each way and, between ways, only where
// they share an OpenStreetMap node, so corridors on different levels that cross join nowhere.
type walkGraph struct {
	pts  []airports.Point
	adj  [][]int
	segs [][2]int
}

// newWalkGraph lines the elements' walkways up through t and joins them, and answers how many ways it found.
func newWalkGraph(els []element, t similarity, lat0, lon0 float64) (*walkGraph, int) {
	g := &walkGraph{}
	ids := map[string]int{}
	ways := 0
	for _, e := range els {
		if e.Type != "way" || !walkway(e.Tags) || len(e.Geometry) < 2 {
			continue
		}
		ways++
		prev := -1
		for i, p := range e.Geometry {
			// A way without node ids joins others only at the very same coordinates.
			key := fmt.Sprintf("%v,%v", p.Lat, p.Lon)
			if len(e.Nodes) == len(e.Geometry) {
				key = strconv.FormatInt(e.Nodes[i], 10)
			}
			k, ok := ids[key]
			if !ok {
				k, ids[key] = len(g.pts), len(g.pts)
				g.pts = append(g.pts, t.apply(project(p.Lat, p.Lon, lat0, lon0)))
				g.adj = append(g.adj, nil)
			}
			if prev >= 0 && prev != k {
				g.adj[prev], g.adj[k] = append(g.adj[prev], k), append(g.adj[k], prev)
				g.segs = append(g.segs, [2]int{prev, k})
			}
			prev = k
		}
	}
	return g, ways
}

// snap answers the walkway point nearest p, the segment it lies on, and how far it is from p.
func (g *walkGraph) snap(p airports.Point) (airports.Point, int, float64) {
	at, seg, d := airports.Point{}, -1, math.Inf(1)
	for i, s := range g.segs {
		q := closest(p, g.pts[s[0]], g.pts[s[1]])
		if dq := dist(p, q); dq < d {
			at, seg, d = q, i, dq
		}
	}
	return at, seg, d
}

// between answers the shortest line along the walkways from p on segment i to q on segment j (Dijkstra), or nil
// when they do not join.
func (g *walkGraph) between(p airports.Point, i int, q airports.Point, j int) []airports.Point {
	if i == j {
		return []airports.Point{p, q}
	}
	best, prev := make([]float64, len(g.pts)), make([]int, len(g.pts))
	for k := range best {
		best[k], prev[k] = math.Inf(1), -1
	}
	h := &walkQueue{}
	for _, k := range g.segs[i] {
		best[k] = dist(p, g.pts[k])
		heap.Push(h, walkItem{k, best[k]})
	}
	for h.Len() > 0 {
		cur := heap.Pop(h).(walkItem)
		if cur.d > best[cur.k] {
			continue
		}
		for _, n := range g.adj[cur.k] {
			if d := cur.d + dist(g.pts[cur.k], g.pts[n]); d < best[n] {
				best[n], prev[n] = d, cur.k
				heap.Push(h, walkItem{n, d})
			}
		}
	}
	end, d := -1, math.Inf(1)
	for _, k := range g.segs[j] {
		if dk := best[k] + dist(g.pts[k], q); dk < d {
			end, d = k, dk
		}
	}
	if end < 0 {
		return nil
	}
	line := []airports.Point{q}
	for k := end; k >= 0; k = prev[k] {
		line = append(line, g.pts[k])
	}
	line = append(line, p)
	slices.Reverse(line)
	return line
}

// corridors answers a copy of a with each walking edge along the walkways, from its ends' nearest walkway points,
// simplified like the outlines, with how many edges follow them and why each other walking edge stays straight.
// It answers a nil airport when the elements hold no walkways. metresPer is how many real metres one map metre is.
func corridors(a *airports.Airport, els []element, t similarity, lat0, lon0, metresPer float64) (c *airports.Airport, n int, straight []string, ways int) {
	g, ways := newWalkGraph(els, t, lat0, lon0)
	if len(g.segs) == 0 {
		return nil, 0, nil, ways
	}
	paths := map[[2]string][]airports.Point{}
	for _, e := range a.Edges {
		if e.Train {
			continue
		}
		u, v := a.Node(e.From).At, a.Node(e.To).At
		name := e.From + " to " + e.To
		p, i, dp := g.snap(u)
		q, j, dq := g.snap(v)
		if off := max(dp, dq) * metresPer; off > maxSnap {
			straight = append(straight, fmt.Sprintf("%s: an end sits %.0f m from a corridor, over %.0f m", name, off, maxSnap))
			continue
		}
		mid := g.between(p, i, q, j)
		if mid == nil {
			straight = append(straight, name+": its ends' corridors do not join")
			continue
		}
		if l, s := airports.PathLength(mid), dist(u, v); l > maxDetour*s {
			straight = append(straight, fmt.Sprintf("%s: the corridors walk %.1f times its straight line, over %.1f", name, l/s, maxDetour))
			continue
		}
		// A short step onto the walkway is no turn: the line heads for the walkway's next point instead.
		if dq*metresPer < minStep && len(mid) > 1 {
			mid = mid[:len(mid)-1]
		}
		if dp*metresPer < minStep && len(mid) > 0 {
			mid = mid[1:]
		}
		line := simplify(append(append([]airports.Point{u}, mid...), v), tolerance)
		for k := 1; k < len(line)-1; k++ {
			line[k] = round(line[k])
		}
		paths[[2]string{e.From, e.To}] = line
	}
	return a.WithPaths(paths), len(paths), straight, ways
}

// closest answers the point of the segment a-b nearest p.
func closest(p, a, b airports.Point) airports.Point {
	dx, dy := b[0]-a[0], b[1]-a[1]
	l := dx*dx + dy*dy
	if l == 0 {
		return a
	}
	f := max(0, min(1, ((p[0]-a[0])*dx+(p[1]-a[1])*dy)/l))
	return airports.Point{a[0] + f*dx, a[1] + f*dy}
}

func dist(p, q airports.Point) float64 { return math.Hypot(q[0]-p[0], q[1]-p[1]) }

type walkItem struct {
	k int
	d float64
}

type walkQueue []walkItem

func (q walkQueue) Len() int           { return len(q) }
func (q walkQueue) Less(i, j int) bool { return q[i].d < q[j].d }
func (q walkQueue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *walkQueue) Push(x any)        { *q = append(*q, x.(walkItem)) }
func (q *walkQueue) Pop() any {
	old := *q
	it := old[len(old)-1]
	*q = old[:len(old)-1]
	return it
}
