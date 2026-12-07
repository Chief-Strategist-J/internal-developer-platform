package cloudresource

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/shared/errors"
)

type CloudResourceClient struct {
	mu       sync.RWMutex
	ledger   map[string]ResourceLedgerRecord
	executor *resilience.ResilienceExecutor
}

type provisionParams struct {
	resourceID         string
	resourceType       ResourceType
	manifest           string
	deletionProtection bool
	metadata           ResourceMetadata
}

func NewCloudResourceClient(resConfig resilience.ResilienceConfig) *CloudResourceClient {
	return &CloudResourceClient{
		ledger:   make(map[string]ResourceLedgerRecord),
		executor: resilience.NewResilienceExecutor(resConfig),
	}
}

func (c *CloudResourceClient) ProvisionWorkloadIdentity(ctx context.Context, spec WorkloadIdentityBindingSpec) (*ManifestResult, error) {
	manifest, err := GenerateWorkloadIdentityManifest(spec)
	if err != nil {
		return nil, err
	}

	return c.recordProvisionedResource(ctx, provisionParams{
		resourceID:   fmt.Sprintf("wi-%s-%s", spec.Namespace, spec.KSAName),
		resourceType: ResourceTypeWorkloadIdentity,
		manifest:     manifest,
		metadata:     spec.Metadata,
	})
}

func (c *CloudResourceClient) ProvisionDNSRecord(ctx context.Context, spec DNSRecordSpec) (*ManifestResult, error) {
	manifest, err := GenerateDNSRecordManifest(spec)
	if err != nil {
		return nil, err
	}

	sanitizedName := strings.ReplaceAll(strings.TrimSuffix(spec.RecordName, "."), ".", "-")
	return c.recordProvisionedResource(ctx, provisionParams{
		resourceID:   fmt.Sprintf("dns-%s-%s", spec.ZoneName, sanitizedName),
		resourceType: ResourceTypeDNSRecord,
		manifest:     manifest,
		metadata:     spec.Metadata,
	})
}

func (c *CloudResourceClient) ProvisionCloudSQLBinding(ctx context.Context, spec CloudSQLBindingSpec) (*ManifestResult, error) {
	manifest, err := GenerateCloudSQLBindingManifest(spec)
	if err != nil {
		return nil, err
	}

	return c.recordProvisionedResource(ctx, provisionParams{
		resourceID:         fmt.Sprintf("sql-%s-%s", spec.InstanceID, spec.DatabaseName),
		resourceType:       ResourceTypeCloudSQLBinding,
		manifest:           manifest,
		deletionProtection: spec.DeletionProtection,
		metadata:           spec.Metadata,
	})
}

func (c *CloudResourceClient) recordProvisionedResource(ctx context.Context, params provisionParams) (*ManifestResult, error) {
	now := time.Now().UTC()
	var result *ManifestResult
	execErr := c.executor.Execute(ctx, true, func(opCtx context.Context) error {
		c.storeLedgerRecord(params, now)
		result = &ManifestResult{
			ResourceID:   params.resourceID,
			ResourceType: params.resourceType,
			ManifestYAML: params.manifest,
			Metadata:     params.metadata,
			CreatedAt:    now,
		}
		return nil
	})
	if execErr != nil {
		return nil, execErr
	}
	return result, nil
}

func (c *CloudResourceClient) storeLedgerRecord(params provisionParams, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ledger[params.resourceID] = ResourceLedgerRecord{
		ResourceID:         params.resourceID,
		ResourceType:       params.resourceType,
		WorkloadID:         params.metadata.WorkloadID,
		Status:             ResourceStatusActive,
		DeletionProtection: params.deletionProtection,
		Metadata:           params.metadata,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
}

func (c *CloudResourceClient) TeardownResource(ctx context.Context, resourceID string, force bool) error {
	return c.executor.Execute(ctx, true, func(opCtx context.Context) error {
		c.mu.Lock()
		defer c.mu.Unlock()

		record, exists := c.ledger[resourceID]
		if !exists {
			return errors.NewNotFoundError(fmt.Sprintf(ErrMsgResourceNotFound, resourceID))
		}

		if record.DeletionProtection && !force {
			return errors.NewConflictError(fmt.Sprintf(ErrMsgDeletionProtectionBlocked, resourceID))
		}

		record.Status = ResourceStatusTornDown
		record.UpdatedAt = time.Now().UTC()
		c.ledger[resourceID] = record
		return nil
	})
}

func (c *CloudResourceClient) ReconcileLedger(ctx context.Context, activeWorkloadIDs []string) (*LedgerReconciliationReport, error) {
	activeMap := buildActiveWorkloadMap(activeWorkloadIDs)
	var report LedgerReconciliationReport
	execErr := c.executor.Execute(ctx, false, func(opCtx context.Context) error {
		report = c.reconcileLedgerLocked(activeMap)
		return nil
	})
	if execErr != nil {
		return nil, execErr
	}
	return &report, nil
}

func buildActiveWorkloadMap(activeWorkloadIDs []string) map[string]bool {
	activeMap := make(map[string]bool, len(activeWorkloadIDs))
	for _, id := range activeWorkloadIDs {
		activeMap[id] = true
	}
	return activeMap
}

func (c *CloudResourceClient) reconcileLedgerLocked(activeMap map[string]bool) LedgerReconciliationReport {
	c.mu.Lock()
	defer c.mu.Unlock()

	report := LedgerReconciliationReport{TotalManaged: len(c.ledger)}
	for id, record := range c.ledger {
		if record.Status == ResourceStatusTornDown {
			continue
		}
		if !activeMap[record.WorkloadID] {
			record.Status = ResourceStatusOrphaned
			record.UpdatedAt = time.Now().UTC()
			c.ledger[id] = record
			report.OrphanedCount++
			report.OrphanedResourceIDs = append(report.OrphanedResourceIDs, id)
		} else {
			report.ActiveCount++
		}
	}
	return report
}

func (c *CloudResourceClient) GetResource(ctx context.Context, resourceID string) (*ResourceLedgerRecord, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	record, exists := c.ledger[resourceID]
	if !exists {
		return nil, errors.NewNotFoundError(fmt.Sprintf(ErrMsgResourceNotFound, resourceID))
	}
	return &record, nil
}

func (c *CloudResourceClient) ListResourcesByWorkload(ctx context.Context, workloadID string) ([]ResourceLedgerRecord, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	records := make([]ResourceLedgerRecord, 0)
	for _, rec := range c.ledger {
		if rec.WorkloadID == workloadID {
			records = append(records, rec)
		}
	}
	return records, nil
}
