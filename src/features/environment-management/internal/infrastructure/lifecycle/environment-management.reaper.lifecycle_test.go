package lifecycle

import (
	"database/sql"
	"os"
	"strconv"
	"testing"
	"time"

	_ "github.com/lib/pq"

	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/environment-management/internal/service"
	"internal-developer-platform/src/infra/db"
)

func reaperOver(conn *sql.DB) *PreviewReaperLifecycle {
	svc := service.NewEnvironmentRegistryService(adapters.NewPostgresRegistryAdapter(conn))
	return NewPreviewReaperLifecycle(svc, time.Minute)
}

func TestReaperTearsDownNamespaceOfMissingPreview(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	conn, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatalf("sql.Open failed: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	missing := "missing-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	if !reaperOver(conn).shouldTeardownPreviewNS(db.WithPlatformScope(t.Context()), missing) {
		t.Fatal("a preview that does not exist must be torn down")
	}
}
