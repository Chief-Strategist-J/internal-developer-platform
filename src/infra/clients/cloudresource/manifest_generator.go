package cloudresource

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"

	"internal-developer-platform/src/shared/errors"
)

type KCCMetadata struct {
	Name        string            `yaml:"name"`
	Namespace   string            `yaml:"namespace,omitempty"`
	Labels      map[string]string `yaml:"labels"`
	Annotations map[string]string `yaml:"annotations,omitempty"`
}

type iamPolicyMemberManifest struct {
	APIVersion string              `yaml:"apiVersion"`
	Kind       string              `yaml:"kind"`
	Metadata   KCCMetadata         `yaml:"metadata"`
	Spec       iamPolicyMemberSpec `yaml:"spec"`
}

type iamPolicyMemberSpec struct {
	Member      string          `yaml:"member"`
	Role        string          `yaml:"role"`
	ResourceRef *iamResourceRef `yaml:"resourceRef,omitempty"`
}

type iamResourceRef struct {
	APIVersion string `yaml:"apiVersion"`
	Kind       string `yaml:"kind"`
	External   string `yaml:"external"`
}

type dnsRecordSetManifest struct {
	APIVersion string           `yaml:"apiVersion"`
	Kind       string           `yaml:"kind"`
	Metadata   KCCMetadata      `yaml:"metadata"`
	Spec       dnsRecordSetSpec `yaml:"spec"`
}

type dnsRecordSetSpec struct {
	Name           string     `yaml:"name"`
	Type           string     `yaml:"type"`
	TTL            int        `yaml:"ttl"`
	RRDatas        []string   `yaml:"rrdatas"`
	ManagedZoneRef kccNameRef `yaml:"managedZoneRef"`
}

type sqlDatabaseManifest struct {
	APIVersion string          `yaml:"apiVersion"`
	Kind       string          `yaml:"kind"`
	Metadata   KCCMetadata     `yaml:"metadata"`
	Spec       sqlDatabaseSpec `yaml:"spec"`
}

type sqlDatabaseSpec struct {
	Name        string     `yaml:"name"`
	InstanceRef kccNameRef `yaml:"instanceRef"`
}

type sqlUserManifest struct {
	APIVersion string      `yaml:"apiVersion"`
	Kind       string      `yaml:"kind"`
	Metadata   KCCMetadata `yaml:"metadata"`
	Spec       sqlUserSpec `yaml:"spec"`
}

type sqlUserSpec struct {
	Name        string     `yaml:"name"`
	Type        string     `yaml:"type,omitempty"`
	InstanceRef kccNameRef `yaml:"instanceRef"`
}

type kccNameRef struct {
	Name string `yaml:"name"`
}

func ValidateMetadata(meta ResourceMetadata) error {
	if strings.TrimSpace(meta.RequestID) == "" {
		return errors.NewValidationError(ErrMsgRequestIDMandatory)
	}
	if strings.TrimSpace(meta.Owner) == "" {
		return errors.NewValidationError(ErrMsgOwnerMandatory)
	}
	if strings.TrimSpace(meta.CostCenter) == "" {
		return errors.NewValidationError(ErrMsgCostCenterMandatory)
	}
	if strings.TrimSpace(meta.WorkloadID) == "" {
		return errors.NewValidationError(ErrMsgWorkloadIDMandatory)
	}
	if strings.TrimSpace(meta.Environment) == "" {
		return errors.NewValidationError(ErrMsgEnvironmentMandatory)
	}
	return nil
}

func ValidateIAMRole(role string) error {
	if ProhibitedIAMRoles[role] {
		return errors.NewForbiddenError(fmt.Sprintf(ErrMsgProhibitedRoleFmt, role))
	}
	if !PermittedIAMRoles[role] {
		return errors.NewForbiddenError(fmt.Sprintf(ErrMsgUnauthorizedRoleFmt, role))
	}
	return nil
}

func buildLabels(meta ResourceMetadata) map[string]string {
	return map[string]string{
		LabelRequestID:   meta.RequestID,
		LabelOwner:       meta.Owner,
		LabelCostCenter:  meta.CostCenter,
		LabelWorkloadID:  meta.WorkloadID,
		LabelEnvironment: meta.Environment,
		LabelManagedBy:   ManagedByPlatformValue,
	}
}

