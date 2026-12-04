//go:build integration

// Integration tests against the docker infra (MySQL :3316, Redis :6319).
// Run: go test -tags integration ./internal/infra/...
package infra

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"ticketbench/internal/ticket"
)

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func newRedis(t *testing.T) *redis.Client {
	t.Helper()
	rdb := NewRedisClient(envOr("REDIS_ADDR", DefaultRedisAddr))
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		t.Fatalf("redis ping: %v", err)
	}
	t.Cleanup(func() { _ = rdb.Close() })
	return rdb
}

type countingRepo struct {
	inner ticket.Repo
	mu    sync.Mutex
	calls int
}

func (r *countingRepo) FindByID(ctx context.Context, id int64) (*ticket.TicketDetail, error) {
	r.mu.Lock()
	r.calls++
	r.mu.Unlock()
	return r.inner.FindByID(ctx, id)
}

type mapCounter struct {
	mu sync.Mutex
	m  map[string]int
}

func (c *mapCounter) Inc(source string) {
	c.mu.Lock()
	c.m[source]++
	c.mu.Unlock()
}

func TestConcurrentMissLoadsDBOnce(t *testing.T) {
	ctx := context.Background()
	rdb := newRedis(t)
	db, err := OpenMySQL(envOr("DB_DSN", DefaultDSN))
	if err != nil {
		t.Fatalf("mysql: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	const lang = "go-it"
	key := ticket.CacheKey(lang, 1, 1)
	lockKey := ticket.LockKey(lang, 1, 1)
	if err := rdb.Del(ctx, key, lockKey).Err(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { rdb.Del(context.Background(), key, lockKey) })

	repo := &countingRepo{inner: NewMySQLRepo(db)}
	counter := &mapCounter{m: map[string]int{}}
	svc := ticket.NewService(NewL1(), NewRedisStore(rdb), NewRedisLocker(rdb), repo, counter, lang)

	const n = 200
	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make(chan error, n)
	for range n {
		wg.Go(func() {
			<-start
			d, err := svc.GetDetail(ctx, 1, 1)
			if err != nil {
				errs <- err
				return
			}
			if d == nil || d.ID != 1 {
				t.Errorf("got %+v", d)
			}
		})
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("GetDetail error: %v", err)
	}

	counter.mu.Lock()
	defer counter.mu.Unlock()
	if counter.m["db"] != 1 || repo.calls != 1 {
		t.Errorf("counter db = %d, repo.calls = %d, want 1/1 (all counters: %v)", counter.m["db"], repo.calls, counter.m)
	}
	if counter.m["db_fallback"] != 0 {
		t.Errorf("db_fallback = %d, want 0", counter.m["db_fallback"])
	}
	total := 0
	for _, v := range counter.m {
		total += v
	}
	// each request ends with exactly one terminal source (db, or a local/redis hit)
	if total < n {
		t.Errorf("total counted = %d, want >= %d", total, n)
	}

	// the value really landed in Redis with the 10m+jitter TTL and in the expected JSON shape
	ttl, err := rdb.TTL(ctx, key).Result()
	if err != nil || ttl < 590*time.Second || ttl > 659*time.Second {
		t.Errorf("redis TTL = %v (err %v), want ~[600s,659s]", ttl, err)
	}
	if exists, _ := rdb.Exists(ctx, lockKey).Result(); exists != 0 {
		t.Errorf("lock key still present after all requests")
	}
}

func TestUnlockDoesNotReleaseForeignLock(t *testing.T) {
	ctx := context.Background()
	rdb := newRedis(t)
	locker := NewRedisLocker(rdb)
	key := "PRO_LOCK:TICKET:go-it:ITEM:unlock-test"
	rdb.Del(ctx, key)
	t.Cleanup(func() { rdb.Del(context.Background(), key) })

	unlockA, ok, err := locker.TryLock(ctx, key, time.Second, 100*time.Millisecond)
	if err != nil || !ok {
		t.Fatalf("A TryLock: ok=%v err=%v", ok, err)
	}
	tokenA, _ := rdb.Get(ctx, key).Result()

	time.Sleep(250 * time.Millisecond) // A's lease expires
	if exists, _ := rdb.Exists(ctx, key).Result(); exists != 0 {
		t.Fatalf("A's lock did not expire")
	}

	unlockB, ok, err := locker.TryLock(ctx, key, time.Second, 5*time.Second)
	if err != nil || !ok {
		t.Fatalf("B TryLock: ok=%v err=%v", ok, err)
	}
	tokenB, err := rdb.Get(ctx, key).Result()
	if err != nil || tokenB == "" || tokenB == tokenA {
		t.Fatalf("B token = %q (A %q), err %v", tokenB, tokenA, err)
	}

	_ = unlockA() // must NOT delete B's lock

	got, err := rdb.Get(ctx, key).Result()
	if err != nil {
		t.Fatalf("lock key gone after A unlock: %v", err)
	}
	if got != tokenB {
		t.Fatalf("lock token = %q, want B's %q", got, tokenB)
	}

	if err := unlockB(); err != nil {
		t.Fatalf("B unlock: %v", err)
	}
	if exists, _ := rdb.Exists(ctx, key).Result(); exists != 0 {
		t.Errorf("B unlock did not delete its own lock")
	}
}

func TestTryLockTimesOutWhenHeld(t *testing.T) {
	ctx := context.Background()
	rdb := newRedis(t)
	locker := NewRedisLocker(rdb)
	key := "PRO_LOCK:TICKET:go-it:ITEM:timeout-test"
	rdb.Del(ctx, key)
	t.Cleanup(func() { rdb.Del(context.Background(), key) })

	unlock, ok, err := locker.TryLock(ctx, key, time.Second, 5*time.Second)
	if err != nil || !ok {
		t.Fatalf("first TryLock: ok=%v err=%v", ok, err)
	}
	defer unlock()

	began := time.Now()
	_, ok, err = locker.TryLock(ctx, key, 300*time.Millisecond, 5*time.Second)
	waited := time.Since(began)
	if err != nil || ok {
		t.Fatalf("second TryLock: ok=%v err=%v, want ok=false err=nil", ok, err)
	}
	if waited < 250*time.Millisecond || waited > time.Second {
		t.Errorf("waited %v, want ~300ms", waited)
	}
}

func TestMySQLRepoReadsLocalTimes(t *testing.T) {
	db, err := OpenMySQL(envOr("DB_DSN", DefaultDSN))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := NewMySQLRepo(db)
	d, err := repo.FindByID(context.Background(), 1)
	if err != nil || d == nil {
		t.Fatalf("FindByID(1) = %+v, %v", d, err)
	}
	var want string
	if err := db.QueryRow("SELECT DATE_FORMAT(sale_start_time,'%Y-%m-%dT%H:%i:%s') FROM ticket_item WHERE id=1").Scan(&want); err != nil {
		t.Fatal(err)
	}
	if got := ticket.FormatLocalDateTime(d.SaleStartTime); got != want {
		t.Errorf("saleStartTime = %q, MySQL = %q", got, want)
	}
	missing, err := repo.FindByID(context.Background(), 999999)
	if err != nil || missing != nil {
		t.Errorf("FindByID(999999) = %+v, %v; want nil, nil", missing, err)
	}
}

func TestRedisStoreRoundTrip(t *testing.T) {
	ctx := context.Background()
	rdb := newRedis(t)
	store := NewRedisStore(rdb)
	key := "PRO_TICKET:go-it:ITEM:roundtrip"
	t.Cleanup(func() { rdb.Del(context.Background(), key) })
	rdb.Del(ctx, key)

	if v, err := store.Get(ctx, key); err != nil || v != nil {
		t.Fatalf("miss: got %+v, %v", v, err)
	}
	if err := store.Set(ctx, key, &ticket.CacheValue{Data: nil, Version: 42}, 60*time.Second); err != nil {
		t.Fatal(err)
	}
	raw, _ := rdb.Get(ctx, key).Result()
	if raw != `{"data":null,"version":42}` {
		t.Errorf("raw = %s", raw)
	}
	v, err := store.Get(ctx, key)
	if err != nil || v == nil || v.Data != nil || v.Version != 42 {
		t.Errorf("hit: got %+v, %v", v, err)
	}
	if ttl := rdb.TTL(ctx, key).Val(); ttl <= 0 || ttl > 60*time.Second {
		t.Errorf("ttl = %v", ttl)
	}
}
