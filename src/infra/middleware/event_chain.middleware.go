/*
ALGORITHM & ARCHITECTURE BLUEPRINT: M-02 EVENT INGRESS CHAIN (H-60, H-63)

 1. Role:
    - Runs a broker message through Recover -> Trace -> Deadline -> Schema -> Tenant, then the handler.
    - Step 6 (inbox deduplication) runs inside the handler's transaction.
 2. Invariants:
    - A rejected event never reaches the handler; a panic becomes an error.
    - VerifyEventChain proves these guards at startup.
    - Zero inline comments below this header.
*/
package middleware

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	eventSpecVersion = "1.0"
	eventMajorSuffix = ".v1"
	eventSpanName    = "middleware.event_chain"
)

var ErrEventRejected = errors.New("event rejected by the ingress chain")

type EventEnvelope struct {
	Traceparent string
	SpecVersion string
	Type        string
	TenantID    string
}

func checkEnvelope(env EventEnvelope) error {
	if env.SpecVersion != eventSpecVersion || !strings.HasSuffix(env.Type, eventMajorSuffix) {
		return fmt.Errorf("%w: unsupported schema version of %q", ErrEventRejected, env.Type)
	}
	if strings.TrimSpace(env.TenantID) == "" {
		return fmt.Errorf("%w: missing tenant", ErrEventRejected)
	}
	return nil
}

func RunEventChain(ctx context.Context, env EventEnvelope, deadline time.Duration, next func(context.Context) error) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("event handler panic: %v", recovered)
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, deadline)
	defer cancel()
	origin := map[string]string{"traceparent": env.Traceparent}
	return instrument.LinkedRootSpan(ctx, eventSpanName, origin, func(ctx context.Context) error {
		if rejected := checkEnvelope(env); rejected != nil {
			return rejected
		}
		return next(ctx)
	})
}

func VerifyEventChain() error {
	valid := EventEnvelope{SpecVersion: eventSpecVersion, Type: "probe.audit.ran" + eventMajorSuffix, TenantID: "probe"}
	unknown, anonymous := valid, valid
	unknown.Type, anonymous.TenantID = "probe.audit.ran.v2", ""
	reached := func(context.Context) error { return nil }
	for _, env := range []EventEnvelope{unknown, anonymous} {
		if !errors.Is(RunEventChain(context.Background(), env, time.Second, reached), ErrEventRejected) {
			return fmt.Errorf("m-02 chain let %q through", env.Type)
		}
	}
	if RunEventChain(context.Background(), valid, time.Second, func(context.Context) error { panic("probe") }) == nil {
		return fmt.Errorf("m-02 chain did not recover a panic")
	}
	return RunEventChain(context.Background(), valid, time.Second, reached)
}
