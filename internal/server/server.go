package server

import (
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/save-the-world-org/travel-goggles/internal/airports"
	"github.com/save-the-world-org/travel-goggles/internal/pairing"
)

// Options configure the handler.
type Options struct {
	Version string
	Zone    string
	// UI is the built web app, with index.html at its root.
	UI  fs.FS
	Log *slog.Logger
	// Features are the release flags the UI reads from GET /v1/features.
	Features Features
	// OpenMap serves the airports' real maps while Features.OpenMap is on.
	OpenMap OpenMap
}

// NewAPI answers the huma API on mux, with the /v1 operations registered and an empty in-memory pairing relay.
func NewAPI(mux *http.ServeMux, version string, all map[string]*airports.Airport, f Features, maps OpenMap) huma.API {
	cfg := huma.DefaultConfig("Travel Goggles", version)
	cfg.DocsPath = ""
	api := humago.New(mux, cfg)
	Register(api, all, f, maps, pairing.New(time.Now))
	return api
}

// New answers the service's handler: the /v1 API, /metrics and the UI at /.
func New(o Options, all map[string]*airports.Airport) http.Handler {
	mux := http.NewServeMux()
	NewAPI(mux, o.Version, all, o.Features, o.OpenMap)
	m := &metrics{version: o.Version, requests: map[string]int{}}
	mux.Handle("GET /metrics", m)
	mux.Handle("GET /", ui(o.UI))
	return logged(o, m, mux)
}

// ui serves the built app. Hashed assets are cached for a year; everything else is revalidated.
func ui(dist fs.FS) http.Handler {
	files := http.FileServerFS(dist)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// logged writes one JSON line per request and counts it.
func logged(o Options, m *metrics, next *http.ServeMux) http.Handler {
	var seq uint64
	var mu sync.Mutex
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := r.Header.Get("X-Request-Id")
		if id == "" {
			mu.Lock()
			seq++
			id = fmt.Sprintf("%d-%d", start.UnixNano(), seq)
			mu.Unlock()
		}
		w.Header().Set("X-Request-Id", id)
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		_, pattern := next.Handler(r)
		next.ServeHTTP(sw, r)
		m.count(pattern, sw.status)
		o.Log.Info("request", "request_id", id, "method", r.Method, "route", pattern, "path", r.URL.Path,
			"status", sw.status, "duration_ms", time.Since(start).Milliseconds(), "version", o.Version, "zone", o.Zone)
	})
}

// metrics is the Prometheus text exposition of the build and the requests served.
type metrics struct {
	version  string
	mu       sync.Mutex
	requests map[string]int
}

func (m *metrics) count(route string, status int) {
	m.mu.Lock()
	m.requests[fmt.Sprintf("route=%q,status=\"%d\"", route, status)]++
	m.mu.Unlock()
}

func (m *metrics) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	var b strings.Builder
	b.WriteString("# HELP travel_goggles_build_info The running build.\n# TYPE travel_goggles_build_info gauge\n")
	fmt.Fprintf(&b, "travel_goggles_build_info{version=%q} 1\n", m.version)
	b.WriteString("# HELP travel_goggles_http_requests_total Requests served, by route and status.\n# TYPE travel_goggles_http_requests_total counter\n")
	m.mu.Lock()
	keys := make([]string, 0, len(m.requests))
	for k := range m.requests {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		b.WriteString("travel_goggles_http_requests_total{" + k + "} " + strconv.Itoa(m.requests[k]) + "\n")
	}
	m.mu.Unlock()
	_, _ = w.Write([]byte(b.String()))
}
