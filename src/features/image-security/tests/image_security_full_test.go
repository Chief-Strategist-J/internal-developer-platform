/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY FULL SUITE (V.3 role 14)

 1. Purpose:
    - Verifies architecture invariants (no inline comments, no cross-feature imports),
    HTTP scanner failure injection (I-146 redirect block, I-147 4 MiB cap, I-15 kill switch),
    REST API endpoints, and live PostgreSQL persistence/RLS when DATABASE_URL is present.
*/
package tests

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"go/parser"
	"go/token"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"

	imagesecurity "internal-developer-platform/src/features/image-security"
	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/features/image-security/internal/infrastructure/adapters"
)

const testDigest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestImageSecurityArchitecture_NoInlineCommentsOrCrossFeatureImports(t *testing.T) {
	err := filepath.Walk("..", func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil || info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return walkErr
		}
		fset := token.NewFileSet()
		file, pErr := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if pErr != nil {
			t.Fatalf("parse %s: %v", path, pErr)
		}
		for _, imp := range file.Imports {
			v := strings.Trim(imp.Path.Value, `"`)
			if strings.HasPrefix(v, "internal-developer-platform/src/features/") && !strings.HasPrefix(v, "internal-developer-platform/src/features/image-security") {
				t.Errorf("G-02 cross-feature import in %s: %s", path, v)
			}
		}
		for _, cg := range file.Comments {
			if fset.Position(cg.Pos()).Line > fset.Position(file.Package).Line {
				t.Errorf("C-01 inline comment in %s:%d", path, fset.Position(cg.Pos()).Line)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk failed: %v", err)
	}
}

func TestImageSecurityHTTPScanner_FailureInjectionAndKillSwitch(t *testing.T) {
	redirectSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://evil.example.com/steal", http.StatusFound)
	}))
	defer redirectSrv.Close()

	adapter := adapters.NewHTTPScannerAdapter(redirectSrv.URL, 2*time.Second)
	if _, _, err := adapter.ScanImage(context.Background(), "repo/app", testDigest); err == nil {
		t.Fatal("expected HTTP redirect to be blocked per I-146")
	}

	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v1/scans") {
			_, _ = w.Write([]byte(`{"vulnerabilities":[],"secrets":[]}`))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/v1/attestations:verify") {
			_, _ = w.Write([]byte(`{"verified":true,"keyId":"cosign-k1"}`))
			return
		}
		_, _ = w.Write([]byte(`{"format":"spdx","signature":"sig","signerKeyId":"k1","packageCount":12}`))
	}))
	defer okSrv.Close()

	okAdapter := adapters.NewHTTPScannerAdapter(okSrv.URL, 2*time.Second)
	ver, err := okAdapter.VerifyImageAttestation(context.Background(), "repo/app", testDigest)
	if err != nil || !ver.Verified {
		t.Fatalf("expected verified attestation, got ver=%+v err=%v", ver, err)
	}

	okAdapter.SetDisabled(true)
	if _, _, err := okAdapter.ScanImage(context.Background(), "repo/app", testDigest); err == nil {
		t.Fatal("expected disabled scanner to fail closed per I-15")
	}
}

func TestImageSecurityREST_AssessWaiversAndInventory(t *testing.T) {
	scanner := adapters.NewMemoryImageScannerAdapter()
	scanner.SetImageSBOM(testDigest, contracts.SBOMAttestation{
		Format:       "spdx",
		Signature:    "sig-ok",
		SignerKeyID:  "cosign-k1",
		GeneratedAt:  time.Now().UTC(),
		PackageCount: 10,
	})
	mod := imagesecurity.BuildModule(imagesecurity.ModuleDeps{Scanner: scanner})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)

	waiverBody := map[string]any{
		"tenantId":    "tenant-1",
		"imageDigest": testDigest,
		"waiver": map[string]any{
			"cveId":                "CVE-2026-0001",
			"approvedBy":           "sec-lead",
			"reason":               "false positive in static binary",
			"compensatingControls": "distroless networkpolicy",
			"expiresAt":            time.Now().UTC().Add(24 * time.Hour),
		},
	}
	rawWaiver, _ := json.Marshal(waiverBody)
	wRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(wRec, httptest.NewRequest(http.MethodPost, "/api/v1/image-security/waivers", bytes.NewReader(rawWaiver)))
	if wRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 for waiver, got %d body=%s", wRec.Code, wRec.Body.String())
	}

	invBody := map[string]any{
		"tenantId":     "tenant-1",
		"clusterId":    "gke-prod-1",
		"namespace":    "payments",
		"workloadName": "checkout-api",
		"slot":         "CONTAINER",
		"imageDigest":  testDigest,
	}
	rawInv, _ := json.Marshal(invBody)
	invPost := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(invPost, httptest.NewRequest(http.MethodPost, "/api/v1/image-security/inventory", bytes.NewReader(rawInv)))
	if invPost.Code != http.StatusCreated {
		t.Fatalf("expected 201 for inventory post, got %d body=%s", invPost.Code, invPost.Body.String())
	}

	invGet := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(invGet, httptest.NewRequest(http.MethodGet, "/api/v1/image-security/inventory?tenantId=tenant-1", nil))
	if invGet.Code != http.StatusOK || !strings.Contains(invGet.Body.String(), "checkout-api") {
		t.Fatalf("expected inventory list with checkout-api, got %d body=%s", invGet.Code, invGet.Body.String())
	}
}

