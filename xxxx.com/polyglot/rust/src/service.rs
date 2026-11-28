//! Core algorithm: re-implements Java `TicketDetailAppServiceImpl.getTicketDetailByIdV2`:
//! L1 -> Redis -> distributed lock -> double-check -> DB -> put cache (null results included).

use std::sync::Arc;
use std::time::Duration;

use crate::model::{CacheValue, TicketDetail};
use crate::ports::{CacheSource, Counter, L1, LockGuard, Locker, Repo, Store};

pub const L1_TTL: Duration = Duration::from_secs(10);
pub const L1_MAX_SIZE: u64 = 10_000;
pub const REDIS_TTL: Duration = Duration::from_secs(600);
pub const REDIS_NULL_TTL: Duration = Duration::from_secs(60);
pub const LOCK_WAIT: Duration = Duration::from_secs(1);
pub const LOCK_LEASE: Duration = Duration::from_secs(5);

/// `PRO_TICKET:{lang}:ITEM:{ticketId}:{detailId}`
pub fn cache_key(lang: &str, ticket_id: i64, detail_id: i64) -> String {
    format!("PRO_TICKET:{lang}:ITEM:{ticket_id}:{detail_id}")
}

/// `PRO_LOCK:TICKET:{lang}:ITEM:{ticketId}:{detailId}`
pub fn lock_key(lang: &str, ticket_id: i64, detail_id: i64) -> String {
    format!("PRO_LOCK:TICKET:{lang}:ITEM:{ticket_id}:{detail_id}")
}

/// A cached "not found" (`data == None`) becomes `None`; otherwise the same `Arc` is returned.
fn found(v: Arc<CacheValue>) -> Option<Arc<CacheValue>> {
    v.data.is_some().then_some(v)
}

pub struct Service<L: L1, S: Store, K: Locker, R: Repo> {
    l1: L,
    store: S,
    locker: K,
    repo: R,
    counter: Arc<dyn Counter>,
    lang: String,
}

impl<L: L1, S: Store, K: Locker, R: Repo> Service<L, S, K, R> {
    pub fn new(
        l1: L,
        store: S,
        locker: K,
        repo: R,
        counter: Arc<dyn Counter>,
        lang: impl Into<String>,
    ) -> Self {
        Self {
            l1,
            store,
            locker,
            repo,
            counter,
            lang: lang.into(),
        }
    }

    /// `Ok(None)` when the detail does not exist (or belongs to another ticket);
    /// `Ok(Some(v))` guarantees `v.data.is_some()`. A cache hit returns the cached `Arc`
    /// itself (no `TicketDetail` clone on the hot path).
    pub async fn get_detail(
        &self,
        ticket_id: i64,
        detail_id: i64,
    ) -> anyhow::Result<Option<Arc<CacheValue>>> {
        let key = cache_key(&self.lang, ticket_id, detail_id);

        // 1-2. local -> Redis; a hit (even with data == None) is final.
        if let Some(cached) = self.get_from_cache(&key).await? {
            return Ok(found(cached));
        }

        // 3. distributed lock: only one request (across instances) goes to the DB for this key.
        let lock_key = lock_key(&self.lang, ticket_id, detail_id);
        let Some(guard) = self
            .locker
            .try_lock(&lock_key, LOCK_WAIT, LOCK_LEASE)
            .await?
        else {
            // waited too long: last cache try, then read the DB directly (degrade), no cache write.
            eprintln!("WARN Cannot acquire lock, fallback DB: key={key}");
            if let Some(cached) = self.get_from_cache(&key).await? {
                return Ok(found(cached));
            }
            let detail = self
                .load_from_db(ticket_id, detail_id, CacheSource::DbFallback)
                .await?;
            return Ok(detail.map(|d| {
                Arc::new(CacheValue {
                    data: Some(d),
                    version: chrono::Utc::now().timestamp_millis(),
                })
            }));
        };

        let result = self.load_locked(key, ticket_id, detail_id).await;
        // 9. always unlock (success or error); the guard only deletes the key if its token is
        // still ours. An unlock error is ignored: the lease (5s) expires the lock anyway.
        let _ = guard.unlock().await;
        result
    }

    /// Steps 4-8, run while holding the lock.
    async fn load_locked(
        &self,
        key: String,
        ticket_id: i64,
        detail_id: i64,
    ) -> anyhow::Result<Option<Arc<CacheValue>>> {
        // 4-5. double-check: the previous lock holder may have filled the cache.
        if let Some(cached) = self.get_from_cache(&key).await? {
            return Ok(found(cached));
        }
        // 6. DB
        let detail = self
            .load_from_db(ticket_id, detail_id, CacheSource::Db)
            .await?;
        // 7. cache null results too (anti cache-penetration)
        let value = Arc::new(CacheValue {
            data: detail,
            version: chrono::Utc::now().timestamp_millis(),
        });
        self.put_to_cache(key, value.clone()).await?;
        Ok(found(value))
    }

