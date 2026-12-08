// Package obs mide la aplicación: pedidos por ruta, latencias, errores y eventos
// de negocio (logins, archivos subidos, métricas importadas).
package obs

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

var buckets = []float64{5, 10, 25, 50, 100, 250, 500, 1000, 2500, 5000}

type routeStat struct {
	count   int64
	errors  int64 // 5xx
	client  int64 // 4xx
	sumMs   float64
	buckets []int64
}

// Registry es seguro para uso concurrente.
type Registry struct {
	mu      sync.Mutex
	started time.Time
	routes  map[string]*routeStat
	events  map[string]int64
	recent  []float64 // últimas latencias, para p50/p95 globales
	next    int
}

// New crea el registro.
func New() *Registry {
	return &Registry{started: time.Now(), routes: map[string]*routeStat{}, events: map[string]int64{}, recent: make([]float64, 0, 1000)}
}

// Observe registra un pedido. route es el patrón (ej. "GET /api/persons/{id}").
func (r *Registry) Observe(route string, status int, d time.Duration) {
	ms := float64(d.Microseconds()) / 1000
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.routes[route]
	if s == nil {
		s = &routeStat{buckets: make([]int64, len(buckets))}
		r.routes[route] = s
	}
	s.count++
	s.sumMs += ms
	switch {
	case status >= 500:
		s.errors++
	case status >= 400:
		s.client++
	}
	for i, b := range buckets {
		if ms <= b {
			s.buckets[i]++
		}
	}
	if len(r.recent) < cap(r.recent) {
		r.recent = append(r.recent, ms)
	} else {
		r.recent[r.next] = ms
		r.next = (r.next + 1) % cap(r.recent)
	}
}

// Event suma n a un contador de negocio (login_ok, login_fail, upload_bytes...).
func (r *Registry) Event(name string, n int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events[name] += n
}

// RouteSummary resume una ruta.
type RouteSummary struct {
	Route  string  `json:"route"`
	Count  int64   `json:"count"`
	Errors int64   `json:"errors"`
	Client int64   `json:"client_errors"`
	AvgMs  float64 `json:"avg_ms"`
}

// Summary es la foto que muestra el panel de administración.
type Summary struct {
	Uptime   string           `json:"uptime"`
	Requests int64            `json:"requests"`
	Errors   int64            `json:"errors"`
	P50ms    float64          `json:"p50_ms"`
	P95ms    float64          `json:"p95_ms"`
	P99ms    float64          `json:"p99_ms"`
	Routes   []RouteSummary   `json:"routes"`
	Events   map[string]int64 `json:"events"`
}

// Summary devuelve el resumen.
func (r *Registry) Summary() Summary {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := Summary{Uptime: time.Since(r.started).Round(time.Second).String(), Events: maps.Clone(r.events)}
	for name, rs := range r.routes {
		s.Requests += rs.count
		s.Errors += rs.errors
		s.Routes = append(s.Routes, RouteSummary{Route: name, Count: rs.count, Errors: rs.errors, Client: rs.client, AvgMs: round(rs.sumMs / float64(rs.count))})
	}
	sort.Slice(s.Routes, func(i, j int) bool { return s.Routes[i].Count > s.Routes[j].Count })
	if n := len(r.recent); n > 0 {
		v := slices.Clone(r.recent)
		slices.Sort(v)
		q := func(p float64) float64 { return round(v[int(float64(n-1)*p)]) }
		s.P50ms, s.P95ms, s.P99ms = q(0.5), q(0.95), q(0.99)
	}
	return s
}

func round(v float64) float64 { return float64(int64(v*10+0.5)) / 10 }

// WritePrometheus escribe las métricas en formato texto de Prometheus.
func (r *Registry) WritePrometheus(w io.Writer) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var b strings.Builder
	b.WriteString("# TYPE healthhub_http_requests_total counter\n")
	names := slices.Sorted(maps.Keys(r.routes))
	for _, n := range names {
		s := r.routes[n]
		fmt.Fprintf(&b, "healthhub_http_requests_total{route=%q,class=\"2xx3xx\"} %d\n", n, s.count-s.errors-s.client)
		fmt.Fprintf(&b, "healthhub_http_requests_total{route=%q,class=\"4xx\"} %d\n", n, s.client)
		fmt.Fprintf(&b, "healthhub_http_requests_total{route=%q,class=\"5xx\"} %d\n", n, s.errors)
	}
	b.WriteString("# TYPE healthhub_http_request_duration_ms histogram\n")
	for _, n := range names {
		s := r.routes[n]
		for i, le := range buckets {
			fmt.Fprintf(&b, "healthhub_http_request_duration_ms_bucket{route=%q,le=\"%g\"} %d\n", n, le, s.buckets[i])
		}
		fmt.Fprintf(&b, "healthhub_http_request_duration_ms_bucket{route=%q,le=\"+Inf\"} %d\n", n, s.count)
		fmt.Fprintf(&b, "healthhub_http_request_duration_ms_sum{route=%q} %g\n", n, s.sumMs)
		fmt.Fprintf(&b, "healthhub_http_request_duration_ms_count{route=%q} %d\n", n, s.count)
	}
	b.WriteString("# TYPE healthhub_events_total counter\n")
	for _, k := range slices.Sorted(maps.Keys(r.events)) {
		fmt.Fprintf(&b, "healthhub_events_total{event=%q} %d\n", k, r.events[k])
	}
	fmt.Fprintf(&b, "# TYPE healthhub_uptime_seconds gauge\nhealthhub_uptime_seconds %d\n", int64(time.Since(r.started).Seconds()))
	_, _ = io.WriteString(w, b.String())
}
