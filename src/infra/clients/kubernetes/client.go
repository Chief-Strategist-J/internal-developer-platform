package kubernetes

import (
	"context"
	"fmt"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/util/retry"

	"internal-developer-platform/src/infra/clients/resilience"
	apperrors "internal-developer-platform/src/shared/errors"
)

type KubernetesClient struct {
	clientset kubernetes.Interface
	executor  *resilience.ResilienceExecutor
	host      string
}

func (c *KubernetesClient) Host() string { return c.host }

func NewKubernetesClient(clientset kubernetes.Interface, config resilience.ResilienceConfig) *KubernetesClient {
	return &KubernetesClient{
		clientset: clientset,
		executor:  resilience.NewResilienceExecutor(config),
	}
}

func NewKubernetesClientFromConfig(kubeconfigPath string, masterURL string, config resilience.ResilienceConfig) (*KubernetesClient, error) {
	restConfig, err := resolveRestConfig(kubeconfigPath, masterURL)
	if err != nil {
		return nil, apperrors.NewDownstreamUnavailableError("failed to construct kubernetes rest configuration: " + err.Error())
	}

	clientset, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		return nil, apperrors.NewDownstreamUnavailableError("failed to initialize kubernetes clientset: " + err.Error())
	}

	client := NewKubernetesClient(clientset, config)
	client.host = restConfig.Host
	return client, nil
}

func isInClusterEndpoint(masterURL string) bool {
	trimmed := strings.TrimSpace(masterURL)
	return trimmed == "" || strings.HasPrefix(trimmed, "https://kubernetes.default.svc") || strings.Contains(trimmed, "k8s-api.internal")
}

// ServerOverride drops in-cluster aliases, which must not replace a kubeconfig server.
func ServerOverride(masterURL string) string {
	if isInClusterEndpoint(masterURL) {
		return ""
	}
	return masterURL
}

func resolveRestConfig(kubeconfigPath string, masterURL string) (*rest.Config, error) {
	if kubeconfigPath != "" {
		return clientcmd.BuildConfigFromFlags(ServerOverride(masterURL), kubeconfigPath)
	}
	if isInClusterEndpoint(masterURL) {
		if restConfig, err := rest.InClusterConfig(); err == nil {
			return restConfig, nil
		}
	}
	if strings.TrimSpace(masterURL) == "" {
		return nil, fmt.Errorf("kubernetes endpoint or kubeconfig path is required")
	}
	return clientcmd.BuildConfigFromFlags(masterURL, "")
}

func (c *KubernetesClient) Clientset() kubernetes.Interface {
	return c.clientset
}

func (c *KubernetesClient) Resilience() *resilience.ResilienceExecutor {
	return c.executor
}

func (c *KubernetesClient) CreateOrUpdateNamespace(ctx context.Context, name string, labels map[string]string) (*corev1.Namespace, error) {
	var result *corev1.Namespace
	err := c.executor.Execute(ctx, true, func(opCtx context.Context) error {
		ns, opErr := c.upsertNamespace(opCtx, name, labels)
		if opErr != nil {
			return opErr
		}
		result = ns
		return nil
	})
	return result, err
}

func (c *KubernetesClient) upsertNamespace(opCtx context.Context, name string, labels map[string]string) (*corev1.Namespace, error) {
	existing, getErr := c.clientset.CoreV1().Namespaces().Get(opCtx, name, metav1.GetOptions{})
	if getErr != nil {
		if k8serrors.IsNotFound(getErr) {
			return c.createNamespace(opCtx, name, labels)
		}
		return nil, c.mapKubernetesError(getErr)
	}
	return c.updateNamespaceLabels(opCtx, existing, labels)
}

func (c *KubernetesClient) createNamespace(opCtx context.Context, name string, labels map[string]string) (*corev1.Namespace, error) {
	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name:   name,
			Labels: labels,
		},
	}
	created, createErr := c.clientset.CoreV1().Namespaces().Create(opCtx, ns, metav1.CreateOptions{})
	if createErr != nil {
		return nil, c.mapKubernetesError(createErr)
	}
	return created, nil
}

