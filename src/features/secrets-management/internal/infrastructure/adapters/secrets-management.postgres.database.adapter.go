/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT POSTGRES DATABASE PROVISIONER (V.3 role 11, P0-01, Case 03, H-30, H-31)

 1. Role:
    - Creates, extends and drops ephemeral login roles on a tenant's target Postgres.
 2. Invariants:
    - Only generated usernames are ever altered or dropped. The server receives a SCRAM verifier, never the password.
    - Grant roles that are privileged, or can become privileged, are refused.
    - Driver errors are reduced to their SQLSTATE and mapped to kernel.PortError kinds so no connection string or statement can leak.
    - Objects owned by a dropped role are reassigned to the admin account, not destroyed.
    - Cleartext sslmode in target DSN is rejected except on loopback addresses.
    - The name is resolved once per dial and that address is dialled, so it cannot be rebound between check and connect (I-84).
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"internal-developer-platform/src/infra/effect"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lib/pq"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/ports"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

const (
	defaultPostgresPort       = 5432
	attrQueryText             = "db.query.text"
	scramIterations           = 4096
	scramSaltBytes            = 16
	sqlStateClassAuth         = "28"
	sqlStateInvalidPassword   = "28P01"
	sqlStateInvalidAuthSpec   = "28000"
	sqlStateClassData         = "22"
	sqlStateClassIntegrity    = "23"
	sqlStateClassSyntaxAccess = "42"
	sqlStateQueryCanceled     = "57014"
)

var (
	generatedUser = regexp.MustCompile(`^` + contracts.UsernamePrefix + `[0-9a-f]{32}$`)
	dsnOptions    = map[string]bool{grantRolesOption: true, "sslmode": true, "sslrootcert": true, "connect_timeout": true}
	weakSSLModes  = map[string]bool{"disable": true, "allow": true, "prefer": true}
	strictSSLMode = map[string]bool{"verify-full": true, "verify-ca": true}
)

type PostgresProvisioner struct {
	timeout time.Duration
	env     string
}

func NewPostgresProvisioner(timeoutSeconds int) *PostgresProvisioner {
	return &PostgresProvisioner{timeout: contracts.Seconds(timeoutSeconds)}
}

func NewPostgresProvisionerWithEnv(timeoutSeconds int, env string) *PostgresProvisioner {
	return &PostgresProvisioner{timeout: contracts.Seconds(timeoutSeconds), env: strings.TrimSpace(env)}
}

func isDevOrLocalEnv(env string) bool {
	switch strings.ToLower(strings.TrimSpace(env)) {
	case "development", "dev", "local", "test":
		return true
	default:
		return false
	}
}

func validateTargetTLS(u *url.URL, env string) error {
	sslmode := strings.ToLower(strings.TrimSpace(u.Query().Get("sslmode")))
	rootCert := strings.TrimSpace(u.Query().Get("sslrootcert"))
	if rootCert != "" && !strictSSLMode[sslmode] {
		return contracts.ErrTargetRejected
	}
	if !isDevOrLocalEnv(env) {
		if !strictSSLMode[sslmode] || rootCert == "" {
			return contracts.ErrTargetRejected
		}
		return nil
	}
	if ip := net.ParseIP(u.Hostname()); weakSSLModes[sslmode] && (ip == nil || !ip.IsLoopback()) {
		return contracts.ErrTargetRejected
	}
	return nil
}

func parseDSN(dsn contracts.SecretValue, env string) (*url.URL, error) {
	u, err := url.Parse(string(dsn.Reveal()))
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.User == nil || u.Fragment != "" {
		return nil, contracts.ErrTargetRejected
	}
	if password, _ := u.User.Password(); password == "" {
		return nil, contracts.ErrTargetRejected
	}
	for option := range u.Query() {
		if !dsnOptions[option] {
			return nil, contracts.ErrTargetRejected
		}
	}
	if err := validateTargetTLS(u, env); err != nil {
		return nil, err
	}
	return u, nil
}

