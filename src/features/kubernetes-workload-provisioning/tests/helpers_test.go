package tests

import (
	"context"
	"database/sql"
	"fmt"
	_ "github.com/lib/pq"
	"os"
	"testing"
	"time"
)

func getTestDatabaseConnection(t *testing.T) *sql.DB {
	db, err := openTestDatabase()
	if err != nil {
		t.Skipf("skipping live postgres tests: %v", err)
		return nil
	}
	return db
}

func openTestDatabase() (*sql.DB, error) {
	host := os.Getenv("DB_HOST")
	if host == "" {
		host = "127.0.0.1"
	}
	port := os.Getenv("DB_PORT")
	if port == "" {
		port = "5432"
	}
	user := os.Getenv("DB_USER")
	if user == "" {
		user = "postgres"
	}
	pass := os.Getenv("DB_PASSWORD")
	if pass == "" {
		pass = "postgres_dev_password_123"
	}
	dbname := os.Getenv("DB_NAME")
	if dbname == "" {
		dbname = "idp_db"
	}

	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable connect_timeout=3", host, port, user, pass, dbname)
	if url := os.Getenv("DATABASE_URL"); url != "" {
		dsn = url
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}
