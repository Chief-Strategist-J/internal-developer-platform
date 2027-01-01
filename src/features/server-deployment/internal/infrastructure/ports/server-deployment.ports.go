/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER DEPLOYMENT PORTS (V.3 role 10)

 1. Role:
    - Store, SSH, private key custody and repository archive capabilities.
*/
package ports

import (
	"context"
	"io"
	"time"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
)

type Store interface {
	LogStore
	Servers(ctx context.Context, tenantID, after string, limit int) ([]contracts.Server, error)
	Server(ctx context.Context, tenantID, id string) (contracts.Server, error)
	InsertServer(ctx context.Context, s contracts.Server, e contracts.Event) error
	TrustServer(ctx context.Context, tenantID, id string, e contracts.Event) error
	DeleteServer(ctx context.Context, tenantID, id string, e contracts.Event) error
	Apps(ctx context.Context, tenantID, after string, limit int) ([]contracts.App, error)
	App(ctx context.Context, tenantID, id string) (contracts.App, error)
	InsertApp(ctx context.Context, a contracts.App, r contracts.Release, e contracts.Event) error
	DeleteApp(ctx context.Context, tenantID, id string, e contracts.Event) error
	Releases(ctx context.Context, tenantID, appID, after string, limit int) ([]contracts.Release, error)
	Release(ctx context.Context, tenantID, id string) (contracts.Release, error)
	InsertRelease(ctx context.Context, r contracts.Release, e contracts.Event) error
	AppendLog(ctx context.Context, tenantID, releaseID, chunk string, maxBytes int) error
	Promote(ctx context.Context, r contracts.Release, e contracts.Event) error
	Fail(ctx context.Context, r contracts.Release, e contracts.Event) error
	ExpireStale(ctx context.Context, tenantID string, olderThan time.Duration) error
	UpdateServer(ctx context.Context, tenantID, id, name, web string, collectLogs *bool, e contracts.Event) error
	SetupRuns(ctx context.Context, tenantID, serverID, after string, limit int) ([]contracts.SetupRun, error)
	SetupRun(ctx context.Context, tenantID, serverID, id string) (contracts.SetupRun, error)
	InsertSetupRun(ctx context.Context, r contracts.SetupRun, e contracts.Event) error
	AppendSetupLog(ctx context.Context, tenantID, runID, chunk string, maxBytes int) error
	FinishSetupRun(ctx context.Context, r contracts.SetupRun, e contracts.Event) error
	LiveSites(ctx context.Context, tenantID, serverID string) ([]contracts.LiveSite, error)
	LockSites(ctx context.Context, tenantID, serverID string) (func(), error)
	HasCertificates(ctx context.Context, tenantID string) (bool, error)
	SetCertificate(ctx context.Context, tenantID, appID string, expires *time.Time, lastError string) error
	SetDNS(ctx context.Context, tenantID, appID string, r contracts.DNSRecord, e contracts.Event) error
	Audit(ctx context.Context, tenantID string, e contracts.Event) error
	Activity(ctx context.Context, tenantID, serverID, after string, limit int) ([]contracts.Activity, error)
	Jobs(ctx context.Context, tenantID, after string, limit int) ([]contracts.Job, error)
	Job(ctx context.Context, tenantID, id string) (contracts.Job, error)
	JobLog(ctx context.Context, tenantID, id string) (contracts.RuntimeLog, error)
	Integrations(ctx context.Context, tenantID, after string, limit int) ([]contracts.Integration, error)
	Integration(ctx context.Context, tenantID, name string) (contracts.Integration, error)
	SaveIntegration(ctx context.Context, tenantID string, i contracts.Integration, e contracts.Event) error
	DeleteIntegration(ctx context.Context, tenantID, name string, version int64, e contracts.Event) error
	InsertPlan(ctx context.Context, tenantID string, p contracts.Plan, e contracts.Event) error
	Plan(ctx context.Context, tenantID, id string) (contracts.Plan, error)
	Plans(ctx context.Context, tenantID, after string, limit int) ([]contracts.Plan, error)
	UpdatePlan(ctx context.Context, tenantID string, p contracts.Plan, e contracts.Event) error
	Components(ctx context.Context, tenantID, kind, after string, limit int) ([]contracts.Component, error)
	Component(ctx context.Context, tenantID, kind, id string) (contracts.Component, error)
	ServerComponents(ctx context.Context, tenantID, serverID string) ([]contracts.Component, error)
	SaveComponent(ctx context.Context, tenantID string, c contracts.Component, removed bool) error
	AdoptComponent(ctx context.Context, tenantID string, c contracts.Component, tokenHash string, e contracts.Event) error
	RevokeComponent(ctx context.Context, tenantID string, c contracts.Component, e contracts.Event) error
	InsertToken(ctx context.Context, tenantID, id, serverID, hash string, expires time.Time, e contracts.Event) error
	TokenServer(ctx context.Context, tenantID, hash string) (string, error)
	Checks(ctx context.Context, tenantID, serverID, appID, after string, limit int) ([]contracts.HealthCheck, error)
	InsertCheck(ctx context.Context, tenantID string, c contracts.HealthCheck, e contracts.Event) error
	DeleteCheck(ctx context.Context, tenantID, serverID, appID, id string, e contracts.Event) error
	Check(ctx context.Context, tenantID, id string) (contracts.HealthCheck, error)
	// AllChecks reads every tenant's checks, ordered by "tenantID/id", for the probe worker.
	AllChecks(ctx context.Context, afterKey string, limit int) ([]contracts.HealthCheck, error)
	Disconnect(ctx context.Context, tenantID, serverID string, e contracts.Event) error
	InsertCommand(ctx context.Context, tenantID string, c contracts.RemoteCommand) error
	Commands(ctx context.Context, tenantID, serverID, target, after string, limit int) ([]contracts.RemoteCommand, error)
	Events(ctx context.Context, tenantID, aggregate, subject, after string, limit int) ([]contracts.Activity, error)
	InsertDiscovery(ctx context.Context, j contracts.DiscoveryJob, e contracts.Event) error
	FinishDiscovery(ctx context.Context, j contracts.DiscoveryJob, e contracts.Event) error
	Discovery(ctx context.Context, tenantID, serverID, id string) (contracts.DiscoveryJob, error)
	LatestDiscovery(ctx context.Context, tenantID, serverID string) (contracts.DiscoveryJob, error)
	Discoveries(ctx context.Context, tenantID, serverID, after string, limit int) ([]contracts.DiscoveryJob, error)
	Settings(ctx context.Context, tenantID string) (contracts.SettingOverrides, int64, error)
	SaveSettings(ctx context.Context, tenantID string, o contracts.SettingOverrides, version int64, e contracts.Event) error
}

