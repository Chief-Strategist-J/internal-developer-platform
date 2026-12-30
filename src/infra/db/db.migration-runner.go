/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MIGRATION DISCOVERY, SCHEMA LOCK & RUNNER (D-02, II.3, DC-117, DC-119)

 1. Role:
    - Discovers per-feature and platform migration bundles (up, down, check, meta) from an fs.FS, verifies every file
    against database/schema.lock, and applies pending bundles under one advisory lock.
 2. Invariants:
    - One runner at a time (advisory lock); an applied file edited later, a file missing from the lock, an unapplied
    version older than the newest applied one, or two files under one version per feature all stop the run.
    - A .check.sql that returns any row rolls the migration back (transactional) or stops the wave (non-transactional).
    - Filenames and checksums reach SQL only as bound parameters (DC-173).
    - Zero inline comments inside function bodies (C-01).
*/
package db

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"internal-developer-platform/src/infra/effect"
	"io/fs"
	"math/rand/v2"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/lib/pq"
	"gopkg.in/yaml.v3"

	"internal-developer-platform/src/infra/db/queries"
)

const (
	PlatformFeature = "platform"
	MetaFormat      = "idp-migration-meta/1"
	ContractRev     = "2.0"
	EnvProduction   = "production"
	EnvDevelopment  = "development"
	lockRelPath     = "database/schema.lock"
	platformMigDir  = "database/migrations"
	featuresDir     = "src/features"
	legacyKeyPrefix = "src/features/"
)

var (
	ErrRunnerBusy         = errors.New("another migration runner holds the advisory lock")
	ErrChecksumMismatch   = errors.New("migration file checksum does not match")
	ErrMissingFromLock    = errors.New("migration file missing from database/schema.lock")
	ErrLockStale          = errors.New("database/schema.lock lists a file that does not exist")
	ErrOutOfOrder         = errors.New("unapplied migration is older than the newest applied one")
	ErrDuplicateVersion   = errors.New("two migrations share one version in a feature")
	ErrCheckFailed        = errors.New("migration data check returned violating rows")
	ErrLockTimeout        = errors.New("migration could not obtain its locks within the retry budget")
	ErrSeedsInProduction  = errors.New("environment seeds are never applied in production")
	ErrSuperuserForbidden = errors.New("migrations must not run as a superuser outside development")
	ErrInvalidMeta        = errors.New("invalid migration bundle")
	ErrInvalidIndex       = errors.New("index is missing or invalid after migration")
	ErrAppliedFileMissing = errors.New("applied migration file no longer exists")
)

var (
	versionPattern = regexp.MustCompile(`^(\d{14})_[A-Za-z0-9_-]+\.(up|down|check)\.sql$`)
	metaPattern    = regexp.MustCompile(`^(\d{14})_[A-Za-z0-9_-]+\.meta\.yaml$`)
	forwardOnlyRe  = regexp.MustCompile(`(?m)^\s*--\s*forward-only:\s*(\S.*)$`)
	lockTimeoutRe  = regexp.MustCompile(`(?im)^\s*SET\s+(?:LOCAL\s+)?lock_timeout\s*(?:=|TO)\s*'([^']+)'`)
	stmtTimeoutRe  = regexp.MustCompile(`(?im)^\s*SET\s+(?:LOCAL\s+)?statement_timeout\s*(?:=|TO)\s*'([^']+)'`)
	ownTxRe        = regexp.MustCompile(`(?mi)^(?:BEGIN|COMMIT);[ \t]*$`)
	// Postgres puts an index in its table's schema and rejects a qualified index name: group 1 is the index, group 2 the schema.
	concurrentIdxRe  = regexp.MustCompile(`(?i)CREATE\s+(?:UNIQUE\s+)?INDEX\s+CONCURRENTLY\s+(?:IF\s+NOT\s+EXISTS\s+)?"?(\w+)"?\s+ON\s+(?:ONLY\s+)?"?(\w+)"?\."?\w+"?`)
	anyConcurrentRe  = regexp.MustCompile(`(?im)^\s*CREATE\s+(?:UNIQUE\s+)?INDEX\s+CONCURRENTLY`)
	roleIdentifierRe = regexp.MustCompile(`^[a-z][a-z0-9_]{1,62}$`)
	lockImpacts      = map[string]bool{"none": true, "low": true, "medium": true, "high": true}
	legacyKeyAliases = map[string]string{
		"platform/20261214160000_create_inventory_snapshots.up.sql":       "platform/20261214160000_create_idp_shared_inventory_snapshots.up.sql",
		"platform/20261214180000_create_environment_edge_settings.up.sql": "environment-management/20261214180000_create_environment_edge_settings.up.sql",
	}
)

