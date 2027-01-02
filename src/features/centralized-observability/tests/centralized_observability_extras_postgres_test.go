package tests

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/infra/db"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func publicID(prefix string) string {
	return prefix + strings.ReplaceAll(uuid.NewString(), "-", "")
}

func TestAPI00301_RegionAndLinkPagesFollowTheLastIDAndADuplicateCodeConflicts(t *testing.T) {
	store, ctx, tenant := overviewStore(t), context.Background(), uuid.NewString()
	region := func(code string) contracts.ProbeRegion {
		return contracts.ProbeRegion{ID: publicID(contracts.RegionPublicIDPrefix), SecretRef: "ref", ProbeRegionSpec: contracts.ProbeRegionSpec{
			Code: code, Label: code, EndpointURL: "https://probe.example.com"}}
	}
	first, second := region("a"), region("b")
	overviewMust(t, store.InsertRegion(ctx, tenant, first, 5, audited(tenant)))
	overviewMust(t, store.InsertRegion(ctx, tenant, second, 5, audited(tenant)))
	var conflict *sharedErrors.ApplicationError
	if err := store.InsertRegion(ctx, tenant, region("a"), 5, audited(tenant)); !errors.As(err, &conflict) || conflict.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate code: %v", err)
	}
	rest, err := store.Regions(ctx, tenant, first.ID, 5)
	overviewMust(t, err)
	if len(rest) != 1 || rest[0].ID != second.ID {
		t.Fatalf("unexpected page %+v", rest)
	}
	page := contracts.StatusPage{ID: publicID(contracts.PagePublicIDPrefix), StatusPageSpec: contracts.StatusPageSpec{Name: "P",
		Components: []contracts.StatusComponent{{ServiceName: "api", Alias: "API"}}}}
	overviewMust(t, store.InsertPage(ctx, tenant, page, 5, audited(tenant)))
	for i := range 2 {
		link := contracts.ShareLink{ID: publicID(contracts.LinkPublicIDPrefix), PageID: page.ID, ExpiresAt: time.Now().Add(time.Hour), CreatedAt: time.Now().Add(time.Duration(i) * time.Second)}
		hash := sha256.Sum256([]byte(link.ID))
		overviewMust(t, store.InsertLink(ctx, tenant, link, hash[:], audited(tenant)))
	}
	head, err := store.Links(ctx, tenant, page.ID, "", 1)
	overviewMust(t, err)
	tail, err := store.Links(ctx, tenant, page.ID, head[0].ID, 5)
	overviewMust(t, err)
	if len(tail) != 1 || tail[0].ID == head[0].ID || tail[0].PageID != page.ID {
		t.Fatalf("unexpected link pages %+v %+v", head, tail)
	}
	overviewMust(t, store.DeleteRegion(ctx, tenant, first.ID, 1, audited(tenant)))
	overviewMust(t, store.DeleteRegion(ctx, tenant, second.ID, 1, audited(tenant)))
}

func TestBRSTAT01_LinkResolvesOnlyWhileLiveAndForItsPage(t *testing.T) {
	store, ctx, tenant := overviewStore(t), context.Background(), uuid.NewString()
	page := contracts.StatusPage{ID: publicID(contracts.PagePublicIDPrefix), StatusPageSpec: contracts.StatusPageSpec{Name: "Public",
		Components: []contracts.StatusComponent{{ServiceName: "api", Alias: "API"}}}}
	overviewMust(t, store.InsertPage(ctx, tenant, page, 5, audited(tenant)))
	if _, err := store.Page(ctx, uuid.NewString(), page.ID); err == nil {
		t.Fatal("another tenant read the page")
	}
	live := contracts.ShareLink{ID: publicID(contracts.LinkPublicIDPrefix), PageID: page.ID, ExpiresAt: time.Now().Add(time.Hour), CreatedAt: time.Now()}
	expired := contracts.ShareLink{ID: publicID(contracts.LinkPublicIDPrefix), PageID: page.ID, ExpiresAt: time.Now().Add(-time.Second), CreatedAt: time.Now()}
	liveHash, expiredHash := sha256.Sum256([]byte(live.ID)), sha256.Sum256([]byte(expired.ID))
	overviewMust(t, store.InsertLink(ctx, tenant, live, liveHash[:], audited(tenant)))
	overviewMust(t, store.InsertLink(ctx, tenant, expired, expiredHash[:], audited(tenant)))
	gotTenant, gotPage, err := store.ResolveLink(ctx, liveHash[:])
	overviewMust(t, err)
	if gotTenant != tenant || gotPage != page.ID {
		t.Fatalf("wrong target %s %s", gotTenant, gotPage)
	}
	if _, _, err = store.ResolveLink(ctx, expiredHash[:]); err == nil {
		t.Fatal("an expired link resolved")
	}
	overviewMust(t, store.RevokeLink(ctx, tenant, page.ID, live.ID, audited(tenant)))
	if _, _, err = store.ResolveLink(ctx, liveHash[:]); err == nil {
		t.Fatal("a revoked link resolved")
	}
}

