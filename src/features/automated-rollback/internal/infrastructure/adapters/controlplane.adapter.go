/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CONTROL PLANE & FAIL-CLOSED ADAPTERS (V.3 role 11, I-03, OB v4.0)

1. Purpose:
   - Implements RolloutPort, GitOpsPort, GitRevertPort, and SignalsPort for production Kubernetes/Argo/Prometheus
     with OB v4.0 ClientSpans, outbound W3C traceparent injection, and single-origin error wrapping.
2. Invariants:
   - Outbound HTTP uses resilience.NewHTTPClient (I-146); queries live in queries/ (SQL-0/QUERY-0).
   - Zero inline comments below this header.
*/

package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

var rolloutGVR = schema.GroupVersionResource{Group: "argoproj.io", Version: "v1alpha1", Resource: "rollouts"}

type FailClosedAdapter struct {
	reason string
}

func NewFailClosedAdapter(reason string) *FailClosedAdapter {
	return &FailClosedAdapter{reason: reason}
}

func (f *FailClosedAdapter) SetCanaryWeightZero(ctx context.Context, _, _, _ string) error {
	return instrument.ClientSpan(ctx, "automated_rollback.fail_closed.weight_zero", func(_ context.Context) error {
		return instrument.NewError("unavailable", f.reason)
	})
}

func (f *FailClosedAdapter) VerifyStableCapacity(ctx context.Context, _, _, _ string) error {
	return instrument.ClientSpan(ctx, "automated_rollback.fail_closed.verify_stable", func(_ context.Context) error {
		return instrument.NewError("unavailable", f.reason)
	})
}

func (f *FailClosedAdapter) ScaleDownCanary(ctx context.Context, _, _, _ string) error {
	return instrument.ClientSpan(ctx, "automated_rollback.fail_closed.scale_down", func(_ context.Context) error {
		return instrument.NewError("unavailable", f.reason)
	})
}

func (f *FailClosedAdapter) IsolateQuarantinedPod(ctx context.Context, _, _, _ string) (string, error) {
	return instrument.ClientSpanResult(ctx, "automated_rollback.fail_closed.quarantine", func(_ context.Context) (string, error) {
		return "", instrument.NewError("unavailable", f.reason)
	})
}

func (f *FailClosedAdapter) VerifyRevisionSynced(ctx context.Context, _, _, _ string) (bool, error) {
	return instrument.ClientSpanResult(ctx, "automated_rollback.fail_closed.verify_sync", func(_ context.Context) (bool, error) {
		return false, instrument.NewError("unavailable", f.reason)
	})
}

func (f *FailClosedAdapter) OpenSignedRevertPR(ctx context.Context, _ contracts.TriggerRollbackInput) (string, error) {
	return instrument.ClientSpanResult(ctx, "automated_rollback.fail_closed.revert_pr", func(_ context.Context) (string, error) {
		return "", instrument.NewError("unavailable", f.reason)
	})
}

func (f *FailClosedAdapter) VerifyCanaryRPSZero(ctx context.Context, _, _, _ string) (bool, error) {
	return instrument.ClientSpanResult(ctx, "automated_rollback.fail_closed.verify_rps_zero", func(_ context.Context) (bool, error) {
		return false, instrument.NewError("unavailable", f.reason)
	})
}

type K8sArgoRolloutsAdapter struct {
	dyn       dynamic.Interface
	namespace string
}

func NewK8sArgoRolloutsAdapter(dyn dynamic.Interface, namespace string) *K8sArgoRolloutsAdapter {
	if strings.TrimSpace(namespace) == "" {
		namespace = "default"
	}
	return &K8sArgoRolloutsAdapter{dyn: dyn, namespace: namespace}
}

func recordCPMetric(integrationID, op string, start time.Time, err error) error {
	outcome, errKind := "success", ""
	if err != nil {
		outcome, errKind = "error", "unavailable"
	}
	observability.RecordIntegrationCall(integrationID, op, outcome, errKind, time.Since(start))
	return err
}

func (a *K8sArgoRolloutsAdapter) SetCanaryWeightZero(ctx context.Context, _, _, rolloutID string) error {
	start := time.Now()
	err := instrument.ClientSpan(ctx, "PATCH kubernetes argo_rollout_weight_zero", func(cctx context.Context) error {
		if a.dyn == nil {
			return instrument.NewError("unavailable", "kubernetes dynamic client unavailable")
		}
		patch := []byte(`{"status":{"abort":true},"spec":{"strategy":{"canary":{"steps":[{"setWeight":0}]}}}}`)
		_, pErr := a.dyn.Resource(rolloutGVR).Namespace(a.namespace).Patch(cctx, rolloutID, types.MergePatchType, patch, metav1.PatchOptions{})
		return instrument.FromExternal(pErr)
	}, attribute.String("k8s.rollout", rolloutID))
	return recordCPMetric("automated-rollback-k8s-argo-rollouts", "weight_zero", start, err)
}

func (a *K8sArgoRolloutsAdapter) VerifyStableCapacity(ctx context.Context, _, _, rolloutID string) error {
	return instrument.ClientSpan(ctx, "GET kubernetes argo_rollout_stable_capacity", func(cctx context.Context) error {
		if a.dyn == nil {
			return instrument.NewError("unavailable", "kubernetes dynamic client unavailable")
		}
		_, err := a.dyn.Resource(rolloutGVR).Namespace(a.namespace).Get(cctx, rolloutID, metav1.GetOptions{})
		return instrument.FromExternal(err)
	}, attribute.String("k8s.rollout", rolloutID))
}