type MetaLock struct {
	Object string `yaml:"object"`
	Mode   string `yaml:"mode"`
	Note   string `yaml:"note"`
}

type MetaReplica struct {
	WAL       string `yaml:"wal"`
	ReplayLag string `yaml:"replay_lag"`
}

type MigrationMeta struct {
	Format           string      `yaml:"format"`
	Migration        string      `yaml:"migration"`
	Feature          string      `yaml:"feature"`
	ContractRev      string      `yaml:"contract_rev"`
	Transactional    *bool       `yaml:"transactional"`
	LockTimeout      string      `yaml:"lock_timeout"`
	StatementTimeout string      `yaml:"statement_timeout"`
	LockImpact       string      `yaml:"lock_impact"`
	Locks            []MetaLock  `yaml:"locks"`
	ReplicaImpact    MetaReplica `yaml:"replica_impact"`
	Backfill         string      `yaml:"backfill"`
	Notes            string      `yaml:"notes"`
	Compatibility    string      `yaml:"compatibility"`
	Author           string      `yaml:"author"`
	Reviewers        []string    `yaml:"reviewers"`
	RunAs            string      `yaml:"run_as"`
}

type FeatureMigration struct {
	Feature  string
	Filename string
	Path     string
	SHA256   string
	Version  string
	Up       string
	Down     string
	HasDown  bool
	Check    string
	HasCheck bool
	Meta     *MigrationMeta
	HasMeta  bool
	Files    map[string]string
}

func (m FeatureMigration) Key() string { return m.Feature + "/" + m.Filename }

func (m FeatureMigration) Transactional() bool {
	return m.Meta == nil || m.Meta.Transactional == nil || *m.Meta.Transactional
}

type SchemaLockFile struct {
	Version       string            `json:"version"`
	LastMigration string            `json:"last_migration"`
	LegacyUntil   string            `json:"legacy_until"`
	Checksums     map[string]string `json:"checksums"`
}

func sha256Hex(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func DiscoverUpMigrations(repoRoot string) ([]FeatureMigration, error) {
	return DiscoverMigrations(os.DirFS(repoRoot))
}

func DiscoverMigrations(fsys fs.FS) ([]FeatureMigration, error) {
	var out []FeatureMigration
	platform, err := scanMigrationDir(fsys, platformMigDir, PlatformFeature)
	if err != nil {
		return nil, err
	}
	out = append(out, platform...)
	entries, err := fs.ReadDir(fsys, featuresDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		items, readErr := scanMigrationDir(fsys, path.Join(featuresDir, entry.Name(), "database", "migrations"), entry.Name())
		if readErr != nil {
			return nil, readErr
		}
		out = append(out, items...)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Filename == out[j].Filename {
			return out[i].Feature < out[j].Feature
		}
		return out[i].Filename < out[j].Filename
	})
	return out, checkVersionsUnique(out)
}

func checkVersionsUnique(migs []FeatureMigration) error {
	seen := map[string]string{}
	for _, m := range migs {
		id := m.Feature + "@" + m.Version
		if prev, dup := seen[id]; dup {
			return fmt.Errorf("%w: %s and %s share version %s", ErrDuplicateVersion, prev, m.Filename, m.Version)
		}
		seen[id] = m.Filename
	}
	return nil
}