func (c *KubernetesClient) updateNamespaceLabels(opCtx context.Context, existing *corev1.Namespace, labels map[string]string) (*corev1.Namespace, error) {
	if existing.Labels == nil {
		existing.Labels = make(map[string]string)
	}
	for k, v := range labels {
		existing.Labels[k] = v
	}
	updated, updateErr := c.clientset.CoreV1().Namespaces().Update(opCtx, existing, metav1.UpdateOptions{})
	if updateErr != nil {
		return nil, c.mapKubernetesError(updateErr)
	}
	return updated, nil
}

func (c *KubernetesClient) GetResourceQuota(ctx context.Context, namespace string, name string) (*corev1.ResourceQuota, error) {
	var result *corev1.ResourceQuota
	err := c.executor.Execute(ctx, true, func(opCtx context.Context) error {
		quota, getErr := c.clientset.CoreV1().ResourceQuotas(namespace).Get(opCtx, name, metav1.GetOptions{})
		if getErr != nil {
			return c.mapKubernetesError(getErr)
		}
		result = quota
		return nil
	})
	return result, err
}

func (c *KubernetesClient) CreateOrUpdateResourceQuota(ctx context.Context, namespace string, quota *corev1.ResourceQuota) (*corev1.ResourceQuota, error) {
	var result *corev1.ResourceQuota
	err := c.executor.Execute(ctx, true, func(opCtx context.Context) error {
		existing, getErr := c.clientset.CoreV1().ResourceQuotas(namespace).Get(opCtx, quota.Name, metav1.GetOptions{})
		if getErr != nil {
			if k8serrors.IsNotFound(getErr) {
				created, createErr := c.clientset.CoreV1().ResourceQuotas(namespace).Create(opCtx, quota, metav1.CreateOptions{})
				if createErr != nil {
					return c.mapKubernetesError(createErr)
				}
				result = created
				return nil
			}
			return c.mapKubernetesError(getErr)
		}

		existing.Spec = quota.Spec
		existing.Labels = quota.Labels
		updated, updateErr := c.clientset.CoreV1().ResourceQuotas(namespace).Update(opCtx, existing, metav1.UpdateOptions{})
		if updateErr != nil {
			return c.mapKubernetesError(updateErr)
		}
		result = updated
		return nil
	})
	return result, err
}

type DeploymentGuard func(existing *appsv1.Deployment) error

func (c *KubernetesClient) CreateOrUpdateDeployment(ctx context.Context, namespace string, deploy *appsv1.Deployment) (*appsv1.Deployment, error) {
	return c.CreateOrUpdateDeploymentGuarded(ctx, namespace, deploy, nil)
}

func (c *KubernetesClient) CreateOrUpdateDeploymentGuarded(ctx context.Context, namespace string, deploy *appsv1.Deployment, guard DeploymentGuard) (*appsv1.Deployment, error) {
	var result *appsv1.Deployment
	err := c.executor.Execute(ctx, true, func(opCtx context.Context) error {
		out, opErr := c.upsertDeployment(opCtx, namespace, deploy, guard)
		result = out
		return opErr
	})
	return result, err
}

func (c *KubernetesClient) upsertDeployment(ctx context.Context, namespace string, deploy *appsv1.Deployment, guard DeploymentGuard) (*appsv1.Deployment, error) {
	var out *appsv1.Deployment
	var refused error
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var writeErr error
		out, refused, writeErr = c.writeDeployment(ctx, namespace, deploy, guard)
		return writeErr
	})
	if refused != nil {
		return nil, refused
	}
	return out, c.mapKubernetesError(err)
}

