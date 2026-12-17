package cluster

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"internal-developer-platform/src/infra/clients/resilience"
)

func createHardenedClusterSpec(id string) GKEClusterSpec {
	return GKEClusterSpec{
		ClusterID:      id,
		ProjectID:      "gov-cloud-prod",
		Location:       "us-central1",
		ReleaseChannel: ReleaseChannelRegular,
		WorkloadPool:   "gov-cloud-prod" + WorkloadPoolSuffix,
		PrivateCluster: PrivateClusterConfig{
			EnablePrivateNodes:    true,
			EnablePrivateEndpoint: true,
			MasterIPv4CIDRBlock:   "172.16.0.0/28",
		},
		ShieldedNodes: ShieldedNodesConfig{
			Enabled:             true,
			SecureBoot:          true,
			IntegrityMonitoring: true,
		},
		DatabaseEncryption: DatabaseEncryptionConfig{
			State:   DatabaseEncryptionStateEncrypted,
			KeyName: "projects/gov-cloud-prod/locations/us-central1/keyRings/ring/cryptoKeys/key",
		},
		BinaryAuthorization: BinaryAuthorizationConfig{
			EvaluationMode: BinaryAuthModeEnforce,
		},
		BackupAgentEnabled:   true,
		CloudServiceMeshMode: MeshModeManaged,
		DataAccessLogsActive: true,
	}
}

const testGCPProject = "gcp-tenant-project"

type fakeGKE struct {
	mu       sync.Mutex
	clusters []gkeCluster
	polls    int
	failList bool
}

func (f *fakeGKE) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer test-token" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch {
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/clusters"):
		var req gkeCreateRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		req.Cluster.Status = gkeClusterRunning
		req.Cluster.Location = "us-central1"
		f.clusters = append(f.clusters, req.Cluster)
		_ = json.NewEncoder(w).Encode(gkeOperation{Name: "op-1", Status: "RUNNING"})
	case strings.Contains(r.URL.Path, "/operations/"):
		f.polls++
		_ = json.NewEncoder(w).Encode(gkeOperation{Name: "op-1", Status: gkeOperationDone})
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/clusters"):
		if f.failList {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(gkeListResponse{Clusters: f.clusters})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func newTestClient(t *testing.T, gke *fakeGKE) *GKEClusterClient {
	t.Helper()
	srv := httptest.NewServer(gke)
	t.Cleanup(srv.Close)
	return NewGKEClusterClient(GKEConfig{
		BaseURL: srv.URL, AllowedBaseURLs: []string{srv.URL}, Token: "test-token", ProjectID: testGCPProject,
		PollInterval: time.Millisecond, OperationTimeout: 5 * time.Second,
	}, resilience.DefaultResilienceConfig())
}

func TestHardenedClusterProvisionSuccess(t *testing.T) {
	gke := &fakeGKE{}
	client := newTestClient(t, gke)

	record, err := client.ProvisionCluster(context.Background(), createHardenedClusterSpec("cluster-prod-01"))
	if err != nil {
		t.Fatalf("unexpected error provisioning cluster: %v", err)
	}
	if record.Status != ClusterStatusReady || !record.Posture.Compliant || record.Posture.DriftCount != 0 {
		t.Fatalf("expected READY compliant record, got %s compliant=%v drift=%d", record.Status, record.Posture.Compliant, record.Posture.DriftCount)
	}
	if gke.polls == 0 {
		t.Fatalf("expected the operation to be polled until DONE")
	}
}

func TestNonCompliantClusterRejection(t *testing.T) {
	client := newTestClient(t, &fakeGKE{})

	spec := createHardenedClusterSpec("cluster-insecure-01")
	spec.PrivateCluster.EnablePrivateEndpoint = false
	spec.ShieldedNodes.SecureBoot = false
	spec.DatabaseEncryption.State = DatabaseEncryptionStateDecrypted
	spec.BinaryAuthorization.EvaluationMode = BinaryAuthModeDisabled

	record, err := client.ProvisionCluster(context.Background(), spec)
	if err != nil {
		t.Fatalf("unexpected error provisioning cluster: %v", err)
	}
	if record.Status != ClusterStatusNonCompliant || record.Posture.Compliant || record.Posture.DriftCount != 4 {
		t.Fatalf("expected NON_COMPLIANT with 4 drifts, got %s drift=%d", record.Status, record.Posture.DriftCount)
	}
}

func TestClusterPostureValidationQuery(t *testing.T) {
	client := newTestClient(t, &fakeGKE{})
	if _, err := client.ProvisionCluster(context.Background(), createHardenedClusterSpec("cluster-prod-02")); err != nil {
		t.Fatalf("provision failed: %v", err)
	}
	report, err := client.ValidatePosture(context.Background(), "cluster-prod-02")
	if err != nil {
		t.Fatalf("posture check failed: %v", err)
	}
	if len(report.Checks) != 9 {
		t.Fatalf("expected 9 baseline posture checks, got %d", len(report.Checks))
	}
}

func TestGetClusterNotFoundAndUpstreamFailure(t *testing.T) {
	gke := &fakeGKE{}
	client := newTestClient(t, gke)
	if _, err := client.GetCluster(context.Background(), "missing"); err == nil {
		t.Fatalf("expected not found for an unknown cluster")
	}
	gke.failList = true
	if _, err := client.GetCluster(context.Background(), "missing"); err == nil {
		t.Fatalf("expected an error when GKE answers 500")
	}
}

func TestProvisionRejectsMissingFields(t *testing.T) {
	client := newTestClient(t, &fakeGKE{})
	spec := createHardenedClusterSpec("cluster-bad")
	spec.Location = ""
	if _, err := client.ProvisionCluster(context.Background(), spec); err == nil {
		t.Fatalf("expected validation error")
	}
}

func TestClusterClientDeadlineBudget(t *testing.T) {
	resCfg := resilience.DefaultResilienceConfig()
	resCfg.MinDeadlineMargin = 50 * time.Millisecond
	resCfg.ConnectTimeout = 100 * time.Millisecond

	srv := httptest.NewServer(&fakeGKE{})
	t.Cleanup(srv.Close)
	client := NewGKEClusterClient(GKEConfig{BaseURL: srv.URL, AllowedBaseURLs: []string{srv.URL}, Token: "test-token", ProjectID: testGCPProject, PollInterval: time.Millisecond}, resCfg)
	expiredCtx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	if _, err := client.ProvisionCluster(expiredCtx, createHardenedClusterSpec("cluster-timeout-01")); err == nil {
		t.Fatalf("expected deadline exceeded error")
	}
}

func TestGKEClientRefusesBaseURLOutsideAllowlist(t *testing.T) {
	gke := &fakeGKE{}
	srv := httptest.NewServer(gke)
	t.Cleanup(srv.Close)
	client := NewGKEClusterClient(GKEConfig{
		BaseURL: srv.URL, AllowedBaseURLs: []string{"https://allowed.example"}, Token: "test-token", ProjectID: testGCPProject,
		PollInterval: time.Millisecond,
	}, resilience.DefaultResilienceConfig())
	_, err := client.GetCluster(context.Background(), "any")
	if err == nil {
		t.Fatal("a base url outside the allowlist must be refused")
	}
	if got, ok := ResolveAllowedBaseURL([]string{"https://Allowed.example/"}, "https://allowed.example"); !ok || got != "https://Allowed.example" {
		t.Fatalf("allowlist entry must be returned, got %q %v", got, ok)
	}
}
