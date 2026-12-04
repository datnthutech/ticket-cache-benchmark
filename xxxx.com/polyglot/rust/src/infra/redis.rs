use std::time::Duration;

use fred::prelude::*;
use fred::types::Expiration;

use crate::model::CacheValue;
use crate::ports::Store;

pub const DEFAULT_REDIS_ADDR: &str = "127.0.0.1:6319";
const POOL_SIZE: usize = 8;

/// Connects a fred pool (8 connections) to `host:port` (or a `redis://` URL).
pub async fn connect(addr: &str) -> anyhow::Result<Pool> {
    let url = if addr.contains("://") {
        addr.to_owned()
    } else {
        format!("redis://{addr}")
    };
    let pool = Builder::from_config(Config::from_url(&url)?).build_pool(POOL_SIZE)?;
    pool.init().await?;
    Ok(pool)
}

/// L2 cache: plain GET / SET EX of the JSON `{"data":...,"version":...}`.
#[derive(Clone)]
pub struct RedisStore {
    pool: Pool,
}

impl RedisStore {
    pub fn new(pool: Pool) -> Self {
        Self { pool }
    }
}

impl Store for RedisStore {
    /// Like Java `RedisInfrasService.getObject`: an undecodable value is logged and treated
    /// as a miss; Redis errors propagate.
    async fn get(&self, key: &str) -> anyhow::Result<Option<CacheValue>> {
        let raw: Option<String> = self.pool.get(key).await?;
        let Some(raw) = raw else { return Ok(None) };
        match serde_json::from_str(&raw) {
            Ok(v) => Ok(Some(v)),
            Err(e) => {
                eprintln!("ERROR Redis getObject deserialize error: key={key}, err={e}");
                Ok(None)
            }
        }
    }

    /// Like Java `setObject`: a serialization error is logged and swallowed.
    async fn set(&self, key: &str, v: &CacheValue, ttl: Duration) -> anyhow::Result<()> {
        let json = match serde_json::to_string(v) {
            Ok(j) => j,
            Err(e) => {
                eprintln!("ERROR Redis setObject serialize error: key={key}, err={e}");
                return Ok(());
            }
        };
        let secs = i64::try_from(ttl.as_secs())?;
        let _: () = self
            .pool
            .set(key, json, Some(Expiration::EX(secs)), None, false)
            .await?;
        Ok(())
    }
}
