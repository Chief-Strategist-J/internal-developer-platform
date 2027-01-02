/*
ALGORITHM & ARCHITECTURE BLUEPRINT: RBAC SERVICE (feature-files.md §4 COMPLIANT)

1. Public Functions (grouped by shape):
  - S1 Command:
  - RequestJITAccess(ctx, req) -> (*AccessGrantRecord, error) [deadline -> validate -> UnitOfWork(persistGrant + auditOutbox)]
  - RevokeJITAccess(ctx, tenantID, grantID) -> error [deadline -> UnitOfWork(loadGrant -> machine.TransitionGrantStatus -> persistRevokeGrant + auditOutbox)]
  - BindUserRole(ctx, binding) -> error [deadline -> UnitOfWork(persistUserBinding + auditOutbox)]
  - UnbindUserRole(ctx, tenantID, subjectID, role) -> error [deadline -> invalidateCache -> UnitOfWork(removeUserBinding + auditOutbox)]
  - RevokeSubject(ctx, subjectID) -> error [deadline -> invalidateCache -> revocationStore.RevokeSubject]
  - RevokeJTI(ctx, jti) -> error [deadline -> revocationStore.RevokeJTI]
  - S2 Query:
  - AuthenticateToken(ctx, rawToken) -> (*Subject, error) [deadline -> verifyToken -> fail-closed revocation check]
  - Authorize(ctx, subject, targetTenant, resource, action) -> error
  - AuthenticateAndAuthorize(ctx, rawToken, targetTenant, resource, action) -> (*Subject, error)
  - AuthorizeWithContext(ctx, req) -> (EvaluationResult, error) [deadline -> permitCache -> rules.EvaluateAuthorization -> auditOutbox / denyFailoverLog]
  - ListActiveGrants(ctx, tenantID, subjectID) -> ([]AccessGrantRecord, error)
  - ListActiveGrantsPage(ctx, tenantID, subjectID, pageSize, cursor) -> (AccessGrantPage, error)
  - GetUserRoles(ctx, tenantID, subjectID) -> ([]RoleName, error)
  - ValidateRoleHierarchy(ctx, edges) -> error
  - VerifyImpersonation(ctx, callerMTLS, hasImpersonateGrant, targetProtectedAdmin) -> error
  - VerifyDelegationScope(ctx, isTenantDelegation, tokenTenantID, targetTenantID) -> error
  - EvaluateTaskLease(ctx, req) -> (TaskExecutionLeaseResult, error)
  - EvaluateAsyncJobDrift(ctx, subjectID, jti, queueLatency, oidcIntrospect) -> (AsyncJobRevocationResult, error)
  - EvaluateSplitBrain(ctx, globalAuthorityReachable, isRoleMutation, snapshotAge) -> (RegionalSplitBrainResult, error)
  - EvaluateStreamingHeartbeat(expiresAt, sessionStart) -> StreamingHeartbeatResult

2. Private Functions (grouped by purpose):
  - loading: loadGrant, findActiveGrants
  - lifecycle: transitionGrantForRevoke
  - policy: validateJITPolicy
  - computation: buildInitialGrantRecord, clampPageSize, buildPermitCacheKey, shouldBypassPermitCache
  - persistence: persistGrant, persistRevokeGrant, persistUserBinding, removeUserBinding
  - messaging: dispatchAuditDecision, dispatchLifecycleAudit, writeDenyFailoverLog
  - transaction: runInUnitOfWork

3. Invariants:
  - Zero mid-function inline comments.
  - Constructor injection via RBACServiceDeps.
*/
package service

import (
	"container/list"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"

	rbacContracts "internal-developer-platform/src/features/role-based-access-control/internal/contracts"
	"internal-developer-platform/src/features/role-based-access-control/internal/domain/machines"
	"internal-developer-platform/src/features/role-based-access-control/internal/domain/rules"
	"internal-developer-platform/src/features/role-based-access-control/internal/infrastructure/ports"
	"internal-developer-platform/src/features/role-based-access-control/internal/infrastructure/recovery"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/ids"
)

const (
	rbacSpanPrefix      = "rbac.service"
	rbacFeatureName     = "role-based-access-control"
	permitCacheTTL      = 30 * time.Second
	permitCacheCapacity = 1024
	rbacMaxPageSize     = 100
	rbacDefaultPageSize = 25
	rbacDeadlineMargin  = 10 * time.Millisecond
)

type RBACServiceDeps struct {
	TokenVerifier        ports.TokenVerifierPort
	RevocationStore      ports.RevocationStorePort
	GrantRepo            ports.AccessGrantRepositoryPort
	BindingRepo          ports.UserBindingRepositoryPort
	AuditOutbox          ports.RBACAuditOutboxPort
	UnitOfWork           ports.UnitOfWorkPort
	TicketVerifier       ports.BreakGlassTicketVerifierPort
	SIEMAlertEmitter     ports.SIEMAlertEmitterPort
	RoleDefRepo          ports.RoleDefinitionRepositoryPort
	CustomRoles          ports.CustomRoleRepositoryPort
	AccessRequests       ports.AccessRequestRepositoryPort
	OIDCIntrospector     ports.OIDCIntrospectorPort
	ExclusiveClaimRepo   ports.ExclusiveClaimPort
	FederationHMACSecret string
	TaskLeaseHMACSecret  string
	BootstrapSecret      string
	MaxTokenTTL          time.Duration
	Environment          string
	DevStagingMaxQuota   int
	AllowedStartHourUTC  int
	AllowedEndHourUTC    int
}

type permitCacheEntry struct {
	key       string
	subjectID string
	result    rbacContracts.EvaluationResult
	expiresAt time.Time
}

type permitLRUCache struct {
	mu       sync.Mutex
	capacity int
	ttl      time.Duration
	items    map[string]*list.Element
	order    *list.List
}

func newPermitLRUCache(capacity int, ttl time.Duration) *permitLRUCache {
	return &permitLRUCache{
		capacity: capacity,
		ttl:      ttl,
		items:    make(map[string]*list.Element),
		order:    list.New(),
	}
}

func (c *permitLRUCache) get(key string, now time.Time) (rbacContracts.EvaluationResult, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	elem, ok := c.items[key]
	if !ok {
		return rbacContracts.EvaluationResult{}, false
	}
	entry := elem.Value.(*permitCacheEntry)
	if !now.Before(entry.expiresAt) {
		c.order.Remove(elem)
		delete(c.items, key)
		return rbacContracts.EvaluationResult{}, false
	}
	c.order.MoveToFront(elem)
	return entry.result, true
}

