package rollouts

import (
	"strings"

	"internal-developer-platform/src/shared/errors"
)

const (
	RolloutAPIVersion                 = "argoproj.io/v1alpha1"
	RolloutKind                       = "Rollout"
	AnalysisTemplateKind              = "AnalysisTemplate"
	IstioAPIVersion                   = "networking.istio.io/v1alpha3"
	VirtualServiceKind                = "VirtualService"
	DestinationRuleKind               = "DestinationRule"
	MetricProviderPrometheus          = "prometheus"
	DefaultAnalysisInterval           = "30s"
	DefaultAnalysisCount              = 5
	DefaultFailureLimit               = 1
	DefaultInconclusiveLimit          = 0
	DefaultConsecutiveErrorLimit      = 1
	DefaultCanarySubset               = "canary"
	DefaultStableSubset               = "stable"
	DefaultRouteName                  = "primary"
	DefaultPrometheusAddress          = "http://prometheus-k8s.monitoring.svc.cluster.local:9090"
	DefaultMaxErrorRateDeltaCondition = "result[0] <= 0.001"
	DefaultP99LatencyCondition        = "result[0] <= 200"
	IstioMutualTLSMode                = "ISTIO_MUTUAL"

	IgnoreDiffGroupIstio    = "networking.istio.io"
	IgnoreDiffKindVS        = "VirtualService"
	IgnoreDiffRoutePointer  = "/spec/http/0/route"
	IgnoreDiffGroupArgo     = "argoproj.io"
	IgnoreDiffKindRollout   = "Rollout"
	IgnoreDiffStatusPointer = "/status"

	ErrEmptyNameMsg              = "name must not be empty"
	ErrEmptyNamespaceMsg         = "namespace must not be empty"
	ErrInvalidReplicasMsg        = "replicas must be greater than zero"
	ErrEmptyWorkloadDigestMsg    = "workload digest must not be empty"
	ErrEmptyStableServiceMsg     = "stable service name must not be empty"
	ErrEmptyCanaryServiceMsg     = "canary service name must not be empty"
	ErrEmptyVirtualServiceMsg    = "virtual service name must not be empty"
	ErrEmptyPrometheusAddressMsg = "prometheus address must not be empty"
)

type CanaryStep struct {
	SetWeight     *int32 `json:"setWeight,omitempty" yaml:"setWeight,omitempty"`
	PauseDuration string `json:"pauseDuration,omitempty" yaml:"pauseDuration,omitempty"`
}

type RolloutManifestConfig struct {
	Name               string
	Namespace          string
	Replicas           int32
	WorkloadDigest     string
	StableServiceName  string
	CanaryServiceName  string
	VirtualServiceName string
	PrometheusAddress  string
	CanarySteps        []CanaryStep
}

func (c RolloutManifestConfig) Validate() error {
	if strings.TrimSpace(c.Name) == "" {
		return errors.NewValidationError(ErrEmptyNameMsg)
	}
	if strings.TrimSpace(c.Namespace) == "" {
		return errors.NewValidationError(ErrEmptyNamespaceMsg)
	}
	if c.Replicas <= 0 {
		return errors.NewValidationError(ErrInvalidReplicasMsg)
	}
	if strings.TrimSpace(c.WorkloadDigest) == "" {
		return errors.NewValidationError(ErrEmptyWorkloadDigestMsg)
	}
	if strings.TrimSpace(c.StableServiceName) == "" {
		return errors.NewValidationError(ErrEmptyStableServiceMsg)
	}
	if strings.TrimSpace(c.CanaryServiceName) == "" {
		return errors.NewValidationError(ErrEmptyCanaryServiceMsg)
	}
	if strings.TrimSpace(c.VirtualServiceName) == "" {
		return errors.NewValidationError(ErrEmptyVirtualServiceMsg)
	}
	return nil
}

type ArgoCDIgnoreDifference struct {
	Group        string   `json:"group" yaml:"group"`
	Kind         string   `json:"kind" yaml:"kind"`
	JSONPointers []string `json:"jsonPointers" yaml:"jsonPointers"`
}

type K8sObjectMeta struct {
	Name      string            `yaml:"name"`
	Namespace string            `yaml:"namespace"`
	Labels    map[string]string `yaml:"labels"`
}

type AnalysisTemplateManifest struct {
	APIVersion string               `yaml:"apiVersion"`
	Kind       string               `yaml:"kind"`
	Metadata   K8sObjectMeta        `yaml:"metadata"`
	Spec       AnalysisTemplateSpec `yaml:"spec"`
}

type AnalysisTemplateSpec struct {
	Metrics []AnalysisMetricSpec `yaml:"metrics"`
}

