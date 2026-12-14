/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL INTEGRATION SCHEMA (V.3 role 05, P0-02)

 1. Role:
    - Commands, queries and provider DTOs plus pure normalization of API input; the only place raw request values become domain values.
 2. Invariants:
    - Inputs are trimmed and bounded; unknown purposes, schemes or names are rejected, never ignored.
    - Zero inline comments below this header.
*/
package contracts

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const (
	maxNameLength    = 128
	maxRefLength     = 255
	maxPathLength    = 512
	maxContentBytes  = 1048576
	maxCredentialRef = 255
)

var (
	ownerPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,127}$`)
	namePattern  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)
	refPattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/#-]{0,254}$`)
	shaPattern   = regexp.MustCompile(`^[0-9a-fA-F]{7,64}$`)
	pathPattern  = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,512}$`)
)

type Ref struct {
	TenantID        string
	Actor           string
	PublicID        string
	ExpectedVersion int
}

type RegisterConnection struct {
	TenantID       string
	Actor          string
	Provider       string
	Name           string
	BaseURL        string
	AuthScheme     string
	CredentialRefs map[string]string
	CABundleRef    string
	Origin         string
}

type UpdateConnection struct {
	Ref
	Name           *string
	CredentialRefs map[string]string
}

type RegisterRepository struct {
	TenantID          string
	Actor             string
	ConnectionID      string
	Owner             string
	Name              string
	ServiceRef        string
	Purposes          []string
	BranchPolicy      string
	ProtectedBranches []string
}

type CreateBinding struct {
	Ref
	CISystem      string
	PipelineRef   string
	Endpoint      string
	CredentialRef string
	DefaultRef    string
}

type TriggerRun struct {
	TenantID  string
	Actor     string
	BindingID string
	Ref       string
	CommitSHA string
}

type ChangeCommand struct {
	TenantID       string
	Actor          string
	RepositoryID   string
	ServiceRef     string
	TargetBranch   string
	Path           string
	Content        string
	Message        string
	IdempotencyKey string
}

type WebhookDelivery struct {
	ConnectionID string
	Provider     string
	Headers      map[string]string
	Body         []byte
}

type ListQuery struct {
	TenantID     string
	AfterID      string
	Limit        int
	ParentID     string
	StateFilter  string
	ServiceRef   string
	RepositoryID string
}

type DetectedRepository struct {
	Provider string
	BaseURL  string
	Owner    string
	Name     string
	Host     string
}

type ProviderTarget struct {
	Spec         ProviderSpec
	BaseURL      string
	AuthScheme   string
	Credentials  map[string]Credential
	Hosts        []string
	ConnectionID string
	TenantID     string
	CABundleRef  string
	CAPEM        Credential
}

type Identity struct {
	Login        string
	Scopes       []string
	Capabilities []string
}

type RepoInfo struct {
	DefaultBranch string
	Capabilities  []string
}

type ChangeRequest struct {
	Owner          string
	Repo           string
	BaseBranch     string
	Branch         string
	Path           string
	Content        string
	Message        string
	Title          string
	IdempotencyKey string
	Direct         bool
}

type ChangeResult struct {
	Branch    string
	CommitSHA string
	URL       string
	Direct    bool
	Existing  bool
}

type HookSpec struct {
	Owner  string
	Repo   string
	URL    string
	Secret Credential
	HookID string
	Events []string
}

type TriggerRequest struct {
	Owner          string
	Repo           string
	Pipeline       string
	Ref            string
	SHA            string
	IdempotencyKey string
	Endpoint       string
	Credential     Credential
	Hosts          []string
}

type RunResult struct {
	ProviderRunID string
	URL           string
	State         string
}

type WebhookEvent struct {
	DeliveryID string
	EventType  string
	Repository string
	Ref        string
	SHA        string
	RunID      string
	RunState   string
}

func clean(value string) string { return strings.TrimSpace(value) }

func within(value string, limit int) bool { return value != "" && len(value) <= limit }

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

func NormalizeRefs(refs map[string]string) (map[string]string, error) {
	out := make(map[string]string, len(refs))
	for key, value := range refs {
		key, value = clean(key), clean(value)
		if !within(key, maxNameLength) || !within(value, maxCredentialRef) {
			return nil, invalid("credential reference %q is empty or too long", key)
		}
		out[key] = value
	}
	return out, nil
}

func (c *RegisterConnection) Normalize(cfg Config) error {
	c.Provider, c.Name, c.BaseURL, c.AuthScheme = clean(c.Provider), clean(c.Name), clean(c.BaseURL), clean(c.AuthScheme)
	c.CABundleRef = clean(c.CABundleRef)
	if c.TenantID == "" || !within(c.Name, maxNameLength) {
		return invalid("tenant and name are required")
	}
	if _, ok := cfg.Provider(c.Provider); !ok {
		return ErrUnsupportedProvider
	}
	refs, err := NormalizeRefs(c.CredentialRefs)
	c.CredentialRefs = refs
	if c.Origin == "" {
		c.Origin = OriginAPI
	}
	return err
}

func (r *RegisterRepository) Normalize(cfg Config) error {
	r.Owner, r.Name, r.ServiceRef, r.BranchPolicy = clean(r.Owner), clean(r.Name), clean(r.ServiceRef), clean(r.BranchPolicy)
	if !ownerPattern.MatchString(r.Owner) || !namePattern.MatchString(r.Name) || strings.Contains(r.Owner, "..") {
		return invalid("owner or name is malformed")
	}
	if r.BranchPolicy == "" {
		r.BranchPolicy = BranchPolicyPROnly
	}
	if !slices.Contains([]string{BranchPolicyPROnly, BranchPolicyDirect}, r.BranchPolicy) {
		return invalid("branchPolicy must be %s or %s", BranchPolicyPROnly, BranchPolicyDirect)
	}
	return r.normalizePurposes()
}

func (r *RegisterRepository) normalizePurposes() error {
	allowed := []string{PurposeRead, PurposeWriteBranch, PurposeOpenPR, PurposeWebhook, PurposeCITrigger}
	if len(r.Purposes) == 0 {
		r.Purposes = []string{PurposeRead}
	}
	cleaned := make([]string, 0, len(r.Purposes))
	for _, purpose := range r.Purposes {
		purpose = clean(purpose)
		if !slices.Contains(allowed, purpose) {
			return invalid("unknown purpose %q", purpose)
		}
		cleaned = append(cleaned, purpose)
	}
	slices.Sort(cleaned)
	r.Purposes = slices.Compact(cleaned)
	return nil
}

func (b *CreateBinding) Normalize(cfg Config) error {
	b.CISystem, b.PipelineRef, b.Endpoint, b.CredentialRef, b.DefaultRef = clean(b.CISystem), clean(b.PipelineRef), clean(b.Endpoint), clean(b.CredentialRef), clean(b.DefaultRef)
	if _, ok := cfg.CI(b.CISystem); !ok {
		return ErrUnsupportedCI
	}
	if !within(b.PipelineRef, maxRefLength) || strings.ContainsAny(b.PipelineRef, " \t\n") {
		return invalid("pipelineRef is required and must not contain whitespace")
	}
	if b.DefaultRef != "" && !refPattern.MatchString(b.DefaultRef) {
		return invalid("defaultRef is malformed")
	}
	return nil
}

func (t *TriggerRun) Normalize() error {
	t.Ref, t.CommitSHA = clean(t.Ref), clean(t.CommitSHA)
	if !refPattern.MatchString(t.Ref) || !shaPattern.MatchString(t.CommitSHA) {
		return invalid("ref and a hexadecimal commitSha are required")
	}
	t.CommitSHA = strings.ToLower(t.CommitSHA)
	return nil
}

func (c *ChangeCommand) Normalize() error {
	c.TargetBranch, c.Path, c.Message, c.IdempotencyKey = clean(c.TargetBranch), clean(c.Path), clean(c.Message), clean(c.IdempotencyKey)
	if !refPattern.MatchString(c.TargetBranch) || !pathPattern.MatchString(c.Path) || strings.Contains(c.Path, "..") || strings.HasPrefix(c.Path, "/") {
		return invalid("targetBranch or path is malformed")
	}
	if !within(c.Message, maxPathLength) || c.IdempotencyKey == "" || len(c.Content) > maxContentBytes {
		return invalid("message, idempotencyKey and bounded content are required")
	}
	return nil
}

func (r Repository) FullName() string { return r.Owner + "/" + r.Name }

func (r Repository) AllowsPurpose(purpose string) bool { return slices.Contains(r.Purposes, purpose) }

func (c Connection) Usable() bool { return c.State == ConnectionActive }

type ChangeOutcome struct {
	Branch    string
	CommitSHA string
	URL       string
	Direct    bool
	Replayed  bool
}

type WebhookResult struct {
	Status     string
	DeliveryID string
}

type ExchangeOAuthCommand struct {
	TenantID    string
	Actor       string
	Code        string
	RedirectURI string
	BaseURL     string
	SecretName  string
}

type SyncRepositoriesCommand struct {
	TenantID     string
	Actor        string
	ConnectionID string
	Org          string
	BranchPolicy string
	Purposes     []string
}

type ExplorerPage struct {
	Page    int
	PerPage int
}

type BranchQuery struct {
	TenantID     string
	RepositoryID string
	Branch       string
	Page         ExplorerPage
}

type CommitQuery struct {
	TenantID     string
	RepositoryID string
	Branch       string
	Page         ExplorerPage
}

type CompareQuery struct {
	TenantID     string
	RepositoryID string
	Base         string
	Head         string
}

func (e *ExchangeOAuthCommand) Normalize(cfg Config) error {
	e.Code, e.RedirectURI, e.BaseURL, e.SecretName = clean(e.Code), clean(e.RedirectURI), clean(e.BaseURL), clean(e.SecretName)
	if e.TenantID == "" || e.Code == "" || !within(e.SecretName, maxNameLength) {
		return invalid("tenant, code and secretName are required")
	}
	if e.BaseURL == "" {
		if spec, ok := cfg.Provider("github"); ok {
			e.BaseURL = spec.DefaultBaseURL
		}
	}
	return nil
}

func (c *CompareQuery) Normalize() error {
	c.Base, c.Head = clean(c.Base), clean(c.Head)
	if c.TenantID == "" || c.RepositoryID == "" || !refPattern.MatchString(c.Base) || !refPattern.MatchString(c.Head) {
		return invalid("tenant, repositoryId, base and head are required")
	}
	return nil
}
