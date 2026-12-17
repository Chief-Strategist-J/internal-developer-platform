/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IAC <-> SOURCE CONTROL BRIDGE TESTS (X-03, I-83, Q-08)

 1. Purpose:
    - Verifies fail-closed guards (nil provider/secrets, kill switch, provider/secret errors, empty tokens),
    tenant isolation, repository/connection eligibility filtering, BaseURL fallback, and happy-path SCMTarget output.
 2. Invariants:
    - Zero inline comments below this header; <= 30 lines and <= 5 params per function.
*/
package bridges

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	infrastructureascode "internal-developer-platform/src/features/infrastructure-as-code"
	sourcecontrolintegration "internal-developer-platform/src/features/source-control-integration"
	"internal-developer-platform/src/shared/kernel"
)

type stubIaCSourceControlProvider struct {
	providers    []sourcecontrolintegration.ProviderSpec
	connections  []sourcecontrolintegration.Connection
	repositories []sourcecontrolintegration.Repository
	listReposErr error
	listConnsErr error
	repoQueries  []sourcecontrolintegration.ListQuery
	connQueries  []sourcecontrolintegration.ListQuery
}

func (s *stubIaCSourceControlProvider) Providers() []sourcecontrolintegration.ProviderSpec {
	return s.providers
}

func (s *stubIaCSourceControlProvider) ListConnections(_ context.Context, q sourcecontrolintegration.ListQuery) ([]sourcecontrolintegration.Connection, error) {
	s.connQueries = append(s.connQueries, q)
	if s.listConnsErr != nil {
		return nil, s.listConnsErr
	}
	var out []sourcecontrolintegration.Connection
	for _, c := range s.connections {
		if q.TenantID == "" || c.TenantID == q.TenantID {
			out = append(out, c)
		}
	}
	return out, nil
}

func (s *stubIaCSourceControlProvider) ListRepositories(_ context.Context, q sourcecontrolintegration.ListQuery) ([]sourcecontrolintegration.Repository, error) {
	s.repoQueries = append(s.repoQueries, q)
	if s.listReposErr != nil {
		return nil, s.listReposErr
	}
	var out []sourcecontrolintegration.Repository
	for _, r := range s.repositories {
		if (q.TenantID == "" || r.TenantID == q.TenantID) && (q.ServiceRef == "" || r.ServiceRef == q.ServiceRef) {
			out = append(out, r)
		}
	}
	return out, nil
}

type stubIaCSecretStore struct {
	secrets map[string]sourcecontrolintegration.Credential
	err     error
	calls   []string
}

func (s *stubIaCSecretStore) Resolve(_ context.Context, tenantID, ref string) (sourcecontrolintegration.Credential, error) {
	key := tenantID + ":" + ref
	s.calls = append(s.calls, key)
	if s.err != nil {
		return sourcecontrolintegration.Credential{}, s.err
	}
	cred, ok := s.secrets[key]
	if !ok {
		return sourcecontrolintegration.Credential{}, errors.New("secret not found")
	}
	return cred, nil
}

func (s *stubIaCSecretStore) Store(_ context.Context, _ string, _ string, _ sourcecontrolintegration.Credential) (string, error) {
	return "", errors.New("not implemented")
}

func iacTestProviders() []sourcecontrolintegration.ProviderSpec {
	return []sourcecontrolintegration.ProviderSpec{
		{Type: infrastructureascode.SCMProviderGitHub, DefaultBaseURL: "https://api.github.com"},
		{Type: infrastructureascode.SCMProviderGitLab, DefaultBaseURL: "https://gitlab.com/api/v4"},
	}
}

func iacTestConnection(id, tenantID, provider, baseURL string) sourcecontrolintegration.Connection {
	return sourcecontrolintegration.Connection{
		PublicID:       id,
		TenantID:       tenantID,
		Provider:       provider,
		BaseURL:        baseURL,
		State:          "ACTIVE",
		CredentialRefs: map[string]string{sourcecontrolintegration.CredentialKeyToken: "sec_" + id},
	}
}

func iacTestRepository(id, tenantID, connID, name string) sourcecontrolintegration.Repository {
	return sourcecontrolintegration.Repository{
		PublicID:      id,
		TenantID:      tenantID,
		ConnectionID:  connID,
		Owner:         "platform",
		Name:          name,
		DefaultBranch: "main",
		ServiceRef:    infrastructureascode.SCMServiceRef,
		Purposes:      []string{sourcecontrolintegration.PurposeWriteBranch},
		State:         sourcecontrolintegration.RepositoryActive,
	}
}

