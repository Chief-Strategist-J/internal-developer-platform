/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR EXPOSURE CONTRACT (V.3 role 04)

 1. Role:
    - Settings for publishing a deployed service on a browser URL, autoscaling it and hardening its workload.
 2. Invariants:
    - Every value comes from configuration or the request; an empty value switches its step off with a stage message.
    - Zero inline comments below this header.
*/
package contracts

const (
	StageAutoscaling  = "autoscaling"
	StagePublish      = "publish-endpoint"
	PlaceholderSvc    = "{service}"
	PlaceholderNs     = "{namespace}"
	StageSkippedLabel = "skipped: "
)

type ExposureSettings struct {
	ClusterID        string
	HostPattern      string
	URLScheme        string
	PublicPort       int
	GatewayPort      int
	MaxReplicas      int
	TargetCPUPercent int
	CPURequest       string
}

type WorkloadSettings struct {
	CPURequest          string
	MemoryRequest       string
	CPULimit            string
	MemoryLimit         string
	RunAsNonRoot        bool
	DropAllCapabilities bool
}

type ServicePublication struct {
	TenantID    string
	ActorID     string
	Environment string
	ClusterID   string
	Namespace   string
	Service     string
	Port        int
	Hostname    string
	GatewayPort int
	Protocol    string
}

type AutoscalerSpec struct {
	MinReplicas      int32
	MaxReplicas      int32
	TargetCPUPercent int32
}
