package ticket

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// ---------- fakes ----------

type fakeL1 struct {
	mu   sync.Mutex
	m    map[string]*CacheValue
	puts int
}

func newFakeL1() *fakeL1 { return &fakeL1{m: map[string]*CacheValue{}} }

func (f *fakeL1) Get(key string) (*CacheValue, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.m[key]
	return v, ok
}

func (f *fakeL1) Put(key string, v *CacheValue) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.puts++
	f.m[key] = v
}

type setCall struct {
	key string
	val *CacheValue
	ttl time.Duration
}

type fakeStore struct {
	mu       sync.Mutex
	m        map[string]*CacheValue
	gets     int
	getKeys  []string
	sets     []setCall
	getQueue []*CacheValue // if non-empty, Get pops from it instead of reading m
}

func newFakeStore() *fakeStore { return &fakeStore{m: map[string]*CacheValue{}} }

func (f *fakeStore) Get(_ context.Context, key string) (*CacheValue, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gets++
	f.getKeys = append(f.getKeys, key)
	if len(f.getQueue) > 0 {
		v := f.getQueue[0]
		f.getQueue = f.getQueue[1:]
		return v, nil
	}
	return f.m[key], nil
}

func (f *fakeStore) Set(_ context.Context, key string, v *CacheValue, ttl time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sets = append(f.sets, setCall{key, v, ttl})
	f.m[key] = v
	return nil
}

type fakeLocker struct {
	mu          sync.Mutex
	deny        bool
	keys        []string
	waits       []time.Duration
	leases      []time.Duration
	unlockCalls int
}

func (f *fakeLocker) TryLock(_ context.Context, key string, wait, lease time.Duration) (func() error, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.keys = append(f.keys, key)
	f.waits = append(f.waits, wait)
	f.leases = append(f.leases, lease)
	if f.deny {
		return nil, false, nil
	}
	return func() error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.unlockCalls++
		return nil
	}, true, nil
}

type fakeRepo struct {
	mu    sync.Mutex
	m     map[int64]*TicketDetail
	err   error
	calls int
}

func (f *fakeRepo) FindByID(_ context.Context, id int64) (*TicketDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.m[id], nil
}

type fakeCounter struct {
	mu sync.Mutex
	m  map[string]int
}

func (f *fakeCounter) Inc(source string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.m[source]++
}

func (f *fakeCounter) get(source string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.m[source]
}

type env struct {
	l1      *fakeL1
	store   *fakeStore
	locker  *fakeLocker
	repo    *fakeRepo
	counter *fakeCounter
	svc     *Service
}

func newEnv() *env {
	e := &env{
		l1:      newFakeL1(),
		store:   newFakeStore(),
		locker:  &fakeLocker{},
		repo:    &fakeRepo{m: map[int64]*TicketDetail{1: sampleDetail()}},
		counter: &fakeCounter{m: map[string]int{}},
	}
	e.svc = NewService(e.l1, e.store, e.locker, e.repo, e.counter, "go")
	return e
}

var ctx = context.Background()

func mustGet(t *testing.T, e *env, ticketID, detailID int64) *TicketDetail {
	t.Helper()
	d, err := e.svc.GetDetail(ctx, ticketID, detailID)
	if err != nil {
		t.Fatalf("GetDetail(%d,%d) error: %v", ticketID, detailID, err)
	}
	return d
}

// ---------- shared test matrix ----------

func TestL1HitSkipsRedisAndDB(t *testing.T) {
	e := newEnv()
	mustGet(t, e, 1, 1)
	getsAfterFirst := e.store.gets // first call: getFromCache + double-check after lock (as Java)
	d := mustGet(t, e, 1, 1)
	if d == nil || d.ID != 1 {
		t.Fatalf("second call: got %+v", d)
	}
	if e.store.gets != getsAfterFirst {
		t.Errorf("store.gets grew from %d to %d on L1 hit", getsAfterFirst, e.store.gets)
	}
	if e.repo.calls != 1 {
		t.Errorf("repo.calls = %d, want 1", e.repo.calls)
	}
	if got := e.counter.get("local"); got != 1 {
		t.Errorf("counter local = %d, want 1", got)
	}
}

func TestL2HitFillsL1(t *testing.T) {
	e := newEnv()
	e.store.m[CacheKey("go", 1, 1)] = &CacheValue{Data: sampleDetail(), Version: 1}
	d := mustGet(t, e, 1, 1)
	if d == nil || d.ID != 1 {
		t.Fatalf("got %+v", d)
	}
	if e.repo.calls != 0 {
		t.Errorf("repo.calls = %d, want 0", e.repo.calls)
	}
	if got := e.counter.get("redis"); got != 1 {
		t.Errorf("counter redis = %d, want 1", got)
	}
	if len(e.locker.keys) != 0 {
		t.Errorf("lock taken on L2 hit")
	}
	mustGet(t, e, 1, 1)
	if got := e.counter.get("local"); got != 1 {
		t.Errorf("counter local = %d, want 1", got)
	}
	if e.store.gets != 1 {
		t.Errorf("store.gets = %d, want 1", e.store.gets)
	}
}