func scanMigrationDir(fsys fs.FS, dir, feature string) ([]FeatureMigration, error) {
	files, err := fs.ReadDir(fsys, dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	ups, err := collectUps(dir, files)
	if err != nil {
		return nil, err
	}
	var out []FeatureMigration
	for base := range ups {
		m, loadErr := loadMigration(fsys, dir, feature, base)
		if loadErr != nil {
			return nil, loadErr
		}
		out = append(out, m)
	}
	return out, nil
}

func collectUps(dir string, files []fs.DirEntry) (map[string]bool, error) {
	ups := map[string]bool{}
	for _, f := range files {
		if !f.IsDir() && strings.HasSuffix(f.Name(), ".up.sql") {
			ups[strings.TrimSuffix(f.Name(), ".up.sql")] = true
		}
	}
	for _, f := range files {
		if f.IsDir() {
			continue
		}
		name := f.Name()
		if !versionPattern.MatchString(name) && !metaPattern.MatchString(name) {
			return nil, fmt.Errorf("%w: %s/%s does not match {yyyymmddhhmmss}_{verb}_{object}.(up|down|check).sql|.meta.yaml", ErrInvalidMeta, dir, name)
		}
		base := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(name, ".up.sql"), ".down.sql"), ".check.sql"), ".meta.yaml")
		if !ups[base] {
			return nil, fmt.Errorf("%w: %s/%s has no matching .up.sql", ErrInvalidMeta, dir, name)
		}
	}
	return ups, nil
}

