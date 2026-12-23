package tests

import (
	"database/sql"
	_ "github.com/lib/pq"
	"testing"
)

func getTestPostgresDB(t *testing.T) *sql.DB {
	return openDatabase(t)
}