func TestIaCSourceControlBridge_NilDependenciesFailClosed(t *testing.T) {
	sc := &stubIaCSourceControlProvider{}
	secrets := &stubIaCSecretStore{}
	cases := []*IaCSourceControlBridge{
		NewIaCSourceControlBridge(nil, secrets, time.Second),
		NewIaCSourceControlBridge(sc, nil, time.Second),
		NewIaCSourceControlBridge(nil, nil, time.Second),
	}
	for i, br := range cases {
		targets, err := br.Targets(context.Background(), "tenant-a")
		if err == nil || len(targets) != 0 {
			t.Fatalf("case %d: expected fail-closed error and empty targets, got targets=%+v err=%v", i, targets, err)
		}
	}
}

func TestIaCSourceControlBridge_KillSwitchFailsClosedAndRecovers(t *testing.T) {
	sc := &stubIaCSourceControlProvider{
		providers:    iacTestProviders(),
		connections:  []sourcecontrolintegration.Connection{iacTestConnection("c1", "tenant-a", infrastructureascode.SCMProviderGitHub, "")},
		repositories: []sourcecontrolintegration.Repository{iacTestRepository("r1", "tenant-a", "c1", "infra")},
	}
	secrets := &stubIaCSecretStore{secrets: map[string]sourcecontrolintegration.Credential{"tenant-a:sec_c1": sourcecontrolintegration.NewCredential("tok-1")}}
	br := NewIaCSourceControlBridge(sc, secrets, time.Second)
	br.SetDisabled(true)
	if targets, err := br.Targets(context.Background(), "tenant-a"); err == nil || len(targets) != 0 || len(sc.repoQueries) != 0 {
		t.Fatalf("expected disabled bridge to fail closed without querying provider, got targets=%+v err=%v queries=%d", targets, err, len(sc.repoQueries))
	}
	br.SetDisabled(false)
	targets, err := br.Targets(context.Background(), "tenant-a")
	if err != nil || len(targets) != 1 {
		t.Fatalf("expected re-enabled bridge to resolve 1 target, got targets=%+v err=%v", targets, err)
	}
}

func TestIaCSourceControlBridge_TenantIsolationAndQueryScope(t *testing.T) {
	connA := iacTestConnection("c-a", "tenant-a", infrastructureascode.SCMProviderGitHub, "")
	connB := iacTestConnection("c-b", "tenant-b", infrastructureascode.SCMProviderGitHub, "")
	repoA := iacTestRepository("r-a", "tenant-a", "c-a", "app-a")
	repoCrossConn := iacTestRepository("r-x", "tenant-a", "c-b", "cross-conn")
	repoB := iacTestRepository("r-b", "tenant-b", "c-b", "app-b")
	sc := &stubIaCSourceControlProvider{
		providers:    iacTestProviders(),
		connections:  []sourcecontrolintegration.Connection{connA, connB},
		repositories: []sourcecontrolintegration.Repository{repoA, repoCrossConn, repoB},
	}
	secrets := &stubIaCSecretStore{secrets: map[string]sourcecontrolintegration.Credential{
		"tenant-a:sec_c-a": sourcecontrolintegration.NewCredential("tok-a"),
		"tenant-b:sec_c-b": sourcecontrolintegration.NewCredential("tok-b"),
	}}
	targets, err := NewIaCSourceControlBridge(sc, secrets, time.Second).Targets(context.Background(), "tenant-a")
	if err != nil || len(targets) != 1 || targets[0].Repository != "platform/app-a" || targets[0].Token != "tok-a" {
		t.Fatalf("unexpected targets=%+v err=%v", targets, err)
	}
	wantRepoQ := sourcecontrolintegration.ListQuery{TenantID: "tenant-a", ServiceRef: infrastructureascode.SCMServiceRef}
	wantConnQ := sourcecontrolintegration.ListQuery{TenantID: "tenant-a"}
	if !reflect.DeepEqual(sc.repoQueries, []sourcecontrolintegration.ListQuery{wantRepoQ}) || !reflect.DeepEqual(sc.connQueries, []sourcecontrolintegration.ListQuery{wantConnQ}) {
		t.Fatalf("unexpected queries repos=%+v conns=%+v", sc.repoQueries, sc.connQueries)
	}
}

