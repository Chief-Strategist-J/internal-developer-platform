/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE MODULE COMPOSITION ROOT (V.3 role 15, L-02, G-11)

1. Purpose:
   - Assembles the service, repository, engine/pricing/scm/state/publisher adapters, router and lifecycles from the centralized
     config (cfg.iac.*) and implements kernel.Module.
2. Invariants:
   - Kill switches are read here once and wired to EVERY outbound adapter (a set switch installs the fail-closed adapter).
   - Production never receives a fake adapter: an unconfigured dependency becomes the fail-closed adapter (503 + Retry-After).
   - The outbox relay lifecycle exists only when a real publisher is configured, so nothing is marked published without one.
   - Zero goroutines, tickers or connections started inside BuildModule (G-11); zero inline comments below this header.
*/

package infrastructureascode

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"

	restv1 "internal-developer-platform/src/features/infrastructure-as-code/internal/api/rest/v1"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/ports"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/service"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/types"
)

const idRandomBytes = 12

type ModuleDeps struct {
	DB                    *sql.DB
	SCMTargets            ports.SCMTargetPort
	Config                *config.AppConfig
	ResilienceCfg         resilience.ResilienceConfig
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
	ConnectorSecrets      ports.ConnectorSecretPort
}

type InfrastructureAsCodeModule struct {
	svc        *service.InfrastructureAsCodeService
	router     *restv1.InfrastructureAsCodeRouter
	lifecycles []kernel.Lifecycle
}

type outbound struct {
	engine    ports.EnginePort
	pricing   ports.PricingPort
	scm       ports.SCMPort
	state     ports.StatePort
	publisher ports.PublisherPort
}

func newID(prefix string) string {
	buf := make([]byte, idRandomBytes)
	_, _ = rand.Read(buf)
	return prefix + hex.EncodeToString(buf)
}

func seconds(n int) time.Duration {
	return time.Duration(n) * time.Second
}

func BuildModule(deps ModuleDeps) *InfrastructureAsCodeModule {
	cfg := deps.Config
	if cfg == nil {
		cfg = &config.AppConfig{}
	}
	policy := policyFromConfig(cfg.IaC)
	out := resolveOutbound(cfg, deps.SCMTargets, deps.ResilienceCfg)
	pgRepo := adapters.NewPostgresRepositoryAdapter(deps.DB)
	svc := service.NewInfrastructureAsCodeService(service.ServiceDeps{
		Repo: pgRepo, ProgRepo: pgRepo, Engine: out.engine, Pricing: out.pricing,
		SCM: out.scm, State: out.state, Publish: out.publisher,
		Policy: policy, Now: time.Now, NewID: newID,
		ConnVerifier: resolveConnectors(cfg, deps.ConnectorSecrets, deps.ResilienceCfg),
		Access:       pgRepo, Secrets: deps.ConnectorSecrets, Setup: setupGaps(cfg.IaC, out),
	})
	handler := restv1.NewInfrastructureAsCodeHandler(svc, seconds(cfg.IaC.Runtime.SSEPollSeconds))
	router := restv1.NewInfrastructureAsCodeRouter(handler, deps.RBACMiddleware, deps.IdempotencyMiddleware)
	return &InfrastructureAsCodeModule{svc: svc, router: router, lifecycles: buildLifecycles(deps.DB, svc, cfg.IaC, out.publisher)}
}

func (m *InfrastructureAsCodeModule) CloudSession(ctx context.Context, tenantID, connectionID string) (CloudSession, error) {
	return m.svc.CloudSession(ctx, tenantID, connectionID)
}

func (m *InfrastructureAsCodeModule) PlanBridge() TerraformPlanBridgeProvider {
	return &iacPlanBridge{svc: m.svc}
}

func (m *InfrastructureAsCodeModule) SetPlanPolicyCheckBridge(b TFPolicyCheckBridge) {
	if m == nil || m.svc == nil || b == nil {
		return
	}
	m.svc.SetPlanPolicyCheckPort(b)
}

type iacPlanBridge struct {
	svc *service.InfrastructureAsCodeService
}

