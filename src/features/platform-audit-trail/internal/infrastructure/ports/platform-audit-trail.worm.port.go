package ports

import (
	"context"
	"errors"

	"internal-developer-platform/src/features/platform-audit-trail/internal/domain/rules"
)

var (
	ErrWormConflict = errors.New("worm: anchor already published with a different root")
	ErrWormNotFound = errors.New("worm: anchor not found")
)

type AnchorKey struct {
	TenantID string
	ToSeq    uint64
}

type RootAnchor struct {
	Key       AnchorKey
	FromSeq   uint64
	LeafCount int
	Root      rules.Hash
}

type WormPublisher interface {
	Publish(ctx context.Context, anchor RootAnchor) error
	Get(ctx context.Context, key AnchorKey) (RootAnchor, error)
}