func TestImageSecurityPostgres_LiveSchemaAndRLS(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		if os.Getenv("IMAGE_SECURITY_REQUIRE_DB") == "1" {
			t.Fatal("DATABASE_URL required when IMAGE_SECURITY_REQUIRE_DB=1")
		}
		t.Skip("DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = db.Close() }()
	if err := db.Ping(); err != nil {
		if os.Getenv("IMAGE_SECURITY_REQUIRE_DB") == "1" {
			t.Fatalf("db ping failed: %v", err)
		}
		t.Skipf("db unreachable: %v", err)
	}

	repo := adapters.NewPostgresRepositoryAdapter(db)
	ctx := context.Background()
	waiver := contracts.SecurityExceptionWaiver{
		ExceptionID:  "waiv-pg-01",
		CVEID:        "CVE-2026-9999",
		ApprovedBy:   "sec-lead",
		Reason:       "mitigated",
		Compensating: "network policy",
		ExpiresAt:    time.Now().UTC().Add(24 * time.Hour),
	}
	if err := repo.SaveWaiver(ctx, "tenant-pg", testDigest, waiver); err != nil {
		t.Fatalf("SaveWaiver failed: %v", err)
	}
	got, err := repo.GetActiveWaiver(ctx, "tenant-pg", testDigest, "CVE-2026-9999")
	if err != nil || got == nil || got.ApprovedBy != "sec-lead" {
		t.Fatalf("GetActiveWaiver failed: got=%+v err=%v", got, err)
	}
	otherTenant, err := repo.GetActiveWaiver(ctx, "tenant-other", testDigest, "CVE-2026-9999")
	if err != nil || otherTenant != nil {
		t.Fatalf("expected RLS tenant isolation, got=%+v err=%v", otherTenant, err)
	}
}

func TestImageSecurityGameDay_Section10AndDisclosureInventory(t *testing.T) {
	scanner := adapters.NewMemoryImageScannerAdapter()
	scanner.SetImageSBOM(testDigest, contracts.SBOMAttestation{
		Format:       "spdx",
		Signature:    "sig-ok",
		SignerKeyID:  "cosign-k1",
		GeneratedAt:  time.Now().UTC(),
		PackageCount: 10,
	})
	mod := imagesecurity.BuildModule(imagesecurity.ModuleDeps{Scanner: scanner})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)

	invBody, _ := json.Marshal(map[string]any{
		"tenantId":     "tenant-gd",
		"clusterId":    "gke-prod-1",
		"namespace":    "edge",
		"workloadName": "ingress-proxy",
		"slot":         "NATIVE_SIDECAR",
		"imageDigest":  testDigest,
	})
	invRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(invRec, httptest.NewRequest(http.MethodPost, "/api/v1/image-security/inventory", bytes.NewReader(invBody)))
	if invRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 for inventory, got %d", invRec.Code)
	}

	byDigestRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(byDigestRec, httptest.NewRequest(http.MethodGet, "/api/v1/image-security/inventory:by-digest?tenantId=tenant-gd&digest="+testDigest, nil))
	if byDigestRec.Code != http.StatusOK || !strings.Contains(byDigestRec.Body.String(), "ingress-proxy") {
		t.Fatalf("expected RB-I1 disclosure-to-inventory match for ingress-proxy, got %d body=%s", byDigestRec.Code, byDigestRec.Body.String())
	}

	unattestedSlotCmd, _ := json.Marshal(contracts.ImageScanCommand{
		TenantID:        "tenant-gd",
		Namespace:       "prod",
		ImageRepository: "us-docker.pkg.dev/org/app",
		ImageDigest:     testDigest,
		PodSlots: []contracts.PodSlotImageRef{
			{Slot: contracts.SlotInitContainer, ImageName: "init-db", ImageDigest: testDigest, Attested: false},
		},
	})
	assessRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(assessRec, httptest.NewRequest(http.MethodPost, "/api/v1/image-security/scans:assess", bytes.NewReader(unattestedSlotCmd)))
	if assessRec.Code != http.StatusUnprocessableEntity || !strings.Contains(assessRec.Body.String(), "A01") {
		t.Fatalf("expected 422 A01 block for unattested initContainer, got %d body=%s", assessRec.Code, assessRec.Body.String())
	}

	for _, lc := range mod.Lifecycles() {
		runCtx, cancel := context.WithCancel(context.Background())
		if err := lc.Start(runCtx); err != nil {
			t.Fatalf("lifecycle start failed: %v", err)
		}
		cancel()
		if err := lc.Stop(context.Background()); err != nil {
			t.Fatalf("lifecycle stop failed: %v", err)
		}
	}
}

