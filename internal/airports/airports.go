// Package airports holds the walking data of the airports Travel Goggles covers. The data ships in the binary and
// is read-only.
package airports

import (
	"embed"
	"encoding/json"
	"fmt"
	"math"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

//go:embed data/*.json
var dataFS embed.FS

// Kinds of the places a traveler can pick.
const (
	KindGate       = "gate"
	KindCheckpoint = "checkpoint"
	KindStation    = "station"
)

// Point is a position in metres from the airport's centre point: X east, Y toward the concourses.
type Point [2]float64

// Node is a point of the walkway graph. Places a traveler can pick have a Name and a Kind.
type Node struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	Kind string `json:"kind,omitempty"`
	Area string `json:"area"`
	At   Point  `json:"at"`
	// OSM picks the OpenStreetMap elements that may be this checkpoint or station, or is nil.
	OSM *OSMMatch `json:"osm,omitempty"`
}

// OSMMatch matches OpenStreetMap elements: each of Tags, and a name holding Name in any case (any name when empty).
type OSMMatch struct {
	Tags map[string]string `json:"tags,omitempty"`
	Name string            `json:"name,omitempty"`
}

// Matches answers whether an element with these tags is one the matcher picks.
func (m *OSMMatch) Matches(tags map[string]string) bool {
	for k, v := range m.Tags {
		if tags[k] != v {
			return false
		}
	}
	return strings.Contains(strings.ToLower(tags["name"]), strings.ToLower(m.Name))
}

// osmWord is what a matcher's tags and name may hold, so they go into an Overpass query as they are.
var osmWord = regexp.MustCompile(`^[A-Za-z0-9_: ]+$`)

// Edge joins two nodes. A train edge is a leg on the airport's train with its ride time; any other edge is walked.
type Edge struct {
	From        string `json:"from"`
	To          string `json:"to"`
	Via         string `json:"via,omitempty"`
	Train       bool   `json:"train,omitempty"`
	RideMinutes int    `json:"rideMinutes,omitempty"`
}

// Length is the distance walked along the edge, its Path, in real metres.
func (a *Airport) Length(e Edge) float64 {
	return PathLength(a.Path(e.From, e.To)) * a.MetresPer()
}

// Path answers the line walked from node from to node to along the edge joining them: the polyline WithPaths gave
// it, reversed when walked from its To to its From, or else the straight line between them. A path's ends are the
// nodes' points.
func (a *Airport) Path(from, to string) []Point {
	if l, ok := a.paths[[2]string{from, to}]; ok {
		return l
	}
	if l, ok := a.paths[[2]string{to, from}]; ok {
		r := slices.Clone(l)
		slices.Reverse(r)
		return r
	}
	return []Point{a.byID[from].At, a.byID[to].At}
}

// WithPaths answers a copy of the airport with each walking edge in paths, by its From and To ids, walked along that
// polyline from its From node to its To node instead of the straight line. The airport itself is left as it is.
func (a *Airport) WithPaths(paths map[[2]string][]Point) *Airport {
	p := *a
	p.paths = paths
	return &p
}

// PathLength is the summed length of the polyline's segments.
func PathLength(l []Point) float64 {
	var d float64
	for i := 1; i < len(l); i++ {
		d += math.Hypot(l[i][0]-l[i-1][0], l[i][1]-l[i-1][1])
	}
	return d
}

// MetresPer answers how many real metres one metre of the map is: 1 for the schematic, the fit's scale for an
// airport Placed by OpenStreetMap.
func (a *Airport) MetresPer() float64 {
	if a.metresPer == 0 {
		return 1
	}
	return a.metresPer
}

// Outline is a building's footprint.
type Outline struct {
	Name   string  `json:"name"`
	Points []Point `json:"points"`
}

// gateRow places gates first..last of a concourse evenly between two nodes, joined in a line.
type gateRow struct {
	Area   string `json:"area"`
	Prefix string `json:"prefix"`
	First  int    `json:"first"`
	Last   int    `json:"last"`
	From   string `json:"from"`
	To     string `json:"to"`
}

