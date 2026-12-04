//! HTTP layer: `GET /ticket/{ticketId}/detail-v2/{detailId}` (instrumented) and `GET /metrics`.
//! Response body mirrors Java `ResultMessage` + `GlobalExceptionHandler` (compact JSON).

use std::future::Future;
use std::sync::Arc;
use std::time::Instant;

use axum::Router;
use axum::extract::rejection::PathRejection;
use axum::extract::{Path, State};
use axum::http::{StatusCode, Uri, header};
use axum::response::{IntoResponse, Response};
use axum::routing::get;
use chrono::{Local, NaiveDateTime};
use serde::Serialize;

use crate::metrics::Metrics;
use crate::model::{CacheValue, local_date_time, to_dto};
use crate::ports::{L1, Locker, Repo, Store};
use crate::service::Service;

/// The core service as seen by the HTTP layer (faked in tests).
/// `Ok(Some(v))` with `v.data == Some(..)` = found (the cached `Arc` is shared, never cloned);
/// `Ok(None)` or `v.data == None` = not found.
pub trait DetailService: Send + Sync + 'static {
    fn get_detail(
        &self,
        ticket_id: i64,
        detail_id: i64,
    ) -> impl Future<Output = anyhow::Result<Option<Arc<CacheValue>>>> + Send;
}

impl<L, S, K, R> DetailService for Service<L, S, K, R>
where
    L: L1 + 'static,
    S: Store + 'static,
    K: Locker + 'static,
    R: Repo + 'static,
{
    fn get_detail(
        &self,
        ticket_id: i64,
        detail_id: i64,
    ) -> impl Future<Output = anyhow::Result<Option<Arc<CacheValue>>>> + Send {
        Service::get_detail(self, ticket_id, detail_id)
    }
}

struct AppState<D> {
    svc: Arc<D>,
    metrics: Arc<Metrics>,
}

impl<D> Clone for AppState<D> {
    fn clone(&self) -> Self {
        Self {
            svc: self.svc.clone(),
            metrics: self.metrics.clone(),
        }
    }
}

pub fn router<D: DetailService>(svc: Arc<D>, metrics: Arc<Metrics>) -> Router {
    Router::new()
        .route(
            "/ticket/{ticket_id}/detail-v2/{detail_id}",
            get(detail::<D>),
        )
        .route("/metrics", get(metrics_handler::<D>))
        .with_state(AppState { svc, metrics })
}

/// Java `ResultMessage<T>(code, message, data, timestamp)`.
#[derive(Serialize)]
struct ResultMessage<'a, T: Serialize> {
    code: u16,
    message: &'a str,
    data: Option<T>,
    #[serde(with = "local_date_time")]
    timestamp: NaiveDateTime,
}

async fn detail<D: DetailService>(
    State(st): State<AppState<D>>,
    uri: Uri,
    path: Result<Path<(String, String)>, PathRejection>,
) -> Response {
    let start = Instant::now();
    let resp = serve_detail(&*st.svc, uri.path(), path).await;
    st.metrics
        .observe(resp.status().as_u16(), start.elapsed().as_secs_f64());
    resp
}

async fn serve_detail<D: DetailService>(
    svc: &D,
    raw_path: &str,
    path: Result<Path<(String, String)>, PathRejection>,
) -> Response {
    let (ticket_raw, detail_raw) = match path {
        Ok(Path(p)) => p,
        // only reachable when a segment is not valid percent-encoded UTF-8: report the raw
        // segments, never axum's default rejection text
        Err(_) => {
            let mut seg = raw_path.split('/').skip(2).step_by(2);
            (
                seg.next().unwrap_or_default().to_owned(),
                seg.next().unwrap_or_default().to_owned(),
            )
        }
    };
    // Spring binds (and rejects) ticketId before detailId
    let Ok(ticket_id) = ticket_raw.parse::<i64>() else {
        return error(
            StatusCode::BAD_REQUEST,
            &format!("Invalid value for 'ticketId': {ticket_raw}"),
        );
    };
    let Ok(detail_id) = detail_raw.parse::<i64>() else {
        return error(
            StatusCode::BAD_REQUEST,
            &format!("Invalid value for 'detailId': {detail_raw}"),
        );
    };

    match svc.get_detail(ticket_id, detail_id).await {
        // DTO borrows from the cached value: no TicketDetail clone per request
        Ok(Some(v)) if v.data.is_some() => {
            let d = v.data.as_ref().expect("checked is_some");
            let now = Local::now().naive_local();
            json(StatusCode::OK, "success", Some(to_dto(d, now)), now)
        }
        Ok(_) => error(
            StatusCode::NOT_FOUND,
            &format!("Ticket detail not found: ticketId={ticket_id}, detailId={detail_id}"),
        ),
        Err(e) => {
            eprintln!(
                "ERROR get ticket detail failed: ticketId={ticket_id}, detailId={detail_id}, err={e:#}"
            );
            error(StatusCode::INTERNAL_SERVER_ERROR, "Internal Server Error")
        }
    }
}

fn error(status: StatusCode, message: &str) -> Response {
    json::<()>(status, message, None, Local::now().naive_local())
}

/// Compact JSON (serde_json default: no whitespace, no trailing newline, raw UTF-8 like Jackson).
fn json<T: Serialize>(
    status: StatusCode,
    message: &str,
    data: Option<T>,
    timestamp: NaiveDateTime,
) -> Response {
    let body = ResultMessage {
        code: status.as_u16(),
        message,
        data,
        timestamp,
    };
    match serde_json::to_vec(&body) {
        Ok(bytes) => (status, [(header::CONTENT_TYPE, "application/json")], bytes).into_response(),
        Err(e) => {
            eprintln!("ERROR encode response failed: {e}");
            StatusCode::INTERNAL_SERVER_ERROR.into_response()
        }
    }
}

async fn metrics_handler<D: DetailService>(State(st): State<AppState<D>>) -> Response {
    (
        [(
            header::CONTENT_TYPE,
            "text/plain; version=0.0.4; charset=utf-8",
        )],
        st.metrics.render(),
    )
        .into_response()
}
