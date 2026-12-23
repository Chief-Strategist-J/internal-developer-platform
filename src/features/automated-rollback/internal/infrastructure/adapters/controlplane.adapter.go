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
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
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

var replicaSetGVR = schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "replicasets"}

const rolloutPodTemplateHashLabel = "rollouts-pod-template-hash"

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
	drain     time.Duration
}

func NewK8sArgoRolloutsAdapter(dyn dynamic.Interface, namespace string, drain time.Duration) *K8sArgoRolloutsAdapter {
	return &K8sArgoRolloutsAdapter{dyn: dyn, namespace: strings.TrimSpace(namespace), drain: drain}
}

func recordCPMetric(integrationID, op string, start time.Time, err error) error {
	outcome, errKind := "success", ""
	if err != nil {
		outcome, errKind = "error", "unavailable"
	}
	observability.RecordIntegrationCall(integrationID, op, outcome, errKind, time.Since(start))
	return err
}

func (a *K8sArgoRolloutsAdapter) getRollout(ctx context.Context, rolloutID string) (*unstructured.Unstructured, error) {
	if a.dyn == nil {
		return nil, instrument.NewError("unavailable", "kubernetes dynamic client unavailable")
	}
	return instrument.ClientSpanResult(ctx, "GET kubernetes rollout", func(cctx context.Context) (*unstructured.Unstructured, error) {
		rollout, err := a.dyn.Resource(rolloutGVR).Namespace(a.namespace).Get(cctx, rolloutID, metav1.GetOptions{})
		return rollout, instrument.FromExternal(err)
	})
}

func (a *K8sArgoRolloutsAdapter) SetCanaryWeightZero(ctx context.Context, _, _, rolloutID string) error {
	start := time.Now()
	err := instrument.ClientSpan(ctx, "PATCH kubernetes argo_rollout_abort", func(cctx context.Context) error {
		if a.dyn == nil {
			return instrument.NewError("unavailable", "kubernetes dynamic client unavailable")
		}
		patch := []byte(`{"status":{"abort":true}}`)
		_, pErr := a.dyn.Resource(rolloutGVR).Namespace(a.namespace).Patch(cctx, rolloutID, types.MergePatchType, patch, metav1.PatchOptions{})
		return instrument.FromExternal(pErr)
	}, attribute.String("k8s.rollout", rolloutID))
	return recordCPMetric("automated-rollback-k8s-argo-rollouts", "abort", start, err)
}

func (a *K8sArgoRolloutsAdapter) VerifyStableCapacity(ctx context.Context, _, _, rolloutID string) error {
	return instrument.ClientSpan(ctx, "GET kubernetes argo_rollout_stable_capacity", func(cctx context.Context) error {
		rollout, err := a.getRollout(cctx, rolloutID)
		if err != nil {
			return err
		}
		desired, found, nErr := unstructured.NestedInt64(rollout.Object, "spec", "replicas")
		if nErr != nil || !found {
			return instrument.NewError("unavailable", "RB-09: rollout spec.replicas is not readable")
		}
		stableRS, found, nErr := unstructured.NestedString(rollout.Object, "status", "stableRS")
		if nErr != nil || !found || stableRS == "" {
			return instrument.NewError("conflict", "RB-09: rollout has no stable ReplicaSet to roll back to")
		}
		available, err := a.availableReplicas(cctx, stableRS)
		if err != nil {
			return err
		}
		if available < desired {
			return instrument.NewError("conflict", fmt.Sprintf("RB-09: stable ReplicaSet has %d of %d available replicas", available, desired))
		}
		return nil
	}, attribute.String("k8s.rollout", rolloutID))
}

