//! Rust re-implementation of Java's ticket detail V2 flow
//! (`GET /ticket/{ticketId}/detail-v2/{detailId}`), default port 1124.
//! Env overrides: PORT, DB_DSN, REDIS_ADDR.

use std::sync::Arc;

use ticketbench::http::router;
use ticketbench::infra::{l1::MokaL1, lock::RedisLocker, mysql, redis};
use ticketbench::metrics::{LANG, Metrics};
use ticketbench::service::Service;

fn env_or(key: &str, default: &str) -> String {
    std::env::var(key)
        .ok()
        .filter(|v| !v.is_empty())
        .unwrap_or_else(|| default.to_owned())
}

#[tokio::main]
async fn main() -> anyhow::Result<()> {
    let port = env_or("PORT", "1124");

    let db = mysql::connect(&env_or("DB_DSN", mysql::DEFAULT_DSN)).await?;
    let rp = redis::connect(&env_or("REDIS_ADDR", redis::DEFAULT_REDIS_ADDR)).await?;

    let metrics = Arc::new(Metrics::new());
    let svc = Service::new(
        MokaL1::new(),
        redis::RedisStore::new(rp.clone()),
        RedisLocker::new(rp.clone()),
        mysql::MySqlRepo::new(db.clone()),
        metrics.clone(),
        LANG,
    );

    let listener = tokio::net::TcpListener::bind(format!("0.0.0.0:{port}")).await?;
    eprintln!("INFO listening: port={port}, lang={LANG}");
    axum::serve(listener, router(Arc::new(svc), metrics))
        .with_graceful_shutdown(shutdown_signal())
        .await?;

    db.close().await;
    Ok(())
}

async fn shutdown_signal() {
    let ctrl_c = async {
        let _ = tokio::signal::ctrl_c().await;
    };
    let term = async {
        match tokio::signal::unix::signal(tokio::signal::unix::SignalKind::terminate()) {
            Ok(mut s) => {
                s.recv().await;
            }
            Err(_) => std::future::pending::<()>().await,
        }
    };
    tokio::select! {
        _ = ctrl_c => {},
        _ = term => {},
    }
}
