/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TEMPORAL ENGINE CLIENT (H-100, O-97, O-98)

 1. Role:
    - Implements kernel/orchestration.ProcessControl backed strictly by the real
    Temporal SDK client.Client (go.temporal.io/sdk/client).
    - Fails closed with PortErrorUnavailable whenever Temporal client is not connected.
 2. Invariants:
    - ZERO testsuite or in-memory bypass imports in production paths (G-00).
    - Zero feature imports; enforces OC-01..OC-06 preconditions; every function <= 30 lines.
    - Zero inline comments below this header.
*/
package orchestration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"

	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
	kernelorch "internal-developer-platform/src/shared/kernel/orchestration"
)

type TemporalEngineClient struct {
	cfg     config.TemporalConfig
	client  client.Client
	workers *WorkerManager
}

func NewTemporalEngineClient(cfg config.TemporalConfig, c client.Client, workers *WorkerManager) *TemporalEngineClient {
	norm := normalizeTemporalCfg(cfg)
	if workers == nil {
		workers = NewWorkerManager(norm, c, nil)
	}
	return &TemporalEngineClient{cfg: norm, client: c, workers: workers}
}

func DialTemporalClient(cfg config.TemporalConfig) (client.Client, error) {
	if cfg.HostPort == "" {
		return nil, kernel.NewPortError(kernel.PortErrorUnavailable, "temporal host_port is not configured", nil)
	}
	norm := normalizeTemporalCfg(cfg)
	return client.Dial(client.Options{HostPort: norm.HostPort, Namespace: norm.Namespace})
}

func (c *TemporalEngineClient) Workers() *WorkerManager {
	return c.workers
}

func (c *TemporalEngineClient) Start(ctx context.Context, req kernelorch.StartProcessRequest) (kernelorch.InstanceRef, error) {
	return instrument.SpanResult(ctx, "orchestration.start", func(spanCtx context.Context) (kernelorch.InstanceRef, error) {
		return c.startInternal(spanCtx, req, nil)
	}, attribute.String("process.id", req.ProcessID), attribute.String("tenant.id", req.TenantID))
}

func (c *TemporalEngineClient) ExecuteAndAwait(ctx context.Context, req kernelorch.StartProcessRequest, out any) (kernelorch.InstanceRef, error) {
	return instrument.SpanResult(ctx, "orchestration.execute_and_await", func(spanCtx context.Context) (kernelorch.InstanceRef, error) {
		return c.startInternal(spanCtx, req, out)
	}, attribute.String("process.id", req.ProcessID), attribute.String("tenant.id", req.TenantID))
}

func (c *TemporalEngineClient) startInternal(ctx context.Context, req kernelorch.StartProcessRequest, out any) (kernelorch.InstanceRef, error) {
	binding, err := c.validateStartRequest(req)
	if err != nil {
		return kernelorch.InstanceRef{}, err
	}
	if c.client == nil {
		return kernelorch.InstanceRef{}, kernel.NewPortError(kernel.PortErrorUnavailable, "temporal client is not connected", nil)
	}
	return c.startRemote(ctx, req, binding, out)
}

func (c *TemporalEngineClient) validateStartRequest(req kernelorch.StartProcessRequest) (kernelorch.ProcessBinding, error) {
	if !c.cfg.Enabled {
		return kernelorch.ProcessBinding{}, kernel.NewPortError(kernel.PortErrorUnavailable, "orchestration process disabled by kill switch", nil)
	}
	if req.TenantID == "" {
		return kernelorch.ProcessBinding{}, kernel.NewPortError(kernel.PortErrorInvalid, "tenant_id is required to start process", nil)
	}
	binding, ok := c.workers.lookupProcess(req.ProcessID)
	if !ok {
		return kernelorch.ProcessBinding{}, kernel.NewPortError(kernel.PortErrorNotFound, "process contract not registered: "+req.ProcessID, nil)
	}
	return binding, nil
}

func (c *TemporalEngineClient) startRemote(ctx context.Context, req kernelorch.StartProcessRequest, binding kernelorch.ProcessBinding, out any) (kernelorch.InstanceRef, error) {
	wfID := buildWorkflowID(req)
	opts := client.StartWorkflowOptions{
		ID:                       wfID,
		TaskQueue:                c.resolveQueue(req.Priority, binding.TaskQueue),
		WorkflowExecutionTimeout: time.Duration(c.cfg.ProcessDeadlineSecs) * time.Second,
		WorkflowIDReusePolicy:    enumspb.WORKFLOW_ID_REUSE_POLICY_ALLOW_DUPLICATE_FAILED_ONLY,

		WorkflowExecutionErrorWhenAlreadyStarted: true,
	}
	run, err := c.client.ExecuteWorkflow(ctx, opts, binding.WorkflowName, req.Input)
	if err != nil {
		return c.handleExecuteError(ctx, wfID, req, binding, out, err)
	}
	ref := kernelorch.InstanceRef{
		ProcessID: binding.ProcessID, InstanceID: run.GetID(), RunID: run.GetRunID(),
		BusinessKey: req.BusinessKey, TenantID: req.TenantID, Version: binding.Version,
	}
	if out != nil {
		if getErr := run.Get(ctx, out); getErr != nil {
			return ref, getErr
		}
	}
	return ref, nil
}

