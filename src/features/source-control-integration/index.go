/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL INTEGRATION PUBLIC SURFACE (V.3 role 13, X-05)

 1. Role:
    - Exports only SourceControlModule, BuildModule, the SourceControl capability, typed contracts, and cross-module port interfaces.
 2. Invariants:
    - Only src/app/ and composition roots may import this package; internal/ packages stay encapsulated.
    - Zero inline comments below this header.
*/
package sourcecontrolintegration

import (
	"context"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/ports"
)

type (
	Config                  = contracts.Config
	ProviderSpec            = contracts.ProviderSpec
	CISpec                  = contracts.CISpec
	LegacyGit               = contracts.LegacyGit
	Credential              = contracts.Credential
	OutboxEvent             = contracts.OutboxEvent
	EventHeaders            = contracts.EventHeaders
	AuditPayload            = contracts.AuditPayload
	WebhookEvent            = contracts.WebhookEvent
	SecretStore             = ports.SecretStore
	EventPublisher          = ports.EventPublisher
	ChangeNotifier          = ports.ChangeNotifier
	Connection              = contracts.Connection
	Repository              = contracts.Repository
	CIBinding               = contracts.CIBinding
	CIRun                   = contracts.CIRun
	Ref                     = contracts.Ref
	RegisterConnection      = contracts.RegisterConnection
	UpdateConnection        = contracts.UpdateConnection
	RegisterRepository      = contracts.RegisterRepository
	CreateBinding           = contracts.CreateBinding
	TriggerRun              = contracts.TriggerRun
	ChangeCommand           = contracts.ChangeCommand
	ChangeOutcome           = contracts.ChangeOutcome
	WebhookDelivery         = contracts.WebhookDelivery
	WebhookResult           = contracts.WebhookResult
	ListQuery               = contracts.ListQuery
	DetectedRepository      = contracts.DetectedRepository
	ExchangeOAuthCommand    = contracts.ExchangeOAuthCommand
	OAuthExchangeResult     = contracts.OAuthExchangeResult
	Organization            = contracts.Organization
	RemoteRepository        = contracts.RemoteRepository
	ExplorerPage            = contracts.ExplorerPage
	SyncRepositoriesCommand = contracts.SyncRepositoriesCommand
	BranchQuery             = contracts.BranchQuery
	BranchDetail            = contracts.BranchDetail
	CommitQuery             = contracts.CommitQuery
	CommitSummary           = contracts.CommitSummary
	CompareQuery            = contracts.CompareQuery
	CompareResult           = contracts.CompareResult
	BranchProtection        = contracts.BranchProtection
)

func NewCredential(raw string) Credential {
	return contracts.NewCredential(raw)
}

type SourceControl interface {
	Providers() []ProviderSpec
	CISystems() []CISpec
	Detect(tenantID, rawURL string) (DetectedRepository, error)
	RegisterConnection(ctx context.Context, cmd RegisterConnection) (Connection, error)
	GetConnection(ctx context.Context, ref Ref) (Connection, error)
	ListConnections(ctx context.Context, q ListQuery) ([]Connection, error)
	UpdateConnection(ctx context.Context, cmd UpdateConnection) (Connection, error)
	VerifyConnection(ctx context.Context, ref Ref) (Connection, error)
	SuspendConnection(ctx context.Context, ref Ref) (Connection, error)
	ResumeConnection(ctx context.Context, ref Ref) (Connection, error)
	RevokeConnection(ctx context.Context, ref Ref) (Connection, error)
	RegisterRepository(ctx context.Context, cmd RegisterRepository) (Repository, error)
	GetRepository(ctx context.Context, ref Ref) (Repository, error)
	ListRepositories(ctx context.Context, q ListQuery) ([]Repository, error)
	DeleteRepository(ctx context.Context, ref Ref) error
	RotateWebhookSecret(ctx context.Context, ref Ref) (Repository, error)
	CreateBinding(ctx context.Context, cmd CreateBinding) (CIBinding, error)
	ListBindings(ctx context.Context, q ListQuery) ([]CIBinding, error)
	TriggerRun(ctx context.Context, cmd TriggerRun) (CIRun, error)
	ListRuns(ctx context.Context, q ListQuery) ([]CIRun, error)
	GetRun(ctx context.Context, ref Ref) (CIRun, error)
	CommitChange(ctx context.Context, cmd ChangeCommand) (ChangeOutcome, error)
	ExchangeGitHubOAuth(ctx context.Context, cmd ExchangeOAuthCommand) (OAuthExchangeResult, error)
	ListOrganizations(ctx context.Context, ref Ref) ([]Organization, error)
	ListRemoteRepositories(ctx context.Context, ref Ref, org string, page ExplorerPage) ([]RemoteRepository, error)
	SyncRepositories(ctx context.Context, cmd SyncRepositoriesCommand) ([]Repository, error)
	ListBranches(ctx context.Context, q BranchQuery) ([]BranchDetail, error)
	GetBranch(ctx context.Context, q BranchQuery) (BranchDetail, error)
	ListCommits(ctx context.Context, q CommitQuery) ([]CommitSummary, error)
	CompareRefs(ctx context.Context, q CompareQuery) (CompareResult, error)
	GetBranchProtection(ctx context.Context, q BranchQuery) (BranchProtection, error)
	IngestWebhook(ctx context.Context, d WebhookDelivery) (WebhookResult, error)
}
