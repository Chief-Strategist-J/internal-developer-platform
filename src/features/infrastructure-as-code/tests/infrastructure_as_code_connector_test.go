/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLOUD CONNECTOR TESTS (V.3 role 14, G-11)

 1. Role:
    - Domain rules, the SSRF guard on a real listener, and create/patch/validate against real PostgreSQL and the real module.
 2. Invariants:
    - No mocks or fakes. Setup: a Postgres database migrated with `go run ./src/cmd/migrate up`, its URL in DATABASE_URL, and egress to sts.amazonaws.com.
    - Repeat by hand: go test -run TestConnector ./src/features/infrastructure-as-code/tests
*/
package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/domain/machines"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/domain/rules"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/service"
	"internal-developer-platform/src/infra/clients/resilience"
	sharederrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

func connHTTPRequest() contracts.CreateCloudConnectionRequest {
	return contracts.CreateCloudConnectionRequest{
		Name: "svc", Provider: contracts.ProviderHTTP, AuthType: contracts.AuthBearerToken,
		BaseURL: "https://example.com", HealthPath: "/health", CredentialReference: "connectors/svc",
	}
}

func TestConnectorRules(t *testing.T) {
	if err := rules.ValidateCreateCloudConnection(connHTTPRequest()); err != nil {
		t.Fatalf("valid HTTP connection refused: %v", err)
	}
	bad := map[string]func(*contracts.CreateCloudConnectionRequest){
		"plain http":            func(r *contracts.CreateCloudConnectionRequest) { r.BaseURL = "http://example.com" },
		"another tenant secret": func(r *contracts.CreateCloudConnectionRequest) { r.CredentialReference = "prod/db" },
		"regions on HTTP":       func(r *contracts.CreateCloudConnectionRequest) { r.DefaultRegion = "x" },
		"stored key auth":       func(r *contracts.CreateCloudConnectionRequest) { r.AuthType = "ACCESS_KEY" },
	}
	for name, mutate := range bad {
		req := connHTTPRequest()
		mutate(&req)
		if rules.ValidateCreateCloudConnection(req) == nil {
			t.Fatalf("%s: accepted", name)
		}
	}
}

func TestConnectorPatch(t *testing.T) {
	cur := contracts.CloudConnection{Name: "svc", Provider: "HTTP", AuthType: "BEARER_TOKEN", Status: "CONNECTED", BaseURL: "https://example.com", HealthPath: "/h", CredentialReference: "connectors/svc"}
	path := "/ready"
	next, err := rules.ApplyCloudConnectionPatch(cur, contracts.UpdateCloudConnectionRequest{HealthPath: &path})
	if err != nil || next.Status != contracts.ConnectionPendingValidation {
		t.Fatalf("identity patch: status=%s err=%v", next.Status, err)
	}
	if _, err := rules.ApplyCloudConnectionPatch(cur, contracts.UpdateCloudConnectionRequest{RoleARN: &path}); err == nil {
		t.Fatal("AWS field accepted on an HTTP connection")
	}
}

func TestConnectorGuardRefusesPrivateAddress(t *testing.T) {
	const target = "https://10.255.255.1:1/health"
	_, err := resilience.NewGuardedHTTPClient(time.Second, nil).Get(target)
	if !errors.Is(err, resilience.ErrBlockedAddress) {
		t.Fatalf("private address not refused: %v", err)
	}
	_, err = resilience.NewGuardedHTTPClient(time.Second, []string{"10.255.255.1/32"}).Get(target)
	if errors.Is(err, resilience.ErrBlockedAddress) {
		t.Fatalf("listed CIDR refused: %v", err)
	}
}

func connService(t *testing.T, repo *adapters.PostgresRepositoryAdapter, tokenDir string) *service.InfrastructureAsCodeService {
	t.Helper()
	verifier := adapters.NewConnectorAdapter(adapters.ConnectorSettings{
		TokenDir: tokenDir, AWSSTSURL: "https://sts.amazonaws.com", AWSSessionSeconds: 3600, MaxResponseBytes: 1 << 20,
		Client:            resilience.NewGuardedHTTPClient(10*time.Second, nil),
		HTTPPrivateRanges: []string{"10.0.0.0/8"},
	}, nil, resilience.DefaultResilienceConfig())
	seq := 0
	return service.NewInfrastructureAsCodeService(service.ServiceDeps{
		ProgRepo: repo, Access: repo, ConnVerifier: verifier, Now: time.Now,
		NewID: func(prefix string) string { seq++; return fmt.Sprintf("%s%d-%d", prefix, time.Now().UnixNano(), seq) },
	})
}

func connAWSRequest() contracts.CreateCloudConnectionRequest {
	return contracts.CreateCloudConnectionRequest{
		Name: "aws-conn", Provider: contracts.ProviderAWS, AuthType: contracts.AuthWebIdentity, AccountID: "123456789012",
		RoleARN: "arn:aws:iam::123456789012:role/idp", DefaultRegion: "us-east-1", AllowedRegions: []string{"us-east-1"},
	}
}

