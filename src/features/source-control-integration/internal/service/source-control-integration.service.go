/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL INTEGRATION SERVICE (V.3 role 06, OT-01, DM-102, H-81)

 1. Role:
    - Orchestrates validate, decide, call the provider port and persist; every state change appends its audit event in the same unit of work.
 2. Invariants:
    - Provider calls happen outside database transactions; the write transaction re-checks state under a row lock.
    - The service never retries: retries belong to the adapter; unknown outcomes are resolved by a lookup keyed by the ledger key.
    - Every vendor write reserves an operation_ledger row (key <parent>:v:<integration>:<ordinal>, params digest) before the call.
    - Ids and clock are injected; no env, time package or goroutines. Zero inline comments below this header.
*/
package service

import (
	"context"
	"errors"
	"fmt"
	"go.opentelemetry.io/otel/attribute"
	"internal-developer-platform/src/shared/snapshot"
	"strings"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

type Deps struct {
	Repo      ports.Repository
	Providers ports.ProviderRegistry
	GitExec   ports.LocalGitExecutor
	Secrets   ports.SecretStore
	Guard     ports.NetworkGuard
	Publisher ports.EventPublisher
	Notifier  ports.ChangeNotifier
	Trees     ports.TreeCache
	Runtime   contracts.Runtime
	Config    contracts.Config
	Snapshots snapshot.Policy
}

type SourceControlService struct {
	repo      ports.Repository
	providers ports.ProviderRegistry
	gitExec   ports.LocalGitExecutor
	secrets   ports.SecretStore
	guard     ports.NetworkGuard
	publisher ports.EventPublisher
	notifier  ports.ChangeNotifier
	rt        contracts.Runtime
	cfg       contracts.Config
	snapshots snapshot.Policy
	trees     ports.TreeCache
}

func NewSourceControlService(d Deps) *SourceControlService {
	return &SourceControlService{
		snapshots: d.Snapshots, trees: d.Trees,
		repo: d.Repo, providers: d.Providers, gitExec: d.GitExec, secrets: d.Secrets, guard: d.Guard,
		publisher: d.Publisher, notifier: d.Notifier, rt: d.Runtime, cfg: d.Config,
	}
}

func (s *SourceControlService) observe(ctx context.Context, op string, fn func(context.Context) error) error {
	return contracts.ToPortError(instrument.HelperSpan(ctx, contracts.SpanServicePrefix+op, func(ctx context.Context) error {
		err := fn(ctx)
		return instrument.Originate(contracts.ErrorType(err), err)
	}))
}

func (s *SourceControlService) decide(ctx context.Context, name string, fn func() error) error {
	return instrument.HelperSpan(ctx, name, func(context.Context) error {
		err := fn()
		return instrument.Originate(contracts.ErrorType(err), err)
	})
}

func (s *SourceControlService) check(ctx context.Context, name string, fn func() bool) (ok bool) {
	if err := instrument.HelperSpan(ctx, name, func(context.Context) error {
		ok = fn()
		return nil
	}); err != nil {
		return false
	}
	return ok
}

func (s *SourceControlService) machineStep(ctx context.Context, name, from, to string, move func(string, string) (string, error)) (next string, err error) {
	err = instrument.HelperSpan(ctx, name, func(ctx context.Context) error {
		instrument.AddEvent(ctx, contracts.EventStateTransition, attribute.String("from", from), attribute.String("to", to))
		var moveErr error
		next, moveErr = move(from, to)
		return instrument.Originate(contracts.ErrorType(moveErr), moveErr)
	})
	return next, err
}

func (s *SourceControlService) resolveSecret(ctx context.Context, tenantID, ref string) (value contracts.Credential, err error) {
	err = instrument.HelperSpan(ctx, contracts.SpanPortPrefix+"secrets.resolve", func(ctx context.Context) error {
		var resolveErr error
		value, resolveErr = s.secrets.Resolve(ctx, tenantID, ref)
		return originateSecret(resolveErr)
	})
	return value, err
}

func (s *SourceControlService) storeSecret(ctx context.Context, tenantID, name string, value contracts.Credential) (ref string, err error) {
	err = instrument.HelperSpan(ctx, contracts.SpanPortPrefix+"secrets.store", func(ctx context.Context) error {
		var storeErr error
		ref, storeErr = s.secrets.Store(ctx, tenantID, name, value)
		return originateSecret(storeErr)
	})
	return ref, err
}

func originateSecret(err error) error {
	if err == nil {
		return nil
	}
	cause := fmt.Errorf("%w: %w", contracts.ErrSecretUnresolved, err)
	if de, ok := contracts.AsDomainError(contracts.ErrSecretUnresolved); ok && permanentSecretFailure(err) {
		cause = fmt.Errorf("%w: %w: %v", contracts.ErrSecretUnresolved, sharederrors.NewRuleViolationError(de.Rule, de.Message), err)
	}
	return instrument.Originate(contracts.ErrorType(contracts.ErrSecretUnresolved), cause)
}

func permanentSecretFailure(err error) bool {
	if sharederrors.IsNotFoundError(err) {
		return true
	}
	var port *kernel.PortError
	return errors.As(err, &port) && (port.Kind == kernel.PortErrorNotFound || port.Kind == kernel.PortErrorInvalid || port.Kind == kernel.PortErrorRejected)
}

type auditRecord struct {
	eventType     string
	tenantID      string
	aggregateType string
	aggregateID   string
	payload       contracts.AuditPayload
}

func (s *SourceControlService) audit(ctx context.Context, r auditRecord) error {
	id, err := s.rt.IDs.NewID()
	if err != nil {
		return err
	}
	carrier := map[string]string{}
	instrument.InjectMap(ctx, carrier)
	if r.payload.Outcome == "" {
		r.payload.Outcome = contracts.OutcomeSuccess
	}
	return s.repo.AppendEvent(ctx, contracts.OutboxEvent{
		ID: id, TenantID: r.tenantID, AggregateType: r.aggregateType, AggregateID: r.aggregateID,
		Type: r.eventType, Payload: r.payload, OccurredAt: s.rt.Clock.Now(),
		Headers: contracts.EventHeaders{SchemaVersion: contracts.SchemaVersion, Traceparent: carrier[contracts.TraceparentHeader]},
	})
}

func (s *SourceControlService) newID(prefix string) (id, public string, err error) {
	id, err = s.rt.IDs.NewID()
	return id, prefix + strings.ReplaceAll(id, "-", ""), err
}

func (s *SourceControlService) outbound() error {
	if s.cfg.KillSwitch {
		return contracts.ErrKillSwitch
	}
	return nil
}

func (s *SourceControlService) bounded(ctx context.Context, seconds int) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, contracts.Seconds(seconds))
}

