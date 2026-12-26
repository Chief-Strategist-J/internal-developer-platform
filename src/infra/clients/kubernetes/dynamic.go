/*
ALGORITHM & ARCHITECTURE BLUEPRINT: KUBERNETES DYNAMIC CLIENT

  - Builds the dynamic client for custom resources from the same rest configuration as the typed client.
*/
package kubernetes

import "k8s.io/client-go/dynamic"

func NewDynamicClientFromConfig(kubeconfigPath, masterURL string) (dynamic.Interface, error) {
	restConfig, err := resolveRestConfig(kubeconfigPath, masterURL)
	if err != nil {
		return nil, err
	}
	return dynamic.NewForConfig(restConfig)
}