    /// L1 first, then Redis (filling L1 on a Redis hit).
    async fn get_from_cache(&self, key: &str) -> anyhow::Result<Option<Arc<CacheValue>>> {
        if let Some(v) = self.l1.get(key).await {
            self.counter.inc(CacheSource::Local);
            return Ok(Some(v));
        }
        let Some(v) = self.store.get(key).await? else {
            return Ok(None);
        };
        self.counter.inc(CacheSource::Redis);
        let v = Arc::new(v);
        self.l1.put(key.to_owned(), v.clone()).await;
        Ok(Some(v))
    }

    async fn put_to_cache(&self, key: String, value: Arc<CacheValue>) -> anyhow::Result<()> {
        let ttl = if value.data.is_some() {
            // +0..59s jitter so keys do not expire together (anti cache-avalanche)
            REDIS_TTL + Duration::from_secs(rand::random_range(0..60))
        } else {
            REDIS_NULL_TTL
        };
        self.store.set(&key, &value, ttl).await?;
        self.l1.put(key, value).await;
        Ok(())
    }

    async fn load_from_db(
        &self,
        ticket_id: i64,
        detail_id: i64,
        source: CacheSource,
    ) -> anyhow::Result<Option<TicketDetail>> {
        self.counter.inc(source);
        eprintln!("INFO Get ticket detail from DB: ticketId={ticket_id}, detailId={detail_id}");
        let detail = self.repo.find_by_id(detail_id).await?;
        Ok(detail.filter(|d| d.activity_id == ticket_id))
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::model::tests::sample_detail;
    use std::collections::{HashMap, VecDeque};
    use std::sync::Mutex;
    use std::sync::atomic::{AtomicUsize, Ordering};

    // ---------- fakes ----------

    #[derive(Default)]
    struct FakeL1 {
        m: Mutex<HashMap<String, Arc<CacheValue>>>,
        puts: AtomicUsize,
    }

    impl L1 for Arc<FakeL1> {
        async fn get(&self, key: &str) -> Option<Arc<CacheValue>> {
            self.m.lock().unwrap().get(key).cloned()
        }
        async fn put(&self, key: String, v: Arc<CacheValue>) {
            self.puts.fetch_add(1, Ordering::SeqCst);
            self.m.lock().unwrap().insert(key, v);
        }
    }

    #[derive(Default)]
    struct FakeStore {
        m: Mutex<HashMap<String, CacheValue>>,
        get_keys: Mutex<Vec<String>>,
        sets: Mutex<Vec<(String, CacheValue, Duration)>>,
        /// when non-empty, `get` pops from here instead of reading `m`
        get_queue: Mutex<VecDeque<Option<CacheValue>>>,
    }

    impl FakeStore {
        fn gets(&self) -> usize {
            self.get_keys.lock().unwrap().len()
        }
    }

    impl Store for Arc<FakeStore> {
        async fn get(&self, key: &str) -> anyhow::Result<Option<CacheValue>> {
            self.get_keys.lock().unwrap().push(key.to_owned());
            if let Some(v) = self.get_queue.lock().unwrap().pop_front() {
                return Ok(v);
            }
            Ok(self.m.lock().unwrap().get(key).cloned())
        }
        async fn set(&self, key: &str, v: &CacheValue, ttl: Duration) -> anyhow::Result<()> {
            self.sets
                .lock()
                .unwrap()
                .push((key.to_owned(), v.clone(), ttl));
            self.m.lock().unwrap().insert(key.to_owned(), v.clone());
            Ok(())
        }
    }

    #[derive(Default)]
    struct FakeLocker {
        deny: bool,
        calls: Mutex<Vec<(String, Duration, Duration)>>,
        unlocks: Arc<AtomicUsize>,
    }

    struct FakeGuard(Arc<AtomicUsize>);

    impl LockGuard for FakeGuard {
        async fn unlock(self) -> anyhow::Result<()> {
            self.0.fetch_add(1, Ordering::SeqCst);
            Ok(())
        }
    }

    impl Locker for Arc<FakeLocker> {
        type Guard = FakeGuard;
        async fn try_lock(
            &self,
            key: &str,
            wait: Duration,
            lease: Duration,
        ) -> anyhow::Result<Option<FakeGuard>> {
            self.calls
                .lock()
                .unwrap()
                .push((key.to_owned(), wait, lease));
            Ok((!self.deny).then(|| FakeGuard(self.unlocks.clone())))
        }
    }

    #[derive(Default)]
    struct FakeRepo {
        m: Mutex<HashMap<i64, TicketDetail>>,
        fail: bool,
        calls: AtomicUsize,
    }

    impl FakeRepo {
        fn calls(&self) -> usize {
            self.calls.load(Ordering::SeqCst)
        }
    }

    impl Repo for Arc<FakeRepo> {
        async fn find_by_id(&self, id: i64) -> anyhow::Result<Option<TicketDetail>> {
            self.calls.fetch_add(1, Ordering::SeqCst);
            if self.fail {
                anyhow::bail!("db down");
            }
            Ok(self.m.lock().unwrap().get(&id).cloned())
        }
    }

    #[derive(Default)]
    struct FakeCounter(Mutex<HashMap<CacheSource, usize>>);

    impl FakeCounter {
        fn get(&self, s: CacheSource) -> usize {
            self.0.lock().unwrap().get(&s).copied().unwrap_or(0)
        }
    }

    impl Counter for FakeCounter {
        fn inc(&self, source: CacheSource) {
            *self.0.lock().unwrap().entry(source).or_default() += 1;
        }
    }

    struct Env {
        l1: Arc<FakeL1>,
        store: Arc<FakeStore>,
        locker: Arc<FakeLocker>,
        repo: Arc<FakeRepo>,
        counter: Arc<FakeCounter>,
    }

    type TestService = Service<Arc<FakeL1>, Arc<FakeStore>, Arc<FakeLocker>, Arc<FakeRepo>>;

    impl Env {
        fn new() -> Self {
            Self::with(FakeLocker::default(), FakeRepo::default())
        }

        fn with(locker: FakeLocker, repo: FakeRepo) -> Self {
            repo.m
                .lock()
                .unwrap()
                .entry(1)
                .or_insert_with(sample_detail);
            Env {
                l1: Default::default(),
                store: Default::default(),
                locker: Arc::new(locker),
                repo: Arc::new(repo),
                counter: Default::default(),
            }
        }

        fn svc(&self) -> TestService {
            Service::new(
                self.l1.clone(),
                self.store.clone(),
                self.locker.clone(),
                self.repo.clone(),
                self.counter.clone(),
                "rust",
            )
        }

        fn unlocks(&self) -> usize {
            self.locker.unlocks.load(Ordering::SeqCst)
        }
    }

    // ---------- shared test matrix ----------

    #[tokio::test]
    async fn l1_hit_skips_redis_and_db() {
        let e = Env::new();
        let svc = e.svc();
        svc.get_detail(1, 1).await.unwrap();
        // first call: getFromCache + double-check after lock (as Java)
        let gets_after_first = e.store.gets();
        let v = svc.get_detail(1, 1).await.unwrap().expect("detail");
        let d = v.data.as_ref().unwrap();
        assert_eq!(d.id, 1);
        assert_eq!(e.store.gets(), gets_after_first, "store.get on L1 hit");
        assert_eq!(e.repo.calls(), 1);
        assert_eq!(e.counter.get(CacheSource::Local), 1);
    }

    #[tokio::test]
    async fn l1_hit_returns_cached_arc_without_clone() {
        let e = Env::new();
        let svc = e.svc();
        let first = svc.get_detail(1, 1).await.unwrap().expect("detail");
        let cached = e.l1.m.lock().unwrap()[&cache_key("rust", 1, 1)].clone();
        assert!(
            Arc::ptr_eq(&first, &cached),
            "DB load must return the Arc put into L1"
        );
        let hit = svc.get_detail(1, 1).await.unwrap().expect("detail");
        assert!(
            Arc::ptr_eq(&hit, &cached),
            "L1 hit must return the cached Arc itself"
        );
        assert_eq!(e.counter.get(CacheSource::Local), 1);
    }

    #[tokio::test]
    async fn l2_hit_fills_l1() {
        let e = Env::new();
        e.store.m.lock().unwrap().insert(
            cache_key("rust", 1, 1),
            CacheValue {
                data: Some(sample_detail()),
                version: 1,
            },
        );
        let svc = e.svc();
        let v = svc.get_detail(1, 1).await.unwrap().expect("detail");
        let d = v.data.as_ref().unwrap();
        assert_eq!(d.id, 1);
        assert_eq!(e.repo.calls(), 0);
        assert_eq!(e.counter.get(CacheSource::Redis), 1);
        assert!(
            e.locker.calls.lock().unwrap().is_empty(),
            "lock taken on L2 hit"
        );

        svc.get_detail(1, 1).await.unwrap().expect("detail");
        assert_eq!(e.counter.get(CacheSource::Local), 1);
        assert_eq!(e.store.gets(), 1);
    }

    #[tokio::test]
    async fn miss_loads_db_and_puts_cache() {
        let e = Env::new();
        let v = e.svc().get_detail(1, 1).await.unwrap().expect("detail");
        let d = v.data.as_ref().unwrap();
        assert_eq!(d, &sample_detail());
        assert_eq!(e.repo.calls(), 1);
        assert_eq!(e.counter.get(CacheSource::Db), 1);

        let sets = e.store.sets.lock().unwrap();
        assert_eq!(sets.len(), 1);
        let (key, val, ttl) = &sets[0];
        assert_eq!(key, &cache_key("rust", 1, 1));
        assert!(
            (Duration::from_secs(600)..=Duration::from_secs(659)).contains(ttl),
            "ttl {ttl:?} not in [600s, 659s]"
        );
        assert!(val.data.is_some() && val.version > 0, "cached {val:?}");
        assert!(
            e.l1.m
                .lock()
                .unwrap()
                .contains_key(&cache_key("rust", 1, 1)),
            "L1 missing key"
        );

        assert_eq!(e.unlocks(), 1);
        let calls = e.locker.calls.lock().unwrap();
        assert_eq!(
            (calls[0].1, calls[0].2),
            (Duration::from_secs(1), Duration::from_secs(5))
        );
    }

    #[tokio::test]
    async fn not_found_cached_with_60s_ttl() {
        let e = Env::new();
        let svc = e.svc();
        assert_eq!(svc.get_detail(1, 999_999).await.unwrap(), None);
        {
            let sets = e.store.sets.lock().unwrap();
            assert_eq!(sets.len(), 1);
            assert_eq!(sets[0].2, Duration::from_secs(60));
            assert_eq!(sets[0].1.data, None);
        }
        assert_eq!(svc.get_detail(1, 999_999).await.unwrap(), None);
        assert_eq!(e.repo.calls(), 1);
    }

    #[tokio::test]
    async fn activity_mismatch_is_not_found() {
        let repo = FakeRepo::default();
        repo.m.lock().unwrap().insert(
            1,
            TicketDetail {
                activity_id: 2,
                ..sample_detail()
            },
        );
        let e = Env::with(FakeLocker::default(), repo);
        assert_eq!(e.svc().get_detail(1, 1).await.unwrap(), None);
    }

    #[tokio::test]
    async fn lock_timeout_falls_back_to_db() {
        let e = Env::with(
            FakeLocker {
                deny: true,
                ..Default::default()
            },
            FakeRepo::default(),
        );
        let v = e.svc().get_detail(1, 1).await.unwrap().expect("detail");
        let d = v.data.as_ref().unwrap();
        assert_eq!(d.id, 1);
        assert_eq!(e.repo.calls(), 1);
        assert_eq!(e.counter.get(CacheSource::DbFallback), 1);
        assert_eq!(e.counter.get(CacheSource::Db), 0);
        assert!(
            e.store.sets.lock().unwrap().is_empty(),
            "no cache write on fallback"
        );
        assert_eq!(e.l1.puts.load(Ordering::SeqCst), 0);
        assert_eq!(e.unlocks(), 0);
    }

    #[tokio::test]
    async fn double_check_after_lock() {
        let e = Env::new();
        e.store.get_queue.lock().unwrap().extend([
            None,
            Some(CacheValue {
                data: Some(sample_detail()),
                version: 1,
            }),
        ]);
        let v = e.svc().get_detail(1, 1).await.unwrap().expect("detail");
        let d = v.data.as_ref().unwrap();
        assert_eq!(d.id, 1);
        assert_eq!(e.repo.calls(), 0);
        assert_eq!(e.unlocks(), 1);
    }

    #[tokio::test]
    async fn lock_released_on_db_error() {
        let e = Env::with(
            FakeLocker::default(),
            FakeRepo {
                fail: true,
                ..Default::default()
            },
        );
        let err = e.svc().get_detail(1, 1).await.unwrap_err();
        assert_eq!(err.to_string(), "db down");
        assert_eq!(e.unlocks(), 1);
        assert!(e.store.sets.lock().unwrap().is_empty());
    }

    #[tokio::test]
    async fn cache_key_includes_lang() {
        assert_eq!(cache_key("rust", 1, 1), "PRO_TICKET:rust:ITEM:1:1");
        assert_eq!(lock_key("rust", 1, 1), "PRO_LOCK:TICKET:rust:ITEM:1:1");
        let e = Env::new();
        e.svc().get_detail(1, 1).await.unwrap();
        assert_eq!(
            e.store.get_keys.lock().unwrap()[0],
            "PRO_TICKET:rust:ITEM:1:1"
        );
        assert_eq!(
            e.locker.calls.lock().unwrap()[0].0,
            "PRO_LOCK:TICKET:rust:ITEM:1:1"
        );
    }
}