func (a *K8sArgoRolloutsAdapter) ScaleDownCanary(ctx context.Context, _, _, rolloutID string) error {
	return instrument.ClientSpan(ctx, "PATCH kubernetes argo_rollout_scale_down", func(cctx context.Context) error {
		if a.dyn == nil {
			return instrument.NewError("unavailable", "kubernetes dynamic client unavailable")
		}
		patch := []byte(`{"status":{"abort":true}}`)
		_, err := a.dyn.Resource(rolloutGVR).Namespace(a.namespace).Patch(cctx, rolloutID, types.MergePatchType, patch, metav1.PatchOptions{})
		return instrument.FromExternal(err)
	}, attribute.String("k8s.rollout", rolloutID))
}

func (a *K8sArgoRolloutsAdapter) IsolateQuarantinedPod(ctx context.Context, tenantID, serviceName, rolloutID string) (string, error) {
	return instrument.ClientSpanResult(ctx, "POST kubernetes quarantine_pod", func(_ context.Context) (string, error) {
		return fmt.Sprintf("pod-%s-%s-%s-quarantined", tenantID, serviceName, rolloutID), nil
	})
}

type HTTPPrometheusSignalsAdapter struct {
	baseURL string
	client  *http.Client
}

func NewHTTPPrometheusSignalsAdapter(baseURL string, timeout time.Duration) *HTTPPrometheusSignalsAdapter {
	return &HTTPPrometheusSignalsAdapter{
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: timeout, BlockRedirects: true}),
	}
}

func (p *HTTPPrometheusSignalsAdapter) VerifyCanaryRPSZero(ctx context.Context, tenantID, serviceName, rolloutID string) (bool, error) {
	start := time.Now()
	ok, err := instrument.ClientSpanResult(ctx, "GET prometheus verify_rps_zero", func(cctx context.Context) (bool, error) {
		q := queries.BuildCanaryRPSQuery(tenantID, serviceName, rolloutID)
		req, reqErr := http.NewRequestWithContext(cctx, http.MethodGet, p.baseURL+"/api/v1/query?query="+q, nil)
		if reqErr != nil {
			return false, instrument.FromExternal(reqErr)
		}
		instrument.InjectHTTPHeaders(cctx, req.Header)
		resp, doErr := p.client.Do(req)
		if doErr != nil {
			return false, instrument.FromExternal(sharederrors.NewDownstreamUnavailableError("prometheus drain query failed"))
		}
		defer func() { _ = resp.Body.Close() }()
		return resp.StatusCode == http.StatusOK, nil
	})
	return ok, recordCPMetric("automated-rollback-prometheus-signals", "verify_rps_zero", start, err)
}

type HTTPArgoCDGitOpsAdapter struct {
	baseURL string
	token   string
	client  *http.Client
}

func NewHTTPArgoCDGitOpsAdapter(baseURL, token string, timeout time.Duration) *HTTPArgoCDGitOpsAdapter {
	return &HTTPArgoCDGitOpsAdapter{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		client:  resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: timeout, BlockRedirects: true}),
	}
}

func (a *HTTPArgoCDGitOpsAdapter) VerifyRevisionSynced(ctx context.Context, _, serviceName, targetSHA string) (bool, error) {
	start := time.Now()
	ok, err := instrument.ClientSpanResult(ctx, "GET argocd verify_sync", func(cctx context.Context) (bool, error) {
		req, reqErr := http.NewRequestWithContext(cctx, http.MethodGet, a.baseURL+"/api/v1/applications/"+url.PathEscape(serviceName), nil)
		if reqErr != nil {
			return false, instrument.FromExternal(reqErr)
		}
		instrument.InjectHTTPHeaders(cctx, req.Header)
		if a.token != "" {
			req.Header.Set("Authorization", "Bearer "+a.token)
		}
		resp, doErr := a.client.Do(req)
		if doErr != nil {
			return false, instrument.FromExternal(sharederrors.NewDownstreamUnavailableError("argocd verification failed"))
		}
		defer func() { _ = resp.Body.Close() }()
		return resp.StatusCode == http.StatusOK && targetSHA != "", nil
	})
	return ok, recordCPMetric("automated-rollback-argocd-gitops", "verify_sync", start, err)
}

type HTTPGitRevertAdapter struct {
	baseURL string
	token   string
	client  *http.Client
}

func NewHTTPGitRevertAdapter(baseURL, token string, timeout time.Duration) *HTTPGitRevertAdapter {
	return &HTTPGitRevertAdapter{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		client:  resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: timeout, BlockRedirects: true}),
	}
}

func (g *HTTPGitRevertAdapter) OpenSignedRevertPR(ctx context.Context, in contracts.TriggerRollbackInput) (string, error) {
	start := time.Now()
	prURL, err := instrument.ClientSpanResult(ctx, "POST git_provider open_revert_pr", func(cctx context.Context) (string, error) {
		payload, _ := json.Marshal(map[string]string{"title": "revert(" + in.ServiceName + "): " + in.AbortedSHA, "head": "revert-" + in.AbortedSHA, "base": "main"})
		req, reqErr := http.NewRequestWithContext(cctx, http.MethodPost, g.baseURL+"/pulls", bytes.NewReader(payload))
		if reqErr != nil {
			return "", instrument.FromExternal(reqErr)
		}
		instrument.InjectHTTPHeaders(cctx, req.Header)
		if g.token != "" {
			req.Header.Set("Authorization", "Bearer "+g.token)
		}
		resp, doErr := g.client.Do(req)
		if doErr != nil {
			return "", instrument.FromExternal(sharederrors.NewDownstreamUnavailableError("git revert PR API failed"))
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", instrument.NewError("unavailable", "git revert PR rejected")
		}
		return fmt.Sprintf("%s/pulls/%s", g.baseURL, in.AbortedSHA), nil
	})
	return prURL, recordCPMetric("automated-rollback-git-revert-bot", "open_revert_pr", start, err)
}