func (s *SourceControlService) spec(kind string) (contracts.ProviderSpec, error) {
	spec, ok := s.cfg.Provider(kind)
	if !ok {
		return spec, contracts.ErrUnsupportedProvider
	}
	return spec, nil
}

func (s *SourceControlService) provider(kind string) (ports.GitProvider, error) {
	adapter, ok := s.providers.Provider(kind)
	if !ok {
		return nil, contracts.ErrUnsupportedProvider
	}
	return adapter, nil
}

func (s *SourceControlService) credentials(ctx context.Context, conn contracts.Connection) (map[string]contracts.Credential, error) {
	out := make(map[string]contracts.Credential, len(conn.CredentialRefs))
	for key, ref := range conn.CredentialRefs {
		value, err := s.resolveSecret(ctx, conn.TenantID, ref)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		if value.Empty() {
			return nil, fmt.Errorf("%w: %s", contracts.ErrSecretUnresolved, key)
		}
		out[key] = value
	}
	return out, nil
}

func (s *SourceControlService) target(ctx context.Context, conn contracts.Connection) (contracts.ProviderTarget, error) {
	spec, err := s.spec(conn.Provider)
	if err != nil {
		return contracts.ProviderTarget{}, err
	}
	creds, err := s.credentials(ctx, conn)
	if err != nil {
		return contracts.ProviderTarget{}, err
	}
	ca, err := s.caBundle(ctx, conn)
	if err != nil {
		return contracts.ProviderTarget{}, err
	}
	return contracts.ProviderTarget{
		CAPEM: ca, Spec: spec, BaseURL: conn.BaseURL, AuthScheme: conn.AuthScheme, Credentials: creds,
		Hosts: rules.AllowedHostsFor(spec, s.cfg.HostsFor(conn.TenantID)), ConnectionID: conn.PublicID, TenantID: conn.TenantID,
		CABundleRef: conn.CABundleRef,
	}, nil
}

func (s *SourceControlService) loadConnection(ctx context.Context, tenantID, publicID string) (conn contracts.Connection, err error) {
	err = s.repo.RunTenant(ctx, tenantID, func(ctx context.Context) (e error) {
		conn, e = s.repo.GetConnection(ctx, tenantID, publicID)
		return e
	})
	return conn, err
}

func (s *SourceControlService) lockUsable(ctx context.Context, tenantID, publicID string) (contracts.Connection, error) {
	conn, err := s.repo.GetConnection(ctx, tenantID, publicID)
	if err != nil {
		return conn, err
	}
	if !conn.Usable() {
		return conn, contracts.ErrConnectionInactive
	}
	return conn, nil
}

func checkVersion(current, expected int64) error {
	if expected != current {
		return contracts.ErrVersionConflict
	}
	return nil
}

func (s *SourceControlService) caBundle(ctx context.Context, conn contracts.Connection) (contracts.Credential, error) {
	if conn.CABundleRef == "" {
		return contracts.Credential{}, nil
	}
	pem, err := s.resolveSecret(ctx, conn.TenantID, conn.CABundleRef)
	if err != nil {
		return pem, fmt.Errorf("ca bundle: %w", err)
	}
	return pem, nil
}
