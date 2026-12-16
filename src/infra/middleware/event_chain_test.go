package middleware

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestEventChain_SelfTestAndRejection(t *testing.T) {
	if err := VerifyEventChain(); err != nil {
		t.Fatal(err)
	}
	called := false
	env := EventEnvelope{SpecVersion: "1.0", Type: "x.audit.y.v2", TenantID: "t"}
	err := RunEventChain(context.Background(), env, time.Second, func(context.Context) error { called = true; return nil })
	if !errors.Is(err, ErrEventRejected) || called {
		t.Fatalf("unknown major version must be rejected before the handler, got %v", err)
	}
}
