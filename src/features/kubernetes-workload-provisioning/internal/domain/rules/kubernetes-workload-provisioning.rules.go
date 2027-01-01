// Package rules evaluates pure business rules and admission policies as data.
//
// Architectural Blueprint:
// - Step 07 Rules: Business logic decision tables, security mutation defaults, and quota calculations.
// - Evaluates PodSecurityStandards, resource boundaries, and JIT access constraints.
// - 100% comment-free function bodies.
package rules

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/shared/errors"
)

type SecurityContextDefaults struct {
	RunAsNonRoot             bool
	RunAsUser                int64
	RunAsGroup               int64
	ReadOnlyRootFilesystem   bool
	AllowPrivilegeEscalation bool
	DroppedCapabilities      []string
	SeccompProfileType       string
}

type ProbeDefaults struct {
	StartupPath   string
	LivenessPath  string
	ReadinessPath string
	Port          int
}

type ResourceQuotaDefaults struct {
	RequestsCPU    string
	RequestsMemory string
	LimitsCPU      string
	LimitsMemory   string
	MaxPods        string
}

type LimitRangeDefaults struct {
	DefaultLimitCPU      string
	DefaultLimitMemory   string
	DefaultRequestCPU    string
	DefaultRequestMemory string
}

type WorkloadMutations struct {
	SecurityContext SecurityContextDefaults
	Probes          ProbeDefaults
	PDBRequired     bool
	MinAvailable    int
	CPURequest      string
	CPULimit        string
	MemoryRequest   string
	MemoryLimit     string
	NamespaceLabels map[string]string
	ResourceQuota   ResourceQuotaDefaults
	LimitRange      LimitRangeDefaults
	ImagePullPolicy string
	AuditLogging    contracts.AuditLoggingConfig
}

func resolveAuditDefaults(cmd contracts.WorkloadProvisionCommand) contracts.AuditLoggingConfig {
	auditCfg := cmd.AuditLogging
	if auditCfg.DestinationBucket == "" && !auditCfg.LockedRetention && auditCfg.RetentionDays == 0 {
		bucket := fmt.Sprintf("%s-%s-audit-logs", cmd.TenantID, cmd.Namespace)
		if cmd.TenantID == "" {
			bucket = fmt.Sprintf("%s-audit-logs", cmd.Namespace)
		}
		return contracts.AuditLoggingConfig{
			EnableDataAccessLogs: true,
			DestinationBucket:    bucket,
			RetentionDays:        400,
			LockedRetention:      true,
			OffNodeLogCollection: true,
			PIIScrubbingEnabled:  true,
		}
	}
	return auditCfg
}

func fallbackString(val, fallback string) string {
	if val == "" {
		return fallback
	}
	return val
}

func resolvePullPolicy(cmd contracts.WorkloadProvisionCommand) string {
	if cmd.ImagePullPolicy != "" {
		return cmd.ImagePullPolicy
	}
	if strings.HasSuffix(cmd.Image, ":latest") && !strings.Contains(cmd.Image, "@sha256:") {
		return "Always"
	}
	return "IfNotPresent"
}

func defaultNamespaceLabels(cmd contracts.WorkloadProvisionCommand) map[string]string {
	return map[string]string{
		"pod-security.kubernetes.io/enforce": "restricted",
		"pod-security.kubernetes.io/audit":   "restricted",
		"pod-security.kubernetes.io/warn":    "restricted",
		"istio.io/rev":                       "asm-managed",
		"app.kubernetes.io/managed-by":       "internal-developer-platform",
		"app.kubernetes.io/part-of":          cmd.TenantID,
		"app.kubernetes.io/name":             cmd.ServiceID,
	}
}

func defaultSecurityContext() SecurityContextDefaults {
	return SecurityContextDefaults{
		RunAsNonRoot:             true,
		RunAsUser:                10001,
		RunAsGroup:               10001,
		ReadOnlyRootFilesystem:   true,
		AllowPrivilegeEscalation: false,
		DroppedCapabilities:      []string{"ALL"},
		SeccompProfileType:       "RuntimeDefault",
	}
}

func EvaluateWorkloadMutations(cmd contracts.WorkloadProvisionCommand) WorkloadMutations {
	minAvailable := 0
	if cmd.Replicas >= 2 {
		minAvailable = 1
	}
	return WorkloadMutations{
		SecurityContext: defaultSecurityContext(),
		Probes:          ProbeDefaults{StartupPath: "/readyz", LivenessPath: "/livez", ReadinessPath: "/readyz", Port: 8080},
		PDBRequired:     cmd.Replicas >= 2,
		MinAvailable:    minAvailable,
		CPURequest:      fallbackString(cmd.CPURequest, "250m"),
		CPULimit:        fallbackString(cmd.CPULimit, "1000m"),
		MemoryRequest:   fallbackString(cmd.MemoryRequest, "256Mi"),
		MemoryLimit:     fallbackString(cmd.MemoryLimit, "1Gi"),
		NamespaceLabels: defaultNamespaceLabels(cmd),
		ResourceQuota:   ResourceQuotaDefaults{RequestsCPU: "10", RequestsMemory: "20Gi", LimitsCPU: "20", LimitsMemory: "40Gi", MaxPods: "50"},
		LimitRange:      LimitRangeDefaults{DefaultLimitCPU: "1000m", DefaultLimitMemory: "1Gi", DefaultRequestCPU: "250m", DefaultRequestMemory: "256Mi"},
		ImagePullPolicy: resolvePullPolicy(cmd),
		AuditLogging:    resolveAuditDefaults(cmd),
	}
}

func IsApprovedRegistry(image string) bool {
	parts := strings.Split(image, "/")
	if len(parts) < 2 {
		return false
	}
	domain := parts[0]
	if domain == "repo" || domain == "ghcr.io" || domain == "quay.io" {
		return true
	}
	if domain == "gcr.io" || strings.HasSuffix(domain, ".gcr.io") {
		return true
	}
	if domain == "pkg.dev" || strings.HasSuffix(domain, ".pkg.dev") {
		return true
	}
	if strings.HasSuffix(domain, ".local") || strings.HasSuffix(domain, ".internal") {
		return true
	}
	return false
}

