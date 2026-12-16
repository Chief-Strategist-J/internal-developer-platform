package app

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	platformaudittrail "internal-developer-platform/src/features/platform-audit-trail"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/messaging"
)

func auditTestConfig(t *testing.T) config.MessagingConfig {
	url, name := os.Getenv("NATS_URL"), fmt.Sprintf("audittest%d", time.Now().UnixNano())
	if url == "" {
		t.Skip("NATS_URL not set")
	}
	return config.MessagingConfig{
		URL: url, Stream: name, Subject: name, RetentionHours: 1, MaxAttempts: 2, InitialIntervalMs: 100,
		BackoffMultiplier: 2, ProcessingDeadlineSecs: 10, DeadLetterSubject: name + ".dlq",
	}
}

func auditTestStream(t *testing.T, cfg config.MessagingConfig) jetstream.Stream {
	conn, err := nats.Connect(cfg.URL)
	if err != nil {
		t.Fatal(err)
	}
	js, err := jetstream.New(conn)
	if err != nil {
		t.Fatal(err)
	}
	stream, err := js.CreateStream(context.Background(), jetstream.StreamConfig{Name: cfg.Stream, Subjects: []string{cfg.Subject + ".>"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = js.DeleteStream(context.Background(), cfg.Stream)
		conn.Close()
	})
	return stream
}

func startAuditConsumer(t *testing.T, db *sql.DB, broker *messaging.Publisher, cfg config.MessagingConfig) {
	module := platformaudittrail.BuildModule(platformaudittrail.ModuleDeps{DB: db, Events: auditEvents(broker, cfg)})
	for _, lifecycle := range module.Lifecycles() {
		if lifecycle.Name() != "platform-audit-trail.event-consumer" {
			continue
		}
		if err := lifecycle.Start(context.Background()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = lifecycle.Stop(context.Background()) })
		return
	}
	t.Fatal("event consumer lifecycle not built")
}

func countRows(t *testing.T, db *sql.DB, table, tenant string) int {
	var n int
	if err := db.QueryRow("SELECT count(*) FROM platform_audit_trail."+table+" WHERE tenant_id = $1", tenant).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAuditConsumerAppliesOnceAndDeadLettersInvalid(t *testing.T) {
	cfg := auditTestConfig(t)
	db, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if err != nil || db.Ping() != nil {
		t.Skip("DATABASE_URL not reachable")
	}
	stream := auditTestStream(t, cfg)
	broker, err := connectBroker(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(broker.Close)
	tenant := cfg.Stream
	good := messaging.Event{ID: "evt-" + tenant, Source: "secrets-management", Type: "secrets-management.audit.secret_created.v1", Time: time.Now().UTC(), TenantID: tenant, Data: map[string]string{}}
	bad := good
	bad.ID, bad.TenantID = "bad-"+tenant, ""
	for _, ev := range []messaging.Event{good, bad} {
		if err = broker.Publish(context.Background(), ev); err != nil {
			t.Fatal(err)
		}
	}
	startAuditConsumer(t, db, broker, cfg)
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if _, err = stream.GetLastMsgForSubject(context.Background(), cfg.DeadLetterSubject); err == nil && countRows(t, db, "processed_events", tenant) == 1 {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("invalid event never reached the dead-letter subject: %v", err)
	}
	if rows, seen := countRows(t, db, "audit_outbox", tenant), countRows(t, db, "processed_events", tenant); rows != 1 || seen != 1 {
		t.Fatalf("want 1 audit row and 1 inbox row, got %d and %d", rows, seen)
	}
	if replayed, replayErr := broker.ReplayDeadLetters(context.Background(), cfg.DeadLetterSubject); replayErr != nil || replayed != 1 {
		t.Fatalf("want 1 replayed dead letter, got %d (%v)", replayed, replayErr)
	}
}
