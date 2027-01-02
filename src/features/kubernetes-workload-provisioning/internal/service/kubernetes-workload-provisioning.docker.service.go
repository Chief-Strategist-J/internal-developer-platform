/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DOCKER HOST SERVICE (V.3 role 06)

 1. Role:
    - Orchestrates the Docker host registry (register, list, get, update, delete, connect) and read-only engine views (info, version, stats, events).
    - Container, network, volume and image operations live in the sibling service files and share the helpers declared here.
 2. Invariants:
    - Fails closed: unconfigured feature, unknown host or a host that is not CONNECTED never reaches the engine (503 / 404 / 409).
    - Host credentials are resolved through the secrets port per call and never stored, logged or returned.
    - Registry changes commit their domain event in the same transaction; engine-side events are emitted through the outbox with bounded retries.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sort"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type DockerService struct {
	hosts     ports.DockerHostStorePort
	engine    ports.DockerEnginePort
	secrets   ports.DockerSecretPort
	events    ports.ClusterEventPort
	admission ports.DockerImageAdmissionPort
	approvals ports.DockerVolumeApprovalPort
	settings  ports.DockerSettingsStorePort
	params    contracts.DockerParams
	now       func() time.Time
}

func NewDockerService(hosts ports.DockerHostStorePort, engine ports.DockerEnginePort, params contracts.DockerParams) *DockerService {
	return &DockerService{hosts: hosts, engine: engine, params: params}
}

func (s *DockerService) currentTime() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Time{}
}

func (s *DockerService) WithSecrets(p ports.DockerSecretPort) *DockerService { s.secrets = p; return s }

func (s *DockerService) WithEventPort(p ports.ClusterEventPort) *DockerService {
	s.events = p
	return s
}

func (s *DockerService) WithImageAdmission(p ports.DockerImageAdmissionPort) *DockerService {
	s.admission = p
	return s
}

func (s *DockerService) WithVolumeApproval(p ports.DockerVolumeApprovalPort) *DockerService {
	s.approvals = p
	return s
}

func (s *DockerService) WithSettings(p ports.DockerSettingsStorePort) *DockerService {
	s.settings = p
	return s
}

func (s *DockerService) WithClock(now func() time.Time) *DockerService { s.now = now; return s }

func (s *DockerService) ready() error {
	if !s.params.Enabled || s.hosts == nil || s.engine == nil {
		return sharedErrors.NewDownstreamUnavailableError("docker host API is disabled or incomplete in server configuration (kubernetes.docker)")
	}
	return nil
}

func dockerTrace[T any](ctx context.Context, op, hostID string, fn func(context.Context) (T, error)) (T, error) {
	return instrument.SpanResult(ctx, contracts.SpanDockerOpsPrefix+op, func(c context.Context) (T, error) {
		instrument.SetAttrs(c, attribute.String(contracts.AttrOperation, op), attribute.String(contracts.AttrDockerHostID, hostID))
		v, err := fn(c)
		instrument.SetAttrs(c, attribute.String(contracts.AttrResult, resultLabel(err)))
		return v, err
	})
}

func newDockerID(prefix string) (string, error) {
	buf := make([]byte, contracts.DockerIDRandomBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", sharedErrors.NewInternalError("identifier could not be generated")
	}
	return prefix + hex.EncodeToString(buf), nil
}

func (s *DockerService) loadHost(ctx context.Context, tenant, hostID string) (contracts.DockerHost, error) {
	if err := rules.DockerValidateHostID(hostID); err != nil {
		return contracts.DockerHost{}, err
	}
	h, err := s.hosts.Get(ctx, tenant, hostID)
	if err != nil {
		return contracts.DockerHost{}, err
	}
	if h == nil {
		return contracts.DockerHost{}, sharedErrors.NewNotFoundError("docker host was not found")
	}
	return *h, nil
}

func (s *DockerService) targetFor(ctx context.Context, h contracts.DockerHost) (contracts.DockerTarget, error) {
	t := contracts.DockerTarget{HostID: h.ID, Type: h.Endpoint.Type, Address: h.Endpoint.Address}
	row, err := s.settingsRow(ctx, h.TenantID)
	if err != nil {
		return t, err
	}
	t.Settings = rules.DockerSettingsViewOf(s.params, row).Settings
	if h.CredentialRef == nil {
		return t, nil
	}
	if s.secrets == nil {
		return t, sharedErrors.NewDownstreamUnavailableError("secrets management is not available for docker credentials")
	}
	bundle, err := s.secrets.Resolve(ctx, h.TenantID, *h.CredentialRef)
	if err != nil {
		return t, err
	}
	t.TLSBundle = bundle
	return t, nil
}