type Remote interface {
	Run(ctx context.Context, argv []string, stdin io.Reader, out io.Writer) error
	Close() error
}

type SSH interface {
	ValidateKey(privateKey []byte) error
	HostKey(ctx context.Context, s contracts.Server) (hostKey, fingerprint string, err error)
	Dial(ctx context.Context, s contracts.Server, privateKey []byte) (Remote, error)
	Resolve(ctx context.Context, host string) ([]string, error)
}

type Keys interface {
	Store(ctx context.Context, tenantID, path string, key []byte) error
	Read(ctx context.Context, tenantID, path string) ([]byte, error)
	Delete(ctx context.Context, tenantID, path string) error
}

type Source interface {
	Archive(ctx context.Context, tenantID, repositoryID, commitSHA string, maxBytes int) ([]byte, error)
}

// Images reads built images from the platform's own docker daemon.
type Images interface {
	Digest(ctx context.Context, tag string) (string, error)
	Save(ctx context.Context, tag string) (io.ReadCloser, error)
}

type Runs interface {
	Run(ctx context.Context, tenantID, runID string) (contracts.BuildRun, error)
}

// DNS reads and writes records through the tenant's saved provider settings.
type DNS interface {
	List(ctx context.Context, tenantID string, target contracts.DNSRecord, name string) ([]contracts.DNSEntry, error)
	Upsert(ctx context.Context, tenantID string, target contracts.DNSRecord, name string, ttl int) error
	Delete(ctx context.Context, tenantID string, target contracts.DNSRecord, name string, ttl int) error
}

type LogStore interface {
	LogHours(ctx context.Context, tenantID, serverID string, since time.Time) ([]contracts.LogHour, error)
	LogErrors(ctx context.Context, tenantID, serverID string, q contracts.LogSummaryQuery) ([]contracts.LogError, error)
	LogServers(ctx context.Context, afterKey string, limit int) ([]contracts.LogServer, error)
	LastLogTimes(ctx context.Context, tenantID, serverID string) (map[contracts.LogStream]time.Time, error)
	InsertLogs(ctx context.Context, tenantID, serverID string, lines []contracts.LogLine) error
	PurgeLogs(ctx context.Context, tenantID, serverID string, before time.Time) error
	Logs(ctx context.Context, tenantID, serverID string, q contracts.LogQuery) ([]contracts.LogLine, error)
}
