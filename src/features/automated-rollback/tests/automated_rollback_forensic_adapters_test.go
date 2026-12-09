/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK FORENSIC ADAPTER & PORT-CONFORMANCE TESTS (V.3 role 13, I-03, OB-91)

1. Purpose:
   - Verifies the S3-compatible and GCS stores against one shared ForensicStorePort conformance table, and the
     Kubernetes, Tempo/pprof and Prometheus peer adapters against local fakes and httptest servers.
2. Invariants:
   - Zero inline comments inside function bodies.
*/

package tests

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	kubefake "k8s.io/client-go/kubernetes/fake"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/ports"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/queries"
)

const (
	storeTestKey    = "tenants/t-1/rollbacks/rbevt_0123456789abcdef01234567/logs.txt"
	storeTestBucket = "forensics"
	storeTestAccess = "AKTEST"
	storeTestSecret = "secret-test"
	storeTestRegion = "test-region-1"
)

func hmacHex(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(data))
	return mac.Sum(nil)
}

func verifyS3Signature(t *testing.T, r *http.Request, body []byte) {
	t.Helper()
	sum := sha256.Sum256(body)
	payloadHash := hex.EncodeToString(sum[:])
	if r.Header.Get("x-amz-content-sha256") != payloadHash {
		t.Fatalf("payload hash header does not match the body")
	}
	amzDate := r.Header.Get("x-amz-date")
	day := amzDate[:8]
	canonical := strings.Join([]string{r.Method, r.URL.EscapedPath(), "", "host:" + r.Host, "x-amz-content-sha256:" + payloadHash, "x-amz-date:" + amzDate, "", "host;x-amz-content-sha256;x-amz-date", payloadHash}, "\n")
	scope := day + "/" + storeTestRegion + "/s3/aws4_request"
	digest := sha256.Sum256([]byte(canonical))
	toSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + hex.EncodeToString(digest[:])
	key := hmacHex([]byte("AWS4"+storeTestSecret), day)
	for _, part := range []string{storeTestRegion, "s3", "aws4_request"} {
		key = hmacHex(key, part)
	}
	want := "AWS4-HMAC-SHA256 Credential=" + storeTestAccess + "/" + scope + ", SignedHeaders=host;x-amz-content-sha256;x-amz-date, Signature=" + hex.EncodeToString(hmacHex(key, toSign))
	if r.Header.Get("Authorization") != want {
		t.Fatalf("signature mismatch:\n got %s\nwant %s", r.Header.Get("Authorization"), want)
	}
}

type storeCase struct {
	name    string
	build   func(endpoint string) ports.ForensicStorePort
	handler func(t *testing.T, status int) http.HandlerFunc
	wantRef string
}

func storeSettings(endpoint string) adapters.ForensicStoreSettings {
	return adapters.ForensicStoreSettings{
		Endpoint: endpoint, Bucket: storeTestBucket, Region: storeTestRegion, AccessKey: storeTestAccess,
		SecretKey: storeTestSecret, Token: "gcs-token", Timeout: 2 * time.Second,
	}
}

func storeCases() []storeCase {
	return []storeCase{
		{
			name:    "s3",
			build:   func(e string) ports.ForensicStorePort { return adapters.NewS3ForensicStoreAdapter(storeSettings(e)) },
			wantRef: "s3://" + storeTestBucket + "/" + storeTestKey,
			handler: func(t *testing.T, status int) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					body, _ := io.ReadAll(r.Body)
					if r.Method != http.MethodPut || r.URL.Path != "/"+storeTestBucket+"/"+storeTestKey {
						t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					}
					verifyS3Signature(t, r, body)
					w.WriteHeader(status)
				}
			},
		},
		{
			name:    "gcs",
			build:   func(e string) ports.ForensicStorePort { return adapters.NewGCSForensicStoreAdapter(storeSettings(e)) },
			wantRef: "gs://" + storeTestBucket + "/" + storeTestKey,
			handler: func(t *testing.T, status int) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					q := r.URL.Query()
					if r.Method != http.MethodPost || r.URL.Path != "/upload/storage/v1/b/"+storeTestBucket+"/o" || q.Get("uploadType") != "media" || q.Get("name") != storeTestKey {
						t.Errorf("unexpected request %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery)
					}
					if r.Header.Get("Authorization") != "Bearer gcs-token" {
						t.Errorf("missing bearer token")
					}
					w.WriteHeader(status)
				}
			},
		},
	}
}