func ValidateImageSupplyChain(cmd contracts.WorkloadProvisionCommand) (bool, []contracts.AdmissionViolation) {
	violations := make([]contracts.AdmissionViolation, 0)
	critical := false
	if !IsApprovedRegistry(cmd.Image) {
		critical = true
		violations = append(violations, contracts.AdmissionViolation{Rule: "IMG-REG-001", Message: fmt.Sprintf("image registry in %q is not in approved registry floor", cmd.Image)})
	}
	prodCrit, imgViolations := validateImageTagAndDigest(cmd)
	return !(critical || prodCrit), append(violations, imgViolations...)
}

func validateImageTagAndDigest(cmd contracts.WorkloadProvisionCommand) (bool, []contracts.AdmissionViolation) {
	isProd := strings.Contains(cmd.Namespace, "prod")
	hasDigest := strings.Contains(cmd.Image, "@sha256:")
	isLatest := strings.HasSuffix(cmd.Image, ":latest")
	if !isProd {
		if isLatest {
			return false, []contracts.AdmissionViolation{{Rule: "IMG-001", Message: "Warning: Mutable image tag :latest detected"}}
		}
		return false, nil
	}
	var violations []contracts.AdmissionViolation
	critical := false
	if isLatest {
		critical = true
		violations = append(violations, contracts.AdmissionViolation{Rule: "IMG-TAG-001", Message: "mutable image tag :latest is strictly prohibited in production"})
	}
	if !hasDigest {
		if cmd.BreakglassJustification != "" {
			violations = append(violations, contracts.AdmissionViolation{Rule: "IMG-BRK-001", Message: "breakglass emergency deploy admitted without immutable digest: " + cmd.BreakglassJustification})
		} else {
			critical = true
			violations = append(violations, contracts.AdmissionViolation{Rule: "IMG-DIGEST-001", Message: "production workloads strictly mandate immutable @sha256 digest"})
		}
	}
	return critical, violations
}

func ValidateAdmission(cmd contracts.WorkloadProvisionCommand, mutations WorkloadMutations) (contracts.AdmissionReport, error) {
	critical, violations := validateBaselineSecurityRules(cmd, mutations)
	for _, fn := range admissionChecks(cmd, mutations) {
		ok, vs := fn()
		if !ok {
			critical = true
		}
		violations = append(violations, vs...)
	}
	if critical {
		return contracts.AdmissionReport{Admitted: false, Violations: violations}, errors.NewValidationError("workload admission validation failed: critical security violations")
	}
	return contracts.AdmissionReport{Admitted: true, Violations: violations}, nil
}

func admissionChecks(cmd contracts.WorkloadProvisionCommand, mutations WorkloadMutations) []func() (bool, []contracts.AdmissionViolation) {
	return []func() (bool, []contracts.AdmissionViolation){
		func() (bool, []contracts.AdmissionViolation) { return ValidateImageSupplyChain(cmd) },
		func() (bool, []contracts.AdmissionViolation) { return ValidateSecretVolumeMounts(cmd.SecretMounts) },
		func() (bool, []contracts.AdmissionViolation) {
			return ValidateKMSKeyCustody(cmd.TenantID, cmd.KMSKeyURI, cmd.EncryptedSecrets)
		},
		func() (bool, []contracts.AdmissionViolation) {
			return ValidateMeshSecurity(cmd.Namespace, cmd.MeshSecurity)
		},
		func() (bool, []contracts.AdmissionViolation) {
			return ValidateMeshCRDCompatibility(cmd.UnsupportedMeshResources)
		},
		func() (bool, []contracts.AdmissionViolation) {
			return ValidateTenantCRDAndClusterScope(cmd.RequestedResources)
		},
		func() (bool, []contracts.AdmissionViolation) {
			return ValidateDisasterRecoveryConfig(cmd.DisasterRecovery)
		},
		func() (bool, []contracts.AdmissionViolation) {
			return ValidateAuditLogging(cmd.Namespace, mutations.AuditLogging)
		},
		func() (bool, []contracts.AdmissionViolation) { return ValidateCostAndChargebackLabels(cmd) },
		func() (bool, []contracts.AdmissionViolation) {
			return ValidateKubernetesAPIVersions(cmd.RequestedResources)
		},
	}
}

func validateBaselineSecurityRules(cmd contracts.WorkloadProvisionCommand, mutations WorkloadMutations) (bool, []contracts.AdmissionViolation) {
	var violations []contracts.AdmissionViolation
	critical := false
	if !mutations.SecurityContext.RunAsNonRoot || mutations.SecurityContext.RunAsUser == 0 {
		critical = true
		violations = append(violations, contracts.AdmissionViolation{Rule: "SEC-001", Message: "Workload must execute as non-root user UID > 0"})
	}
	if mutations.SecurityContext.AllowPrivilegeEscalation {
		critical = true
		violations = append(violations, contracts.AdmissionViolation{Rule: "SEC-002", Message: "Privilege escalation is strictly forbidden"})
	}
	if !mutations.SecurityContext.ReadOnlyRootFilesystem {
		critical = true
		violations = append(violations, contracts.AdmissionViolation{Rule: "SEC-003", Message: "Root filesystem must be read-only"})
	}
	if cmd.Replicas >= 2 && !mutations.PDBRequired {
		critical = true
		violations = append(violations, contracts.AdmissionViolation{Rule: "REL-001", Message: "Multi-replica workloads require PodDisruptionBudget"})
	}
	return critical, violations
}

func ParseMillicores(val string) (int64, error) {
	clean := strings.TrimSpace(val)
	if clean == "" {
		return 0, nil
	}
	if strings.HasSuffix(clean, "m") {
		numStr := strings.TrimSuffix(clean, "m")
		return strconv.ParseInt(numStr, 10, 64)
	}
	cores, err := strconv.ParseFloat(clean, 64)
	if err != nil {
		return 0, err
	}
	return int64(cores * 1000), nil
}