func TestIaCSourceControlBridge_FiltersUnusableAndIneligibleTargets(t *testing.T) {
	conns := []sourcecontrolintegration.Connection{
		iacTestConnection("c-ok", "t1", infrastructureascode.SCMProviderGitHub, ""),
		{PublicID: "c-susp", TenantID: "t1", Provider: infrastructureascode.SCMProviderGitHub, State: "SUSPENDED", CredentialRefs: map[string]string{sourcecontrolintegration.CredentialKeyToken: "s1"}},
		iacTestConnection("c-bit", "t1", "bitbucket", ""),
		{PublicID: "c-noref", TenantID: "t1", Provider: infrastructureascode.SCMProviderGitHub, State: "ACTIVE", CredentialRefs: map[string]string{}},
	}
	repos := []sourcecontrolintegration.Repository{
		iacTestRepository("r-susp", "t1", "c-susp", "susp"),
		iacTestRepository("r-bit", "t1", "c-bit", "bit"),
		{PublicID: "r-inact", TenantID: "t1", ConnectionID: "c-ok", Owner: "o", Name: "inact", DefaultBranch: "main", ServiceRef: infrastructureascode.SCMServiceRef, Purposes: []string{sourcecontrolintegration.PurposeWriteBranch}, State: "DEGRADED"},
		{PublicID: "r-nopurp", TenantID: "t1", ConnectionID: "c-ok", Owner: "o", Name: "nopurp", DefaultBranch: "main", ServiceRef: infrastructureascode.SCMServiceRef, Purposes: []string{"read"}, State: sourcecontrolintegration.RepositoryActive},
		iacTestRepository("r-noref", "t1", "c-noref", "noref"),
		{PublicID: "r-nobranch", TenantID: "t1", ConnectionID: "c-ok", Owner: "o", Name: "nobranch", DefaultBranch: "  ", ServiceRef: infrastructureascode.SCMServiceRef, Purposes: []string{sourcecontrolintegration.PurposeWriteBranch}, State: sourcecontrolintegration.RepositoryActive},
	}
	sc := &stubIaCSourceControlProvider{providers: iacTestProviders(), connections: conns, repositories: repos}
	secrets := &stubIaCSecretStore{secrets: map[string]sourcecontrolintegration.Credential{"t1:sec_c-ok": sourcecontrolintegration.NewCredential("tok")}}
	targets, err := NewIaCSourceControlBridge(sc, secrets, time.Second).Targets(context.Background(), "t1")
	if err != nil || len(targets) != 0 || len(secrets.calls) != 0 {
		t.Fatalf("expected all ineligible repos skipped without secret resolution, got targets=%+v calls=%v err=%v", targets, secrets.calls, err)
	}
}

func TestIaCSourceControlBridge_BaseURLResolutionAndFallback(t *testing.T) {
	conns := []sourcecontrolintegration.Connection{
		iacTestConnection("c-custom", "t1", infrastructureascode.SCMProviderGitHub, "https://github.enterprise.internal/api/v3"),
		iacTestConnection("c-blank", "t1", infrastructureascode.SCMProviderGitHub, "   "),
		iacTestConnection("c-gl", "t1", infrastructureascode.SCMProviderGitLab, ""),
	}
	repos := []sourcecontrolintegration.Repository{
		iacTestRepository("r1", "t1", "c-custom", "custom"),
		iacTestRepository("r2", "t1", "c-blank", "blank"),
		iacTestRepository("r3", "t1", "c-gl", "gl"),
	}
	sc := &stubIaCSourceControlProvider{providers: iacTestProviders(), connections: conns, repositories: repos}
	secrets := &stubIaCSecretStore{secrets: map[string]sourcecontrolintegration.Credential{
		"t1:sec_c-custom": sourcecontrolintegration.NewCredential("t-custom"),
		"t1:sec_c-blank":  sourcecontrolintegration.NewCredential("t-blank"),
		"t1:sec_c-gl":     sourcecontrolintegration.NewCredential("t-gl"),
	}}
	targets, err := NewIaCSourceControlBridge(sc, secrets, time.Second).Targets(context.Background(), "t1")
	if err != nil || len(targets) != 3 {
		t.Fatalf("expected 3 targets, got targets=%+v err=%v", targets, err)
	}
	if targets[0].BaseURL != "https://github.enterprise.internal/api/v3" || targets[1].BaseURL != "https://api.github.com" || targets[2].BaseURL != "https://gitlab.com/api/v4" {
		t.Fatalf("unexpected BaseURL values: %+v", targets)
	}
}