func (c *permitLRUCache) set(key string, subjectID string, result rbacContracts.EvaluationResult, now time.Time) {
	if !result.Granted || result.ElevatedPermit {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if elem, ok := c.items[key]; ok {
		entry := elem.Value.(*permitCacheEntry)
		entry.result = result
		entry.expiresAt = now.Add(c.ttl)
		c.order.MoveToFront(elem)
		return
	}
	if c.order.Len() >= c.capacity {
		oldest := c.order.Back()
		if oldest != nil {
			c.order.Remove(oldest)
			delete(c.items, oldest.Value.(*permitCacheEntry).key)
		}
	}
	entry := &permitCacheEntry{
		key:       key,
		subjectID: subjectID,
		result:    result,
		expiresAt: now.Add(c.ttl),
	}
	elem := c.order.PushFront(entry)
	c.items[key] = elem
}

func (c *permitLRUCache) invalidateSubject(subjectID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, elem := range c.items {
		if elem.Value.(*permitCacheEntry).subjectID == subjectID {
			c.order.Remove(elem)
			delete(c.items, k)
		}
	}
}

type RBACService struct {
	tokenVerifier        ports.TokenVerifierPort
	revocationStore      ports.RevocationStorePort
	grantRepo            ports.AccessGrantRepositoryPort
	bindingRepo          ports.UserBindingRepositoryPort
	auditOutbox          ports.RBACAuditOutboxPort
	unitOfWork           ports.UnitOfWorkPort
	ticketVerifier       ports.BreakGlassTicketVerifierPort
	siemAlertEmitter     ports.SIEMAlertEmitterPort
	roleDefRepo          ports.RoleDefinitionRepositoryPort
	customRoles          ports.CustomRoleRepositoryPort
	requests             ports.AccessRequestRepositoryPort
	oidcIntrospector     ports.OIDCIntrospectorPort
	exclusiveClaimRepo   ports.ExclusiveClaimPort
	sidecarPDP           ports.SidecarPDPPort
	federationHMACSecret string
	taskLeaseHMACSecret  string
	bootstrapSecret      string
	maxTokenTTL          time.Duration
	environment          string
	devStagingMaxQuota   int
	allowedStartHourUTC  int
	allowedEndHourUTC    int
	permitCache          *permitLRUCache
	streamingSessions    sync.Map
}

type activeStreamingSession struct {
	subjectID string
	jti       string
	conn      io.Closer
	expiresAt time.Time
	startedAt time.Time
}

func NewRBACServiceWithDeps(deps RBACServiceDeps) *RBACService {
	return &RBACService{
		tokenVerifier:        deps.TokenVerifier,
		revocationStore:      deps.RevocationStore,
		grantRepo:            deps.GrantRepo,
		bindingRepo:          deps.BindingRepo,
		auditOutbox:          deps.AuditOutbox,
		unitOfWork:           deps.UnitOfWork,
		ticketVerifier:       deps.TicketVerifier,
		siemAlertEmitter:     deps.SIEMAlertEmitter,
		roleDefRepo:          deps.RoleDefRepo,
		customRoles:          deps.CustomRoles,
		requests:             deps.AccessRequests,
		oidcIntrospector:     deps.OIDCIntrospector,
		exclusiveClaimRepo:   deps.ExclusiveClaimRepo,
		federationHMACSecret: deps.FederationHMACSecret,
		taskLeaseHMACSecret:  deps.TaskLeaseHMACSecret,
		bootstrapSecret:      deps.BootstrapSecret,
		maxTokenTTL:          deps.MaxTokenTTL,
		environment:          deps.Environment,
		devStagingMaxQuota:   deps.DevStagingMaxQuota,
		allowedStartHourUTC:  deps.AllowedStartHourUTC,
		allowedEndHourUTC:    deps.AllowedEndHourUTC,
		permitCache:          newPermitLRUCache(permitCacheCapacity, permitCacheTTL),
	}
}

func NewRBACService(verifier ports.TokenVerifierPort, revocation ports.RevocationStorePort, grantRepo ...ports.AccessGrantRepositoryPort) *RBACService {
	deps := RBACServiceDeps{
		TokenVerifier:   verifier,
		RevocationStore: revocation,
	}
	if len(grantRepo) > 0 && grantRepo[0] != nil {
		deps.GrantRepo = grantRepo[0]
	}
	return NewRBACServiceWithDeps(deps)
}

func (s *RBACService) SetGrantRepository(repo ports.AccessGrantRepositoryPort) {
	s.grantRepo = repo
}

func (s *RBACService) SetUserBindingRepository(repo ports.UserBindingRepositoryPort) {
	s.bindingRepo = repo
}

func (s *RBACService) SetAuditOutbox(outbox ports.RBACAuditOutboxPort) {
	s.auditOutbox = outbox
}

func (s *RBACService) SetUnitOfWork(uow ports.UnitOfWorkPort) {
	s.unitOfWork = uow
}

func (s *RBACService) SetSidecarPDP(pdp ports.SidecarPDPPort) {
	s.sidecarPDP = pdp
}

func (s *RBACService) EvaluateWithSidecarPDP(ctx context.Context, req rbacContracts.EvaluationRequest) (rbacContracts.EvaluationResult, error) {
	return instrument.SpanResult(ctx, rbacSpanPrefix+".evaluate_sidecar_pdp", func(ctx context.Context) (rbacContracts.EvaluationResult, error) {
		return s.evaluateSidecarTraced(ctx, req)
	})
}

func (s *RBACService) evaluateSidecarTraced(ctx context.Context, req rbacContracts.EvaluationRequest) (rbacContracts.EvaluationResult, error) {
	now := time.Now().UTC()
	if denied, stop := s.checkSidecarRevocation(ctx, req, now); stop {
		return denied, nil
	}
	cacheKey := buildPermitCacheKey(req)
	if !shouldBypassPermitCache(req) && s.permitCache != nil {
		if cached, ok := s.permitCache.get(cacheKey, now); ok {
			return cached, nil
		}
	}
	sidecarDecision := s.evalSidecarPort(ctx, req)
	var result rbacContracts.EvaluationResult
	_ = traceRule(ctx, "evaluate_sidecar_pdp_fallback", func() (bool, error) {
		result = rules.EvaluateSidecarPDPFallback(sidecarDecision, req, now)
		return result.Granted, nil
	})
	if result.Granted {
		if !shouldBypassPermitCache(req) && s.permitCache != nil {
			s.permitCache.set(cacheKey, req.Subject.ID, result, now)
		}
	} else {
		s.recordSidecarAudit(ctx, req, result, now)
	}
	return result, nil
}

func (s *RBACService) checkSidecarRevocation(ctx context.Context, req rbacContracts.EvaluationRequest, now time.Time) (rbacContracts.EvaluationResult, bool) {
	if s.revocationStore == nil {
		return rbacContracts.EvaluationResult{}, false
	}
	revoked, err := s.revocationStore.IsRevoked(ctx, req.Subject.ID, req.Subject.JTI)
	if err != nil {
		recovery.Note(ctx, "revocation_fail_closed", err)
		return rbacContracts.EvaluationResult{Granted: false, Reason: "revocation store unavailable; failing closed", ViolationCode: "ERR_REVOCATION_CHECK_FAILED"}, true
	}
	if revoked {
		denied := rbacContracts.EvaluationResult{Granted: false, Reason: "subject or token revoked", ViolationCode: "ERR_SUBJECT_REVOKED"}
		s.recordSidecarAudit(ctx, req, denied, now)
		return denied, true
	}
	return rbacContracts.EvaluationResult{}, false
}

func (s *RBACService) evalSidecarPort(ctx context.Context, req rbacContracts.EvaluationRequest) *rbacContracts.SidecarDecisionResult {
	if s.sidecarPDP == nil {
		return nil
	}
	res, err := s.sidecarPDP.EvaluateSidecar(ctx, rbacContracts.SidecarDecisionRequest{
		SubjectID: req.Subject.ID, TenantID: req.TargetTenantID, Resource: req.Resource,
		Action: req.Action, Environment: req.TargetEnvironment,
	})
	if err != nil {
		recovery.Note(ctx, "sidecar_local_fallback", err)
		return nil
	}
	return &res
}

func (s *RBACService) recordSidecarAudit(ctx context.Context, req rbacContracts.EvaluationRequest, res rbacContracts.EvaluationResult, now time.Time) {
	if s.auditOutbox == nil {
		return
	}
	decisionLabel := "DENY"
	if res.Granted {
		decisionLabel = "ALLOW"
	}
	recovery.Note(ctx, "audit_enqueue_skipped", s.auditOutbox.EnqueueAuditEvent(ctx, rbacContracts.RBACAuditEvent{
		SubjectID:     req.Subject.ID,
		TenantID:      req.TargetTenantID,
		Resource:      req.Resource,
		Action:        req.Action,
		Decision:      decisionLabel,
		Reason:        res.Reason,
		ViolationCode: res.ViolationCode,
		OccurredAt:    now,
	}))
}

func traceRule(ctx context.Context, op string, fn func() (bool, error)) error {
	spec := instrument.RoleSpanSpec{Feature: rbacFeatureName, Role: "rules", Op: op, MinDepth: instrument.D2}
	return instrument.WrapRole(ctx, spec, func(ctx context.Context) error {
		granted, err := fn()
		instrument.AddEvent(ctx, "rule.decision", attribute.Bool("decision", granted), attribute.String("rule.id", op))
		return err
	})
}

func (s *RBACService) AnalyzeLeastPrivilege(ctx context.Context, roles map[rbacContracts.RoleName][]rbacContracts.Permission, usage []rbacContracts.PermissionUsageRecord, staleWindow time.Duration) rbacContracts.LeastPrivilegeReport {
	var report rbacContracts.LeastPrivilegeReport
	_ = traceRule(ctx, "analyze_least_privilege", func() (bool, error) {
		report = rules.AnalyzeLeastPrivilege(roles, usage, staleWindow, time.Now().UTC())
		return true, nil
	})
	return report
}

func (s *RBACService) RunLeastPrivilegeAuditCycle(ctx context.Context, staleWindow time.Duration) (rbacContracts.LeastPrivilegeReport, error) {
	return instrument.SpanResult(ctx, rbacSpanPrefix+".least_privilege_audit_cycle", func(ctx context.Context) (rbacContracts.LeastPrivilegeReport, error) {
		roles := rules.DefaultRoleDefinitions
		if s.roleDefRepo != nil {
			loaded, err := s.roleDefRepo.LoadRolePermissions(ctx)
			recovery.Note(ctx, "default_role_definitions", err)
			if err == nil && len(loaded) > 0 {
				roles = loaded
			}
		}
		report := s.AnalyzeLeastPrivilege(ctx, roles, nil, staleWindow)
		if len(report.Findings) > 0 {
			observability.GetLogger().Info(ctx, "least privilege audit cycle identified unused permissions",
				observability.Int("total_roles", report.TotalRoles),
				observability.Int("findings_count", len(report.Findings)),
			)
		}
		return report, nil
	})
}

func (s *RBACService) PruneUnusedPermissions(ctx context.Context, roles map[rbacContracts.RoleName][]rbacContracts.Permission, usage []rbacContracts.PermissionUsageRecord, staleWindow time.Duration) (map[rbacContracts.RoleName][]rbacContracts.Permission, rbacContracts.LeastPrivilegeReport) {
	var pruned map[rbacContracts.RoleName][]rbacContracts.Permission
	var report rbacContracts.LeastPrivilegeReport
	_ = instrument.Span(ctx, rbacSpanPrefix+".prune_unused_permissions", func(ctx context.Context) error {
		return traceRule(ctx, "prune_unused_permissions", func() (bool, error) {
			pruned, report = pruneByFindings(roles, usage, staleWindow)
			return true, nil
		})
	})
	return pruned, report
}

func pruneByFindings(roles map[rbacContracts.RoleName][]rbacContracts.Permission, usage []rbacContracts.PermissionUsageRecord, staleWindow time.Duration) (map[rbacContracts.RoleName][]rbacContracts.Permission, rbacContracts.LeastPrivilegeReport) {
	now := time.Now().UTC()
	report := rules.AnalyzeLeastPrivilege(roles, usage, staleWindow, now)
	pruned := make(map[rbacContracts.RoleName][]rbacContracts.Permission, len(roles))
	for role, perms := range roles {
		roleFindings := make([]rbacContracts.UnusedPermissionFinding, 0)
		for _, f := range report.Findings {
			if f.Role == role {
				roleFindings = append(roleFindings, f)
			}
		}
		pruned[role] = rules.PruneUnusedPermissions(perms, roleFindings)
	}
	return pruned, report
}

func (s *RBACService) EnforceEBPFHook(ctx context.Context, event rbacContracts.EBPFHookEvent, policy rbacContracts.EBPFHookPolicy) error {
	return instrument.Span(ctx, rbacSpanPrefix+".enforce_ebpf_hook", func(ctx context.Context) error {
		return s.enforceEBPFHookTraced(ctx, event, policy)
	})
}

func (s *RBACService) enforceEBPFHookTraced(ctx context.Context, event rbacContracts.EBPFHookEvent, policy rbacContracts.EBPFHookPolicy) error {
	err := traceRule(ctx, "evaluate_ebpf_hook", func() (bool, error) {
		ruleErr := rules.EvaluateEBPFHookEnforcement(event, policy)
		return ruleErr == nil, ruleErr
	})
	if err != nil && s.auditOutbox != nil {
		recovery.Note(ctx, "audit_enqueue_skipped", s.auditOutbox.EnqueueAuditEvent(ctx, rbacContracts.RBACAuditEvent{
			SubjectID:     event.WorkloadID,
			TenantID:      event.Namespace,
			Resource:      rbacContracts.Resource(event.TargetPath),
			Action:        rbacContracts.Action(event.Syscall),
			Decision:      "DENY",
			Reason:        err.Error(),
			ViolationCode: "ERR_EBPF_HOOK_DENIED",
			OccurredAt:    time.Now().UTC(),
		}))
	}
	return err
}

func (s *RBACService) AuthenticateToken(ctx context.Context, rawToken string) (*rbacContracts.Subject, error) {
	return instrument.SpanResult(ctx, rbacSpanPrefix+".authenticate_token", func(ctx context.Context) (*rbacContracts.Subject, error) {
		if err := resilience.ValidateDeadlineBudget(ctx, rbacDeadlineMargin, 0); err != nil {
			return nil, err
		}
		subject, err := s.tokenVerifier.VerifyToken(ctx, rawToken)
		if err != nil {
			return nil, err
		}
		if s.revocationStore != nil {
			revoked, err := s.revocationStore.IsRevoked(ctx, subject.ID, subject.JTI)
			if err != nil {
				recovery.Note(ctx, "revocation_fail_closed", err)
				return nil, errors.NewUnauthorizedError(constants.ErrRevocationStoreUnavailable)
			}
			if revoked {
				return nil, errors.NewUnauthorizedError("subject or token has been revoked")
			}
		}
		s.addBoundRoles(ctx, subject)
		return subject, nil
	})
}

// addBoundRoles adds the roles bound to the subject in the database. It is read on every
// authentication, so a removed binding stops at once. A failed read grants nothing extra.
// Temporary grants are not added: each names a project and a decision carries none.
func (s *RBACService) addBoundRoles(ctx context.Context, subject *rbacContracts.Subject) {
	if s.bindingRepo == nil || subject.TenantID == "" || subject.ID == "" {
		return
	}
	bound, err := s.bindingRepo.GetUserRoles(ctx, subject.TenantID, subject.ID)
	recovery.Note(ctx, "saved_role_bindings", err)
	roles := slices.Clone(subject.Roles)
	for _, role := range bound {
		if !slices.Contains(roles, role) {
			roles = append(roles, role)
		}
	}
	subject.Roles = roles
}

func (s *RBACService) Authorize(ctx context.Context, subject rbacContracts.Subject, targetTenant string, resource rbacContracts.Resource, action rbacContracts.Action) error {
	return instrument.Span(ctx, rbacSpanPrefix+".authorize", func(ctx context.Context) error {
		if err := resilience.ValidateDeadlineBudget(ctx, rbacDeadlineMargin, 0); err != nil {
			return err
		}
		req := rbacContracts.EvaluationRequest{
			Subject:        subject,
			TargetTenantID: targetTenant,
			Resource:       resource,
			Action:         action,
		}
		_, err := s.AuthorizeWithContext(ctx, req)
		return err
	}, attribute.String("subject.id", subject.ID), attribute.String("target_tenant", targetTenant), attribute.String("resource", string(resource)), attribute.String("action", string(action)))
}

func (s *RBACService) AuthenticateAndAuthorize(ctx context.Context, rawToken string, targetTenant string, resource rbacContracts.Resource, action rbacContracts.Action) (*rbacContracts.Subject, error) {
	return s.AuthenticateAndAuthorizeWithContext(ctx, rawToken, rbacContracts.EvaluationRequest{
		TargetTenantID: targetTenant,
		Resource:       resource,
		Action:         action,
	})
}

func (s *RBACService) AuthenticateAndAuthorizeWithContext(ctx context.Context, rawToken string, req rbacContracts.EvaluationRequest) (*rbacContracts.Subject, error) {
	return instrument.SpanResult(ctx, rbacSpanPrefix+".authenticate_and_authorize", func(ctx context.Context) (*rbacContracts.Subject, error) {
		if err := resilience.ValidateDeadlineBudget(ctx, rbacDeadlineMargin, 0); err != nil {
			return nil, err
		}
		subject, err := s.AuthenticateToken(ctx, rawToken)
		if err != nil {
			return nil, err
		}
		req.Subject = *subject
		if s.sidecarPDP != nil && req.BreakGlass == nil {
			sidecarRes, sidecarErr := s.EvaluateWithSidecarPDP(ctx, req)
			if sidecarErr != nil {
				return nil, sidecarErr
			}
			if !sidecarRes.Granted {
				return nil, errors.NewForbiddenError(sidecarRes.Reason)
			}
		}
		if _, err := instrument.SpanResult(ctx, rbacSpanPrefix+".authorize", func(ctx context.Context) (rbacContracts.EvaluationResult, error) {
			return s.AuthorizeWithContext(ctx, req)
		}); err != nil {
			return nil, err
		}
		return subject, nil
	}, attribute.String("target_tenant", req.TargetTenantID), attribute.String("resource", string(req.Resource)), attribute.String("action", string(req.Action)))
}

func (s *RBACService) VerifyTokenIssuanceAccess(ctx context.Context, bootstrapHeader string, authHeader string) error {
	return instrument.Span(ctx, rbacSpanPrefix+".verify_token_issuance_access", func(ctx context.Context) error {
		logger := observability.GetLogger()
		if s.bootstrapSecret != "" && bootstrapHeader != "" {
			if hmac.Equal([]byte(bootstrapHeader), []byte(s.bootstrapSecret)) {
				return nil
			}
			err := errors.NewForbiddenError("invalid bootstrap secret")
			logger.Warn(ctx, "token issuance rejected: invalid bootstrap secret", observability.String("error", err.Error()))
			return err
		}
		if strings.HasPrefix(authHeader, constants.BearerPrefix) {
			rawToken := strings.TrimPrefix(authHeader, constants.BearerPrefix)
			_, err := s.AuthenticateAndAuthorize(ctx, rawToken, "", rbacContracts.ResourceAuth, rbacContracts.ActionWrite)
			if err != nil {
				logger.Warn(ctx, "token issuance rejected: bearer authorization failed", observability.String("error", err.Error()))
			}
			return err
		}
		err := errors.NewUnauthorizedError("token issuance requires bootstrap secret or admin authorization")
		logger.Warn(ctx, "token issuance rejected: missing credentials", observability.String("error", err.Error()))
		return err
	})
}

func (s *RBACService) AuthorizeTokenGrant(ctx context.Context, bootstrapHeader string, authHeader string, requested rbacContracts.Subject) error {
	return instrument.Span(ctx, rbacSpanPrefix+".authorize_token_grant", func(ctx context.Context) error {
		return s.authorizeTokenGrantTraced(ctx, bootstrapHeader, authHeader, requested)
	})
}

func (s *RBACService) authorizeTokenGrantTraced(ctx context.Context, bootstrapHeader string, authHeader string, requested rbacContracts.Subject) error {
	if s.maxTokenTTL > 0 && time.Until(requested.ExpiresAt) > s.maxTokenTTL {
		return errors.NewValidationError(fmt.Sprintf("ttlSeconds must not exceed %d", int64(s.maxTokenTTL.Seconds()))).At("ttlSeconds")
	}
	if s.bootstrapSecret != "" && hmac.Equal([]byte(bootstrapHeader), []byte(s.bootstrapSecret)) {
		return nil
	}
	caller, err := s.AuthenticateToken(ctx, strings.TrimPrefix(authHeader, constants.BearerPrefix))
	if err != nil {
		return err
	}
	return traceRule(ctx, "check_token_grant", func() (bool, error) {
		ruleErr := rules.CheckTokenGrant(*caller, requested)
		return ruleErr == nil, ruleErr
	})
}

func (s *RBACService) IssueApprovedToken(ctx context.Context, subject rbacContracts.Subject) (string, error) {
	return instrument.SpanResult(ctx, rbacSpanPrefix+".issue_approved_token", func(ctx context.Context) (string, error) {
		return s.signToken(ctx, subject)
	}, attribute.String("subject.id", subject.ID), attribute.String("tenant_id", subject.TenantID))
}

func (s *RBACService) IssueToken(subject rbacContracts.Subject) (string, error) {
	ctx := context.Background()
	return instrument.SpanResult(ctx, rbacSpanPrefix+".issue_token", func(ctx context.Context) (string, error) {
		resolvedSubject := subject
		if len(resolvedSubject.Roles) == 0 && s.bindingRepo != nil {
			roles, err := s.bindingRepo.GetUserRoles(ctx, resolvedSubject.TenantID, resolvedSubject.ID)
			recovery.Note(ctx, "token_without_bound_roles", err)
			if err == nil && len(roles) > 0 {
				resolvedSubject.Roles = roles
			}
		}
		return s.signToken(ctx, resolvedSubject)
	}, attribute.String("subject.id", subject.ID), attribute.String("tenant_id", subject.TenantID))
}

func (s *RBACService) signToken(ctx context.Context, subject rbacContracts.Subject) (string, error) {
	return instrument.SpanResult(ctx, "jwt.token.sign", func(context.Context) (string, error) {
		return s.tokenVerifier.IssueToken(subject)
	})
}

func (s *RBACService) RevokeSubject(ctx context.Context, subjectID string) error {
	return instrument.Span(ctx, rbacSpanPrefix+".revoke_subject", func(ctx context.Context) error {
		if err := resilience.ValidateDeadlineBudget(ctx, rbacDeadlineMargin, 0); err != nil {
			return err
		}
		if s.permitCache != nil {
			s.permitCache.invalidateSubject(subjectID)
		}
		if s.revocationStore != nil {
			if err := s.revocationStore.RevokeSubject(ctx, subjectID); err != nil {
				return err
			}
			if ackStore, ok := s.revocationStore.(ports.InvalidationAckPort); ok {
				_, ackErr := ackStore.PublishInvalidationWithAck(ctx, subjectID, 1, 500*time.Millisecond)
				recovery.Note(ctx, "invalidation_ack_skipped", ackErr)
			}
		}
		return nil
	}, attribute.String("subject.id", subjectID))
}

func (s *RBACService) RevokeJTI(ctx context.Context, jti string) error {
	return instrument.Span(ctx, rbacSpanPrefix+".revoke_jti", func(ctx context.Context) error {
		if err := resilience.ValidateDeadlineBudget(ctx, rbacDeadlineMargin, 0); err != nil {
			return err
		}
		if jti == "" {
			return errors.NewValidationError("jti is required").At("jti")
		}
		if s.revocationStore != nil {
			return s.revocationStore.RevokeJTI(ctx, jti)
		}
		return nil
	}, attribute.String("jti", jti))
}

func (s *RBACService) ForceRevokeIdentitySession(ctx context.Context, tenantID, subjectID, sessionID, reason string) error {
	return instrument.Span(ctx, rbacSpanPrefix+".force_revoke_identity_session", func(ctx context.Context) error {
		if err := s.revokeSubjectAndGrants(ctx, tenantID, subjectID); err != nil {
			return err
		}
		if sessionID != "" {
			if err := s.RevokeJTI(ctx, sessionID); err != nil {
				return err
			}
		}
		s.closeMatchingStreams(ctx, subjectID, sessionID)
		recovery.Note(ctx, "audit_enqueue_skipped", s.dispatchLifecycleAudit(ctx, lifecycleAuditSpec{
			tenantID: tenantID, subjectID: subjectID, resource: rbacContracts.ResourceAuth,
			action: rbacContracts.ActionWrite, decision: "DENY", reason: "identity revocation cascade: " + reason,
		}))
		return nil
	}, attribute.String("tenant_id", tenantID), attribute.String("subject.id", subjectID), attribute.String("session.id", sessionID))
}

func (s *RBACService) revokeSubjectAndGrants(ctx context.Context, tenantID, subjectID string) error {
	if subjectID == "" {
		return nil
	}
	if err := s.RevokeSubject(ctx, subjectID); err != nil {
		return err
	}
	return s.revokeActiveGrants(ctx, tenantID, subjectID)
}

// RevokeSignedOutSessions ends the named sessions and the subject's grants without blocking a later sign-in.
func (s *RBACService) RevokeSignedOutSessions(ctx context.Context, tenantID, subjectID string, sessionIDs []string, reason string) error {
	return instrument.Span(ctx, rbacSpanPrefix+".revoke_signed_out_sessions", func(ctx context.Context) error {
		for _, sessionID := range sessionIDs {
			if err := s.RevokeJTI(ctx, sessionID); err != nil {
				return err
			}
		}
		s.InvalidateLocalCache(subjectID)
		if err := s.revokeActiveGrants(ctx, tenantID, subjectID); err != nil {
			return err
		}
		s.closeMatchingStreams(ctx, subjectID, "")
		recovery.Note(ctx, "audit_enqueue_skipped", s.dispatchLifecycleAudit(ctx, lifecycleAuditSpec{
			tenantID: tenantID, subjectID: subjectID, resource: rbacContracts.ResourceAuth,
			action: rbacContracts.ActionWrite, decision: "DENY", reason: "identity sign-out: " + reason,
		}))
		return nil
	}, attribute.String("tenant_id", tenantID), attribute.String("subject.id", subjectID))
}

func (s *RBACService) revokeActiveGrants(ctx context.Context, tenantID, subjectID string) error {
	if s.grantRepo == nil || tenantID == "" {
		return nil
	}
	grants, gErr := s.grantRepo.ListActiveGrants(ctx, tenantID, subjectID)
	if gErr != nil {
		return gErr
	}
	for _, g := range grants {
		if err := s.persistRevokeGrant(ctx, tenantID, g.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s *RBACService) closeMatchingStreams(ctx context.Context, subjectID, sessionID string) {
	s.streamingSessions.Range(func(key, value interface{}) bool {
		sid, okKey := key.(string)
		sess, okVal := value.(activeStreamingSession)
		if !okKey || !okVal {
			return true
		}
		if (sessionID != "" && (sid == sessionID || sess.jti == sessionID)) || (subjectID != "" && sess.subjectID == subjectID) {
			recovery.Note(ctx, "stream_close_failed", sess.conn.Close())
			s.streamingSessions.Delete(sid)
		}
		return true
	})
}

func (s *RBACService) HandleInvalidation(subjectID string) {
	s.InvalidateLocalCache(subjectID)
	if subjectID != "" {
		s.closeMatchingStreams(context.Background(), subjectID, "")
	}
}

func (s *RBACService) InvalidateLocalCache(subjectID string) {
	if s.permitCache != nil && subjectID != "" {
		s.permitCache.invalidateSubject(subjectID)
	}
}

func (s *RBACService) ApproveJITAccess(ctx context.Context, approver rbacContracts.Subject, req rbacContracts.AccessGrantRequest) (*rbacContracts.AccessGrantRecord, error) {
	if err := traceRule(ctx, "validate_jit_approver", func() (bool, error) {
		ruleErr := rules.ValidateJITApprover(approver, req)
		return ruleErr == nil, ruleErr
	}); err != nil {
		return nil, err
	}
	return s.RequestJITAccess(ctx, req)
}

func (s *RBACService) RequestJITAccess(ctx context.Context, req rbacContracts.AccessGrantRequest) (*rbacContracts.AccessGrantRecord, error) {
	return instrument.SpanResult(ctx, rbacSpanPrefix+".request_jit_access", func(ctx context.Context) (*rbacContracts.AccessGrantRecord, error) {
		if err := resilience.ValidateDeadlineBudget(ctx, rbacDeadlineMargin, 0); err != nil {
			return nil, err
		}
		if err := traceRule(ctx, "validate_jit_request", func() (bool, error) {
			ruleErr := s.validateJITPolicy(req)
			return ruleErr == nil, ruleErr
		}); err != nil {
			return nil, err
		}
		if err := rules.RequireRequestQueue(rbacContracts.RoleName(req.Role)); err != nil {
			return nil, err
		}
		record := buildInitialGrantRecord(req, time.Now().UTC())
		err := s.runInUnitOfWork(ctx, record.TenantID, func(txCtx context.Context) error {
			if err := s.persistGrant(txCtx, record); err != nil {
				return err
			}
			return s.dispatchLifecycleAudit(txCtx, lifecycleAuditSpec{
				tenantID: record.TenantID, subjectID: record.SubjectID, resource: rbacContracts.ResourceAuth,
				action: rbacContracts.ActionWrite, decision: "PERMIT", reason: "jit access grant created",
			})
		})
		if err != nil {
			return nil, err
		}
		return &record, nil
	}, attribute.String("tenant_id", req.TenantID), attribute.String("subject.id", req.SubjectID), attribute.String("role", req.Role))
}

func (s *RBACService) RevokeJITAccess(ctx context.Context, tenantID, grantID string) error {
	return instrument.Span(ctx, rbacSpanPrefix+".revoke_jit_access", func(ctx context.Context) error {
		if err := resilience.ValidateDeadlineBudget(ctx, rbacDeadlineMargin, 0); err != nil {
			return err
		}
		if tenantID == "" || grantID == "" {
			return errors.NewValidationError("tenantId and grantId are required")
		}
		return s.runInUnitOfWork(ctx, tenantID, func(txCtx context.Context) error {
			return s.revokeGrantTx(txCtx, tenantID, grantID)
		})
	}, attribute.String("tenant_id", tenantID), attribute.String("grant_id", grantID))
}

func (s *RBACService) revokeGrantTx(txCtx context.Context, tenantID, grantID string) error {
	grant, err := s.loadGrant(txCtx, tenantID, grantID)
	if err != nil {
		return err
	}
	if grant != nil {
		if _, err := transitionGrantTraced(txCtx, grant.Status); err != nil {
			return err
		}
	}
	if err := s.persistRevokeGrant(txCtx, tenantID, grantID); err != nil {
		return err
	}
	subjectID := grantID
	if grant != nil && grant.SubjectID != "" {
		subjectID = grant.SubjectID
	}
	return s.dispatchLifecycleAudit(txCtx, lifecycleAuditSpec{
		tenantID: tenantID, subjectID: subjectID, resource: rbacContracts.ResourceAuth,
		action: rbacContracts.ActionDelete, decision: "PERMIT", reason: "jit access grant revoked",
	})
}

type pagedGrantRepo interface {
	ListActiveGrantsPage(ctx context.Context, tenantID, subjectID, cursor string, limit int) ([]rbacContracts.AccessGrantRecord, error)
}

func (s *RBACService) ListActiveGrantsWithCursor(ctx context.Context, tenantID, subjectID, cursor string, limit int) ([]rbacContracts.AccessGrantRecord, error) {
	return instrument.SpanResult(ctx, rbacSpanPrefix+".list_active_grants_cursor", func(ctx context.Context) ([]rbacContracts.AccessGrantRecord, error) {
		if err := resilience.ValidateDeadlineBudget(ctx, rbacDeadlineMargin, 0); err != nil {
			return nil, err
		}
		if tenantID == "" {
			return nil, errors.NewValidationError("tenantId is required")
		}
		if p, ok := s.grantRepo.(pagedGrantRepo); ok {
			return p.ListActiveGrantsPage(ctx, tenantID, subjectID, cursor, limit)
		}
		return s.findActiveGrants(ctx, tenantID, subjectID)
	}, attribute.String("tenant_id", tenantID), attribute.String("subject.id", subjectID))
}

func (s *RBACService) ListActiveGrants(ctx context.Context, tenantID, subjectID string) ([]rbacContracts.AccessGrantRecord, error) {
	return instrument.SpanResult(ctx, rbacSpanPrefix+".list_active_grants", func(ctx context.Context) ([]rbacContracts.AccessGrantRecord, error) {
		if err := resilience.ValidateDeadlineBudget(ctx, rbacDeadlineMargin, 0); err != nil {
			return nil, err
		}
		return s.findActiveGrants(ctx, tenantID, subjectID)
	}, attribute.String("tenant_id", tenantID), attribute.String("subject.id", subjectID))
}

func (s *RBACService) ListActiveGrantsPage(ctx context.Context, tenantID string, subjectID string, pageSize int, cursor string) (rbacContracts.AccessGrantPage, error) {
	return instrument.SpanResult(ctx, rbacSpanPrefix+".list_active_grants_page", func(ctx context.Context) (rbacContracts.AccessGrantPage, error) {
		if err := resilience.ValidateDeadlineBudget(ctx, rbacDeadlineMargin, 0); err != nil {
			return rbacContracts.AccessGrantPage{}, err
		}
		all, err := s.findActiveGrants(ctx, tenantID, subjectID)
		if err != nil {
			return rbacContracts.AccessGrantPage{}, err
		}
		limit := clampPageSize(pageSize, rbacMaxPageSize)
		offset := decodeCursor(cursor)
		if offset >= len(all) {
			return rbacContracts.AccessGrantPage{Items: []rbacContracts.AccessGrantRecord{}, HasMore: false}, nil
		}
		end := offset + limit
		hasMore := end < len(all)
		if end > len(all) {
			end = len(all)
		}
		nextCursor := ""
		if hasMore {
			nextCursor = strconv.Itoa(end)
		}
		return rbacContracts.AccessGrantPage{
			Items:      all[offset:end],
			NextCursor: nextCursor,
			HasMore:    hasMore,
		}, nil
	}, attribute.String("tenant_id", tenantID), attribute.String("subject.id", subjectID))
}

func (s *RBACService) BindUserRole(ctx context.Context, binding rbacContracts.UserBindingRecord) error {
	return instrument.Span(ctx, rbacSpanPrefix+".bind_user_role", func(ctx context.Context) error {
		if err := resilience.ValidateDeadlineBudget(ctx, rbacDeadlineMargin, 0); err != nil {
			return err
		}
		if binding.TenantID == "" || binding.SubjectID == "" || binding.RoleName == "" {
			return errors.NewValidationError("tenantId, subjectId, and roleName are required").At("subjectId", "roleName")
		}
		if err := rules.RequireRequestQueue(binding.RoleName); err != nil {
			return err
		}
		return s.runInUnitOfWork(ctx, binding.TenantID, func(txCtx context.Context) error {
			if err := s.persistUserBinding(txCtx, binding); err != nil {
				return err
			}
			return s.dispatchLifecycleAudit(txCtx, lifecycleAuditSpec{
				tenantID: binding.TenantID, subjectID: binding.SubjectID, resource: rbacContracts.ResourceAuth,
				action: rbacContracts.ActionWrite, decision: "PERMIT", reason: "user role bound",
			})
		})
	}, attribute.String("tenant_id", binding.TenantID), attribute.String("subject_id", binding.SubjectID), attribute.String("role", string(binding.RoleName)))
}

func (s *RBACService) UnbindUserRole(ctx context.Context, tenantID string, subjectID string, role rbacContracts.RoleName) error {
	return instrument.Span(ctx, rbacSpanPrefix+".unbind_user_role", func(ctx context.Context) error {
		if err := resilience.ValidateDeadlineBudget(ctx, rbacDeadlineMargin, 0); err != nil {
			return err
		}
		if tenantID == "" || subjectID == "" || role == "" {
			return errors.NewValidationError("tenantId, subjectId, and roleName are required").At("subjectId", "roleName")
		}
		if s.permitCache != nil {
			s.permitCache.invalidateSubject(subjectID)
		}
		if ackStore, ok := s.revocationStore.(ports.InvalidationAckPort); ok {
			_, ackErr := ackStore.PublishInvalidationWithAck(ctx, subjectID, 1, 500*time.Millisecond)
			recovery.Note(ctx, "invalidation_ack_skipped", ackErr)
		}
		return s.runInUnitOfWork(ctx, tenantID, func(txCtx context.Context) error {
			if err := s.removeUserBinding(txCtx, tenantID, subjectID, role); err != nil {
				return err
			}
			return s.dispatchLifecycleAudit(txCtx, lifecycleAuditSpec{
				tenantID: tenantID, subjectID: subjectID, resource: rbacContracts.ResourceAuth,
				action: rbacContracts.ActionDelete, decision: "PERMIT", reason: "user role unbound",
			})
		})
	}, attribute.String("tenant_id", tenantID), attribute.String("subject_id", subjectID), attribute.String("role", string(role)))
}

func (s *RBACService) GetUserRoles(ctx context.Context, tenantID string, subjectID string) ([]rbacContracts.RoleName, error) {
	return instrument.SpanResult(ctx, rbacSpanPrefix+".get_user_roles", func(ctx context.Context) ([]rbacContracts.RoleName, error) {
		if err := resilience.ValidateDeadlineBudget(ctx, rbacDeadlineMargin, 0); err != nil {
			return nil, err
		}
		if tenantID == "" || subjectID == "" {
			return nil, errors.NewValidationError("tenantId and subjectId are required").At("subjectId")
		}
		if s.bindingRepo != nil {
			return s.bindingRepo.GetUserRoles(ctx, tenantID, subjectID)
		}
		return []rbacContracts.RoleName{}, nil
	}, attribute.String("tenant_id", tenantID), attribute.String("subject_id", subjectID))
}

func (s *RBACService) AuthorizeWithContext(ctx context.Context, req rbacContracts.EvaluationRequest) (rbacContracts.EvaluationResult, error) {
	ctx = observability.WithTenantID(ctx, req.TargetTenantID)
	return instrument.SpanResult(ctx, rbacSpanPrefix+".authorize_with_context", func(ctx context.Context) (rbacContracts.EvaluationResult, error) {
		if err := resilience.ValidateDeadlineBudget(ctx, rbacDeadlineMargin, 0); err != nil {
			return rbacContracts.EvaluationResult{}, err
		}
		return s.authorizeTraced(ctx, req, time.Now())
	}, attribute.String("subject.id", req.Subject.ID), attribute.String("target_tenant", req.TargetTenantID), attribute.String("resource", string(req.Resource)), attribute.String("action", string(req.Action)))
}

func (s *RBACService) authorizeTraced(ctx context.Context, req rbacContracts.EvaluationRequest, now time.Time) (rbacContracts.EvaluationResult, error) {
	if res, err := s.checkSplitBrainForAuth(ctx, req); err != nil {
		return res, err
	}
	req = s.enrichEvaluationRequest(ctx, req)
	bypassCache, cacheKey := shouldBypassPermitCache(req), buildPermitCacheKey(req)
	if !bypassCache && s.permitCache != nil {
		if cached, ok := s.permitCache.get(cacheKey, now); ok {
			recovery.Note(ctx, "audit_enqueue_skipped", s.dispatchAuditDecision(ctx, req, "PERMIT", cached))
			return cached, nil
		}
	}
	return s.evaluateAndFinalizeAuth(ctx, req, now, cacheKey, !bypassCache)
}

func (s *RBACService) checkSplitBrainForAuth(ctx context.Context, req rbacContracts.EvaluationRequest) (rbacContracts.EvaluationResult, error) {
	if !req.GlobalAuthorityDown {
		return rbacContracts.EvaluationResult{}, nil
	}
	isMutation := req.Action == rbacContracts.ActionWrite || req.Action == rbacContracts.ActionDelete || req.Action == rbacContracts.ActionUpdate || req.Action == rbacContracts.ActionAll
	sbRes, sbErr := s.EvaluateSplitBrain(ctx, false, isMutation, time.Duration(req.PolicySnapshotAgeSec)*time.Second)
	if sbErr == nil && sbRes.Granted {
		return rbacContracts.EvaluationResult{}, nil
	}
	return rbacContracts.EvaluationResult{Granted: false, Reason: sbRes.Reason, ViolationCode: sbRes.ViolationCode}, errors.NewForbiddenError(sbRes.Reason)
}

func (s *RBACService) evaluateAndFinalizeAuth(ctx context.Context, req rbacContracts.EvaluationRequest, now time.Time, cacheKey string, cacheable bool) (rbacContracts.EvaluationResult, error) {
	decision := evaluateRulesTraced(ctx, req, now)
	if !decision.Granted {
		return s.handleAuthDeny(ctx, req, decision)
	}
	if decision.ElevatedPermit {
		return s.handleBreakGlassPermit(ctx, req, decision)
	}
	if cacheable && s.permitCache != nil {
		s.permitCache.set(cacheKey, req.Subject.ID, decision, now)
	}
	recovery.Note(ctx, "audit_enqueue_skipped", s.dispatchAuditDecision(ctx, req, "PERMIT", decision))
	return decision, nil
}

func evaluateRulesTraced(ctx context.Context, req rbacContracts.EvaluationRequest, now time.Time) rbacContracts.EvaluationResult {
	var decision rbacContracts.EvaluationResult
	spec := instrument.RoleSpanSpec{Feature: rbacFeatureName, Role: "rules", Op: "evaluate_authorization", MinDepth: instrument.D2}
	_ = instrument.WrapRole(ctx, spec, func(ctx context.Context) error {
		decision = rules.EvaluateAuthorization(req, now)
		instrument.AddEvent(ctx, "rule.decision", attribute.Bool("decision", decision.Granted), attribute.String("rule.id", decision.ViolationCode))
		return nil
	})
	return decision
}

func (s *RBACService) handleAuthDeny(ctx context.Context, req rbacContracts.EvaluationRequest, decision rbacContracts.EvaluationResult) (rbacContracts.EvaluationResult, error) {
	observability.GetLogger().Warn(ctx, "rbac authorization denied",
		observability.String("subject_id", req.Subject.ID), observability.String("resource", string(req.Resource)),
		observability.String("action", string(req.Action)), observability.String("violation_code", decision.ViolationCode),
		observability.String("reason", decision.Reason),
	)
	if err := s.dispatchAuditDecision(ctx, req, "DENY", decision); err != nil {
		s.writeDenyFailoverLog(ctx, req, decision, err)
	}
	return decision, errors.NewForbiddenError(decision.Reason)
}

func (s *RBACService) handleBreakGlassPermit(ctx context.Context, req rbacContracts.EvaluationRequest, decision rbacContracts.EvaluationResult) (rbacContracts.EvaluationResult, error) {
	if err := s.dispatchAuditDecision(ctx, req, "ELEVATED_PERMIT", decision); err != nil {
		observability.GetLogger().Error(ctx, "rbac break-glass audit guarantee failed",
			observability.String("subject_id", req.Subject.ID), observability.String("resource", string(req.Resource)), observability.String("error", err.Error()),
		)
		return rbacContracts.EvaluationResult{Granted: false, Reason: "cannot grant break-glass access without audit guarantee", ViolationCode: "ERR_AUDIT_UNAVAILABLE"}, errors.NewForbiddenError("cannot grant break-glass access without audit guarantee")
	}
	s.emitBreakGlassSIEMAlert(ctx, req, decision)
	return decision, nil
}

func (s *RBACService) PermitCacheSize() int {
	if s.permitCache == nil {
		return 0
	}
	s.permitCache.mu.Lock()
	defer s.permitCache.mu.Unlock()
	return s.permitCache.order.Len()
}

func (s *RBACService) ValidateRoleHierarchy(ctx context.Context, edges map[string][]string) error {
	return instrument.Span(ctx, rbacSpanPrefix+".validate_role_hierarchy", func(ctx context.Context) error {
		if err := resilience.ValidateDeadlineBudget(ctx, rbacDeadlineMargin, 0); err != nil {
			return err
		}
		if err := traceRule(ctx, "validate_role_hierarchy", func() (bool, error) {
			ruleErr := rules.ValidateRoleHierarchyDAG(edges)
			return ruleErr == nil, ruleErr
		}); err != nil {
			observability.GetLogger().Warn(ctx, "rbac role hierarchy validation failed",
				observability.Int("edge_count", len(edges)),
				observability.String("error", err.Error()),
			)
			return err
		}
		return nil
	}, attribute.Int("rbac.edge_count", len(edges)))
}

func (s *RBACService) VerifyImpersonation(ctx context.Context, callerMTLS bool, hasImpersonateGrant bool, targetProtectedAdmin bool) error {
	return instrument.Span(ctx, rbacSpanPrefix+".verify_impersonation", func(ctx context.Context) error {
		if err := traceRule(ctx, "evaluate_impersonation", func() (bool, error) {
			ruleErr := rules.EvaluateImpersonation(callerMTLS, hasImpersonateGrant, targetProtectedAdmin)
			return ruleErr == nil, ruleErr
		}); err != nil {
			observability.GetLogger().Warn(ctx, "rbac impersonation verification failed",
				observability.Bool("caller_mtls", callerMTLS),
				observability.Bool("has_impersonate_grant", hasImpersonateGrant),
				observability.Bool("target_protected_admin", targetProtectedAdmin),
				observability.String("error", err.Error()),
			)
			return err
		}
		return nil
	}, attribute.Bool("caller.mtls", callerMTLS), attribute.Bool("impersonate.grant", hasImpersonateGrant), attribute.Bool("target.protected_admin", targetProtectedAdmin))
}

func (s *RBACService) VerifyDelegationScope(ctx context.Context, isTenantDelegation bool, tokenTenantID string, targetTenantID string) error {
	ctx = observability.WithTenantID(ctx, targetTenantID)
	return instrument.Span(ctx, rbacSpanPrefix+".verify_delegation_scope", func(ctx context.Context) error {
		if err := traceRule(ctx, "evaluate_delegation_scope", func() (bool, error) {
			ruleErr := rules.EvaluateDelegationScope(isTenantDelegation, tokenTenantID, targetTenantID)
			return ruleErr == nil, ruleErr
		}); err != nil {
			observability.GetLogger().Warn(ctx, "rbac delegation scope verification failed",
				observability.Bool("is_tenant_delegation", isTenantDelegation),
				observability.String("token_tenant_id", tokenTenantID),
				observability.String("target_tenant_id", targetTenantID),
				observability.String("error", err.Error()),
			)
			return err
		}
		return nil
	}, attribute.Bool("delegation.tenant_scoped", isTenantDelegation), attribute.String("token.tenant_id", tokenTenantID), attribute.String("target.tenant_id", targetTenantID))
}

func (s *RBACService) EvaluateTaskLease(ctx context.Context, req rbacContracts.TaskExecutionLeaseRequest) (rbacContracts.TaskExecutionLeaseResult, error) {
	return instrument.SpanResult(ctx, rbacSpanPrefix+".evaluate_task_lease", func(ctx context.Context) (rbacContracts.TaskExecutionLeaseResult, error) {
		var res rbacContracts.TaskExecutionLeaseResult
		_ = traceRule(ctx, "evaluate_task_execution_lease", func() (bool, error) {
			res = rules.EvaluateTaskExecutionLease(req)
			return res.Granted, nil
		})
		if !res.Granted {
			observability.GetLogger().Warn(ctx, "task execution lease denied",
				observability.String("violation_code", res.ViolationCode),
				observability.String("reason", res.Reason),
			)
			return res, errors.NewUnauthorizedError(res.Reason)
		}
		return res, nil
	})
}

func (s *RBACService) EvaluateAsyncJobDrift(ctx context.Context, subjectID string, jti string, queueLatency time.Duration, oidcIntrospect func(ctx context.Context) (bool, error)) (rbacContracts.AsyncJobRevocationResult, error) {
	return instrument.SpanResult(ctx, rbacSpanPrefix+".evaluate_async_job_drift", func(ctx context.Context) (rbacContracts.AsyncJobRevocationResult, error) {
		revoked, err := s.checkAsyncRevocation(ctx, subjectID, jti)
		if err != nil {
			return rbacContracts.AsyncJobRevocationResult{Granted: false, Directive: "DISCARD", Reason: constants.ErrRevocationStoreUnavailable, ViolationCode: "ERR_REVOCATION_UNAVAILABLE"}, errors.NewUnauthorizedError(constants.ErrRevocationStoreUnavailable)
		}
		oidcChecked, oidcActive, oidcErr := evalOIDCIntrospectIfNeeded(ctx, revoked, queueLatency, oidcIntrospect)
		var res rbacContracts.AsyncJobRevocationResult
		_ = traceRule(ctx, "evaluate_async_job_revocation_drift", func() (bool, error) {
			res = rules.EvaluateAsyncJobRevocationDrift(revoked, queueLatency, oidcChecked, oidcActive, oidcErr)
			return res.Granted, nil
		})
		if !res.Granted {
			observability.GetLogger().Warn(ctx, "async job drift evaluation denied",
				observability.String("subject_id", subjectID), observability.String("directive", res.Directive),
				observability.String("violation_code", res.ViolationCode), observability.String("reason", res.Reason),
			)
			return res, errors.NewForbiddenError(res.Reason)
		}
		return res, nil
	}, attribute.String("subject.id", subjectID))
}

func (s *RBACService) checkAsyncRevocation(ctx context.Context, subjectID, jti string) (bool, error) {
	if s.revocationStore == nil {
		return false, nil
	}
	revoked, err := s.revocationStore.IsRevoked(ctx, subjectID, jti)
	if err != nil {
		observability.GetLogger().Error(ctx, "async job drift revocation lookup failed",
			observability.String("subject_id", subjectID),
			observability.String("error", err.Error()),
		)
		return false, err
	}
	return revoked, nil
}

func evalOIDCIntrospectIfNeeded(ctx context.Context, revoked bool, queueLatency time.Duration, oidcIntrospect func(ctx context.Context) (bool, error)) (bool, bool, error) {
	if revoked || queueLatency <= rules.MaxPermissibleQueueDrift || oidcIntrospect == nil {
		return false, false, nil
	}
	active, err := oidcIntrospect(ctx)
	return true, active, err
}

func SplitBrainHTTPStatus(directive rbacContracts.SplitBrainDirective) int {
	switch directive {
	case rbacContracts.SplitBrainDirectiveAllow, rbacContracts.SplitBrainDirectiveDegradedAllow:
		return http.StatusOK
	case rbacContracts.SplitBrainDirectiveUnavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusForbidden
	}
}

func (s *RBACService) EvaluateSplitBrain(ctx context.Context, globalAuthorityReachable bool, isRoleMutation bool, snapshotAge time.Duration) (rbacContracts.RegionalSplitBrainResult, error) {
	return instrument.SpanResult(ctx, rbacSpanPrefix+".evaluate_split_brain", func(ctx context.Context) (rbacContracts.RegionalSplitBrainResult, error) {
		var res rbacContracts.RegionalSplitBrainResult
		_ = traceRule(ctx, "evaluate_regional_split_brain", func() (bool, error) {
			res = rules.EvaluateRegionalSplitBrain(globalAuthorityReachable, isRoleMutation, snapshotAge)
			return res.Granted, nil
		})
		res.HTTPStatus = SplitBrainHTTPStatus(res.Directive)
		if !res.Granted {
			observability.GetLogger().Warn(ctx, "regional split-brain guard denied request",
				observability.Bool("is_role_mutation", isRoleMutation),
				observability.String("violation_code", res.ViolationCode),
				observability.String("reason", res.Reason),
			)
			if res.Directive == rbacContracts.SplitBrainDirectiveUnavailable {
				return res, errors.NewDownstreamUnavailableError(res.Reason)
			}
			return res, errors.NewForbiddenError(res.Reason)
		}
		return res, nil
	}, attribute.Bool("is_role_mutation", isRoleMutation))
}

func (s *RBACService) EvaluateStreamingHeartbeat(expiresAt time.Time, sessionStart time.Time) rbacContracts.StreamingHeartbeatResult {
	return rules.EvaluateStreamingSessionHeartbeat(expiresAt, sessionStart, time.Now().UTC())
}

func (s *RBACService) runInUnitOfWork(ctx context.Context, tenantID string, fn func(txCtx context.Context) error) error {
	if s.unitOfWork != nil {
		return s.unitOfWork.Run(db.WithTenantScope(ctx, tenantID), fn)
	}
	return fn(ctx)
}

func (s *RBACService) enrichEvaluationRequest(ctx context.Context, req rbacContracts.EvaluationRequest) rbacContracts.EvaluationRequest {
	req = s.enrichDefaultsAndBreakGlass(ctx, req)
	req = s.addCustomRolePermissions(ctx, req)
	if s.roleDefRepo != nil && len(req.ResolvedRolePermissions) == 0 {
		defs, err := s.roleDefRepo.LoadRolePermissions(ctx)
		recovery.Note(ctx, "default_role_definitions", err)
		if err == nil && len(defs) > 0 {
			edges, edgesErr := s.roleDefRepo.GetRoleHierarchyEdges(ctx)
			recovery.Note(ctx, "flat_role_hierarchy", edgesErr)
			req.ResolvedRolePermissions = rules.FlattenRoleHierarchyPermissions(req.Subject.Roles, req.Subject.GroupMemberships, defs, edges)
		}
	}
	if len(req.Subject.FlattenedPermissions) == 0 {
		req.Subject.FlattenedPermissions = flattenSubjectPermissions(req)
	}
	return req
}

func (s *RBACService) enrichDefaultsAndBreakGlass(ctx context.Context, req rbacContracts.EvaluationRequest) rbacContracts.EvaluationRequest {
	if req.FederationHMACSecret == "" {
		req.FederationHMACSecret = s.federationHMACSecret
	}
	if req.MaxTenantQuota == 0 {
		req.MaxTenantQuota = s.devStagingMaxQuota
	}
	if req.AllowedEndHourUTC == 0 {
		req.AllowedStartHourUTC = s.allowedStartHourUTC
		req.AllowedEndHourUTC = s.allowedEndHourUTC
	}
	if req.BreakGlass != nil && !req.BreakGlass.TicketApproved && s.ticketVerifier != nil {
		approved, err := s.ticketVerifier.VerifyTicketApproval(ctx, req.BreakGlass.TicketID)
		recovery.Note(ctx, "breakglass_ticket_unverified", err)
		if err == nil && approved {
			bgCopy := *req.BreakGlass
			bgCopy.TicketApproved = true
			req.BreakGlass = &bgCopy
		}
	}
	return req
}

func flattenSubjectPermissions(req rbacContracts.EvaluationRequest) map[string]struct{} {
	roleDefs := req.ResolvedRolePermissions
	if len(roleDefs) == 0 {
		roleDefs = rules.DefaultRoleDefinitions
	}
	merged := append([]rbacContracts.Permission(nil), req.Subject.Permissions...)
	for _, r := range req.Subject.Roles {
		merged = append(merged, roleDefs[r]...)
	}
	return rules.BuildPermissionHashset(merged)
}

func (s *RBACService) IssueSignedTaskLease(subjectID string, taskID string, ttl time.Duration) (string, error) {
	if s.taskLeaseHMACSecret == "" || subjectID == "" || taskID == "" || ttl <= 0 {
		return "", errors.NewValidationError("task lease secret, subjectId, taskId, and positive ttl are required")
	}
	exp := time.Now().UTC().Add(ttl).Unix()
	payload := fmt.Sprintf("%s|%s|%d", subjectID, taskID, exp)
	mac := hmac.New(sha256.New, []byte(s.taskLeaseHMACSecret))
	mac.Write([]byte(payload))
	sig := hex.EncodeToString(mac.Sum(nil))
	return payload + "|" + sig, nil
}

func (s *RBACService) VerifySignedTaskLease(leaseToken string, now time.Time) (bool, error) {
	if s.taskLeaseHMACSecret == "" {
		return false, errors.NewUnauthorizedError("task lease secret not configured")
	}
	parts := strings.Split(leaseToken, "|")
	if len(parts) != 4 {
		return false, nil
	}
	exp, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || exp <= now.Unix() {
		return false, nil
	}
	payload := parts[0] + "|" + parts[1] + "|" + parts[2]
	mac := hmac.New(sha256.New, []byte(s.taskLeaseHMACSecret))
	mac.Write([]byte(payload))
	expected := mac.Sum(nil)
	provided, err := hex.DecodeString(parts[3])
	if err != nil {
		return false, nil
	}
	return hmac.Equal(expected, provided), nil
}

func (s *RBACService) EvaluateAsyncJobDriftWithOIDC(ctx context.Context, subjectID string, jti string, rawToken string, queueLatency time.Duration) (rbacContracts.AsyncJobRevocationResult, error) {
	var introspectFn func(ctx context.Context) (bool, error)
	if s.oidcIntrospector != nil {
		introspectFn = func(c context.Context) (bool, error) {
			return s.oidcIntrospector.IntrospectToken(c, rawToken)
		}
	}
	return s.EvaluateAsyncJobDrift(ctx, subjectID, jti, queueLatency, introspectFn)
}

func (s *RBACService) ClaimExclusiveRoleBinding(ctx context.Context, tenantID string, subjectID string, role rbacContracts.RoleName) error {
	return instrument.Span(ctx, rbacSpanPrefix+".claim_exclusive_role_binding", func(ctx context.Context) error {
		if err := resilience.ValidateDeadlineBudget(ctx, rbacDeadlineMargin, 0); err != nil {
			return err
		}
		if tenantID == "" || subjectID == "" || role == "" {
			return errors.NewValidationError("tenantId, subjectId, and roleName are required").At("subjectId", "roleName")
		}
		if s.exclusiveClaimRepo == nil {
			return errors.NewInternalError("exclusive claim repository is not configured")
		}
		if err := rules.RequireRequestQueue(role); err != nil {
			return err
		}
		return s.runInUnitOfWork(ctx, tenantID, func(txCtx context.Context) error {
			if err := s.exclusiveClaimRepo.ClaimExclusiveRoleBinding(txCtx, tenantID, subjectID, role); err != nil {
				return err
			}
			return s.dispatchLifecycleAudit(txCtx, lifecycleAuditSpec{
				tenantID: tenantID, subjectID: subjectID, resource: rbacContracts.ResourceAuth,
				action: rbacContracts.ActionWrite, decision: "PERMIT", reason: "exclusive role binding claimed",
			})
		})
	}, attribute.String("tenant_id", tenantID), attribute.String("subject_id", subjectID), attribute.String("role", string(role)))
}

func (s *RBACService) TrackStreamingSession(sessionID, subjectID, jti string, conn io.Closer, expiresAt time.Time) {
	if sessionID == "" || conn == nil {
		return
	}
	s.streamingSessions.Store(sessionID, activeStreamingSession{
		subjectID: subjectID,
		jti:       jti,
		conn:      conn,
		expiresAt: expiresAt,
		startedAt: time.Now().UTC(),
	})
}

func (s *RBACService) ReapExpiredStreamingSessions(ctx context.Context) int {
	reaped := 0
	_ = instrument.Span(ctx, rbacSpanPrefix+".reap_expired_streaming_sessions", func(ctx context.Context) error {
		reaped = s.reapStreams(ctx)
		return nil
	})
	return reaped
}

func (s *RBACService) reapStreams(ctx context.Context) int {
	now := time.Now().UTC()
	reaped := 0
	s.streamingSessions.Range(func(key, value interface{}) bool {
		sessionID := key.(string)
		sess := value.(activeStreamingSession)
		res := rules.EvaluateStreamingSessionHeartbeat(sess.expiresAt, sess.startedAt, now)
		if res.Terminate || s.streamRevoked(ctx, sess) {
			recovery.Note(ctx, "stream_close_failed", sess.conn.Close())
			s.streamingSessions.Delete(sessionID)
			reaped++
			observability.GetLogger().Warn(ctx, "terminated expired streaming session",
				observability.String("session_id", sessionID),
				observability.String("duration", res.SessionDuration.String()),
			)
		}
		return true
	})
	return reaped
}

// streamRevoked reads the shared store so a revocation made on another replica also closes the stream.
// An unreadable store counts as revoked (fail closed).
func (s *RBACService) streamRevoked(ctx context.Context, sess activeStreamingSession) bool {
	if s.revocationStore == nil {
		return false
	}
	revoked, err := s.revocationStore.IsRevoked(ctx, sess.subjectID, sess.jti)
	recovery.Note(ctx, "revocation_fail_closed", err)
	return revoked || err != nil
}

func (s *RBACService) emitBreakGlassSIEMAlert(ctx context.Context, req rbacContracts.EvaluationRequest, decision rbacContracts.EvaluationResult) {
	if s.siemAlertEmitter == nil {
		return
	}
	recovery.Note(ctx, "siem_alert_skipped", s.siemAlertEmitter.EmitSecurityAlert(ctx, rbacContracts.RBACAuditEvent{
		ID:            fmt.Sprintf("rbac-siem-%s", ids.Hex(13)),
		TenantID:      req.TargetTenantID,
		SubjectID:     req.Subject.ID,
		Resource:      req.Resource,
		Action:        req.Action,
		Decision:      "ELEVATED_PERMIT",
		Reason:        decision.Reason,
		ViolationCode: decision.ViolationCode,
		OccurredAt:    time.Now().UTC(),
	}))
}

func (s *RBACService) loadGrant(ctx context.Context, tenantID string, grantID string) (*rbacContracts.AccessGrantRecord, error) {
	if s.grantRepo == nil {
		return nil, nil
	}
	return s.grantRepo.GetGrant(ctx, tenantID, grantID)
}

func (s *RBACService) findActiveGrants(ctx context.Context, tenantID string, subjectID string) ([]rbacContracts.AccessGrantRecord, error) {
	if tenantID == "" {
		return nil, errors.NewValidationError("tenantId is required")
	}
	if s.grantRepo != nil {
		return s.grantRepo.ListActiveGrants(ctx, tenantID, subjectID)
	}
	return []rbacContracts.AccessGrantRecord{}, nil
}

func (s *RBACService) validateJITPolicy(req rbacContracts.AccessGrantRequest) error {
	return rules.ValidateJITRequest(req)
}

func (s *RBACService) persistGrant(ctx context.Context, record rbacContracts.AccessGrantRecord) error {
	if s.grantRepo == nil {
		return nil
	}
	return s.grantRepo.SaveGrant(ctx, record)
}

func (s *RBACService) persistRevokeGrant(ctx context.Context, tenantID string, grantID string) error {
	if s.grantRepo == nil {
		return nil
	}
	return s.grantRepo.RevokeGrant(ctx, tenantID, grantID)
}

func (s *RBACService) persistUserBinding(ctx context.Context, binding rbacContracts.UserBindingRecord) error {
	if s.bindingRepo == nil {
		return nil
	}
	return s.bindingRepo.BindUserRole(ctx, binding)
}

func (s *RBACService) removeUserBinding(ctx context.Context, tenantID string, subjectID string, role rbacContracts.RoleName) error {
	if s.bindingRepo == nil {
		return nil
	}
	return s.bindingRepo.UnbindUserRole(ctx, tenantID, subjectID, role)
}

func (s *RBACService) dispatchAuditDecision(ctx context.Context, req rbacContracts.EvaluationRequest, decisionLabel string, res rbacContracts.EvaluationResult) error {
	if s.auditOutbox == nil {
		return nil
	}
	tenantID := strings.TrimSpace(req.TargetTenantID)
	if tenantID == "" {
		tenantID = strings.TrimSpace(req.Subject.TenantID)
	}
	if tenantID == "" {
		tenantID = "_unauthenticated"
	}
	subjectID := strings.TrimSpace(req.Subject.ID)
	if subjectID == "" {
		subjectID = "anonymous"
	}
	return instrument.Span(ctx, rbacSpanPrefix+".dispatch_audit_decision", func(ctx context.Context) error {
		return s.auditOutbox.EnqueueAuditEvent(ctx, rbacContracts.RBACAuditEvent{
			ID:            fmt.Sprintf("rbac-aud-%s", ids.Hex(13)),
			TenantID:      tenantID,
			SubjectID:     subjectID,
			Resource:      req.Resource,
			Action:        req.Action,
			Decision:      decisionLabel,
			Reason:        res.Reason,
			ViolationCode: res.ViolationCode,
			OccurredAt:    time.Now().UTC(),
		})
	}, attribute.String("rbac.decision", decisionLabel), attribute.String("subject.id", subjectID), attribute.String("target.tenant_id", tenantID))
}

type lifecycleAuditSpec struct {
	tenantID  string
	subjectID string
	resource  rbacContracts.Resource
	action    rbacContracts.Action
	decision  string
	reason    string
}

func (s *RBACService) dispatchLifecycleAudit(ctx context.Context, spec lifecycleAuditSpec) error {
	if s.auditOutbox == nil || spec.tenantID == "" || spec.subjectID == "" {
		return nil
	}
	return s.auditOutbox.EnqueueAuditEvent(ctx, rbacContracts.RBACAuditEvent{
		ID: fmt.Sprintf("rbac-aud-%s", ids.Hex(13)), TenantID: spec.tenantID, SubjectID: spec.subjectID,
		Resource: spec.resource, Action: spec.action, Decision: spec.decision, Reason: spec.reason, OccurredAt: time.Now().UTC(),
	})
}

func (s *RBACService) writeDenyFailoverLog(ctx context.Context, req rbacContracts.EvaluationRequest, res rbacContracts.EvaluationResult, outboxErr error) {
	observability.GetLogger().Error(ctx, "rbac deny audit outbox failed; writing local failover log",
		observability.String("subject_id", req.Subject.ID),
		observability.String("error", outboxErr.Error()),
	)
	event := rbacContracts.RBACAuditEvent{
		ID:            fmt.Sprintf("rbac-failover-%s", ids.Hex(13)),
		TenantID:      req.TargetTenantID,
		SubjectID:     req.Subject.ID,
		Resource:      req.Resource,
		Action:        req.Action,
		Decision:      "DENY",
		Reason:        res.Reason,
		ViolationCode: res.ViolationCode,
		OccurredAt:    time.Now().UTC(),
	}
	payload, err := json.Marshal(event)
	if err != nil {
		recovery.Note(ctx, "failover_log_lost", instrument.FromExternal(err))
		return
	}
	logPath := filepath.Join(os.TempDir(), constants.RBACDenyFailoverLogName)
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		recovery.Note(ctx, "failover_log_lost", instrument.FromExternal(err))
		return
	}
	defer f.Close()
	_, err = f.Write(append(payload, '\n'))
	recovery.Note(ctx, "failover_log_lost", instrument.FromExternal(err))
}

func transitionGrantTraced(ctx context.Context, currentStatus string) (string, error) {
	var next string
	spec := instrument.RoleSpanSpec{Feature: rbacFeatureName, Role: "machine", Op: "transition", MinDepth: instrument.D2}
	err := instrument.WrapRole(ctx, spec, func(ctx context.Context) error {
		var transitionErr error
		next, transitionErr = transitionGrantForRevoke(currentStatus)
		instrument.AddEvent(ctx, "state.transition", attribute.String("from", currentStatus), attribute.String("to", next))
		return transitionErr
	})
	return next, err
}

func transitionGrantForRevoke(currentStatus string) (string, error) {
	next, ok := machines.TransitionGrantStatus(currentStatus, machines.GrantEventRevoke)
	if !ok {
		return currentStatus, errors.NewConflictError("grant cannot transition to REVOKED from current state")
	}
	return next, nil
}

func buildInitialGrantRecord(req rbacContracts.AccessGrantRequest, now time.Time) rbacContracts.AccessGrantRecord {
	expiresAt := now.Add(time.Duration(req.DurationSeconds) * time.Second)
	return rbacContracts.AccessGrantRecord{
		ID:              req.ID,
		TenantID:        req.TenantID,
		SubjectID:       req.SubjectID,
		TargetNamespace: req.TargetNamespace,
		Role:            req.Role,
		Reason:          req.Reason,
		DurationSeconds: req.DurationSeconds,
		ApprovedBy:      req.ApproverRole,
		Status:          "ACTIVE",
		ExpiresAt:       expiresAt,
		IdempotencyKey:  req.IdempotencyKey,
		Version:         1,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
}

func clampPageSize(requested int, max int) int {
	if requested <= 0 {
		return rbacDefaultPageSize
	}
	if requested > max {
		return max
	}
	return requested
}

func decodeCursor(cursor string) int {
	if cursor == "" {
		return 0
	}
	val, err := strconv.Atoi(cursor)
	if err != nil || val < 0 {
		return 0
	}
	return val
}

func shouldBypassPermitCache(req rbacContracts.EvaluationRequest) bool {
	if req.BreakGlass != nil {
		return true
	}
	if strings.EqualFold(req.TargetEnvironment, rbacContracts.EnvProduction) {
		return !strings.EqualFold(string(req.Action), string(rbacContracts.ActionRead))
	}
	return false
}

func buildPermitCacheKey(req rbacContracts.EvaluationRequest) string {
	roles := make([]string, len(req.Subject.Roles))
	for i, r := range req.Subject.Roles {
		roles[i] = string(r)
	}
	return fmt.Sprintf(
		"%s|%s|%s|%s|%s|%s|%s|%t|%t|%t|%s|%v",
		req.Subject.ID,
		req.Subject.TenantID,
		req.TargetTenantID,
		string(req.Resource),
		string(req.Action),
		req.TargetEnvironment,
		req.ResourceClassification,
		req.ChangeFreezeActive,
		req.RequireStepUpMFA,
		req.Subject.MFAVerified,
		strings.Join(roles, ","),
		req.Subject.Permissions,
	)
}
