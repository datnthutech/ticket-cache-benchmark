package infra

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	"ticketbench/internal/ticket"
)

const DefaultRedisAddr = "127.0.0.1:6319"

func NewRedisClient(addr string) *redis.Client {
	return redis.NewClient(&redis.Options{Addr: addr})
}

// RedisStore is the L2 cache: plain GET / SET EX of the JSON {"data":...,"version":...}.
type RedisStore struct {
	rdb *redis.Client
}

func NewRedisStore(rdb *redis.Client) *RedisStore { return &RedisStore{rdb: rdb} }

// Get returns (nil, nil) on a miss. Like Java RedisInfrasService.getObject, an undecodable
// value is logged and treated as a miss; Redis errors propagate.
func (s *RedisStore) Get(ctx context.Context, key string) (*ticket.CacheValue, error) {
	b, err := s.rdb.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var v ticket.CacheValue
	if err := json.Unmarshal(b, &v); err != nil {
		slog.Error("Redis getObject deserialize error", "key", key, "err", err)
		return nil, nil
	}
	return &v, nil
}

func (s *RedisStore) Set(ctx context.Context, key string, v *ticket.CacheValue, ttl time.Duration) error {
	b, err := json.Marshal(v)
	if err != nil {
		slog.Error("Redis setObject serialize error", "key", key, "err", err)
		return nil
	}
	return s.rdb.Set(ctx, key, b, ttl).Err()
}
