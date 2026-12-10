/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO MANAGEMENT TEST FIXTURES & STUBS

 1. Role:
    - Provides test-only in-memory SLORepositoryPort, stub PrometheusQueryPort, IncidentNotifierPort,
      SLOCRDExporterPort, deterministic ClockPort/IDGeneratorPort, and compliant SLO fixtures.
 2. Invariants:
    - Lives strictly under tests/ and is never compiled into production binaries.
    - Zero inline comments below package declaration; <= 30 non-blank lines and <= 5 params per func.
*/
package tests

import (
	"context"
	"fmt"
	"sync"
	"time"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/features/slo-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/slo-management/internal/infrastructure/ports"
	"internal-developer-platform/src/features/slo-management/internal/service"
	"internal-developer-platform/src/shared/kernel"
)

type memSLORepo struct {
	mu          sync.Mutex
	tenants     map[string]string
	slos        map[string]contracts.SLODefinition
	evaluations map[string][]contracts.SLOEvaluation
	dispatches  map[string]contracts.AlertDispatch
	freezes     map[string]contracts.ErrorBudgetFreeze
	overrides   map[string]contracts.BudgetOverride
	scorecards  map[string]contracts.MonthlyScorecard
	outbox      []contracts.OutboxEvent
}

func newMemSLORepo() *memSLORepo {
	return &memSLORepo{
		tenants:     map[string]string{"tenant-alpha": "ACTIVE"},
		slos:        make(map[string]contracts.SLODefinition),
		evaluations: make(map[string][]contracts.SLOEvaluation),
		dispatches:  make(map[string]contracts.AlertDispatch),
		freezes:     make(map[string]contracts.ErrorBudgetFreeze),
		overrides:   make(map[string]contracts.BudgetOverride),
		scorecards:  make(map[string]contracts.MonthlyScorecard),
	}
}

func (r *memSLORepo) UpsertTenantRef(_ context.Context, tenantID string, status string, _ time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tenants[tenantID] = status
	return nil
}

func (r *memSLORepo) CreateSLODefinitionWithOutbox(_ context.Context, slo contracts.SLODefinition, evt contracts.OutboxEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, cur := range r.slos {
		if cur.TenantID == slo.TenantID && cur.ServiceName == slo.ServiceName && cur.Name == slo.Name {
			return &kernel.PortError{Kind: kernel.PortErrorConflict, Message: "duplicate slo definition"}
		}
	}
	r.slos[slo.TenantID+"|"+slo.ID] = slo
	r.outbox = append(r.outbox, evt)
	return nil
}

func (r *memSLORepo) GetSLODefinitionByID(_ context.Context, tenantID string, id string) (*contracts.SLODefinition, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.slos[tenantID+"|"+id]
	if !ok {
		return nil, &kernel.PortError{Kind: kernel.PortErrorNotFound, Message: "slo definition not found"}
	}
	cp := s
	return &cp, nil
}

func (r *memSLORepo) GetSLODefinitionByService(_ context.Context, tenantID string, serviceName string) (*contracts.SLODefinition, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.slos {
		if s.TenantID == tenantID && s.ServiceName == serviceName && s.Status != contracts.SLOStatusRetired {
			cp := s
			return &cp, nil
		}
	}
	return nil, &kernel.PortError{Kind: kernel.PortErrorNotFound, Message: "slo definition not found for service"}
}

func (r *memSLORepo) ListSLODefinitions(_ context.Context, filter contracts.SLOFilter) ([]contracts.SLODefinition, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]contracts.SLODefinition, 0)
	for _, s := range r.slos {
		if s.TenantID == filter.TenantID && (filter.ServiceName == "" || s.ServiceName == filter.ServiceName) && (filter.Status == "" || s.Status == filter.Status) {
			out = append(out, s)
		}
	}
	return out, nil
}

