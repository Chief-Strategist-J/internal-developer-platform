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

	"internal-developer-platform/src/infra/config"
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
		return runDatabase(databaseRun{args[0], fsys, *dsn, *env, *operator, *seedSet, *retries, *backoff, *roles})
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

type databaseRun struct {
	cmd      string
	fsys     fs.FS
	dsn      string
	env      string
	operator string
	seedSet  string
	retries  int
	backoff  time.Duration
	roles    bool
}

func runDatabase(in databaseRun) error {
	if in.dsn == "" || in.env == "" || (in.cmd == "up" && in.operator == "") {
		return fmt.Errorf("-dsn and -env are required (and -operator for up)")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	conn, err := sql.Open("postgres", in.dsn)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	runner := &db.Runner{DB: conn, FS: in.fsys, Opts: db.RunnerOptions{
		Env: in.env, Operator: in.operator, LockRetries: in.retries, LockBackoff: in.backoff,
		Logf: func(format string, a ...any) { fmt.Printf(format+"\n", a...) },
	}}
	if in.cmd == "seeds" {
		files, seedErr := runner.ApplySeeds(ctx, in.seedSet)
		fmt.Printf("[SEEDS] applied %d files\n", len(files))
		return seedErr
	}
	return migrateUp(ctx, runner, in)
}

func migrateUp(ctx context.Context, runner *db.Runner, in databaseRun) error {
	if in.roles {
		raw, readErr := fs.ReadFile(in.fsys, "database/roles.sql")
		if readErr != nil {
			return readErr
		}
		runner.Opts.RolesSQL = string(raw)
		runner.Opts.RolesConfig = map[string]string{"idp.gateway_password": config.DevGatewayPassword()}
	}
	done, upErr := runner.Up(ctx)
	fmt.Printf("[MIGRATE] applied %d migrations\n", len(done))
	return upErr
}