func GenerateWorkloadIdentityManifest(spec WorkloadIdentityBindingSpec) (string, error) {
	if err := validateWorkloadIdentitySpec(spec); err != nil {
		return "", err
	}
	manifests := buildWorkloadIdentityManifests(spec)
	return marshalIAMManifests(manifests)
}

func validateWorkloadIdentitySpec(spec WorkloadIdentityBindingSpec) error {
	if err := ValidateMetadata(spec.Metadata); err != nil {
		return err
	}
	if spec.GSAEmail == "" || spec.KSAName == "" || spec.Namespace == "" || spec.ProjectID == "" {
		return errors.NewValidationError(ErrMsgWorkloadIdentityRequired)
	}
	for _, role := range spec.RoleBindings {
		if err := ValidateIAMRole(role); err != nil {
			return err
		}
	}
	return nil
}

func buildWorkloadIdentityManifests(spec WorkloadIdentityBindingSpec) []iamPolicyMemberManifest {
	labels := buildLabels(spec.Metadata)
	manifests := make([]iamPolicyMemberManifest, 0, 1+len(spec.RoleBindings))
	manifests = append(manifests, buildPrimaryWIBinding(spec, labels))
	for _, role := range spec.RoleBindings {
		manifests = append(manifests, buildRoleBindingManifest(spec, labels, role))
	}
	return manifests
}

func buildPrimaryWIBinding(spec WorkloadIdentityBindingSpec, labels map[string]string) iamPolicyMemberManifest {
	return iamPolicyMemberManifest{
		APIVersion: ConfigConnectorAPIVersionIAM,
		Kind:       KindIAMPolicyMember,
		Metadata: KCCMetadata{
			Name:      fmt.Sprintf(PrefixWIBinding, spec.KSAName),
			Namespace: spec.Namespace,
			Labels:    labels,
		},
		Spec: iamPolicyMemberSpec{
			Member: fmt.Sprintf(WorkloadIdentityMember, spec.ProjectID, spec.Namespace, spec.KSAName),
			Role:   WorkloadIdentityUserRole,
			ResourceRef: &iamResourceRef{
				APIVersion: ConfigConnectorAPIVersionIAM,
				Kind:       KindIAMServiceAccount,
				External:   spec.GSAEmail,
			},
		},
	}
}

func buildRoleBindingManifest(spec WorkloadIdentityBindingSpec, labels map[string]string, role string) iamPolicyMemberManifest {
	roleSlug := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(role, "roles/", ""), ".", Hyphen))
	return iamPolicyMemberManifest{
		APIVersion: ConfigConnectorAPIVersionIAM,
		Kind:       KindIAMPolicyMember,
		Metadata: KCCMetadata{
			Name:      fmt.Sprintf("%s-%s", spec.KSAName, roleSlug),
			Namespace: spec.Namespace,
			Labels:    labels,
		},
		Spec: iamPolicyMemberSpec{
			Member: fmt.Sprintf(MemberGSAPrefix, spec.GSAEmail),
			Role:   role,
		},
	}
}

func marshalIAMManifests(manifests []iamPolicyMemberManifest) (string, error) {
	var sb strings.Builder
	for i, m := range manifests {
		data, err := yaml.Marshal(m)
		if err != nil {
			return "", fmt.Errorf(ErrMsgMarshalKCCFmt, err)
		}
		if i > 0 {
			sb.WriteString(YAMLDocSeparator)
		}
		sb.Write(data)
	}
	return sb.String(), nil
}

func GenerateDNSRecordManifest(spec DNSRecordSpec) (string, error) {
	rrdatas, err := validateAndResolveDNS(spec)
	if err != nil {
		return "", err
	}

	manifest := buildDNSRecordManifest(spec, rrdatas)
	data, err := yaml.Marshal(manifest)
	if err != nil {
		return "", fmt.Errorf(ErrMsgMarshalDNSFmt, err)
	}
	return string(data), nil
}