func (b *iacPlanBridge) GetPlanForPolicyCheck(ctx context.Context, tenantID, planID string) (PlanBridgeSummary, error) {
	plan, ch, err := b.svc.GetTerraformPlanForBridge(ctx, tenantID, planID)
	if err != nil {
		return PlanBridgeSummary{}, err
	}
	out := PlanBridgeSummary{
		PlanID: plan.PlanID, WorkspaceID: plan.WorkspaceID, TenantID: plan.TenantID,
		Expired:    !plan.ExpiresAt.IsZero() && time.Now().UTC().After(plan.ExpiresAt),
		Superseded: plan.Status == "SUPERSEDED" || plan.SupersededByPlanID != "",
		Changes:    make([]PlanChangeSummary, 0, len(ch)),
	}
	for _, item := range ch {
		out.Changes = append(out.Changes, PlanChangeSummary{
			Address: item.Address, ResourceType: item.ResourceType, Action: item.Action, Attributes: stringifyAttrs(item.Attributes),
		})
	}
	return out, nil
}

func stringifyAttrs(in map[string]any) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = fmt.Sprint(v)
	}
	return out
}

func setupGaps(cfg config.IaCConfig, out outbound) []string {
	var gaps []string
	if _, off := out.engine.(*adapters.UnconfiguredAdapter); off {
		fix := "set IAC_RUNNER_URL and IAC_RUNNER_TOKEN on the API server to a Terraform runner service."
		if cfg.KillSwitch.Engine {
			fix = "turn off the engine kill switch."
		}
		gaps = append(gaps, "No plan or apply can run: the platform operator must "+fix)
	}
	if _, off := out.scm.(*adapters.UnconfiguredAdapter); off {
		fix := "set iac.stack_file_name in config/default.yaml."
		if cfg.KillSwitch.SCM {
			fix = "turn off the source control kill switch."
		}
		gaps = append(gaps, "Runs cannot commit their configuration to Git: the platform operator must "+fix)
	}
	if _, off := out.state.(*adapters.UnconfiguredAdapter); off {
		gaps = append(gaps, "An apply cannot be confirmed: no Terraform state reader exists in this release.")
	}
	return gaps
}

func resolveConnectors(cfg *config.AppConfig, secrets ports.ConnectorSecretPort, res resilience.ResilienceConfig) ports.CloudConnectionVerifierPort {
	c := cfg.IaC.Connectors
	if !c.Enabled || secrets == nil || c.Validate() != nil {
		return nil
	}
	timeout := seconds(c.RequestTimeoutSeconds)
	return adapters.NewConnectorAdapter(adapters.ConnectorSettings{
		TokenDir:  c.IdentityTokenDir,
		AWSSTSURL: cfg.AWS.STSEndpoint, AWSSessionSeconds: cfg.AWS.SessionMaxSeconds,
		GCPSTSURL: c.GCPSTSURL, GCPIAMCredentialsURL: c.GCPIAMCredentialsURL,
		AzureLoginURL: c.AzureLoginURL, AzureManagementURL: c.AzureManagementURL, AzureManagementAPIVersion: c.AzureManagementAPIVersion,
		MaxResponseBytes: c.MaxResponseBytes, Client: resilience.NewGuardedHTTPClient(timeout, nil),
		HTTPTimeout: timeout, HTTPPrivateRanges: c.HTTPAllowedPrivateCIDRs,
	}, secrets, res)
}

func resolveRepository(pool *sql.DB) ports.RepositoryPort {
	return adapters.NewPostgresRepositoryAdapter(pool)
}

