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
)