func TestForensicStorePortConformance_S3AndGCS(t *testing.T) {
	for _, tc := range storeCases() {
		t.Run(tc.name, func(t *testing.T) {
			ok := httptest.NewServer(tc.handler(t, http.StatusOK))
			defer ok.Close()
			ref, err := tc.build(ok.URL).PutObject(context.Background(), "t-1", storeTestKey, []byte("evidence"))
			if err != nil || ref != tc.wantRef {
				t.Fatalf("ref=%q err=%v want %q", ref, err, tc.wantRef)
			}
			bad := httptest.NewServer(tc.handler(t, http.StatusForbidden))
			defer bad.Close()
			if ref, err := tc.build(bad.URL).PutObject(context.Background(), "t-1", storeTestKey, []byte("evidence")); err == nil || ref != "" {
				t.Fatalf("a non-2xx response must be an error with no ref: ref=%q err=%v", ref, err)
			}
		})
	}
}

func rolloutWithHashes(current, stable string) *unstructured.Unstructured {
	spec := map[string]any{"selector": map[string]any{"matchLabels": map[string]any{"app": "web"}}}
	return rolloutObject(spec, map[string]any{"currentPodHash": current, "stableRS": stable})
}

func canaryPod(name, hash, ip string) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "ns", Labels: map[string]string{"rollouts-pod-template-hash": hash}},
		Status:     corev1.PodStatus{PodIP: ip},
	}
}

func newForensicPods(current, stable string, pods ...runtime.Object) *adapters.K8sForensicPodAdapter {
	scheme := runtime.NewScheme()
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, map[schema.GroupVersionResource]string{{Group: "argoproj.io", Version: "v1alpha1", Resource: "rollouts"}: "RolloutList"}, rolloutWithHashes(current, stable))
	return adapters.NewK8sForensicPodAdapter(dyn, kubefake.NewSimpleClientset(pods...), "ns", 100, time.Second)
}

func TestK8sForensicPodAdapter_ListsOnlyCanaryPodsAndDeletesOne(t *testing.T) {
	ctx := context.Background()
	a := newForensicPods("canary", "stable", canaryPod("p-canary-b", "canary", "10.0.0.2"), canaryPod("p-canary-a", "canary", "10.0.0.1"), canaryPod("p-stable", "stable", "10.0.0.9"))
	pods, err := a.ListCanaryPods(ctx, "t-1", "svc", "r1")
	if err != nil || len(pods) != 2 || pods[0].Name != "p-canary-a" || pods[1].IP != "10.0.0.2" {
		t.Fatalf("expected the two canary pods in name order, never stable: %+v err=%v", pods, err)
	}
	if logs, lErr := a.CollectPodLogs(ctx, "p-canary-a"); lErr != nil || len(logs) == 0 {
		t.Fatalf("logs: %q err=%v", logs, lErr)
	}
	if dErr := a.DeleteCanaryPod(ctx, "p-canary-a"); dErr != nil {
		t.Fatalf("delete: %v", dErr)
	}
	if left, _ := a.ListCanaryPods(ctx, "t-1", "svc", "r1"); len(left) != 1 {
		t.Fatalf("deleted pod must be gone: %+v", left)
	}
}

func TestK8sForensicPodAdapter_RefusesStablePodsAndBadNames(t *testing.T) {
	ctx := context.Background()
	same := newForensicPods("same", "same", canaryPod("p", "same", "10.0.0.1"))
	if pods, err := same.ListCanaryPods(ctx, "t-1", "svc", "r1"); err == nil || len(pods) != 0 {
		t.Fatalf("a rollout whose canary equals stable has no canary pods: %+v err=%v", pods, err)
	}
	a := newForensicPods("canary", "stable")
	for _, bad := range []string{"", "Bad_Name", "../x", "a b"} {
		if err := a.DeleteCanaryPod(ctx, bad); err == nil {
			t.Fatalf("pod name %q must be rejected before reaching Kubernetes", bad)
		}
	}
}

