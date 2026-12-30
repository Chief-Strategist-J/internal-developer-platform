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
	Servers(ctx context.Context, tenantID string, limit int) ([]contracts.Server, error)
	Server(ctx context.Context, tenantID, id string) (contracts.Server, error)
	InsertServer(ctx context.Context, s contracts.Server, e contracts.Event) error
	TrustServer(ctx context.Context, tenantID, id string, e contracts.Event) error
	DeleteServer(ctx context.Context, tenantID, id string, e contracts.Event) error
	Apps(ctx context.Context, tenantID string, limit int) ([]contracts.App, error)
	App(ctx context.Context, tenantID, id string) (contracts.App, error)
	InsertApp(ctx context.Context, a contracts.App, r contracts.Release, e contracts.Event) error
	DeleteApp(ctx context.Context, tenantID, id string, e contracts.Event) error
	Releases(ctx context.Context, tenantID, appID string, limit int) ([]contracts.Release, error)
	Release(ctx context.Context, tenantID, id string) (contracts.Release, error)
	InsertRelease(ctx context.Context, r contracts.Release, e contracts.Event) error
	AppendLog(ctx context.Context, tenantID, releaseID, chunk string, maxBytes int) error
	Promote(ctx context.Context, r contracts.Release, e contracts.Event) error
	Fail(ctx context.Context, r contracts.Release, e contracts.Event) error
	ExpireStale(ctx context.Context, tenantID string, olderThan time.Duration) error
	SetWebServer(ctx context.Context, tenantID, id, web string, e contracts.Event) error
	SetupRuns(ctx context.Context, tenantID, serverID string, limit int) ([]contracts.SetupRun, error)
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
