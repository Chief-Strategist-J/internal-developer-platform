/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT PREVIEW REAPER LIFECYCLE (V.3 role 16, P3-1..P3-4)

 1. Role:
    - Long-running background worker implementing kernel.Lifecycle to reap expired ephemeral
    previews and warn on expiring cross-environment flows.
 2. Invariants:
    - Started exclusively by the composition root (G-11); idempotent Stop() draining cleanly.
    - Zero inline comments below this header; <= 30 lines per function.
*/
package lifecycle

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	corev1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/environment-management/internal/service"
	"internal-developer-platform/src/infra/clients/argocd"
	"internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

type PreviewReaperLifecycle struct {
	svc           *service.EnvironmentRegistryService
	k8s           *kubernetes.KubernetesClient
	argo          *argocd.ArgoCDClient
	interval      time.Duration
	driftInterval time.Duration
	lastDriftAt   time.Time
	cancel        context.CancelFunc
	ready         atomic.Bool
	exclusive     db.Exclusive
}

func (l *PreviewReaperLifecycle) SetExclusive(e db.Exclusive) { l.exclusive = e }

func (l *PreviewReaperLifecycle) SetInfraClients(k8s *kubernetes.KubernetesClient, argo *argocd.ArgoCDClient) {
	l.k8s = k8s
	l.argo = argo
}

func NewPreviewReaperLifecycle(svc *service.EnvironmentRegistryService, interval time.Duration) *PreviewReaperLifecycle {
	if interval <= 0 {
		interval = 60 * time.Second
	}
	return &PreviewReaperLifecycle{svc: svc, interval: interval}
}

func (l *PreviewReaperLifecycle) SetDriftInterval(d time.Duration) {
	if d > 0 {
		l.driftInterval = d
	}
}

func (l *PreviewReaperLifecycle) Name() string {
	return "preview-reaper"
}

func (l *PreviewReaperLifecycle) Start(ctx context.Context) error {
	if l.driftInterval <= 0 {
		return sharederrors.NewDownstreamUnavailableError("environment-management drift interval not configured: cfg.drift.interval (drift_interval_seconds)")
	}
	runCtx, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	l.ready.Store(true)
	instrument.Launch(runCtx, l.runLoop)
	return nil
}

func (l *PreviewReaperLifecycle) runLoop(loopCtx context.Context) {
	ticker := time.NewTicker(l.interval)
	defer ticker.Stop()
	for {
		select {
		case <-loopCtx.Done():
			return
		case <-ticker.C:
			l.exclusive.Run(loopCtx, l.runOnce)
		}
	}
}

func (l *PreviewReaperLifecycle) RunOnce(ctx context.Context) {
	l.runOnce(ctx)
}

func (l *PreviewReaperLifecycle) runOnce(ctx context.Context) {
	ctx = db.WithPlatformScope(ctx)
	if err := instrument.Span(ctx, "environment-management.lifecycle.reaper.tick", l.executeReaperSteps,
		attribute.String("app.feature", "environment-management"), attribute.String("app.role", "lifecycle")); err != nil {
		instrument.Log(ctx, observability.LogLevelWarn, "preview reaper iteration error", observability.String("error", err.Error()))
	}
}

