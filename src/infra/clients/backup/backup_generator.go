package backup

import (
	"fmt"
	"strings"

	"sigs.k8s.io/yaml"
)

type resourceMetadata struct {
	Name      string            `json:"name"`
	Namespace string            `json:"namespace"`
	Labels    map[string]string `json:"labels"`
}

type backupPlanResource struct {
	APIVersion string           `json:"apiVersion"`
	Kind       string           `json:"kind"`
	Metadata   resourceMetadata `json:"metadata"`
	Spec       backupPlanSpec   `json:"spec"`
}

type backupPlanSpec struct {
	Cluster         string          `json:"cluster"`
	RetentionPolicy retentionPolicy `json:"retentionPolicy"`
	Schedule        *scheduleSpec   `json:"schedule,omitempty"`
	BackupConfig    backupConfig    `json:"backupConfig"`
	BackupVault     string          `json:"backupVault,omitempty"`
}

type retentionPolicy struct {
	BackupDeleteLockDays int  `json:"backupDeleteLockDays"`
	BackupRetainDays     int  `json:"backupRetainDays"`
	Locked               bool `json:"locked"`
}

type scheduleSpec struct {
	CronSchedule string `json:"cronSchedule"`
	Paused       bool   `json:"paused"`
}

type backupConfig struct {
	IncludeSecrets     bool                    `json:"includeSecrets"`
	IncludeVolumeData  bool                    `json:"includeVolumeData"`
	AllNamespaces      bool                    `json:"allNamespaces,omitempty"`
	SelectedNamespaces *selectedNamespacesSpec `json:"selectedNamespaces,omitempty"`
	EncryptionKey      *encryptionKeySpec      `json:"encryptionKey,omitempty"`
}

type selectedNamespacesSpec struct {
	Namespaces []string `json:"namespaces"`
}

type encryptionKeySpec struct {
	GcpKmsEncryptionKey string `json:"gcpKmsEncryptionKey"`
}

type restorePlanResource struct {
	APIVersion string           `json:"apiVersion"`
	Kind       string           `json:"kind"`
	Metadata   resourceMetadata `json:"metadata"`
	Spec       restorePlanSpec  `json:"spec"`
}

type restorePlanSpec struct {
	BackupPlan    string            `json:"backupPlan"`
	Cluster       string            `json:"cluster"`
	RestoreConfig restoreConfigSpec `json:"restoreConfig"`
}

type restoreConfigSpec struct {
	VolumeDataRestorePolicy       string                  `json:"volumeDataRestorePolicy"`
	ClusterResourceConflictPolicy string                  `json:"clusterResourceConflictPolicy"`
	NamespacedResourceRestoreMode string                  `json:"namespacedResourceRestoreMode"`
	SelectedNamespaces            *selectedNamespacesSpec `json:"selectedNamespaces,omitempty"`
}

func GenerateBackupPlanYAML(cfg BackupPlanConfig) (string, error) {
	if err := ValidateBackupPlanConfig(cfg); err != nil {
		return "", err
	}

	resource := buildBackupPlanResource(cfg)
	bytes, err := yaml.Marshal(resource)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(bytes)), nil
}

func buildBackupPlanResource(cfg BackupPlanConfig) backupPlanResource {
	return backupPlanResource{
		APIVersion: BackupPlanAPIVersion,
		Kind:       BackupPlanKind,
		Metadata: resourceMetadata{
			Name:      fmt.Sprintf("%s-backup-plan", cfg.Name),
			Namespace: cfg.Namespace,
			Labels: map[string]string{
				LabelAppName:    cfg.Name,
				LabelManagedBy:  LabelManagedByValue,
				LabelBackupTier: "gold-standard",
			},
		},
		Spec: buildBackupPlanSpec(cfg),
	}
}

func buildBackupPlanSpec(cfg BackupPlanConfig) backupPlanSpec {
	cron := cfg.CronSchedule
	if cron == "" {
		cron = DefaultCronSchedule
	}
	targetNs := cfg.TargetNamespaces
	if len(targetNs) == 0 {
		targetNs = []string{cfg.Namespace}
	}

	spec := backupPlanSpec{
		Cluster: cfg.Cluster,
		RetentionPolicy: retentionPolicy{
			BackupDeleteLockDays: cfg.RetentionDays,
			BackupRetainDays:     cfg.RetentionDays,
			Locked:               cfg.LockedRetention,
		},
		Schedule: &scheduleSpec{CronSchedule: cron, Paused: false},
		BackupConfig: backupConfig{
			IncludeSecrets:     cfg.IncludeSecrets,
			IncludeVolumeData:  cfg.IncludeVolumeData,
			SelectedNamespaces: &selectedNamespacesSpec{Namespaces: targetNs},
		},
	}
	if cfg.EncryptionKeyKMS != "" {
		spec.BackupConfig.EncryptionKey = &encryptionKeySpec{GcpKmsEncryptionKey: cfg.EncryptionKeyKMS}
	}
	return spec
}

func GenerateRestorePlanYAML(cfg RestorePlanConfig) (string, error) {
	if err := validateRestorePlanConfig(cfg); err != nil {
		return "", err
	}

	resource := buildRestorePlanResource(cfg)
	bytes, err := yaml.Marshal(resource)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(bytes)), nil
}

func validateRestorePlanConfig(cfg RestorePlanConfig) error {
	if strings.TrimSpace(cfg.Name) == "" {
		return fmt.Errorf(ErrEmptyNameMsg)
	}
	if strings.TrimSpace(cfg.Namespace) == "" {
		return fmt.Errorf(ErrEmptyNamespaceMsg)
	}
	if strings.TrimSpace(cfg.TargetCluster) == "" {
		return fmt.Errorf(ErrEmptyClusterMsg)
	}
	return nil
}

func buildRestorePlanResource(cfg RestorePlanConfig) restorePlanResource {
	return restorePlanResource{
		APIVersion: RestorePlanAPIVersion,
		Kind:       RestorePlanKind,
		Metadata: resourceMetadata{
			Name:      fmt.Sprintf("%s-restore-plan", cfg.Name),
			Namespace: cfg.Namespace,
			Labels: map[string]string{
				LabelAppName:   cfg.Name,
				LabelManagedBy: LabelManagedByValue,
			},
		},
		Spec: buildRestorePlanSpec(cfg),
	}
}

func buildRestorePlanSpec(cfg RestorePlanConfig) restorePlanSpec {
	conflictPolicy := cfg.ConflictPolicy
	if conflictPolicy == "" {
		conflictPolicy = ConflictPolicyRollbackSaveBackup
	}
	selectedNs := cfg.SelectedNamespaces
	if len(selectedNs) == 0 {
		selectedNs = []string{cfg.Namespace}
	}

	return restorePlanSpec{
		BackupPlan: cfg.SourceBackupPlan,
		Cluster:    cfg.TargetCluster,
		RestoreConfig: restoreConfigSpec{
			VolumeDataRestorePolicy:       "RESTORE_VOLUME_DATA_FROM_BACKUP",
			ClusterResourceConflictPolicy: conflictPolicy,
			NamespacedResourceRestoreMode: "FAIL_ON_CONFLICT",
			SelectedNamespaces:            &selectedNamespacesSpec{Namespaces: selectedNs},
		},
	}
}
