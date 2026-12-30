package tests

import (
	"context"
	"strings"
	"testing"
	"time"

	"internal-developer-platform/src/features/identity-integration/internal/infrastructure/adapters"
)

func TestIssuerCallsRefusePrivateAddresses(t *testing.T) {
	adapter := adapters.NewHTTPIdentityClientsAdapter("", "", "", time.Second)
	_, err := adapter.FetchJWKS(context.Background(), "http://127.0.0.1:1/jwks")
	if err == nil || strings.Contains(err.Error(), "connection refused") {
		t.Fatalf("want the address refused before connecting, got %v", err)
	}
}
