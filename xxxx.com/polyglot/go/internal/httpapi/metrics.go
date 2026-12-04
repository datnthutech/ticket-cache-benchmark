package httpapi

import (
	"strconv"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

const (
	lang        = "go"
	detailRoute = "/ticket/{ticketId}/detail-v2/{detailId}" // uri label = route template, like Spring
)

// LatencyBuckets are exactly the 67 `le` bounds of polyglot/contract/latency-buckets.txt
// (copied from Java's http_server_requests_seconds); TestHistogramBucketsMatchContract keeps them in sync.
var LatencyBuckets = []float64{
	1.0e-4, 1.09226e-4, 1.31071e-4, 1.52916e-4, 1.74761e-4, 1.96606e-4, 2.18451e-4, 2.40296e-4,
	2.62144e-4, 3.49525e-4, 4.36906e-4, 5.24287e-4, 6.11668e-4, 6.99049e-4, 7.8643e-4, 8.73811e-4,
	9.61192e-4, 0.001048576, 0.001398101, 0.001747626, 0.002097151, 0.002446676, 0.002796201,
	0.003145726, 0.003495251, 0.003844776, 0.004194304, 0.005592405, 0.006990506, 0.008388607,
	0.009786708, 0.011184809, 0.01258291, 0.013981011, 0.015379112, 0.016777216, 0.022369621,
	0.027962026, 0.033554431, 0.039146836, 0.044739241, 0.05, 0.050331646, 0.055924051, 0.061516456,
	0.067108864, 0.089478485, 0.1, 0.111848106, 0.134217727, 0.156587348, 0.178956969, 0.2,
	0.20132659, 0.223696211, 0.246065832, 0.268435456, 0.357913941, 0.447392426, 0.5, 0.536870911,
	0.626349396, 0.715827881, 0.805306366, 0.894784851, 0.984263336, 1.0,
}

var cacheSources = []string{"local", "redis", "db", "db_fallback"}

// Metrics holds the request histogram and the cache counter; it implements ticket.Counter.
type Metrics struct {
	requests *prometheus.HistogramVec
	cache    *prometheus.CounterVec
	// children resolved once so the hot path does not hash label values;
	// status series are created lazily (no phantom zero series for statuses never served)
	byStatus sync.Map // int -> prometheus.Observer
	bySource map[string]prometheus.Counter
}

func NewMetrics(reg prometheus.Registerer) *Metrics {
	constLabels := prometheus.Labels{"lang": lang}
	m := &Metrics{
		requests: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:        "http_server_requests_seconds",
			Help:        "Duration of HTTP server requests",
			Buckets:     LatencyBuckets,
			ConstLabels: constLabels,
		}, []string{"method", "uri", "status"}),
		cache: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name:        "ticket_detail_cache_total",
			Help:        "Ticket detail lookups by the layer that answered (local|redis|db|db_fallback)",
			ConstLabels: constLabels,
		}, []string{"source"}),
		bySource: map[string]prometheus.Counter{},
	}
	reg.MustRegister(m.requests, m.cache)
	for _, src := range cacheSources {
		m.bySource[src] = m.cache.WithLabelValues(src)
	}
	return m
}

// Inc implements ticket.Counter.
func (m *Metrics) Inc(source string) {
	if c, ok := m.bySource[source]; ok {
		c.Inc()
		return
	}
	m.cache.WithLabelValues(source).Inc()
}

func (m *Metrics) observe(status int, elapsed time.Duration) {
	o, ok := m.byStatus.Load(status)
	if !ok {
		o, _ = m.byStatus.LoadOrStore(status, m.requests.WithLabelValues("GET", detailRoute, strconv.Itoa(status)))
	}
	o.(prometheus.Observer).Observe(elapsed.Seconds())
}
