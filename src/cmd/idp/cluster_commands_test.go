/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDP CLI CLUSTER-MANAGEMENT COMMAND TESTS

 1. Role:
    - Verifies the command table, contract-exact query/header/body handling, problem output with trace ids,
    secret redaction, and one end-to-end round trip against an httptest API.
*/
package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

const testClusterCommandCount = 94

func mustSpec(t *testing.T, resource, action string) clusterCommand {
	t.Helper()
	spec, ok := findClusterCommand(resource, action)
	if !ok {
		t.Fatalf("missing command %s %s", resource, action)
	}
	return spec
}

func TestClusterCommandTableIsComplete(t *testing.T) {
	if len(clusterCommands) != testClusterCommandCount {
		t.Fatalf("got %d commands, want %d", len(clusterCommands), testClusterCommandCount)
	}
	seen := map[string]bool{}
	for _, c := range clusterCommands {
		key := c.Resource + " " + c.Action
		if seen[key] {
			t.Fatalf("duplicate command %s", key)
		}
		seen[key] = true
		if !strings.HasPrefix(c.Path, "/api/v1/") {
			t.Fatalf("%s: unexpected path %s", key, c.Path)
		}
		if _, text := resourceHelp(c.Resource); !text {
			t.Fatalf("%s: no help", key)
		}
	}
}