func TestBRREG01_RegionResultsRollUpToAMedian(t *testing.T) {
	store, ctx, tenant := overviewStore(t), context.Background(), uuid.NewString()
	region := contracts.ProbeRegion{ID: publicID(contracts.RegionPublicIDPrefix), SecretRef: "ref", ProbeRegionSpec: contracts.ProbeRegionSpec{
		Code: "eu", Label: "Europe", Lat: 53, Lon: -6, EndpointURL: "https://probe.example.com"}}
	overviewMust(t, store.InsertRegion(ctx, tenant, region, 5, audited(tenant)))
	now := time.Now().UTC()
	overviewMust(t, store.AddRegionResult(ctx, tenant, contracts.RegionResult{RegionID: region.ID, CheckID: uuid.NewString(), At: now,
		KeepAfter: now.Add(-time.Hour), ProbeResponse: contracts.ProbeResponse{Success: true, DurationSeconds: 0.25}}))
	samples, err := store.RegionSamples(ctx, tenant, now.Add(-time.Minute), now.Add(-time.Hour))
	overviewMust(t, err)
	if len(samples) != 1 || samples[0].HourMedianMs == nil || *samples[0].HourMedianMs != 250 || samples[0].LastSeenAt == nil {
		t.Fatalf("unexpected samples %+v", samples)
	}
	overviewMust(t, store.DeleteRegion(ctx, tenant, region.ID, 1, audited(tenant)))
}

func audited(tenant string) contracts.AuditEntry {
	return contracts.AuditEntry{ActorID: "tester", Verb: "test_saved", TargetType: "test", TargetID: tenant}
}

func TestDM30_ConcurrentCreatesNeverPassTheRegionLimitAndAMissingPageIsNotFound(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Fatal("DATABASE_URL is required: this test proves the limit against real PostgreSQL")
	}
	store, ctx, tenant := overviewStore(t), context.Background(), uuid.NewString()
	results := make(chan error, 4)
	for range cap(results) {
		region := contracts.ProbeRegion{ID: publicID(contracts.RegionPublicIDPrefix), SecretRef: "ref", ProbeRegionSpec: contracts.ProbeRegionSpec{
			Code: uuid.NewString(), Label: "l", EndpointURL: "https://probe.example.com"}}
		go func() { results <- store.InsertRegion(ctx, tenant, region, 1, audited(tenant)) }()
	}
	created := 0
	for range cap(results) {
		var refused *sharedErrors.ApplicationError
		if err := <-results; err == nil {
			created++
		} else if !errors.As(err, &refused) || refused.CanonicalCode != "PLAN_LIMIT_REACHED" {
			t.Fatalf("unexpected refusal: %v", err)
		}
	}
	if created != 1 {
		t.Fatalf("created %d regions under a limit of 1", created)
	}
	if rows := auditRows(t, tenant); rows != 1 {
		t.Fatalf("%d audit rows for one created region and three refused creates", rows)
	}
	var missing *sharedErrors.ApplicationError
	err := store.DeletePage(ctx, tenant, publicID(contracts.PagePublicIDPrefix), 1, audited(tenant))
	if !errors.As(err, &missing) || missing.StatusCode != http.StatusNotFound {
		t.Fatalf("missing page: %v", err)
	}
}

func auditRows(t *testing.T, tenant string) (rows int) {
	t.Helper()
	pool, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	overviewMust(t, err)
	t.Cleanup(func() { _ = pool.Close() })
	tx, err := db.BeginFeatureTx(context.Background(), pool, db.FeatureTxScope{
		Schema: contracts.ConnectionSchema, Role: contracts.ConnectionRole, TenantID: tenant})
	overviewMust(t, err)
	defer func() { _ = tx.Rollback() }()
	overviewMust(t, tx.QueryRow("SELECT COUNT(*) FROM centralized_observability.audit_outbox WHERE tenant_id = $1", tenant).Scan(&rows))
	return rows
}
