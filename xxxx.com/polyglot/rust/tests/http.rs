//! HTTP layer + metrics tests (fake service, no infra).

use std::collections::HashMap;
use std::sync::Arc;

use axum::body::Body;
use axum::http::{Request, StatusCode, header};
use chrono::NaiveDateTime;
use http_body_util::BodyExt;
use prometheus::proto::MetricFamily;
use serde_json::Value;
use tower::ServiceExt;

use ticketbench::http::{DetailService, router};
use ticketbench::metrics::{DETAIL_ROUTE, LATENCY_BUCKETS, Metrics};
use ticketbench::model::{CacheValue, TicketDetail, local_date_time};
use ticketbench::ports::{CacheSource, Counter};

#[derive(Default)]
struct FakeService {
    data: HashMap<(i64, i64), Arc<CacheValue>>,
    fail: bool,
}

impl DetailService for FakeService {
    async fn get_detail(
        &self,
        ticket_id: i64,
        detail_id: i64,
    ) -> anyhow::Result<Option<Arc<CacheValue>>> {
        if self.fail {
            anyhow::bail!("boom");
        }
        Ok(self.data.get(&(ticket_id, detail_id)).cloned())
    }
}

fn dt(s: &str) -> NaiveDateTime {
    NaiveDateTime::parse_from_str(s, "%Y-%m-%dT%H:%M:%S").unwrap()
}

fn detail1() -> TicketDetail {
    TicketDetail {
        id: 1,
        name: "Ghế ngồi mềm điều hoà".into(),
        description: Some("SE1 - toa 5, ghế mềm".into()),
        stock_initial: 1000,
        stock_available: 1000,
        is_stock_prepared: true,
        price_original: 1_200_000,
        price_flash: 900_000,
        sale_start_time: dt("2026-11-27T06:17:06"),
        sale_end_time: dt("2026-12-28T06:17:06"),
        status: 1,
        activity_id: 1,
    }
}

fn with_detail1() -> FakeService {
    FakeService {
        data: HashMap::from([(
            (1, 1),
            Arc::new(CacheValue {
                data: Some(detail1()),
                version: 1,
            }),
        )]),
        fail: false,
    }
}

struct TestServer {
    app: axum::Router,
    metrics: Arc<Metrics>,
}

impl TestServer {
    fn new(svc: FakeService) -> Self {
        let metrics = Arc::new(Metrics::new());
        Self {
            app: router(Arc::new(svc), metrics.clone()),
            metrics,
        }
    }

    async fn request(&self, method: &str, path: &str) -> (StatusCode, Option<String>, String) {
        let req = Request::builder()
            .method(method)
            .uri(path)
            .body(Body::empty())
            .unwrap();
        let resp = self.app.clone().oneshot(req).await.unwrap();
        let status = resp.status();
        let ct = resp
            .headers()
            .get(header::CONTENT_TYPE)
            .map(|v| v.to_str().unwrap().to_owned());
        let body = resp.into_body().collect().await.unwrap().to_bytes();
        (status, ct, String::from_utf8(body.to_vec()).unwrap())
    }

    async fn get(&self, path: &str) -> (StatusCode, String) {
        let (s, _, b) = self.request("GET", path).await;
        (s, b)
    }
}

fn json(body: &str) -> Value {
    serde_json::from_str(body).unwrap_or_else(|e| panic!("body not JSON: {e} ({body})"))
}

#[tokio::test]
async fn bad_request_ticket_id() {
    let s = TestServer::new(FakeService::default());
    let (code, body) = s.get("/ticket/abc/detail-v2/1").await;
    assert_eq!(code, StatusCode::BAD_REQUEST);
    let v = json(&body);
    assert_eq!(v["code"], 400);
    assert!(v["code"].is_i64());
    assert_eq!(v["message"], "Invalid value for 'ticketId': abc");
    assert!(v["data"].is_null());
    assert!(!body.contains('\n'));
}

