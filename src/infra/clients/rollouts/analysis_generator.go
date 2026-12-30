package rollouts

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"

	"internal-developer-platform/src/shared/errors"
)

const (
	MetricCanaryErrorRateDelta = "canary-error-rate-delta"
	MetricCanaryP99Latency     = "canary-p99-latency"

	PromQLErrorRateDeltaFormat = `((sum(rate(istio_requests_total{reporter="destination",destination_workload_namespace=%[1]q,destination_canonical_service=%[2]q,destination_version="canary",response_code=~"5.*"}[1m])) or vector(0)) / sum(rate(istio_requests_total{reporter="destination",destination_workload_namespace=%[1]q,destination_canonical_service=%[2]q,destination_version="canary"}[1m]))) - ((sum(rate(istio_requests_total{reporter="destination",destination_workload_namespace=%[1]q,destination_canonical_service=%[2]q,destination_version="stable",response_code=~"5.*"}[1m])) or vector(0)) / sum(rate(istio_requests_total{reporter="destination",destination_workload_namespace=%[1]q,destination_canonical_service=%[2]q,destination_version="stable"}[1m])))`
	PromQLP99LatencyFormat     = `histogram_quantile(0.99, sum(rate(istio_request_duration_milliseconds_bucket{reporter="destination",destination_workload_namespace=%[1]q,destination_canonical_service=%[2]q,destination_version="canary"}[1m])) by (le))`
)

type AnalysisTemplateGenerator struct{}

func NewAnalysisTemplateGenerator() *AnalysisTemplateGenerator {
	return &AnalysisTemplateGenerator{}
}

func (g *AnalysisTemplateGenerator) GenerateAnalysisTemplate(config RolloutManifestConfig) (*AnalysisTemplateManifest, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}

	prometheusAddr := config.PrometheusAddress
	if prometheusAddr == "" {
		prometheusAddr = DefaultPrometheusAddress
	}

	errorRateQuery := fmt.Sprintf(PromQLErrorRateDeltaFormat, config.Namespace, config.Name)
	latencyQuery := fmt.Sprintf(PromQLP99LatencyFormat, config.Namespace, config.Name)

	return &AnalysisTemplateManifest{
		APIVersion: RolloutAPIVersion,
		Kind:       AnalysisTemplateKind,
		Metadata:   buildAnalysisTemplateMeta(config),
		Spec: AnalysisTemplateSpec{
			Metrics: []AnalysisMetricSpec{
				buildPrometheusMetric(MetricCanaryErrorRateDelta, DefaultMaxErrorRateDeltaCondition, prometheusAddr, errorRateQuery),
				buildPrometheusMetric(MetricCanaryP99Latency, DefaultP99LatencyCondition, prometheusAddr, latencyQuery),
			},
		},
	}, nil
}

func buildAnalysisTemplateMeta(config RolloutManifestConfig) K8sObjectMeta {
	return K8sObjectMeta{
		Name:      fmt.Sprintf("%s-metrics-gate", config.Name),
		Namespace: config.Namespace,
		Labels: map[string]string{
			"app.kubernetes.io/name":       config.Name,
			"app.kubernetes.io/managed-by": "argo-rollouts",
		},
	}
}

func buildPrometheusMetric(name string, condition string, address string, query string) AnalysisMetricSpec {
	return AnalysisMetricSpec{
		Name:                  name,
		Interval:              DefaultAnalysisInterval,
		Count:                 DefaultAnalysisCount,
		FailureLimit:          DefaultFailureLimit,
		InconclusiveLimit:     DefaultInconclusiveLimit,
		ConsecutiveErrorLimit: DefaultConsecutiveErrorLimit,
		SuccessCondition:      condition,
		Provider: AnalysisMetricProvider{
			Prometheus: PrometheusProviderConfig{
				Address: address,
				Query:   query,
			},
		},
	}
}

func (g *AnalysisTemplateGenerator) GenerateAnalysisTemplateYAML(config RolloutManifestConfig) (string, error) {
	manifest, err := g.GenerateAnalysisTemplate(config)
	if err != nil {
		return "", err
	}
	bytes, err := yaml.Marshal(manifest)
	if err != nil {
		return "", errors.NewValidationError(err.Error())
	}
	return strings.TrimSpace(string(bytes)), nil
}