func (s *DockerService) connectedHost(ctx context.Context, tenant, hostID string) (contracts.DockerHost, contracts.DockerTarget, error) {
	if err := s.ready(); err != nil {
		return contracts.DockerHost{}, contracts.DockerTarget{}, err
	}
	h, err := s.loadHost(ctx, tenant, hostID)
	if err != nil {
		return h, contracts.DockerTarget{}, err
	}
	if h.Status != contracts.DockerHostConnected {
		return h, contracts.DockerTarget{}, sharedErrors.NewConflictError("docker host is " + h.Status + "; connect it before using the engine")
	}
	t, err := s.targetFor(ctx, h)
	return h, t, err
}

type dockerBudget int

const (
	dockerBudgetRequest dockerBudget = iota
	dockerBudgetPull
	dockerBudgetCreate
)

func (b dockerBudget) of(v contracts.DockerSettingsValues) time.Duration {
	switch b {
	case dockerBudgetPull:
		return v.PullTimeout()
	case dockerBudgetCreate:
		return v.RequestTimeout() + v.PullTimeout()
	}
	return v.RequestTimeout()
}

type dockerCallOpts struct {
	tenant string
	hostID string
	op     string
	budget dockerBudget
}

type dockerEventInput struct {
	who     CreateActor
	evtType string
	aggType string
	aggID   string
	extra   map[string]any
}

func dockerEngineCall[T any](s *DockerService, ctx context.Context, call dockerCallOpts, fn func(context.Context, contracts.DockerHost, contracts.DockerTarget) (T, error)) (T, error) {
	return dockerTrace(ctx, call.op, call.hostID, func(c context.Context) (T, error) {
		var zero T
		h, t, err := s.connectedHost(c, call.tenant, call.hostID)
		if err != nil {
			return zero, err
		}
		cc, cancel := context.WithTimeout(c, call.budget.of(t.Settings))
		defer cancel()
		return fn(cc, h, t)
	})
}

func dockerRead[T any](s *DockerService, ctx context.Context, call dockerCallOpts, fn func(context.Context, contracts.DockerHost, contracts.DockerTarget) (T, error)) (T, error) {
	return dockerEngineCall(s, ctx, call, fn)
}

func (s *DockerService) buildEvent(ctx context.Context, in dockerEventInput) contracts.ClusterEvent {
	id, at := uuid.NewString(), s.currentTime().UTC()
	payload := map[string]any{
		contracts.EventKeyEventID: id, contracts.EventKeyOccurredAt: at.Format(time.RFC3339Nano),
		contracts.EventKeyTenantID: in.who.TenantID, contracts.EventKeyActorID: in.who.ActorID,
		contracts.EventKeyTraceID:       firstNonBlank(in.who.TraceID, instrument.TraceID(ctx)),
		contracts.EventKeyRequestID:     firstNonBlank(in.who.RequestID, id),
		contracts.EventKeyCorrelationID: firstNonBlank(in.who.CorrelationID, in.who.RequestID, id),
	}
	if in.who.CausationID != "" {
		payload[contracts.EventKeyCausationID] = in.who.CausationID
	}
	for k, v := range in.extra {
		payload[k] = v
	}
	return contracts.ClusterEvent{ID: id, Type: in.evtType, AggregateType: in.aggType, AggregateID: in.aggID, TenantID: in.who.TenantID, OccurredAt: at, Payload: payload}
}

func (s *DockerService) emit(ctx context.Context, evt contracts.ClusterEvent) {
	if s.events == nil {
		return
	}
	var err error
	for attempt := 1; attempt <= contracts.EventEmitMaxAttempts; attempt++ {
		if err = s.events.Emit(ctx, evt); err == nil {
			return
		}
		if attempt < contracts.EventEmitMaxAttempts {
			time.Sleep(time.Duration(attempt) * contracts.EventEmitBackoff)
		}
	}
	instrument.Log(ctx, observability.LogLevelError, contracts.LogEventEmitDropped,
		observability.String(contracts.AttrOperation, evt.Type), observability.String(contracts.EventKeyEventID, evt.ID))
}

