package tests

import (
	"context"
	"testing"
	"time"

	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/infra/db"
)

// Runs every paged query against the real schema, from the first page and after a cursor.
func TestPagedListQueriesRunOnPostgres(t *testing.T) {
	repo, ctx := adapters.NewPostgresRegistryAdapter(openRequiredTestDB(t)), context.Background()
	tenant := "page-" + time.Now().UTC().Format("20060102150405.000000000")
	projects := adapters.NewPostgresRepositoryAdapter(openRequiredTestDB(t))
	if _, err := projects.PageProjects(ctx, tenant, tenant, 2); err != nil {
		t.Fatal(err)
	}
	for _, scope := range []context.Context{db.WithTenantScope(ctx, tenant), db.WithPlatformScope(ctx)} {
		for _, cursor := range []string{"", tenant} {
			for _, q := range []struct {
				name string
				run  func() (int, error)
			}{
				{"PageEnvClasses", func() (int, error) { rows, err := repo.PageEnvClasses(scope, cursor, 2); return len(rows), err }},
				{"PageEnvTypes", func() (int, error) { rows, err := repo.PageEnvTypes(scope, cursor, 2); return len(rows), err }},
				{"PageEnvironments", func() (int, error) {
					rows, err := repo.PageEnvironments(scope, tenant, cursor, 2)
					return len(rows), err
				}},
				{"PageEnvironments", func() (int, error) { rows, err := repo.PageEnvironments(scope, "", cursor, 2); return len(rows), err }},
				{"PageFlowsByEnv", func() (int, error) { rows, err := repo.PageFlowsByEnv(scope, tenant, cursor, 2); return len(rows), err }},
				{"PageAccessRequestsByEnv", func() (int, error) {
					rows, err := repo.PageAccessRequestsByEnv(scope, tenant, cursor, 2)
					return len(rows), err
				}},
			} {
				if n, err := q.run(); err != nil || n > 2 {
					t.Fatalf("%s after %q: %d rows, %v", q.name, cursor, n, err)
				}
			}
		}
	}
}
