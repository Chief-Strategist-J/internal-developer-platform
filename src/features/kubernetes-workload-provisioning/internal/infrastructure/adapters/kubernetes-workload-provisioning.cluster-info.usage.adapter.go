/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER USAGE ADAPTER (V.3 role 11)

 1. Role:
    - Reads live CPU and memory use from the metrics.k8s.io API (metrics-server).
 2. Invariants:
    - Without that API the answer is DEPENDENCY_UNAVAILABLE, never a value taken from the pod spec.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"encoding/json"

	corev1 "k8s.io/api/core/v1"

	sharedErrors "internal-developer-platform/src/shared/errors"
)

const metricsAPIGroupPath = "/apis/metrics.k8s.io/v1beta1"

type nodeUsage struct {
	Usage corev1.ResourceList `json:"usage"`
}

type podUsage struct {
	Containers []struct {
		Usage corev1.ResourceList `json:"usage"`
	} `json:"containers"`
}

func (a *ClusterInfoAdapter) readUsage(ctx context.Context, dst any, segments ...string) error {
	cs, err := a.clientset()
	if err != nil {
		return err
	}
	var raw []byte
	err = a.call(ctx, true, func(c context.Context) (e error) {
		raw, e = cs.CoreV1().RESTClient().Get().AbsPath(append([]string{metricsAPIGroupPath}, segments...)...).DoRaw(c)
		return e
	})
	if err == nil {
		err = json.Unmarshal(raw, dst)
	}
	if err != nil {
		return sharedErrors.NewDownstreamUnavailableError("cluster metrics API is unavailable")
	}
	return nil
}