func (s *DockerService) RegisterHost(ctx context.Context, who CreateActor, req contracts.RegisterDockerHostRequest) (contracts.DockerHost, error) {
	return dockerTrace(ctx, "RegisterHost", "", func(ctx context.Context) (contracts.DockerHost, error) {
		if err := s.ready(); err != nil {
			return contracts.DockerHost{}, err
		}
		if err := s.validateHostFields(req.Name, req.Endpoint, req.CredentialRef, req.Labels); err != nil {
			return contracts.DockerHost{}, err
		}
		id, err := newDockerID(contracts.DockerIDPrefixHost)
		if err != nil {
			return contracts.DockerHost{}, err
		}
		at := s.currentTime().UTC()
		host := contracts.DockerHost{
			TenantID: who.TenantID, ID: id, Name: req.Name, Endpoint: req.Endpoint, CredentialRef: req.CredentialRef,
			Status: contracts.DockerHostRegistered, Labels: copyStringMap(req.Labels), Version: 1, CreatedAt: at, UpdatedAt: at,
		}
		evt := s.buildEvent(ctx, dockerEventInput{who: who, evtType: contracts.EventTypeDockerHostRegistered, aggType: contracts.AggDockerHost, aggID: id, extra: map[string]any{contracts.DockerEventKeyHost: host}})
		if err = s.hosts.Create(ctx, host, &evt); err != nil {
			return contracts.DockerHost{}, err
		}
		return host, nil
	})
}

func (s *DockerService) validateHostFields(name string, ep contracts.DockerHostEndpoint, cred *contracts.SecretRef, labels map[string]string) error {
	if err := rules.DockerValidateHostName(name); err != nil {
		return err
	}
	if err := rules.DockerValidateEndpoint(ep, s.params); err != nil {
		return err
	}
	if err := rules.DockerValidateSecretRef(cred); err != nil {
		return err
	}
	return rules.DockerValidateLabels(labels)
}

func (s *DockerService) ListHosts(ctx context.Context, tenant string, filter contracts.DockerHostFilter) (contracts.ListPage[contracts.DockerHost], error) {
	return dockerTrace(ctx, "ListHosts", "", func(ctx context.Context) (contracts.ListPage[contracts.DockerHost], error) {
		if err := s.ready(); err != nil {
			return contracts.ListPage[contracts.DockerHost]{}, err
		}
		if err := rules.DockerValidateHostStatus(filter.Status); err != nil {
			return contracts.ListPage[contracts.DockerHost]{}, err
		}
		if _, _, err := rules.DockerParseLabelFilter(filter.Label); err != nil {
			return contracts.ListPage[contracts.DockerHost]{}, err
		}
		items, truncated, err := s.hosts.List(ctx, tenant, filter, s.params.MaxItems)
		if items == nil {
			items = []contracts.DockerHost{}
		}
		return contracts.ListPage[contracts.DockerHost]{Items: items, Truncated: truncated}, err
	})
}

func (s *DockerService) GetHost(ctx context.Context, tenant, hostID string) (contracts.DockerHost, error) {
	return dockerTrace(ctx, "GetHost", hostID, func(ctx context.Context) (contracts.DockerHost, error) {
		if err := s.ready(); err != nil {
			return contracts.DockerHost{}, err
		}
		return s.loadHost(ctx, tenant, hostID)
	})
}

func (s *DockerService) UpdateHost(ctx context.Context, who CreateActor, hostID, ifMatch string, req contracts.UpdateDockerHostRequest) (contracts.DockerHost, error) {
	return dockerTrace(ctx, "UpdateHost", hostID, func(ctx context.Context) (contracts.DockerHost, error) {
		if err := s.ready(); err != nil {
			return contracts.DockerHost{}, err
		}
		want, err := rules.ParseIfMatchVersion(ifMatch)
		if err != nil {
			return contracts.DockerHost{}, err
		}
		cur, err := s.loadHost(ctx, who.TenantID, hostID)
		if err != nil {
			return cur, err
		}
		if want != cur.Version {
			return contracts.DockerHost{}, sharedErrors.NewPreconditionFailedError("If-Match does not match current docker host version")
		}
		next, err := s.applyHostPatch(cur, req)
		if err != nil {
			return contracts.DockerHost{}, err
		}
		next.Version, next.UpdatedAt = cur.Version+1, s.currentTime().UTC()
		return s.hosts.Save(ctx, next, cur.Version, nil)
	})
}

