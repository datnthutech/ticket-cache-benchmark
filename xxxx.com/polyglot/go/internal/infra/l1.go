package infra

import (
	"github.com/maypok86/otter/v2"

	"ticketbench/internal/ticket"
)

// L1 is the in-process cache: otter, max 10.000 entries, expire 10s after write (= Caffeine config in Java).
type L1 struct {
	c *otter.Cache[string, *ticket.CacheValue]
}

func NewL1() *L1 {
	return &L1{c: otter.Must(&otter.Options[string, *ticket.CacheValue]{
		MaximumSize:      ticket.L1MaxSize,
		ExpiryCalculator: otter.ExpiryWriting[string, *ticket.CacheValue](ticket.L1TTL),
	})}
}

func (l *L1) Get(key string) (*ticket.CacheValue, bool) { return l.c.GetIfPresent(key) }

func (l *L1) Put(key string, v *ticket.CacheValue) { l.c.Set(key, v) }
