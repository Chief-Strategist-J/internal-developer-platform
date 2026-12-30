/*
ALGORITHM & ARCHITECTURE BLUEPRINT: KUBERNETES ROLLOUT OBSERVATION (V.3 role 11)

 1. Role:
    - Reads the Deployment and its pods to report whether a run's rollout is complete, failed or still progressing.
 2. Invariants:
    - The rollout deadline is the cluster's progressDeadlineSeconds; a read error is never reported as a failure.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"fmt"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	progressDeadlineReason = "ProgressDeadlineExceeded"
	rolloutCompleteReason  = "NewReplicaSetAvailable"
)

func (a *LiveKubernetesRolloutAdapter) ObserveRollout(ctx context.Context, req contracts.DeployRequest) (done bool, failure string, err error) {
	err = a.attempt(ctx, "k8s.rollout observe", func(opCtx context.Context) error {
		dep, getErr := a.client.Clientset().AppsV1().Deployments(req.Namespace).Get(opCtx, req.ServiceName, metav1.GetOptions{})
		if k8serrors.IsNotFound(getErr) {
			done, failure = true, "the workload no longer exists in the cluster"
			return nil
		}
		if getErr != nil {
			return getErr
		}
		done, failure = rolloutState(dep, labelSafe(req.RunID))
		if !done || failure != "" {
			failure = a.withPodReason(opCtx, req, failure)
		}
		return nil
	})
	return done, failure, err
}

func rolloutState(dep *appsv1.Deployment, runID string) (bool, string) {
	if dep.Spec.Template.Annotations[annotationDeployRunID] != runID {
		return true, "the workload was replaced by a later deployment"
	}
	s := dep.Status
	if s.ObservedGeneration < dep.Generation {
		return false, ""
	}
	progress := progressCondition(s)
	if progress.Reason == progressDeadlineReason {
		return true, progress.Message + replicaFailure(s)
	}
	want := *dep.Spec.Replicas
	return progress.Reason == rolloutCompleteReason && s.UpdatedReplicas == want && s.Replicas == want && s.AvailableReplicas == want, ""
}

func progressCondition(s appsv1.DeploymentStatus) appsv1.DeploymentCondition {
	for _, c := range s.Conditions {
		if c.Type == appsv1.DeploymentProgressing {
			return c
		}
	}
	return appsv1.DeploymentCondition{}
}

func replicaFailure(s appsv1.DeploymentStatus) string {
	for _, c := range s.Conditions {
		if c.Type == appsv1.DeploymentReplicaFailure && c.Status == corev1.ConditionTrue {
			return " " + c.Message
		}
	}
	return ""
}

func (a *LiveKubernetesRolloutAdapter) withPodReason(ctx context.Context, req contracts.DeployRequest, failure string) string {
	pods, err := a.client.Clientset().CoreV1().Pods(req.Namespace).List(ctx, metav1.ListOptions{LabelSelector: "app.kubernetes.io/name=" + req.ServiceName})
	if err != nil {
		return failure
	}
	for _, pod := range pods.Items {
		if pod.Annotations[annotationDeployRunID] != labelSafe(req.RunID) {
			continue
		}
		if reason := podReason(pod.Status); reason != "" {
			return failure + " " + reason
		}
	}
	return failure
}

// ListWorkloadPods returns the pods of this run that belong to the tenant.
func (a *LiveKubernetesRolloutAdapter) ListWorkloadPods(ctx context.Context, req contracts.DeployRequest) (out []contracts.DeploymentPod, err error) {
	if a.client == nil {
		return nil, sharedErrors.NewDownstreamUnavailableError("kubernetes cluster client unavailable: fail-closed")
	}
	err = a.attempt(ctx, "k8s.rollout list_pods", func(opCtx context.Context) error {
		selector := "app.kubernetes.io/name=" + req.ServiceName + "," + tenantLabel + "=" + req.TenantID
		pods, listErr := a.client.Clientset().CoreV1().Pods(req.Namespace).List(opCtx, metav1.ListOptions{LabelSelector: selector})
		if listErr != nil {
			return listErr
		}
		out = nil
		for _, pod := range pods.Items {
			if pod.Annotations[annotationDeployRunID] == labelSafe(req.RunID) {
				out = append(out, podView(pod))
			}
		}
		return nil
	})
	return out, err
}

func podView(pod corev1.Pod) contracts.DeploymentPod {
	view := contracts.DeploymentPod{Name: pod.Name, Phase: string(pod.Status.Phase), Node: pod.Spec.NodeName}
	for _, c := range pod.Status.Conditions {
		view.Ready = view.Ready || (c.Type == corev1.PodReady && c.Status == corev1.ConditionTrue)
	}
	for _, c := range pod.Status.ContainerStatuses {
		view.Restarts += c.RestartCount
		view.Image = c.Image
	}
	if !view.Ready {
		view.Reason = podReason(pod.Status)
	}
	return view
}

func podReason(status corev1.PodStatus) string {
	for _, c := range status.ContainerStatuses {
		if w := c.State.Waiting; w != nil && w.Reason != "" {
			return w.Reason + ": " + w.Message
		}
		if t := c.State.Terminated; t != nil && t.Reason != "" {
			return t.Reason + ": " + t.Message
		}
	}
	for _, c := range status.Conditions {
		if c.Status == corev1.ConditionFalse && c.Message != "" {
			return c.Reason + ": " + c.Message
		}
	}
	return ""
}

func applyAppRuntime(spec *appsv1.DeploymentSpec, req contracts.DeployRequest) {
	if req.Runtime == nil {
		return
	}
	if req.Recreate {
		spec.Strategy.Type = appsv1.RecreateDeploymentStrategyType
	}
	c := &spec.Template.Spec.Containers[0]
	c.Command, c.Args = req.Runtime.Command, req.Runtime.Args
	if len(req.Runtime.Ports) > 0 {
		c.Ports = appContainerPorts(req)
	}
	c.Resources = appResources(req.Runtime.Resources)
	c.ReadinessProbe, c.LivenessProbe = appProbe(req.Runtime.HealthCheck, req.Port), nil
}

func (a *LiveKubernetesRolloutAdapter) AwaitRollout(ctx context.Context, req contracts.DeployRequest, interval time.Duration) error {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		done, failure, err := a.ObserveRollout(ctx, req)
		if err != nil {
			return err
		}
		if done && failure == "" {
			return nil
		}
		if done {
			return fmt.Errorf("rollout failed: %s", failure)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the new pods did not become ready: %s", failure)
		case <-tick.C:
		}
	}
}
