//! Ports of the core service (implemented by `infra`, faked in tests).

use std::future::Future;
use std::sync::Arc;
use std::time::Duration;

use crate::model::{CacheValue, TicketDetail};

/// In-process cache (max 10.000 entries, expire 10s after write).
pub trait L1: Send + Sync {
    fn get(&self, key: &str) -> impl Future<Output = Option<Arc<CacheValue>>> + Send;
    fn put(&self, key: String, v: Arc<CacheValue>) -> impl Future<Output = ()> + Send;
}

/// Distributed cache (Redis). `Ok(None)` is a miss.
pub trait Store: Send + Sync {
    fn get(&self, key: &str) -> impl Future<Output = anyhow::Result<Option<CacheValue>>> + Send;
    fn set(
        &self,
        key: &str,
        v: &CacheValue,
        ttl: Duration,
    ) -> impl Future<Output = anyhow::Result<()>> + Send;
}

/// A held distributed lock. `unlock` deletes the lock only if it still holds our token.
pub trait LockGuard: Send {
    fn unlock(self) -> impl Future<Output = anyhow::Result<()>> + Send;
}

/// Distributed lock. `Ok(None)` = the wait elapsed without acquiring the lock.
pub trait Locker: Send + Sync {
    type Guard: LockGuard;
    fn try_lock(
        &self,
        key: &str,
        wait: Duration,
        lease: Duration,
    ) -> impl Future<Output = anyhow::Result<Option<Self::Guard>>> + Send;
}

/// Reads ticket_item by primary key. `Ok(None)` when the row does not exist.
pub trait Repo: Send + Sync {
    fn find_by_id(
        &self,
        id: i64,
    ) -> impl Future<Output = anyhow::Result<Option<TicketDetail>>> + Send;
}

/// Layer that answered a lookup (`ticket_detail_cache_total{source}`).
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
pub enum CacheSource {
    // discriminants = index in `ALL` (used to index pre-resolved counters)
    Local = 0,
    Redis = 1,
    Db = 2,
    DbFallback = 3,
}

impl CacheSource {
    pub const ALL: [CacheSource; 4] = [Self::Local, Self::Redis, Self::Db, Self::DbFallback];

    pub fn as_str(self) -> &'static str {
        match self {
            Self::Local => "local",
            Self::Redis => "redis",
            Self::Db => "db",
            Self::DbFallback => "db_fallback",
        }
    }
}

pub trait Counter: Send + Sync {
    fn inc(&self, source: CacheSource);
}