func TestIaCSourceControlBridge_ProviderErrorsFailClosed(t *testing.T) {
	secrets := &stubIaCSecretStore{}
	repoErrSC := &stubIaCSourceControlProvider{listReposErr: errors.New("repo store down")}
	if targets, err := NewIaCSourceControlBridge(repoErrSC, secrets, time.Second).Targets(context.Background(), "t1"); err == nil || len(targets) != 0 {
		t.Fatalf("expected ListRepositories error to fail closed, got targets=%+v err=%v", targets, err)
	}
	connErrSC := &stubIaCSourceControlProvider{
		repositories: []sourcecontrolintegration.Repository{iacTestRepository("r1", "t1", "c1", "infra")},
		listConnsErr: errors.New("conn store down"),
	}
	if targets, err := NewIaCSourceControlBridge(connErrSC, secrets, time.Second).Targets(context.Background(), "t1"); err == nil || len(targets) != 0 {
		t.Fatalf("expected ListConnections error to fail closed, got targets=%+v err=%v", targets, err)
	}
}

func TestIaCSourceControlBridge_SecretErrorsAndEmptyTokenFailClosed(t *testing.T) {
	sc := &stubIaCSourceControlProvider{
		providers: iacTestProviders(),
		connections: []sourcecontrolintegration.Connection{
			iacTestConnection("c1", "t1", infrastructureascode.SCMProviderGitHub, ""),
			iacTestConnection("c2", "t1", infrastructureascode.SCMProviderGitLab, ""),
		},
		repositories: []sourcecontrolintegration.Repository{
			iacTestRepository("r1", "t1", "c1", "one"),
			iacTestRepository("r2", "t1", "c2", "two"),
		},
	}
	errSecrets := &stubIaCSecretStore{err: errors.New("vault unreachable")}
	if targets, err := NewIaCSourceControlBridge(sc, errSecrets, time.Second).Targets(context.Background(), "t1"); err == nil || len(targets) != 0 {
		t.Fatalf("expected secret resolve error to fail closed, got targets=%+v err=%v", targets, err)
	}
	emptySecrets := &stubIaCSecretStore{secrets: map[string]sourcecontrolintegration.Credential{
		"t1:sec_c1": sourcecontrolintegration.NewCredential("valid-tok"),
		"t1:sec_c2": sourcecontrolintegration.NewCredential(""),
	}}
	targets, err := NewIaCSourceControlBridge(sc, emptySecrets, time.Second).Targets(context.Background(), "t1")
	var portErr *kernel.PortError
	if err == nil || !errors.As(err, &portErr) || portErr.Kind != kernel.PortErrorUnavailable || len(targets) != 0 {
		t.Fatalf("expected PortErrorUnavailable and empty targets on empty token, got targets=%+v err=%v", targets, err)
	}
}

func TestIaCSourceControlBridge_HappyPathResolvesTargets(t *testing.T) {
	sc := &stubIaCSourceControlProvider{
		providers: iacTestProviders(),
		connections: []sourcecontrolintegration.Connection{
			iacTestConnection("c1", "t1", infrastructureascode.SCMProviderGitHub, "https://ghe.example.com/api/v3"),
			iacTestConnection("c2", "t1", infrastructureascode.SCMProviderGitLab, ""),
		},
		repositories: []sourcecontrolintegration.Repository{
			iacTestRepository("r1", "t1", "c1", "aws-vpc"),
			iacTestRepository("r2", "t1", "c2", "gcp-gke"),
		},
	}
	secrets := &stubIaCSecretStore{secrets: map[string]sourcecontrolintegration.Credential{
		"t1:sec_c1": sourcecontrolintegration.NewCredential("gh-secret-token"),
		"t1:sec_c2": sourcecontrolintegration.NewCredential("gl-secret-token"),
	}}
	targets, err := NewIaCSourceControlBridge(sc, secrets, time.Second).Targets(context.Background(), "t1")
	want := []infrastructureascode.SCMTarget{
		{Provider: infrastructureascode.SCMProviderGitHub, BaseURL: "https://ghe.example.com/api/v3", Repository: "platform/aws-vpc", Branch: "main", Token: "gh-secret-token"},
		{Provider: infrastructureascode.SCMProviderGitLab, BaseURL: "https://gitlab.com/api/v4", Repository: "platform/gcp-gke", Branch: "main", Token: "gl-secret-token"},
	}
	if err != nil || !reflect.DeepEqual(targets, want) {
		t.Fatalf("got targets=%+v err=%v, want=%+v", targets, err, want)
	}
}
