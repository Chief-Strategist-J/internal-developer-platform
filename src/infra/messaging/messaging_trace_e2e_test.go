package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/XSAM/otelsql"

	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/infra/observability/tempotest"
)

const probeType = "probe.trace.checked.v1"

func TestTraceContinuesThroughOutboxRelayAndBroker(t *testing.T) {
	env := tempotest.Env(t, os.Getenv, "OTEL_EXPORTER_OTLP_ENDPOINT", "TEMPO_URL", "DATABASE_URL", "MESSAGING_URL")
	_, shutdown, err := observability.InitTracer("tracing-contract-e2e", env[0])
	if err != nil {
		t.Fatal(err)
	}
	pool, err := otelsql.Open("postgres", env[2])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Close() }()

	run := fmt.Sprint(time.Now().UnixNano())
	broker, err := Connect(Config{URL: env[3], Stream: "TRACE_E2E_" + run, Subject: "trace.e2e." + run, Retention: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	defer broker.Close()
	defer func() { _ = broker.js.DeleteStream(ctx, "TRACE_E2E_"+run) }()

	carrier := map[string]string{}
	var traceID, appendID string
	_ = instrument.Span(ctx, "e2e.outbox.append", func(ctx context.Context) error {
		instrument.InjectMap(ctx, carrier)
		traceID, appendID = instrument.TraceID(ctx), instrument.SpanID(ctx)
		return nil
	})
	headers, _ := json.Marshal(carrier)
	ConfigureRelay(RelaySettings{Interval: time.Second, Batch: 50})
	relay := NewOutboxRelay(pool, broker, Outbox{
		Source: "probe", ReadScope: "SELECT 1", ResetScope: "SELECT 1",
		Select:      fmt.Sprintf(`SELECT '%s', 'tenant', '%s', 'subject', '{}'::text, now(), '%s'::text LIMIT $1`, run, probeType, headers),
		TenantScope: `SELECT $1::text`, Mark: `SELECT $1::text, $2::text`,
	})
	relay.exclusive = db.NewExclusive(pool, relay.Name())
	relay.tick(ctx)

	handled := make(chan struct{}, 1)
	stop, err := broker.Consume(ctx, Subscription{Durable: "trace-" + run, Filter: probeType, Policy: RetryPolicy{
		MaxAttempts: 1, InitialInterval: time.Second, Multiplier: 1, Deadline: time.Minute, DeadLetterSubject: "trace.e2e." + run + ".dead",
	}}, func(context.Context, Event) error { handled <- struct{}{}; return nil })
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-handled:
	case <-time.After(time.Minute):
		t.Fatal("event never reached the consumer")
	}
	stop()
	if err := shutdown(ctx); err != nil {
		t.Fatal(err)
	}

	spans := tempotest.Trace(t, env[1], traceID, "e2e.outbox.append", "publish "+probeType, "process "+probeType)
	publish, process := spans["publish "+probeType], spans["process "+probeType]
	if publish.ParentID != appendID || publish.Kind != "SPAN_KIND_PRODUCER" {
		t.Errorf("publish parent %s kind %s, want parent %s", publish.ParentID, publish.Kind, appendID)
	}
	if process.ParentID != publish.ID || process.Kind != "SPAN_KIND_CONSUMER" {
		t.Errorf("process parent %s kind %s, want parent %s", process.ParentID, process.Kind, publish.ID)
	}
	for name, s := range spans {
		if s.Attrs["code.file.path"] == "" || s.Attrs["code.line.number"] == "" {
			t.Errorf("%s has no code location", name)
		}
	}
}
