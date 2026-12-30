// Package osmmap fetches an airport's terminal outlines and gates from OpenStreetMap through the Overpass API and
// lines them up with the airport's schematic walkway graph, so the real footprints sit under the route. The data
// (ODbL) is held in memory only and credited on screen; nothing about a traveler is sent.
package osmmap

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/save-the-world-org/travel-goggles/internal/airports"
)

// Credit is the attribution OpenStreetMap's licence asks for wherever its data is shown.
const Credit = "© OpenStreetMap contributors"

// DefaultURL is the public Overpass instance.
const DefaultURL = "https://overpass-api.de/api/interpreter"

const (
	minGates    = 3                // gates matched by ref needed to line the map up
	maxResidual = 60.0             // mean distance, in metres, a matched gate may sit from its schematic gate
	tolerance   = 3.0              // metres the simplified outlines may stray from OpenStreetMap's
	keep        = 24 * time.Hour   // how long a fetched map is served
	backoff     = 5 * time.Minute  // how long after a failure before fetching again
	timeout     = 10 * time.Second // how long one fetch may take
	maxBody     = 8 << 20          // bytes of Overpass answer read
	maxPoints   = 2000             // outline points sent, to keep the airport's answer under 60 KB
	margin      = 300.0            // metres around the schematic an outline may start and still be kept
	maxMoved    = 150.0            // metres a lined-up gate may sit from its schematic gate and still place it
	earthRadius = 6371000.0
)

// Map is an airport's real footprints and gates, in the schematic's metres.
type Map struct {
	Outlines []airports.Outline
	Gates    []airports.Point
	// LatLon answers where a point of the schematic sits in the real world, by undoing the fit; nil when unknown.
	LatLon func(p airports.Point) (lat, lon float64)
	// ToMap answers where a real-world position sits on the schematic, by the same fit: the inverse of LatLon; nil
	// when unknown.
	ToMap func(lat, lon float64) airports.Point
	// Placed is where OpenStreetMap puts each schematic gate it holds, by node id, lined up like the outlines; a gate
	// more than maxMoved from its schematic spot is left out. MetresPer is how many real metres one map metre is.
	Placed    map[string]airports.Point
	MetresPer float64
	// Airport is the airport with its gates Placed and its lengths in real metres, which the route runs on
	// (OPEN_MAP_ROUTE), or nil when fewer than minGates gates could be placed.
	Airport *airports.Airport
	// Places is where OpenStreetMap puts each checkpoint and station its osm matcher finds, by node id, lined up by
	// the gates' fit: the candidate nearest the schematic spot, left out when none is within maxMoved. WithPlaces is
	// Airport with them placed too (OPEN_MAP_PLACES), or nil when Airport is.
	Places     map[string]airports.Point
	WithPlaces *airports.Airport
	// WithCorridors is WithPlaces with each walking edge along OpenStreetMap's indoor walkways where they fit it
	// (OPEN_MAP_CORRIDORS), or nil when OpenStreetMap has no walkways there or WithPlaces is nil. Corridors counts
	// the edges that follow them.
	WithCorridors *airports.Airport
	Corridors     int
	dropped       []string   // the gates left out of Placed for sitting too far off, logged with the fetch
	unplaced      []unplaced // the checkpoints and stations left out of Places, logged with the fetch
	straight      []string   // the walking edges no corridor fits, with why, logged with the fetch
	walkways      int        // the walkway ways found, logged with the fetch
}

type unplaced struct{ name, why string }

// Route answers the airport the route runs on once the map lines up: WithCorridors when corridors and places are on
// and there is one, else WithPlaces when places is on and there is one, else Airport, which may be nil.
func (m *Map) Route(places, corridors bool) *airports.Airport {
	if places && corridors && m.WithCorridors != nil {
		return m.WithCorridors
	}
	if places && m.WithPlaces != nil {
		return m.WithPlaces
	}
	return m.Airport
}

// Source fetches and caches airports' maps. It is safe for concurrent use.
type Source struct {
	url    string
	client *http.Client
	log    *slog.Logger
	now    func() time.Time

	mu    sync.Mutex
	cache map[string]entry
}

type entry struct {
	m   *Map
	err error
	at  time.Time
}

// New answers a Source asking the Overpass instance at endpoint (DefaultURL when empty).
func New(endpoint string, log *slog.Logger) *Source {
	if endpoint == "" {
		endpoint = DefaultURL
	}
	return &Source{url: endpoint, client: &http.Client{Timeout: timeout}, log: log, now: time.Now, cache: map[string]entry{}}
}