func TestImageSecurity_VEXQuarantineAndRescan(t *testing.T) {
	scanner := adapters.NewMemoryImageScannerAdapter()
	mod := imagesecurity.BuildModule(imagesecurity.ModuleDeps{Scanner: scanner})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)

	digest := "sha256:" + strings.Repeat("b", 64)
	vexPayload, _ := json.Marshal(map[string]any{
		"tenantId": "t1",
		"vex": contracts.VEXStatement{
			CVEID:         "CVE-2026-9999",
			TargetDigest:  digest,
			Status:        "not_affected",
			Justification: "vulnerable_code_not_in_execute_path",
			ApprovedBy:    "secops",
			ExpiresAt:     time.Now().UTC().Add(24 * time.Hour),
		},
	})
	vexRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(vexRec, httptest.NewRequest(http.MethodPost, "/api/v1/image-security/vex", bytes.NewReader(vexPayload)))
	if vexRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 for VEX create, got %d body=%s", vexRec.Code, vexRec.Body.String())
	}

	quarPayload, _ := json.Marshal(map[string]any{
		"tenantId":    "t1",
		"imageDigest": digest,
		"reason":      "compromised upstream package",
		"playbookRef": "RB-I1",
		"revokedBy":   "secops",
	})
	quarRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(quarRec, httptest.NewRequest(http.MethodPost, "/api/v1/image-security/quarantine", bytes.NewReader(quarPayload)))
	if quarRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for quarantine, got %d body=%s", quarRec.Code, quarRec.Body.String())
	}

	assessBody, _ := json.Marshal(contracts.ImageScanCommand{
		TenantID:        "t1",
		Namespace:       "dev",
		ImageRepository: "ghcr.io/scaibu/demo",
		ImageDigest:     digest,
	})
	assessRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(assessRec, httptest.NewRequest(http.MethodPost, "/api/v1/image-security/scans:assess", bytes.NewReader(assessBody)))
	if assessRec.Code != http.StatusUnprocessableEntity || !strings.Contains(assessRec.Body.String(), "RB-I1") {
		t.Fatalf("expected 422 RB-I1 quarantine block, got %d body=%s", assessRec.Code, assessRec.Body.String())
	}

	rescanRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(rescanRec, httptest.NewRequest(http.MethodPost, "/api/v1/image-security/rescans:trigger?tenantId=t1", nil))
	if rescanRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for rescan trigger, got %d body=%s", rescanRec.Code, rescanRec.Body.String())
	}

	prioUBreachBody, _ := json.Marshal(contracts.ImageScanCommand{
		TenantID:              "t1",
		Namespace:             "dev",
		ImageRepository:       "ghcr.io/scaibu/demo",
		ImageDigest:           "sha256:" + strings.Repeat("c", 64),
		UnknownTriageSLAHours: 24,
		Vulnerabilities: []contracts.VulnerabilityItem{
			{
				CVEID:       "CVE-2026-0000",
				PackageName: "unknown-lib",
				DetectedAt:  time.Now().UTC().Add(-72 * time.Hour),
			},
		},
	})
	prioURec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(prioURec, httptest.NewRequest(http.MethodPost, "/api/v1/image-security/scans:assess", bytes.NewReader(prioUBreachBody)))
	if prioURec.Code != http.StatusUnprocessableEntity || !strings.Contains(prioURec.Body.String(), "D04") {
		t.Fatalf("expected 422 D04 PRIO-U SLA block, got %d body=%s", prioURec.Code, prioURec.Body.String())
	}

	prio0WaiverBody, _ := json.Marshal(map[string]any{
		"tenantId":    "t1",
		"imageDigest": digest,
		"waiver": contracts.SecurityExceptionWaiver{
			CVEID:        "CVE-2026-BACKDOOR",
			ApprovedBy:   "secops",
			Compensating: "none",
			ExpiresAt:    time.Now().UTC().Add(24 * time.Hour),
		},
	})
	waiverRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(waiverRec, httptest.NewRequest(http.MethodPost, "/api/v1/image-security/waivers", bytes.NewReader(prio0WaiverBody)))
	if waiverRec.Code != http.StatusBadRequest || !strings.Contains(waiverRec.Body.String(), "PRIO-0") {
		t.Fatalf("expected 400 PRIO-0 waiver block, got %d body=%s", waiverRec.Code, waiverRec.Body.String())
	}

	backendsRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(backendsRec, httptest.NewRequest(http.MethodGet, "/api/v1/image-security/backends", nil))
	if backendsRec.Code != http.StatusOK || !strings.Contains(backendsRec.Body.String(), "self-hosted") {
		t.Fatalf("expected 200 backends status, got %d body=%s", backendsRec.Code, backendsRec.Body.String())
	}

	shBody, _ := json.Marshal(contracts.ImageScanCommand{
		TenantID:        "t1",
		Namespace:       "dev",
		ImageRepository: "ghcr.io/scaibu/demo",
		ImageDigest:     "sha256:" + strings.Repeat("d", 64),
	})
	shRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(shRec, httptest.NewRequest(http.MethodPost, "/api/v1/image-security/scans:self-hosted", bytes.NewReader(shBody)))
	if shRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for self-hosted assess, got %d body=%s", shRec.Code, shRec.Body.String())
	}

	gcpRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(gcpRec, httptest.NewRequest(http.MethodPost, "/api/v1/image-security/scans:cloud-gcp", bytes.NewReader(shBody)))
	if gcpRec.Code != http.StatusServiceUnavailable || !strings.Contains(gcpRec.Body.String(), "GCP Artifact Analysis") {
		t.Fatalf("expected 503 fail-closed when GCP backend unconfigured, got %d body=%s", gcpRec.Code, gcpRec.Body.String())
	}
}

