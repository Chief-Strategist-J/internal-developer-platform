package adapters

import (
	"context"
	"sync"

	"internal-developer-platform/src/features/platform-audit-trail/internal/infrastructure/ports"
)

type MemoryWormPublisher struct {
	mu      sync.Mutex
	anchors map[ports.AnchorKey]ports.RootAnchor
}

func NewMemoryWormPublisher() *MemoryWormPublisher {
	return &MemoryWormPublisher{anchors: map[ports.AnchorKey]ports.RootAnchor{}}
}

func (w *MemoryWormPublisher) Publish(ctx context.Context, anchor ports.RootAnchor) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	existing, ok := w.anchors[anchor.Key]
	if !ok {
		w.anchors[anchor.Key] = anchor
		return nil
	}
	if existing != anchor {
		return ports.ErrWormConflict
	}
	return nil
}

func (w *MemoryWormPublisher) Get(ctx context.Context, key ports.AnchorKey) (ports.RootAnchor, error) {
	if err := ctx.Err(); err != nil {
		return ports.RootAnchor{}, err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	anchor, ok := w.anchors[key]
	if !ok {
		return ports.RootAnchor{}, ports.ErrWormNotFound
	}
	return anchor, nil
}

var _ ports.WormPublisher = (*MemoryWormPublisher)(nil)