func (l *PreviewReaperLifecycle) executeReaperSteps(iterCtx context.Context) error {
	now := time.Now().UTC()
	step := func(op string, fn func(context.Context) error) func() error {
		return func() error { return l.runSubStep(iterCtx, op, fn) }
	}
	steps := []func() error{
		step("reap_expired_previews", func(c context.Context) error { _, err := l.svc.ReapExpiredPreviews(c, now); return err }),
		func() error { return l.reapOrphanPreviewNamespaces(iterCtx) },
		step("detect_expiring_flows", func(c context.Context) error { _, err := l.svc.DetectExpiringFlows(c); return err }),
		step("expire_elapsed_flows", func(c context.Context) error { _, err := l.svc.ExpireElapsedFlows(c, now); return err }),
		step("promote_soaked_flows", func(c context.Context) error { _, err := l.svc.PromoteSoakedFlows(c, now); return err }),
		func() error { l.scanDriftIfDue(iterCtx, now); return nil },
	}
	var firstErr error
	for _, run := range steps {
		if err := run(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (l *PreviewReaperLifecycle) scanDriftIfDue(ctx context.Context, now time.Time) {
	if l.driftInterval <= 0 || now.Sub(l.lastDriftAt) < l.driftInterval {
		return
	}
	if err := l.runSubStep(ctx, "scan_all_drift", func(c context.Context) error { _, err := l.svc.ScanAllEnvironmentsDrift(c); return err }); err == nil {
		l.lastDriftAt = now
	}
}

func (l *PreviewReaperLifecycle) runSubStep(ctx context.Context, op string, fn func(context.Context) error) error {
	return instrument.WrapRole(ctx, instrument.RoleSpanSpec{
		Feature: "environment-management", Role: "service", Op: op, MinDepth: instrument.D2,
	}, fn)
}

func (l *PreviewReaperLifecycle) reapOrphanPreviewNamespaces(ctx context.Context) error {
	return instrument.WrapRole(ctx, instrument.RoleSpanSpec{
		Feature: "environment-management", Role: "lifecycle", Op: "reap_orphan_namespaces", MinDepth: instrument.D2,
	}, func(roleCtx context.Context) error {
		if l.k8s == nil || l.k8s.Clientset() == nil {
			return nil
		}
		items, err := l.listPreviewNamespaces(roleCtx)
		if err != nil {
			return err
		}
		for _, ns := range items {
			previewID := ns.Labels["preview-id"]
			if l.shouldTeardownPreviewNS(roleCtx, previewID) {
				if previewID != "" {
					l.svc.CleanupOrphanPreviewEdge(roleCtx, previewID)
				}
				l.teardownOrphanNamespace(roleCtx, ns.Name)
			}
		}
		return nil
	})
}

func (l *PreviewReaperLifecycle) listPreviewNamespaces(ctx context.Context) ([]corev1.Namespace, error) {
	return instrument.ClientSpanResult(ctx, "k8s.list namespaces", func(k8sCtx context.Context) ([]corev1.Namespace, error) {
		nsList, err := l.k8s.Clientset().CoreV1().Namespaces().List(k8sCtx, metav1.ListOptions{LabelSelector: "managed-by=idp-preview"})
		if err != nil {
			return nil, instrument.FromExternal(err)
		}
		instrument.AddEvent(k8sCtx, "snapshot.repository", attribute.Int("namespaces.count", len(nsList.Items)))
		return nsList.Items, nil
	}, attribute.String("app.feature", "environment-management"), attribute.String("app.role", "adapter"))
}

func (l *PreviewReaperLifecycle) shouldTeardownPreviewNS(ctx context.Context, previewID string) bool {
	if previewID == "" {
		return true
	}
	p, err := l.svc.GetPreview(ctx, previewID)
	if errors.Is(err, adapters.ErrRegistryNotFound) {
		return true
	}
	if err != nil {
		instrument.Log(ctx, observability.LogLevelWarn, "preview lookup failed, keeping namespace", observability.String("preview_id", previewID), observability.String("error", err.Error()))
		return false
	}
	return p.State == contracts.EnvironmentStateRetired || p.State == contracts.EnvironmentStateTearingDown
}

func (l *PreviewReaperLifecycle) teardownOrphanNamespace(ctx context.Context, nsName string) {
	if l.argo != nil {
		if err := instrument.ClientSpan(ctx, "argocd.sync_application", func(argoCtx context.Context) error {
			_, syncErr := l.argo.TriggerSync(argoCtx, nsName, "HEAD", true, false)
			return instrument.FromExternal(syncErr)
		}, attribute.String("app.feature", "environment-management"), attribute.String("app.role", "adapter")); err != nil {
			instrument.Log(ctx, observability.LogLevelWarn, "orphan preview argocd sync failed", observability.String("namespace", nsName), observability.String("error", err.Error()))
		}
	}
	if err := instrument.ClientSpan(ctx, "k8s.delete namespace", func(k8sCtx context.Context) error {
		delErr := l.k8s.Clientset().CoreV1().Namespaces().Delete(k8sCtx, nsName, metav1.DeleteOptions{})
		if delErr != nil && !k8serrors.IsNotFound(delErr) {
			return instrument.FromExternal(delErr)
		}
		return nil
	}, attribute.String("app.feature", "environment-management"), attribute.String("app.role", "adapter")); err != nil {
		instrument.Log(ctx, observability.LogLevelWarn, "orphan preview namespace delete failed", observability.String("namespace", nsName), observability.String("error", err.Error()))
	}
}

func (l *PreviewReaperLifecycle) Stop(_ context.Context) error {
	l.ready.Store(false)
	if l.cancel != nil {
		l.cancel()
	}
	return nil
}

func (l *PreviewReaperLifecycle) Ready() bool {
	return l.ready.Load()
}
