package tests

import (
	"database/sql"
	"fmt"
	"os"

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
