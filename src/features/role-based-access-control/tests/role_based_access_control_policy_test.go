package tests

import (
	"net/http"

	"testing"
	"time"

	rbacContracts "internal-developer-platform/src/features/role-based-access-control/internal/contracts"
	"internal-developer-platform/src/features/role-based-access-control/internal/domain/rules"

	"internal-developer-platform/src/features/role-based-access-control/internal/service"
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
