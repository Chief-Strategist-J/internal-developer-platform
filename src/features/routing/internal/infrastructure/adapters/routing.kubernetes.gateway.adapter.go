/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing KUBERNETES GATEWAY ADAPTER

  - Read only: whether the Gateway object is in the cluster and where the ingress gateway listens.
*/
package adapters

import (
	"context"
	"strconv"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8sschema "k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	k8s "k8s.io/client-go/kubernetes"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/infrastructure/ports"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

var _ ports.GatewayRuntimePort = (*KubernetesGatewayAdapter)(nil)

var gatewayResource = k8sschema.GroupVersionResource{Group: "networking.istio.io", Version: "v1", Resource: "gateways"}

type KubernetesGatewayAdapter struct {
	clientset k8s.Interface
	dynamic   dynamic.Interface
	selector  string
}

func NewKubernetesGatewayAdapter(clientset k8s.Interface, dyn dynamic.Interface, selector string) *KubernetesGatewayAdapter {
	return &KubernetesGatewayAdapter{clientset: clientset, dynamic: dyn, selector: selector}
}

func unreachable(err error) error {
	return sharedErrors.NewDownstreamUnavailableError("the cluster could not be read: " + err.Error())
}

func (a *KubernetesGatewayAdapter) Status(ctx context.Context, namespace, name string) (contracts.GatewayStatus, error) {
	if a.dynamic == nil {
		return contracts.GatewayStatus{}, sharedErrors.NewDownstreamUnavailableError("no cluster access is configured")
	}
	_, err := a.dynamic.Resource(gatewayResource).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return contracts.GatewayStatus{Message: "the gateway is not in the cluster"}, nil
	}
	if err != nil {
		return contracts.GatewayStatus{}, unreachable(err)
	}
	return contracts.GatewayStatus{Programmed: true}, nil
}

func (a *KubernetesGatewayAdapter) Addresses(ctx context.Context) ([]contracts.GatewayAddress, error) {
	if a.clientset == nil {
		return nil, sharedErrors.NewDownstreamUnavailableError("no cluster access is configured")
	}
	services, err := a.clientset.CoreV1().Services("").List(ctx, metav1.ListOptions{LabelSelector: a.selector})
	if err != nil {
		return nil, unreachable(err)
	}
	out := []contracts.GatewayAddress{}
	for _, service := range services.Items {
		for _, in := range service.Status.LoadBalancer.Ingress {
			out = append(out, address("IPAddress", in.IP)...)
			out = append(out, address("Hostname", in.Hostname)...)
		}
		for _, port := range service.Spec.Ports {
			if port.NodePort > 0 {
				out = append(out, address("NodePort", strconv.Itoa(int(port.NodePort)))...)
			}
		}
	}
	return out, nil
}

func address(kind, value string) []contracts.GatewayAddress {
	if value == "" {
		return nil
	}
	return []contracts.GatewayAddress{{Type: kind, Value: value}}
}
