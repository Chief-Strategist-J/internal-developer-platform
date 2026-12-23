/*
ALGORITHM & ARCHITECTURE BLUEPRINT: KUBERNETES RUN STAMP AND NAMESPACE VISIBILITY (V.3 role 11, X-03)

 1. Role:
    - Sanitizes values stamped on cluster objects (labels and the deploy run annotation) to the Kubernetes alphabet, bounded to 63 characters.
    - Adds app.kubernetes.io/part-of=<tenant> to a namespace only when this rollout creates it, so cluster pages can list it.
    - Marks a Deployment or Service with the run that created it, so compensation deletes only that run's objects.
 2. Invariants:
    - An existing namespace is never relabelled by this code path; empty values are omitted.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"strings"

	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
)

const (
	annotationDeployRunID = "idp.platform/deploy-run-id"
	annotationCreatorRun  = "idp.platform/created-by-run-id"
	labelPartOf           = "app.kubernetes.io/part-of"
	maxLabelValueLen      = 63
)

func labelSafe(value string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(value) {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		}
	}
	out := b.String()
	if len(out) > maxLabelValueLen {
		out = out[:maxLabelValueLen]
	}
	return strings.Trim(out, "-_.")
}

func withCreatorRun(annotations map[string]string, runID string) map[string]string {
	if runID != "" {
		annotations[annotationCreatorRun] = runID
	}
	return annotations
}

func createdByRun(annotations map[string]string, runID string) bool {
	return runID != "" && annotations[annotationCreatorRun] == runID
}

func (a *LiveKubernetesRolloutAdapter) namespaceLabels(ctx context.Context, req contracts.DeployRequest, labels map[string]string) (map[string]string, error) {
	missing := false
	err := a.client.Resilience().Execute(ctx, true, func(opCtx context.Context) error {
		_, getErr := a.client.Clientset().CoreV1().Namespaces().Get(opCtx, req.Namespace, metav1.GetOptions{})
		if k8serrors.IsNotFound(getErr) {
			missing = true
			return nil
		}
		return getErr
	})
	if err != nil || !missing {
		return nil, err
	}
	out := make(map[string]string, len(labels)+1)
	for k, v := range labels {
		out[k] = v
	}
	if tenant := labelSafe(req.TenantID); tenant != "" {
		out[labelPartOf] = tenant
	}
	return out, nil
}
