/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDP INSTALLER SQL QUERIES

 1. Role:
    - Package-level PostgreSQL query constants used by the standalone IDP cluster installer.
 2. Invariants:
    - Zero inline SQL strings in installer functions; zero comments below header.
*/
package main

const (
	queryDatabaseExists = "SELECT 1 FROM pg_database WHERE datname='idp_db'"
	queryCreateDatabase = "CREATE DATABASE idp_db;"
	queryCreateSchema   = "CREATE SCHEMA IF NOT EXISTS platform; CREATE TABLE IF NOT EXISTS platform.schema_migrations (filename TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW());"
	queryMigrationCheck = "SELECT 1 FROM platform.schema_migrations WHERE filename = '%s' LIMIT 1;"
	queryMigrationMark  = "INSERT INTO platform.schema_migrations (filename) VALUES ('%s') ON CONFLICT (filename) DO NOTHING;"
)
