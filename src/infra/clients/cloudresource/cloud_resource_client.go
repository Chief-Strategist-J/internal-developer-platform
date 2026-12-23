package cloudresource

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/shared/errors"
)

const (
	defaultCloudResourceNamespace = "default"
	cloudResourceManagedBy        = "idp-cloudresource"
	labelCloudResourceID          = "platform.gov/resource-id"
	labelCloudResourceType        = "platform.gov/resource-type"
	labelCloudResourceStatus      = "platform.gov/resource-status"
	labelDeletionProtection       = "platform.gov/deletion-protection"
	dataKeyManifestYAML           = "manifest.yaml"
	dataKeyLedgerRecord           = "record.json"
)

type CloudResourceClient struct {
	k8s       kubernetes.Interface
	namespace string
	executor  *resilience.ResilienceExecutor
}

type provisionParams struct {
	resourceID         string
	resourceType       ResourceType
	manifest           string
	deletionProtection bool
	metadata           ResourceMetadata
}

func NewCloudResourceClient(resConfig resilience.ResilienceConfig, k8s kubernetes.Interface) *CloudResourceClient {
	return &CloudResourceClient{
		k8s:       k8s,
		namespace: defaultCloudResourceNamespace,
		executor:  resilience.NewResilienceExecutor(resConfig),
	}
}

