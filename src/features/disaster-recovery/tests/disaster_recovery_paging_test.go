package tests

import (
	"context"
	"testing"
	"time"

	"internal-developer-platform/src/features/disaster-recovery/internal/infrastructure/adapters"
)

// Runs every paged query against the real schema, from the first page and after a cursor.
func TestPagedListQueriesRunOnPostgres(t *testing.T) {
	repo, ctx := adapters.NewPostgresDRRepositoryAdapter(openDatabase(t)), context.Background()
	tenant := "page-" + time.Now().UTC().Format("20060102150405.000000000")
	for _, cursor := range []string{"", tenant} {
		for _, q := range []struct {
			name string
			run  func() (int, error)
		}{
			{"PagePlans", func() (int, error) { rows, err := repo.PagePlans(ctx, tenant, cursor, 2); return len(rows), err }},
		} {
			if n, err := q.run(); err != nil || n > 2 {
				t.Fatalf("%s after %q: %d rows, %v", q.name, cursor, n, err)
			}
		}
	}
}