func validateAndResolveDNS(spec DNSRecordSpec) ([]string, error) {
	if err := ValidateMetadata(spec.Metadata); err != nil {
		return nil, err
	}
	if spec.ZoneName == "" || spec.RecordName == "" || spec.RecordType == "" {
		return nil, errors.NewValidationError(ErrMsgDNSRequired)
	}
	if spec.TTL <= 0 {
		return nil, errors.NewValidationError(ErrMsgDNSTTLInvalid)
	}
	if spec.RecordType == DNSTypeCNAME {
		if spec.TargetHost == "" {
			return nil, errors.NewValidationError(ErrMsgCNAMETargetRequired)
		}
		return []string{spec.TargetHost}, nil
	}
	if len(spec.TargetIPs) == 0 {
		return nil, errors.NewValidationError(fmt.Sprintf(ErrMsgTargetIPsRequired, spec.RecordType))
	}
	return spec.TargetIPs, nil
}

func buildDNSRecordManifest(spec DNSRecordSpec, rrdatas []string) dnsRecordSetManifest {
	dnsName := spec.RecordName
	if !strings.HasSuffix(dnsName, DotSuffix) {
		dnsName += DotSuffix
	}
	sanitizedName := strings.ReplaceAll(strings.TrimSuffix(spec.RecordName, DotSuffix), DotSuffix, Hyphen)

	return dnsRecordSetManifest{
		APIVersion: ConfigConnectorAPIVersionDNS,
		Kind:       KindDNSRecordSet,
		Metadata: KCCMetadata{
			Name:   fmt.Sprintf(PrefixDNSName, sanitizedName),
			Labels: buildLabels(spec.Metadata),
		},
		Spec: dnsRecordSetSpec{
			Name:           dnsName,
			Type:           spec.RecordType,
			TTL:            spec.TTL,
			RRDatas:        rrdatas,
			ManagedZoneRef: kccNameRef{Name: spec.ZoneName},
		},
	}
}

func GenerateCloudSQLBindingManifest(spec CloudSQLBindingSpec) (string, error) {
	if err := ValidateMetadata(spec.Metadata); err != nil {
		return "", err
	}
	if spec.InstanceID == "" || spec.DatabaseName == "" || spec.AppUser == "" {
		return "", errors.NewValidationError(ErrMsgSQLRequired)
	}

	labels := buildLabels(spec.Metadata)
	dbManifest := buildSQLDatabaseManifest(spec, labels)
	userManifest := buildSQLUserManifest(spec, labels)
	return marshalSQLManifests(dbManifest, userManifest)
}

func buildSQLDatabaseManifest(spec CloudSQLBindingSpec, labels map[string]string) sqlDatabaseManifest {
	return sqlDatabaseManifest{
		APIVersion: ConfigConnectorAPIVersionSQL,
		Kind:       KindSQLDatabase,
		Metadata: KCCMetadata{
			Name:   fmt.Sprintf(PrefixSQLDB, spec.InstanceID, spec.DatabaseName),
			Labels: labels,
		},
		Spec: sqlDatabaseSpec{
			Name:        spec.DatabaseName,
			InstanceRef: kccNameRef{Name: spec.InstanceID},
		},
	}
}

func buildSQLUserManifest(spec CloudSQLBindingSpec, labels map[string]string) sqlUserManifest {
	userSpec := sqlUserSpec{
		Name:        spec.AppUser,
		InstanceRef: kccNameRef{Name: spec.InstanceID},
	}
	if spec.IAMAuthEnabled {
		userSpec.Type = SQLUserTypeCloudIAM
		if spec.GSAEmail != "" {
			userSpec.Name = strings.TrimSuffix(spec.GSAEmail, GSAEmailSuffix)
		}
	}

	return sqlUserManifest{
		APIVersion: ConfigConnectorAPIVersionSQL,
		Kind:       KindSQLUser,
		Metadata: KCCMetadata{
			Name:   fmt.Sprintf(PrefixSQLUser, spec.InstanceID, spec.AppUser),
			Labels: labels,
		},
		Spec: userSpec,
	}
}

func marshalSQLManifests(dbManifest sqlDatabaseManifest, userManifest sqlUserManifest) (string, error) {
	var sb strings.Builder
	dbData, err := yaml.Marshal(dbManifest)
	if err != nil {
		return "", fmt.Errorf(ErrMsgMarshalSQLDBFmt, err)
	}
	sb.Write(dbData)
	sb.WriteString(YAMLDocSeparator)

	userData, err := yaml.Marshal(userManifest)
	if err != nil {
		return "", fmt.Errorf(ErrMsgMarshalSQLUserFmt, err)
	}
	sb.Write(userData)
	return sb.String(), nil
}
