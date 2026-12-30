/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR TRACED BRIDGE DECORATORS (OB-13)

 1. Role:
    - Opens one span around each call that leaves the feature through a bridge port; errors pass through unchanged.
 2. Invariants:
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
)

type tracedImageBuilder struct{ next ports.ImageBuilderPort }

func TraceImageBuilder(next ports.ImageBuilderPort) ports.ImageBuilderPort {
	if next == nil {
		return nil
	}
	return tracedImageBuilder{next: next}
}

func (t tracedImageBuilder) FetchSource(ctx context.Context, in contracts.BuildInput) (string, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.adapter.fetch_source", func(ctx context.Context) (string, error) {
		return t.next.FetchSource(ctx, in)
	})
}

func (t tracedImageBuilder) Build(ctx context.Context, in contracts.BuildInput, workDir string) (img contracts.BuiltImage, msg string, err error) {
	err = instrument.Span(ctx, "deployment-orchestrator.adapter.build_image", func(ctx context.Context) (callErr error) {
		img, msg, callErr = t.next.Build(ctx, in, workDir)
		return callErr
	})
	return img, msg, err
}

func (t tracedImageBuilder) Import(ctx context.Context, img contracts.BuiltImage) (out contracts.BuiltImage, err error) {
	err = instrument.Span(ctx, "deployment-orchestrator.adapter.import_image", func(ctx context.Context) (callErr error) {
		out, callErr = t.next.Import(ctx, img)
		return callErr
	})
	return out, err
}

func (t tracedImageBuilder) Cleanup(ctx context.Context, workDir string, img contracts.BuiltImage, dropImage bool) {
	_ = instrument.Span(ctx, "deployment-orchestrator.adapter.cleanup_build", func(ctx context.Context) error {
		t.next.Cleanup(ctx, workDir, img, dropImage)
		return nil
	})
}

type tracedCIBuild struct{ next ports.CIBuildPort }

func TraceCIBuild(next ports.CIBuildPort) ports.CIBuildPort {
	if next == nil {
		return nil
	}
	return tracedCIBuild{next: next}
}

func (t tracedCIBuild) Dispatch(ctx context.Context, in contracts.BuildInput) error {
	return instrument.Span(ctx, "deployment-orchestrator.adapter.dispatch_ci", func(ctx context.Context) error {
		return t.next.Dispatch(ctx, in)
	})
}

func (t tracedCIBuild) FindRun(ctx context.Context, in contracts.BuildInput) (ref contracts.CIRunRef, found bool, err error) {
	err = instrument.Span(ctx, "deployment-orchestrator.adapter.find_ci_run", func(ctx context.Context) (callErr error) {
		ref, found, callErr = t.next.FindRun(ctx, in)
		return callErr
	})
	return ref, found, err
}

func (t tracedCIBuild) ReadImage(ctx context.Context, in contracts.BuildInput, runID string) (contracts.BuiltImage, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.adapter.read_ci_image", func(ctx context.Context) (contracts.BuiltImage, error) {
		return t.next.ReadImage(ctx, in, runID)
	})
}

type tracedImageGate struct{ next ports.ImageGatePort }

func TraceImageGate(next ports.ImageGatePort) ports.ImageGatePort {
	if next == nil {
		return nil
	}
	return tracedImageGate{next: next}
}

func (t tracedImageGate) Assess(ctx context.Context, tenantID, namespace string, img contracts.BuiltImage) (contracts.GateAssessment, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.adapter.assess_built_image", func(ctx context.Context) (contracts.GateAssessment, error) {
		return t.next.Assess(ctx, tenantID, namespace, img)
	})
}

type tracedBuildEntitlement struct{ next ports.BuildEntitlementPort }

func TraceBuildEntitlement(next ports.BuildEntitlementPort) ports.BuildEntitlementPort {
	if next == nil {
		return nil
	}
	return tracedBuildEntitlement{next: next}
}

func (t tracedBuildEntitlement) Allow(ctx context.Context, tenantID string, mode string) (bool, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.adapter.build_entitlement", func(ctx context.Context) (bool, error) {
		return t.next.Allow(ctx, tenantID, mode)
	})
}

type tracedRegistryLookup struct{ next ports.RegistryLookupPort }

func TraceRegistryLookup(next ports.RegistryLookupPort) ports.RegistryLookupPort {
	if next == nil {
		return nil
	}
	return tracedRegistryLookup{next: next}
}

func (t tracedRegistryLookup) RegistryExists(ctx context.Context, tenantID, registryID string) (bool, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.adapter.registry_exists", func(ctx context.Context) (bool, error) {
		return t.next.RegistryExists(ctx, tenantID, registryID)
	})
}

type tracedAppAudit struct{ next ports.AppAuditPort }

func TraceAppAudit(next ports.AppAuditPort) ports.AppAuditPort {
	if next == nil {
		return nil
	}
	return tracedAppAudit{next: next}
}

func (t tracedAppAudit) RecordAuditAction(ctx context.Context, tenantID, actorID, action, resourceID string) {
	_ = instrument.Span(ctx, "deployment-orchestrator.adapter.record_audit", func(ctx context.Context) error {
		t.next.RecordAuditAction(ctx, tenantID, actorID, action, resourceID)
		return nil
	})
}
