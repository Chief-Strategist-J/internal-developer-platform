/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR BUILD OPTIONS (V.3 role 04)

 1. Role:
    - Read model that tells a client which build modes work on this platform right now and, for the others, the exact reason and fix.
 2. Invariants:
    - Derived only from live settings and wired builders; never stores state. Zero inline comments below this header.
*/
package contracts

const (
	BuildExecutorHost      = "host"
	BuildTargetLocalHost   = "local-host"
	BuildTargetPlatform    = "platform"
	MsgOptionServerOff     = "Server build is switched off. An administrator enables it with build.server_enabled, a build.server_executor and build.image_repository_prefix; for local development start the platform with the local run script and choose the local build."
	MsgOptionServerNoBuild = "Server build is switched on but its builder could not start. Check that Docker (host executor) or the cluster build namespace (isolated executor) is available, then restart the platform."
	MsgOptionCIOff         = "CI build needs build.allowed_registries, build.image_repository_prefix and a build entitlement for this tenant."
)

type BuildOption struct {
	Mode      string `json:"mode"`
	Available bool   `json:"available"`
	Target    string `json:"target,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

type BuildOptions struct {
	DefaultMode string        `json:"defaultMode"`
	Options     []BuildOption `json:"options"`
}
