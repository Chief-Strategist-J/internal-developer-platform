package rollouts

import (
	"strings"

	"gopkg.in/yaml.v3"

	"internal-developer-platform/src/shared/errors"
)

type MeshRouterGenerator struct{}

func NewMeshRouterGenerator() *MeshRouterGenerator {
	return &MeshRouterGenerator{}
}

func (g *MeshRouterGenerator) GenerateVirtualService(config RolloutManifestConfig) (*VirtualServiceManifest, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}

	return &VirtualServiceManifest{
		APIVersion: IstioAPIVersion,
		Kind:       VirtualServiceKind,
		Metadata: K8sObjectMeta{
			Name:      config.VirtualServiceName,
			Namespace: config.Namespace,
			Labels:    map[string]string{"app.kubernetes.io/name": config.Name},
		},
		Spec: buildVirtualServiceSpec(config),
	}, nil
}

func buildVirtualServiceSpec(config RolloutManifestConfig) VirtualServiceSpec {
	return VirtualServiceSpec{
		Hosts: []string{config.VirtualServiceName},
		HTTP: []HTTPRouteConfig{
			{
				Name: DefaultRouteName,
				Route: []HTTPRouteWeight{
					{
						Destination: RouteDestination{Host: config.StableServiceName, Subset: DefaultStableSubset},
						Weight:      100,
					},
					{
						Destination: RouteDestination{Host: config.CanaryServiceName, Subset: DefaultCanarySubset},
						Weight:      0,
					},
				},
			},
		},
	}
}

func (g *MeshRouterGenerator) GenerateDestinationRule(config RolloutManifestConfig) (*DestinationRuleManifest, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}

	return &DestinationRuleManifest{
		APIVersion: IstioAPIVersion,
		Kind:       DestinationRuleKind,
		Metadata: K8sObjectMeta{
			Name:      config.Name,
			Namespace: config.Namespace,
			Labels:    map[string]string{"app.kubernetes.io/name": config.Name},
		},
		Spec: buildDestinationRuleSpec(config),
	}, nil
}

func buildDestinationRuleSpec(config RolloutManifestConfig) DestinationRuleSpec {
	return DestinationRuleSpec{
		Host:          config.VirtualServiceName,
		TrafficPolicy: TrafficPolicySpec{TLS: TLSPolicySpec{Mode: IstioMutualTLSMode}},
		Subsets: []SubsetSpec{
			{Name: DefaultStableSubset, Labels: map[string]string{"role": DefaultStableSubset}},
			{Name: DefaultCanarySubset, Labels: map[string]string{"role": DefaultCanarySubset}},
		},
	}
}

func (g *MeshRouterGenerator) GenerateVirtualServiceYAML(config RolloutManifestConfig) (string, error) {
	manifest, err := g.GenerateVirtualService(config)
	if err != nil {
		return "", err
	}
	bytes, err := yaml.Marshal(manifest)
	if err != nil {
		return "", errors.NewValidationError(err.Error())
	}
	return strings.TrimSpace(string(bytes)), nil
}

func (g *MeshRouterGenerator) GenerateDestinationRuleYAML(config RolloutManifestConfig) (string, error) {
	manifest, err := g.GenerateDestinationRule(config)
	if err != nil {
		return "", err
	}
	bytes, err := yaml.Marshal(manifest)
	if err != nil {
		return "", errors.NewValidationError(err.Error())
	}
	return strings.TrimSpace(string(bytes)), nil
}
