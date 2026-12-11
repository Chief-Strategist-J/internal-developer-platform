/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PROCESS CONTROL KERNEL CONTRACT (H-79, H-84, H-100)

 1. Role:
    - Defines the kernel ProcessControl interface implemented by src/infra/orchestration/
    and injected into process-owner features, plus StepBinding, ProcessBinding, and
    OrchestrationModule extension contract.
 2. Invariants:
    - Pure interfaces and request/response value types only; zero Temporal SDK imports; zero IO.
    - Every function <= 30 non-blank lines, <= 5 parameters; zero inline comments below header.
*/
package orchestration

import (
	"context"

	"internal-developer-platform/src/shared/kernel"
)

type InstanceRef struct {
	ProcessID      string `json:"process_id"`
	InstanceID     string `json:"instance_id"`
	RunID          string `json:"run_id"`
	BusinessKey    string `json:"business_key"`
	TenantID       string `json:"tenant_id"`
	Version        string `json:"version"`
	JoinedExisting bool   `json:"joined_existing,omitempty"`
}

type StartProcessRequest struct {
	ProcessID   string
	BusinessKey string
	TenantID    string
	Principal   kernel.Principal
	Priority    PriorityClass
	Input       []byte
}

type SignalProcessRequest struct {
	Instance   InstanceRef
	StepKey    string
	SignalName string
	SignalID   string
	TenantID   string
	Principal  kernel.Principal
	Payload    []byte
}

type QueryProcessRequest struct {
	Instance  InstanceRef
	QueryName string
	TenantID  string
	Principal kernel.Principal
}

type ProcessControl interface {
	Start(ctx context.Context, req StartProcessRequest) (InstanceRef, error)
	Signal(ctx context.Context, req SignalProcessRequest) error
	Query(ctx context.Context, req QueryProcessRequest) (InstanceStatus, error)
	Cancel(ctx context.Context, ref InstanceRef, reason string) error
	Pause(ctx context.Context, ref InstanceRef, reason string) error
	Resume(ctx context.Context, ref InstanceRef) error
}

type StepHandlerFunc func(ctx context.Context, task StepTask) (StepOutcome, error)

type StepBinding struct {
	Contract string
	Roles    []string
	Handler  StepHandlerFunc
}

type ProcessBinding struct {
	ProcessID    string
	Version      string
	WorkflowName string
	TaskQueue    string
	WorkflowFn   any
	Definition   Process
}

type OrchestrationModule interface {
	kernel.Module
	Steps() []StepBinding
	Processes() []ProcessBinding
}