func (s *DockerService) applyHostPatch(cur contracts.DockerHost, req contracts.UpdateDockerHostRequest) (contracts.DockerHost, error) {
	if req.Name == nil && req.Endpoint == nil && req.CredentialRef == nil && req.Labels == nil && req.Disabled == nil {
		return cur, sharedErrors.NewValidationError("at least one field must be provided")
	}
	next := cur
	next.Labels = copyStringMap(cur.Labels)
	connectionChanged := false
	if req.Name != nil {
		next.Name = *req.Name
	}
	if req.Endpoint != nil {
		next.Endpoint, connectionChanged = *req.Endpoint, true
	}
	if req.CredentialRef != nil {
		next.CredentialRef, connectionChanged = req.CredentialRef, true
	}
	if req.Labels != nil {
		next.Labels = copyStringMap(req.Labels)
	}
	if err := s.validateHostFields(next.Name, next.Endpoint, next.CredentialRef, next.Labels); err != nil {
		return cur, err
	}
	switch {
	case req.Disabled != nil && *req.Disabled:
		next.Status = contracts.DockerHostDisabled
	case connectionChanged || (req.Disabled != nil && cur.Status == contracts.DockerHostDisabled):
		next.Status, next.Engine = contracts.DockerHostRegistered, nil
	}
	return next, nil
}

func (s *DockerService) DeleteHost(ctx context.Context, who CreateActor, hostID, ifMatch string) error {
	_, err := dockerTrace(ctx, "DeleteHost", hostID, func(ctx context.Context) (struct{}, error) {
		if err := s.ready(); err != nil {
			return struct{}{}, err
		}
		want, err := rules.ParseIfMatchVersion(ifMatch)
		if err != nil {
			return struct{}{}, err
		}
		cur, err := s.loadHost(ctx, who.TenantID, hostID)
		if err != nil {
			return struct{}{}, err
		}
		if want != cur.Version {
			return struct{}{}, sharedErrors.NewPreconditionFailedError("If-Match does not match current docker host version")
		}
		evt := s.buildEvent(ctx, dockerEventInput{who: who, evtType: contracts.EventTypeDockerHostRemoved, aggType: contracts.AggDockerHost, aggID: cur.ID, extra: map[string]any{contracts.DockerEventKeyHostID: cur.ID}})
		return struct{}{}, s.hosts.Delete(ctx, who.TenantID, cur.ID, cur.Version, &evt)
	})
	return err
}

func (s *DockerService) ConnectHost(ctx context.Context, who CreateActor, hostID string, req contracts.ConnectDockerHostRequest) (contracts.DockerHost, error) {
	return dockerTrace(ctx, "ConnectHost", hostID, func(ctx context.Context) (contracts.DockerHost, error) {
		if err := s.ready(); err != nil {
			return contracts.DockerHost{}, err
		}
		timeout, err := s.connectTimeout(req)
		if err != nil {
			return contracts.DockerHost{}, err
		}
		cur, err := s.loadHost(ctx, who.TenantID, hostID)
		if err != nil {
			return cur, err
		}
		if cur.Status == contracts.DockerHostDisabled {
			return cur, sharedErrors.NewConflictError("docker host is disabled")
		}
		cc, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		ver, probeErr := s.probe(cc, cur)
		if probeErr != nil {
			return cur, s.markUnreachable(ctx, who, cur, probeErr)
		}
		return s.markConnected(ctx, who, cur, ver)
	})
}

func (s *DockerService) connectTimeout(req contracts.ConnectDockerHostRequest) (time.Duration, error) {
	def := int(s.params.DefaultConnectTime / time.Second)
	secs, err := rules.DockerBoundedSeconds(req.TimeoutSeconds, def, int(s.params.MaxConnectTime/time.Second), "timeoutSeconds")
	if err == nil && secs < 1 {
		err = sharedErrors.NewValidationError("timeoutSeconds must be at least 1").At("timeoutSeconds")
	}
	return time.Duration(secs) * time.Second, err
}

func (s *DockerService) probe(ctx context.Context, h contracts.DockerHost) (contracts.DockerHostVersion, error) {
	t, err := s.targetFor(ctx, h)
	if err != nil {
		return contracts.DockerHostVersion{}, err
	}
	return s.engine.Version(ctx, t)
}

func (s *DockerService) markConnected(ctx context.Context, who CreateActor, cur contracts.DockerHost, ver contracts.DockerHostVersion) (contracts.DockerHost, error) {
	at := s.currentTime().UTC()
	next := cur
	next.Status, next.LastConnectedAt, next.Version, next.UpdatedAt = contracts.DockerHostConnected, &at, cur.Version+1, at
	next.Engine = &contracts.DockerEngineSummary{EngineVersion: ver.EngineVersion, APIVersion: ver.APIVersion, OS: ver.OS, Architecture: ver.Architecture}
	evt := s.buildEvent(ctx, dockerEventInput{who: who, evtType: contracts.EventTypeDockerHostConnected, aggType: contracts.AggDockerHost, aggID: cur.ID, extra: map[string]any{contracts.DockerEventKeyHost: next}})
	return s.hosts.Save(ctx, next, cur.Version, &evt)
}