func (r *memSLORepo) UpdateSLOLifecycleWithOutbox(_ context.Context, slo contracts.SLODefinition, expectedVer int64, evt contracts.OutboxEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := slo.TenantID + "|" + slo.ID
	cur, ok := r.slos[key]
	if !ok || cur.Version != expectedVer {
		return &kernel.PortError{Kind: kernel.PortErrorConflict, Message: "slo version conflict"}
	}
	r.slos[key] = slo
	r.outbox = append(r.outbox, evt)
	return nil
}

func (r *memSLORepo) PersistEvaluationWithFreezeAndOutbox(_ context.Context, in ports.PersistEvaluationInput) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if in.SLOChanged {
		if err := r.applySLOUpdateLocked(in); err != nil {
			return err
		}
	}
	r.applyFreezePlanLocked(in)
	evalKey := in.Evaluation.TenantID + "|" + in.Evaluation.SLOID
	r.evaluations[evalKey] = append(r.evaluations[evalKey], in.Evaluation)
	r.outbox = append(r.outbox, in.OutboxEvents...)
	return nil
}

func (r *memSLORepo) applySLOUpdateLocked(in ports.PersistEvaluationInput) error {
	key := in.SLO.TenantID + "|" + in.SLO.ID
	cur, ok := r.slos[key]
	if !ok || cur.Version != in.ExpectedSLOVer {
		return &kernel.PortError{Kind: kernel.PortErrorConflict, Message: "slo version conflict during evaluation"}
	}
	updated := in.SLO
	updated.Version = in.ExpectedSLOVer + 1
	r.slos[key] = updated
	return nil
}

func (r *memSLORepo) applyFreezePlanLocked(in ports.PersistEvaluationInput) {
	if in.Freeze != nil {
		r.freezes[in.Freeze.TenantID+"|"+in.Freeze.ID] = *in.Freeze
	}
	if in.RecoverFreezeID != "" {
		fKey := in.Evaluation.TenantID + "|" + in.RecoverFreezeID
		if frz, ok := r.freezes[fKey]; ok && frz.Version == in.RecoverFreezeVer {
			now := in.Evaluation.CreatedAt
			frz.Status, frz.RecoveredAt, frz.Version = contracts.FreezeStatusRecovered, &now, frz.Version+1
			r.freezes[fKey] = frz
		}
	}
}

func (r *memSLORepo) GetLatestEvaluationBySLO(_ context.Context, tenantID string, sloID string) (*contracts.SLOEvaluation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	list := r.evaluations[tenantID+"|"+sloID]
	if len(list) == 0 {
		return nil, &kernel.PortError{Kind: kernel.PortErrorNotFound, Message: "no evaluations found"}
	}
	cp := list[len(list)-1]
	return &cp, nil
}

func (r *memSLORepo) CreateAlertDispatchIntent(_ context.Context, d contracts.AlertDispatch) (*contracts.AlertDispatch, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, cur := range r.dispatches {
		if cur.TenantID == d.TenantID && cur.IdempotencyKey == d.IdempotencyKey {
			cp := cur
			return &cp, nil
		}
	}
	r.dispatches[d.TenantID+"|"+d.ID] = d
	cp := d
	return &cp, nil
}

func (r *memSLORepo) UpdateAlertDispatchWithOutbox(_ context.Context, d contracts.AlertDispatch, expectedVer int64, evt *contracts.OutboxEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := d.TenantID + "|" + d.ID
	cur, ok := r.dispatches[key]
	if !ok || cur.Version != expectedVer {
		return &kernel.PortError{Kind: kernel.PortErrorConflict, Message: "alert dispatch version conflict"}
	}
	r.dispatches[key] = d
	if evt != nil {
		r.outbox = append(r.outbox, *evt)
	}
	return nil
}