func (p *PostgresProvisioner) Target(dsn contracts.SecretValue) (contracts.DatabaseTarget, error) {
	u, err := parseDSN(dsn, p.env)
	if err != nil {
		return contracts.DatabaseTarget{}, err
	}
	target := contracts.DatabaseTarget{Host: u.Hostname(), Port: defaultPostgresPort, Database: strings.TrimPrefix(u.Path, "/")}
	if u.Port() != "" {
		if target.Port, err = strconv.Atoi(u.Port()); err != nil {
			return target, contracts.ErrTargetRejected
		}
	}
	if target.Host == "" || target.Database == "" || strings.Contains(u.Host, ",") {
		return target, contracts.ErrTargetRejected
	}
	return target, nil
}

func pqErrorKind(code string) kernel.PortErrorKind {
	switch {
	case code == sqlStateInvalidPassword || code == sqlStateInvalidAuthSpec || strings.HasPrefix(code, sqlStateClassAuth):
		return kernel.PortErrorCredential
	case strings.HasPrefix(code, sqlStateClassData) || strings.HasPrefix(code, sqlStateClassIntegrity) || strings.HasPrefix(code, sqlStateClassSyntaxAccess):
		return kernel.PortErrorInvalid
	case code == sqlStateQueryCanceled:
		return kernel.PortErrorUnknown
	default:
		return kernel.PortErrorUnavailable
	}
}

func isDialError(err error) bool {
	var opErr *net.OpError
	return errors.As(err, &opErr) && opErr.Op == "dial"
}

func isTimeoutError(err error) bool {
	var netErr net.Error
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout())
}

func SanitizeDatabaseError(err error) error {
	return sanitize(err)
}

func sanitize(err error) error {
	var de *contracts.DomainError
	var port *kernel.PortError
	if err == nil || errors.As(err, &de) || errors.As(err, &port) {
		return err
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		code := string(pqErr.Code)
		return kernel.NewPortError(pqErrorKind(code), "target database sqlstate "+code, nil)
	}
	if !isDialError(err) && isTimeoutError(err) {
		return kernel.NewPortError(kernel.PortErrorUnknown, "target database operation timed out", nil)
	}
	return kernel.NewPortError(kernel.PortErrorUnavailable, "target database unavailable", nil)
}

// DialableAddress keeps private ranges because target databases live there and the host allow-list is operator-owned.
func DialableAddress(host string, addr netip.Addr) bool {
	addr = addr.Unmap()
	if addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() {
		return false
	}
	return !addr.IsLoopback() || host == "localhost" || host == addr.String()
}

type guardedDialer struct{ dialer net.Dialer }

func (g guardedDialer) Dial(network, address string) (net.Conn, error) {
	return g.DialContext(context.Background(), network, address)
}

func (g guardedDialer) DialTimeout(network, address string, timeout time.Duration) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return g.DialContext(ctx, network, address)
}

func (g guardedDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, contracts.ErrTargetRejected
	}
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, originate(fmt.Errorf("%w: %T", contracts.ErrTargetRejected, err))
	}
	if slices.ContainsFunc(addrs, func(a netip.Addr) bool { return !DialableAddress(host, a) }) {
		return nil, contracts.ErrTargetRejected
	}
	var conn net.Conn
	for _, a := range addrs {
		if conn, err = g.dialer.DialContext(ctx, network, net.JoinHostPort(a.Unmap().String(), port)); err == nil {
			if dl, ok := ctx.Deadline(); ok {
				return withDeadline(conn, dl)
			}
			break
		}
	}
	return conn, err
}

func withDeadline(conn net.Conn, deadline time.Time) (net.Conn, error) {
	if err := conn.SetDeadline(deadline); err != nil {
		return nil, instrument.FromExternal(errors.Join(err, conn.Close()))
	}
	return conn, nil
}

type targetStatement struct{ span, template string }

type targetExecer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

type targetQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func execTarget(ctx context.Context, on targetExecer, st targetStatement, statement string, args ...any) error {
	return instrument.ClientSpan(ctx, st.span, func(ctx context.Context) error {
		_, err := on.ExecContext(ctx, statement, args...)
		return originate(sanitize(err))
	}, attribute.String(attrQueryText, st.template))
}

func queryTargetBool(ctx context.Context, on targetQuerier, st targetStatement, arg string) (bool, error) {
	var found bool
	err := instrument.ClientSpan(ctx, st.span, func(ctx context.Context) error {
		return originate(sanitize(on.QueryRowContext(ctx, st.template, arg).Scan(&found)))
	}, attribute.String(attrQueryText, st.template))
	return found, err
}

func openGuarded(dsn contracts.SecretValue, env string) (*sql.DB, error) {
	u, err := parseDSN(dsn, env)
	if err != nil {
		return nil, err
	}
	options := u.Query()
	options.Del(grantRolesOption)
	u.RawQuery = options.Encode()
	connector, err := pq.NewConnector(u.String())
	if err != nil {
		return nil, sanitize(err)
	}
	connector.Dialer(guardedDialer{})
	return sql.OpenDB(connector), nil
}

func (p *PostgresProvisioner) with(ctx context.Context, name string, dsn contracts.SecretValue, fn func(context.Context, *sql.DB) error) error {
	return instrument.HelperSpan(ctx, name, func(ctx context.Context) error {
		if _, err := p.Target(dsn); err != nil {
			return originate(err)
		}
		if ctx.Err() != nil {
			return originate(kernel.NewPortError(kernel.PortErrorUnavailable, "target database context closed before send", nil))
		}
		ctx, cancel := context.WithTimeout(ctx, p.timeout)
		defer cancel()
		pool, err := openGuarded(dsn, p.env)
		if err != nil {
			return originate(err)
		}
		defer func() { _ = pool.Close() }()
		return originate(sanitize(fn(ctx, pool)))
	})
}

func inTx(ctx context.Context, pool *sql.DB, timeout time.Duration, fn func(*sql.Tx) error) error {
	tx, err := pool.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if timeout > 0 {
		if _, err = tx.ExecContext(ctx, "SELECT set_config('statement_timeout', $1, true)", fmt.Sprintf("%dms", timeout.Milliseconds())); err != nil {
			return err
		}
	}
	if err = fn(tx); err != nil {
		return err
	}
	return effect.Commit(ctx, tx)
}

const grantRolesOption = "grant_roles"

func allowedGrants(dsn contracts.SecretValue, env string, grants []string) error {
	u, err := parseDSN(dsn, env)
	if err != nil {
		return err
	}
	allowed := strings.Split(u.Query().Get(grantRolesOption), ",")
	for _, g := range grants {
		if !slices.Contains(allowed, g) {
			return contracts.ErrGrantRejected
		}
	}
	return nil
}

func checkGrant(ctx context.Context, tx *sql.Tx, role string) error {
	exists, err := queryTargetBool(ctx, tx, targetStatement{"db.select pg_roles", queries.TargetRoleExists}, role)
	if err != nil {
		return err
	}
	if !exists {
		return contracts.ErrGrantRejected
	}
	privileged, err := queryTargetBool(ctx, tx, targetStatement{"db.select pg_roles", queries.TargetRolePrivileged}, role)
	if err != nil {
		return err
	}
	if privileged {
		return contracts.ErrGrantRejected
	}
	return nil
}