func (s *DockerService) markUnreachable(ctx context.Context, who CreateActor, cur contracts.DockerHost, cause error) error {
	next := cur
	next.Status, next.Version, next.UpdatedAt = contracts.DockerHostUnreachable, cur.Version+1, s.currentTime().UTC()
	reason := cause.Error()
	if appErr, ok := cause.(*sharedErrors.ApplicationError); ok {
		reason = appErr.Message
	}
	evt := s.buildEvent(ctx, dockerEventInput{
		who: who, evtType: contracts.EventTypeDockerHostUnreachable, aggType: contracts.AggDockerHost, aggID: cur.ID,
		extra: map[string]any{contracts.DockerEventKeyHost: next, contracts.DockerEventKeyReason: dockerClip(reason, contracts.DockerMaxReasonLen)},
	})
	if _, err := s.hosts.Save(ctx, next, cur.Version, &evt); err != nil {
		return err
	}
	return cause
}

func dockerClip(s string, max int) string {
	if len(s) > max {
		return s[:max]
	}
	return s
}

func (s *DockerService) HostInfo(ctx context.Context, tenant, hostID string) (contracts.DockerHostInfo, error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "HostInfo"}, func(c context.Context, _ contracts.DockerHost, t contracts.DockerTarget) (contracts.DockerHostInfo, error) {
		return s.engine.Info(c, t)
	})
}

func (s *DockerService) HostVersion(ctx context.Context, tenant, hostID string) (contracts.DockerHostVersion, error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "HostVersion"}, func(c context.Context, _ contracts.DockerHost, t contracts.DockerTarget) (contracts.DockerHostVersion, error) {
		return s.engine.Version(c, t)
	})
}

func (s *DockerService) HostStats(ctx context.Context, tenant, hostID string) (contracts.DockerHostStats, error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "HostStats"}, func(c context.Context, _ contracts.DockerHost, t contracts.DockerTarget) (contracts.DockerHostStats, error) {
		info, err := s.engine.Info(c, t)
		if err != nil {
			return contracts.DockerHostStats{}, err
		}
		return contracts.DockerHostStats{
			HostID: hostID, MemoryTotalBytes: info.MemoryTotalBytes,
			ContainerCount: info.ContainersRunning + info.ContainersPaused + info.ContainersStopped, CollectedAt: s.currentTime().UTC(),
		}, nil
	})
}

type DockerHostEventFilter struct {
	Since   *time.Time
	Until   *time.Time
	EvtType string
}

func (s *DockerService) HostEvents(ctx context.Context, tenant, hostID string, f DockerHostEventFilter) (contracts.ListPage[contracts.DockerEvent], error) {
	return dockerRead(s, ctx, dockerCallOpts{tenant: tenant, hostID: hostID, op: "HostEvents"}, func(c context.Context, _ contracts.DockerHost, t contracts.DockerTarget) (contracts.ListPage[contracts.DockerEvent], error) {
		var zero contracts.ListPage[contracts.DockerEvent]
		if err := rules.DockerValidateEventType(f.EvtType); err != nil {
			return zero, err
		}
		from, to, err := rules.DockerEventWindow(f.Since, f.Until, s.currentTime().UTC())
		if err != nil {
			return zero, err
		}
		items, truncated, err := s.engine.Events(c, t, contracts.DockerEventQuery{Since: from, Until: to, Type: f.EvtType, Limit: s.params.MaxItems})
		if err != nil {
			return zero, err
		}
		if items == nil {
			items = []contracts.DockerEvent{}
		}
		return contracts.ListPage[contracts.DockerEvent]{Items: items, Truncated: truncated}, nil
	})
}

func dockerSortedPage[T any](items []T, limit int, id func(T) string) contracts.ListPage[T] {
	sort.Slice(items, func(i, j int) bool { return id(items[i]) < id(items[j]) })
	page := contracts.ListPage[T]{Items: items}
	if len(items) > limit {
		page.Items, page.Truncated = items[:limit], true
	}
	if page.Items == nil {
		page.Items = []T{}
	}
	return page
}