func ParseMegabytes(val string) (int64, error) {
	clean := strings.TrimSpace(val)
	if clean == "" {
		return 0, nil
	}
	if strings.HasSuffix(clean, "Gi") {
		numStr := strings.TrimSuffix(clean, "Gi")
		gi, err := strconv.ParseInt(numStr, 10, 64)
		return gi * 1024, err
	}
	if strings.HasSuffix(clean, "G") {
		numStr := strings.TrimSuffix(clean, "G")
		g, err := strconv.ParseInt(numStr, 10, 64)
		return g * 1000, err
	}
	if strings.HasSuffix(clean, "Mi") {
		numStr := strings.TrimSuffix(clean, "Mi")
		return strconv.ParseInt(numStr, 10, 64)
	}
	if strings.HasSuffix(clean, "M") {
		numStr := strings.TrimSuffix(clean, "M")
		return strconv.ParseInt(numStr, 10, 64)
	}
	bytes, err := strconv.ParseInt(clean, 10, 64)
	if err != nil {
		return 0, err
	}
	return bytes / (1024 * 1024), nil
}

func CalculateSurgePods(replicas int, strategy contracts.DeploymentStrategy) int {
	if replicas <= 0 {
		return 1
	}
	if strategy == contracts.StrategyRecreate {
		return 0
	}
	surge := (replicas + 3) / 4
	if surge < 1 {
		surge = 1
	}
	return surge
}

func EvaluateResourceQuotaSurgeHeadroom(quota contracts.ResourceQuotaSpec, requestedCPU string, requestedMemory string, replicas int, strategy contracts.DeploymentStrategy) contracts.QuotaCheckResult {
	if replicas <= 0 {
		replicas = 1
	}
	surgePods := CalculateSurgePods(replicas, strategy)
	totalPods := int64(replicas + surgePods)
	availCPU, availMem, ok := computeAvailableQuota(quota)
	if !ok {
		return contracts.QuotaCheckResult{SufficientHeadroom: true}
	}
	totalReqCPU, totalReqMem := computeRequestedResources(requestedCPU, requestedMemory, totalPods)
	if totalReqCPU > availCPU {
		return quotaFailResult(availCPU, availMem, fmt.Sprintf("quota exceeded for surge: requested cpu %dm (base %d + surge %d pods) exceeds available %dm", totalReqCPU, replicas, surgePods, availCPU))
	}
	if totalReqMem > availMem {
		return quotaFailResult(availCPU, availMem, fmt.Sprintf("quota exceeded for surge: requested memory %dMi (base %d + surge %d pods) exceeds available %dMi", totalReqMem, replicas, surgePods, availMem))
	}
	return contracts.QuotaCheckResult{SufficientHeadroom: true, AvailableCPU: fmt.Sprintf("%dm", availCPU), AvailableMemory: fmt.Sprintf("%dMi", availMem)}
}

func computeAvailableQuota(quota contracts.ResourceQuotaSpec) (int64, int64, bool) {
	hardCPU, err := ParseMillicores(quota.HardCPU)
	if err != nil || hardCPU <= 0 {
		return 0, 0, false
	}
	usedCPU, _ := ParseMillicores(quota.UsedCPU)
	hardMem, err := ParseMegabytes(quota.HardMemory)
	if err != nil || hardMem <= 0 {
		return 0, 0, false
	}
	usedMem, _ := ParseMegabytes(quota.UsedMemory)
	return hardCPU - usedCPU, hardMem - usedMem, true
}

func computeRequestedResources(requestedCPU, requestedMemory string, totalPods int64) (int64, int64) {
	reqCPU, err := ParseMillicores(requestedCPU)
	if err != nil {
		reqCPU = 250
	}
	reqMem, err := ParseMegabytes(requestedMemory)
	if err != nil {
		reqMem = 256
	}
	return reqCPU * totalPods, reqMem * totalPods
}

func quotaFailResult(availCPU, availMem int64, msg string) contracts.QuotaCheckResult {
	return contracts.QuotaCheckResult{
		SufficientHeadroom: false,
		AvailableCPU:       fmt.Sprintf("%dm", availCPU),
		AvailableMemory:    fmt.Sprintf("%dMi", availMem),
		ViolationMessage:   msg,
	}
}

func EvaluateResourceQuotaHeadroom(quota contracts.ResourceQuotaSpec, requestedCPU string, requestedMemory string, replicas int) contracts.QuotaCheckResult {
	return EvaluateResourceQuotaSurgeHeadroom(quota, requestedCPU, requestedMemory, replicas, contracts.StrategyCanary)
}

func ValidateSpecApproval(cmd contracts.WorkloadProvisionCommand) error {
	specHash := contracts.ComputeWorkloadSpecHash(cmd)
	if cmd.ApprovedSpecHash != "" && cmd.ApprovedSpecHash != specHash {
		return errors.NewConflictError(fmt.Sprintf(
			"spec edited during approval: approved hash %s does not match current spec hash %s",
			cmd.ApprovedSpecHash, specHash,
		))
	}
	isProduction := strings.Contains(cmd.Namespace, "prod") || strings.EqualFold(cmd.TenantID, "prod")
	if isProduction && cmd.ApprovedSpecHash == "" {
		return errors.NewForbiddenError("production workload changes require explicit approval bound to spec hash")
	}
	return nil
}

const ArgoCDAppTemplate = `apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: %s
  namespace: argocd
  labels:
    app.kubernetes.io/managed-by: internal-developer-platform
    tenant.platform.internal/id: %s
spec:
  project: %s
  source:
    repoURL: %s
    targetRevision: %s
    path: %s
  destination:
    server: %s
    namespace: %s
  syncPolicy:
    automated:
      prune: true
      selfHeal: true
    syncOptions:
      - CreateNamespace=true
      - RespectIgnoreDifferences=true
    retry:
      limit: 5
      backoff:
        duration: 5s
        factor: 2
        maxDuration: 3m
  ignoreDifferences:
    - group: apps
      kind: Deployment
      jsonPointers:
        - /spec/replicas
    - group: networking.istio.io
      kind: VirtualService
      jsonPointers:
        - /spec/http/0/route
    - group: argoproj.io
      kind: Rollout
      jsonPointers:
        - /status
`

func resolveFallback(primary, fallback string) string {
	if primary != "" {
		return primary
	}
	return fallback
}

func resolveAppPath(explicitPath, namespace, workloadName string) string {
	if explicitPath != "" {
		return explicitPath
	}
	return fmt.Sprintf("workloads/%s/%s", namespace, workloadName)
}

