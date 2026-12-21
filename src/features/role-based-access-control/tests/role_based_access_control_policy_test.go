package tests

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	restv1 "internal-developer-platform/src/features/role-based-access-control/internal/api/rest/v1"
	rbacContracts "internal-developer-platform/src/features/role-based-access-control/internal/contracts"
	"internal-developer-platform/src/features/role-based-access-control/internal/domain/rules"
	"internal-developer-platform/src/features/role-based-access-control/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/role-based-access-control/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

func TestValidateJITApprover_RejectsSelfAndForeignApproval(t *testing.T) {
	approver := rbacContracts.Subject{ID: "admin-1", TenantID: "tenant-a", Roles: []rbacContracts.RoleName{rbacContracts.RolePlatformAdmin}}
	req := rbacContracts.AccessGrantRequest{
		ID: "grant-1", TenantID: "tenant-a", SubjectID: "dev-1", Role: "Developer", TargetNamespace: "payments",
		DurationSeconds: 600, Reason: "incident 4211 debugging", ApproverRole: "PlatformAdmin",
	}
	if err := rules.ValidateJITApprover(approver, req); err != nil {
		t.Fatalf("expected approval, got %v", err)
	}
	self, foreign, unheld := req, req, req
	self.SubjectID, foreign.TenantID, unheld.ApproverRole = approver.ID, "tenant-b", "SecurityLead"
	for name, bad := range map[string]rbacContracts.AccessGrantRequest{"self": self, "foreign tenant": foreign, "role not held": unheld} {
		if err := rules.ValidateJITApprover(approver, bad); err == nil {
			t.Fatalf("%s: expected the grant to be refused", name)
		}
	}
}

func TestRBACExplicitDenyAndRootGuardrails(t *testing.T) {
	now := time.Now()
	devWithDeny := rbacContracts.Subject{
		ID:       "dev-1",
		TenantID: "t1",
		Roles:    []rbacContracts.RoleName{rbacContracts.RoleDeveloper},
		DenyPermissions: []rbacContracts.Permission{
			{Resource: rbacContracts.ResourceServiceCatalog, Action: rbacContracts.ActionWrite},
		},
	}
	res := rules.EvaluateAuthorization(rbacContracts.EvaluationRequest{
		Subject:        devWithDeny,
		TargetTenantID: "t1",
		Resource:       rbacContracts.ResourceServiceCatalog,
		Action:         rbacContracts.ActionWrite,
	}, now)
	if res.Granted || res.ViolationCode != "ERR_EXPLICIT_DENY" {
		t.Fatalf("expected ERR_EXPLICIT_DENY, got %+v", res)
	}

	admin := rbacContracts.Subject{
		ID:    "admin-1",
		Roles: []rbacContracts.RoleName{rbacContracts.RolePlatformAdmin},
	}
	guardRes := rules.EvaluateAuthorization(rbacContracts.EvaluationRequest{
		Subject:  admin,
		Resource: rbacContracts.ResourceAuditLogs,
		Action:   rbacContracts.ActionDelete,
	}, now)
	if guardRes.Granted || guardRes.ViolationCode != "ERR_ROOT_GUARDRAIL" {
		t.Fatalf("expected ERR_ROOT_GUARDRAIL, got %+v", guardRes)
	}
}

