package tests

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/shared/errors"
)

func openDatabase(t *testing.T) *sql.DB {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", url)
	if err == nil {
		err = db.Ping()
	}
	if err != nil {
		t.Skipf("database unreachable: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func unique(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}

type scannerDouble struct {
	cves    map[string][]contracts.VulnerabilityItem
	secrets map[string][]contracts.EmbeddedSecretFinding
	sboms   map[string]contracts.SBOMAttestation
}

func newScannerDouble() *scannerDouble {
	return &scannerDouble{
		cves:    map[string][]contracts.VulnerabilityItem{},
		secrets: map[string][]contracts.EmbeddedSecretFinding{},
		sboms:   map[string]contracts.SBOMAttestation{},
	}
}

func (s *scannerDouble) SetImageCVEs(digest string, items []contracts.VulnerabilityItem) {
	s.cves[digest] = items
}

func (s *scannerDouble) SetImageSBOM(digest string, sbom contracts.SBOMAttestation) {
	s.sboms[digest] = sbom
}

func (s *scannerDouble) ScanImage(_ context.Context, _ string, digest string) ([]contracts.VulnerabilityItem, []contracts.EmbeddedSecretFinding, error) {
	return s.cves[digest], s.secrets[digest], nil
}

func (s *scannerDouble) GetSBOMAttestation(_ context.Context, digest string) (*contracts.SBOMAttestation, error) {
	sbom, ok := s.sboms[digest]
	if !ok {
		return nil, errors.NewNotFoundError("SBOM attestation not found for digest")
	}
	return &sbom, nil
}
