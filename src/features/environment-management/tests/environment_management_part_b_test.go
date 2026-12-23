/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PART B INTEGRATION & PRODUCTION BEHAVIOR TESTS

 1. Purpose:
    - Verifies WIF/STS -> per-function SA impersonation & split Git token, DRY_RUN_SOAK workflow,
    full HCL-JSON backend "gcs" + google_* resources, Cloud Build plan_hash enforcement,
    atomic IPAM CIDR allocation + DataClasses residency + regional KMS/GKE provisioning,
    GCS state detection + POST :re-audit quarantine resume, and DNS -> IAP preview teardown order.
 2. Invariants:
    - Zero inline comments below this header; real httptest.Server wires for every HTTP path.
*/
package tests

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"

	"encoding/pem"

	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/environment-management/internal/contracts"

	"internal-developer-platform/src/features/environment-management/internal/service"
)

type stepClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *stepClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *stepClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func seedClassAndTypes(t *testing.T, svc *service.EnvironmentRegistryService, classID string, regions []string) {
	sfx := testSuffix(t)
	t.Helper()
	ctx := platformCtx()
	ttl := int64(3600)
	_, err := svc.UpsertEnvClass(ctx, contracts.EnvironmentClass{
		ID: classID, Name: classID, FolderID: "folders/1", AllowedRegions: regions,
		PerimeterID: "perim-1", TFStateBucket: "tfstate-" + classID,
		SharedVPCHostByRegion: map[string]string{regions[0]: "host-net-proj"},
		TTLMaxSeconds:         &ttl, GuardrailBundleVersion: "v1",
	})
	require.NoError(t, err)
	_, err = svc.UpsertEnvType(ctx, contracts.EnvironmentType{ID: "typ-dev" + sfx, Name: "dev" + sfx, ClassRef: classID})
	require.NoError(t, err)
	_, err = svc.UpsertEnvType(ctx, contracts.EnvironmentType{ID: "typ-prod" + sfx, Name: "prod" + sfx, ClassRef: classID, PromotionFrom: []string{"dev" + sfx}})
	require.NoError(t, err)
}

func generateTestRSAPEM(t *testing.T) (string, *rsa.PublicKey) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	block := &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)}
	return string(pem.EncodeToMemory(block)), &priv.PublicKey
}