func (r *memSLORepo) GetActiveFreezeBySLO(_ context.Context, tenantID string, sloID string) (*contracts.ErrorBudgetFreeze, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, frz := range r.freezes {
		if frz.TenantID == tenantID && frz.SLOID == sloID && frz.Status == contracts.FreezeStatusActive {
			cp := frz
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *memSLORepo) CreateOverrideWithOutbox(_ context.Context, ov contracts.BudgetOverride, evt contracts.OutboxEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.overrides[ov.TenantID+"|"+ov.ID] = ov
	r.outbox = append(r.outbox, evt)
	return nil
}

func (r *memSLORepo) GetOverrideByID(_ context.Context, tenantID string, id string) (*contracts.BudgetOverride, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ov, ok := r.overrides[tenantID+"|"+id]
	if !ok {
		return nil, &kernel.PortError{Kind: kernel.PortErrorNotFound, Message: "override not found"}
	}
	cp := ov
	return &cp, nil
}

func (r *memSLORepo) GetOverrideByTokenHash(_ context.Context, tenantID string, tokenHash string) (*contracts.BudgetOverride, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, ov := range r.overrides {
		if ov.TenantID == tenantID && ov.OverrideTokenHash == tokenHash {
			cp := ov
			return &cp, nil
		}
	}
	return nil, &kernel.PortError{Kind: kernel.PortErrorNotFound, Message: "override token not found"}
}

func (r *memSLORepo) ConsumeOverrideWithOutbox(_ context.Context, ov contracts.BudgetOverride, expectedVer int64, _ time.Time, evt contracts.OutboxEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := ov.TenantID + "|" + ov.ID
	cur, ok := r.overrides[key]
	if !ok || cur.Version != expectedVer || cur.Status != contracts.OverrideStatusActive {
		return &kernel.PortError{Kind: kernel.PortErrorConflict, Message: "override already consumed or version conflict"}
	}
	r.overrides[key] = ov
	r.outbox = append(r.outbox, evt)
	return nil
}

func (r *memSLORepo) UpdateOverrideStatusWithOutbox(_ context.Context, ov contracts.BudgetOverride, expectedVer int64, evt contracts.OutboxEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := ov.TenantID + "|" + ov.ID
	cur, ok := r.overrides[key]
	if !ok || cur.Version != expectedVer {
		return &kernel.PortError{Kind: kernel.PortErrorConflict, Message: "override version conflict"}
	}
	r.overrides[key] = ov
	r.outbox = append(r.outbox, evt)
	return nil
}

func (r *memSLORepo) SaveMonthlyScorecardWithOutbox(_ context.Context, sc contracts.MonthlyScorecard, evt contracts.OutboxEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := sc.TenantID + "|" + sc.PeriodMonth
	if _, exists := r.scorecards[key]; exists {
		return &kernel.PortError{Kind: kernel.PortErrorConflict, Message: "scorecard already generated for period"}
	}
	r.scorecards[key] = sc
	r.outbox = append(r.outbox, evt)
	return nil
}

func (r *memSLORepo) ListMonthlyScorecards(_ context.Context, filter contracts.ScorecardFilter) ([]contracts.MonthlyScorecard, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]contracts.MonthlyScorecard, 0)
	for _, sc := range r.scorecards {
		if sc.TenantID == filter.TenantID {
			out = append(out, sc)
		}
	}
	return out, nil
}

type stubPromQLPort struct {
	mu     sync.Mutex
	sample contracts.SLIMetricSample
	err    error
	calls  int
}

func (s *stubPromQLPort) QuerySLIMetrics(_ context.Context, _ ports.PromQLSampleInput) (contracts.SLIMetricSample, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	if s.err != nil {
		return contracts.SLIMetricSample{}, s.err
	}
	return s.sample, nil
}

type stubNotifierPort struct {
	mu    sync.Mutex
	calls []ports.DispatchAlertInput
	res   ports.DispatchAlertResult
	err   error
}