// LatLon is a point on the Earth in degrees.
type LatLon struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

// DistanceKm is the great-circle (haversine) distance between a and b, in kilometres.
func DistanceKm(a, b LatLon) float64 {
	const earthKm = 6371.0088
	rad := func(d float64) float64 { return d * math.Pi / 180 }
	dLat, dLon := rad(b.Lat-a.Lat), rad(b.Lon-a.Lon)
	h := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(rad(a.Lat))*math.Cos(rad(b.Lat))*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * earthKm * math.Asin(math.Min(1, math.Sqrt(h)))
}

// earthMetres is the Earth's mean radius, in metres.
const earthMetres = 6371000.0

// Project answers p in metres east and north of origin (equirectangular: close enough across an airport).
func Project(p, origin LatLon) Point {
	k := math.Pi / 180 * earthMetres
	return Point{(p.Lon - origin.Lon) * k * math.Cos(origin.Lat*math.Pi/180), (p.Lat - origin.Lat) * k}
}

// Anchor ties the schematic to the Earth: the point of its origin, and the compass bearing of its +y axis (toward
// the concourses), in degrees clockwise from north.
type Anchor struct {
	LatLon
	RotationDeg float64 `json:"rotationDeg"`
}

// Airport is one airport's map and walkway graph.
type Airport struct {
	Code string `json:"code"`
	Name string `json:"name"`
	City string `json:"city"`
	// Location is the airport's published reference point, which sorts airports by distance; LocationSource says
	// where it comes from.
	Location       LatLon `json:"location"`
	LocationSource string `json:"locationSource"`
	Source         string `json:"source"`
	// TrainName is what the airport's train between terminals is called, such as AeroTrain; a file with train
	// edges needs one.
	TrainName   string    `json:"trainName,omitempty"`
	TrainSource string    `json:"trainSource"`
	Outlines    []Outline `json:"outlines"`
	// OSMBounds is the box (south, west, north, east, in degrees) the terminals and gates are fetched from in
	// OpenStreetMap, or nil where the airport has none.
	OSMBounds *[4]float64 `json:"osmBounds,omitempty"`
	// Anchor places the schematic on the Earth, or is nil where the airport has none; AnchorSource says where it
	// comes from.
	Anchor       *Anchor `json:"anchor,omitempty"`
	AnchorSource string  `json:"anchorSource,omitempty"`
	// OSMPlacesSource says where the nodes' osm matchers come from; a file with matchers needs one.
	OSMPlacesSource string    `json:"osmPlacesSource,omitempty"`
	Nodes           []Node    `json:"nodes"`
	Edges           []Edge    `json:"edges"`
	GateRows        []gateRow `json:"gateRows"`

	byID      map[string]*Node
	rows      []gateRow             // the gate rows parse laid out, which Placed spaces again
	metresPer float64               // real metres per map metre; 0 is 1
	paths     map[[2]string][]Point // walking edges' polylines by From and To, from WithPaths
}

// Placed answers a copy of the airport with each gate, checkpoint and station in pos (by node id) moved there, hubs
// and row ends left where they are, each other gate of a row
// spaced by number between the nearest gates of its row that pos holds (or the row's ends), and every length
// multiplied by metresPer, so that it is in real metres. The airport itself is left as it is.
func (a *Airport) Placed(pos map[string]Point, metresPer float64) *Airport {
	p := *a
	p.Nodes = slices.Clone(a.Nodes)
	p.byID = make(map[string]*Node, len(p.Nodes))
	for i := range p.Nodes {
		p.byID[p.Nodes[i].ID] = &p.Nodes[i]
	}
	p.metresPer = metresPer
	for id, at := range pos {
		if n := p.byID[id]; n != nil && n.Kind != "" {
			n.At = at
		}
	}
	for _, r := range a.rows {
		// ids runs from the row's From end through its gates in order to its To end.
		ids := []string{r.From}
		for g := r.First; g <= r.Last; g++ {
			ids = append(ids, gateID(r.Prefix, g))
		}
		ids = append(ids, r.To)
		lo := 0
		for hi := 1; hi < len(ids); hi++ {
			if _, ok := pos[ids[hi]]; !ok && hi < len(ids)-1 {
				continue
			}
			u, v := p.byID[ids[lo]].At, p.byID[ids[hi]].At
			for i := lo + 1; i < hi; i++ {
				f := float64(i-lo) / float64(hi-lo)
				p.byID[ids[i]].At = Point{u[0] + f*(v[0]-u[0]), u[1] + f*(v[1]-u[1])}
			}
			lo = hi
		}
	}
	return &p
}

