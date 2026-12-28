package db_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	_ "github.com/lib/pq"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"internal-developer-platform/src/infra/db"
)

func TestOutboxRowKeepsTheTraceOfItsTransaction(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	otel.SetTextMapPropagator(propagation.TraceContext{})
	pool, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Close() }()
	ctx, span := sdktrace.NewTracerProvider().Tracer(t.Name()).Start(context.Background(), t.Name())
	defer span.End()
	tenant := "trace-" + span.SpanContext().TraceID().String()
	tx, err := db.BeginFeatureTx(ctx, pool, db.FeatureTxScope{Schema: "image_security", Role: "svc_image_security", TenantID: tenant})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, `INSERT INTO image_security.tenant_ref (tenant_id) VALUES ($1)`, tenant); err != nil {
		t.Fatal(err)
	}
	var headers string
	err = tx.QueryRowContext(ctx, `INSERT INTO image_security.outbox (tenant_id, id, aggregate_type, aggregate_id, event_type, schema_version, payload_json)
		VALUES ($1, gen_random_uuid(), 'scan', $1, 'trace.test.v1', 'v1', '{}') RETURNING headers::text`, tenant).Scan(&headers)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(headers, span.SpanContext().TraceID().String()) {
		t.Fatalf("headers lost the trace: %s", headers)
	}
}
