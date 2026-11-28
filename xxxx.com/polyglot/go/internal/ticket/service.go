package ticket

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"strconv"
	"time"
)

const (
	L1TTL       = 10 * time.Second
	L1MaxSize   = 10_000
	RedisTTL    = 10 * time.Minute
	RedisNilTTL = 60 * time.Second
	LockWait    = 1 * time.Second
	LockLease   = 5 * time.Second
)

// CacheKey = PRO_TICKET:{lang}:ITEM:{ticketId}:{detailId}
func CacheKey(lang string, ticketID, detailID int64) string {
	return "PRO_TICKET:" + lang + ":ITEM:" + strconv.FormatInt(ticketID, 10) + ":" + strconv.FormatInt(detailID, 10)
}

// LockKey = PRO_LOCK:TICKET:{lang}:ITEM:{ticketId}:{detailId}
func LockKey(lang string, ticketID, detailID int64) string {
	return "PRO_LOCK:TICKET:" + lang + ":ITEM:" + strconv.FormatInt(ticketID, 10) + ":" + strconv.FormatInt(detailID, 10)
}

// Service re-implements Java TicketDetailAppServiceImpl.getTicketDetailByIdV2:
// L1 -> Redis -> distributed lock -> double-check -> DB -> put cache (null included).
type Service struct {
	l1      L1
	store   Store
	locker  Locker
	repo    Repo
	counter Counter
	lang    string
}

func NewService(l1 L1, store Store, locker Locker, repo Repo, counter Counter, lang string) *Service {
	return &Service{l1: l1, store: store, locker: locker, repo: repo, counter: counter, lang: lang}
}

// GetDetail returns (nil, nil) when the detail does not exist (or belongs to another ticket).
func (s *Service) GetDetail(ctx context.Context, ticketID, detailID int64) (*TicketDetail, error) {
	cacheKey := CacheKey(s.lang, ticketID, detailID)

	// 1-2. local -> Redis; a hit (even with Data == nil) is final.
	cached, err := s.getFromCache(ctx, cacheKey)
	if err != nil {
		return nil, err
	}
	if cached != nil {
		return cached.Data, nil
	}

	// 3. distributed lock: only one request (across instances) goes to the DB for this key.
	unlock, ok, err := s.locker.TryLock(ctx, LockKey(s.lang, ticketID, detailID), LockWait, LockLease)
	if err != nil {
		return nil, err
	}
	if !ok {
		// waited too long: last cache try, then read the DB directly (degrade), no cache write.
		slog.Warn("Cannot acquire lock, fallback DB", "key", cacheKey)
		retry, err := s.getFromCache(ctx, cacheKey)
		if err != nil {
			return nil, err
		}
		if retry != nil {
			return retry.Data, nil
		}
		return s.loadFromDB(ctx, ticketID, detailID, "db_fallback")
	}
	// 9. always unlock; the locker only deletes the key if its token is still ours.
	defer func() { _ = unlock() }()

	// 4-5. double-check: the previous lock holder may have filled the cache.
	cached, err = s.getFromCache(ctx, cacheKey)
	if err != nil {
		return nil, err
	}
	if cached != nil {
		return cached.Data, nil
	}

	// 6. DB
	detail, err := s.loadFromDB(ctx, ticketID, detailID, "db")
	if err != nil {
		return nil, err
	}

	// 7. cache null results too (anti cache-penetration)
	if err := s.putToCache(ctx, cacheKey, &CacheValue{Data: detail, Version: time.Now().UnixMilli()}); err != nil {
		return nil, err
	}
	return detail, nil
}

// getFromCache: L1 first, then Redis (filling L1 on a Redis hit).
func (s *Service) getFromCache(ctx context.Context, key string) (*CacheValue, error) {
	if v, ok := s.l1.Get(key); ok && v != nil {
		s.counter.Inc("local")
		return v, nil
	}
	v, err := s.store.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	if v != nil {
		s.counter.Inc("redis")
		s.l1.Put(key, v)
	}
	return v, nil
}

func (s *Service) putToCache(ctx context.Context, key string, v *CacheValue) error {
	ttl := RedisNilTTL
	if v.Data != nil {
		// +0..59s jitter so keys do not expire together (anti cache-avalanche)
		ttl = RedisTTL + time.Duration(rand.IntN(60))*time.Second
	}
	if err := s.store.Set(ctx, key, v, ttl); err != nil {
		return err
	}
	s.l1.Put(key, v)
	return nil
}

func (s *Service) loadFromDB(ctx context.Context, ticketID, detailID int64, source string) (*TicketDetail, error) {
	s.counter.Inc(source)
	slog.Info("Get ticket detail from DB", "ticketId", ticketID, "detailId", detailID)
	d, err := s.repo.FindByID(ctx, detailID)
	if err != nil {
		return nil, err
	}
	if d == nil || d.ActivityID != ticketID {
		return nil, nil
	}
	return d, nil
}