func (s *stubNotifierPort) DispatchAlert(_ context.Context, in ports.DispatchAlertInput) (ports.DispatchAlertResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, in)
	if s.err != nil {
		return s.res, s.err
	}
	if s.res.Status != "" {
		return s.res, nil
	}
	return ports.DispatchAlertResult{Status: contracts.DispatchStatusDispatched, ExternalRef: "ext-" + in.IdempotencyKey}, nil
}

type stubClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *stubClock) NowUTC() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *stubClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type seqIDGen struct {
	n int
}

func (g *seqIDGen) NewUUID() string {
	g.n++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", g.n)
}

func (g *seqIDGen) NewPublicID(prefix string) string {
	g.n++
	return fmt.Sprintf("%s_%012d", prefix, g.n)
}

func (g *seqIDGen) NewOpaqueToken() string {
	g.n++
	return fmt.Sprintf("ovr_tok_secret_%012d", g.n)
}

func int64Ptr(v int64) *int64 {
	return &v
}

func testPolicyConfig() contracts.SLOPolicyConfig {
	return contracts.SLOPolicyConfig{
		EvalIntervalSeconds:       60,
		MinTrafficFloor:           100,
		MinAbsoluteErrorCount:     5,
		FreezeThresholdPpm:        int64Ptr(0),
		AutoRecoveryHysteresisPpm: int64Ptr(50000),
		OverrideMaxTTLSeconds:     86400,
		Critical:                  contracts.BurnWindowRule{BurnRateMilli: 14400, LongWindowSeconds: 3600, ShortWindowSeconds: 300},
		Severe:                    contracts.BurnWindowRule{BurnRateMilli: 6000, LongWindowSeconds: 21600, ShortWindowSeconds: 1800},
		Slow:                      contracts.BurnWindowRule{BurnRateMilli: 1000, LongWindowSeconds: 259200, ShortWindowSeconds: 21600},
		DefaultPageLimit:          50,
		MaxPageLimit:              100,
		DefaultFreezeMode:         contracts.FreezeModeEnforce,
		AllowedApproverRoles:      []string{"VP_ENGINEERING", "DIRECTOR"},
	}
}

func compliantSLODefinition() contracts.SLODefinition {
	return contracts.SLODefinition{
		TenantID:              "tenant-alpha",
		ServiceName:           "checkout-api",
		Namespace:             "checkout-prod",
		OwnerGroup:            "payments-team",
		Name:                  "http-availability",
		SLIKind:               contracts.SLIKindAvailability,
		TargetPpm:             999000,
		WindowDays:            30,
		GoodEventsQuery:       `http_requests_total{service="checkout-api",status!~"5.."}`,
		TotalEventsQuery:      `http_requests_total{service="checkout-api"}`,
		LatencyThresholdMs:    0,
		MinTrafficFloor:       100,
		MinAbsoluteErrorCount: 5,
		FreezeMode:            contracts.FreezeModeEnforce,
		CRDFamily:             contracts.CRDFamilySloth,
	}
}

type sloTestHarness struct {
	repo     *memSLORepo
	prom     *stubPromQLPort
	notifier *stubNotifierPort
	clock    *stubClock
	svc      *service.SLOManagementService
}

func newSLOTestHarness(t interface{ Fatal(...any) }) *sloTestHarness {
	repo := newMemSLORepo()
	prom := &stubPromQLPort{sample: contracts.SLIMetricSample{
		TotalRequests: 10000, ConsumedErrors: 2,
		Long1hBurnMilli: 200, Short5mBurnMilli: 200,
		EvaluatedAt: time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC),
	}}
	notifier := &stubNotifierPort{}
	clock := &stubClock{now: time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)}
	svc, err := service.NewSLOManagementService(service.ServiceDeps{
		Repo: repo, PromQL: prom, Notifier: notifier,
		CRDExporter: adapters.NewKubernetesSlothPyrraCRDAdapter(),
		Clock:       clock, IDGen: &seqIDGen{}, PolicyConfig: testPolicyConfig(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return &sloTestHarness{repo: repo, prom: prom, notifier: notifier, clock: clock, svc: svc}
}
