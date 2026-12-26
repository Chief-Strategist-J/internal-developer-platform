package adapters

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"internal-developer-platform/src/shared/errors"
)

func TestMissingActivePolicyIsNotASpanError(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	pool, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Close() }()
	spans := tracetest.NewSpanRecorder()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	_, err = NewPostgresPlatformRegimeRepositoryAdapter(pool).GetActive(ctx, "tenant-without-policy")

	if !errors.IsNotFoundError(err) {
		t.Fatalf("want not found, got %v", err)
	}
	if len(spans.Ended()) == 0 {
		t.Fatal("no spans recorded")
	}
	for _, span := range spans.Ended() {
		if span.Status().Code == codes.Error {
			t.Fatalf("span %s marked as error: %s", span.Name(), span.Status().Description)
		}
	}
}
