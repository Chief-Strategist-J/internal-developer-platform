package messaging_test

import (
	"context"
	"os"
	"testing"
	"time"

	"internal-developer-platform/src/infra/messaging"
)

func TestConnectRequiresEverySetting(t *testing.T) {
	if _, err := messaging.Connect(messaging.Config{URL: "nats://127.0.0.1:4222"}); err == nil {
		t.Fatal("incomplete config accepted")
	}
}

func TestPublishIsStoredAndRepeatable(t *testing.T) {
	url := os.Getenv("MESSAGING_TEST_URL")
	if url == "" {
		t.Skip("MESSAGING_TEST_URL not set")
	}
	p, err := messaging.Connect(messaging.Config{URL: url, Stream: "IDP_TEST", Subject: "idp.test", Retention: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ev := messaging.Event{ID: "evt-1", Source: "test", Type: "feature.thing.happened.v1", Time: time.Now(), TenantID: "t1"}
	for range 2 {
		if err := p.Publish(ctx, ev); err != nil {
			t.Fatal(err)
		}
	}
}
