/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL COMMITS & WORKFLOWS REST E2E TESTS (5.D, 5.E, 5.F)

 1. Role:
    - End-to-end verification of Commit Explorer (5.D), CI/CD Explorer (5.E), CI/CD Actions (5.F), RBAC ActionExecute,
    Idempotency-Key ledger transitions, typed workflow_dispatch YAML validation, 64-bit string serialization,
    302 redirect credential stripping, secret scrubbing in logs, I-147 oversize/zip-bomb protection, H-31 error mapping,
    ci_runs correlation on cancel, and outbox audit emission.
 2. Invariants:
    - Zero external network calls (local httptest GitHub + CDN servers only); zero mid-function comments below this header.
*/
package tests

import (
	"archive/zip"
	"bytes"

	"database/sql"

	"net/http"

	"sync"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/source-control-integration/internal/service"
)

const (
	testCommitSHA        = "abcdef1234567890abcdef1234567890abcdef12"
	testWorkflowID       = "9007199254740993"
	testInactiveWfID     = "9007199254740998"
	testRunID            = "9007199254740994"
	testJobID            = "9007199254740995"
	testArtifactID       = "9007199254740996"
	testArtifactSize     = int64(9007199254740997)
	testRunNumber        = int64(9007199254740999)
	testValidWorkflowYML = "name: Deploy\non:\n  workflow_dispatch:\n    inputs:\n      env:\n        type: choice\n        required: true\n        options:\n          - staging\n          - prod\n      dry_run:\n        type: boolean\n        default: false\n      replicas:\n        type: number\n        default: 2\n      note:\n        type: string\n        required: false\njobs:\n  run:\n    runs-on: ubuntu-latest\n    steps:\n      - run: echo ok\n"
)

type explorerServerState struct {
	mu                 sync.Mutex
	cdnHost            string
	oversizeDiff       bool
	zipBombLogs        bool
	rerunStatus        int
	cancelStatus       int
	dispatchStatus     int
	lastCommitsQuery   string
	lastTreePath       string
	contentStatus      int
	contentBody        string
	treeStatus         int
	treeBody           string
	levelBodies        map[string]string
	levelStatus        map[string]int
	levelCalls         int
	rerunCalls         int
	cancelCalls        int
	dispatchCalls      int
	cdnReceivedAuthHdr bool
}

type explorerFixture struct {
	mux     *http.ServeMux
	repo    *adapters.PostgresAdapter
	pool    *sql.DB
	tenant  string
	svc     *service.SourceControlService
	cfg     contracts.Config
	state   *explorerServerState
	repoID  string
	baseURL string
}

func buildTestZipArchive(entries map[string]string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range entries {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(content))
	}
	_ = zw.Close()
	return buf.Bytes()
}
