package tests

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func openDatabase(t testing.TB) *sql.DB {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", url)
	if err == nil {
		err = db.Ping()
	}
	if err != nil {
		t.Skipf("database unreachable: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func closedDatabase(t testing.TB) *sql.DB {
	t.Helper()
	db := openDatabase(t)
	if err := db.Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}
	return db
}

func uniqueID(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}

// testRevocationStore stands in for Redis, an external system with no Postgres backing.
type testRevocationStore struct {
	mu       sync.Mutex
	subjects map[string]bool
	jtis     map[string]bool
}

func newTestRevocationStore() *testRevocationStore {
	return &testRevocationStore{subjects: map[string]bool{}, jtis: map[string]bool{}}
}

func (s *testRevocationStore) IsRevoked(_ context.Context, subjectID string, jti string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return (subjectID != "" && s.subjects[subjectID]) || (jti != "" && s.jtis[jti]), nil
}

func (s *testRevocationStore) RevokeSubject(_ context.Context, subjectID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.subjects[subjectID] = true
	return nil
}

func (s *testRevocationStore) RevokeJTI(_ context.Context, jti string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jtis[jti] = true
	return nil
}
