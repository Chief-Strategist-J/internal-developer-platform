/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY INDEX (V.3 role 13, X-05)

 1. Public Surface:
    - Exports ImageSecurityModule, BuildModule, ModuleDeps, and ImageSecurityBridgeProvider.
    - Internal services, adapters, and ports remain unexposed outside this package.
 2. Invariants:
    - Zero inline comments below this header.
*/
package imagesecurity

import "context"

type AdmissionCheckRequest struct {
	TenantID        string
	Namespace       string
	ImageRepository string
	ImageDigest     string
	Exposure        string
}

type AdmissionFinding struct {
	ID               string
	Package          string
	InstalledVersion string
	FixedVersion     string
	Severity         string
	HasFix           bool
}

type AdmissionCheckResult struct {
	Admitted    bool
	ScanStatus  string
	BlockReason string
	Violations  []string
	Findings    []AdmissionFinding
}

type ImageSecurityBridgeProvider interface {
	AssessWorkloadImage(ctx context.Context, req AdmissionCheckRequest) (AdmissionCheckResult, error)
}

func NewModule(deps ModuleDeps) *ImageSecurityModule {
	return BuildModule(deps)
}