func scramVerifier(password []byte) (string, error) {
	salt := make([]byte, scramSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	salted, err := pbkdf2.Key(sha256.New, string(password), salt, scramIterations, sha256.Size)
	if err != nil {
		return "", err
	}
	mac := func(label string) []byte {
		h := hmac.New(sha256.New, salted)
		h.Write([]byte(label))
		return h.Sum(nil)
	}
	stored := sha256.Sum256(mac("Client Key"))
	encode := base64.StdEncoding.EncodeToString
	return fmt.Sprintf("SCRAM-SHA-256$%d:%s$%s:%s", scramIterations, encode(salt), encode(stored[:]), encode(mac("Server Key"))), nil
}

func validUntil(t time.Time) string { return pq.QuoteLiteral(t.UTC().Format(time.RFC3339)) }

func createStatement(account ports.DatabaseAccount) (string, error) {
	verifier, err := scramVerifier(account.Password.Reveal())
	if err != nil {
		return "", err
	}
	grants := make([]string, 0, len(account.GrantRoles))
	for _, g := range account.GrantRoles {
		grants = append(grants, pq.QuoteIdentifier(g))
	}
	return fmt.Sprintf(queries.TargetCreateRole, pq.QuoteIdentifier(account.Username), pq.QuoteLiteral(verifier),
		validUntil(account.ValidUntil), strings.Join(grants, ", ")), nil
}

func (p *PostgresProvisioner) Create(ctx context.Context, dsn contracts.SecretValue, account ports.DatabaseAccount) error {
	if !generatedUser.MatchString(account.Username) {
		return contracts.ErrInvalid
	}
	if err := allowedGrants(dsn, p.env, account.GrantRoles); err != nil {
		return err
	}
	statement, err := createStatement(account)
	if err != nil {
		return err
	}
	return p.with(ctx, "db.target create_role", dsn, func(ctx context.Context, pool *sql.DB) error {
		return inTx(ctx, pool, p.timeout, func(tx *sql.Tx) error {
			for _, g := range account.GrantRoles {
				if err := checkGrant(ctx, tx, g); err != nil {
					return err
				}
			}
			return execTarget(ctx, tx, targetStatement{"db.create pg_roles", queries.TargetCreateRole}, statement)
		})
	})
}

func (p *PostgresProvisioner) Extend(ctx context.Context, dsn contracts.SecretValue, username string, until time.Time) error {
	if !generatedUser.MatchString(username) {
		return contracts.ErrInvalid
	}
	return p.with(ctx, "db.target extend_role", dsn, func(ctx context.Context, pool *sql.DB) error {
		statement := fmt.Sprintf(queries.TargetExtendRole, pq.QuoteIdentifier(username), validUntil(until))
		return execTarget(ctx, pool, targetStatement{"db.alter pg_roles", queries.TargetExtendRole}, statement)
	})
}

func dropRole(ctx context.Context, pool *sql.DB, timeout time.Duration, username string) error {
	quoted := pq.QuoteIdentifier(username)
	for _, st := range []targetStatement{{"db.grant pg_roles", queries.TargetAdoptRole}, {"db.alter pg_roles", queries.TargetDisableRole}} {
		if err := execTarget(ctx, pool, st, fmt.Sprintf(st.template, quoted)); err != nil {
			return err
		}
	}
	terminate := targetStatement{"db.select pg_stat_activity", queries.TargetTerminateSessions}
	if err := execTarget(ctx, pool, terminate, terminate.template, username); err != nil {
		return err
	}
	return inTx(ctx, pool, timeout, func(tx *sql.Tx) error {
		for _, st := range []targetStatement{{"db.reassign pg_roles", queries.TargetReassignOwned}, {"db.drop pg_owned", queries.TargetDropOwned}, {"db.drop pg_roles", queries.TargetDropRole}} {
			if err := execTarget(ctx, tx, st, fmt.Sprintf(st.template, quoted)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (p *PostgresProvisioner) Revoke(ctx context.Context, dsn contracts.SecretValue, username string) error {
	if !generatedUser.MatchString(username) {
		return contracts.ErrInvalid
	}
	return p.with(ctx, "db.target drop_role", dsn, func(ctx context.Context, pool *sql.DB) error {
		exists, err := queryTargetBool(ctx, pool, targetStatement{"db.select pg_roles", queries.TargetRoleExists}, username)
		if err != nil || !exists {
			return err
		}
		return dropRole(ctx, pool, p.timeout, username)
	})
}