func buildLifecycles(pool *sql.DB, svc *service.InfrastructureAsCodeService, cfg config.IaCConfig, pub ports.PublisherPort) []kernel.Lifecycle {
	rt := cfg.Runtime
	var out []kernel.Lifecycle
	if rt.RunnerIntervalSeconds > 0 && rt.SweeperIntervalSeconds > 0 && rt.StepTimeoutSeconds > 0 && rt.ActiveScanLimit > 0 {
		runner := lifecycle.NewRunnerLifecycle(svc, seconds(rt.RunnerIntervalSeconds), seconds(rt.SweeperIntervalSeconds), seconds(rt.StepTimeoutSeconds), rt.ActiveScanLimit)
		runner.SetExclusive(db.NewExclusive(pool, runner.Name()))
		out = append(out, runner)
	}
	if pub != nil && cfg.Outbox.IntervalSeconds > 0 && cfg.Outbox.BatchSize > 0 && cfg.Outbox.TimeoutSeconds > 0 {
		out = append(out, lifecycle.NewOutboxRelayLifecycle(svc, seconds(cfg.Outbox.IntervalSeconds), seconds(cfg.Outbox.TimeoutSeconds), cfg.Outbox.BatchSize))
	}
	return out
}

func resolveOutbound(cfg *config.AppConfig, targets ports.SCMTargetPort, res resilience.ResilienceConfig) outbound {
	ks := cfg.IaC.KillSwitch
	return outbound{
		engine:    resolveEngine(cfg.IaC, res),
		pricing:   resolvePricing(ks.Pricing),
		scm:       resolveSCM(cfg.IaC, targets, res),
		state:     resolveState(),
		publisher: resolvePublisher(cfg.IaC, res),
	}
}

func withIaCKillKey(res resilience.ResilienceConfig, key string) resilience.ResilienceConfig {
	if res.IntegrationID == "" {
		res.IntegrationID = key
	}
	if res.KillSwitchKey == "" {
		res.KillSwitchKey = key
	}
	return res
}

func resolveEngine(cfg config.IaCConfig, res resilience.ResilienceConfig) ports.EnginePort {
	switch {
	case cfg.KillSwitch.Engine:
		return adapters.NewUnconfiguredAdapter("engine kill switch is set")
	case strings.TrimSpace(cfg.Runner.URL) != "" && cfg.Runner.TimeoutSeconds > 0:
		return adapters.NewRunnerHTTPEngineAdapter(cfg.Runner.URL, cfg.Runner.Token, seconds(cfg.Runner.TimeoutSeconds), withIaCKillKey(res, "iac-runner"))
	}
	return adapters.NewUnconfiguredAdapter("iac.runner.url or timeout_seconds")
}

func resolvePricing(killed bool) ports.PricingPort {
	if killed {
		return adapters.NewUnconfiguredAdapter("pricing kill switch is set")
	}
	return adapters.NewCatalogPricingAdapter()
}

func resolveSCM(cfg config.IaCConfig, targets ports.SCMTargetPort, res resilience.ResilienceConfig) ports.SCMPort {
	switch {
	case cfg.KillSwitch.SCM:
		return adapters.NewUnconfiguredAdapter("scm kill switch is set")
	case targets == nil || strings.TrimSpace(cfg.StackFileName) == "":
		return adapters.NewUnconfiguredAdapter("source-control targets or iac.stack_file_name")
	}
	return adapters.NewTenantSCMAdapter(targets, adapters.SCMLayout{RootPath: cfg.StackRootPath, FileName: cfg.StackFileName}, withIaCKillKey(res, "iac-scm"))
}

func resolveState() ports.StatePort {
	return adapters.NewUnconfiguredAdapter("state adapter is not configured or its kill switch is set")
}

func resolvePublisher(cfg config.IaCConfig, res resilience.ResilienceConfig) ports.PublisherPort {
	if cfg.KillSwitch.Publisher || strings.TrimSpace(cfg.Outbox.PublisherURL) == "" || cfg.Outbox.TimeoutSeconds <= 0 {
		return nil
	}
	return adapters.NewWebhookPublisherAdapter(cfg.Outbox.PublisherURL, cfg.Outbox.PublisherToken, seconds(cfg.Outbox.TimeoutSeconds), withIaCKillKey(res, "iac-publisher"))
}

func (m *InfrastructureAsCodeModule) RegisterRoutes(mux *http.ServeMux) {
	m.router.RegisterRoutes(mux)
}

func (m *InfrastructureAsCodeModule) Name() string {
	return "infrastructure-as-code"
}

func (m *InfrastructureAsCodeModule) Lifecycles() []kernel.Lifecycle {
	return m.lifecycles
}