func GenerateArgoCDApplicationYAML(cmd contracts.WorkloadProvisionCommand, appConfig contracts.GitOpsAppConfig) string {
	project := resolveFallback(appConfig.ProjectName, "default")
	revision := resolveFallback(appConfig.TargetRevision, "HEAD")
	server := resolveFallback(appConfig.ServerURL, "https://kubernetes.default.svc")
	repo := resolveFallback(appConfig.RepoURL, "https://github.com/Chief-Strategist-J/platform-gitops-manifests.git")
	path := resolveAppPath(appConfig.Path, cmd.Namespace, cmd.WorkloadName)
	return fmt.Sprintf(ArgoCDAppTemplate, cmd.WorkloadName, cmd.TenantID, project, repo, revision, path, server, cmd.Namespace)
}

func EvaluateDefaultRolloutConfig(cmd contracts.WorkloadProvisionCommand) contracts.RolloutConfig {
	strategy := cmd.Strategy
	if strategy == "" {
		strategy = contracts.StrategyCanary
	}
	return contracts.RolloutConfig{
		Strategy: strategy,
		CanarySteps: []contracts.CanaryStep{
			{SetWeight: 10, PauseDurationSeconds: 60},
			{SetWeight: 25, PauseDurationSeconds: 120},
			{SetWeight: 50, PauseDurationSeconds: 180},
			{SetWeight: 100, PauseDurationSeconds: 0},
		},
		AnalysisMetrics: buildDefaultAnalysisMetrics(cmd.Namespace, cmd.WorkloadName),
	}
}

const canarySeriesSelector = `reporter="destination",destination_workload_namespace=%q,destination_canonical_service=%q,destination_version=%q`

func subsetErrorRatio(namespace, workloadName, subset string) string {
	selector := fmt.Sprintf(canarySeriesSelector, namespace, workloadName, subset)
	return fmt.Sprintf(`((sum(rate(istio_requests_total{%s,response_code=~"5.*"}[1m])) or vector(0)) / sum(rate(istio_requests_total{%s}[1m])))`, selector, selector)
}

func buildDefaultAnalysisMetrics(namespace, workloadName string) []contracts.AnalysisMetric {
	errQuery := subsetErrorRatio(namespace, workloadName, "canary") + " - " + subsetErrorRatio(namespace, workloadName, "stable")
	latQuery := fmt.Sprintf(`histogram_quantile(0.99, sum(rate(istio_request_duration_milliseconds_bucket{%s}[1m])) by (le))`, fmt.Sprintf(canarySeriesSelector, namespace, workloadName, "canary"))
	return []contracts.AnalysisMetric{
		{Name: "success-rate", Interval: "30s", Count: 5, SuccessCondition: "result[0] <= 0.001", FailureLimit: 1, ConsecutiveErrorLimit: 1, Query: errQuery},
		{Name: "latency-p99", Interval: "30s", Count: 5, SuccessCondition: "result[0] <= 500", FailureLimit: 1, ConsecutiveErrorLimit: 1, Query: latQuery},
	}
}

func GenerateAnalysisTemplateYAML(cmd contracts.WorkloadProvisionCommand, metrics []contracts.AnalysisMetric) string {
	var metricsBuilder strings.Builder
	for _, m := range metrics {
		metricsBuilder.WriteString(formatAnalysisMetricYAML(m))
	}
	return fmt.Sprintf(`apiVersion: argoproj.io/v1alpha1
kind: AnalysisTemplate
metadata:
  name: %s-canary-analysis
  namespace: %s
  labels:
    app.kubernetes.io/name: %s
    app.kubernetes.io/part-of: %s
spec:
  metrics:
%s`, cmd.WorkloadName, cmd.Namespace, cmd.WorkloadName, cmd.TenantID, metricsBuilder.String())
}

func formatAnalysisMetricYAML(m contracts.AnalysisMetric) string {
	count := maxIntOrDefault(m.Count, 5)
	consecLimit := maxIntOrDefault(m.ConsecutiveErrorLimit, 1)
	failLimit := maxIntOrDefault(m.FailureLimit, 1)
	return fmt.Sprintf(`    - name: %s
      interval: %s
      count: %d
      successCondition: %s
      failureLimit: %d
      inconclusiveLimit: %d
      consecutiveErrorLimit: %d
      provider:
        prometheus:
          address: http://prometheus-k8s.monitoring.svc:9090
          query: %s
`, m.Name, m.Interval, count, m.SuccessCondition, failLimit, m.InconclusiveLimit, consecLimit, m.Query)
}

func maxIntOrDefault(val, def int) int {
	if val <= 0 {
		return def
	}
	return val
}

const RolloutTemplate = `apiVersion: argoproj.io/v1alpha1
kind: Rollout
metadata:
  name: %s
  namespace: %s
  labels:
    app.kubernetes.io/name: %s
    app.kubernetes.io/part-of: %s
spec:
  replicas: %d
  selector:
    matchLabels:
      app.kubernetes.io/name: %s
  strategy:
    canary:
      canaryMetadata:
        labels:
          role: canary
          version: canary
      stableMetadata:
        labels:
          role: stable
          version: stable
      analysis:
        templates:
          - templateName: %s-canary-analysis
        args:
          - name: service-name
            value: %s
      steps:
%s  template:
    metadata:
      labels:
        app.kubernetes.io/name: %s
        app.kubernetes.io/part-of: %s
    spec:
      securityContext:
        runAsNonRoot: %t
        runAsUser: %d
        runAsGroup: %d
        seccompProfile:
          type: %s
      containers:
      - name: %s
        image: %s
        imagePullPolicy: %s
        securityContext:
          allowPrivilegeEscalation: %t
          readOnlyRootFilesystem: %t
          capabilities:
            drop:
            - ALL
        resources:
          requests:
            cpu: "%s"
            memory: "%s"
          limits:
            cpu: "%s"
            memory: "%s"
        startupProbe:
          httpGet:
            path: %s
            port: %d
        livenessProbe:
          httpGet:
            path: %s
            port: %d
        readinessProbe:
          httpGet:
            path: %s
            port: %d
`

func buildRolloutSteps(steps []contracts.CanaryStep) string {
	var sb strings.Builder
	for _, step := range steps {
		sb.WriteString(fmt.Sprintf("        - setWeight: %d\n", step.SetWeight))
		if step.PauseDurationSeconds > 0 {
			sb.WriteString(fmt.Sprintf("        - pause: { duration: %ds }\n", step.PauseDurationSeconds))
		}
	}
	return sb.String()
}

