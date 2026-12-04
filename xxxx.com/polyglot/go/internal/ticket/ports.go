package ticket

import (
	"context"
	"time"
)

// CacheValue is what L1 and Redis hold, mirroring Java's TicketDetailCache:
// a nil *CacheValue is a cache MISS, a non-nil one with Data == nil is a cached "not found".
type CacheValue struct {
	Data    *TicketDetail `json:"data"`
	Version int64         `json:"version"` // epoch millis when cached
}

// L1 is the in-process cache (max 10.000 entries, expire 10s after write).
type L1 interface {
	Get(key string) (*CacheValue, bool)
	Put(key string, v *CacheValue)
}

// Store is the distributed cache (Redis). Get returns (nil, nil) on a miss.
type Store interface {
	Get(ctx context.Context, key string) (*CacheValue, error)
	Set(ctx context.Context, key string, v *CacheValue, ttl time.Duration) error
}

// Locker is a distributed lock. ok == false (with err == nil) means the wait elapsed
// without acquiring the lock. Unlock only releases the lock if it is still ours.
type Locker interface {
	TryLock(ctx context.Context, key string, wait, lease time.Duration) (unlock func() error, ok bool, err error)
}

// Repo reads ticket_item by primary key. Returns (nil, nil) when the row does not exist.
type Repo interface {
	FindByID(ctx context.Context, id int64) (*TicketDetail, error)
}

// Counter counts cache outcomes: source is one of local|redis|db|db_fallback.
type Counter interface {
	Inc(source string)
}
