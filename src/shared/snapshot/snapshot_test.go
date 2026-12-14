package snapshot

import (
	"context"
	"errors"
	"testing"
	"time"
)

type memory struct {
	raw []byte
	at  time.Time
}

func (m *memory) Load(context.Context, string, string) ([]byte, time.Time, error) {
	if m.raw == nil {
		return nil, time.Time{}, errors.New("none")
	}
	return m.raw, m.at, nil
}

func (m *memory) Save(_ context.Context, _, _ string, raw []byte) error {
	m.raw, m.at = raw, time.Now()
	return nil
}

func (m *memory) Expire(context.Context, string, string) error { m.at = time.Time{}; return nil }

func TestCached_ScansOnlyWhenMissingExpiredOrHard(t *testing.T) {
	store, scans, ctx := &memory{}, 0, context.Background()
	read := func(ctx context.Context) int {
		got, _, err := Cached(ctx, Policy{Store: store, MaxAge: time.Hour}, "t", "k", func(context.Context) (int, error) { scans++; return scans, nil })
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	first, saved := read(ctx), read(ctx)
	hard := read(WithHardRefresh(ctx))
	_ = store.Expire(ctx, "t", "k")
	if expired := read(ctx); first != 1 || saved != 1 || hard != 2 || expired != 3 {
		t.Fatalf("got %d %d %d %d", first, saved, hard, expired)
	}
}