func GenerateArgoRolloutYAML(cmd contracts.WorkloadProvisionCommand, mutations WorkloadMutations, rolloutCfg contracts.RolloutConfig) string {
	steps := buildRolloutSteps(rolloutCfg.CanarySteps)
	sc := mutations.SecurityContext
	pb := mutations.Probes
	return fmt.Sprintf(RolloutTemplate,
		cmd.WorkloadName, cmd.Namespace, cmd.WorkloadName, cmd.TenantID,
		cmd.Replicas, cmd.WorkloadName, cmd.WorkloadName, cmd.WorkloadName,
		steps, cmd.WorkloadName, cmd.TenantID,
		sc.RunAsNonRoot, sc.RunAsUser, sc.RunAsGroup, sc.SeccompProfileType,
		cmd.WorkloadName, cmd.Image, mutations.ImagePullPolicy,
		sc.AllowPrivilegeEscalation, sc.ReadOnlyRootFilesystem,
		mutations.CPURequest, mutations.MemoryRequest, mutations.CPULimit, mutations.MemoryLimit,
		pb.StartupPath, pb.Port, pb.LivenessPath, pb.Port, pb.ReadinessPath, pb.Port,
	)
}

func GenerateMeshAuthorizationPolicyYAML(cmd contracts.WorkloadProvisionCommand, secCfg contracts.MeshSecurityConfig) string {
	mode := fallbackString(secCfg.MtlsMode, "STRICT")
	principals := buildAuthzPrincipals(cmd, secCfg.AllowedPrincipals)
	methods := secCfg.AllowedMethods
	if len(methods) == 0 {
		methods = []string{"GET", "POST", "PUT", "DELETE"}
	}
	return fmt.Sprintf(`apiVersion: security.istio.io/v1beta1
kind: AuthorizationPolicy
metadata:
  name: %s-authz
  namespace: %s
  labels:
    app.kubernetes.io/name: %s
    app.kubernetes.io/part-of: %s
    security.istio.io/mtls: "%s"
spec:
  selector:
    matchLabels:
      app.kubernetes.io/name: %s
  action: ALLOW
  rules:
  - from:
    - source:
        principals:
%s    to:
    - operation:
        methods:
%s`, cmd.WorkloadName, cmd.Namespace, cmd.WorkloadName, cmd.TenantID, mode, cmd.WorkloadName, formatYAMLQuotedList(principals), formatYAMLQuotedList(methods))
}

func buildAuthzPrincipals(cmd contracts.WorkloadProvisionCommand, extra []string) []string {
	primary := fmt.Sprintf("cluster.local/ns/%s/sa/%s", cmd.Namespace, cmd.WorkloadName)
	out := []string{primary}
	for _, p := range extra {
		if p != "" && p != primary {
			out = append(out, p)
		}
	}
	return out
}

func formatYAMLQuotedList(items []string) string {
	var b strings.Builder
	for _, item := range items {
		b.WriteString(fmt.Sprintf("        - \"%s\"\n", item))
	}
	return b.String()
}

func ValidateSecretVolumeMounts(mounts []contracts.SecretVolumeMount) (bool, []contracts.AdmissionViolation) {
	violations := make([]contracts.AdmissionViolation, 0)
	critical := false
	for _, m := range mounts {
		if strings.TrimSpace(m.SubPath) != "" {
			critical = true
			violations = append(violations, contracts.AdmissionViolation{
				Rule:    "SEC-SUBPATH-001",
				Message: fmt.Sprintf("subPath %q on secret mount %q is prohibited; subPath mounts break atomic rotation (V-15)", m.SubPath, m.SecretName),
			})
		}
	}
	return !critical, violations
}

func ValidateKMSKeyCustody(tenantID, keyURI string, encryptedSecrets map[string]string) (bool, []contracts.AdmissionViolation) {
	violations := make([]contracts.AdmissionViolation, 0)
	if len(encryptedSecrets) > 0 && strings.TrimSpace(keyURI) == "" {
		violations = append(violations, contracts.AdmissionViolation{
			Rule:    "SEC-KMS-001",
			Message: "KMS key URI is required when encrypted secrets are configured (V-34)",
		})
		return false, violations
	}
	if strings.TrimSpace(keyURI) == "" {
		return true, violations
	}
	prefix := fmt.Sprintf("projects/%s/", strings.TrimSpace(tenantID))
	if strings.Contains(keyURI, prefix) {
		violations = append(violations, contracts.AdmissionViolation{
			Rule:    "SEC-KMS-002",
			Message: "KMS key must reside in a dedicated security project, not workload tenant project (V-34)",
		})
		return false, violations
	}
	return true, violations
}

func EvaluateCertificateExpiry(expiresAt time.Time, renewBefore time.Duration, now time.Time) contracts.CertificateExpiryStatus {
	diff := expiresAt.Sub(now.UTC())
	daysRemaining := int(diff.Hours() / 24)
	if diff <= 0 {
		return contracts.CertificateExpiryStatus{
			NeedsRenewal:   true,
			DaysRemaining:  daysRemaining,
			AlertSeverity:  "CRITICAL_EXPIRED",
			ExpirationTime: expiresAt,
		}
	}
	if diff <= renewBefore {
		return contracts.CertificateExpiryStatus{
			NeedsRenewal:   true,
			DaysRemaining:  daysRemaining,
			AlertSeverity:  "WARNING_EXPIRING_SOON",
			ExpirationTime: expiresAt,
		}
	}
	return contracts.CertificateExpiryStatus{
		NeedsRenewal:   false,
		DaysRemaining:  daysRemaining,
		AlertSeverity:  "HEALTHY",
		ExpirationTime: expiresAt,
	}
}

func ValidateMeshSecurity(namespace string, secCfg contracts.MeshSecurityConfig) (bool, []contracts.AdmissionViolation) {
	violations := make([]contracts.AdmissionViolation, 0)
	if strings.Contains(namespace, "prod") {
		mode := strings.ToUpper(strings.TrimSpace(secCfg.MtlsMode))
		if mode != "" && mode != "STRICT" {
			violations = append(violations, contracts.AdmissionViolation{
				Rule:    "MESH-MTLS-001",
				Message: "production namespaces mandate mTLS mode STRICT (V-30)",
			})
			return false, violations
		}
	}
	return true, violations
}

