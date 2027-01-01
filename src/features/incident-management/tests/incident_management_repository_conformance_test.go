/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT REPOSITORY CONFORMANCE AND INTEGRATION TESTS (TS-02, TS-20)

 1. Role:
    - One suite for the Postgres adapter; Postgres-only guard and RLS checks.
 2. Invariants:
    - Postgres tests skip without a migrated database unless INCIDENT_MANAGEMENT_REQUIRE_DB=1.
    - Zero inline comments below this header.
*/
package tests

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/features/incident-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/incident-management/internal/infrastructure/ports"
)

const imtDefaultDSN = "postgres://postgres:postgres_dev_password_123@127.0.0.1:5432/idp_db?sslmode=disable"

func imtOpenDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = imtDefaultDSN
	}
	pool, err := sql.Open("postgres", dsn)
	imtMust(t, err)
	t.Cleanup(func() { _ = pool.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var ready bool
	err = pool.QueryRowContext(ctx, "SELECT to_regclass('incident_management.incidents') IS NOT NULL").Scan(&ready)
	if err != nil || !ready {
		if os.Getenv("INCIDENT_MANAGEMENT_REQUIRE_DB") == "1" {
			t.Fatalf("incident_management schema not available: %v", err)
		}
		t.Skipf("incident_management schema not available: %v", err)
	}
	return pool
}

func imtIncident(tenant string, now time.Time) contracts.Incident {
	return contracts.Incident{
		ID: "inc-" + tenant, TenantID: tenant, Fingerprint: "fp", Service: "s", Title: "t", Severity: contracts.Sev1,
		State: contracts.StateDeclared, Version: 1, NextEscalationAt: &now, OpenedAt: now, LastAlertAt: now,
	}
}

func imtInTenant(t *testing.T, repo ports.Repository, tenant string, fn func(context.Context) error) error {
	t.Helper()
	return repo.RunTenant(context.Background(), tenant, fn)
}

func imtInboxConformance(t *testing.T, repo ports.Repository, tenant string, now time.Time) {
	t.Helper()
	d := contracts.Delivery{TenantID: tenant, ID: "d1", Body: []byte("{}"), ReceivedAt: now}
	save := func(cutoff time.Time) error {
		return imtInTenant(t, repo, tenant, func(ctx context.Context) error { return repo.SaveDelivery(ctx, d, cutoff) })
	}
	lock := func() error {
		return imtInTenant(t, repo, tenant, func(ctx context.Context) error {
			_, err := repo.LockDelivery(ctx, tenant, d.ID)
			return err
		})
	}
	imtMust(t, save(now))
	imtMust(t, save(now))
	imtMust(t, lock())
	imtMust(t, imtInTenant(t, repo, tenant, func(ctx context.Context) error { return repo.MarkProcessed(ctx, tenant, d.ID, now) }))
	imtMust(t, save(now.Add(-time.Minute)))
	if err := lock(); !errors.Is(err, contracts.ErrNotFound) {
		t.Errorf("duplicate inside the window was requeued: %v", err)
	}
	imtMust(t, save(now.Add(time.Minute)))
	imtMust(t, lock())
	imtMust(t, imtInTenant(t, repo, tenant, func(ctx context.Context) error { return repo.MarkProcessed(ctx, tenant, d.ID, now) }))
}

func imtFind(t *testing.T, repo ports.Repository, q contracts.OpenQuery) error {
	t.Helper()
	return imtInTenant(t, repo, q.TenantID, func(ctx context.Context) error {
		_, err := repo.FindOpen(ctx, q)
		return err
	})
}

func imtIncidentConformance(t *testing.T, repo ports.Repository, tenant string, now time.Time) {
	t.Helper()
	inc := imtIncident(tenant, now)
	boom := errors.New("boom")
	err := imtInTenant(t, repo, tenant, func(ctx context.Context) error {
		imtMust(t, repo.InsertIncident(ctx, inc))
		return boom
	})
	q := contracts.OpenQuery{TenantID: tenant, Fingerprint: "fp", Since: now.Add(-time.Minute), AlertKeys: []string{"k1"}}
	if !errors.Is(err, boom) || !errors.Is(imtFind(t, repo, q), contracts.ErrNotFound) {
		t.Fatal("a failed unit of work must roll back")
	}
	imtMust(t, imtInTenant(t, repo, tenant, func(ctx context.Context) error {
		imtMust(t, repo.InsertIncident(ctx, inc))
		return repo.AppendTimeline(ctx, contracts.TimelineEntry{ID: "e1", TenantID: tenant, IncidentID: inc.ID, Kind: contracts.EntryAlert, AlertKey: "k1", OccurredAt: now})
	}))
	imtMust(t, imtFind(t, repo, q))
	q.Since = now.Add(time.Hour)
	imtMust(t, imtFind(t, repo, q))
	q.AlertKeys = []string{"other"}
	if !errors.Is(imtFind(t, repo, q), contracts.ErrNotFound) {
		t.Error("a quiet incident must not absorb unknown alerts")
	}
}

func imtClaimed(t *testing.T, repo ports.Repository, tenant string, now time.Time) int {
	t.Helper()
	count := 0
	imtMust(t, repo.RunWorker(context.Background(), func(ctx context.Context) error {
		due, err := repo.ClaimDue(ctx, now, now.Add(time.Hour), 1000)
		for _, inc := range due {
			if inc.TenantID == tenant {
				count++
			}
		}
		return err
	}))
	return count
}

func imtConformance(t *testing.T, repo ports.Repository) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Millisecond)
	tenant := "t-" + strconv.FormatInt(now.UnixNano(), 36)
	imtInboxConformance(t, repo, tenant, now)
	imtIncidentConformance(t, repo, tenant, now)
	if imtClaimed(t, repo, tenant, now) != 1 || imtClaimed(t, repo, tenant, now) != 0 {
		t.Error("a claim must lease the incident")
	}
	err := imtInTenant(t, repo, tenant+"-other", func(ctx context.Context) error {
		_, lockErr := repo.LockIncident(ctx, tenant+"-other", "inc-"+tenant)
		return lockErr
	})
	if !errors.Is(err, contracts.ErrNotFound) {
		t.Errorf("foreign tenant reached the incident: %v", err)
	}
}

func TestTS02_PostgresConformance(t *testing.T) {
	imtConformance(t, adapters.NewPostgresAdapter(imtOpenDB(t)))
}

func TestTS20_MigrationsRunTwiceAreIdempotent(t *testing.T) {
	pool := imtOpenDB(t)
	files, err := filepath.Glob("../database/migrations/*.up.sql")
	imtMust(t, err)
	sort.Strings(files)
	tx, err := pool.Begin()
	imtMust(t, err)
	defer func() { _ = tx.Rollback() }()
	for range 2 {
		for _, file := range files {
			raw, readErr := os.ReadFile(file)
			imtMust(t, readErr)
			_, execErr := tx.Exec(strings.ReplaceAll(string(raw), " CONCURRENTLY", ""))
			imtMust(t, execErr)
		}
	}
}
