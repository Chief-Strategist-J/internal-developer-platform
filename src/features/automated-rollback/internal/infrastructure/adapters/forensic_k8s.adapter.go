/*
ALGORITHM & ARCHITECTURE BLUEPRINT: FORENSIC POD ADAPTER (V.3 role 11, I-03, OB v4.0, RB-10, RB-11)

1. Purpose:
   - Implements ForensicPodPort on Kubernetes: finds the canary pods of one Rollout, reads their logs, and deletes one
     pod after its evidence is stored (D-RB-QUARANTINE, ADR-001: capture, then keep one pod isolated until its TTL).
2. Invariants:
   - The canary revision is the Rollout's status.currentPodHash and never equals status.stableRS; a Rollout with no
     distinct canary revision yields an error, never the stable pods.
   - Pod names reach Kubernetes only after validation against the DNS-1123 name pattern.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"
	"regexp"
	"sort"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	corev1ac "k8s.io/client-go/applyconfigurations/core/v1"
	metav1ac "k8s.io/client-go/applyconfigurations/meta/v1"
	netv1ac "k8s.io/client-go/applyconfigurations/networking/v1"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	corelisters "k8s.io/client-go/listers/core/v1"
	"k8s.io/client-go/tools/cache"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
)

const podKind = "Pod"

var podNameRegex = regexp.MustCompile(`^[a-z0-9]([-a-z0-9.]{0,251}[a-z0-9])?$`)

type K8sForensicPodAdapter struct {
	dyn         dynamic.Interface
	kube        kubernetes.Interface
	namespace   string
	tailLines   int64
	timeout     time.Duration
	watchMu     sync.Mutex
	quarantined corelisters.PodLister
}

func NewK8sForensicPodAdapter(dyn dynamic.Interface, kube kubernetes.Interface, namespace string, tailLines int, timeout time.Duration) *K8sForensicPodAdapter {
	if namespace == "" {
		namespace = metav1.NamespaceDefault
	}
	return &K8sForensicPodAdapter{dyn: dyn, kube: kube, namespace: namespace, tailLines: int64(tailLines), timeout: timeout}
}

func (a *K8sForensicPodAdapter) canaryHash(ctx context.Context, rolloutID string) (string, error) {
	if a.dyn == nil {
		return "", instrument.NewError("unavailable", "kubernetes dynamic client unavailable")
	}
	rollout, err := instrument.ClientSpanResult(ctx, "GET kubernetes rollout", func(cctx context.Context) (*unstructured.Unstructured, error) {
		obj, gErr := a.dyn.Resource(rolloutGVR).Namespace(a.namespace).Get(cctx, rolloutID, metav1.GetOptions{})
		return obj, instrument.FromExternal(gErr)
	})
	if err != nil {
		return "", err
	}
	current, _, _ := unstructured.NestedString(rollout.Object, "status", "currentPodHash")
	stable, _, _ := unstructured.NestedString(rollout.Object, "status", "stableRS")
	if current == "" || current == stable {
		return "", instrument.NewError("unavailable", "rollout has no canary revision distinct from stable")
	}
	return current, nil
}

func (a *K8sForensicPodAdapter) ListCanaryPods(ctx context.Context, _, _, rolloutID string) ([]contracts.CanaryPod, error) {
	start := time.Now()
	pods, err := instrument.ClientSpanResult(ctx, "GET kubernetes canary_pods", func(parent context.Context) ([]contracts.CanaryPod, error) {
		cctx, cancel := a.bounded(parent)
		defer cancel()
		hash, hErr := a.canaryHash(cctx, rolloutID)
		if hErr != nil {
			return nil, hErr
		}
		list, lErr := instrument.ClientSpanResult(cctx, "LIST kubernetes pods", func(lctx context.Context) (*corev1.PodList, error) {
			pl, err := a.kube.CoreV1().Pods(a.namespace).List(lctx, metav1.ListOptions{LabelSelector: rolloutPodTemplateHashLabel + "=" + hash})
			return pl, instrument.FromExternal(err)
		})
		if lErr != nil {
			return nil, lErr
		}
		return canaryPodsFrom(list.Items), nil
	})
	return pods, recordCPMetric("automated-rollback-k8s-argo-rollouts", "list_canary_pods", start, err)
}

func canaryPodsFrom(items []corev1.Pod) []contracts.CanaryPod {
	pods := make([]contracts.CanaryPod, 0, len(items))
	for i := range items {
		pods = append(pods, contracts.CanaryPod{Name: items[i].Name, IP: items[i].Status.PodIP})
	}
	sort.Slice(pods, func(i, j int) bool { return pods[i].Name < pods[j].Name })
	return pods
}

func validatePodName(name string) error {
	if !podNameRegex.MatchString(name) {
		return instrument.NewError("validation", "pod name is not a valid Kubernetes object name")
	}
	return nil
}

func (a *K8sForensicPodAdapter) CollectPodLogs(ctx context.Context, podName string) ([]byte, error) {
	start := time.Now()
	logs, err := instrument.ClientSpanResult(ctx, "GET kubernetes pod_logs", func(parent context.Context) ([]byte, error) {
		cctx, cancel := a.bounded(parent)
		defer cancel()
		if vErr := validatePodName(podName); vErr != nil {
			return nil, vErr
		}
		body, rErr := a.kube.CoreV1().Pods(a.namespace).GetLogs(podName, &corev1.PodLogOptions{TailLines: &a.tailLines}).DoRaw(cctx)
		if rErr != nil {
			return nil, instrument.FromExternal(rErr)
		}
		return body, nil
	})
	return logs, recordCPMetric("automated-rollback-k8s-argo-rollouts", "collect_pod_logs", start, err)
}

func (a *K8sForensicPodAdapter) bounded(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, a.timeout)
}

func (a *K8sForensicPodAdapter) routingLabelKeys(ctx context.Context, rolloutID string) ([]string, error) {
	rollout, err := instrument.ClientSpanResult(ctx, "GET kubernetes rollout", func(cctx context.Context) (*unstructured.Unstructured, error) {
		obj, gErr := a.dyn.Resource(rolloutGVR).Namespace(a.namespace).Get(cctx, rolloutID, metav1.GetOptions{})
		return obj, instrument.FromExternal(gErr)
	})
	if err != nil {
		return nil, err
	}
	matchLabels, _, _ := unstructured.NestedStringMap(rollout.Object, "spec", "selector", "matchLabels")
	if len(matchLabels) == 0 {
		return nil, instrument.NewError("unavailable", "rollout declares no selector labels, so routing labels cannot be identified")
	}
	keys := []string{rolloutPodTemplateHashLabel}
	for k := range matchLabels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys, nil
}

func ownershipLabels(tenantID string) map[string]string {
	return map[string]string{
		contracts.ManagedByLabelKey:    contracts.QuarantineFieldManager,
		contracts.OwnerFeatureLabelKey: contracts.OwnerFeatureLabelValue,
		contracts.TenantLabelKey:       tenantID,
	}
}

func (a *K8sForensicPodAdapter) applyDenyAllPolicy(ctx context.Context, tenantID, rolloutID string, pod *corev1.Pod) error {
	owner := metav1ac.OwnerReference().WithAPIVersion(corev1.SchemeGroupVersion.String()).WithKind(podKind).WithName(pod.Name).WithUID(pod.UID)
	spec := netv1ac.NetworkPolicySpec().
		WithPodSelector(metav1ac.LabelSelector().WithMatchLabels(map[string]string{contracts.QuarantineLabelKey: rolloutID})).
		WithPolicyTypes(networkingv1.PolicyTypeIngress, networkingv1.PolicyTypeEgress)
	policy := netv1ac.NetworkPolicy(queries.BuildQuarantinePolicyName(pod.Name), a.namespace).
		WithLabels(ownershipLabels(tenantID)).WithOwnerReferences(owner).WithSpec(spec)
	return instrument.ClientSpan(ctx, "APPLY kubernetes network_policy", func(cctx context.Context) error {
		_, err := a.kube.NetworkingV1().NetworkPolicies(a.namespace).Apply(cctx, policy, metav1.ApplyOptions{FieldManager: contracts.QuarantineFieldManager, Force: true})
		return instrument.FromExternal(err)
	})
}

type isolationTarget struct {
	tenantID    string
	rolloutID   string
	podName     string
	routingKeys []string
	expiresAt   time.Time
}

func (a *K8sForensicPodAdapter) releaseFromRouting(ctx context.Context, t isolationTarget) error {
	labels := ownershipLabels(t.tenantID)
	labels[contracts.QuarantineLabelKey] = t.rolloutID
	for _, k := range t.routingKeys {
		labels[k] = contracts.QuarantinedRoutingLabelValue
	}
	pod := corev1ac.Pod(t.podName, a.namespace).WithLabels(labels).
		WithAnnotations(map[string]string{contracts.QuarantineExpiryAnnotation: t.expiresAt.UTC().Format(time.RFC3339)})
	return instrument.ClientSpan(ctx, "APPLY kubernetes pod", func(cctx context.Context) error {
		_, err := a.kube.CoreV1().Pods(a.namespace).Apply(cctx, pod, metav1.ApplyOptions{FieldManager: contracts.QuarantineFieldManager, Force: true})
		return instrument.FromExternal(err)
	})
}

func validateLabelValue(value string) error {
	if len(value) == 0 || len(value) > queries.LabelValueMaxLength {
		return instrument.NewError("validation", "identifier is not a valid Kubernetes label value")
	}
	return nil
}

func (a *K8sForensicPodAdapter) IsolateCanaryPod(ctx context.Context, tenantID, rolloutID, podName string, ttl time.Duration) error {
	start := time.Now()
	err := instrument.ClientSpan(ctx, "APPLY kubernetes quarantine_pod", func(cctx context.Context) error {
		bctx, cancel := a.bounded(cctx)
		defer cancel()
		if vErr := firstError(validatePodName(podName), validateLabelValue(tenantID), validateLabelValue(rolloutID)); vErr != nil {
			return vErr
		}
		if ttl <= 0 {
			return instrument.NewError("validation", "quarantine ttl must be positive")
		}
		keys, kErr := a.routingLabelKeys(bctx, rolloutID)
		if kErr != nil {
			return kErr
		}
		pod, gErr := instrument.ClientSpanResult(bctx, "GET kubernetes pod", func(gctx context.Context) (*corev1.Pod, error) {
			p, err := a.kube.CoreV1().Pods(a.namespace).Get(gctx, podName, metav1.GetOptions{})
			return p, instrument.FromExternal(err)
		})
		if gErr != nil {
			return gErr
		}
		if pErr := a.applyDenyAllPolicy(bctx, tenantID, rolloutID, pod); pErr != nil {
			return pErr
		}
		return a.releaseFromRouting(bctx, isolationTarget{tenantID: tenantID, rolloutID: rolloutID, podName: podName, routingKeys: keys, expiresAt: time.Now().Add(ttl)})
	})
	return recordCPMetric("automated-rollback-k8s-argo-rollouts", "isolate_canary_pod", start, err)
}

func firstError(errs ...error) error {
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}

func (a *K8sForensicPodAdapter) WatchQuarantinedPods(ctx context.Context) error {
	a.watchMu.Lock()
	defer a.watchMu.Unlock()
	if a.quarantined != nil {
		return nil
	}
	return instrument.ClientSpan(ctx, "LIST kubernetes quarantined_pods watch", func(context.Context) error {
		factory := informers.NewSharedInformerFactoryWithOptions(a.kube, 0, informers.WithNamespace(a.namespace),
			informers.WithTweakListOptions(func(o *metav1.ListOptions) { o.LabelSelector = contracts.QuarantineLabelKey }))
		informer := factory.Core().V1().Pods()
		lister := informer.Lister()
		synced := informer.Informer().HasSynced
		factory.Start(ctx.Done())
		if !cache.WaitForCacheSync(ctx.Done(), synced) {
			return instrument.NewError("unavailable", "quarantined pod cache did not sync")
		}
		a.quarantined = lister
		return nil
	})
}

func quarantinedPodsFrom(items []*corev1.Pod) []contracts.QuarantinedPod {
	pods := make([]contracts.QuarantinedPod, 0, len(items))
	for _, item := range items {
		expires, _ := time.Parse(time.RFC3339, item.Annotations[contracts.QuarantineExpiryAnnotation])
		pods = append(pods, contracts.QuarantinedPod{Name: item.Name, RolloutID: item.Labels[contracts.QuarantineLabelKey], ExpiresAt: expires})
	}
	sort.Slice(pods, func(i, j int) bool { return pods[i].Name < pods[j].Name })
	return pods
}

func (a *K8sForensicPodAdapter) ListQuarantinedPods(ctx context.Context) ([]contracts.QuarantinedPod, error) {
	start := time.Now()
	pods, err := instrument.ClientSpanResult(ctx, "GET kubernetes quarantined_pods cache", func(_ context.Context) ([]contracts.QuarantinedPod, error) {
		if a.quarantined == nil {
			return nil, instrument.NewError("unavailable", "quarantined pod watch has not started")
		}
		items, lErr := a.quarantined.Pods(a.namespace).List(labels.Everything())
		if lErr != nil {
			return nil, instrument.FromExternal(lErr)
		}
		return quarantinedPodsFrom(items), nil
	})
	return pods, recordCPMetric("automated-rollback-k8s-argo-rollouts", "list_quarantined_pods", start, err)
}

func (a *K8sForensicPodAdapter) DeleteQuarantinedPod(ctx context.Context, podName string) error {
	start := time.Now()
	err := instrument.ClientSpan(ctx, "DELETE kubernetes quarantined_pod", func(cctx context.Context) error {
		bctx, cancel := a.bounded(cctx)
		defer cancel()
		if vErr := validatePodName(podName); vErr != nil {
			return vErr
		}
		pErr := a.kube.CoreV1().Pods(a.namespace).Delete(bctx, podName, metav1.DeleteOptions{})
		if pErr != nil && !apierrors.IsNotFound(pErr) {
			return instrument.FromExternal(pErr)
		}
		nErr := a.kube.NetworkingV1().NetworkPolicies(a.namespace).Delete(bctx, queries.BuildQuarantinePolicyName(podName), metav1.DeleteOptions{})
		if nErr != nil && !apierrors.IsNotFound(nErr) {
			return instrument.FromExternal(nErr)
		}
		return nil
	})
	return recordCPMetric("automated-rollback-k8s-argo-rollouts", "delete_quarantined_pod", start, err)
}

func (a *K8sForensicPodAdapter) DeleteCanaryPod(ctx context.Context, podName string) error {
	start := time.Now()
	err := instrument.ClientSpan(ctx, "DELETE kubernetes canary_pod", func(parent context.Context) error {
		cctx, cancel := a.bounded(parent)
		defer cancel()
		if vErr := validatePodName(podName); vErr != nil {
			return vErr
		}
		if dErr := a.kube.CoreV1().Pods(a.namespace).Delete(cctx, podName, metav1.DeleteOptions{}); dErr != nil {
			return instrument.FromExternal(dErr)
		}
		return nil
	})
	return recordCPMetric("automated-rollback-k8s-argo-rollouts", "delete_canary_pod", start, err)
}