func TestImageSecurityREST_CloudGCPUnconfiguredIsContract503WithoutConfigDetail(t *testing.T) {
	mod := imagesecurity.BuildModule(imagesecurity.ModuleDeps{Scanner: adapters.NewMemoryImageScannerAdapter()})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)
	body := `{"tenantId":"tenant-1","namespace":"payments","imageRepository":"registry.example/app:1","imageDigest":"` + testDigest + `"}`
	rec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/image-security/scans:cloud-gcp", strings.NewReader(body)))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("an unconfigured cloud backend must fail closed with 503, got %d body=%s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Retry-After") == "" || !strings.Contains(rec.Header().Get("Content-Type"), "application/problem+json") {
		t.Fatalf("a 503 needs Retry-After and a problem+json body: %v", rec.Header())
	}
	var problem struct {
		Code   string `json:"code"`
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil || problem.Code != "DEPENDENCY_UNAVAILABLE" {
		t.Fatalf("expected DEPENDENCY_UNAVAILABLE problem, got %q err=%v", rec.Body.String(), err)
	}
	if !strings.Contains(problem.Detail, "GCP Artifact Analysis") || !strings.Contains(problem.Detail, "fail-closed") {
		t.Fatalf("the client must be told which backend blocked the scan and that it failed closed: %q", problem.Detail)
	}
	if strings.Contains(rec.Body.String(), "image_security.") || strings.Contains(rec.Body.String(), "gcp_") {
		t.Fatalf("config key names belong in logs, not in the client response: %s", rec.Body.String())
	}
}
