/*
ALGORITHM & ARCHITECTURE BLUEPRINT: NATS JETSTREAM EVENT PUBLISHER (H-85 outbox transport)

 1. Role:
    - Publishes one outbox event as a CloudEvents 1.0 JSON message and returns only after the broker stored it.
 2. Invariants:
    - The event id is the broker message id, so a relay retry after a lost ack is deduplicated.
    - A broker that is down fails the publish; the event stays in the outbox.
    - Zero inline comments below this header.
*/
package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

type Config struct {
	URL       string
	Stream    string
	Subject   string
	Retention time.Duration
}

type Event struct {
	SpecVersion string    `json:"specversion"`
	ID          string    `json:"id"`
	Source      string    `json:"source"`
	Type        string    `json:"type"`
	Subject     string    `json:"subject,omitempty"`
	Time        time.Time `json:"time"`
	TenantID    string    `json:"tenantid"`
	Traceparent string    `json:"traceparent,omitempty"`
	ContentType string    `json:"datacontenttype"`
	Data        any       `json:"data"`
	carrier     map[string]string
}

type Publisher struct {
	conn   *nats.Conn
	js     jetstream.JetStream
	cfg    Config
	stream atomic.Bool
}

func Connect(cfg Config) (*Publisher, error) {
	if cfg.URL == "" || cfg.Stream == "" || cfg.Subject == "" || cfg.Retention <= 0 {
		return nil, fmt.Errorf("messaging requires url, stream, subject and retention")
	}
	conn, err := nats.Connect(cfg.URL, nats.RetryOnFailedConnect(true), nats.MaxReconnects(-1))
	if err != nil {
		return nil, fmt.Errorf("connect to broker: %w", err)
	}
	js, err := jetstream.New(conn)
	if err != nil {
		conn.Close()
		return nil, err
	}
	return &Publisher{conn: conn, js: js, cfg: cfg}, nil
}

func (p *Publisher) ensureStream(ctx context.Context) error {
	if p.stream.Load() {
		return nil
	}
	_, err := p.js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name: p.cfg.Stream, Subjects: []string{p.cfg.Subject + ".>"}, MaxAge: p.cfg.Retention, Storage: jetstream.FileStorage,
	})
	if err == nil {
		p.stream.Store(true)
	}
	return err
}

func (p *Publisher) Publish(ctx context.Context, ev Event) error {
	ev.SpecVersion, ev.ContentType = "1.0", "application/json"
	body, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	if err = p.ensureStream(ctx); err != nil {
		return fmt.Errorf("ensure stream: %w", err)
	}
	if _, err = p.js.Publish(ctx, p.cfg.Subject+"."+ev.Type, body, jetstream.WithMsgID(ev.ID)); err != nil {
		p.stream.Store(false)
		return fmt.Errorf("publish event: %w", err)
	}
	return nil
}

func (p *Publisher) PublishTraced(ctx context.Context, ev Event) error {
	ev.carrier = map[string]string{headerTraceparent: ev.Traceparent}
	return publishTraced(ctx, ev, p.Publish)
}

func (p *Publisher) Close() { p.conn.Close() }