func TestRBACWildcardDestructiveExclusionAndABAC(t *testing.T) {
	now := time.Now()
	sub := rbacContracts.Subject{
		ID:             "dev-2",
		TenantID:       "t1",
		MFAVerified:    false,
		Classification: "internal",
		Permissions: []rbacContracts.Permission{
			{Resource: rbacContracts.ResourceServiceCatalog, Action: rbacContracts.ActionAll},
		},
	}
	res := rules.EvaluateAuthorization(rbacContracts.EvaluationRequest{
		Subject:        sub,
		TargetTenantID: "t1",
		Resource:       rbacContracts.ResourceServiceCatalog,
		Action:         rbacContracts.ActionDelete,
	}, now)
	if res.Granted {
		t.Fatal("Case 09: wildcard * must not grant destructive delete action")
	}

	freezeRes := rules.EvaluateAuthorization(rbacContracts.EvaluationRequest{
		Subject:            sub,
		TargetTenantID:     "t1",
		Resource:           rbacContracts.ResourceServiceCatalog,
		Action:             rbacContracts.ActionWrite,
		TargetEnvironment:  rbacContracts.EnvProduction,
		ChangeFreezeActive: true,
	}, now)
	if freezeRes.Granted || freezeRes.ViolationCode != "ERR_CHANGE_FREEZE" {
		t.Fatalf("expected ERR_CHANGE_FREEZE, got %+v", freezeRes)
	}

	mfaRes := rules.EvaluateAuthorization(rbacContracts.EvaluationRequest{
		Subject:           sub,
		TargetTenantID:    "t1",
		Resource:          rbacContracts.ResourceServiceCatalog,
		Action:            rbacContracts.ActionWrite,
		TargetEnvironment: rbacContracts.EnvProduction,
		RequireStepUpMFA:  true,
	}, now)
	if mfaRes.Granted || mfaRes.ViolationCode != "ERR_STEP_UP_MFA_REQUIRED" {
		t.Fatalf("expected ERR_STEP_UP_MFA_REQUIRED, got %+v", mfaRes)
	}
}

func TestRBACRoleHierarchyDAGAndEdgeCases(t *testing.T) {
	cyclic := map[string][]string{
		"dev":     {"lead"},
		"lead":    {"manager"},
		"manager": {"dev"},
	}
	if err := rules.ValidateRoleHierarchyDAG(cyclic); err == nil {
		t.Fatal("P1-04: expected cycle detection error")
	}

	deep := map[string][]string{
		"l1": {"l2"}, "l2": {"l3"}, "l3": {"l4"}, "l4": {"l5"}, "l5": {"l6"},
	}
	if err := rules.ValidateRoleHierarchyDAG(deep); err == nil {
		t.Fatal("Case 06: expected max depth > 5 error")
	}

	if err := rules.EvaluateImpersonation(false, true, false); err == nil {
		t.Fatal("Case 03: expected mTLS error")
	}
	if err := rules.EvaluateDelegationScope(false, "t1", "t1"); err == nil {
		t.Fatal("Case 04: expected confused deputy error")
	}
}

func TestRBACBreakGlassAuditFailSafe(t *testing.T) {
	verifier := adapters.NewJWTTokenVerifierAdapter("secret-key", "idp")
	revStore := newTestRevocationStore()
	svc := service.NewRBACService(verifier, revStore)
	svc.SetAuditOutbox(adapters.NewPostgresRBACAuditOutboxAdapter(closedDatabase(t)))

	_, err := svc.AuthorizeWithContext(context.Background(), rbacContracts.EvaluationRequest{
		Subject:        rbacContracts.Subject{ID: "oncall-1", TenantID: "t1"},
		TargetTenantID: "t1",
		Resource:       rbacContracts.ResourceInfrastructure,
		Action:         rbacContracts.ActionWrite,
		BreakGlass: &rbacContracts.BreakGlassContext{
			TicketID:            "INC-9001",
			TicketApproved:      true,
			TTLSeconds:          1800,
			Tier0Prod:           true,
			DualApprovalGranted: true,
		},
	})
	if err == nil {
		t.Fatal("P0-03: expected break-glass to fail closed when audit outbox fails")
	}
}

