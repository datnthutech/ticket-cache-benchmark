//! Integration tests against the docker infra (MySQL :3316, Redis :6319).
//! Run: cargo test --test integration -- --ignored
//! Keys use lang "rust-it" so they never touch the app's "rust" keys.

use std::collections::HashMap;
use std::sync::atomic::{AtomicUsize, Ordering};
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

use fred::prelude::*;
use ticketbench::infra::{l1::MokaL1, lock::RedisLocker, mysql, redis};
use ticketbench::model::{CacheValue, TicketDetail, local_date_time};
use ticketbench::ports::{CacheSource, Counter, LockGuard, Locker, Repo, Store};
use ticketbench::service::{Service, cache_key, lock_key};

const LANG: &str = "rust-it";

fn env_or(k: &str, def: &str) -> String {
    std::env::var(k)
        .ok()
        .filter(|v| !v.is_empty())
        .unwrap_or_else(|| def.to_owned())
}

async fn redis_pool() -> Pool {
    redis::connect(&env_or("REDIS_ADDR", redis::DEFAULT_REDIS_ADDR))
        .await
        .expect("redis connect")
}

async fn mysql_pool() -> sqlx::MySqlPool {
    mysql::connect(&env_or("DB_DSN", mysql::DEFAULT_DSN))
        .await
        .expect("mysql connect")
}

async fn del(pool: &Pool, keys: &[&str]) {
    let keys: Vec<String> = keys.iter().map(|k| k.to_string()).collect();
    let _: i64 = pool.del(keys).await.expect("DEL");
}

async fn get_str(pool: &Pool, key: &str) -> Option<String> {
    pool.get(key).await.expect("GET")
}

struct CountingRepo<R> {
    inner: R,
    calls: Arc<AtomicUsize>,
}

impl<R: Repo> Repo for CountingRepo<R> {
    async fn find_by_id(&self, id: i64) -> anyhow::Result<Option<TicketDetail>> {
        self.calls.fetch_add(1, Ordering::SeqCst);
        self.inner.find_by_id(id).await
    }
}

#[derive(Default)]
struct MapCounter(Mutex<HashMap<CacheSource, usize>>);

impl MapCounter {
    fn get(&self, s: CacheSource) -> usize {
        self.0.lock().unwrap().get(&s).copied().unwrap_or(0)
    }
    fn total(&self) -> usize {
        self.0.lock().unwrap().values().sum()
    }
}

impl Counter for MapCounter {
    fn inc(&self, source: CacheSource) {
        *self.0.lock().unwrap().entry(source).or_default() += 1;
    }
}

#[tokio::test(flavor = "multi_thread", worker_threads = 8)]
#[ignore = "needs docker MySQL :3316 + Redis :6319"]
async fn concurrent_miss_loads_db_once() {
    let rp = redis_pool().await;
    let key = cache_key(LANG, 1, 1);
    let lkey = lock_key(LANG, 1, 1);
    del(&rp, &[&key, &lkey]).await;

    let repo_calls = Arc::new(AtomicUsize::new(0));
    let repo = CountingRepo {
        inner: mysql::MySqlRepo::new(mysql_pool().await),
        calls: repo_calls.clone(),
    };
    let counter = Arc::new(MapCounter::default());
    let svc = Arc::new(Service::new(
        MokaL1::new(),
        redis::RedisStore::new(rp.clone()),
        RedisLocker::new(rp.clone()),
        repo,
        counter.clone(),
        LANG,
    ));

    const N: usize = 200;
    let barrier = Arc::new(tokio::sync::Barrier::new(N));
    let tasks: Vec<_> = (0..N)
        .map(|_| {
            let svc = svc.clone();
            let barrier = barrier.clone();
            tokio::spawn(async move {
                barrier.wait().await;
                svc.get_detail(1, 1).await
            })
        })
        .collect();
    for t in tasks {
        let v = t.await.unwrap().expect("get_detail").expect("detail 1");
        assert_eq!(v.data.as_ref().expect("data").id, 1);
    }

    assert_eq!(
        (
            counter.get(CacheSource::Db),
            repo_calls.load(Ordering::SeqCst)
        ),
        (1, 1),
        "db counter / repo calls (all counters {:?})",
        counter.0.lock().unwrap()
    );
    assert_eq!(counter.get(CacheSource::DbFallback), 0);
    // each request ends with exactly one terminal source (db, or a local/redis hit)
    assert!(counter.total() >= N, "total counted {}", counter.total());

    let ttl: i64 = rp.ttl(&key).await.unwrap();
    assert!(
        (590..=659).contains(&ttl),
        "redis TTL {ttl}, want ~[600, 659]"
    );
    let exists: i64 = rp.exists(&lkey).await.unwrap();
    assert_eq!(exists, 0, "lock key still present");
    del(&rp, &[&key, &lkey]).await;
}

