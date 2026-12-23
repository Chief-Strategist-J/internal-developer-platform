package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
	"net/http"
	"net/http/httptest"
)

func testPolicyConfig() contracts.ServiceTemplatesPolicyConfig {
	return contracts.ServiceTemplatesPolicyConfig{
		RoutineUpgradeSLADays:       14,
		SecurityUpgradeSLADays:      3,
		MaxServiceNameLength:        63,
		MaxParametersCount:          32,
		MaxRenderedFiles:            64,
		MaxRenderedTotalBytes:       512 * 1024,
		MaxConflictStreakForOffPath: 2,
		DefaultGeneratorVersion:     "1.18.0",
		RequiredPolicySHA:           "policy-sha-v1",
		AllowedSigningKeyIDs:        []string{"key-platform-1"},
		AllowedUnsafeFeatures:       []string{"allowlisted-hook"},
		AllowedRuntimes:             []string{"go-1.26"},
		DefaultPageLimit:            50,
		MaxPageLimit:                100,
		DefaultTier:                 "TIER_2",
		DefaultReplicas:             2,
		DefaultCPURequest:           "100m",
		DefaultCPULimit:             "500m",
		DefaultMemoryRequest:        "128Mi",
		DefaultMemoryLimit:          "512Mi",
	}
}

func compliantEvidence() contracts.GoldenPathEvidence {
	return contracts.GoldenPathEvidence{
		RunAsNonRoot: true, AllowPrivEscalation: false, CapabilitiesDroppedAll: true,
		SeccompRuntimeDefault: true, ReadOnlyRootFS: true, ExplicitWritableMounts: []string{"/tmp"},
		BaseImagePinnedDigest: true, ImagePullPolicy: "IfNotPresent",
		CIPipelineStages: []string{"build", "test", "scan", "sbom", "sign", "attest"},
		HasCanaryRollout: true, HasAnalysisTemplate: true, HasResourceRequests: true,
		HasResourceLimits: true, HasGovernanceLabels: true, HasAutoscaler: true,
		StaticReplicasPresent: false, HasPDB: true, PDBUnhealthyPolicy: "AlwaysAllow",
		HasNetworkPolicyAllow: true, HasEnvoyOrWasmFilter: false, HasHealthProbes: true,
		SecretRefsOnly: true, SecretMechanism: contracts.SecretMechanismExternalSecret,
		HasSubPathSecretMount: false, HasTelemetryWired: true, HasSLOsAndAlerts: true,
		HasRunbookLink: true, HasOwnershipMetadata: true, HasBranchProtection: true,
		HasCodeownersLineage: true,
	}
}

func compliantTemplateInput() contracts.TemplateVersion {
	return contracts.TemplateVersion{
		TenantID: "tenant-alpha", TemplateID: "tpl-go-service", Name: "Go Standard Service",
		Runtime: "go-1.26", Variant: contracts.VariantStateless, SemVer: "v1.0.0",
		CommitSHA: "abcdef1234567890", TagSignature: "sig-ok", SignedByKeyID: "key-platform-1",
		ReviewedByPlatform: true, ReviewedBySecurity: true, OwnerGroup: "platform-team",
		AllowedGroups: []string{"payments-team", "platform-team"},
		RepoURL:       "https://git.internal/platform/tpl-go-service.git", OwnedPaths: []string{"deploy/", "cmd/"},
		TemplateFiles: []contracts.RenderedFile{
			{Path: "README.md", Content: "# {{.serviceName}}\nowner: {{.ownerGroup}}"},
			{Path: "deploy/app.yaml", Content: "apiVersion: apps/v1\nkind: Rollout\nmetadata:\n  name: {{.serviceName}}\n"},
		},
		ParameterSchema: []contracts.ParameterSpec{
			{Key: "serviceName", Type: contracts.ParamTypeString, Required: true, AllowlistRegex: `^[a-z0-9-]+$`, MaxLength: 63},
			{Key: "ownerGroup", Type: contracts.ParamTypeString, Required: true, AllowlistRegex: `^[a-z0-9-]+$`, MaxLength: 64},
		},
		Fixtures: []contracts.TemplateFixture{{
			Variant: contracts.VariantStateless,
			Answers: []contracts.TemplateAnswer{{Key: "serviceName", Value: "fixture-svc"}, {Key: "ownerGroup", Value: "platform-team"}},
		}},
		PolicySHA: "policy-sha-v1", SecretScanClean: true, SandboxBuildPassed: true,
		GoldenPathEvidence: compliantEvidence(),
	}
}

func doJSONReq(mux *http.ServeMux, method string, path string, body any) *httptest.ResponseRecorder {
	return doJSONReqWithSubject(mux, method, path, body, &authz.SubjectContext{
		ID: "dev-alice", TenantID: "tenant-alpha", GroupMemberships: []string{"payments-team"},
	})
}

