/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MIGRATION RUNNER CLI (D-02, DC-119)

 1. Role:
    - Thin entrypoint over src/infra/db: up (roles + pending migrations), seeds, lock (regenerate database/schema.lock),
    verify (schema.lock + bundle validation, no database needed).
 2. Invariants:
    - Connection comes from -dsn plus the standard PG* environment (PGPASSWORD); no secret is accepted on argv.
    - Zero inline comments below this header.
*/
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"time"

	_ "github.com/lib/pq"

	"internal-developer-platform/src/infra/db"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "[ERROR]", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: migrate <up|seeds|lock|verify> [flags]")
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	root := flags.String("root", ".", "repository root holding database/ and src/features/")
	dsn := flags.String("dsn", "", "postgres connection string (password via PGPASSWORD)")
	env := flags.String("env", "", "environment: development|test|staging|production (required for up and seeds)")
	operator := flags.String("operator", "", "operator recorded with every applied migration (required for up)")
	seedSet := flags.String("seed-set", "dev", "seeds subcommand: dev|test")
	retries := flags.Int("lock-retries", 3, "retries after a lock_timeout before the migration fails")
	backoff := flags.Duration("lock-backoff", 2*time.Second, "base backoff between lock_timeout retries (jittered)")
	roles := flags.Bool("roles", true, "apply database/roles.sql before migrations")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	fsys := os.DirFS(*root)
	switch args[0] {
	case "verify":
		return db.ValidateBundles(fsys)
	case "lock":
		return writeLock(*root)
	case "up", "seeds":
		return runDatabase(args[0], fsys, *dsn, *env, *operator, *seedSet, *retries, *backoff, *roles)
	}
	return fmt.Errorf("unknown subcommand %q", args[0])
}

func writeLock(root string) error {
	lock, err := db.GenerateSchemaLock(os.DirFS(root))
	if err != nil {
		return err
	}
	raw, err := db.MarshalSchemaLock(lock)
	if err != nil {
		return err
	}
	return os.WriteFile(root+"/database/schema.lock", raw, 0o644)
}

func runDatabase(cmd string, fsys fs.FS, dsn, env, operator, seedSet string, retries int, backoff time.Duration, applyRoles bool) error {
	if dsn == "" || env == "" || (cmd == "up" && operator == "") {
		return fmt.Errorf("-dsn and -env are required (and -operator for up)")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	conn, err := sql.Open("postgres", dsn)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	runner := &db.Runner{DB: conn, FS: fsys, Opts: db.RunnerOptions{
		Env: env, Operator: operator, LockRetries: retries, LockBackoff: backoff,
		Logf: func(format string, a ...any) { fmt.Printf(format+"\n", a...) },
	}}
	if cmd == "seeds" {
		files, seedErr := runner.ApplySeeds(ctx, seedSet)
		fmt.Printf("[SEEDS] applied %d files\n", len(files))
		return seedErr
	}
	if applyRoles {
		raw, readErr := fs.ReadFile(fsys, "database/roles.sql")
		if readErr != nil {
			return readErr
		}
		runner.Opts.RolesSQL = string(raw)
		runner.Opts.RolesConfig = map[string]string{"idp.gateway_password": os.Getenv("IDP_DEV_GATEWAY_PASSWORD")}
	}
	done, upErr := runner.Up(ctx)
	fmt.Printf("[MIGRATE] applied %d migrations\n", len(done))
	return upErr
}
