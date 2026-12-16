// Package snapshot serves a saved copy of a slow external read until it ages out or the caller asks for a fresh scan.
package snapshot

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"
)

type Store interface {
	Load(ctx context.Context, tenantID, key string) ([]byte, time.Time, error)
	Save(ctx context.Context, tenantID, key string, payload []byte) error
	Expire(ctx context.Context, tenantID, key string) error
}

// Policy says where copies are kept and how long they stay current. The zero value reads live every time.
type Policy struct {
	Store  Store
	MaxAge time.Duration
}

type hardKey struct{}

func WithHardRefresh(ctx context.Context) context.Context {
	return context.WithValue(ctx, hardKey{}, true)
}

// FromRefresh applies the "refresh=hard" query value.
func FromRefresh(ctx context.Context, value string) context.Context {
	if value == "hard" {
		return WithHardRefresh(ctx)
	}
	return ctx
}

// A broken store never blocks the read: it falls through to the live source.
func Cached[T any](ctx context.Context, policy Policy, tenantID, key string, scan func(context.Context) (T, error)) (T, time.Time, error) {
	store := policy.Store
	hard, _ := ctx.Value(hardKey{}).(bool)
	if store != nil && !hard {
		var saved T
		raw, at, err := store.Load(ctx, tenantID, key)
		if err == nil && time.Since(at) < policy.MaxAge && json.Unmarshal(raw, &saved) == nil {
			return saved, at, nil
		}
	}
	fresh, err := scan(ctx)
	if err != nil || store == nil {
		return fresh, time.Now().UTC(), err
	}
	save(ctx, store, tenantID, key, fresh)
	return fresh, time.Now().UTC(), nil
}

func save(ctx context.Context, store Store, tenantID, key string, value any) {
	raw, err := json.Marshal(value)
	if err == nil {
		err = store.Save(ctx, tenantID, key, raw)
	}
	if err != nil {
		slog.WarnContext(ctx, "snapshot not saved", "key", key, "error", err)
	}
}