#[tokio::test]
#[ignore = "needs docker Redis :6319"]
async fn unlock_does_not_release_foreign_lock() {
    let rp = redis_pool().await;
    let locker = RedisLocker::new(rp.clone());
    let key = "PRO_LOCK:TICKET:rust-it:ITEM:unlock-test";
    del(&rp, &[key]).await;

    let guard_a = locker
        .try_lock(key, Duration::from_secs(1), Duration::from_millis(100))
        .await
        .unwrap()
        .expect("A lock");
    let token_a = get_str(&rp, key).await.expect("A token");

    tokio::time::sleep(Duration::from_millis(250)).await; // A's lease expires
    assert_eq!(get_str(&rp, key).await, None, "A's lock did not expire");

    let guard_b = locker
        .try_lock(key, Duration::from_secs(1), Duration::from_secs(5))
        .await
        .unwrap()
        .expect("B lock");
    let token_b = get_str(&rp, key).await.expect("B token");
    assert_ne!(token_a, token_b);

    let _ = guard_a.unlock().await; // must NOT delete B's lock
    assert_eq!(
        get_str(&rp, key).await.as_deref(),
        Some(token_b.as_str()),
        "B's lock was released by A"
    );

    guard_b.unlock().await.unwrap();
    assert_eq!(
        get_str(&rp, key).await,
        None,
        "B unlock did not delete its own lock"
    );
}

#[tokio::test]
#[ignore = "needs docker Redis :6319"]
async fn try_lock_times_out_when_held() {
    let rp = redis_pool().await;
    let locker = RedisLocker::new(rp.clone());
    let key = "PRO_LOCK:TICKET:rust-it:ITEM:timeout-test";
    del(&rp, &[key]).await;

    let held = locker
        .try_lock(key, Duration::from_secs(1), Duration::from_secs(5))
        .await
        .unwrap()
        .expect("first");
    let began = Instant::now();
    let second = locker
        .try_lock(key, Duration::from_millis(300), Duration::from_secs(5))
        .await
        .unwrap();
    let waited = began.elapsed();
    assert!(second.is_none(), "second lock acquired while held");
    assert!(
        (Duration::from_millis(250)..=Duration::from_secs(1)).contains(&waited),
        "waited {waited:?}, want ~300ms"
    );
    held.unlock().await.unwrap();
}

#[tokio::test]
#[ignore = "needs docker MySQL :3316"]
async fn mysql_repo_reads_local_times() {
    let pool = mysql_pool().await;
    let want: String = sqlx::query_scalar(
        "SELECT DATE_FORMAT(sale_start_time,'%Y-%m-%dT%H:%i:%s') FROM ticket_item WHERE id=1",
    )
    .fetch_one(&pool)
    .await
    .unwrap();
    let repo = mysql::MySqlRepo::new(pool);
    let d = repo.find_by_id(1).await.unwrap().expect("row 1");
    assert_eq!(
        local_date_time::format(&d.sale_start_time).to_string(),
        want
    );
    assert_eq!(repo.find_by_id(999_999).await.unwrap(), None);
}

#[tokio::test]
#[ignore = "needs docker Redis :6319"]
async fn redis_store_round_trip() {
    let rp = redis_pool().await;
    let store = redis::RedisStore::new(rp.clone());
    let key = "PRO_TICKET:rust-it:ITEM:roundtrip";
    del(&rp, &[key]).await;

    assert_eq!(store.get(key).await.unwrap(), None);
    store
        .set(
            key,
            &CacheValue {
                data: None,
                version: 42,
            },
            Duration::from_secs(60),
        )
        .await
        .unwrap();
    assert_eq!(
        get_str(&rp, key).await.as_deref(),
        Some(r#"{"data":null,"version":42}"#)
    );
    assert_eq!(
        store.get(key).await.unwrap(),
        Some(CacheValue {
            data: None,
            version: 42
        })
    );
    let ttl: i64 = rp.ttl(key).await.unwrap();
    assert!((1..=60).contains(&ttl), "ttl {ttl}");

    // undecodable value = logged miss (Java RedisInfrasService.getObject)
    let _: () = rp.set(key, "not-json", None, None, false).await.unwrap();
    assert_eq!(store.get(key).await.unwrap(), None);
    del(&rp, &[key]).await;
}