func (a *K8sArgoRolloutsAdapter) availableReplicas(ctx context.Context, stableHash string) (int64, error) {
	list, err := instrument.ClientSpanResult(ctx, "LIST kubernetes replicasets", func(cctx context.Context) (*unstructured.UnstructuredList, error) {
		l, lErr := a.dyn.Resource(replicaSetGVR).Namespace(a.namespace).List(cctx, metav1.ListOptions{LabelSelector: rolloutPodTemplateHashLabel + "=" + stableHash})
		return l, instrument.FromExternal(lErr)
	})
	if err != nil {
		return 0, err
	}
	var total int64
	for i := range list.Items {
		count, _, nErr := unstructured.NestedInt64(list.Items[i].Object, "status", "availableReplicas")
		if nErr != nil {
			return 0, instrument.FromExternal(nErr)
		}
		total += count
	}
	return total, nil
}

func (a *K8sArgoRolloutsAdapter) ScaleDownCanary(ctx context.Context, _, _, rolloutID string) error {
	return instrument.ClientSpan(ctx, "GET kubernetes argo_rollout_scale_down_guard", func(cctx context.Context) error {
		rollout, err := a.getRollout(cctx, rolloutID)
		if err != nil {
			return err
		}
		aborted, found, nErr := unstructured.NestedBool(rollout.Object, "status", "abort")
		if nErr != nil || !found || !aborted {
			return instrument.NewError("conflict", "RB-01: rollout is not aborted; canary scale-down is controller-driven after abort")
		}
		delay, found, nErr := unstructured.NestedInt64(rollout.Object, "spec", "strategy", "canary", "abortScaleDownDelaySeconds")
		if nErr != nil || !found {
			return instrument.NewError("rejected", "RB-01: spec.strategy.canary.abortScaleDownDelaySeconds must be set explicitly")
		}
		if time.Duration(delay)*time.Second < a.drain {
			return instrument.NewError("rejected", fmt.Sprintf("RB-01: abortScaleDownDelaySeconds %d is below the drain window", delay))
		}
		return nil
	}, attribute.String("k8s.rollout", rolloutID))
}

func (a *K8sArgoRolloutsAdapter) IsolateQuarantinedPod(ctx context.Context, _, _, _ string) (string, error) {
	return instrument.ClientSpanResult(ctx, "POST kubernetes quarantine_pod", func(_ context.Context) (string, error) {
		return "", instrument.NewError("unavailable", "RB-11: quarantine isolation is not implemented; pending D-RB-QUARANTINE security approval")
	})
}

type HTTPPrometheusSignalsAdapter struct {
	baseURL   string
	client    *http.Client
	executor  *resilience.ResilienceExecutor
	peerQuery string
}

func NewHTTPPrometheusSignalsAdapter(baseURL string, timeout time.Duration) *HTTPPrometheusSignalsAdapter {
	return &HTTPPrometheusSignalsAdapter{
		baseURL:  strings.TrimRight(baseURL, "/"),
		client:   resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: timeout, BlockRedirects: true}),
		executor: newAdapterExecutor("automated-rollback-prometheus"),
	}
}

func (p *HTTPPrometheusSignalsAdapter) VerifyCanaryRPSZero(ctx context.Context, tenantID, serviceName, rolloutID string) (bool, error) {
	start := time.Now()
	ok, err := instrument.ClientSpanResult(ctx, "GET prometheus verify_rps_zero", func(cctx context.Context) (bool, error) {
		if uErr := validateOutboundURL(p.baseURL); uErr != nil {
			return false, uErr
		}
		var out bool
		execErr := p.executor.Execute(cctx, true, func(execCtx context.Context) error {
			q := queries.BuildCanaryRPSQuery(tenantID, serviceName, rolloutID)
			req, reqErr := http.NewRequestWithContext(execCtx, http.MethodGet, p.baseURL+"/api/v1/query?query="+q, nil)
			if reqErr != nil {
				return instrument.FromExternal(reqErr)
			}
			instrument.InjectHTTPHeaders(execCtx, req.Header)
			resp, doErr := p.client.Do(req)
			if doErr != nil {
				return instrument.FromExternal(sharederrors.NewDownstreamUnavailableError("prometheus drain query failed"))
			}
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode != http.StatusOK {
				return instrument.NewError("unavailable", "prometheus drain query returned a non-200 status")
			}
			v, cErr := canaryRPSIsZero(io.LimitReader(resp.Body, maxControlPlaneBody))
			out = v
			return cErr
		})
		return out, execErr
	})
	return ok, recordCPMetric("automated-rollback-prometheus-signals", "verify_rps_zero", start, err)
}