func (m *InfrastructureAsCodeModule) EventHandlers() []kernel.EventHandler {
	return nil
}

func (m *InfrastructureAsCodeModule) Provides() []string {
	return []string{"infrastructure-as-code"}
}

func catalogFromConfig(items []config.IaCModuleConfig) []contracts.Module {
	out := make([]contracts.Module, 0, len(items))
	for _, it := range items {
		m := contracts.Module{Name: it.Name, Version: it.Version, Status: it.Status, StackKind: it.StackKind, DataBearing: it.DataBearing, SpotTolerant: it.Tolerant, Clouds: it.Clouds, AllowedTypes: it.AllowedTypes, Engine: it.Engine}
		for _, in := range it.Inputs {
			m.Inputs = append(m.Inputs, contracts.InputSpec{Name: in.Name, Type: in.Type, Required: in.Required, Enum: in.Enum})
		}
		for _, sc := range it.SizeClasses {
			m.SizeClasses = append(m.SizeClasses, contracts.SizeClass{Name: sc.Name, Prices: sc.Prices})
		}
		out = append(out, m)
	}
	return out
}

func backendsFromConfig(items map[string]config.IaCBackendConfig) map[string]contracts.Backend {
	out := map[string]contracts.Backend{}
	for cloud, b := range items {
		out[cloud] = contracts.Backend{Type: b.Type, Bucket: b.Bucket, KeyRoot: b.KeyRoot, KMSKey: b.KMSKey, Lock: b.Lock}
	}
	return out
}

func policyFromConfig(c config.IaCConfig) contracts.Policy {
	pc, ap := c.Policy, c.Approvals
	return contracts.Policy{
		Catalog: catalogFromConfig(c.Catalog), EnvClasses: c.EnvClasses, Regions: c.Regions, Flows: c.Flows, TTLHours: c.TTLHours,
		RequiredTags: pc.RequiredTags, EncryptedTypes: pc.EncryptedTypes, DataTypes: pc.DataTypes, PrimitiveRoles: pc.PrimitiveRoles,
		AdminPolicies: pc.AdminPolicies, OpenCIDRs: pc.OpenCIDRs, ProtectedInputs: pc.ProtectedInputs, IAMTypes: pc.IAMTypes,
		WildcardTokens: pc.WildcardTokens, CustomerKeyLabel: pc.CustomerKeyLabel,
		TenantOwnerRole: ap.TenantOwnerRole, BudgetRole: ap.BudgetRole, DataOwnerRole: ap.DataOwnerRole, SecurityRole: ap.SecurityRole,
		SettingsRole: ap.SettingsAdminRole, NormalSelf: ap.NormalSelfApprove, DataApprovers: ap.DataApproverMinimum,
		ChangeThreshold: c.Cost.ChangeThresholdUSD, DefaultBudget: c.Cost.DefaultBudgetUSD, WarnRatio: c.Cost.WarnRatio,
		BlockExhausted: c.Cost.BlockWhenExhausted, EgressPerGB: c.Cost.EgressUSDPerGB, SpotClasses: c.Cost.SpotEnvClasses,
		PlanMaxAge: seconds(c.Plan.MaxAgeSeconds), ApprovalTimeout: seconds(c.Plan.ApprovalTimeoutSeconds), LockMaxAge: seconds(c.LockMaxAge),
		DriftInterval: seconds(c.Drift.IntervalSeconds), DriftSLA: seconds(c.Drift.SLASeconds), DriftSecuritySLA: seconds(c.Drift.SecuritySLASeconds),
		StateMaxDrop: c.StateMaxDrop, SessionMax: seconds(c.AWSSessionMax), PerCloudLimit: c.Runtime.PerCloudConcurrency,
		RoleTemplate: c.Identity.RoleTemplate, AccountTemplate: c.Identity.ServiceAccountTemplate, AWSAudience: c.Identity.AWSAudience,
		Engine: c.Engine, TerraformVersion: c.TerraformVersion, Backends: backendsFromConfig(c.StateBackends),
	}
}

func (m *InfrastructureAsCodeModule) Ownership() types.OwnershipSource { return m.svc }
