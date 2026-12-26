package config

import "fmt"

type MeshConfig struct {
	ClusterIDs            []string `yaml:"cluster_ids"`
	ControlPlaneNamespace string   `yaml:"control_plane_namespace"`
	ControlPlaneSelector  string   `yaml:"control_plane_selector"`
	GatewaySelector       string   `yaml:"gateway_selector"`
	ProxyContainerName    string   `yaml:"proxy_container_name"`
	ClusterDomain         string   `yaml:"cluster_domain"`
	InjectionLabelKey     string   `yaml:"injection_label_key"`
	InjectionLabelValue   string   `yaml:"injection_label_value"`
	ProtectedNamespaces   []string `yaml:"protected_namespaces"`
	ApprovalEnvironments  []string `yaml:"approval_environments"`
	RequestTimeoutSeconds int      `yaml:"request_timeout_seconds"`
	MaxItems              int      `yaml:"max_items"`
	DefaultWindowSeconds  int      `yaml:"default_window_seconds"`
	MaxWindowSeconds      int      `yaml:"max_window_seconds"`
	MaxResponseBytes      int64    `yaml:"max_response_bytes"`
}

func (c MeshConfig) Validate() error {
	for name, value := range map[string]string{
		"control_plane_namespace": c.ControlPlaneNamespace, "control_plane_selector": c.ControlPlaneSelector,
		"gateway_selector": c.GatewaySelector, "proxy_container_name": c.ProxyContainerName, "cluster_domain": c.ClusterDomain,
		"injection_label_key": c.InjectionLabelKey, "injection_label_value": c.InjectionLabelValue,
	} {
		if value == "" {
			return fmt.Errorf("mesh.%s is required", name)
		}
	}
	return c.validateLimits()
}

func (c MeshConfig) validateLimits() error {
	if len(c.ClusterIDs) == 0 || c.RequestTimeoutSeconds <= 0 || c.MaxItems <= 0 || c.MaxResponseBytes <= 0 {
		return fmt.Errorf("mesh.cluster_ids, mesh.request_timeout_seconds, mesh.max_items and mesh.max_response_bytes are required")
	}
	if c.DefaultWindowSeconds <= 0 || c.MaxWindowSeconds < c.DefaultWindowSeconds {
		return fmt.Errorf("mesh.default_window_seconds and mesh.max_window_seconds are required")
	}
	return nil
}
