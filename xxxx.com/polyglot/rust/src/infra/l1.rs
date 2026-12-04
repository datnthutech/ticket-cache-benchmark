use std::sync::Arc;

use moka::future::Cache;

use crate::model::CacheValue;
use crate::ports::L1;
use crate::service::{L1_MAX_SIZE, L1_TTL};

/// moka cache: max 10.000 entries, expire 10s after write (= Caffeine config in Java).
#[derive(Clone)]
pub struct MokaL1 {
    cache: Cache<String, Arc<CacheValue>>,
}

impl MokaL1 {
    pub fn new() -> Self {
        Self {
            cache: Cache::builder()
                .max_capacity(L1_MAX_SIZE)
                .time_to_live(L1_TTL)
                .build(),
        }
    }
}

impl Default for MokaL1 {
    fn default() -> Self {
        Self::new()
    }
}

impl L1 for MokaL1 {
    async fn get(&self, key: &str) -> Option<Arc<CacheValue>> {
        self.cache.get(key).await
    }

    async fn put(&self, key: String, v: Arc<CacheValue>) {
        self.cache.insert(key, v).await;
    }
}