#[tokio::test]
async fn bad_request_detail_id() {
    let s = TestServer::new(FakeService::default());
    let (code, body) = s.get("/ticket/1/detail-v2/x1").await;
    assert_eq!(code, StatusCode::BAD_REQUEST);
    assert_eq!(json(&body)["message"], "Invalid value for 'detailId': x1");
}

#[tokio::test]
async fn bad_request_checks_ticket_id_first() {
    let s = TestServer::new(FakeService::default());
    let (code, body) = s.get("/ticket/abc/detail-v2/xyz").await;
    assert_eq!(code, StatusCode::BAD_REQUEST);
    assert_eq!(json(&body)["message"], "Invalid value for 'ticketId': abc");
}

#[tokio::test]
async fn not_found() {
    let s = TestServer::new(FakeService::default());
    let (code, body) = s.get("/ticket/1/detail-v2/999999").await;
    assert_eq!(code, StatusCode::NOT_FOUND);
    let v = json(&body);
    assert_eq!(v["code"], 404);
    assert_eq!(
        v["message"],
        "Ticket detail not found: ticketId=1, detailId=999999"
    );
    assert!(v["data"].is_null());
    assert!(!body.contains('\n'));
}

#[tokio::test]
async fn ok_compact_body() {
    let s = TestServer::new(with_detail1());
    let (code, ct, body) = s.request("GET", "/ticket/1/detail-v2/1").await;
    assert_eq!(code, StatusCode::OK, "{body}");
    assert!(!body.contains('\n'), "body contains newline: {body:?}");
    assert!(
        ct.as_deref().unwrap_or("").starts_with("application/json"),
        "content-type {ct:?}"
    );
    assert!(
        body.starts_with(r#"{"code":200,"message":"success","data":{"id":1,"ticketId":1,"#),
        "{body}"
    );
    let v = json(&body);
    assert!(v["data"]["priceOriginal"].is_i64());
    assert_eq!(v["data"]["saleStartTime"], "2026-11-27T06:17:06");
    let ts = v["timestamp"].as_str().unwrap();
    assert!(
        NaiveDateTime::parse_from_str(ts, local_date_time::FORMAT).is_ok(),
        "timestamp {ts}"
    );
    assert!(!ts.contains(['Z', '+']), "timestamp has offset: {ts}");
}

#[tokio::test]
async fn cached_null_value_is_404() {
    let s = TestServer::new(FakeService {
        data: HashMap::from([(
            (1, 2),
            Arc::new(CacheValue {
                data: None,
                version: 1,
            }),
        )]),
        fail: false,
    });
    let (code, body) = s.get("/ticket/1/detail-v2/2").await;
    assert_eq!(code, StatusCode::NOT_FOUND, "{body}");
    assert_eq!(
        json(&body)["message"],
        "Ticket detail not found: ticketId=1, detailId=2"
    );
}

#[tokio::test]
async fn service_error_is_500() {
    let s = TestServer::new(FakeService {
        fail: true,
        ..Default::default()
    });
    let (code, body) = s.get("/ticket/1/detail-v2/1").await;
    assert_eq!(code, StatusCode::INTERNAL_SERVER_ERROR);
    assert_eq!(json(&body)["code"], 500);
}

#[tokio::test]
async fn other_methods_not_routed() {
    let s = TestServer::new(FakeService::default());
    let (code, _, _) = s.request("POST", "/ticket/1/detail-v2/1").await;
    assert_eq!(code, StatusCode::METHOD_NOT_ALLOWED);
}

// ---------- metrics ----------

fn family(m: &Metrics, name: &str) -> MetricFamily {
    m.registry()
        .gather()
        .into_iter()
        .find(|f| f.name() == name)
        .unwrap_or_else(|| panic!("{name} not found"))
}

fn labels(m: &prometheus::proto::Metric) -> HashMap<String, String> {
    m.get_label()
        .iter()
        .map(|l| (l.name().to_owned(), l.value().to_owned()))
        .collect()
}

#[tokio::test]
async fn request_histogram_labels() {
    let s = TestServer::new(with_detail1());
    s.get("/ticket/1/detail-v2/1").await;
    s.get("/ticket/1/detail-v2/1").await;
    s.get("/ticket/1/detail-v2/999999").await;
    s.get("/ticket/abc/detail-v2/1").await;

    let mf = family(&s.metrics, "http_server_requests_seconds");
    assert_eq!(
        mf.get_field_type(),
        prometheus::proto::MetricType::HISTOGRAM
    );
    let mut counts = HashMap::new();
    for m in mf.get_metric() {
        let l = labels(m);
        assert_eq!(l["method"], "GET");
        assert_eq!(l["uri"], DETAIL_ROUTE);
        assert_eq!(l["lang"], "rust");
        counts.insert(l["status"].clone(), m.get_histogram().get_sample_count());
    }
    assert_eq!(
        counts,
        HashMap::from([("200".into(), 2), ("404".into(), 1), ("400".into(), 1)])
    );
}

#[tokio::test]
async fn histogram_buckets_match_contract() {
    let path = concat!(
        env!("CARGO_MANIFEST_DIR"),
        "/../contract/latency-buckets.txt"
    );
    let want: Vec<f64> = std::fs::read_to_string(path)
        .unwrap()
        .lines()
        .map(str::trim)
        .filter(|l| !l.is_empty() && !l.starts_with('#'))
        .map(|l| {
            l.parse()
                .unwrap_or_else(|e| panic!("bad bucket line {l:?}: {e}"))
        })
        .collect();
    assert_eq!(want.len(), 67);
    assert_eq!(LATENCY_BUCKETS.as_slice(), want.as_slice());

    // and the exported histogram really uses them
    let s = TestServer::new(FakeService::default());
    s.get("/ticket/1/detail-v2/1").await;
    let mf = family(&s.metrics, "http_server_requests_seconds");
    let bounds: Vec<f64> = mf.get_metric()[0]
        .get_histogram()
        .get_bucket()
        .iter()
        .map(|b| b.upper_bound())
        .collect();
    assert_eq!(bounds, want);
}

#[test]
fn cache_counter() {
    let m = Metrics::new();
    m.inc(CacheSource::Local);
    m.inc(CacheSource::Local);
    m.inc(CacheSource::Db);
    let mf = family(&m, "ticket_detail_cache_total");
    let mut got = HashMap::new();
    for mm in mf.get_metric() {
        let l = labels(mm);
        assert_eq!(l["lang"], "rust");
        got.insert(l["source"].clone(), mm.get_counter().get_value());
    }
    assert_eq!(got["local"], 2.0);
    assert_eq!(got["db"], 1.0);
    assert_eq!(got["redis"], 0.0, "counter series pre-created");
    assert_eq!(got["db_fallback"], 0.0, "counter series pre-created");
}

#[tokio::test]
async fn metrics_endpoint() {
    let s = TestServer::new(FakeService::default());
    s.get("/ticket/1/detail-v2/999999").await;
    let (code, ct, body) = s.request("GET", "/metrics").await;
    assert_eq!(code, StatusCode::OK);
    assert!(ct.unwrap().starts_with("text/plain"));
    for want in [
        r#"http_server_requests_seconds_bucket{lang="rust",method="GET",status="404",uri="/ticket/{ticketId}/detail-v2/{detailId}",le="0.0001"}"#,
        r#"http_server_requests_seconds_count{lang="rust",method="GET",status="404",uri="/ticket/{ticketId}/detail-v2/{detailId}"} 1"#,
        r#"ticket_detail_cache_total{lang="rust",source="local"} 0"#,
    ] {
        assert!(body.contains(want), "/metrics missing {want}\n{body}");
    }
}
