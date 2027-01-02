/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING GCP CONNECTION SERVICE (V.3 role 06)

 1. Role:
    - Registers and reads the tenant's GCP connection; the credential goes to secrets-management and only its reference is stored.
 2. Invariants:
    - The credential is stored before the connection row and is never returned or logged.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"net/url"
	"strings"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

const (
	spanSvcPutGCPConnection = "self_service.service.put_gcp_connection"
	spanSvcGetGCPConnection = "self_service.service.get_gcp_connection"

	spanSvcStoreGCPCredential = "self_service.gcp_credentials.store"
)

const gcpCredentialSecretName = "self-service-provisioning/gcp-connection"

func (s *SelfServiceProvisioningService) SetGCPConnectionPorts(connections ports.GCPConnectionPort, credentials ports.GCPCredentialPort) {
	s.gcpConnections = connections
	s.gcpCredentials = credentials
}

func (s *SelfServiceProvisioningService) SetGCPAllowedAPIBaseURLs(allowed []string) {
	s.gcpAllowedAPIBaseURLs = allowed
}

func gcpAPIBaseURLAllowed(allowed []string, requested string) bool {
	want := strings.TrimRight(requested, "/")
	for _, entry := range allowed {
		if origin := strings.TrimRight(strings.TrimSpace(entry), "/"); origin != "" && strings.EqualFold(origin, want) {
			return true
		}
	}
	return false
}

func (s *SelfServiceProvisioningService) validateGCPConnection(req *contracts.GCPConnectionRequest) error {
	req.ProjectID = strings.TrimSpace(req.ProjectID)
	req.APIBaseURL = strings.TrimSpace(req.APIBaseURL)
	if req.ProjectID == "" || req.Credential == "" || req.PollIntervalSeconds <= 0 || req.OperationTimeoutSeconds <= 0 {
		return errors.NewValidationError("projectId, credential, pollIntervalSeconds and operationTimeoutSeconds are required").At("projectId", "credential", "pollIntervalSeconds", "operationTimeoutSeconds")
	}
	u, err := url.Parse(req.APIBaseURL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return errors.NewValidationError("apiBaseUrl must be an http(s) URL").At("apiBaseUrl")
	}
	if !gcpAPIBaseURLAllowed(s.gcpAllowedAPIBaseURLs, req.APIBaseURL) {
		return errors.NewValidationError("apiBaseUrl is not an allowed GCP API origin").At("apiBaseUrl")
	}
	return nil
}

func (s *SelfServiceProvisioningService) PutGCPConnection(ctx context.Context, tenantID string, req contracts.GCPConnectionRequest, version int64) (*contracts.GCPConnection, error) {
	return instrument.SpanResult(ctx, spanSvcPutGCPConnection, func(ctx context.Context) (*contracts.GCPConnection, error) {
		return s.putGCPConnection(ctx, tenantID, req, version)
	})
}

func (s *SelfServiceProvisioningService) putGCPConnection(ctx context.Context, tenantID string, req contracts.GCPConnectionRequest, version int64) (*contracts.GCPConnection, error) {
	if s.gcpConnections == nil || s.gcpCredentials == nil {
		return nil, errors.NewDownstreamUnavailableError("gcp connection store is not configured")
	}
	if tenantID == "" {
		return nil, errors.NewUnauthorizedError("tenant scope is required")
	}
	if err := ruleSpan(ctx, "self_service.rules.gcp_connection", func() error { return s.validateGCPConnection(&req) }); err != nil {
		return nil, err
	}
	if err := s.requireGCPVersion(ctx, tenantID, version); err != nil {
		return nil, err
	}
	ref, err := instrument.ClientSpanResult(ctx, spanSvcStoreGCPCredential, func(ctx context.Context) (string, error) {
		value, storeErr := s.gcpCredentials.Store(ctx, tenantID, gcpCredentialSecretName, req.Credential)
		return value, instrument.FromExternal(storeErr)
	})
	if err != nil {
		return nil, contracts.WithCause(errors.NewDownstreamUnavailableError("gcp credential could not be stored"), err)
	}
	return s.gcpConnections.SaveConnection(ctx, contracts.GCPConnection{
		TenantID: tenantID, Version: version, ProjectID: req.ProjectID, APIBaseURL: req.APIBaseURL, CredentialRef: ref,
		PollIntervalSeconds: req.PollIntervalSeconds, OperationTimeoutSeconds: req.OperationTimeoutSeconds,
	})
}

func (s *SelfServiceProvisioningService) requireGCPVersion(ctx context.Context, tenantID string, version int64) error {
	current, err := s.gcpConnections.GetConnection(ctx, tenantID)
	switch {
	case errors.IsNotFoundError(err):
		return nil
	case err != nil:
		return err
	case version == 0:
		return errors.NewPreconditionRequiredError("If-Match header is required")
	case current.Version != version:
		return errors.NewPreconditionFailedError("If-Match does not match the current version")
	}
	return nil
}

func (s *SelfServiceProvisioningService) GetGCPConnection(ctx context.Context, tenantID string) (*contracts.GCPConnection, error) {
	return instrument.SpanResult(ctx, spanSvcGetGCPConnection, func(ctx context.Context) (*contracts.GCPConnection, error) {
		return s.getGCPConnection(ctx, tenantID)
	})
}

func (s *SelfServiceProvisioningService) getGCPConnection(ctx context.Context, tenantID string) (*contracts.GCPConnection, error) {
	if s.gcpConnections == nil {
		return nil, errors.NewDownstreamUnavailableError("gcp connection store is not configured")
	}
	return s.gcpConnections.GetConnection(ctx, tenantID)
}