// Get answers the airport's map. It fetches at most once a day, and not again for 5 minutes after a failure, so a
// request waits on Overpass at most once; each failed fetch logs one warning saying why.
func (s *Source) Get(ctx context.Context, a *airports.Airport) (*Map, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.cache[a.Code]; ok {
		age := s.now().Sub(e.at)
		if (e.err == nil && age < keep) || (e.err != nil && age < backoff) {
			return e.m, e.err
		}
	}
	// A traveler closing the page should not cancel the fetch every other request shares.
	fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()
	m, err := s.fetch(fctx, a)
	if err != nil {
		s.log.Warn("open map: showing the schematic", "airport", a.Code, "error", err.Error())
	} else {
		s.log.Info("open map: fetched from OpenStreetMap", "airport", a.Code, "outlines", len(m.Outlines), "gates", len(m.Gates))
		for _, g := range m.dropped {
			s.log.Warn("open map: gate sits too far from the schematic's, not placing it", "airport", a.Code, "gate", g, "maxMetres", maxMoved)
		}
		if m.WithPlaces != nil {
			s.log.Info("open map: placed checkpoints and stations", "airport", a.Code, "placed", len(m.Places))
			for _, u := range m.unplaced {
				s.log.Warn("open map: keeping the schematic's spot", "airport", a.Code, "place", u.name, "why", u.why)
			}
			s.log.Info("open map: walking along the corridors", "airport", a.Code, "walkways", m.walkways, "edges", m.Corridors)
			if len(m.straight) > 0 {
				s.log.Warn("open map: walking straight where no corridor fits", "airport", a.Code, "edges", m.straight)
			}
		}
	}
	s.cache[a.Code] = entry{m, err, s.now()}
	return m, err
}

type element struct {
	Type     string            `json:"type"`
	Lat      float64           `json:"lat"`
	Lon      float64           `json:"lon"`
	Tags     map[string]string `json:"tags"`
	Nodes    []int64           `json:"nodes"` // a way's node ids, one per point of Geometry
	Geometry []struct {
		Lat float64 `json:"lat"`
		Lon float64 `json:"lon"`
	} `json:"geometry"`
}