func ValidateMeshCRDCompatibility(resources []string) (bool, []contracts.AdmissionViolation) {
	violations := make([]contracts.AdmissionViolation, 0)
	for _, r := range resources {
		clean := strings.ToLower(strings.TrimSpace(r))
		if clean == "envoyfilter" || clean == "wasmplugin" || clean == "istiod" || clean == "in-cluster-istio" {
			violations = append(violations, contracts.AdmissionViolation{
				Rule:    "MESH-OSS-001",
				Message: fmt.Sprintf("unsupported mesh resource %q is prohibited; Cloud Service Mesh managed mode strictly prohibits in-cluster mesh control planes (V-30)", r),
			})
			return false, violations
		}
	}
	return true, violations
}

func GeneratePeerAuthenticationYAML(namespace, workloadName, mode string) string {
	effectiveMode := strings.ToUpper(strings.TrimSpace(mode))
	if effectiveMode == "" {
		effectiveMode = "STRICT"
	}
	return fmt.Sprintf(`apiVersion: security.istio.io/v1beta1
kind: PeerAuthentication
metadata:
  name: %s-peer-authn
  namespace: %s
  labels:
    app.kubernetes.io/name: %s
    app.kubernetes.io/managed-by: internal-developer-platform
spec:
  selector:
    matchLabels:
      app.kubernetes.io/name: %s
  mtls:
    mode: %s`, workloadName, namespace, workloadName, workloadName, effectiveMode)
}

func GenerateServiceEntryYAML(cmd contracts.WorkloadProvisionCommand) string {
	if len(cmd.EgressRules) == 0 {
		return ""
	}
	var hosts strings.Builder
	var ports strings.Builder
	for _, r := range cmd.EgressRules {
		hosts.WriteString(fmt.Sprintf("  - %s\n", r.Host))
		proto := r.Protocol
		if proto == "" {
			proto = "HTTPS"
		}
		ports.WriteString(fmt.Sprintf("  - number: %d\n    name: %s-%d\n    protocol: %s\n", r.Port, strings.ToLower(proto), r.Port, proto))
	}
	return fmt.Sprintf(`apiVersion: networking.istio.io/v1beta1
kind: ServiceEntry
metadata:
  name: %s-egress-allowlist
  namespace: %s
  labels:
    app.kubernetes.io/name: %s
    app.kubernetes.io/managed-by: internal-developer-platform
spec:
  hosts:
%s  ports:
%s  resolution: DNS
  location: MESH_EXTERNAL`, cmd.WorkloadName, cmd.Namespace, cmd.WorkloadName, hosts.String(), ports.String())
}

func ValidateAuditLogging(namespace string, cfg contracts.AuditLoggingConfig) (bool, []contracts.AdmissionViolation) {
	if !strings.Contains(namespace, "prod") {
		return true, []contracts.AdmissionViolation{}
	}
	var violations []contracts.AdmissionViolation
	if !cfg.EnableDataAccessLogs {
		violations = append(violations, contracts.AdmissionViolation{Rule: "AUD-DATA-001", Message: "production namespaces mandate Data Access audit logs enabled (V-32)"})
	}
	if cfg.DestinationBucket == "" || cfg.DestinationBucket == "_Default" {
		violations = append(violations, contracts.AdmissionViolation{Rule: "AUD-SINK-001", Message: "audit logs must route to a dedicated user-defined bucket, not _Default 30-day retention bucket (V-32)"})
	}
	if cfg.RetentionDays < 365 || !cfg.LockedRetention {
		violations = append(violations, contracts.AdmissionViolation{Rule: "AUD-LOCK-001", Message: "production audit logs require locked retention >= 365 days (V-32)"})
	}
	if !cfg.OffNodeLogCollection || !cfg.PIIScrubbingEnabled {
		violations = append(violations, contracts.AdmissionViolation{Rule: "AUD-COLL-001", Message: "production logging requires off-node shipment and PII scrubbing (V-23)"})
	}
	return len(violations) == 0, violations
}

func GenerateLogSinkYAML(cmd contracts.WorkloadProvisionCommand) string {
	cfg := cmd.AuditLogging
	if cfg.DestinationBucket == "" {
		return ""
	}
	return fmt.Sprintf(`apiVersion: logging.cnrm.cloud.google.com/v1beta1
kind: LoggingLogSink
metadata:
  name: %s-audit-sink
  namespace: %s
  labels:
    app.kubernetes.io/name: %s
    app.kubernetes.io/managed-by: internal-developer-platform
spec:
  destination: storage.googleapis.com/%s
  filter: logName:"cloudaudit.googleapis.com%%2Fdata_access" OR resource.type="k8s_container"
  uniqueWriterIdentity: true`, cmd.WorkloadName, cmd.Namespace, cmd.WorkloadName, cfg.DestinationBucket)
}

func GenerateLoggingBucketYAML(cmd contracts.WorkloadProvisionCommand) string {
	cfg := cmd.AuditLogging
	if cfg.DestinationBucket == "" {
		return ""
	}
	retentionSeconds := int64(cfg.RetentionDays) * 86400
	if retentionSeconds <= 0 {
		retentionSeconds = 365 * 86400
	}
	kmsKey := fallbackString(cfg.KMSKeyURI, cmd.KMSKeyURI)
	return fmt.Sprintf(`apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: %s
  namespace: %s
  labels:
    app.kubernetes.io/name: %s
    app.kubernetes.io/managed-by: internal-developer-platform
spec:
  lifecycleRule:
  - action:
      type: Delete
    condition:
      age: %d
  retentionPolicy:
    isLocked: %t
    retentionPeriod: %d
  encryption:
    defaultKmsKeyName: "%s"`, cfg.DestinationBucket, cmd.Namespace, cmd.WorkloadName, cfg.RetentionDays, cfg.LockedRetention, retentionSeconds, kmsKey)
}

