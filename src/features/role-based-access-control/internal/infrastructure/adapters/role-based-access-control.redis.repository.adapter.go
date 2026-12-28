/*
ALGORITHM & ARCHITECTURE BLUEPRINT: RBAC REDIS REVOCATION & INVALIDATION ADAPTER

1. Architecture Role:
  - Step 11 Outbound Adapter: Implements ports.RevocationStorePort using github.com/redis/go-redis/v9.
  - Fails closed by returning explicit infrastructure errors on Redis unavailability.
  - Supports distributed PDP cache invalidation via Redis Pub/Sub channel ("rbac:cache:invalidate").
  - Enforces Tier-4 OpenTelemetry spans and zero inline comments inside function bodies.
*/
package adapters

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	rbacQueries "internal-developer-platform/src/features/role-based-access-control/internal/infrastructure/queries"
	"internal-developer-platform/src/features/role-based-access-control/internal/infrastructure/recovery"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
)

const (
	spanAcquireLeaderLease     = "redis.revocation.try_acquire_leader_lease"
	spanProcessInvalidation    = "process " + constants.RBACInvalidationChannel
	spanPublishInvalidationAck = "publish " + constants.RBACInvalidationAckChannel
)

type RedisRevocationAdapter struct {
	client *redis.Client
	addr   string
}

func NewRedisRevocationAdapter(addr string, timeout time.Duration) *RedisRevocationAdapter {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	var client *redis.Client
	if addr != "" {
		client = redis.NewClient(&redis.Options{
			Addr:         addr,
			DialTimeout:  timeout,
			ReadTimeout:  timeout,
			WriteTimeout: timeout,
		})
	}
	return &RedisRevocationAdapter{
		client: client,
		addr:   addr,
	}
}

func NewRedisSentinelRevocationAdapter(sentinelAddrs []string, masterName string, timeout time.Duration) *RedisRevocationAdapter {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	var client *redis.Client
	if len(sentinelAddrs) > 0 && masterName != "" {
		client = redis.NewFailoverClient(&redis.FailoverOptions{
			MasterName:    masterName,
			SentinelAddrs: sentinelAddrs,
			DialTimeout:   timeout,
			ReadTimeout:   timeout,
			WriteTimeout:  timeout,
		})
	}
	return &RedisRevocationAdapter{
		client: client,
		addr:   masterName,
	}
}

func (a *RedisRevocationAdapter) IsRevoked(ctx context.Context, subjectID string, jti string) (bool, error) {
	return instrument.ClientSpanResult(ctx, "redis.revocation.is_revoked", func(ctx context.Context) (bool, error) {
		if a.client == nil {
			return false, instrument.NewError("rbac.redis_unconfigured", "redis client is not configured")
		}
		if subjectID != "" {
			count, err := a.client.Exists(ctx, rbacQueries.BuildRevocationSubKey(subjectID)).Result()
			if err != nil {
				return false, instrument.FromExternal(fmt.Errorf("redis revocation subject lookup failed: %w", err))
			}
			if count > 0 {
				return true, nil
			}
		}
		if jti != "" {
			count, err := a.client.Exists(ctx, rbacQueries.BuildRevocationJTIKey(jti)).Result()
			if err != nil {
				return false, instrument.FromExternal(fmt.Errorf("redis revocation jti lookup failed: %w", err))
			}
			if count > 0 {
				return true, nil
			}
		}
		return false, nil
	})
}

func (a *RedisRevocationAdapter) RevokeSubject(ctx context.Context, subjectID string) error {
	return instrument.ClientSpan(ctx, "redis.revocation.revoke_subject", func(ctx context.Context) error {
		if a.client == nil {
			return instrument.NewError("rbac.redis_unconfigured", "redis client is not configured")
		}
		ttl := time.Duration(rbacQueries.DefaultTTLSeconds) * time.Second
		if err := a.client.Set(ctx, rbacQueries.BuildRevocationSubKey(subjectID), rbacQueries.RevokedSentinelValue, ttl).Err(); err != nil {
			return instrument.FromExternal(fmt.Errorf("redis revoke subject failed: %w", err))
		}
		recovery.Note(ctx, "invalidation_publish_skipped", instrument.FromExternal(a.client.Publish(ctx, constants.RBACInvalidationChannel, subjectID).Err()))
		return nil
	})
}