func readBundleFile(fsys fs.FS, dir, name string, m *FeatureMigration) (string, bool, error) {
	raw, err := fs.ReadFile(fsys, path.Join(dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	m.Files[m.Feature+"/"+name] = sha256Hex(raw)
	return string(raw), true, nil
}

func loadMigration(fsys fs.FS, dir, feature, base string) (FeatureMigration, error) {
	m := FeatureMigration{Feature: feature, Filename: base + ".up.sql", Version: base[:14], Files: map[string]string{}}
	m.Path = path.Join(dir, m.Filename)
	read := func(suffix string) (string, bool, error) { return readBundleFile(fsys, dir, base+suffix, &m) }
	var err error
	if m.Up, _, err = read(".up.sql"); err != nil {
		return m, err
	}
	m.SHA256 = m.Files[m.Key()]
	if m.Down, m.HasDown, err = read(".down.sql"); err != nil {
		return m, err
	}
	if m.Check, m.HasCheck, err = read(".check.sql"); err != nil {
		return m, err
	}
	rawMeta, hasMeta, err := read(".meta.yaml")
	if err != nil {
		return m, err
	}
	m.HasMeta = hasMeta
	if hasMeta && strings.Contains(rawMeta, "format:") {
		meta, parseErr := parseMeta(rawMeta)
		if parseErr != nil {
			return m, fmt.Errorf("%w: %s/%s.meta.yaml: %v", ErrInvalidMeta, dir, base, parseErr)
		}
		m.Meta = meta
	}
	return m, nil
}

func parseMeta(raw string) (*MigrationMeta, error) {
	dec := yaml.NewDecoder(strings.NewReader(raw))
	dec.KnownFields(true)
	var meta MigrationMeta
	if err := dec.Decode(&meta); err != nil {
		return nil, err
	}
	return &meta, nil
}

func readLock(fsys fs.FS) (SchemaLockFile, error) {
	var lock SchemaLockFile
	raw, err := fs.ReadFile(fsys, lockRelPath)
	if err != nil {
		return lock, err
	}
	err = json.Unmarshal(raw, &lock)
	return lock, err
}

func VerifySchemaLock(repoRoot string) error {
	return VerifyLock(os.DirFS(repoRoot))
}

func VerifyLock(fsys fs.FS) error {
	lock, err := readLock(fsys)
	if err != nil {
		return err
	}
	migs, err := DiscoverMigrations(fsys)
	if err != nil {
		return err
	}
	return verifyAgainstLock(lock, migs)
}

func verifyAgainstLock(lock SchemaLockFile, migs []FeatureMigration) error {
	have := map[string]bool{}
	for _, m := range migs {
		for key, sum := range m.Files {
			have[key] = true
			recorded, ok := lock.Checksums[key]
			if !ok {
				return fmt.Errorf("%w: %s", ErrMissingFromLock, key)
			}
			if recorded != sum {
				return fmt.Errorf("%w: %s", ErrChecksumMismatch, key)
			}
		}
	}
	for key := range lock.Checksums {
		if !have[key] {
			return fmt.Errorf("%w: %s", ErrLockStale, key)
		}
	}
	return nil
}

func GenerateSchemaLock(fsys fs.FS) (SchemaLockFile, error) {
	migs, err := DiscoverMigrations(fsys)
	if err != nil {
		return SchemaLockFile{}, err
	}
	prev, prevErr := readLock(fsys)
	if prevErr != nil && !errors.Is(prevErr, fs.ErrNotExist) {
		return SchemaLockFile{}, prevErr
	}
	lock := SchemaLockFile{Version: prev.Version, LegacyUntil: prev.LegacyUntil, Checksums: map[string]string{}}
	if lock.Version == "" {
		lock.Version = "3.0.0"
	}
	for _, m := range migs {
		for key, sum := range m.Files {
			lock.Checksums[key] = sum
		}
		if m.Version > lock.LastMigration {
			lock.LastMigration = m.Version
		}
	}
	if lock.LegacyUntil == "" {
		lock.LegacyUntil = lock.LastMigration
	}
	return lock, nil
}

func MarshalSchemaLock(lock SchemaLockFile) ([]byte, error) {
	raw, err := json.MarshalIndent(lock, "", "    ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

func ValidateBundles(fsys fs.FS) error {
	lock, err := readLock(fsys)
	if err != nil {
		return err
	}
	migs, err := DiscoverMigrations(fsys)
	if err != nil {
		return err
	}
	if err := verifyAgainstLock(lock, migs); err != nil {
		return err
	}
	for _, m := range migs {
		if err := validateBundle(m, lock.LegacyUntil); err != nil {
			return err
		}
	}
	return nil
}

func validateBundle(m FeatureMigration, legacyUntil string) error {
	fail := func(format string, args ...any) error {
		return fmt.Errorf("%w: %s: %s", ErrInvalidMeta, m.Key(), fmt.Sprintf(format, args...))
	}
	if m.Meta == nil {
		if m.Version <= legacyUntil {
			return nil
		}
		return fail("version is after legacy_until=%s and has no .meta.yaml with format: %s", legacyUntil, MetaFormat)
	}
	for _, violation := range []string{identityViolation(m), operationalViolation(m.Meta), reviewViolation(m.Meta)} {
		if violation != "" {
			return fail("%s", violation)
		}
	}
	return validateBundleFiles(m, fail)
}

func identityViolation(m FeatureMigration) string {
	meta := m.Meta
	switch {
	case meta.Format != MetaFormat:
		return "format must be " + MetaFormat
	case meta.Migration != m.Version:
		return fmt.Sprintf("migration %q must equal version %s", meta.Migration, m.Version)
	case meta.Feature != m.Feature:
		return fmt.Sprintf("feature %q must equal %s", meta.Feature, m.Feature)
	case meta.ContractRev != ContractRev:
		return fmt.Sprintf("contract_rev must be %q", ContractRev)
	}
	return ""
}

func operationalViolation(meta *MigrationMeta) string {
	switch {
	case meta.Transactional == nil:
		return "transactional is required"
	case meta.LockTimeout == "" || meta.StatementTimeout == "":
		return "lock_timeout and statement_timeout are required"
	case !lockImpacts[meta.LockImpact]:
		return "lock_impact must be none|low|medium|high"
	case len(meta.Locks) == 0:
		return "locks needs at least one entry (mode: none when the change takes no lock)"
	case meta.ReplicaImpact.WAL == "" || meta.ReplicaImpact.ReplayLag == "":
		return "replica_impact.wal and replica_impact.replay_lag are required"
	case meta.Backfill == "":
		return "backfill is required (none or a workflow reference)"
	case meta.Compatibility != "n_minus_1":
		return "compatibility must be n_minus_1"
	}
	return ""
}

func reviewViolation(meta *MigrationMeta) string {
	switch {
	case meta.Author == "":
		return "author is required"
	case meta.RunAs != "" && !roleIdentifierRe.MatchString(meta.RunAs):
		return "run_as must be a role identifier"
	}
	for _, lock := range meta.Locks {
		if lock.Object == "" || lock.Mode == "" {
			return "every lock needs object and mode"
		}
	}
	reviewers := map[string]bool{}
	for _, reviewer := range meta.Reviewers {
		if strings.TrimSpace(reviewer) != "" {
			reviewers[reviewer] = true
		}
	}
	if len(reviewers) < 2 {
		return "at least two distinct reviewers are required (DC-19)"
	}
	return ""
}

func validateBundleFiles(m FeatureMigration, fail func(string, ...any) error) error {
	if !m.HasCheck {
		return fail("a .check.sql data check is required")
	}
	if stmts := SplitStatements(m.Check); len(stmts) != 1 {
		return fail(".check.sql must hold exactly one statement, found %d", len(stmts))
	}
	if !m.HasDown {
		return fail("a .down.sql is required (or a file holding only '-- forward-only: <reason>')")
	}
	if len(SplitStatements(m.Down)) == 0 && !forwardOnlyRe.MatchString(m.Down) {
		return fail(".down.sql is empty and has no '-- forward-only: <reason>' header")
	}
	if got := lockTimeoutRe.FindStringSubmatch(m.Up); got == nil || got[1] != m.Meta.LockTimeout {
		return fail("up must SET lock_timeout to the meta value %q", m.Meta.LockTimeout)
	}
	if got := stmtTimeoutRe.FindStringSubmatch(m.Up); got == nil || got[1] != m.Meta.StatementTimeout {
		return fail("up must SET statement_timeout to the meta value %q", m.Meta.StatementTimeout)
	}
	if !m.Transactional() && len(anyConcurrentRe.FindAllString(m.Up, -1)) != len(concurrentIdxRe.FindAllString(m.Up, -1)) {
		return fail("CREATE INDEX CONCURRENTLY must name the index and a schema-qualified table so validity can be verified")
	}
	return nil
}

func SplitStatements(src string) []string {
	var out []string
	var cur strings.Builder
	flush := func() {
		if strings.TrimSpace(stripComments(cur.String())) != "" {
			out = append(out, strings.TrimSpace(cur.String()))
		}
		cur.Reset()
	}
	for i := 0; i < len(src); {
		end := tokenEnd(src, i)
		cur.WriteString(src[i:end])
		if src[i] == ';' {
			flush()
		}
		i = end
	}
	flush()
	return out
}

func tokenEnd(src string, i int) int {
	switch c := src[i]; {
	case strings.HasPrefix(src[i:], "--"):
		if end := strings.IndexByte(src[i:], '\n'); end >= 0 {
			return i + end
		}
		return len(src)
	case strings.HasPrefix(src[i:], "/*"):
		if end := strings.Index(src[i+2:], "*/"); end >= 0 {
			return i + end + 4
		}
		return len(src)
	case c == '\'' || c == '"':
		return closingQuote(src, i, c)
	case c == '$':
		return dollarEnd(src, i)
	}
	return i + 1
}

func dollarEnd(src string, i int) int {
	tag := dollarTag(src[i:])
	if tag == "" {
		return i + 1
	}
	if end := strings.Index(src[i+len(tag):], tag); end >= 0 {
		return i + 2*len(tag) + end
	}
	return len(src)
}

func closingQuote(src string, start int, quote byte) int {
	for i := start + 1; i < len(src); i++ {
		if src[i] == quote {
			if i+1 < len(src) && src[i+1] == quote {
				i++
				continue
			}
			return i + 1
		}
	}
	return len(src)
}

var dollarTagRe = regexp.MustCompile(`^\$(?:[A-Za-z_][A-Za-z0-9_]*)?\$`)

func dollarTag(s string) string { return dollarTagRe.FindString(s) }

var commentRe = regexp.MustCompile(`(?s)--[^\n]*|/\*.*?\*/`)

func stripComments(s string) string { return commentRe.ReplaceAllString(s, "") }

type RunnerOptions struct {
	Env         string
	Operator    string
	LockRetries int
	LockBackoff time.Duration
	RolesSQL    string
	RolesConfig map[string]string
	Logf        func(format string, args ...any)
}

type Runner struct {
	DB   *sql.DB
	FS   fs.FS
	Opts RunnerOptions
}

type appliedRow struct {
	Checksum sql.NullString
}

func (r *Runner) logf(format string, args ...any) {
	if r.Opts.Logf != nil {
		r.Opts.Logf(format, args...)
	}
}

func (r *Runner) bundles() ([]FeatureMigration, error) {
	lock, err := readLock(r.FS)
	if err != nil {
		return nil, err
	}
	migs, err := DiscoverMigrations(r.FS)
	if err != nil {
		return nil, err
	}
	if err := verifyAgainstLock(lock, migs); err != nil {
		return nil, err
	}
	for _, m := range migs {
		if err := validateBundle(m, lock.LegacyUntil); err != nil {
			return nil, err
		}
	}
	return migs, nil
}

func (r *Runner) Up(ctx context.Context) ([]string, error) {
	migs, err := r.bundles()
	if err != nil {
		return nil, err
	}
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	if err := r.guardRole(ctx, conn); err != nil {
		return nil, err
	}
	var held bool
	if err := conn.QueryRowContext(ctx, queries.TryAdvisoryLockSQL, queries.MigrationLockName).Scan(&held); err != nil {
		return nil, err
	}
	if !held {
		return nil, ErrRunnerBusy
	}
	defer func() {
		_, _ = conn.ExecContext(context.WithoutCancel(ctx), queries.AdvisoryUnlockSQL, queries.MigrationLockName)
	}()
	return r.applyPending(ctx, conn, migs)
}

func (r *Runner) applyPending(ctx context.Context, conn *sql.Conn, migs []FeatureMigration) ([]string, error) {
	if err := r.applyRoles(ctx, conn); err != nil {
		return nil, err
	}
	if err := ensureTrackingTable(ctx, conn); err != nil {
		return nil, err
	}
	applied, err := loadApplied(ctx, conn)
	if err != nil {
		return nil, err
	}
	pending, err := planPending(migs, applied)
	if err != nil {
		return nil, err
	}
	if err := adoptLegacyChecksums(ctx, conn, migs, applied); err != nil {
		return nil, err
	}
	var done []string
	for _, m := range pending {
		r.logf("[MIGRATE] applying %s", m.Key())
		if err := r.applyOne(ctx, conn, m); err != nil {
			return done, fmt.Errorf("%s: %w", m.Key(), err)
		}
		done = append(done, m.Key())
	}
	return done, nil
}

func (r *Runner) guardRole(ctx context.Context, conn *sql.Conn) error {
	var super bool
	if err := conn.QueryRowContext(ctx, queries.CurrentRoleSuperSQL).Scan(&super); err != nil {
		return err
	}
	if super && r.Opts.Env != EnvDevelopment {
		return ErrSuperuserForbidden
	}
	return nil
}

func (r *Runner) applyRoles(ctx context.Context, conn *sql.Conn) error {
	if strings.TrimSpace(r.Opts.RolesSQL) == "" {
		return nil
	}
	settings := map[string]string{"idp.env": r.Opts.Env}
	for k, v := range r.Opts.RolesConfig {
		settings[k] = v
	}
	for k, v := range settings {
		if _, err := conn.ExecContext(ctx, queries.SetConfigSessionSQL, k, v); err != nil {
			return err
		}
	}
	_, err := conn.ExecContext(ctx, r.Opts.RolesSQL)
	for k := range settings {
		_, _ = conn.ExecContext(context.WithoutCancel(ctx), queries.SetConfigSessionSQL, k, "")
	}
	return err
}

func ensureTrackingTable(ctx context.Context, conn *sql.Conn) error {
	for _, stmt := range queries.EnsureTrackingTableSQL {
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	var hasChecksum bool
	if err := conn.QueryRowContext(ctx, queries.TrackingHasChecksumSQL).Scan(&hasChecksum); err != nil {
		return err
	}
	if hasChecksum {
		return nil
	}
	_, err := conn.ExecContext(ctx, queries.UpgradeTrackingTableSQL)
	return err
}

func normalizeLegacyKey(filename string) string {
	key := filename
	if strings.HasPrefix(filename, legacyKeyPrefix) {
		rest := strings.TrimPrefix(filename, legacyKeyPrefix)
		if feature, tail, ok := strings.Cut(rest, "/database/migrations/"); ok {
			key = feature + "/" + tail
		}
	}
	if canonical, ok := legacyKeyAliases[key]; ok {
		return canonical
	}
	return key
}

type appliedRecord struct {
	name string
	row  appliedRow
}

func selectApplied(ctx context.Context, conn *sql.Conn) ([]appliedRecord, error) {
	rows, err := conn.QueryContext(ctx, queries.SelectAppliedSQL)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var recs []appliedRecord
	for rows.Next() {
		var rc appliedRecord
		if err := rows.Scan(&rc.name, &rc.row.Checksum); err != nil {
			return nil, err
		}
		recs = append(recs, rc)
	}
	return recs, rows.Err()
}

func loadApplied(ctx context.Context, conn *sql.Conn) (map[string]appliedRow, error) {
	recs, err := selectApplied(ctx, conn)
	if err != nil {
		return nil, err
	}
	out := map[string]appliedRow{}
	for _, rc := range recs {
		key := normalizeLegacyKey(rc.name)
		if key != rc.name {
			if _, err := conn.ExecContext(ctx, queries.RenameAppliedSQL, key, rc.name); err != nil {
				return nil, err
			}
		}
		if prev, ok := out[key]; ok && prev.Checksum.Valid {
			continue
		}
		out[key] = rc.row
	}
	return out, nil
}

func planPending(migs []FeatureMigration, applied map[string]appliedRow) ([]FeatureMigration, error) {
	byKey := map[string]FeatureMigration{}
	for _, m := range migs {
		byKey[m.Key()] = m
	}
	newest := ""
	for key, row := range applied {
		m, ok := byKey[key]
		if !ok {
			return nil, fmt.Errorf("%w: %s", ErrAppliedFileMissing, key)
		}
		if row.Checksum.Valid && row.Checksum.String != m.SHA256 {
			return nil, fmt.Errorf("%w: %s was edited after it was applied", ErrChecksumMismatch, key)
		}
		if m.Version > newest {
			newest = m.Version
		}
	}
	var pending []FeatureMigration
	for _, m := range migs {
		if _, done := applied[m.Key()]; done {
			continue
		}
		if m.Version < newest {
			return nil, fmt.Errorf("%w: %s (version %s) is older than applied version %s", ErrOutOfOrder, m.Key(), m.Version, newest)
		}
		pending = append(pending, m)
	}
	return pending, nil
}

func adoptLegacyChecksums(ctx context.Context, conn *sql.Conn, migs []FeatureMigration, applied map[string]appliedRow) error {
	for _, m := range migs {
		row, done := applied[m.Key()]
		if !done || row.Checksum.Valid {
			continue
		}
		if _, err := conn.ExecContext(ctx, queries.AdoptChecksumSQL, m.SHA256, m.Version, m.Key()); err != nil {
			return err
		}
	}
	return nil
}

func isLockNotAvailable(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "55P03"
}

func (r *Runner) applyOne(ctx context.Context, conn *sql.Conn, m FeatureMigration) error {
	var lastErr error
	for attempt := 0; attempt <= r.Opts.LockRetries; attempt++ {
		started := time.Now()
		rows, err := r.attempt(ctx, conn, m)
		resetSession(ctx, conn)
		if err == nil {
			return r.record(ctx, conn, m, applyOutcome{time.Since(started), attempt, rows})
		}
		if !isLockNotAvailable(err) {
			return err
		}
		lastErr = err
		r.logf("[MIGRATE] %s lock_timeout hit (attempt %d), backing off", m.Key(), attempt+1)
		if sleepErr := sleepJitter(ctx, r.Opts.LockBackoff); sleepErr != nil {
			return sleepErr
		}
	}
	return fmt.Errorf("%w: %v", ErrLockTimeout, lastErr)
}

func sleepJitter(ctx context.Context, base time.Duration) error {
	delay := base + time.Duration(rand.Int64N(int64(base)+1))
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func resetSession(ctx context.Context, conn *sql.Conn) {
	if _, err := conn.ExecContext(context.WithoutCancel(ctx), queries.ResetSessionSQL); err != nil {
		_ = conn.Raw(func(any) error { return driver.ErrBadConn })
	}
}

func (r *Runner) attempt(ctx context.Context, conn *sql.Conn, m FeatureMigration) (int64, error) {
	if m.Transactional() {
		return r.attemptTx(ctx, conn, m)
	}
	return r.attemptNonTx(ctx, conn, m)
}

func runAsRole(m FeatureMigration) string {
	if m.Meta == nil {
		return ""
	}
	return m.Meta.RunAs
}

func (r *Runner) attemptTx(ctx context.Context, conn *sql.Conn, m FeatureMigration) (int64, error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	if role := runAsRole(m); role != "" {
		if _, err := tx.ExecContext(ctx, "SET LOCAL ROLE "+pq.QuoteIdentifier(role)); err != nil {
			return 0, err
		}
	}
	if _, err := tx.ExecContext(ctx, ownTxRe.ReplaceAllString(m.Up, "")); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, queries.ResetRoleSQL); err != nil {
		return 0, err
	}
	if err := runCheck(ctx, tx, m); err != nil {
		return 0, err
	}
	var rows int64
	if err := tx.QueryRowContext(ctx, queries.RowsTouchedSQL).Scan(&rows); err != nil {
		return 0, err
	}
	if err := recordTx(ctx, tx, m, r.Opts.Operator, rows); err != nil {
		return 0, err
	}
	return rows, effect.Commit(ctx, tx)
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func runCheck(ctx context.Context, q queryer, m FeatureMigration) error {
	if !m.HasCheck {
		return nil
	}
	rows, err := q.QueryContext(ctx, m.Check)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	cols, err := rows.Columns()
	if err != nil {
		return err
	}
	if !rows.Next() {
		return rows.Err()
	}
	vals := make([]sql.NullString, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return err
	}
	parts := make([]string, len(cols))
	for i, c := range cols {
		parts[i] = c + "=" + vals[i].String
	}
	return fmt.Errorf("%w: first row %s", ErrCheckFailed, strings.Join(parts, ", "))
}

func (r *Runner) attemptNonTx(ctx context.Context, conn *sql.Conn, m FeatureMigration) (int64, error) {
	if role := runAsRole(m); role != "" {
		if _, err := conn.ExecContext(ctx, "SET ROLE "+pq.QuoteIdentifier(role)); err != nil {
			return 0, err
		}
		defer func() {
			if _, err := conn.ExecContext(context.WithoutCancel(ctx), queries.ResetRoleSQL); err != nil {
				_ = conn.Raw(func(any) error { return driver.ErrBadConn })
			}
		}()
	}
	for _, stmt := range SplitStatements(m.Up) {
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			return 0, err
		}
	}
	if err := verifyConcurrentIndexes(ctx, conn, m.Up); err != nil {
		return 0, err
	}
	if _, err := conn.ExecContext(ctx, queries.ResetRoleSQL); err != nil {
		_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		return 0, err
	}
	return 0, runCheck(ctx, conn, m)
}

func verifyConcurrentIndexes(ctx context.Context, conn *sql.Conn, up string) error {
	for _, match := range concurrentIdxRe.FindAllStringSubmatch(up, -1) {
		var valid sql.NullBool
		index := match[2] + "." + match[1]
		if err := conn.QueryRowContext(ctx, queries.IndexValiditySQL, index).Scan(&valid); err != nil {
			return err
		}
		if !valid.Valid || !valid.Bool {
			return fmt.Errorf("%w: %s", ErrInvalidIndex, index)
		}
	}
	return nil
}

func recordTx(ctx context.Context, tx *sql.Tx, m FeatureMigration, operator string, rows int64) error {
	_, err := tx.ExecContext(ctx, queries.InsertAppliedSQL, m.Key(), m.Version, m.SHA256, int64(0), 0, rows, operator)
	return err
}

type applyOutcome struct {
	took    time.Duration
	retries int
	rows    int64
}

func (r *Runner) record(ctx context.Context, conn *sql.Conn, m FeatureMigration, out applyOutcome) error {
	if m.Transactional() {
		_, err := conn.ExecContext(ctx, queries.FinishAppliedSQL, out.took.Milliseconds(), out.retries, m.Key())
		return err
	}
	_, err := conn.ExecContext(ctx, queries.InsertAppliedSQL, m.Key(), m.Version, m.SHA256, out.took.Milliseconds(), out.retries, out.rows, r.Opts.Operator)
	return err
}

func (r *Runner) ApplySeeds(ctx context.Context, set string) ([]string, error) {
	if r.Opts.Env == EnvProduction {
		return nil, ErrSeedsInProduction
	}
	if set != "dev" && set != "test" {
		return nil, fmt.Errorf("seed set must be dev or test, got %q", set)
	}
	files, err := fs.Glob(r.FS, path.Join(featuresDir, "*", "database", "seeds", set, "*.sql"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	var applied []string
	for _, file := range files {
		raw, readErr := fs.ReadFile(r.FS, file)
		if readErr != nil {
			return applied, readErr
		}
		if _, execErr := r.DB.ExecContext(ctx, string(raw)); execErr != nil {
			return applied, fmt.Errorf("%s: %w", file, execErr)
		}
		applied = append(applied, file)
	}
	return applied, nil
}