func TestRBACEdgeCases01_02_07_08_10(t *testing.T) {
	leaseOK := rules.EvaluateTaskExecutionLease(rbacContracts.TaskExecutionLeaseRequest{
		TokenExpired:          true,
		IsIdempotentBatchStep: true,
		HasSignedTaskLease:    true,
		LeaseExpired:          false,
	})
	if !leaseOK.Granted || leaseOK.Directive != "ALLOW_LEASE" {
		t.Fatalf("Case 01: expected ALLOW_LEASE, got %+v", leaseOK)
	}
	leaseAbort := rules.EvaluateTaskExecutionLease(rbacContracts.TaskExecutionLeaseRequest{
		TokenExpired:          true,
		IsIdempotentBatchStep: true,
		HasSignedTaskLease:    false,
		RefreshSucceeded:      false,
	})
	if leaseAbort.Granted || leaseAbort.Directive != "ABORT" {
		t.Fatalf("Case 01: expected ABORT, got %+v", leaseAbort)
	}

	driftDenied := rules.EvaluateAsyncJobRevocationDrift(false, 6*time.Minute, true, false, nil)
	if driftDenied.Granted || driftDenied.ViolationCode != "ERR_OIDC_INACTIVE" {
		t.Fatalf("Case 02: expected OIDC introspect deny, got %+v", driftDenied)
	}
	driftAllowed := rules.EvaluateAsyncJobRevocationDrift(false, 2*time.Minute, false, false, nil)
	if !driftAllowed.Granted {
		t.Fatalf("Case 02: expected job dispatch within 5m drift, got %+v", driftAllowed)
	}

	splitMutation := rules.EvaluateRegionalSplitBrain(false, true, 10*time.Minute)
	if splitMutation.Granted || splitMutation.Directive != rbacContracts.SplitBrainDirectiveUnavailable {
		t.Fatalf("Case 07: expected UNAVAILABLE directive for role mutation during partition, got %+v", splitMutation)
	}
	splitDeploy := rules.EvaluateRegionalSplitBrain(false, false, 90*time.Minute)
	if !splitDeploy.Granted || !splitDeploy.Degraded || splitDeploy.Directive != rbacContracts.SplitBrainDirectiveDegradedAllow || splitDeploy.WarningHeader == "" {
		t.Fatalf("Case 07: expected DEGRADED_ALLOW within 2h grace window, got %+v", splitDeploy)
	}
	splitExpired := rules.EvaluateRegionalSplitBrain(false, false, 3*time.Hour)
	if splitExpired.Granted || splitExpired.Directive != rbacContracts.SplitBrainDirectiveDeny {
		t.Fatalf("Case 07: expected DENY directive when snapshot > 2h, got %+v", splitExpired)
	}
	if service.SplitBrainHTTPStatus(splitMutation.Directive) != http.StatusServiceUnavailable ||
		service.SplitBrainHTTPStatus(splitDeploy.Directive) != http.StatusOK ||
		service.SplitBrainHTTPStatus(splitExpired.Directive) != http.StatusForbidden {
		t.Fatalf("unexpected SplitBrainHTTPStatus mapping")
	}

	if err := rules.EvaluateExclusiveRoleClaim(1); err != nil {
		t.Fatalf("Case 08: expected exclusive role claim success on 1 row, got %v", err)
	}
	if err := rules.EvaluateExclusiveRoleClaim(0); err == nil {
		t.Fatal("Case 08: expected conflict error on 0 rows affected")
	}

	now := time.Now()
	hbTerminate := rules.EvaluateStreamingSessionHeartbeat(now.Add(-1*time.Minute), now, now.Add(-31*time.Minute))
	if !hbTerminate.Terminate {
		t.Fatalf("Case 10: expected terminate when JIT grant expired, got %+v", hbTerminate)
	}
	hbActive := rules.EvaluateStreamingSessionHeartbeat(now.Add(10*time.Minute), now, now.Add(-5*time.Minute))
	if hbActive.Terminate {
		t.Fatalf("Case 10: expected active session when JIT grant valid, got %+v", hbActive)
	}
}

