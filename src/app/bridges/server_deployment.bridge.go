/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER DEPLOYMENT BRIDGES (V.3 role 14, X-05)

 1. Role:
    - Private key custody over secrets-management, commit archive download over source-control-integration,
    deploy run lookup over deployment-orchestrator and DNS records over service-catalog.
 2. Invariants:
    - Fail-closed when a provider is unavailable; key bytes are zeroized by the caller and never logged.
*/
package bridges

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	secretsmanagement "internal-developer-platform/src/features/secrets-management"
	serverdeployment "internal-developer-platform/src/features/server-deployment"
	servicecatalog "internal-developer-platform/src/features/service-catalog"
	sourcecontrolintegration "internal-developer-platform/src/features/source-control-integration"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	serverDeploymentSecretsBridgeID = "server-deployment-secrets-bridge"
	serverDeploymentActor           = "server-deployment"
	serverDeploymentSubjectKind     = "k8s_service_account"
	serverDeploymentSubjectRef      = "idp-system/server-deployment"
	serverDeploymentRunsBridgeID    = "server-deployment-deploy-run-lookup"
)

type ServerDeploymentKeys struct {
	Secrets    secretsmanagement.Secrets
	HopTimeout time.Duration
	disabled   atomic.Bool
}

func (b *ServerDeploymentKeys) call(ctx context.Context, operation, tenantID string, fn func(context.Context) ([]byte, error)) ([]byte, error) {
	spec := bridgeCallSpec{
		spanName: "bridge.server_deployment_secrets." + operation, integrationID: serverDeploymentSecretsBridgeID, operation: operation,
		hopTimeout: b.HopTimeout, disabled: &b.disabled, providerNil: b.Secrets == nil, providerName: "secrets management",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID)},
	}
	return runBridgeCall(ctx, spec, nil, fn)
}

func serverDeploymentRef(tenantID, path string) secretsmanagement.SecretRef {
	return secretsmanagement.SecretRef{TenantID: tenantID, Path: path, Actor: serverDeploymentActor}
}

func (b *ServerDeploymentKeys) Store(ctx context.Context, tenantID, path string, key []byte) error {
	_, err := b.call(ctx, "store_key", tenantID, func(ctx context.Context) ([]byte, error) {
		value := secretsmanagement.NewSecretValue(key)
		defer value.Zeroize()
		_, err := b.Secrets.CreateSecret(ctx, secretsmanagement.WriteCommand{SecretRef: serverDeploymentRef(tenantID, path), Value: value})
		return nil, err
	})
	return err
}

func (b *ServerDeploymentKeys) Read(ctx context.Context, tenantID, path string) ([]byte, error) {
	return b.call(ctx, "read_key", tenantID, func(ctx context.Context) ([]byte, error) {
		cmd := secretsmanagement.AccessCommand{
			SecretRef: serverDeploymentRef(tenantID, path),
			Subject:   secretsmanagement.Subject{Kind: serverDeploymentSubjectKind, Ref: serverDeploymentSubjectRef},
		}
		if err := b.Secrets.BindSubject(ctx, cmd); err != nil && !isSecretConflict(err) {
			return nil, err
		}
		value, err := b.Secrets.ReadSecret(ctx, cmd)
		if err != nil {
			return nil, err
		}
		defer value.Zeroize()
		return append([]byte(nil), value.Reveal()...), nil
	})
}

func (b *ServerDeploymentKeys) Delete(ctx context.Context, tenantID, path string) error {
	_, err := b.call(ctx, "revoke_key", tenantID, func(ctx context.Context) ([]byte, error) {
		return nil, b.Secrets.RevokeSecret(ctx, serverDeploymentRef(tenantID, path))
	})
	return err
}

type ServerDeploymentSource struct{ Source SourceBuildProvider }

func (b *ServerDeploymentSource) Archive(ctx context.Context, tenantID, repositoryID, commitSHA string, maxBytes int) ([]byte, error) {
	source := b.Source()
	if source == nil {
		return nil, errSourceUnavailable
	}
	return source.DownloadSourceArchive(ctx, sourcecontrolintegration.BuildArchiveQuery{TenantID: tenantID, RepositoryID: repositoryID, CommitSHA: commitSHA, MaxBytes: maxBytes})
}

type ServerDeploymentRuns struct {
	Provider DeployRunProviderFunc
	disabled atomic.Bool
}

func (b *ServerDeploymentRuns) Run(ctx context.Context, tenantID, runID string) (serverdeployment.BuildRun, error) {
	found, err := getRun(ctx, b.Provider, func(nilProvider bool) bridgeCallSpec {
		return deployRunSpec(serverDeploymentRunsBridgeID, "server_deployment_get_run", &b.disabled, nilProvider, attribute.String("tenant.id", tenantID))
	}, tenantID, runID)
	if err != nil {
		return serverdeployment.BuildRun{}, err
	}
	if !found.found {
		return serverdeployment.BuildRun{}, sharedErrors.NewNotFoundError("deployment run not found")
	}
	return serverdeployment.BuildRun{RunID: found.run.RunID, ImageRepository: found.run.ImageRepository, CommitSHA: found.run.CommitSHA, Status: found.run.Status}, nil
}

type ServerDeploymentDNS struct {
	Catalog func() *servicecatalog.ServiceCatalogModule
}

func (b *ServerDeploymentDNS) catalog() (*servicecatalog.ServiceCatalogModule, error) {
	if m := b.Catalog(); m != nil {
		return m, nil
	}
	return nil, sharedErrors.NewDownstreamUnavailableError("DNS provider settings are unavailable")
}

func dnsZone(tenantID string, r serverdeployment.DNSRecord) servicecatalog.HostZone {
	return servicecatalog.HostZone{TenantID: tenantID, Provider: r.Provider, ZoneRef: r.Zone, CloudConnectionID: r.ConnectionID}
}

func (b *ServerDeploymentDNS) List(ctx context.Context, tenantID string, r serverdeployment.DNSRecord, name string) ([]serverdeployment.DNSEntry, error) {
	m, err := b.catalog()
	if err != nil {
		return nil, err
	}
	records, err := m.HostRecords(ctx, dnsZone(tenantID, r), name)
	out := make([]serverdeployment.DNSEntry, 0, len(records))
	for _, rec := range records {
		out = append(out, serverdeployment.DNSEntry{Type: rec.Type, TTL: rec.TTL, Values: rec.Values})
	}
	return out, err
}

func (b *ServerDeploymentDNS) Upsert(ctx context.Context, tenantID string, r serverdeployment.DNSRecord, name string, ttl int) error {
	m, err := b.catalog()
	if err != nil {
		return err
	}
	return m.UpsertHostRecord(ctx, dnsZone(tenantID, r), servicecatalog.HostRecord{Name: name, Type: r.Type, TTL: ttl, Values: []string{r.Value}})
}

func (b *ServerDeploymentDNS) Delete(ctx context.Context, tenantID string, r serverdeployment.DNSRecord, name string, ttl int) error {
	m, err := b.catalog()
	if err != nil {
		return err
	}
	return m.DeleteHostRecord(ctx, dnsZone(tenantID, r), servicecatalog.HostRecord{Name: name, Type: r.Type, TTL: ttl, Values: []string{r.Value}})
}