func doJSONReqWithSubject(mux *http.ServeMux, method string, path string, body any, sub *authz.SubjectContext) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-tenant-id", "tenant-alpha")
	req.Header.Set("x-user-id", "dev-alice")
	req.Header.Set("Idempotency-Key", "idem-"+path)
	if sub != nil {
		req = req.WithContext(context.WithValue(req.Context(), middleware.SubjectContextKey, sub))
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func toDTOEvidence(e contracts.GoldenPathEvidence) contracts.GoldenPathEvidenceDTO {
	return contracts.GoldenPathEvidenceDTO{
		RunAsNonRoot: e.RunAsNonRoot, AllowPrivEscalation: e.AllowPrivEscalation,
		CapabilitiesDroppedAll: e.CapabilitiesDroppedAll, SeccompRuntimeDefault: e.SeccompRuntimeDefault,
		ReadOnlyRootFS: e.ReadOnlyRootFS, ExplicitWritableMounts: e.ExplicitWritableMounts,
		BaseImagePinnedDigest: e.BaseImagePinnedDigest, ImagePullPolicy: e.ImagePullPolicy,
		CIPipelineStages: e.CIPipelineStages, HasCanaryRollout: e.HasCanaryRollout,
		HasAnalysisTemplate: e.HasAnalysisTemplate, HasResourceRequests: e.HasResourceRequests,
		HasResourceLimits: e.HasResourceLimits, HasGovernanceLabels: e.HasGovernanceLabels,
		HasAutoscaler: e.HasAutoscaler, StaticReplicasPresent: e.StaticReplicasPresent,
		HasPDB: e.HasPDB, PDBUnhealthyPolicy: e.PDBUnhealthyPolicy,
		HasNetworkPolicyAllow: e.HasNetworkPolicyAllow, HasEnvoyOrWasmFilter: e.HasEnvoyOrWasmFilter,
		HasHealthProbes: e.HasHealthProbes, SecretRefsOnly: e.SecretRefsOnly,
		SecretMechanism: string(e.SecretMechanism), HasTelemetryWired: e.HasTelemetryWired,
		HasSLOsAndAlerts: e.HasSLOsAndAlerts, HasRunbookLink: e.HasRunbookLink,
		HasOwnershipMetadata: e.HasOwnershipMetadata, HasBranchProtection: e.HasBranchProtection,
		HasCodeownersLineage: e.HasCodeownersLineage,
	}
}

func buildPublishDTO() contracts.PublishTemplateRequestDTO {
	in := compliantTemplateInput()
	return contracts.PublishTemplateRequestDTO{
		TenantID: in.TenantID, TemplateID: in.TemplateID, Name: in.Name, Runtime: in.Runtime,
		Variant: string(in.Variant), SemVer: in.SemVer, CommitSHA: in.CommitSHA,
		TagSignature: in.TagSignature, SignedByKeyID: in.SignedByKeyID,
		ReviewedByPlatform: true, ReviewedBySecurity: true, OwnerGroup: in.OwnerGroup,
		AllowedGroups: in.AllowedGroups, RepoURL: in.RepoURL, OwnedPaths: in.OwnedPaths,
		TemplateFiles: []contracts.RenderedFileDTO{{Path: "README.md", Content: "# {{.serviceName}}"}},
		ParameterSchema: []contracts.ParameterSpecDTO{
			{Key: "serviceName", Type: "STRING", Required: true, AllowlistRegex: `^[a-z0-9-]+$`, MaxLength: 63},
			{Key: "ownerGroup", Type: "STRING", Required: true, AllowlistRegex: `^[a-z0-9-]+$`, MaxLength: 64},
		},
		Fixtures: []contracts.TemplateFixtureDTO{{
			Variant: "STATELESS",
			Answers: []contracts.TemplateAnswerDTO{{Key: "serviceName", Value: "fixture"}, {Key: "ownerGroup", Value: "platform-team"}},
		}},
		PolicySHA: in.PolicySHA, SecretScanClean: true, SandboxBuildPassed: true,
		GoldenPathEvidence: toDTOEvidence(in.GoldenPathEvidence),
	}
}

func buildInstantiateDTO(svcName string) contracts.InstantiateTemplateRequestDTO {
	return contracts.InstantiateTemplateRequestDTO{
		TenantID: "tenant-alpha", ServiceName: svcName, Namespace: svcName + "-prod",
		OwnerGroup: "payments-team", CostCenter: "cc-101", Environment: "prod",
		ImageRef: "registry.internal/app@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		Answers:  []contracts.TemplateAnswerDTO{{Key: "serviceName", Value: svcName}, {Key: "ownerGroup", Value: "payments-team"}},
	}
}
