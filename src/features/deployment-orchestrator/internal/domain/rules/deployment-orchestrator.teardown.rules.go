/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR TEARDOWN RULES (V.3 role 07)

 1. Role:
    - Decides whether a node image may be deleted, from the images of every tenant's workloads.
 2. Invariants:
    - An incomplete list never proves an image unused, and the answer names no workload.
*/
package rules

import (
	"strings"

	sharedErrors "internal-developer-platform/src/shared/errors"
)

func ImageDeletable(clusterImages []string, truncated bool, digest string) error {
	if digest == "" || truncated {
		return sharedErrors.NewConflictError("the image cannot be proven unused")
	}
	for _, image := range clusterImages {
		if strings.HasSuffix(image, "@"+digest) {
			return sharedErrors.NewConflictError("this image is in use; it cannot be deleted")
		}
	}
	return nil
}