func TestHTTPForensicTelemetryAdapter_TracesAndProfiles(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.RequestURI())
		_, _ = w.Write([]byte("payload"))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	a := adapters.NewHTTPForensicTelemetryAdapter(adapters.ForensicTelemetrySettings{
		TempoURL: srv.URL, PprofPort: port, ProfileSeconds: 7, Lookback: time.Minute, Timeout: 2 * time.Second,
	})
	ctx := context.Background()
	if body, err := a.CollectTraces(ctx, "svc"); err != nil || string(body) != "payload" {
		t.Fatalf("traces: %q err=%v", body, err)
	}
	if _, err := a.CollectProfile(ctx, "127.0.0.1", contracts.ForensicArtifactProfiles); err != nil {
		t.Fatalf("cpu profile: %v", err)
	}
	if _, err := a.CollectProfile(ctx, "127.0.0.1", contracts.ForensicArtifactHeapDump); err != nil {
		t.Fatalf("heap: %v", err)
	}
	if !strings.Contains(paths[0], "/api/search?") || !strings.Contains(paths[0], "service.name%3Dsvc") ||
		paths[1] != "/debug/pprof/profile?seconds=7" || paths[2] != "/debug/pprof/heap" {
		t.Fatalf("unexpected requests: %v", paths)
	}
	if _, err := a.CollectProfile(ctx, "not-an-ip", contracts.ForensicArtifactProfiles); err == nil {
		t.Fatal("a non-IP pprof target must be refused")
	}
}

func promVector(rows ...[2]string) string {
	var b strings.Builder
	b.WriteString(`{"status":"success","data":{"result":[`)
	for i, row := range rows {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`{"metric":{"service":"` + row[0] + `"},"value":[1,"` + row[1] + `"]}`)
	}
	b.WriteString(`]}}`)
	return b.String()
}

func TestPrometheusPeerAdapter_ParsesPeersAndFailsClosed(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query().Get("query")
		_, _ = w.Write([]byte(promVector([2]string{"svc", "0.9"}, [2]string{"peer-a", "0.2"}, [2]string{"peer-b", "0.01"})))
	}))
	defer srv.Close()
	ctx := context.Background()
	template := `rate(errors{tenant="{tenant}",dependency="{dependency}",service!="{service}"}[5m])`
	a := adapters.NewHTTPPrometheusSignalsAdapter(srv.URL, 2*time.Second).WithPeerQuery(template)
	samples, err := a.PeerErrorSamples(ctx, "t-1", "payments-db", "svc")
	if err != nil || len(samples) != 2 || samples[0].Service != "peer-a" || samples[0].ErrorRatio != 0.2 {
		t.Fatalf("the excluded service must be dropped: %+v err=%v", samples, err)
	}
	if gotQuery != `rate(errors{tenant="t-1",dependency="payments-db",service!="svc"}[5m])` {
		t.Fatalf("template placeholders were not substituted: %s", gotQuery)
	}
	if _, nErr := adapters.NewHTTPPrometheusSignalsAdapter(srv.URL, time.Second).PeerErrorSamples(ctx, "t-1", "d", "svc"); nErr == nil {
		t.Fatal("no configured template must fail closed")
	}
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(promVector())) }))
	defer empty.Close()
	if _, eErr := adapters.NewHTTPPrometheusSignalsAdapter(empty.URL, time.Second).WithPeerQuery(template).PeerErrorSamples(ctx, "t-1", "d", "svc"); eErr == nil {
		t.Fatal("an empty result is an error, never 'no peer degraded'")
	}
}