func TestConnectorValidatePostgres(t *testing.T) {
	repo := adapters.NewPostgresRepositoryAdapter(tfpOpenDB(t))
	dir := t.TempDir()
	svc := connService(t, repo, dir)
	ctx := context.Background()
	who := contracts.Principal{ID: "tester", TenantID: fmt.Sprintf("conn-%d", time.Now().UnixNano())}
	conn, err := svc.CreateConnection(ctx, who, connAWSRequest())
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := svc.ValidateConnection(ctx, who, conn.ConnectionID); !sharederrors.IsForbiddenError(err) {
		t.Fatalf("unapproved connection was not refused: %v", err)
	}
	connApprove(t, svc, who, conn)
	if _, err := svc.ValidateConnection(ctx, who, conn.ConnectionID); err == nil {
		t.Fatal("validated without a platform token")
	}
	assertConnStatus(t, svc, who, conn.ConnectionID, contracts.ConnectionPendingValidation)
	if err := os.WriteFile(filepath.Join(dir, "aws"), []byte("not.a.token"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = svc.ValidateConnection(ctx, who, conn.ConnectionID)
	var port *kernel.PortError
	if !errors.As(err, &port) || port.Kind == kernel.PortErrorUnavailable {
		t.Fatalf("AWS STS not reachable: %v", err)
	}
	assertConnStatus(t, svc, who, conn.ConnectionID, contracts.ConnectionInvalid)
}

func TestConnectionMachine(t *testing.T) {
	for command, want := range map[machines.ConnectionCommand]string{
		machines.ConnectionVerified:   contracts.ConnectionConnected,
		machines.ConnectionRefused:    contracts.ConnectionInvalid,
		machines.ConnectionDisconnect: contracts.ConnectionDisconnected,
	} {
		if got := machines.NextConnectionStatus(command); got != want {
			t.Fatalf("%s: got %s want %s", command, got, want)
		}
	}
}

func TestCloudSessionRefusals(t *testing.T) {
	approved := contracts.CloudConnection{Provider: contracts.ProviderAWS, Status: contracts.ConnectionConnected, ApprovedBy: "admin"}
	if err := rules.ValidateSession(approved); err != nil {
		t.Fatalf("approved connection refused: %v", err)
	}
	unapproved, stale, http := approved, approved, approved
	unapproved.ApprovedBy, stale.Status, http.Provider = "", contracts.ConnectionDisconnected, contracts.ProviderHTTP
	for name, c := range map[string]contracts.CloudConnection{"unapproved": unapproved, "disconnected": stale, "http": http} {
		if rules.ValidateSession(c) == nil {
			t.Fatalf("%s connection issued a session", name)
		}
	}
	secret := contracts.CloudSession{Provider: contracts.ProviderAWS, SecretAccessKey: "s3cr3t", SessionToken: "t0ken"}
	raw, err := json.Marshal(secret)
	if err != nil {
		t.Fatal(err)
	}
	if out := fmt.Sprintf("%v %+v %#v %s", secret, secret, secret, raw); strings.Contains(out, "s3cr3t") || strings.Contains(out, "t0ken") {
		t.Fatalf("credentials printed: %s", out)
	}
}

func connApprove(t *testing.T, svc *service.InfrastructureAsCodeService, owner contracts.Principal, conn contracts.CloudConnection) {
	t.Helper()
	ctx, version := context.Background(), fmt.Sprintf("%d", conn.Version)
	req := contracts.ApproveConnectionRequest{TenantID: owner.TenantID}
	admin := contracts.Principal{ID: "admin-2", TenantID: "platform-ops", Roles: []string{contracts.RolePlatformAdmin}}
	self := contracts.Principal{ID: owner.ID, TenantID: owner.TenantID, Roles: admin.Roles}
	for name, who := range map[string]contracts.Principal{"creator": self, "non-admin": {ID: "other", TenantID: owner.TenantID}} {
		if _, err := svc.ApproveConnection(ctx, who, conn.ConnectionID, version, req); !sharederrors.IsForbiddenError(err) {
			t.Fatalf("%s approved: %v", name, err)
		}
	}
	pending, err := svc.ListPendingApprovals(ctx, admin, "", contracts.ConnectorApprovals)
	if err != nil || len(pending) == 0 {
		t.Fatalf("pending approvals: %d %v", len(pending), err)
	}
	got, err := svc.ApproveConnection(ctx, admin, conn.ConnectionID, version, req)
	if err != nil || got.ApprovedBy != admin.ID {
		t.Fatalf("approve: %+v %v", got, err)
	}
	role := "arn:aws:iam::123456789012:role/other"
	edited, err := svc.UpdateConnection(ctx, owner, conn.ConnectionID, fmt.Sprintf("%d", got.Version), contracts.UpdateCloudConnectionRequest{RoleARN: &role})
	if err != nil || edited.ApprovedBy != "" {
		t.Fatalf("identity edit kept the approval: %+v %v", edited, err)
	}
	if _, err := svc.ApproveConnection(ctx, admin, conn.ConnectionID, fmt.Sprintf("%d", edited.Version), req); err != nil {
		t.Fatalf("re-approve: %v", err)
	}
}

func TestConnectorTokenTargetPostgres(t *testing.T) {
	svc := connService(t, adapters.NewPostgresRepositoryAdapter(tfpOpenDB(t)), "")
	ctx, stamp := context.Background(), time.Now().UnixNano()
	admin := contracts.Principal{ID: "admin", TenantID: fmt.Sprintf("conn-%d", stamp), Roles: []string{contracts.RolePlatformAdmin}}
	req := connHTTPRequest()
	req.BaseURL = fmt.Sprintf("https://a%d.example.com", stamp)
	if _, err := svc.CreateConnection(ctx, admin, req); !sharederrors.IsForbiddenError(err) {
		t.Fatalf("host off the list accepted: %v", err)
	}
	other := fmt.Sprintf("b%d.example.com", stamp)
	for _, host := range []string{fmt.Sprintf("a%d.example.com", stamp), other} {
		if _, err := svc.AddAllowedHost(ctx, admin, contracts.AllowedHostRequest{Host: host}); err != nil {
			t.Fatalf("allow %s: %v", host, err)
		}
	}
	if _, err := svc.CreateConnection(ctx, admin, req); err != nil {
		t.Fatalf("create: %v", err)
	}
	req.BaseURL = "https://" + other
	if _, err := svc.CreateConnection(ctx, admin, req); err == nil {
		t.Fatal("a token was re-pointed at another address")
	}
	if err := svc.DeleteAllowedHost(ctx, admin, other); err != nil {
		t.Fatalf("remove host: %v", err)
	}
}

func assertConnStatus(t *testing.T, svc *service.InfrastructureAsCodeService, who contracts.Principal, id, want string) {
	t.Helper()
	got, err := svc.GetConnection(context.Background(), who, id)
	if err != nil || got.Status != want {
		t.Fatalf("status=%s want=%s err=%v", got.Status, want, err)
	}
}

func TestConnectorAzureAndHTTPFieldsPersist(t *testing.T) {
	repo := adapters.NewPostgresRepositoryAdapter(tfpOpenDB(t))
	svc := connService(t, repo, "")
	who := contracts.Principal{ID: "tester", Roles: []string{contracts.RolePlatformAdmin}, TenantID: fmt.Sprintf("conn-%d", time.Now().UnixNano())}
	private := connHTTPRequest()
	private.AllowedPrivateCIDR = "10.1.2.0/24"
	private.CredentialReference = fmt.Sprintf("connectors/p%d", time.Now().UnixNano())
	if _, err := svc.AddAllowedHost(context.Background(), who, contracts.AllowedHostRequest{Host: "example.com"}); err != nil {
		t.Fatalf("allow host: %v", err)
	}
	guid := "11111111-1111-1111-1111-111111111111"
	for _, req := range []contracts.CreateCloudConnectionRequest{private, {
		Name: "azure-conn", Provider: contracts.ProviderAzure, AuthType: contracts.AuthWorkloadID, AzureTenantID: guid,
		ClientID: guid, SubscriptionID: guid, DefaultRegion: "westeurope", AllowedRegions: []string{"westeurope"},
	}} {
		conn, err := svc.CreateConnection(context.Background(), who, req)
		if err != nil {
			t.Fatalf("create %s: %v", req.Provider, err)
		}
		got, err := svc.GetConnection(context.Background(), who, conn.ConnectionID)
		if err != nil || got.BaseURL != req.BaseURL || got.HealthPath != req.HealthPath || got.AllowedPrivateCIDR != req.AllowedPrivateCIDR || got.SubscriptionID != req.SubscriptionID {
			t.Fatalf("%s fields not persisted: %+v err=%v", req.Provider, got, err)
		}
	}
}

func TestConnectorPrivateRange(t *testing.T) {
	admin, outer := []string{contracts.RolePlatformAdmin}, []string{"10.0.0.0/8"}
	next := contracts.CloudConnection{Provider: contracts.ProviderHTTP, BaseURL: "https://a.internal", AllowedPrivateCIDR: "10.1.2.3/32"}
	if err := rules.ValidatePrivateRange(contracts.CloudConnection{}, next, outer, admin); err != nil {
		t.Fatalf("admin range inside limit refused: %v", err)
	}
	if rules.ValidatePrivateRange(contracts.CloudConnection{}, next, outer, nil) == nil {
		t.Fatal("non-admin set a private range")
	}
	moved := next
	moved.BaseURL = "https://b.internal"
	if rules.ValidatePrivateRange(next, moved, outer, nil) == nil {
		t.Fatal("non-admin retargeted an admin-approved range")
	}
	for _, bad := range []string{"0.0.0.0/0", "192.168.0.0/16", "10.0.0.1/8", "nonsense"} {
		if rules.PrivateRangeWithin(bad, outer) {
			t.Fatalf("%q accepted", bad)
		}
	}
	if rules.PrivateRangeWithin("10.1.2.3/32", nil) {
		t.Fatal("empty platform limit allowed a private range")
	}
}