type AnalysisMetricSpec struct {
	Name                  string                 `yaml:"name"`
	Interval              string                 `yaml:"interval"`
	Count                 int                    `yaml:"count"`
	FailureLimit          int                    `yaml:"failureLimit"`
	InconclusiveLimit     int                    `yaml:"inconclusiveLimit"`
	ConsecutiveErrorLimit int                    `yaml:"consecutiveErrorLimit"`
	SuccessCondition      string                 `yaml:"successCondition"`
	Provider              AnalysisMetricProvider `yaml:"provider"`
}

type AnalysisMetricProvider struct {
	Prometheus PrometheusProviderConfig `yaml:"prometheus"`
}

type PrometheusProviderConfig struct {
	Address string `yaml:"address"`
	Query   string `yaml:"query"`
}

type VirtualServiceManifest struct {
	APIVersion string             `yaml:"apiVersion"`
	Kind       string             `yaml:"kind"`
	Metadata   K8sObjectMeta      `yaml:"metadata"`
	Spec       VirtualServiceSpec `yaml:"spec"`
}

type VirtualServiceSpec struct {
	Hosts []string          `yaml:"hosts"`
	HTTP  []HTTPRouteConfig `yaml:"http"`
}

type HTTPRouteConfig struct {
	Name  string            `yaml:"name"`
	Route []HTTPRouteWeight `yaml:"route"`
}

type HTTPRouteWeight struct {
	Destination RouteDestination `yaml:"destination"`
	Weight      int              `yaml:"weight"`
}

type RouteDestination struct {
	Host   string `yaml:"host"`
	Subset string `yaml:"subset"`
}

type DestinationRuleManifest struct {
	APIVersion string              `yaml:"apiVersion"`
	Kind       string              `yaml:"kind"`
	Metadata   K8sObjectMeta       `yaml:"metadata"`
	Spec       DestinationRuleSpec `yaml:"spec"`
}

type DestinationRuleSpec struct {
	Host          string            `yaml:"host"`
	TrafficPolicy TrafficPolicySpec `yaml:"trafficPolicy"`
	Subsets       []SubsetSpec      `yaml:"subsets"`
}

type TrafficPolicySpec struct {
	TLS TLSPolicySpec `yaml:"tls"`
}

type TLSPolicySpec struct {
	Mode string `yaml:"mode"`
}

type SubsetSpec struct {
	Name   string            `yaml:"name"`
	Labels map[string]string `yaml:"labels"`
}

type RolloutManifest struct {
	APIVersion string        `yaml:"apiVersion"`
	Kind       string        `yaml:"kind"`
	Metadata   K8sObjectMeta `yaml:"metadata"`
	Spec       RolloutSpec   `yaml:"spec"`
}

type RolloutSpec struct {
	Replicas int32               `yaml:"replicas"`
	Strategy RolloutStrategySpec `yaml:"strategy"`
	Template PodTemplateSpec     `yaml:"template"`
}

type RolloutStrategySpec struct {
	Canary CanaryStrategySpec `yaml:"canary"`
}

type CanaryStrategySpec struct {
	StableService  string              `yaml:"stableService"`
	CanaryService  string              `yaml:"canaryService"`
	StableMetadata PodTemplateMeta     `yaml:"stableMetadata"`
	CanaryMetadata PodTemplateMeta     `yaml:"canaryMetadata"`
	TrafficRouting TrafficRoutingSpec  `yaml:"trafficRouting"`
	Analysis       CanaryAnalysisSpec  `yaml:"analysis"`
	Steps          []RolloutCanaryStep `yaml:"steps"`
}

type TrafficRoutingSpec struct {
	Istio IstioTrafficRoutingSpec `yaml:"istio"`
}

type IstioTrafficRoutingSpec struct {
	VirtualService  IstioVirtualServiceRef  `yaml:"virtualService"`
	DestinationRule IstioDestinationRuleRef `yaml:"destinationRule"`
}

type IstioVirtualServiceRef struct {
	Name   string   `yaml:"name"`
	Routes []string `yaml:"routes"`
}

type IstioDestinationRuleRef struct {
	Name             string `yaml:"name"`
	CanarySubsetName string `yaml:"canarySubsetName"`
	StableSubsetName string `yaml:"stableSubsetName"`
}

type CanaryAnalysisSpec struct {
	Templates []AnalysisTemplateRef `yaml:"templates"`
}

type AnalysisTemplateRef struct {
	TemplateName string `yaml:"templateName"`
}

type RolloutCanaryStep struct {
	SetWeight *int32            `yaml:"setWeight,omitempty"`
	Pause     *RolloutPauseSpec `yaml:"pause,omitempty"`
}

type RolloutPauseSpec struct {
	Duration string `yaml:"duration"`
}

type PodTemplateSpec struct {
	Metadata PodTemplateMeta `yaml:"metadata"`
	Spec     PodSpec         `yaml:"spec"`
}

type PodTemplateMeta struct {
	Labels map[string]string `yaml:"labels"`
}

type PodSpec struct {
	Containers []ContainerSpec `yaml:"containers"`
}

type ContainerSpec struct {
	Name  string `yaml:"name"`
	Image string `yaml:"image"`
}
