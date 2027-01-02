/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OBSERVABILITY <-> PLATFORM AUDIT TRAIL BRIDGE (X-03, API-INV-08)

 1. Role:
    - Records a monitoring connection change or an orchestrator deletion in the platform audit trail, naming the verified principal.
 2. Invariants:
    - An error is returned to the caller, which then refuses the change.
    - Zero inline comments below this header.
*/
package bridges

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	platformaudittrail "internal-developer-platform/src/features/platform-audit-trail"
)

const (
	obsAuditBridgeID = "centralized-observability-platform-audit-trail"
	obsAuditSource   = "centralized-observability"
	orcAuditBridgeID = "deployment-orchestrator-audit-trail"
	orcAuditSource   = "deployment-orchestrator"
	gitAuditBridgeID = "gitops-reconciliation-audit-trail"
	gitAuditSource   = "gitops-reconciliation"
	tplAuditBridgeID = "service-templates-audit-trail"
	tplAuditSource   = "service-templates"
	incAuditBridgeID = "incident-management-audit-trail"
	incAuditSource   = "incident-management"
	obsAuditOutcome  = "success"
)

type ObservabilityAuditBridge struct {
	audit      *platformaudittrail.PlatformAuditTrailModule
	hopTimeout time.Duration
	id, source string
}

func NewObservabilityAuditBridge(audit *platformaudittrail.PlatformAuditTrailModule, hopTimeout time.Duration) *ObservabilityAuditBridge {
	return &ObservabilityAuditBridge{audit: audit, hopTimeout: hopTimeout, id: obsAuditBridgeID, source: obsAuditSource}
}

func NewOrchestratorAuditBridge(audit *platformaudittrail.PlatformAuditTrailModule, hopTimeout time.Duration) *ObservabilityAuditBridge {
	return &ObservabilityAuditBridge{audit: audit, hopTimeout: hopTimeout, id: orcAuditBridgeID, source: orcAuditSource}
}

func NewGitOpsAuditBridge(audit *platformaudittrail.PlatformAuditTrailModule, hopTimeout time.Duration) *ObservabilityAuditBridge {
	return &ObservabilityAuditBridge{audit: audit, hopTimeout: hopTimeout, id: gitAuditBridgeID, source: gitAuditSource}
}

func NewServiceTemplatesAuditBridge(audit *platformaudittrail.PlatformAuditTrailModule, hopTimeout time.Duration) *ObservabilityAuditBridge {
	return &ObservabilityAuditBridge{audit: audit, hopTimeout: hopTimeout, id: tplAuditBridgeID, source: tplAuditSource}
}

func NewIncidentAuditBridge(audit *platformaudittrail.PlatformAuditTrailModule, hopTimeout time.Duration) *ObservabilityAuditBridge {
	return &ObservabilityAuditBridge{audit: audit, hopTimeout: hopTimeout, id: incAuditBridgeID, source: incAuditSource}
}

func (b *ObservabilityAuditBridge) Record(ctx context.Context, tenantID, actorID, verb, targetType, targetID string) error {
	_, err := runBridgeCall(ctx, bridgeCallSpec{
		spanName: "bridge.observability_audit.record", integrationID: b.id,
		operation: "record_audit", hopTimeout: b.hopTimeout,
		providerNil: b.audit == nil, providerName: "platform audit trail",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID)},
	}, struct{}{}, func(callCtx context.Context) (struct{}, error) {
		id, err := uuid.NewV7()
		if err != nil {
			return struct{}{}, err
		}
		return struct{}{}, b.audit.Record(callCtx, platformaudittrail.AuditEvent{
			ID: id.String(), Source: b.source, Type: b.source + ".audit." + verb + ".v1",
			Time: time.Now().UTC(), Subject: targetID, TenantID: tenantID,
			Data: platformaudittrail.EventData{
				Actor:   platformaudittrail.Actor{SubjectID: actorID, TenantID: tenantID},
				Action:  platformaudittrail.Action{Verb: verb, Service: b.source},
				Target:  platformaudittrail.TargetResource{Type: targetType, ResourceID: targetID, TenantID: tenantID},
				Outcome: platformaudittrail.Outcome{Status: obsAuditOutcome},
			},
		})
	})
	return err
}