func gateID(prefix string, number int) string {
	return strings.ToLower(fmt.Sprintf("gate-%s%d", prefix, number))
}

// ToMap answers where p lies on the schematic, in metres from its centre point, or false where the airport has no
// anchor.
func (a *Airport) ToMap(p LatLon) (Point, bool) {
	if a.Anchor == nil {
		return Point{}, false
	}
	en := Project(p, a.Anchor.LatLon)
	r := a.Anchor.RotationDeg * math.Pi / 180
	c, s := math.Cos(r), math.Sin(r)
	return Point{en[0]*c - en[1]*s, en[0]*s + en[1]*c}, true
}

// Node answers the node with the id, or nil.
func (a *Airport) Node(id string) *Node { return a.byID[id] }

// Places answers the nodes a traveler can pick, checkpoints and stations first, then gates in order.
func (a *Airport) Places() []Node {
	var out []Node
	for _, n := range a.Nodes {
		if n.Kind != "" {
			out = append(out, n)
		}
	}
	rank := map[string]int{KindCheckpoint: 0, KindStation: 1, KindGate: 2}
	sort.SliceStable(out, func(i, j int) bool { return rank[out[i].Kind] < rank[out[j].Kind] })
	return out
}

// maxGateName bounds how much of a typed gate name Gate compares.
const maxGateName = 16

// Gate answers the gate named name (any case, spaces ignored), or nil and the closest names.
func (a *Airport) Gate(name string) (*Node, []string) {
	want := strings.ToUpper(strings.ReplaceAll(name, " ", ""))
	// The name comes from a URL: no gate is this long, so rank on its start and keep the work bounded.
	if len(want) > maxGateName {
		want = want[:maxGateName]
	}
	type cand struct {
		name string
		d    int
	}
	var cands []cand
	for i := range a.Nodes {
		n := &a.Nodes[i]
		if n.Kind != KindGate {
			continue
		}
		if n.Name == "Gate "+want {
			return n, nil
		}
		cands = append(cands, cand{strings.TrimPrefix(n.Name, "Gate "), gateDistance(want, strings.TrimPrefix(n.Name, "Gate "))})
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].d < cands[j].d })
	var out []string
	for i := 0; i < len(cands) && i < 3; i++ {
		out = append(out, cands[i].name)
	}
	return nil, out
}

// gateDistance ranks how close gate got is to the typed want: the edit distance of the names, then how far apart
// the numbers are, so Z99 suggests the highest numbers and B4l suggests B4.
func gateDistance(want, got string) int {
	d := levenshtein(want, got) * 1000
	wn, _ := strconv.Atoi(strings.TrimLeft(want, "ABCDEFGHIJKLMNOPQRSTUVWXYZ"))
	gn, _ := strconv.Atoi(strings.TrimLeft(got, "ABCDEFGHIJKLMNOPQRSTUVWXYZ"))
	if wn > gn {
		return d + wn - gn
	}
	return d + gn - wn
}

func levenshtein(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

// Load reads every airport the binary carries, keyed by code.
func Load() (map[string]*Airport, error) {
	files, err := dataFS.ReadDir("data")
	if err != nil {
		return nil, err
	}
	out := map[string]*Airport{}
	for _, f := range files {
		b, err := dataFS.ReadFile(path.Join("data", f.Name()))
		if err != nil {
			return nil, err
		}
		a, err := parse(b)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name(), err)
		}
		out[a.Code] = a
	}
	return out, nil
}