func (c *CloudResourceClient) requireClient() error {
	if c == nil || c.k8s == nil {
		return errors.NewDownstreamUnavailableError("kubernetes client is not configured for cloudresource")
	}
	return nil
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
	if err := c.requireClient(); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	var result *ManifestResult
	execErr := c.executor.Execute(ctx, true, func(opCtx context.Context) error {
		if err := c.upsertConfigMap(opCtx, params, now); err != nil {
			return err
		}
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

func (c *CloudResourceClient) upsertConfigMap(ctx context.Context, params provisionParams, now time.Time) error {
	record := ResourceLedgerRecord{
		ResourceID:         params.resourceID,
		ResourceType:       params.resourceType,
		WorkloadID:         params.metadata.WorkloadID,
		Status:             ResourceStatusActive,
		DeletionProtection: params.deletionProtection,
		Metadata:           params.metadata,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	cm, err := buildLedgerConfigMap(c.namespace, params.manifest, record)
	if err != nil {
		return err
	}
	cms := c.k8s.CoreV1().ConfigMaps(c.namespace)
	if _, getErr := cms.Get(ctx, params.resourceID, metav1.GetOptions{}); getErr != nil {
		if apierrors.IsNotFound(getErr) {
			_, createErr := cms.Create(ctx, cm, metav1.CreateOptions{})
			return createErr
		}
		return getErr
	}
	_, updateErr := cms.Update(ctx, cm, metav1.UpdateOptions{})
	return updateErr
}

func buildLedgerConfigMap(namespace, manifest string, record ResourceLedgerRecord) (*corev1.ConfigMap, error) {
	raw, err := json.Marshal(record)
	if err != nil {
		return nil, err
	}
	return &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      record.ResourceID,
			Namespace: namespace,
			Labels: map[string]string{
				LabelManagedBy:           cloudResourceManagedBy,
				labelCloudResourceID:     record.ResourceID,
				LabelWorkloadID:          record.WorkloadID,
				labelCloudResourceType:   string(record.ResourceType),
				labelCloudResourceStatus: string(record.Status),
				labelDeletionProtection:  strconv.FormatBool(record.DeletionProtection),
			},
		},
		Data: map[string]string{
			dataKeyManifestYAML: manifest,
			dataKeyLedgerRecord: string(raw),
		},
	}, nil
}

func (c *CloudResourceClient) TeardownResource(ctx context.Context, resourceID string, force bool) error {
	if err := c.requireClient(); err != nil {
		return err
	}
	return c.executor.Execute(ctx, true, func(opCtx context.Context) error {
		cms := c.k8s.CoreV1().ConfigMaps(c.namespace)
		cm, err := cms.Get(opCtx, resourceID, metav1.GetOptions{})
		if err != nil {
			if apierrors.IsNotFound(err) {
				return errors.NewNotFoundError(fmt.Sprintf(ErrMsgResourceNotFound, resourceID))
			}
			return err
		}
		record, err := decodeLedgerRecord(cm)
		if err != nil {
			return err
		}
		if record.DeletionProtection && !force {
			return errors.NewConflictError(fmt.Sprintf(ErrMsgDeletionProtectionBlocked, resourceID))
		}
		record.Status = ResourceStatusTornDown
		record.UpdatedAt = time.Now().UTC()
		updated, err := buildLedgerConfigMap(c.namespace, cm.Data[dataKeyManifestYAML], record)
		if err != nil {
			return err
		}
		_, err = cms.Update(opCtx, updated, metav1.UpdateOptions{})
		return err
	})
}

func (c *CloudResourceClient) ReconcileLedger(ctx context.Context, activeWorkloadIDs []string) (*LedgerReconciliationReport, error) {
	if err := c.requireClient(); err != nil {
		return nil, err
	}
	activeMap := buildActiveWorkloadMap(activeWorkloadIDs)
	var report LedgerReconciliationReport
	execErr := c.executor.Execute(ctx, false, func(opCtx context.Context) error {
		var err error
		report, err = c.reconcileK8sLedger(opCtx, activeMap)
		return err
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

func (c *CloudResourceClient) reconcileK8sLedger(ctx context.Context, activeMap map[string]bool) (LedgerReconciliationReport, error) {
	cms := c.k8s.CoreV1().ConfigMaps(c.namespace)
	list, err := cms.List(ctx, metav1.ListOptions{LabelSelector: LabelManagedBy + "=" + cloudResourceManagedBy})
	if err != nil {
		return LedgerReconciliationReport{}, err
	}
	report := LedgerReconciliationReport{TotalManaged: len(list.Items)}
	for _, cm := range list.Items {
		record, decErr := decodeLedgerRecord(&cm)
		if decErr != nil || record.Status == ResourceStatusTornDown {
			continue
		}
		if !activeMap[record.WorkloadID] {
			record.Status = ResourceStatusOrphaned
			record.UpdatedAt = time.Now().UTC()
			updated, bErr := buildLedgerConfigMap(c.namespace, cm.Data[dataKeyManifestYAML], record)
			if bErr != nil {
				return LedgerReconciliationReport{}, bErr
			}
			if _, uErr := cms.Update(ctx, updated, metav1.UpdateOptions{}); uErr != nil {
				return LedgerReconciliationReport{}, uErr
			}
			report.OrphanedCount++
			report.OrphanedResourceIDs = append(report.OrphanedResourceIDs, record.ResourceID)
		} else {
			report.ActiveCount++
		}
	}
	return report, nil
}

func (c *CloudResourceClient) GetResource(ctx context.Context, resourceID string) (*ResourceLedgerRecord, error) {
	if err := c.requireClient(); err != nil {
		return nil, err
	}
	cm, err := c.k8s.CoreV1().ConfigMaps(c.namespace).Get(ctx, resourceID, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			return nil, errors.NewNotFoundError(fmt.Sprintf(ErrMsgResourceNotFound, resourceID))
		}
		return nil, err
	}
	record, err := decodeLedgerRecord(cm)
	if err != nil {
		return nil, err
	}
	return &record, nil
}

func (c *CloudResourceClient) ListResourcesByWorkload(ctx context.Context, workloadID string) ([]ResourceLedgerRecord, error) {
	if err := c.requireClient(); err != nil {
		return nil, err
	}
	list, err := c.k8s.CoreV1().ConfigMaps(c.namespace).List(ctx, metav1.ListOptions{
		LabelSelector: fmt.Sprintf("%s=%s,%s=%s", LabelManagedBy, cloudResourceManagedBy, LabelWorkloadID, workloadID),
	})
	if err != nil {
		return nil, err
	}
	records := make([]ResourceLedgerRecord, 0, len(list.Items))
	for _, cm := range list.Items {
		record, decErr := decodeLedgerRecord(&cm)
		if decErr == nil {
			records = append(records, record)
		}
	}
	return records, nil
}

func decodeLedgerRecord(cm *corev1.ConfigMap) (ResourceLedgerRecord, error) {
	raw, ok := cm.Data[dataKeyLedgerRecord]
	if !ok {
		return ResourceLedgerRecord{}, errors.NewNotFoundError(fmt.Sprintf(ErrMsgResourceNotFound, cm.Name))
	}
	var record ResourceLedgerRecord
	if err := json.Unmarshal([]byte(raw), &record); err != nil {
		return ResourceLedgerRecord{}, err
	}
	return record, nil
}
