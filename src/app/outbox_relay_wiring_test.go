package app

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"

	costallocation "internal-developer-platform/src/features/cost-allocation"
	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	imagesecurity "internal-developer-platform/src/features/image-security"
	incidentmanagement "internal-developer-platform/src/features/incident-management"
	policyascode "internal-developer-platform/src/features/policy-as-code"
	servicecatalog "internal-developer-platform/src/features/service-catalog"
	"internal-developer-platform/src/infra/messaging"
	"internal-developer-platform/src/shared/kernel"
)

func TestFeatureOutboxRelaysPublishAndMark(t *testing.T) {
	databaseURL, brokerURL := os.Getenv("DATABASE_URL"), os.Getenv("MESSAGING_URL")
	if databaseURL == "" || brokerURL == "" {
		t.Skip("DATABASE_URL and MESSAGING_URL are required")
	}
	pool, err := sql.Open("postgres", databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Close() }()
	run := fmt.Sprint(time.Now().UnixNano())
	messaging.ConfigureRelay(messaging.RelaySettings{Interval: time.Second, Batch: 50})
	broker, err := messaging.Connect(messaging.Config{URL: brokerURL, Stream: "RELAY_WIRING_" + run, Subject: "relay.wiring." + run, Retention: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	defer broker.Close()

	incident, err := incidentmanagement.BuildModule(incidentmanagement.ModuleDeps{DB: pool, Broker: broker})
	if err != nil {
		t.Fatal(err)
	}
	columns := "(tenant_id, id, aggregate_type, aggregate_id, event_type, payload_json, occurred_at) VALUES ($1, $2, 'probe', 'probe', 'probe.relay.wired.v1', '{}', now())"
	uuidColumns := "(tenant_id, id, aggregate_type, aggregate_id, event_type, payload) VALUES ($1, $2::uuid, 'probe', 'probe', 'probe.relay.wired.v1', '{}')"
	cases := []struct {
		table, role, columns string
		lifecycles           []kernel.Lifecycle
	}{
		{"cost_allocation.outbox", "svc_cost_allocation", columns, costallocation.BuildModule(costallocation.ModuleDeps{DB: pool, Broker: broker}).Lifecycles()},
		{"image_security.outbox", "svc_image_security", columns, imagesecurity.BuildModule(imagesecurity.ModuleDeps{DB: pool, Broker: broker}).Lifecycles()},
		{"incident_management.outbox", "svc_incident_management", columns, incident.Lifecycles()},
		{"policy_as_code.outbox", "svc_policy_as_code", uuidColumns, policyascode.BuildModule(policyascode.ModuleDeps{DB: pool, Broker: broker}).Lifecycles()},
		{"service_catalog.outbox", "svc_service_catalog", uuidColumns, servicecatalog.BuildModule(servicecatalog.ModuleDeps{DB: pool, Broker: broker}).Lifecycles()},
		{"deployment_orchestrator.outbox", "svc_deployment_orchestrator", "(tenant_id, id, aggregate_id, event_type, payload) VALUES ($1, $2, 'probe', 'probe.relay.wired.v1', '{}')",
			deploymentorchestrator.BuildModule(deploymentorchestrator.ModuleDeps{DB: pool, Broker: broker}).Lifecycles()},
	}
	ctx := context.Background()
	for _, c := range cases {
		t.Run(c.table, func(t *testing.T) {
			tenant, id := "relay-wiring-"+run, fmt.Sprintf("00000000-0000-4000-8000-%012d", time.Now().UnixNano()%1e12)
			tx, err := pool.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			if _, err = tx.ExecContext(ctx, `SELECT set_config('role', $1, true), set_config('app.current_tenant_id', $2, true)`, c.role, tenant); err != nil {
				t.Fatal(err)
			}
			if c.table == "image_security.outbox" {
				if _, err = tx.ExecContext(ctx, `INSERT INTO image_security.tenant_ref (tenant_id) VALUES ($1)`, tenant); err != nil {
					t.Fatal(err)
				}
			}
			if _, err = tx.ExecContext(ctx, "INSERT INTO "+c.table+" "+c.columns, tenant, id); err != nil {
				t.Fatal(err)
			}
			if err = tx.Commit(); err != nil {
				t.Fatal(err)
			}
			var relay *messaging.OutboxRelay
			for _, lc := range c.lifecycles {
				if r, ok := lc.(*messaging.OutboxRelay); ok {
					relay = r
				}
			}
			if relay == nil {
				t.Fatal("module declares no outbox relay")
			}
			var published bool
			for i := 0; i < 20 && !published; i++ {
				if err = relay.Relay(ctx); err != nil {
					t.Fatal(err)
				}
				read, err := pool.BeginTx(ctx, nil)
				if err != nil {
					t.Fatal(err)
				}
				_, err = read.ExecContext(ctx, `SELECT set_config('role', $1, true), set_config('app.current_tenant_id', $2, true)`, c.role, tenant)
				if err == nil {
					err = read.QueryRowContext(ctx, "SELECT published_at IS NOT NULL FROM "+c.table+" WHERE tenant_id = $1 AND id::text = $2", tenant, id).Scan(&published)
				}
				_ = read.Rollback()
				if err != nil {
					t.Fatal(err)
				}
			}
			if !published {
				t.Fatal("row was not marked published")
			}
		})
	}
}

func TestAnEventTheBrokerRefusesIsCountedAndDoesNotStayFirst(t *testing.T) {
	databaseURL, brokerURL := os.Getenv("DATABASE_URL"), os.Getenv("MESSAGING_URL")
	if databaseURL == "" || brokerURL == "" {
		t.Skip("DATABASE_URL and MESSAGING_URL are required")
	}
	pool, err := sql.Open("postgres", databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Close() }()
	run := fmt.Sprint(time.Now().UnixNano())
	messaging.ConfigureRelay(messaging.RelaySettings{Interval: time.Second, Batch: 50})
	broker, err := messaging.Connect(messaging.Config{URL: brokerURL, Stream: "RELAY_REFUSED_" + run, Subject: "relay.refused." + run, Retention: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	defer broker.Close()
	ctx, tenant := context.Background(), "relay-refused-"+run
	const oversized = 9 << 20
	_, err = pool.ExecContext(ctx, `INSERT INTO cost_allocation.outbox (tenant_id, id, aggregate_type, aggregate_id, event_type, payload_json, occurred_at)
		VALUES ($1, gen_random_uuid(), 'probe', 'probe', 'probe.relay.refused.v1', jsonb_build_object('blob', repeat('x', $2)), 'epoch')`, tenant, oversized)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = pool.ExecContext(ctx, `UPDATE cost_allocation.outbox SET published_at = now() WHERE tenant_id = $1`, tenant)
	}()
	var relayErr error
	for _, lc := range costallocation.BuildModule(costallocation.ModuleDeps{DB: pool, Broker: broker}).Lifecycles() {
		if relay, ok := lc.(*messaging.OutboxRelay); ok {
			if relayErr = relay.Relay(ctx); relayErr == nil {
				t.Fatal("the broker accepted an oversized event")
			}
		}
	}
	var attempts int
	if err = pool.QueryRowContext(ctx, `SELECT attempts FROM cost_allocation.outbox WHERE tenant_id = $1`, tenant).Scan(&attempts); err != nil || attempts != 1 {
		t.Fatalf("attempts=%d err=%v relay=%v", attempts, err, relayErr)
	}

	messaging.ConfigureRelay(messaging.RelaySettings{Interval: time.Second, Batch: 50, MaxAttempts: 1})
	for _, lc := range costallocation.BuildModule(costallocation.ModuleDeps{DB: pool, Broker: broker}).Lifecycles() {
		if relay, ok := lc.(*messaging.OutboxRelay); ok {
			relayErr = relay.Relay(ctx)
		}
	}
	if err = pool.QueryRowContext(ctx, `SELECT attempts FROM cost_allocation.outbox WHERE tenant_id = $1`, tenant).Scan(&attempts); err != nil || attempts != 1 {
		t.Fatalf("an event at the limit was retried: attempts=%d err=%v relay=%v", attempts, err, relayErr)
	}
}