func TestK8sForensicPodAdapter_IsolatesPodReleasesRoutingAndDeniesAllTraffic(t *testing.T) {
	ctx := context.Background()
	pod := canaryPod("p-canary-a", "canary", "10.0.0.1")
	pod.Labels["app"] = "web"
	pod.Labels["tier"] = "backend"
	scheme := runtime.NewScheme()
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, map[schema.GroupVersionResource]string{{Group: "argoproj.io", Version: "v1alpha1", Resource: "rollouts"}: "RolloutList"}, rolloutWithHashes("canary", "stable"))
	kube := kubefake.NewClientset(pod)
	a := adapters.NewK8sForensicPodAdapter(dyn, kube, "ns", 100, time.Second)

	before := time.Now()
	if err := a.IsolateCanaryPod(ctx, "t-1", "r1", "p-canary-a", 24*time.Hour); err != nil {
		t.Fatalf("isolate: %v", err)
	}
	got, _ := kube.CoreV1().Pods("ns").Get(ctx, "p-canary-a", metav1.GetOptions{})
	for _, routing := range []string{"app", "rollouts-pod-template-hash"} {
		if got.Labels[routing] != contracts.QuarantinedRoutingLabelValue {
			t.Fatalf("routing label %q must be overridden so Services and the ReplicaSet no longer match the pod: %v", routing, got.Labels)
		}
	}
	if got.Labels[contracts.ManagedByLabelKey] != contracts.QuarantineFieldManager || got.Labels[contracts.TenantLabelKey] != "t-1" || got.Labels[contracts.OwnerFeatureLabelKey] != contracts.OwnerFeatureLabelValue {
		t.Fatalf("ownership labels are required on managed objects: %v", got.Labels)
	}
	if got.Labels["tier"] != "backend" || got.Labels[contracts.QuarantineLabelKey] != "r1" {
		t.Fatalf("unrelated labels stay and the quarantine label is set: %v", got.Labels)
	}
	expires, perr := time.Parse(time.RFC3339, got.Annotations[contracts.QuarantineExpiryAnnotation])
	if perr != nil || expires.Before(before.Add(23*time.Hour)) {
		t.Fatalf("expiry annotation must be about now+ttl: %q err=%v", got.Annotations[contracts.QuarantineExpiryAnnotation], perr)
	}
	np, nErr := kube.NetworkingV1().NetworkPolicies("ns").Get(ctx, queries.BuildQuarantinePolicyName("p-canary-a"), metav1.GetOptions{})
	if nErr != nil || np.Spec.PodSelector.MatchLabels[contracts.QuarantineLabelKey] != "r1" || len(np.Spec.Ingress) != 0 || len(np.Spec.Egress) != 0 {
		t.Fatalf("deny-all policy for the quarantine label expected: %+v err=%v", np, nErr)
	}
	if len(np.OwnerReferences) != 1 || np.OwnerReferences[0].Name != "p-canary-a" || np.Labels[contracts.ManagedByLabelKey] != contracts.QuarantineFieldManager {
		t.Fatalf("policy must be owned by the pod so garbage collection follows ownership: %+v", np.ObjectMeta)
	}
	if len(np.Spec.PolicyTypes) != 2 || np.Spec.PolicyTypes[0] != networkingv1.PolicyTypeIngress || np.Spec.PolicyTypes[1] != networkingv1.PolicyTypeEgress {
		t.Fatalf("policy must cover both ingress and egress: %v", np.Spec.PolicyTypes)
	}
	if left, _ := a.ListCanaryPods(ctx, "t-1", "svc", "r1"); len(left) != 0 {
		t.Fatalf("isolated pod must no longer count as a canary pod: %+v", left)
	}
	if err := a.IsolateCanaryPod(ctx, "t-1", "r1", "p-canary-a", 24*time.Hour); err != nil {
		t.Fatalf("isolating twice must be idempotent: %v", err)
	}
}

func TestK8sForensicPodAdapter_IsolateRefusesBadInputAndCreatesNothing(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	noSelector := rolloutObject(map[string]any{}, map[string]any{"currentPodHash": "canary", "stableRS": "stable"})
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, map[schema.GroupVersionResource]string{{Group: "argoproj.io", Version: "v1alpha1", Resource: "rollouts"}: "RolloutList"}, noSelector)
	kube := kubefake.NewClientset(canaryPod("p-canary-a", "canary", "10.0.0.1"))
	a := adapters.NewK8sForensicPodAdapter(dyn, kube, "ns", 100, time.Second)
	if err := a.IsolateCanaryPod(ctx, "t-1", "r1", "Bad_Name", time.Hour); err == nil {
		t.Fatal("invalid pod name must be rejected")
	}
	if err := a.IsolateCanaryPod(ctx, "t-1", "r1", "p-canary-a", 0); err == nil {
		t.Fatal("a zero ttl would never expire the quarantine and must be rejected")
	}
	if err := a.IsolateCanaryPod(ctx, "t-1", "r1", "p-canary-a", time.Hour); err == nil {
		t.Fatal("a rollout with no selector labels cannot be released from routing")
	}
	if list, _ := kube.NetworkingV1().NetworkPolicies("ns").List(ctx, metav1.ListOptions{}); len(list.Items) != 0 {
		t.Fatalf("no policy may be created when isolation is refused: %+v", list.Items)
	}
}