func (c *KubernetesClient) writeDeployment(ctx context.Context, namespace string, deploy *appsv1.Deployment, guard DeploymentGuard) (out *appsv1.Deployment, refused, err error) {
	deployments := c.clientset.AppsV1().Deployments(namespace)
	existing, err := deployments.Get(ctx, deploy.Name, metav1.GetOptions{})
	if k8serrors.IsNotFound(err) {
		out, err = deployments.Create(ctx, deploy, metav1.CreateOptions{})
		return out, nil, err
	}
	if err != nil {
		return nil, nil, err
	}
	if guard != nil {
		if refused = guard(existing); refused != nil {
			return nil, refused, nil
		}
	}
	existing.Spec = deploy.Spec
	existing.Labels = deploy.Labels
	out, err = deployments.Update(ctx, existing, metav1.UpdateOptions{})
	return out, nil, err
}

func (c *KubernetesClient) GetDeployment(ctx context.Context, namespace string, name string) (*appsv1.Deployment, error) {
	var result *appsv1.Deployment
	err := c.executor.Execute(ctx, true, func(opCtx context.Context) error {
		deploy, getErr := c.clientset.AppsV1().Deployments(namespace).Get(opCtx, name, metav1.GetOptions{})
		if getErr != nil {
			return c.mapKubernetesError(getErr)
		}
		result = deploy
		return nil
	})
	return result, err
}

func (c *KubernetesClient) CreateOrUpdatePDB(ctx context.Context, namespace string, pdb *policyv1.PodDisruptionBudget) (*policyv1.PodDisruptionBudget, error) {
	var result *policyv1.PodDisruptionBudget
	err := c.executor.Execute(ctx, true, func(opCtx context.Context) error {
		existing, getErr := c.clientset.PolicyV1().PodDisruptionBudgets(namespace).Get(opCtx, pdb.Name, metav1.GetOptions{})
		if getErr != nil {
			if k8serrors.IsNotFound(getErr) {
				created, createErr := c.clientset.PolicyV1().PodDisruptionBudgets(namespace).Create(opCtx, pdb, metav1.CreateOptions{})
				if createErr != nil {
					return c.mapKubernetesError(createErr)
				}
				result = created
				return nil
			}
			return c.mapKubernetesError(getErr)
		}

		existing.Spec = pdb.Spec
		existing.Labels = pdb.Labels
		updated, updateErr := c.clientset.PolicyV1().PodDisruptionBudgets(namespace).Update(opCtx, existing, metav1.UpdateOptions{})
		if updateErr != nil {
			return c.mapKubernetesError(updateErr)
		}
		result = updated
		return nil
	})
	return result, err
}

func (c *KubernetesClient) GetDeploymentReadyReplicas(ctx context.Context, namespace string, name string) (int32, error) {
	var ready int32
	err := c.executor.Execute(ctx, true, func(opCtx context.Context) error {
		deploy, getErr := c.clientset.AppsV1().Deployments(namespace).Get(opCtx, name, metav1.GetOptions{})
		if getErr != nil {
			return c.mapKubernetesError(getErr)
		}
		ready = deploy.Status.ReadyReplicas
		return nil
	})
	return ready, err
}

func (c *KubernetesClient) mapKubernetesError(err error) error {
	if err == nil {
		return nil
	}

	if k8serrors.IsNotFound(err) {
		return apperrors.NewNotFoundError(err.Error())
	}
	if k8serrors.IsConflict(err) {
		return apperrors.NewConflictError(err.Error())
	}
	if k8serrors.IsUnauthorized(err) {
		return apperrors.NewUnauthorizedError(err.Error())
	}
	if k8serrors.IsForbidden(err) {
		return apperrors.NewForbiddenError(err.Error())
	}
	if k8serrors.IsTooManyRequests(err) {
		return apperrors.NewDownstreamRateLimitedError(err.Error())
	}
	if k8serrors.IsServerTimeout(err) || k8serrors.IsServiceUnavailable(err) {
		return apperrors.NewDownstreamUnavailableError(err.Error())
	}

	return apperrors.NewDownstreamUnavailableError(err.Error())
}