func (c *TemporalEngineClient) handleExecuteError(
	ctx context.Context,
	wfID string,
	req kernelorch.StartProcessRequest,
	binding kernelorch.ProcessBinding,
	out any,
	err error,
) (kernelorch.InstanceRef, error) {
	var already *serviceerror.WorkflowExecutionAlreadyStarted
	if errors.As(err, &already) {
		ref := kernelorch.InstanceRef{
			ProcessID: binding.ProcessID, InstanceID: wfID, RunID: already.RunId,
			BusinessKey: req.BusinessKey, TenantID: req.TenantID, Version: binding.Version, JoinedExisting: true,
		}
		if out != nil {
			if getErr := c.client.GetWorkflow(ctx, wfID, already.RunId).Get(ctx, out); getErr != nil {
				return ref, getErr
			}
		}
		return ref, nil
	}
	return kernelorch.InstanceRef{}, kernel.NewPortError(kernel.PortErrorUnavailable, "temporal ExecuteWorkflow failed", err)
}

func buildWorkflowID(req kernelorch.StartProcessRequest) string {
	key := req.BusinessKey
	if key == "" {
		key = uuid.NewString()
	}
	return fmt.Sprintf("%s:%s:%s", req.TenantID, req.ProcessID, key)
}

func (c *TemporalEngineClient) resolveQueue(reqPriority kernelorch.PriorityClass, bindingQueue string) string {
	if reqPriority != "" {
		return c.workers.QueueForPriority(reqPriority)
	}
	if bindingQueue != "" {
		return bindingQueue
	}
	return c.cfg.DefaultTaskQueue
}

func (c *TemporalEngineClient) Signal(ctx context.Context, req kernelorch.SignalProcessRequest) error {
	if c.client == nil {
		return kernel.NewPortError(kernel.PortErrorUnavailable, "temporal client is not connected", nil)
	}
	var payload any = req.Payload
	if json.Valid(req.Payload) {
		payload = json.RawMessage(req.Payload)
	}
	return c.client.SignalWorkflow(ctx, req.Instance.InstanceID, req.Instance.RunID, req.SignalName, payload)
}

type controlSignalPayload struct {
	SignalID string `json:"signal_id"`
	Reason   string `json:"reason"`
	Seq      int64  `json:"seq"`
}

func (c *TemporalEngineClient) sendControl(ctx context.Context, ref kernelorch.InstanceRef, signalName, reason string) error {
	if c.client == nil {
		return kernel.NewPortError(kernel.PortErrorUnavailable, "temporal client is not connected", nil)
	}
	payload := controlSignalPayload{SignalID: uuid.NewString(), Reason: reason, Seq: time.Now().UnixMicro()}
	return c.client.SignalWorkflow(ctx, ref.InstanceID, ref.RunID, signalName, payload)
}

func (c *TemporalEngineClient) Query(ctx context.Context, req kernelorch.QueryProcessRequest) (kernelorch.InstanceStatus, error) {
	if c.client == nil {
		return kernelorch.InstanceStatus{}, kernel.NewPortError(kernel.PortErrorUnavailable, "temporal client is not connected", nil)
	}
	val, err := c.client.QueryWorkflow(ctx, req.Instance.InstanceID, req.Instance.RunID, req.QueryName)
	if err != nil {
		return kernelorch.InstanceStatus{}, kernel.NewPortError(kernel.PortErrorUnavailable, "query workflow failed", err)
	}
	var out kernelorch.InstanceStatus
	if decErr := val.Get(&out); decErr != nil {
		return kernelorch.InstanceStatus{}, kernel.NewPortError(kernel.PortErrorInternal, "decode workflow query failed", decErr)
	}
	return out, nil
}

func (c *TemporalEngineClient) Cancel(ctx context.Context, ref kernelorch.InstanceRef, reason string) error {
	return c.sendControl(ctx, ref, "cancel", reason)
}

func (c *TemporalEngineClient) Pause(ctx context.Context, ref kernelorch.InstanceRef, reason string) error {
	return c.sendControl(ctx, ref, "pause", reason)
}

func (c *TemporalEngineClient) Resume(ctx context.Context, ref kernelorch.InstanceRef) error {
	return c.sendControl(ctx, ref, "resume", "")
}
