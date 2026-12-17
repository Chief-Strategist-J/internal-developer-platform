// Package adapters provides health checker repository adapters.
//
// Architectural Blueprint:
// - Step 11 Adapter: Redis cache probe issuing a real PING.
// - Zero comments below this header.
package adapters

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

type redisCachePinger struct {
	client *redis.Client
}

func NewRedisCachePinger(addr string, timeout time.Duration) CachePinger {
	if addr == "" {
		return nil
	}
	return &redisCachePinger{client: redis.NewClient(&redis.Options{Addr: addr, DialTimeout: timeout, ReadTimeout: timeout, WriteTimeout: timeout})}
}

func (p *redisCachePinger) Ping(ctx context.Context) error {
	return p.client.Ping(ctx).Err()
}
