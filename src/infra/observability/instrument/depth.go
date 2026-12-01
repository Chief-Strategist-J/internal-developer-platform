/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OB v4.0 DEBUG DEPTH CONTROL (OB-01, OB-02, OB-04, OB-05)

 1. Role:
    - Controls telemetry detail at runtime via in-memory Depth (D0..D3), defaulting to D3.
    - Most specific setting wins: request context override > global configured depth > D3 default.
 2. Invariants:
    - Zero I/O on the request path (atomic load + context lookup).
    - Zero inline comments below this header.
*/
package instrument

import (
	"context"
	"sync/atomic"
)

type Depth int32

const (
	D0 Depth = 0
	D1 Depth = 1
	D2 Depth = 2
	D3 Depth = 3
)

func (d Depth) String() string {
	switch d {
	case D0:
		return "D0"
	case D1:
		return "D1"
	case D2:
		return "D2"
	default:
		return "D3"
	}
}

type depthContextKey struct{}

var globalDepth atomic.Int32

func init() {
	globalDepth.Store(int32(D3))
}

func SetGlobalDepth(d Depth) {
	if d < D0 || d > D3 {
		return
	}
	globalDepth.Store(int32(d))
}

func WithDepth(ctx context.Context, d Depth) context.Context {
	if d < D0 || d > D3 {
		return ctx
	}
	return context.WithValue(ctx, depthContextKey{}, d)
}

func ActiveDepth(ctx context.Context) Depth {
	if ctx != nil {
		if d, ok := ctx.Value(depthContextKey{}).(Depth); ok {
			return d
		}
	}
	return Depth(globalDepth.Load())
}