func ValidateEphemeralDebugContainer(image string, approvedRegistries []string, isProduction bool) error {
	if image == "" {
		return errors.NewValidationError("debug image is required").At("image")
	}
	if isProduction && !strings.Contains(image, "@sha256:") {
		return errors.NewValidationError("V-26 violation: production ephemeral debug containers must reference immutable digest (@sha256:)").At("image")
	}
	if len(approvedRegistries) > 0 {
		approved := false
		for _, reg := range approvedRegistries {
			if strings.HasPrefix(image, reg) {
				approved = true
				break
			}
		}
		if !approved {
			return errors.NewValidationError("V-26 violation: debug image registry not permitted in cluster").At("image")
		}
	}
	return nil
}

type JITRoleBindingSpec struct {
	GrantID    string
	Namespace  string
	SubjectID  string
	Role       string
	ApprovedBy string
	Reason     string
	ExpiresAt  string
}

func GenerateJITRoleBindingYAML(spec JITRoleBindingSpec) string {
	subjectName := strings.TrimPrefix(spec.SubjectID, "group:")
	return fmt.Sprintf(`apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: jit-grant-%s
  namespace: %s
  annotations:
    security.internal.idp/expires-at: "%s"
    security.internal.idp/approved-by: "%s"
    security.internal.idp/reason: "%s"
subjects:
- kind: Group
  name: %s
  apiGroup: rbac.authorization.k8s.io
roleRef:
  kind: ClusterRole
  name: %s
  apiGroup: rbac.authorization.k8s.io`, spec.GrantID, spec.Namespace, spec.ExpiresAt, spec.ApprovedBy, spec.Reason, subjectName, spec.Role)
}

func ValidateJITSubjectIdentity(subjectID string) error {
	trimmed := strings.TrimSpace(subjectID)
	if trimmed == "" {
		return errors.NewValidationError("V-28 violation: JIT grant subject must not be empty")
	}
	if strings.HasPrefix(trimmed, "user:") || strings.Contains(trimmed, "@") {
		return errors.NewValidationError("V-28 violation: direct user accounts prohibited; access must be granted strictly via IdP groups (e.g. group:ops-team)")
	}
	if !strings.HasPrefix(trimmed, "group:") {
		return errors.NewValidationError("V-28 violation: subject identity must explicitly specify 'group:' prefix mapped from IdP")
	}
	return nil
}

func ValidateIncidentAndOnCallRules(tier contracts.IncidentTier, pager, runbookURL string) error {
	normalizedTier := tier
	if normalizedTier == "" {
		normalizedTier = contracts.IncidentTier2
	}
	switch normalizedTier {
	case contracts.IncidentTier0, contracts.IncidentTier1, contracts.IncidentTier2, contracts.IncidentTier3:
	default:
		return errors.NewValidationError(fmt.Sprintf("invalid incident tier: %s", tier)).At("incidentTier")
	}

	if pager != "" && runbookURL == "" {
		return errors.NewValidationError("V-27 violation: 'no runbook no page' rule breached - on-call pager requires a valid runbookUrl").At("runbookUrl")
	}

	if (normalizedTier == contracts.IncidentTier0 || normalizedTier == contracts.IncidentTier1) && pager == "" {
		return errors.NewValidationError("V-27 violation: tier-0 and tier-1 workloads require 24/7 on-call paging target")
	}

	if runbookURL != "" && !strings.HasPrefix(runbookURL, "http://") && !strings.HasPrefix(runbookURL, "https://") {
		return errors.NewValidationError("V-27 violation: runbookUrl must be a valid http or https url").At("runbookUrl")
	}

	return nil
}

func ValidateBackupPlanRules(cmd contracts.WorkloadProvisionCommand) error {
	if !cmd.BackupPlan.Enabled {
		return nil
	}
	if strings.TrimSpace(cmd.BackupPlan.Cluster) == "" {
		return errors.NewValidationError("V-33 violation: backup cluster resource path must not be empty")
	}
	if strings.TrimSpace(cmd.BackupPlan.Location) == "" {
		return errors.NewValidationError("V-33 violation: backup location must not be empty").At("location")
	}
	if cmd.BackupPlan.RetentionDays < 30 {
		return errors.NewValidationError("V-33 violation: backup retention must be at least 30 days").At("retentionDays")
	}
	if !cmd.BackupPlan.LockedRetention {
		return errors.NewValidationError("V-33 violation: backup retention lock is mandatory for compliance").At("backupPlan/lockedRetention")
	}
	if !cmd.BackupPlan.IncludeSecrets || !cmd.BackupPlan.IncludeVolumeData {
		return errors.NewValidationError("V-33 violation: backup plan must include secrets and volume data")
	}
	if cmd.RestorePlan.Enabled && strings.TrimSpace(cmd.RestorePlan.TargetCluster) == "" {
		return errors.NewValidationError("V-33 violation: restore target cluster must not be empty").At("targetCluster")
	}
	return nil
}

func ValidateDecommissionDecision(cmd contracts.WorkloadDecommissionCommand) error {
	if strings.TrimSpace(cmd.TenantID) == "" {
		return errors.NewValidationError("V-34 violation: tenantId must not be empty for decommissioning")
	}
	if strings.TrimSpace(cmd.Namespace) == "" {
		return errors.NewValidationError("V-34 violation: namespace must not be empty for decommissioning").At("namespace")
	}
	if strings.TrimSpace(cmd.WorkloadName) == "" {
		return errors.NewValidationError("V-34 violation: workloadName must not be empty for decommissioning").At("workloadName")
	}
	if !cmd.Decision.DecisionRecorded {
		return errors.NewValidationError("V-34 violation: decommissioning blocked - no data may be deleted without a recorded decision")
	}
	if strings.TrimSpace(cmd.Decision.ApprovedBy) == "" {
		return errors.NewValidationError("V-34 violation: decommissioning decision must be approved by authorized role")
	}
	if strings.TrimSpace(cmd.Decision.Reason) == "" {
		return errors.NewValidationError("V-34 violation: decommissioning decision must state business reason").At("reason")
	}
	if cmd.Decision.RetentionDays < 30 {
		return errors.NewValidationError("V-34 violation: compliance floor breach - audit/backup retention during decommission must be at least 30 days")
	}
	if !cmd.Decision.LockBackups {
		return errors.NewValidationError("V-34 violation: locked backups must outlive decommissioned workload")
	}
	return nil
}