func parse(b []byte) (*Airport, error) {
	var a Airport
	if err := json.Unmarshal(b, &a); err != nil {
		return nil, err
	}
	if l := a.Location; l == (LatLon{}) || a.LocationSource == "" {
		return nil, fmt.Errorf("airport %s has no location and its source", a.Code)
	} else if l.Lat < -90 || l.Lat > 90 || l.Lon < -180 || l.Lon > 180 {
		return nil, fmt.Errorf("airport %s location %v is out of range", a.Code, l)
	}
	if an := a.Anchor; an != nil {
		if an.Lat < -90 || an.Lat > 90 || an.Lon < -180 || an.Lon > 180 || an.RotationDeg < -360 || an.RotationDeg > 360 {
			return nil, fmt.Errorf("airport %s anchor %+v is out of range", a.Code, *an)
		}
		if a.AnchorSource == "" {
			return nil, fmt.Errorf("airport %s has an anchor but no anchorSource", a.Code)
		}
	}
	a.byID = map[string]*Node{}
	for i := range a.Nodes {
		n := &a.Nodes[i]
		a.byID[n.ID] = n
		if n.OSM == nil {
			continue
		}
		if n.Kind != KindCheckpoint && n.Kind != KindStation {
			return nil, fmt.Errorf("node %s has an osm matcher but is not a checkpoint or station", n.ID)
		}
		if a.OSMPlacesSource == "" {
			return nil, fmt.Errorf("airport %s has osm matchers but no osmPlacesSource", a.Code)
		}
		if n.OSM.Name == "" && len(n.OSM.Tags) == 0 {
			return nil, fmt.Errorf("node %s osm matcher has neither tags nor a name", n.ID)
		}
		if n.OSM.Name != "" && !osmWord.MatchString(n.OSM.Name) {
			return nil, fmt.Errorf("node %s osm name %q may hold only letters, digits, spaces, _ and colons", n.ID, n.OSM.Name)
		}
		for k, v := range n.OSM.Tags {
			if !osmWord.MatchString(k) || !osmWord.MatchString(v) {
				return nil, fmt.Errorf("node %s osm tag %q=%q may hold only letters, digits, spaces, _ and colons", n.ID, k, v)
			}
		}
	}
	for _, r := range a.GateRows {
		from, to := a.byID[r.From], a.byID[r.To]
		if from == nil || to == nil {
			return nil, fmt.Errorf("gate row %s%d-%d: unknown end", r.Prefix, r.First, r.Last)
		}
		n := r.Last - r.First + 1
		prev := r.From
		for i := 0; i < n; i++ {
			f := float64(i+1) / float64(n+1)
			g := Node{
				ID:   gateID(r.Prefix, r.First+i),
				Name: fmt.Sprintf("Gate %s%d", r.Prefix, r.First+i),
				Kind: KindGate,
				Area: r.Area,
				At:   Point{from.At[0] + f*(to.At[0]-from.At[0]), from.At[1] + f*(to.At[1]-from.At[1])},
			}
			a.Nodes = append(a.Nodes, g)
			a.Edges = append(a.Edges, Edge{From: prev, To: g.ID})
			prev = g.ID
		}
		a.Edges = append(a.Edges, Edge{From: prev, To: r.To})
	}
	a.rows, a.GateRows = a.GateRows, nil
	// Appending moved the nodes: index them again.
	a.byID = map[string]*Node{}
	for i := range a.Nodes {
		if a.byID[a.Nodes[i].ID] != nil {
			return nil, fmt.Errorf("node %s is listed twice", a.Nodes[i].ID)
		}
		a.byID[a.Nodes[i].ID] = &a.Nodes[i]
	}
	for _, e := range a.Edges {
		if a.byID[e.From] == nil || a.byID[e.To] == nil {
			return nil, fmt.Errorf("edge %s-%s: unknown node", e.From, e.To)
		}
		if e.Train && e.RideMinutes <= 0 {
			return nil, fmt.Errorf("train edge %s-%s has no ride time", e.From, e.To)
		}
		if e.Train && a.TrainName == "" {
			return nil, fmt.Errorf("airport %s has train edges but no trainName", a.Code)
		}
	}
	return &a, nil
}