func TestRBACPermitCacheAndAuditOutbox(t *testing.T) {
	verifier := adapters.NewJWTTokenVerifierAdapter("secret-key", "idp")
	database := openDatabase(t)
	revStore := newTestRevocationStore()
	pgBindings := adapters.NewPostgresRBACAdapter(database)
	pgOutbox := adapters.NewPostgresRBACAuditOutboxAdapter(database)
	tenantID := uniqueID("t-cache")

	svc := service.NewRBACService(verifier, revStore)
	svc.SetUserBindingRepository(pgBindings)
	svc.SetAuditOutbox(pgOutbox)

	ctx := context.Background()
	sub := rbacContracts.Subject{
		ID:          uniqueID("dev-cache"),
		TenantID:    tenantID,
		Roles:       []rbacContracts.RoleName{rbacContracts.RoleDeveloper},
		MFAVerified: true,
	}

	res, err := svc.AuthorizeWithContext(ctx, rbacContracts.EvaluationRequest{
		Subject:           sub,
		TargetTenantID:    tenantID,
		Resource:          rbacContracts.ResourceServiceCatalog,
		Action:            rbacContracts.ActionRead,
		TargetEnvironment: rbacContracts.EnvStaging,
	})
	if err != nil || !res.Granted {
		t.Fatalf("expected permit, got %+v err=%v", res, err)
	}
	if svc.PermitCacheSize() != 1 {
		t.Fatalf("expected 1 cached permit entry, got %d", svc.PermitCacheSize())
	}

	_, err = svc.AuthorizeWithContext(ctx, rbacContracts.EvaluationRequest{
		Subject:           sub,
		TargetTenantID:    tenantID,
		Resource:          rbacContracts.ResourceServiceCatalog,
		Action:            rbacContracts.ActionWrite,
		TargetEnvironment: rbacContracts.EnvProduction,
	})
	if err != nil {
		t.Fatalf("expected production mutation permit, got err=%v", err)
	}
	if svc.PermitCacheSize() != 1 {
		t.Fatalf("Case 05: production mutation must bypass permit cache, got size %d", svc.PermitCacheSize())
	}

	_, err = svc.AuthorizeWithContext(ctx, rbacContracts.EvaluationRequest{
		Subject:           sub,
		TargetTenantID:    tenantID,
		Resource:          rbacContracts.ResourceSecrets,
		Action:            rbacContracts.ActionDelete,
		TargetEnvironment: rbacContracts.EnvStaging,
	})
	if err == nil {
		t.Fatal("expected deny for secrets delete")
	}
	if svc.PermitCacheSize() != 1 {
		t.Fatalf("Tier 6: DENY must never be cached, got size %d", svc.PermitCacheSize())
	}

	_ = pgBindings.BindUserRole(ctx, rbacContracts.UserBindingRecord{
		SubjectID: sub.ID,
		TenantID:  tenantID,
		RoleName:  rbacContracts.RoleDeveloper,
	})
	if err := svc.UnbindUserRole(ctx, tenantID, sub.ID, rbacContracts.RoleDeveloper); err != nil {
		t.Fatalf("unbind failed: %v", err)
	}
	if svc.PermitCacheSize() != 0 {
		t.Fatalf("expected cache invalidated on UnbindUserRole, got size %d", svc.PermitCacheSize())
	}

	_, _ = svc.AuthorizeWithContext(ctx, rbacContracts.EvaluationRequest{
		Subject:           sub,
		TargetTenantID:    tenantID,
		Resource:          rbacContracts.ResourceServiceCatalog,
		Action:            rbacContracts.ActionRead,
		TargetEnvironment: rbacContracts.EnvStaging,
	})
	if svc.PermitCacheSize() != 1 {
		t.Fatalf("expected cache repopulated, got size %d", svc.PermitCacheSize())
	}
	if err := svc.RevokeSubject(ctx, sub.ID); err != nil {
		t.Fatalf("revoke subject failed: %v", err)
	}
	if svc.PermitCacheSize() != 0 {
		t.Fatalf("expected cache invalidated on RevokeSubject, got size %d", svc.PermitCacheSize())
	}

	var eventCount int
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM role_based_access_control.rbac_audit_outbox WHERE tenant_id = $1`, tenantID).Scan(&eventCount); err != nil {
		t.Fatalf("count audit outbox events failed: %v", err)
	}
	if eventCount < 4 {
		t.Fatalf("expected at least 4 audit outbox events, got %d", eventCount)
	}
	nilDBOutbox := adapters.NewPostgresRBACAuditOutboxAdapter(nil)
	if err := nilDBOutbox.EnqueueAuditEvent(ctx, rbacContracts.RBACAuditEvent{ID: uniqueID("evt"), TenantID: tenantID}); err == nil {
		t.Fatal("expected error from PostgresRBACAuditOutboxAdapter with nil DB")
	}
}

func TestRBACHandlerRejectsMismatchedTenantOnUnbindAndClaim(t *testing.T) {
	verifier := adapters.NewJWTTokenVerifierAdapter("secret-key", "idp")
	svc := service.NewRBACService(verifier, newTestRevocationStore())
	handler := restv1.NewRBACHandler(svc)
	principal := &authz.SubjectContext{
		ID:       "admin-a",
		TenantID: "tenant-a",
		Roles:    []string{string(rbacContracts.RolePlatformAdmin)},
	}

	unbindReq := httptest.NewRequest(http.MethodDelete, "/api/v1/auth/bindings", strings.NewReader(`{"subjectId":"u1","tenantId":"tenant-b","roleName":"Developer"}`))
	unbindReq = unbindReq.WithContext(context.WithValue(unbindReq.Context(), middleware.SubjectContextKey, principal))
	unbindRec := httptest.NewRecorder()
	handler.UnbindUserRole(unbindRec, unbindReq)
	if unbindRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on cross-tenant UnbindUserRole, got %d body=%s", unbindRec.Code, unbindRec.Body.String())
	}

	claimReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/bindings/claim", strings.NewReader(`{"subjectId":"u1","tenantId":"tenant-b","roleName":"Developer"}`))
	claimReq = claimReq.WithContext(context.WithValue(claimReq.Context(), middleware.SubjectContextKey, principal))
	claimRec := httptest.NewRecorder()
	handler.ClaimExclusiveRoleBinding(claimRec, claimReq)
	if claimRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on cross-tenant ClaimExclusiveRoleBinding, got %d body=%s", claimRec.Code, claimRec.Body.String())
	}

	bindReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/bindings", strings.NewReader(`{"subjectId":"u1","roleName":"Developer"}`))
	bindReq.Header.Set("X-Tenant-Id", "tenant-b")
	bindReq = bindReq.WithContext(context.WithValue(bindReq.Context(), middleware.SubjectContextKey, principal))
	bindRec := httptest.NewRecorder()
	handler.BindUserRole(bindRec, bindReq)
	if bindRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when X-Tenant-Id differs from SubjectContext on BindUserRole, got %d body=%s", bindRec.Code, bindRec.Body.String())
	}

	unauthBindReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/bindings", strings.NewReader(`{"subjectId":"u1","roleName":"Developer"}`))
	unauthBindReq.Header.Set("X-Tenant-Id", "tenant-b")
	unauthBindRec := httptest.NewRecorder()
	handler.BindUserRole(unauthBindRec, unauthBindReq)
	if unauthBindRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when SubjectContext is missing on BindUserRole, got %d body=%s", unauthBindRec.Code, unauthBindRec.Body.String())
	}

	nilRedis := adapters.NewRedisRevocationAdapter("", time.Second)
	if acquired, err := nilRedis.TryAcquireLeaderLease(context.Background(), "k", time.Minute); acquired || err == nil {
		t.Fatalf("expected TryAcquireLeaderLease to fail closed when client is nil, got acquired=%v err=%v", acquired, err)
	}
	if revoked, err := nilRedis.IsRevoked(context.Background(), "u1", "j1"); revoked || err == nil {
		t.Fatalf("expected IsRevoked to fail closed when client is nil, got revoked=%v err=%v", revoked, err)
	}
}
