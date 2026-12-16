/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLOTH & PYRRA CRD EXPORTER ADAPTER (PHASE 0, TIER 1)

 1. Role:
    - Renders declarative Sloth (sloth.slok.dev/v1 PrometheusServiceLevel) and Pyrra
      (pyrra.dev/v1alpha1 ServiceLevelObjective) YAML manifests using sigs.k8s.io/yaml.
 2. Invariants:
    - Zero cluster credential reads; zero hand-rolled YAML string concatenation.
    - Zero comments below package declaration; <= 30 non-blank lines and <= 5 params per function.
*/
package adapters

import (
	"context"
	"fmt"

	"sigs.k8s.io/yaml"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/features/slo-management/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
)

type slothMetadata struct {
	Name      string            `json:"name"`
	Namespace string            `json:"namespace"`
	Labels    map[string]string `json:"labels"`
}

type slothSLI struct {
	Events slothEvents `json:"events"`
}

type slothEvents struct {
	ErrorQuery string `json:"errorQuery"`
	TotalQuery string `json:"totalQuery"`
}

type slothSLOEntry struct {
	Name        string   `json:"name"`
	Objective   float64  `json:"objective"`
	Description string   `json:"description"`
	SLI         slothSLI `json:"sli"`
}

type slothSpec struct {
	Service string            `json:"service"`
	Labels  map[string]string `json:"labels"`
	SLOs    []slothSLOEntry   `json:"slos"`
}

type slothManifest struct {
	APIVersion string        `json:"apiVersion"`
	Kind       string        `json:"kind"`
	Metadata   slothMetadata `json:"metadata"`
	Spec       slothSpec     `json:"spec"`
}

type pyrraRatio struct {
	Errors pyrraMetric `json:"errors"`
	Total  pyrraMetric `json:"total"`
}

type pyrraMetric struct {
	Metric string `json:"metric"`
}

type pyrraIndicator struct {
	Ratio pyrraRatio `json:"ratio"`
}

type pyrraSpec struct {
	Target      string         `json:"target"`
	Window      string         `json:"window"`
	Description string         `json:"description"`
	Indicator   pyrraIndicator `json:"indicator"`
}

type pyrraManifest struct {
	APIVersion string        `json:"apiVersion"`
	Kind       string        `json:"kind"`
	Metadata   slothMetadata `json:"metadata"`
	Spec       pyrraSpec     `json:"spec"`
}

type KubernetesSlothPyrraCRDAdapter struct{}

var _ ports.SLOCRDExporterPort = (*KubernetesSlothPyrraCRDAdapter)(nil)

func NewKubernetesSlothPyrraCRDAdapter() *KubernetesSlothPyrraCRDAdapter {
	return &KubernetesSlothPyrraCRDAdapter{}
}

func (a *KubernetesSlothPyrraCRDAdapter) ExportCRD(ctx context.Context, slo contracts.SLODefinition, _ contracts.SLOPolicyConfig) (ports.CRDExportResult, error) {
	return instrument.SpanResult(ctx, "crd.slo_management.export", func(_ context.Context) (ports.CRDExportResult, error) {
		var raw []byte
		var err error
		if slo.CRDFamily == contracts.CRDFamilyPyrra {
			raw, err = yaml.Marshal(buildPyrraManifest(slo))
		} else {
			raw, err = yaml.Marshal(buildSlothManifest(slo))
		}
		if err != nil {
			return ports.CRDExportResult{}, instrument.FromExternal(err)
		}
		return ports.CRDExportResult{CRDFamily: slo.CRDFamily, Manifest: string(raw)}, nil
	})
}

func buildSlothManifest(slo contracts.SLODefinition) slothManifest {
	obj := float64(slo.TargetPpm) / 10000.0
	labels := map[string]string{"app.kubernetes.io/part-of": slo.ServiceName, "slo.idp/owner-group": slo.OwnerGroup}
	errExpr := fmt.Sprintf("((%s) - (%s))", slo.TotalEventsQuery, slo.GoodEventsQuery)
	return slothManifest{
		APIVersion: "sloth.slok.dev/v1",
		Kind:       "PrometheusServiceLevel",
		Metadata:   slothMetadata{Name: slo.ServiceName + "-" + slo.Name, Namespace: slo.Namespace, Labels: labels},
		Spec: slothSpec{
			Service: slo.ServiceName,
			Labels:  labels,
			SLOs: []slothSLOEntry{{
				Name:        slo.Name,
				Objective:   obj,
				Description: fmt.Sprintf("Managed %s SLO (%d days)", slo.SLIKind, slo.WindowDays),
				SLI:         slothSLI{Events: slothEvents{ErrorQuery: errExpr, TotalQuery: slo.TotalEventsQuery}},
			}},
		},
	}
}

func buildPyrraManifest(slo contracts.SLODefinition) pyrraManifest {
	targetStr := fmt.Sprintf("%.4f", float64(slo.TargetPpm)/10000.0)
	labels := map[string]string{"app.kubernetes.io/part-of": slo.ServiceName, "slo.idp/owner-group": slo.OwnerGroup}
	errExpr := fmt.Sprintf("((%s) - (%s))", slo.TotalEventsQuery, slo.GoodEventsQuery)
	return pyrraManifest{
		APIVersion: "pyrra.dev/v1alpha1",
		Kind:       "ServiceLevelObjective",
		Metadata:   slothMetadata{Name: slo.ServiceName + "-" + slo.Name, Namespace: slo.Namespace, Labels: labels},
		Spec: pyrraSpec{
			Target:      targetStr,
			Window:      fmt.Sprintf("%dd", slo.WindowDays),
			Description: fmt.Sprintf("Managed %s SLO (%s)", slo.SLIKind, slo.Name),
			Indicator: pyrraIndicator{Ratio: pyrraRatio{
				Errors: pyrraMetric{Metric: errExpr},
				Total:  pyrraMetric{Metric: slo.TotalEventsQuery},
			}},
		},
	}
}
