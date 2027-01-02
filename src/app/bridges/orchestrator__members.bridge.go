/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORCHESTRATOR <-> IDENTITY MEMBER DIRECTORY BRIDGE (X-03)

 1. Role:
    - Gives deployment-orchestrator the active tenant members; a member's id is the token subject.
 2. Invariants:
    - Errors pass through, so a caller fails closed; zero inline comments below this header.
*/
package bridges

import (
	"context"

	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	identityintegration "internal-developer-platform/src/features/identity-integration"
)

type OrchestratorMemberDirectory struct {
	identity *identityintegration.IdentityModule
}

func NewOrchestratorMemberDirectory(identity *identityintegration.IdentityModule) OrchestratorMemberDirectory {
	return OrchestratorMemberDirectory{identity: identity}
}

func (b OrchestratorMemberDirectory) ListMembers(ctx context.Context, tenantID, cursor string, limit int) ([]deploymentorchestrator.DecisionMember, error) {
	members, err := b.identity.ActiveMembers(ctx, tenantID, cursor, limit)
	return toDecisionMembers(members), err
}

func (b OrchestratorMemberDirectory) MembersByID(ctx context.Context, tenantID string, ids []string) ([]deploymentorchestrator.DecisionMember, error) {
	members, err := b.identity.ActiveMembersBySubject(ctx, tenantID, ids)
	return toDecisionMembers(members), err
}

func toDecisionMembers(in []identityintegration.DirectoryMember) []deploymentorchestrator.DecisionMember {
	out := make([]deploymentorchestrator.DecisionMember, 0, len(in))
	for _, m := range in {
		name := m.DisplayName
		if name == "" {
			name = m.Email
		}
		out = append(out, deploymentorchestrator.DecisionMember{ID: m.Subject, Name: name, Cursor: m.UserID})
	}
	return out
}