func (s *Source) fetch(ctx context.Context, a *airports.Airport) (*Map, error) {
	if a.OSMBounds == nil {
		return nil, fmt.Errorf("%s has no OpenStreetMap bounds", a.Code)
	}
	b := a.OSMBounds
	box := fmt.Sprintf("%g,%g,%g,%g", b[0], b[1], b[2], b[3])
	q := fmt.Sprintf(`[out:json][timeout:10];(way["aeroway"="terminal"](%[1]s);way["building"="terminal"](%[1]s);node["aeroway"="gate"]["ref"](%[1]s);%[2]s%[3]s);out geom;`, box, placesQuery(a, box), walkwaysQuery(box))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, strings.NewReader(url.Values{"data": {q}}.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "travel-goggles (github.com/save-the-world-org/travel-goggles)")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("overpass did not answer: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("overpass answered %s", resp.Status)
	}
	var body struct {
		Elements []element `json:"elements"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&body); err != nil {
		return nil, fmt.Errorf("overpass answer: %w", err)
	}
	return build(a, body.Elements)
}

// placesQuery answers the Overpass statements asking for the nodes and ways the airport's osm matchers pick, each
// once. parse keeps the matchers' tags and names to letters, digits, spaces, _ and :, so they need no quoting.
func placesQuery(a *airports.Airport, box string) string {
	var out []string
	seen := map[string]bool{}
	for _, n := range a.Nodes {
		if n.OSM == nil {
			continue
		}
		keys := make([]string, 0, len(n.OSM.Tags))
		for k := range n.OSM.Tags {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		var q strings.Builder
		q.WriteString("nw")
		for _, k := range keys {
			fmt.Fprintf(&q, `["%s"="%s"]`, k, n.OSM.Tags[k])
		}
		if n.OSM.Name != "" {
			fmt.Fprintf(&q, `["name"~"%s",i]`, n.OSM.Name)
		}
		fmt.Fprintf(&q, "(%s);", box)
		if s := q.String(); !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return strings.Join(out, "")
}

// at answers where an element sits: a node's point, or the middle of a way's points.
func (e element) at() (lat, lon float64, ok bool) {
	if e.Type == "node" {
		return e.Lat, e.Lon, true
	}
	g := e.Geometry
	// A closed way repeats its first point.
	if len(g) > 1 && g[0] == g[len(g)-1] {
		g = g[:len(g)-1]
	}
	if e.Type != "way" || len(g) == 0 {
		return 0, 0, false
	}
	for _, p := range g {
		lat, lon = lat+p.Lat/float64(len(g)), lon+p.Lon/float64(len(g))
	}
	return lat, lon, true
}

// places lines up the elements the airport's osm matchers pick through t, and answers each checkpoint and station
// at its candidate nearest the schematic spot, with those it leaves out and why.
func places(a *airports.Airport, els []element, t similarity, lat0, lon0 float64) (map[string]airports.Point, []unplaced) {
	out := map[string]airports.Point{}
	var left []unplaced
	for _, n := range a.Nodes {
		if n.OSM == nil {
			continue
		}
		best, d := airports.Point{}, math.Inf(1)
		for _, e := range els {
			lat, lon, ok := e.at()
			if !ok || !n.OSM.Matches(e.Tags) {
				continue
			}
			q := t.apply(project(lat, lon, lat0, lon0))
			if dq := math.Hypot(q[0]-n.At[0], q[1]-n.At[1]); dq < d {
				best, d = q, dq
			}
		}
		switch {
		case math.IsInf(d, 1):
			left = append(left, unplaced{n.Name, "openstreetmap has none matching"})
		case d > maxMoved:
			left = append(left, unplaced{n.Name, fmt.Sprintf("the nearest match sits %.0f m from the schematic's, over %.0f m", d, maxMoved)})
		default:
			out[n.ID] = best
		}
	}
	return out, left
}

// build projects the elements to metres, fits them to the schematic by the gates both name, and simplifies them.
func build(a *airports.Airport, els []element) (*Map, error) {
	b := a.OSMBounds
	lat0, lon0 := (b[0]+b[2])/2, (b[1]+b[3])/2
	var src, dst []airports.Point
	var matched []*airports.Node
	seen := map[string]bool{}
	for _, e := range els {
		ref := strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(e.Tags["ref"]))
		if e.Type != "node" || e.Tags["aeroway"] != "gate" || ref == "" || seen[ref] {
			continue
		}
		seen[ref] = true
		if g, _ := a.Gate(ref); g != nil {
			src = append(src, project(e.Lat, e.Lon, lat0, lon0))
			dst = append(dst, g.At)
			matched = append(matched, g)
		}
	}
	t, err := fit(src, dst)
	if err != nil {
		return nil, err
	}

	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, n := range a.Nodes {
		minX, minY, maxX, maxY = min(minX, n.At[0]), min(minY, n.At[1]), max(maxX, n.At[0]), max(maxY, n.At[1])
	}
	near := func(p airports.Point) bool {
		return p[0] > minX-margin && p[0] < maxX+margin && p[1] > minY-margin && p[1] < maxY+margin
	}

	m := &Map{
		LatLon: func(p airports.Point) (float64, float64) { return unproject(t.invert(p), lat0, lon0) },
		ToMap:  func(lat, lon float64) airports.Point { return t.apply(project(lat, lon, lat0, lon0)) },
	}
	total := 0
	for _, e := range els {
		// The places' ways come in the same answer; only terminals are outlines.
		terminal := e.Tags["aeroway"] == "terminal" || e.Tags["building"] == "terminal"
		if e.Type != "way" || !terminal || len(e.Geometry) < 4 {
			continue
		}
		pts := make([]airports.Point, len(e.Geometry))
		for i, g := range e.Geometry {
			pts[i] = t.apply(project(g.Lat, g.Lon, lat0, lon0))
		}
		if !near(pts[0]) {
			continue
		}
		pts = simplify(pts, tolerance)
		// A closed way repeats its first point; the polygon closes itself.
		if len(pts) > 1 && pts[0] == pts[len(pts)-1] {
			pts = pts[:len(pts)-1]
		}
		if len(pts) < 3 || total+len(pts) > maxPoints {
			continue
		}
		for i := range pts {
			pts[i] = round(pts[i])
		}
		name := e.Tags["name"]
		if name == "" {
			name = "Terminal"
		}
		m.Outlines = append(m.Outlines, airports.Outline{Name: name, Points: pts})
		total += len(pts)
	}
	if len(m.Outlines) == 0 {
		return nil, errors.New("openstreetmap has no terminal outlines near the walkways")
	}
	m.Placed, m.MetresPer = map[string]airports.Point{}, 1/math.Hypot(t.c, t.s)
	for i, p := range src {
		q := t.apply(p)
		m.Gates = append(m.Gates, round(q))
		// A mis-tagged ref would drag its gate across the airport: such a gate is spaced like one OpenStreetMap lacks.
		if math.Hypot(q[0]-dst[i][0], q[1]-dst[i][1]) > maxMoved {
			m.dropped = append(m.dropped, matched[i].Name)
			continue
		}
		m.Placed[matched[i].ID] = q
	}
	if len(m.Placed) >= minGates {
		m.Airport = a.Placed(m.Placed, m.MetresPer)
		// The fit stays the gates' alone, so placing checkpoints and stations moves no outline or gate.
		m.Places, m.unplaced = places(a, els, t, lat0, lon0)
		all := maps.Clone(m.Placed)
		maps.Copy(all, m.Places)
		m.WithPlaces = a.Placed(all, m.MetresPer)
		// The walkways are lined up by the same fit, between the places where WithPlaces has them.
		m.WithCorridors, m.Corridors, m.straight, m.walkways = corridors(m.WithPlaces, els, t, lat0, lon0, m.MetresPer)
	}
	return m, nil
}

// project answers lat, lon in metres east and north of lat0, lon0, by airports.Project.
func project(lat, lon, lat0, lon0 float64) airports.Point {
	return airports.Project(airports.LatLon{Lat: lat, Lon: lon}, airports.LatLon{Lat: lat0, Lon: lon0})
}

// unproject is project's inverse.
func unproject(p airports.Point, lat0, lon0 float64) (lat, lon float64) {
	k := math.Pi / 180 * earthRadius
	return lat0 + p[1]/k, lon0 + p[0]/(k*math.Cos(lat0*math.Pi/180))
}

// similarity rotates and scales by (c, s), then moves by (tx, ty).
type similarity struct{ c, s, tx, ty float64 }

func (t similarity) apply(p airports.Point) airports.Point {
	return airports.Point{t.c*p[0] - t.s*p[1] + t.tx, t.s*p[0] + t.c*p[1] + t.ty}
}

// invert is apply's inverse; fit never answers a zero scale.
func (t similarity) invert(p airports.Point) airports.Point {
	x, y, k := p[0]-t.tx, p[1]-t.ty, t.c*t.c+t.s*t.s
	return airports.Point{(t.c*x + t.s*y) / k, (t.c*y - t.s*x) / k}
}

// fit answers the rotation, scale and offset taking src closest to dst (least squares). It fails with fewer than
// minGates pairs, or when the pairs still sit more than maxResidual apart on average.
func fit(src, dst []airports.Point) (similarity, error) {
	n := len(src)
	if n < minGates {
		return similarity{}, fmt.Errorf("openstreetmap has %d gates matching the schematic's, need %d", n, minGates)
	}
	var ps, qs airports.Point
	for i := range src {
		ps[0], ps[1] = ps[0]+src[i][0]/float64(n), ps[1]+src[i][1]/float64(n)
		qs[0], qs[1] = qs[0]+dst[i][0]/float64(n), qs[1]+dst[i][1]/float64(n)
	}
	var a, b, sp float64
	for i := range src {
		px, py := src[i][0]-ps[0], src[i][1]-ps[1]
		qx, qy := dst[i][0]-qs[0], dst[i][1]-qs[1]
		a += px*qx + py*qy
		b += px*qy - py*qx
		sp += px*px + py*py
	}
	if sp == 0 {
		return similarity{}, errors.New("openstreetmap's matching gates are all at one point")
	}
	t := similarity{c: a / sp, s: b / sp}
	r := t.apply(ps)
	t.tx, t.ty = qs[0]-r[0], qs[1]-r[1]
	var res float64
	for i := range src {
		p := t.apply(src[i])
		res += math.Hypot(p[0]-dst[i][0], p[1]-dst[i][1]) / float64(n)
	}
	if res > maxResidual {
		return similarity{}, fmt.Errorf("openstreetmap's gates sit %.0f m from the schematic's on average, over %.0f m", res, maxResidual)
	}
	return t, nil
}

// simplify drops points that stray less than eps from the line through their neighbours (Douglas-Peucker).
func simplify(pts []airports.Point, eps float64) []airports.Point {
	if len(pts) < 3 {
		return pts
	}
	first, last := pts[0], pts[len(pts)-1]
	worst, at := 0.0, 0
	for i := 1; i < len(pts)-1; i++ {
		if d := segmentDistance(pts[i], first, last); d > worst {
			worst, at = d, i
		}
	}
	if worst <= eps {
		return []airports.Point{first, last}
	}
	left := simplify(pts[:at+1], eps)
	return append(left[:len(left)-1:len(left)-1], simplify(pts[at:], eps)...)
}

func segmentDistance(p, a, b airports.Point) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	l := dx*dx + dy*dy
	if l == 0 {
		return math.Hypot(p[0]-a[0], p[1]-a[1])
	}
	f := max(0, min(1, ((p[0]-a[0])*dx+(p[1]-a[1])*dy)/l))
	return math.Hypot(p[0]-a[0]-f*dx, p[1]-a[1]-f*dy)
}

func round(p airports.Point) airports.Point {
	return airports.Point{math.Round(p[0]), math.Round(p[1])}
}
