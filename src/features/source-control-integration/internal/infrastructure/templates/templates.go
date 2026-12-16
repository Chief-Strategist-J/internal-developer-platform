/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL EMBEDDED TEMPLATES (V.3 role 11)

 1. Role:
    - Embeds the versioned build workflow template proposed to customer repositories by pull request only.
 2. Invariants:
    - The template pins every action by commit sha, grants contents read only and passes event fields through inputs, never through shell interpolation.
    - Zero inline comments below this header except the go:embed directive.
*/
package templates

import _ "embed"

//go:embed idp-build.workflow.yml
var BuildWorkflow string

const (
	BuildWorkflowVersion = "v1"
	BuildWorkflowPath    = ".github/workflows/idp-build.yml"
)