var disallowedClusterKinds = map[string]string{
	"customresourcedefinition":       "CRDs are platform-only; tenants cannot define or install CustomResourceDefinitions",
	"crd":                            "CRDs are platform-only; tenants cannot define or install CustomResourceDefinitions",
	"clusterrole":                    "ClusterRole is cluster-scoped; tenants must use namespace-scoped Roles",
	"clusterrolebinding":             "ClusterRoleBinding is cluster-scoped; tenants must use namespace-scoped RoleBindings",
	"validatingwebhookconfiguration": "Cluster admission webhooks are platform-managed only",
	"mutatingwebhookconfiguration":   "Cluster mutating webhooks are platform-managed only",
	"storageclass":                   "StorageClasses are platform-managed; tenants must consume existing storage classes",
	"priorityclass":                  "PriorityClasses are cluster-scoped; tenants cannot define global priority classes",
}

func ValidateTenantCRDAndClusterScope(resources []string) (bool, []contracts.AdmissionViolation) {
	if len(resources) == 0 {
		return true, nil
	}
	violations := make([]contracts.AdmissionViolation, 0)
	for _, res := range resources {
		if msg, exists := disallowedClusterKinds[strings.ToLower(strings.TrimSpace(res))]; exists {
			violations = append(violations, contracts.AdmissionViolation{
				Rule:    "V-05",
				Message: fmt.Sprintf("disallowed cluster-scoped or CRD resource '%s': %s", res, msg),
			})
		}
	}
	return len(violations) == 0, violations
}

func ValidateDisasterRecoveryConfig(cfg contracts.MultiClusterDRConfig) (bool, []contracts.AdmissionViolation) {
	if !cfg.Enabled {
		return true, nil
	}
	violations := validateDRTopologyFields(cfg)
	if cfg.Topology == contracts.TopologyActivePassive {
		violations = append(violations, validateActivePassiveDR(cfg)...)
	}
	return len(violations) == 0, violations
}

func validateDRTopologyFields(cfg contracts.MultiClusterDRConfig) []contracts.AdmissionViolation {
	var violations []contracts.AdmissionViolation
	if strings.TrimSpace(cfg.PrimaryCluster) == "" {
		violations = append(violations, contracts.AdmissionViolation{Rule: "V-33", Message: "DR configuration requires a valid primaryCluster resource path"})
	}
	if strings.TrimSpace(cfg.StandbyCluster) == "" {
		violations = append(violations, contracts.AdmissionViolation{Rule: "V-33", Message: "DR configuration requires a valid standbyCluster resource path"})
	}
	if cfg.PrimaryCluster != "" && cfg.PrimaryCluster == cfg.StandbyCluster {
		violations = append(violations, contracts.AdmissionViolation{Rule: "V-33", Message: "DR standby cluster must reside in a distinct failure domain from primary cluster"})
	}
	if strings.TrimSpace(cfg.StandbyRegion) == "" {
		violations = append(violations, contracts.AdmissionViolation{Rule: "V-33", Message: "DR configuration requires a distinct standbyRegion"})
	}
	if cfg.Topology != contracts.TopologyActivePassive && cfg.Topology != contracts.TopologyActiveActive {
		violations = append(violations, contracts.AdmissionViolation{Rule: "V-33", Message: fmt.Sprintf("invalid DR topology '%s'; must be ACTIVE_PASSIVE or ACTIVE_ACTIVE", cfg.Topology)})
	}
	return violations
}

func validateActivePassiveDR(cfg contracts.MultiClusterDRConfig) []contracts.AdmissionViolation {
	var violations []contracts.AdmissionViolation
	if !cfg.DatasetFencingEnabled {
		violations = append(violations, contracts.AdmissionViolation{Rule: "V-33", Message: "split-brain prevention: ACTIVE_PASSIVE DR topology requires dataset fencing enabled"})
	}
	if strings.TrimSpace(cfg.ActiveWriterCluster) == "" {
		violations = append(violations, contracts.AdmissionViolation{Rule: "V-33", Message: "fencing rule breach: ACTIVE_PASSIVE DR topology requires exactly one activeWriterCluster"})
	}
	return violations
}

func ValidateCostAndChargebackLabels(cmd contracts.WorkloadProvisionCommand) (bool, []contracts.AdmissionViolation) {
	violations := make([]contracts.AdmissionViolation, 0)
	if strings.TrimSpace(cmd.TenantID) == "" {
		violations = append(violations, contracts.AdmissionViolation{
			Rule:    "FIN-001",
			Message: "chargeback compliance breach: mandatory tenant owner label missing",
		})
	}
	effectiveCostCenter := strings.TrimSpace(cmd.CostCenter)
	if effectiveCostCenter == "" {
		effectiveCostCenter = strings.TrimSpace(cmd.TenantID)
	}
	if effectiveCostCenter == "" {
		violations = append(violations, contracts.AdmissionViolation{
			Rule:    "FIN-002",
			Message: "chargeback compliance breach: mandatory cost-center label missing",
		})
	}
	if len(violations) > 0 {
		return false, violations
	}
	return true, nil
}

func ValidateKubernetesAPIVersions(resources []string) (bool, []contracts.AdmissionViolation) {
	if len(resources) == 0 {
		return true, nil
	}
	deprecatedAPIs := map[string]string{
		"extensions/v1beta1":               "removed in v1.16; migrate to apps/v1, networking.k8s.io/v1",
		"networking.k8s.io/v1beta1":        "removed in v1.22; migrate to networking.k8s.io/v1",
		"policy/v1beta1/podsecuritypolicy": "removed in v1.25; migrate to Pod Security Standards",
		"batch/v1beta1":                    "removed in v1.25; migrate to batch/v1",
		"autoscaling/v2beta1":              "removed in v1.25; migrate to autoscaling/v2",
		"autoscaling/v2beta2":              "removed in v1.26; migrate to autoscaling/v2",
	}
	violations := make([]contracts.AdmissionViolation, 0)
	for _, res := range resources {
		resLower := strings.ToLower(strings.TrimSpace(res))
		for depAPI, migration := range deprecatedAPIs {
			if strings.Contains(resLower, depAPI) {
				violations = append(violations, contracts.AdmissionViolation{
					Rule:    "V-09",
					Message: fmt.Sprintf("deprecated Kubernetes API '%s' detected (%s)", depAPI, migration),
				})
			}
		}
	}
	if len(violations) > 0 {
		return false, violations
	}
	return true, nil
}
