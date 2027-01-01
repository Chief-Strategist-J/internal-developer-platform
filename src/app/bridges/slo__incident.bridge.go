/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO <-> INCIDENT MANAGEMENT BRIDGE (X-03, BR-SLO-02)

 1. Role:
    - Gives the error budget card the incident that matches the SLO service.
 2. Invariants:
    - Root index imports only (X-05); zero retries (X-06); a provider error is returned, never "no incident".
    - Zero inline comments below header.
*/
package bridges

import (
	"context"

	incidentmanagement "internal-developer-platform/src/features/incident-management"
	slomanagement "internal-developer-platform/src/features/slo-management"
)

type SLOIncidentBridge struct {
	provider *incidentmanagement.IncidentManagementModule
}

func NewSLOIncidentBridge(provider *incidentmanagement.IncidentManagementModule) *SLOIncidentBridge {
	return &SLOIncidentBridge{provider: provider}
}

func (b *SLOIncidentBridge) ServiceIncident(ctx context.Context, tenantID, serviceName string) (*slomanagement.IncidentRef, error) {
	id, severity, title, err := b.provider.ServiceIncident(ctx, tenantID, serviceName)
	if err != nil || id == "" {
		return nil, err
	}
	return &slomanagement.IncidentRef{IncidentID: id, Severity: severity, Title: title}, nil
}
