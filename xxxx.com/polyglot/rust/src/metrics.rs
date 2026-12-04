//! Prometheus metrics: request histogram (same name/labels/buckets as Java's Micrometer
//! `http_server_requests_seconds`) and the `ticket_detail_cache_total{source}` counter.

use std::sync::OnceLock;

use prometheus::{
    Encoder, Histogram, HistogramOpts, HistogramVec, IntCounter, IntCounterVec, Opts, Registry,
    TextEncoder,
};

use crate::ports::{CacheSource, Counter};

pub const LANG: &str = "rust";
/// `uri` label = route template, like Spring.
pub const DETAIL_ROUTE: &str = "/ticket/{ticketId}/detail-v2/{detailId}";

/// Exactly the 67 `le` bounds of `polyglot/contract/latency-buckets.txt` (copied from Java);
/// the `histogram_buckets_match_contract` test keeps them in sync.
#[rustfmt::skip]
pub const LATENCY_BUCKETS: [f64; 67] = [
    1.0E-4, 1.09226E-4, 1.31071E-4, 1.52916E-4, 1.74761E-4, 1.96606E-4, 2.18451E-4, 2.40296E-4,
    2.62144E-4, 3.49525E-4, 4.36906E-4, 5.24287E-4, 6.11668E-4, 6.99049E-4, 7.8643E-4, 8.73811E-4,
    9.61192E-4, 0.001048576, 0.001398101, 0.001747626, 0.002097151, 0.002446676, 0.002796201,
    0.003145726, 0.003495251, 0.003844776, 0.004194304, 0.005592405, 0.006990506, 0.008388607,
    0.009786708, 0.011184809, 0.01258291, 0.013981011, 0.015379112, 0.016777216, 0.022369621,
    0.027962026, 0.033554431, 0.039146836, 0.044739241, 0.05, 0.050331646, 0.055924051, 0.061516456,
    0.067108864, 0.089478485, 0.1, 0.111848106, 0.134217727, 0.156587348, 0.178956969, 0.2,
    0.20132659, 0.223696211, 0.246065832, 0.268435456, 0.357913941, 0.447392426, 0.5, 0.536870911,
    0.626349396, 0.715827881, 0.805306366, 0.894784851, 0.984263336, 1.0,
];

/// Statuses the endpoint can produce; their series are resolved once, lazily
/// (no phantom zero series for statuses never served).
const KNOWN_STATUSES: [u16; 4] = [200, 400, 404, 500];

pub struct Metrics {
    registry: Registry,
    requests: HistogramVec,
    by_status: [OnceLock<Histogram>; KNOWN_STATUSES.len()],
    /// indexed by `CacheSource as usize`, pre-created at startup (series exported as 0)
    by_source: [IntCounter; CacheSource::ALL.len()],
}

impl Metrics {
    pub fn new() -> Self {
        let registry = Registry::new();
        let requests = HistogramVec::new(
            HistogramOpts::new(
                "http_server_requests_seconds",
                "Duration of HTTP server requests",
            )
            .const_label("lang", LANG)
            .buckets(LATENCY_BUCKETS.to_vec()),
            &["method", "uri", "status"],
        )
        .expect("valid histogram");
        let cache = IntCounterVec::new(
            Opts::new(
                "ticket_detail_cache_total",
                "Ticket detail lookups by the layer that answered (local|redis|db|db_fallback)",
            )
            .const_label("lang", LANG),
            &["source"],
        )
        .expect("valid counter");
        registry
            .register(Box::new(requests.clone()))
            .expect("register histogram");
        registry
            .register(Box::new(cache.clone()))
            .expect("register counter");
        let by_source = CacheSource::ALL.map(|s| cache.with_label_values(&[s.as_str()]));
        Self {
            registry,
            requests,
            by_status: Default::default(),
            by_source,
        }
    }

    pub fn registry(&self) -> &Registry {
        &self.registry
    }

    pub fn observe(&self, status: u16, seconds: f64) {
        let resolve = || {
            self.requests
                .with_label_values(&["GET", DETAIL_ROUTE, &status.to_string()])
        };
        match KNOWN_STATUSES.iter().position(|&s| s == status) {
            Some(i) => self.by_status[i].get_or_init(resolve).observe(seconds),
            None => resolve().observe(seconds),
        }
    }

    /// Prometheus text exposition format.
    pub fn render(&self) -> String {
        let mut buf = Vec::new();
        TextEncoder::new()
            .encode(&self.registry.gather(), &mut buf)
            .expect("encode metrics");
        String::from_utf8(buf).expect("utf-8 metrics")
    }
}

impl Default for Metrics {
    fn default() -> Self {
        Self::new()
    }
}

impl Counter for Metrics {
    fn inc(&self, source: CacheSource) {
        self.by_source[source as usize].inc();
    }
}