func (a *RedisRevocationAdapter) RevokeJTI(ctx context.Context, jti string) error {
	return instrument.ClientSpan(ctx, "redis.revocation.revoke_jti", func(ctx context.Context) error {
		if a.client == nil {
			return instrument.NewError("rbac.redis_unconfigured", "redis client is not configured")
		}
		ttl := time.Duration(rbacQueries.DefaultTTLSeconds) * time.Second
		if err := a.client.Set(ctx, rbacQueries.BuildRevocationJTIKey(jti), rbacQueries.RevokedSentinelValue, ttl).Err(); err != nil {
			return instrument.FromExternal(fmt.Errorf("redis revoke jti failed: %w", err))
		}
		return nil
	})
}

func (a *RedisRevocationAdapter) PublishInvalidation(ctx context.Context, subjectID string) error {
	return instrument.ClientSpan(ctx, "redis.revocation.publish_invalidation", func(ctx context.Context) error {
		if a.client == nil {
			return instrument.NewError("rbac.redis_unconfigured", "redis client is not configured")
		}
		if err := a.client.Publish(ctx, constants.RBACInvalidationChannel, subjectID).Err(); err != nil {
			return instrument.FromExternal(fmt.Errorf("redis publish invalidation failed: %w", err))
		}
		return nil
	})
}

func (a *RedisRevocationAdapter) PublishInvalidationWithAck(ctx context.Context, subjectID string, expectedNodes int, ackTimeout time.Duration) (int, error) {
	return instrument.ClientSpanResult(ctx, "redis.revocation.publish_invalidation_ack", func(ctx context.Context) (int, error) {
		if a.client == nil {
			return 0, instrument.NewError("rbac.redis_unconfigured", "redis client is not configured")
		}
		if ackTimeout <= 0 {
			ackTimeout = 500 * time.Millisecond
		}
		if expectedNodes <= 0 {
			expectedNodes = 1
		}
		ackSub := a.client.Subscribe(ctx, constants.RBACInvalidationAckChannel)
		defer ackSub.Close()
		if err := a.client.Publish(ctx, constants.RBACInvalidationChannel, subjectID).Err(); err != nil {
			return 0, instrument.FromExternal(fmt.Errorf("redis publish invalidation failed: %w", err))
		}
		return awaitInvalidationAcks(ctx, ackSub.Channel(), subjectID, expectedNodes, ackTimeout)
	})
}

func awaitInvalidationAcks(ctx context.Context, ch <-chan *redis.Message, subjectID string, expectedNodes int, ackTimeout time.Duration) (int, error) {
	timer := time.NewTimer(ackTimeout)
	defer timer.Stop()
	acks := 0
	for acks < expectedNodes {
		select {
		case <-ctx.Done():
			return acks, instrument.FromExternal(ctx.Err())
		case <-timer.C:
			return acks, nil
		case msg, ok := <-ch:
			if !ok {
				return acks, nil
			}
			if msg.Payload == subjectID {
				acks++
			}
		}
	}
	return acks, nil
}

func (a *RedisRevocationAdapter) TryAcquireLeaderLease(ctx context.Context, leaseKey string, ttl time.Duration) (bool, error) {
	if a.client == nil {
		return false, instrument.NewError("rbac.redis_unconfigured", "redis client is not configured")
	}
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	return instrument.ClientSpanResult(ctx, spanAcquireLeaderLease, func(ctx context.Context) (bool, error) {
		acquired, err := a.client.SetNX(ctx, "rbac:lease:"+leaseKey, "1", ttl).Result()
		return acquired, instrument.FromExternal(err)
	})
}

func (a *RedisRevocationAdapter) SubscribeInvalidation(ctx context.Context, onInvalidate func(subjectID string)) {
	if a.client == nil {
		return
	}
	pubsub := a.client.Subscribe(ctx, constants.RBACInvalidationChannel)
	instrument.Launch(ctx, func(launchCtx context.Context) {
		defer pubsub.Close()
		ch := pubsub.Channel()
		for {
			select {
			case <-launchCtx.Done():
				return
			case msg, ok := <-ch:
				if !ok {
					return
				}
				if msg.Payload != "" && onInvalidate != nil {
					a.processInvalidation(launchCtx, msg.Payload, onInvalidate)
				}
			}
		}
	})
}

func (a *RedisRevocationAdapter) processInvalidation(ctx context.Context, subjectID string, onInvalidate func(subjectID string)) {
	err := instrument.ConsumerSpan(ctx, spanProcessInvalidation, func(ctx context.Context) error {
		onInvalidate(subjectID)
		return instrument.ClientSpan(ctx, spanPublishInvalidationAck, func(ctx context.Context) error {
			return instrument.FromExternal(a.client.Publish(ctx, constants.RBACInvalidationAckChannel, subjectID).Err())
		})
	})
	recovery.Note(ctx, "invalidation_ack_lost", err)
}
