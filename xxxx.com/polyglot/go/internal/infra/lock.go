package infra

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/go-redsync/redsync/v4"
	"github.com/go-redsync/redsync/v4/redis/goredis/v9"
	"github.com/redis/go-redis/v9"
)

// lockRetryDelay is the poll interval while waiting for the lock (Redisson uses pub/sub; redsync polls).
const lockRetryDelay = 10 * time.Millisecond

// RedisLocker is a redsync (SET NX PX + random token, Lua compare-and-delete on unlock) lock.
type RedisLocker struct {
	rs *redsync.Redsync
}

func NewRedisLocker(rdb *redis.Client) *RedisLocker {
	return &RedisLocker{rs: redsync.New(goredis.NewPool(rdb))}
}

// TryLock retries until `wait` elapses (or ctx ends). ok=false, err=nil means timed out.
// The returned unlock deletes the key only if it still holds this caller's token.
func (l *RedisLocker) TryLock(ctx context.Context, key string, wait, lease time.Duration) (func() error, bool, error) {
	m := l.rs.NewMutex(key,
		redsync.WithExpiry(lease),
		redsync.WithTries(math.MaxInt32), // bounded by the wait deadline below
		redsync.WithRetryDelay(lockRetryDelay),
	)
	waitCtx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	if err := m.LockContext(waitCtx); err != nil {
		var taken *redsync.ErrTaken
		if errors.Is(err, redsync.ErrFailed) || errors.As(err, &taken) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return func() error {
		ok, err := m.UnlockContext(context.Background())
		if err != nil {
			return err
		}
		if !ok {
			return redsync.ErrLockAlreadyExpired
		}
		return nil
	}, true, nil
}
