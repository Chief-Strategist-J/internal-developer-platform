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
	"crypto/rand"
	"database/sql"
	"encoding/hex"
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
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
)

const idRandomBytes = 12

type ModuleDeps struct {
	DB                    *sql.DB
	Config                *config.AppConfig
	ResilienceCfg         resilience.ResilienceConfig
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
}

type InfrastructureAsCodeModule struct {
	router     *restv1.InfrastructureAsCodeRouter
	routes     []kernel.Route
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
	out := resolveOutbound(cfg, policy, deps.ResilienceCfg)
	svc := service.NewInfrastructureAsCodeService(service.ServiceDeps{
		Repo: resolveRepository(deps.DB), Engine: out.engine, Pricing: out.pricing, SCM: out.scm, State: out.state, Publish: out.publisher,
		Policy: policy, Now: time.Now, NewID: newID,
	})
	handler := restv1.NewInfrastructureAsCodeHandler(svc, seconds(cfg.IaC.Runtime.SSEPollSeconds))
	router := restv1.NewInfrastructureAsCodeRouter(handler, deps.RBACMiddleware, deps.IdempotencyMiddleware)
	return &InfrastructureAsCodeModule{router: router, routes: router.KernelRoutes(), lifecycles: buildLifecycles(svc, cfg.IaC, out.publisher)}
}

func resolveRepository(pool *sql.DB) ports.RepositoryPort {
	if pool != nil {
		return adapters.NewPostgresRepositoryAdapter(pool)
	}
	return adapters.NewMemoryRepositoryAdapter()
}

func buildLifecycles(svc *service.InfrastructureAsCodeService, cfg config.IaCConfig, pub ports.PublisherPort) []kernel.Lifecycle {
	rt := cfg.Runtime
	var out []kernel.Lifecycle
	if rt.RunnerIntervalSeconds > 0 && rt.SweeperIntervalSeconds > 0 && rt.StepTimeoutSeconds > 0 && rt.ActiveScanLimit > 0 {
		out = append(out, lifecycle.NewRunnerLifecycle(svc, seconds(rt.RunnerIntervalSeconds), seconds(rt.SweeperIntervalSeconds), seconds(rt.StepTimeoutSeconds), rt.ActiveScanLimit))
	}
	if pub != nil && cfg.Outbox.IntervalSeconds > 0 && cfg.Outbox.BatchSize > 0 && cfg.Outbox.TimeoutSeconds > 0 {
		out = append(out, lifecycle.NewOutboxRelayLifecycle(svc, seconds(cfg.Outbox.IntervalSeconds), seconds(cfg.Outbox.TimeoutSeconds), cfg.Outbox.BatchSize))
	}
	return out
}

func resolveOutbound(cfg *config.AppConfig, p contracts.Policy, res resilience.ResilienceConfig) outbound {
	isProd := strings.EqualFold(cfg.Environment, "production")
	ks := cfg.IaC.KillSwitch
	return outbound{
		engine:    resolveEngine(cfg.IaC, p, res, isProd),
		pricing:   resolvePricing(ks.Pricing),
		scm:       resolveSCM(ks.SCM, isProd),
		state:     resolveState(ks.State, isProd),
		publisher: resolvePublisher(cfg.IaC, res),
	}
}

func resolveEngine(cfg config.IaCConfig, p contracts.Policy, res resilience.ResilienceConfig, isProd bool) ports.EnginePort {
	switch {
	case cfg.KillSwitch.Engine:
		return adapters.NewUnconfiguredAdapter("engine kill switch is set")
	case strings.TrimSpace(cfg.Runner.URL) != "" && cfg.Runner.TimeoutSeconds > 0:
		return adapters.NewRunnerHTTPEngineAdapter(cfg.Runner.URL, cfg.Runner.Token, seconds(cfg.Runner.TimeoutSeconds), res)
	case isProd:
		return adapters.NewUnconfiguredAdapter("iac.runner.url or timeout_seconds")
	}
	return adapters.NewFakeEngineAdapter(fakeProfile(p))
}

func fakeProfile(p contracts.Policy) adapters.EngineProfile {
	prof := adapters.EngineProfile{Types: map[string]string{}, Regions: map[string]string{}, KeyLabel: p.CustomerKeyLabel}
	for _, m := range p.Catalog {
		if len(m.AllowedTypes) > 0 {
			prof.Types[m.Name] = m.AllowedTypes[0]
		}
	}
	for cloud, regions := range p.Regions {
		if len(regions) > 0 {
			prof.Regions[cloud] = regions[0]
		}
	}
	return prof
}

func resolvePricing(killed bool) ports.PricingPort {
	if killed {
		return adapters.NewUnconfiguredAdapter("pricing kill switch is set")
	}
	return adapters.NewCatalogPricingAdapter()
}

func resolveSCM(killed, isProd bool) ports.SCMPort {
	if killed || isProd {
		return adapters.NewUnconfiguredAdapter("scm adapter is not configured or its kill switch is set")
	}
	return adapters.NewFakeSCMAdapter()
}

func resolveState(killed, isProd bool) ports.StatePort {
	if killed || isProd {
		return adapters.NewUnconfiguredAdapter("state adapter is not configured or its kill switch is set")
	}
	return adapters.NewFakeStateAdapter()
}

func resolvePublisher(cfg config.IaCConfig, res resilience.ResilienceConfig) ports.PublisherPort {
	if cfg.KillSwitch.Publisher || strings.TrimSpace(cfg.Outbox.PublisherURL) == "" || cfg.Outbox.TimeoutSeconds <= 0 {
		return nil
	}
	return adapters.NewWebhookPublisherAdapter(cfg.Outbox.PublisherURL, cfg.Outbox.PublisherToken, seconds(cfg.Outbox.TimeoutSeconds), res)
}

func (m *InfrastructureAsCodeModule) RegisterRoutes(mux *http.ServeMux) {
	m.router.RegisterRoutes(mux)
}

func (m *InfrastructureAsCodeModule) Name() string {
	return "infrastructure-as-code"
}

func (m *InfrastructureAsCodeModule) Routes() []kernel.Route {
	return m.routes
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
		Engine: c.Engine, Backends: backendsFromConfig(c.StateBackends),
	}
}
