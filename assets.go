/*
ALGORITHM & ARCHITECTURE BLUEPRINT: EMBEDDED PLATFORM ASSETS

 1. Role:
    - Embeds Kubernetes/ArgoCD manifests, database roles, and feature SQL migrations
      directly into the standalone idp binary so end users need zero repository clone.
 2. Invariants:
    - Zero inline comments below this header except the required go:embed directives.
*/
package idpassets

import "embed"

//go:embed deploy/k8s deploy/argocd database/roles.sql src/features/*/database/migrations/*.up.sql
var Assets embed.FS
