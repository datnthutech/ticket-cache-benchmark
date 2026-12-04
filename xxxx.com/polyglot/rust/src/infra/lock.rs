use std::time::Duration;

use fred::prelude::*;
use fred::types::{Expiration, SetOptions};
use tokio::time::Instant;

use crate::ports::{LockGuard, Locker};

/// Poll interval while waiting for the lock (Redisson uses pub/sub; we poll like redsync).
const RETRY_DELAY: Duration = Duration::from_millis(10);

/// Compare-and-delete: only the holder of the token may release the lock.
const UNLOCK_SCRIPT: &str =
    "if redis.call('get',KEYS[1])==ARGV[1] then return redis.call('del',KEYS[1]) else return 0 end";

/// `SET key token NX PX lease`, retried every 10ms until `wait` elapses.
#[derive(Clone)]
pub struct RedisLocker {
    pool: Pool,
}

impl RedisLocker {
    pub fn new(pool: Pool) -> Self {
        Self { pool }
    }
}

/// A held lock; `unlock` must be called (the lease releases it if the holder vanishes).
pub struct RedisLockGuard {
    pool: Pool,
    key: String,
    token: String,
}

impl Locker for RedisLocker {
    type Guard = RedisLockGuard;

    async fn try_lock(
        &self,
        key: &str,
        wait: Duration,
        lease: Duration,
    ) -> anyhow::Result<Option<RedisLockGuard>> {
        let token = format!("{:032x}", rand::random::<u128>());
        let lease_ms = i64::try_from(lease.as_millis())?;
        let deadline = Instant::now() + wait;
        loop {
            let set: Option<String> = self
                .pool
                .set(
                    key,
                    token.as_str(),
                    Some(Expiration::PX(lease_ms)),
                    Some(SetOptions::NX),
                    false,
                )
                .await?;
            if set.is_some() {
                return Ok(Some(RedisLockGuard {
                    pool: self.pool.clone(),
                    key: key.to_owned(),
                    token,
                }));
            }
            let now = Instant::now();
            if now >= deadline {
                return Ok(None);
            }
            tokio::time::sleep(RETRY_DELAY.min(deadline - now)).await;
        }
    }
}

impl LockGuard for RedisLockGuard {
    /// Deletes the key only if it still holds our token (it may have expired and been taken).
    async fn unlock(self) -> anyhow::Result<()> {
        let _deleted: i64 = self
            .pool
            .eval(UNLOCK_SCRIPT, vec![self.key], vec![self.token])
            .await?;
        Ok(())
    }
}
