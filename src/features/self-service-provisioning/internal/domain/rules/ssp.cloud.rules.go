/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SSP CLOUD DISCOVERY DOMAIN RULES (SSP-10)

 1. Role:
    - Pure input validation for cloud resource filters, metrics windows, instance power actions,
    and cluster infrastructure registration.
 2. Invariants:
    - Every function <= 30 non-blank lines, <= 5 parameters, zero inline comments below header.
*/
package rules

import (
	"regexp"
	"strings"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	sharederrors "internal-developer-platform/src/shared/errors"
)

var (
	sspIDTokenRe   = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
	sspClusterName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,98}[a-z0-9])?$`)
	sspZoneRe      = regexp.MustCompile(`^[a-z]+-[a-z0-9]+-[a-z]$`)
)

func ValidateCloudID(id, field string) error {
	if !sspIDTokenRe.MatchString(strings.TrimSpace(id)) {
		return sharederrors.NewValidationError(field + " must match identifier syntax").At(field)
	}
	return nil
}

func ValidateCloudProviderFilter(p string) error {
	t := strings.TrimSpace(p)
	if t != "" && t != "AWS" && t != "GCP" {
		return sharederrors.NewValidationError("provider must be AWS or GCP").AtQuery("provider")
	}
	return nil
}

func ValidateMetricsWindow(w string) (string, error) {
	t := strings.TrimSpace(w)
	if t == "" {
		return "PT1H", nil
	}
	switch t {
	case "PT1H", "PT6H", "P1D", "P7D":
		return t, nil
	default:
		return "", sharederrors.NewValidationError("window must be PT1H, PT6H, P1D, or P7D").AtQuery("window")
	}
}

func ValidateAwsInstanceAction(instanceID string, req contracts.AwsInstanceActionRequest) error {
	if err := ValidateCloudID(instanceID, "instanceId"); err != nil {
		return err
	}
	if err := ValidateCloudID(req.ConnectionID, "connectionId"); err != nil {
		return err
	}
	if strings.TrimSpace(req.Region) == "" {
		return sharederrors.NewValidationError("region is required").At("region")
	}
	return nil
}

func ValidateGcpInstanceAction(instanceID string, req contracts.GcpInstanceActionRequest) error {
	if err := ValidateCloudID(instanceID, "instanceId"); err != nil {
		return err
	}
	if err := ValidateCloudID(req.ConnectionID, "connectionId"); err != nil {
		return err
	}
	if !sspZoneRe.MatchString(strings.TrimSpace(req.Zone)) {
		return sharederrors.NewValidationError("zone must be a valid GCP zone").At("zone")
	}
	return nil
}

func ValidateRegisterClusterFromInfra(req contracts.RegisterClusterFromInfrastructureRequest) error {
	if err := ValidateCloudID(req.InfrastructureProjectID, "infrastructureProjectId"); err != nil {
		return err
	}
	if req.Provider != "AWS" && req.Provider != "GCP" {
		return sharederrors.NewValidationError("provider must be AWS or GCP").At("provider")
	}
	if err := ValidateCloudID(req.ClusterResourceID, "clusterResourceId"); err != nil {
		return err
	}
	if !sspClusterName.MatchString(strings.TrimSpace(req.ClusterName)) {
		return sharederrors.NewValidationError("clusterName must be a valid DNS-style cluster name").At("clusterName")
	}
	switch req.ConnectionMode {
	case "DIRECT", "PRIVATE_PROXY", "AGENT":
		return nil
	default:
		return sharederrors.NewValidationError("connectionMode must be DIRECT, PRIVATE_PROXY, or AGENT").At("connectionMode")
	}
}