func TestPodLogsQueryMatchesContract(t *testing.T) {
	req, err := buildClusterRequest(mustSpec(t, resPod, actLogs), []string{
		"c1", "ns1", "pod-0", "--container", "app", "--tail-lines", "50", "--since-seconds", "60", "--timestamps", "--previous",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "/api/v1/clusters/c1/pods/ns1/pod-0/logs?container=app&previous=true&sinceSeconds=60&tailLines=50&timestamps=true"
	if req.Target != want {
		t.Fatalf("target = %s, want %s", req.Target, want)
	}
	if req.IdempotencyKey != "" || req.Body != nil {
		t.Fatalf("GET must carry no Idempotency-Key or body: %+v", req)
	}
}

func TestClusterUpdateRequiresIfMatch(t *testing.T) {
	spec := mustSpec(t, resCluster, actUpdate)
	if _, err := buildClusterRequest(spec, []string{"c1", "--display-name", "x"}); err == nil {
		t.Fatal("expected error without --if-match")
	}
	req, err := buildClusterRequest(spec, []string{"c1", "--if-match", `"v1"`, "--display-name", "x", "--labels", "a=b"})
	if err != nil {
		t.Fatal(err)
	}
	if req.IfMatch != `"v1"` || req.IdempotencyKey == "" || req.Spec.Method != http.MethodPatch {
		t.Fatalf("unexpected request %+v", req)
	}
	if string(req.Body) != `{"displayName":"x","labels":{"a":"b"}}` {
		t.Fatalf("body = %s", req.Body)
	}
	if _, err := buildClusterRequest(spec, []string{"c1", "--if-match", "v"}); err == nil {
		t.Fatal("expected nothing-to-update error")
	}
}

func TestBodyValidation(t *testing.T) {
	scale := mustSpec(t, resWorkload, actScale)
	if _, err := buildClusterRequest(scale, []string{"c1", "Deployment", "ns", "api", "--replicas", "1001"}); err == nil {
		t.Fatal("expected range error for replicas")
	}
	if _, err := buildClusterRequest(scale, []string{"c1", "Deployment", "ns", "api"}); err == nil {
		t.Fatal("expected missing replicas error")
	}
	req, err := buildClusterRequest(scale, []string{"c1", "Deployment", "ns", "api", "--replicas", "0"})
	if err != nil || string(req.Body) != `{"replicas":0}` {
		t.Fatalf("replicas 0 must be sent: %v %s", err, req.Body)
	}
	svc := mustSpec(t, resService, actCreate)
	if _, err := buildClusterRequest(svc, []string{"c1", "--namespace", "ns", "--name", "s"}); err == nil {
		t.Fatal("expected missing ports error")
	}
	req, err = buildClusterRequest(svc, []string{"c1", "--dry-run", "--body", `{"namespace":"ns","name":"s","ports":[{"port":80}]}`})
	if err != nil || !strings.HasSuffix(req.Target, "?dryRun=true") {
		t.Fatalf("dry run target: %v %s", err, req.Target)
	}
	list := mustSpec(t, resCluster, actList)
	if _, err := buildClusterRequest(list, []string{"--limit", "500"}); err == nil {
		t.Fatal("expected limit range error")
	}
}

func TestPositionalAndFlagErrors(t *testing.T) {
	spec := mustSpec(t, resNode, actGet)
	if _, err := buildClusterRequest(spec, []string{"c1"}); err == nil {
		t.Fatal("expected usage error for missing node name")
	}
	if _, err := buildClusterRequest(spec, []string{"--json", "c1", "n1"}); err == nil {
		t.Fatal("expected usage error when flags precede positionals")
	}
	if _, err := buildClusterRequest(spec, []string{"c1", "n1", "extra"}); err == nil {
		t.Fatal("expected unexpected-argument error")
	}
	if _, err := buildClusterRequest(spec, []string{"c1", "n1", "--if-match", "x"}); err == nil {
		t.Fatal("GET must not accept --if-match")
	}
}

func TestSecretOutputIsRedacted(t *testing.T) {
	spec := mustSpec(t, resSecret, actGet)
	raw := []byte(`{"success":true,"statusCode":200,"data":{"name":"s","data":{"password":"cGFzcw=="},"stringData":{"k":"plain"}},"meta":{"requestId":"r"}}`)
	for _, asJSON := range []bool{false, true} {
		out := string(renderClusterBody(spec, raw, asJSON))
		if strings.Contains(out, "cGFzcw==") || strings.Contains(out, "plain") || !strings.Contains(out, redactedValue) {
			t.Fatalf("secret value leaked (json=%v): %s", asJSON, out)
		}
	}
}

func TestProblemErrorCarriesTraceAndRequestID(t *testing.T) {
	body := `{"type":"x","title":"Conflict","status":409,"detail":"stale\u0007","code":"CONFLICT","retryable":false,"traceId":"t-1","requestId":"r-1","errors":[{"field":"name","detail":"bad"}]}`
	err := clusterProblemError(clusterResponse{Status: 409, Body: []byte(body), Header: http.Header{}})
	for _, want := range []string{"409", "CONFLICT", "Conflict", "trace-id=t-1", "request-id=r-1", "name: bad"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("error %v missing %q", err, want)
		}
	}
	plain := clusterProblemError(clusterResponse{Status: 502, Body: []byte("bad gateway"), Header: http.Header{"X-Request-Id": {"hdr-1"}}})
	if !strings.Contains(plain.Error(), "request-id=hdr-1") {
		t.Fatalf("header id missing: %v", plain)
	}
}

func TestRunResourceCommandRoundTrip(t *testing.T) {
	var mu sync.Mutex
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz":
			w.WriteHeader(http.StatusOK)
		case "/api/v1/auth/token":
			_, _ = w.Write([]byte(`{"data":{"accessToken":"tok"}}`))
		default:
			mu.Lock()
			got = r
			mu.Unlock()
			if strings.HasSuffix(r.URL.Path, "/missing") {
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"title":"Not found","code":"NOT_FOUND","status":404,"retryable":false,"traceId":"t-9"}`))
				return
			}
			_, _ = w.Write([]byte(`{"success":true,"statusCode":200,"data":{"ok":true},"meta":{"requestId":"r"}}`))
		}
	}))
	defer srv.Close()
	t.Setenv("IDP_API_URL", srv.URL)

	if err := runResourceCommand(context.Background(), resNode, []string{actCordon, "c1", "n1", "--tenant", "t1", "--idempotency-key", "k1"}); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if got.Method != http.MethodPost || got.URL.Path != "/api/v1/clusters/c1/nodes/n1/cordon" {
		t.Fatalf("unexpected request %s %s", got.Method, got.URL.Path)
	}
	if got.Header.Get("Idempotency-Key") != "k1" || got.Header.Get("X-Tenant-Id") != "t1" || got.Header.Get("Authorization") != "Bearer tok" {
		t.Fatalf("unexpected headers %v", got.Header)
	}
	err := runResourceCommand(context.Background(), resNode, []string{actGet, "c1", "missing"})
	if err == nil || !strings.Contains(err.Error(), "NOT_FOUND") || !strings.Contains(err.Error(), "trace-id=t-9") {
		t.Fatalf("expected problem error with trace id, got %v", err)
	}
	if err := runResourceCommand(context.Background(), resNode, []string{"bogus"}); err == nil {
		t.Fatal("expected unknown action error")
	}
}

func TestLegacyAndSelfServiceCommands(t *testing.T) {
	req, err := buildClusterRequest(mustSpec(t, resLocalCluster, actFootprint), []string{"--run-id", "r1", "--service", "s", "--namespace", "ns"})
	if err != nil || req.Target != "/api/v1/cluster/apps/footprint?namespace=ns&runId=r1&service=s" {
		t.Fatalf("footprint: %v %s", err, req.Target)
	}
	req, err = buildClusterRequest(mustSpec(t, resCloudResource, actDelete), []string{"cr1"})
	if err != nil || req.Target != "/api/v1/cloud-resources/cr1" || req.IdempotencyKey != "" {
		t.Fatalf("cloud-resource delete: %v %+v", err, req)
	}
	req, err = buildClusterRequest(mustSpec(t, resCloudResource, actReconcile), []string{})
	if err != nil || req.IdempotencyKey == "" || req.Body != nil {
		t.Fatalf("reconcile: %v %+v", err, req)
	}
	create := mustSpec(t, resProvision, actCreate)
	if _, err := buildClusterRequest(create, []string{"--id", "w"}); err == nil {
		t.Fatal("expected missing required fields")
	}
	if _, err := buildClusterRequest(create, []string{"--body", `{"id":"w","tenantId":"t","serviceId":"s","namespace":"n","workloadName":"w","image":"i","cpuRequest":"1","cpuLimit":"1","memoryRequest":"1","memoryLimit":"1","replicas":0,"idempotencyKey":"k"}`}); err != nil {
		t.Fatalf("body-supplied replicas are checked server-side: %v", err)
	}
	if _, err := buildClusterRequest(create, []string{"--body", `{"id":"w","tenantId":"t","serviceId":"s","namespace":"n","workloadName":"w","image":"i","cpuRequest":"1","cpuLimit":"1","memoryRequest":"1","memoryLimit":"1","idempotencyKey":"k"}`, "--replicas", "101"}); err == nil {
		t.Fatal("expected replicas range error")
	}
}

func TestOptionalBodiesAndGKERegister(t *testing.T) {
	req, err := buildClusterRequest(mustSpec(t, resNode, actDrain), []string{"c1", "n1", "--grace-period-seconds", "30", "--ignore-daemon-sets", "--dry-run"})
	if err != nil || string(req.Body) != `{"dryRun":true,"gracePeriodSeconds":30,"ignoreDaemonSets":true}` || req.IdempotencyKey == "" {
		t.Fatalf("drain: %v %+v", err, req)
	}
	req, err = buildClusterRequest(mustSpec(t, resNode, actDrain), []string{"c1", "n1"})
	if err != nil || req.Body != nil {
		t.Fatalf("empty drain body must be omitted: %v %s", err, req.Body)
	}
	req, err = buildClusterRequest(mustSpec(t, resWorkload, actRollback), []string{"c1", "Deployment", "ns", "api", "--revision", "2"})
	if err != nil || string(req.Body) != `{"revision":2}` {
		t.Fatalf("rollback: %v %s", err, req.Body)
	}
	req, err = buildClusterRequest(mustSpec(t, resPod, actExec), []string{"c1", "ns", "p", "--container", "app", "--command", "sh", "--command", "-c", "--tty"})
	if err != nil || string(req.Body) != `{"command":["sh","-c"],"container":"app","tty":true}` {
		t.Fatalf("exec: %v %s", err, req.Body)
	}
	reg := mustSpec(t, resCluster, actRegister)
	args := []string{
		"--cluster-id", "c", "--project-id", "p", "--location", "l", "--release-channel", "STABLE", "--workload-pool", "p.svc.id.goog",
		"--private-nodes", "--private-endpoint=false", "--master-ipv4-cidr-block", "172.16.0.0/28",
		"--shielded-nodes", "--secure-boot", "--integrity-monitoring",
		"--database-encryption-state", "ENCRYPTED", "--database-encryption-key-name", "k",
		"--binary-authorization-mode", "DISABLED", "--backup-agent-enabled", "--cloud-service-mesh-mode", "MANAGED", "--data-access-logs-active",
	}
	req, err = buildClusterRequest(reg, args)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(req.Body, &body); err != nil {
		t.Fatal(err)
	}
	pc, _ := body["privateCluster"].(map[string]any)
	if pc["enablePrivateEndpoint"] != false || pc["enablePrivateNodes"] != true || body["releaseChannel"] != "STABLE" {
		t.Fatalf("unexpected GKE body %s", req.Body)
	}
	if _, err := buildClusterRequest(reg, append(args, "--release-channel", "BOGUS")); err == nil {
		t.Fatal("expected enum error")
	}
	if _, err := buildClusterRequest(reg, args[2:]); err == nil {
		t.Fatal("expected missing cluster id")
	}
}

func TestPaginationConditionalAndEnum(t *testing.T) {
	req, err := buildClusterRequest(mustSpec(t, resPod, actList), []string{"c1", "--limit", "10", "--cursor", "abc", "--if-none-match", `"h"`})
	if err != nil || req.Target != "/api/v1/clusters/c1/pods?cursor=abc&limit=10" || req.IfNoneMatch != `"h"` {
		t.Fatalf("pods list: %v %+v", err, req)
	}
	if _, err := buildClusterRequest(mustSpec(t, resNetworkPolicy, actList), []string{"c1", "--limit", "5"}); err == nil {
		t.Fatal("network-policy list is not paginated in the contract")
	}
	if _, err := buildClusterRequest(mustSpec(t, resWorkload, actList), []string{"c1", "--kind", "Pod"}); err == nil {
		t.Fatal("expected kind enum error")
	}
	if _, err := buildClusterRequest(mustSpec(t, resCluster, actGet), []string{"c1", "--if-none-match", "x"}); err == nil {
		t.Fatal("cluster get declares no If-None-Match")
	}
}

func TestLogLinesAndIdentity(t *testing.T) {
	raw := []byte(`{"success":true,"statusCode":200,"data":{"lines":["a","b"],"truncated":false},"meta":{"traceId":"t","requestId":"r","correlationId":"c","page":{"hasMore":false}}}`)
	if out := string(renderClusterBody(mustSpec(t, resPod, actLogs), raw, false)); out != "a\nb" {
		t.Fatalf("log lines = %q", out)
	}
	id := responseIDs(clusterResponse{Body: raw, Header: http.Header{}})
	if id.TraceID != "t" || id.RequestID != "r" || id.CorrelationID != "c" {
		t.Fatalf("ids = %+v", id)
	}
}
