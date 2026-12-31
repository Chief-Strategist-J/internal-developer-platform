/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INSTALLER DATABASE MIGRATIONS (D-02, DC-119)

 1. Role:
    - Applies embedded roles and migration bundles to dev/postgres-0 through the shared runner in src/infra/db,
    reached over a short-lived kubectl port-forward.
 2. Invariants:
    - Same runner, advisory lock, checksum and data-check rules as scripts/migrate; no SQL is built from filenames.
    - Zero inline comments below this header.
*/
package main

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/url"
	"os/exec"
	"os/user"
	"strconv"
	"time"

	_ "github.com/lib/pq"

	idpassets "internal-developer-platform"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/db"
)

const (
	migrationPortForwardWait = 30 * time.Second
	migrationLockRetries     = 3
	migrationLockBackoff     = 2 * time.Second
	postgresSecretName       = "postgres-credentials"
	monitorSecretName        = "postgres-monitor-credentials"
	platformSecretName       = "platform-credentials"
)

func applyDatabaseMigrations() error {
	fmt.Println("[INFO] Applying embedded PostgreSQL roles and migration bundles in dev/postgres-0...")
	if err := ensureDatabaseExists(); err != nil {
		return err
	}
	password, err := readClusterSecretKey(platformNamespace, postgresSecretName, "POSTGRES_PASSWORD")
	if err != nil {
		return err
	}
	port, stop, err := openPostgresForward()
	if err != nil {
		return err
	}
	defer stop()
	target := url.URL{Scheme: "postgres", User: url.UserPassword("postgres", password), Host: net.JoinHostPort("127.0.0.1", port), Path: "/idp_db", RawQuery: "sslmode=disable"}
	conn, err := sql.Open("postgres", target.String())
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	gatewayPassword, err := readClusterSecretKey(platformNamespace, postgresSecretName, "GATEWAY_PASSWORD")
	if err != nil {
		return err
	}
	monitorPassword, err := readClusterSecretKey(platformNamespace, monitorSecretName, "MONITOR_PASSWORD")
	if err != nil {
		return err
	}
	return runEmbeddedMigrations(conn, cmp.Or(config.DevGatewayPassword(), gatewayPassword), monitorPassword)
}

func runEmbeddedMigrations(conn *sql.DB, gatewayPassword, monitorPassword string) error {
	rolesSQL, err := idpassets.Assets.ReadFile("database/roles.sql")
	if err != nil {
		return err
	}
	operator := "idp-installer"
	if current, userErr := user.Current(); userErr == nil {
		operator = current.Username
	}
	runner := &db.Runner{DB: conn, FS: idpassets.Assets, Opts: db.RunnerOptions{
		Env: db.EnvDevelopment, Operator: operator, LockRetries: migrationLockRetries, LockBackoff: migrationLockBackoff,
		RolesSQL: string(rolesSQL), RolesConfig: map[string]string{"idp.gateway_password": gatewayPassword, "idp.monitor_password": monitorPassword},
		Logf: func(format string, a ...any) { fmt.Printf(format+"\n", a...) },
	}}
	_, err = runner.Up(context.Background())
	return err
}

func openPostgresForward() (string, func(), error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	port := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
	_ = listener.Close()
	cmd := kubectlContextCmd("port-forward", "-n", platformNamespace, "postgres-0", port+":5432")
	if err := cmd.Start(); err != nil {
		return "", nil, fmt.Errorf("port-forward to postgres-0: %w", err)
	}
	stop := func() { stopForward(cmd) }
	deadline := time.Now().Add(migrationPortForwardWait)
	for time.Now().Before(deadline) {
		if portOpen(port) {
			return port, stop, nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	stop()
	return "", nil, fmt.Errorf("port-forward to postgres-0 did not open 127.0.0.1:%s within %s", port, migrationPortForwardWait)
}

func stopForward(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}
}