const maxControlPlaneBody = 1 << 20

type promInstantResponse struct {
	Status string `json:"status"`
	Data   struct {
		Result []struct {
			Value [2]any `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

func canaryRPSIsZero(body io.Reader) (bool, error) {
	var parsed promInstantResponse
	if err := json.NewDecoder(body).Decode(&parsed); err != nil {
		return false, instrument.FromExternal(err)
	}
	if parsed.Status != "success" {
		return false, instrument.NewError("unavailable", "prometheus drain query did not succeed")
	}
	if len(parsed.Data.Result) == 0 {
		return false, nil
	}
	for _, sample := range parsed.Data.Result {
		raw, isString := sample.Value[1].(string)
		if !isString {
			return false, instrument.NewError("unavailable", "prometheus sample value is not a string")
		}
		rps, parseErr := strconv.ParseFloat(raw, 64)
		if parseErr != nil {
			return false, instrument.FromExternal(parseErr)
		}
		if rps != 0 {
			return false, nil
		}
	}
	return true, nil
}

type HTTPArgoCDGitOpsAdapter struct {
	baseURL  string
	token    string
	client   *http.Client
	executor *resilience.ResilienceExecutor
}

func NewHTTPArgoCDGitOpsAdapter(baseURL, token string, timeout time.Duration) *HTTPArgoCDGitOpsAdapter {
	return &HTTPArgoCDGitOpsAdapter{
		baseURL:  strings.TrimRight(baseURL, "/"),
		token:    token,
		client:   resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: timeout, BlockRedirects: true}),
		executor: newAdapterExecutor("automated-rollback-argocd"),
	}
}

func (a *HTTPArgoCDGitOpsAdapter) VerifyRevisionSynced(ctx context.Context, _, serviceName, targetSHA string) (bool, error) {
	start := time.Now()
	ok, err := instrument.ClientSpanResult(ctx, "GET argocd verify_sync", func(cctx context.Context) (bool, error) {
		if uErr := validateOutboundURL(a.baseURL); uErr != nil {
			return false, uErr
		}
		var out bool
		execErr := a.executor.Execute(cctx, true, func(execCtx context.Context) error {
			v, sErr := a.doVerifySync(execCtx, serviceName, targetSHA)
			out = v
			return sErr
		})
		return out, execErr
	})
	return ok, recordCPMetric("automated-rollback-argocd-gitops", "verify_sync", start, err)
}

func (a *HTTPArgoCDGitOpsAdapter) doVerifySync(ctx context.Context, serviceName, targetSHA string) (bool, error) {
	req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, a.baseURL+"/api/v1/applications/"+url.PathEscape(serviceName), nil)
	if reqErr != nil {
		return false, instrument.FromExternal(reqErr)
	}
	instrument.InjectHTTPHeaders(ctx, req.Header)
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	resp, doErr := a.client.Do(req)
	if doErr != nil {
		return false, instrument.FromExternal(sharederrors.NewDownstreamUnavailableError("argocd verification failed"))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false, instrument.NewError("unavailable", "argocd application query returned a non-200 status")
	}
	if targetSHA == "" {
		return false, nil
	}
	return applicationConverged(io.LimitReader(resp.Body, maxControlPlaneBody), targetSHA)
}

type argoApplicationStatus struct {
	Status struct {
		Sync struct {
			Status   string `json:"status"`
			Revision string `json:"revision"`
		} `json:"sync"`
		Health struct {
			Status string `json:"status"`
		} `json:"health"`
	} `json:"status"`
}

func applicationConverged(body io.Reader, targetSHA string) (bool, error) {
	var app argoApplicationStatus
	if err := json.NewDecoder(body).Decode(&app); err != nil {
		return false, instrument.FromExternal(err)
	}
	return app.Status.Sync.Status == "Synced" && app.Status.Sync.Revision == targetSHA && app.Status.Health.Status == "Healthy", nil
}

type HTTPGitRevertAdapter struct {
	baseURL    string
	token      string
	repository string
	baseBranch string
	client     *http.Client
	executor   *resilience.ResilienceExecutor
}

func NewHTTPGitRevertAdapter(baseURL, token, repository, baseBranch string, timeout time.Duration) *HTTPGitRevertAdapter {
	return &HTTPGitRevertAdapter{
		baseURL:    strings.TrimRight(baseURL, "/"),
		token:      token,
		repository: strings.Trim(repository, "/"),
		baseBranch: baseBranch,
		client:     resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: timeout, BlockRedirects: true}),
		executor:   newAdapterExecutor("automated-rollback-git-revert"),
	}
}

type gitPullRequestResponse struct {
	HTMLURL string `json:"html_url"`
}

func (g *HTTPGitRevertAdapter) OpenSignedRevertPR(ctx context.Context, in contracts.TriggerRollbackInput) (string, error) {
	start := time.Now()
	prURL, err := instrument.ClientSpanResult(ctx, "POST git_provider open_revert_pr", func(cctx context.Context) (string, error) {
		if uErr := validateOutboundURL(g.baseURL); uErr != nil {
			return "", uErr
		}
		payload, marshalErr := json.Marshal(map[string]string{"title": "revert(" + in.ServiceName + "): " + in.AbortedSHA, "head": "revert-" + in.AbortedSHA, "base": g.baseBranch})
		if marshalErr != nil {
			return "", instrument.FromExternal(marshalErr)
		}
		var out string
		execErr := g.executor.Execute(cctx, false, func(execCtx context.Context) error {
			u, rErr := g.doOpenRevertPR(execCtx, payload)
			out = u
			return rErr
		})
		return out, execErr
	})
	return prURL, recordCPMetric("automated-rollback-git-revert-bot", "open_revert_pr", start, err)
}

func (g *HTTPGitRevertAdapter) doOpenRevertPR(ctx context.Context, payload []byte) (string, error) {
	req, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, g.baseURL+"/repos/"+g.repository+"/pulls", bytes.NewReader(payload))
	if reqErr != nil {
		return "", instrument.FromExternal(reqErr)
	}
	instrument.InjectHTTPHeaders(ctx, req.Header)
	req.Header.Set("Authorization", "Bearer "+g.token)
	resp, doErr := g.client.Do(req)
	if doErr != nil {
		return "", instrument.FromExternal(sharederrors.NewDownstreamUnavailableError("git revert PR API failed"))
	}
	defer func() { _ = resp.Body.Close() }()
	if kind := gitProviderErrorKind(resp.StatusCode); kind != "" {
		return "", instrument.NewError(kind, fmt.Sprintf("git revert PR API returned status %d", resp.StatusCode))
	}
	return decodePullRequestURL(io.LimitReader(resp.Body, maxControlPlaneBody))
}

func gitProviderErrorKind(status int) string {
	switch {
	case status >= 200 && status < 300:
		return ""
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return "credential_failure"
	case status == http.StatusTooManyRequests:
		return "throttled"
	case status >= 500:
		return "unavailable"
	default:
		return "rejected"
	}
}

func decodePullRequestURL(body io.Reader) (string, error) {
	var parsed gitPullRequestResponse
	if err := json.NewDecoder(body).Decode(&parsed); err != nil {
		return "", instrument.FromExternal(err)
	}
	if !strings.HasPrefix(parsed.HTMLURL, "https://") && !strings.HasPrefix(parsed.HTMLURL, "http://") {
		return "", instrument.NewError("unavailable", "git revert PR API response carried no pull request URL")
	}
	return parsed.HTMLURL, nil
}
