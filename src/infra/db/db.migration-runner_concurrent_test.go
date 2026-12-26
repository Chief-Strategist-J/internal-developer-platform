package db

import "testing"

func TestConcurrentIndexReadsSchemaFromTable(t *testing.T) {
	up := "-- recipe: CREATE INDEX CONCURRENTLY\nCREATE INDEX CONCURRENTLY IF NOT EXISTS idx_a ON billing.invoices (id);"
	if len(anyConcurrentRe.FindAllString(up, -1)) != 1 {
		t.Fatal("a comment must not count as a statement")
	}
	match := concurrentIdxRe.FindStringSubmatch(up)
	if match == nil || match[1] != "idx_a" || match[2] != "billing" {
		t.Fatalf("match = %v", match)
	}
	if concurrentIdxRe.MatchString("CREATE INDEX CONCURRENTLY idx_a ON invoices (id);") {
		t.Fatal("a table without a schema must not match")
	}
}