func TestMissLoadsDBAndPutsCache(t *testing.T) {
	e := newEnv()
	d := mustGet(t, e, 1, 1)
	if d == nil || d.ID != 1 {
		t.Fatalf("got %+v", d)
	}
	if e.repo.calls != 1 {
		t.Errorf("repo.calls = %d, want 1", e.repo.calls)
	}
	if got := e.counter.get("db"); got != 1 {
		t.Errorf("counter db = %d, want 1", got)
	}
	if len(e.store.sets) != 1 {
		t.Fatalf("store.sets = %d, want 1", len(e.store.sets))
	}
	s := e.store.sets[0]
	if s.key != CacheKey("go", 1, 1) {
		t.Errorf("set key = %q", s.key)
	}
	if s.ttl < 600*time.Second || s.ttl > 659*time.Second {
		t.Errorf("ttl = %v, want in [600s, 659s]", s.ttl)
	}
	if s.val.Data == nil || s.val.Version <= 0 {
		t.Errorf("cached value = %+v", s.val)
	}
	if _, ok := e.l1.Get(CacheKey("go", 1, 1)); !ok {
		t.Error("L1 missing key after DB load")
	}
	if e.locker.unlockCalls != 1 {
		t.Errorf("unlockCalls = %d, want 1", e.locker.unlockCalls)
	}
	if e.locker.waits[0] != time.Second || e.locker.leases[0] != 5*time.Second {
		t.Errorf("lock wait/lease = %v/%v, want 1s/5s", e.locker.waits[0], e.locker.leases[0])
	}
}

func TestNotFoundCachedWith60sTTL(t *testing.T) {
	e := newEnv()
	e.repo.m = map[int64]*TicketDetail{}
	d := mustGet(t, e, 1, 999999)
	if d != nil {
		t.Fatalf("got %+v, want nil", d)
	}
	if len(e.store.sets) != 1 || e.store.sets[0].ttl != 60*time.Second {
		t.Fatalf("sets = %+v, want one set with ttl 60s", e.store.sets)
	}
	if e.store.sets[0].val == nil || e.store.sets[0].val.Data != nil {
		t.Errorf("cached value = %+v, want wrapper with nil data", e.store.sets[0].val)
	}
	if d := mustGet(t, e, 1, 999999); d != nil {
		t.Fatalf("second call got %+v, want nil", d)
	}
	if e.repo.calls != 1 {
		t.Errorf("repo.calls = %d, want 1", e.repo.calls)
	}
}

func TestActivityMismatchIsNotFound(t *testing.T) {
	e := newEnv()
	other := sampleDetail()
	other.ActivityID = 2
	e.repo.m[1] = other
	if d := mustGet(t, e, 1, 1); d != nil {
		t.Fatalf("got %+v, want nil", d)
	}
}

func TestLockTimeoutFallsBackToDB(t *testing.T) {
	e := newEnv()
	e.locker.deny = true
	d := mustGet(t, e, 1, 1)
	if d == nil || d.ID != 1 {
		t.Fatalf("got %+v", d)
	}
	if e.repo.calls != 1 {
		t.Errorf("repo.calls = %d, want 1", e.repo.calls)
	}
	if got := e.counter.get("db_fallback"); got != 1 {
		t.Errorf("counter db_fallback = %d, want 1", got)
	}
	if got := e.counter.get("db"); got != 0 {
		t.Errorf("counter db = %d, want 0", got)
	}
	if len(e.store.sets) != 0 {
		t.Errorf("store.sets = %d, want 0", len(e.store.sets))
	}
	if e.l1.puts != 0 {
		t.Errorf("l1.puts = %d, want 0", e.l1.puts)
	}
}

func TestDoubleCheckAfterLock(t *testing.T) {
	e := newEnv()
	e.store.getQueue = []*CacheValue{nil, {Data: sampleDetail(), Version: 1}}
	d := mustGet(t, e, 1, 1)
	if d == nil || d.ID != 1 {
		t.Fatalf("got %+v", d)
	}
	if e.repo.calls != 0 {
		t.Errorf("repo.calls = %d, want 0", e.repo.calls)
	}
	if e.locker.unlockCalls != 1 {
		t.Errorf("unlockCalls = %d, want 1", e.locker.unlockCalls)
	}
}

func TestLockReleasedOnDBError(t *testing.T) {
	e := newEnv()
	boom := errors.New("db down")
	e.repo.err = boom
	_, err := e.svc.GetDetail(ctx, 1, 1)
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
	if e.locker.unlockCalls != 1 {
		t.Errorf("unlockCalls = %d, want 1", e.locker.unlockCalls)
	}
	if len(e.store.sets) != 0 {
		t.Errorf("store.sets = %d, want 0", len(e.store.sets))
	}
}

func TestCacheKeyIncludesLang(t *testing.T) {
	if got := CacheKey("go", 1, 1); got != "PRO_TICKET:go:ITEM:1:1" {
		t.Errorf("CacheKey = %q", got)
	}
	if got := LockKey("go", 1, 1); got != "PRO_LOCK:TICKET:go:ITEM:1:1" {
		t.Errorf("LockKey = %q", got)
	}
	e := newEnv()
	mustGet(t, e, 1, 1)
	if e.store.getKeys[0] != "PRO_TICKET:go:ITEM:1:1" {
		t.Errorf("store key used = %q", e.store.getKeys[0])
	}
	if e.locker.keys[0] != "PRO_LOCK:TICKET:go:ITEM:1:1" {
		t.Errorf("lock key used = %q", e.locker.keys[0])
	}
}
