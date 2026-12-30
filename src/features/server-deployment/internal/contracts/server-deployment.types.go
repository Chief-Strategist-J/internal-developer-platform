/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER DEPLOYMENT TYPES (V.3 role 04)

 1. Role:
    - Entities, requests, tunable config and feature constants. Private keys are accepted on register only and never returned.
*/
package contracts

import "time"

const (
	FeatureName       = "server-deployment"
	DBSchema          = "server_deployment"
	DBRole            = "svc_server_deployment"
	PathID            = "id"
	RootUser          = "root"
	DefaultDockerfile = "Dockerfile"
	SecretPathPrefix  = FeatureName + "/"

	PathSettings      = "/api/v1/server-deployment/settings"
	SettingsAggregate = "settings"
	SourcePlatform    = "platform"
	SourceTenant      = "tenant"
	PathServers       = "/api/v1/server-deployment/servers"
	PathServerByID    = PathServers + "/{id}"
	PathServerTrust   = PathServerByID + "/trust"
	PathServerTest    = PathServerByID + "/test"
	PathApps          = "/api/v1/server-deployment/apps"
	PathAppByID       = PathApps + "/{id}"
	PathServerSetup   = PathServerByID + "/setup"
	PathSetupRuns     = PathServerByID + "/setup-runs"
	PathSetupRun      = PathSetupRuns + "/{runId}"
	PathServerStat    = PathServerByID + "/status"
	PathAppCert       = PathAppByID + "/certificate"
	PathAppDNS        = PathAppByID + "/dns"
	PathAppDeploy     = PathAppByID + "/deploy"
	PathAppRollback   = PathAppByID + "/rollback"
	PathAppReleases   = PathAppByID + "/releases"
	PathAppLogs       = PathAppByID + "/logs"
	PathReleaseByID   = "/api/v1/server-deployment/releases/{id}"
	PathRunID         = "runId"

	WebNginx    = "nginx"
	WebApache   = "apache"
	WebTraefik  = "traefik"
	WebNone     = "none"
	WebCaddy    = "caddy"
	WebHAProxy  = "haproxy"
	WebEnvoy    = "envoy"
	WebLighttpd = "lighttpd"

	SourceCommit = "commit"
	SourceImage  = "image"

	RuntimeDocker     = "docker"
	RuntimeKubernetes = "kubernetes"

	SetupRunning   = "RUNNING"
	SetupSucceeded = "SUCCEEDED"
	SetupFailed    = "FAILED"

	CertNone     = "NONE"
	CertActive   = "ACTIVE"
	CertExpiring = "EXPIRING"
	CertExpired  = "EXPIRED"
	CertFailed   = "FAILED"

	DNSNotConfigured = "NOT_CONFIGURED"
	DNSActive        = "ACTIVE"
	DNSPending       = "PENDING"
	DNSMissing       = "MISSING"
	DNSConflict      = "CONFLICT"

	RunReady = "READY"

	StatusDeploying  = "DEPLOYING"
	StatusLive       = "LIVE"
	StatusFailed     = "FAILED"
	StatusSuperseded = "SUPERSEDED"

	eventPrefix          = FeatureName + ".audit."
	eventSuffix          = ".v1"
	EventServerAdded     = eventPrefix + "server_registered" + eventSuffix
	EventServerTrusted   = eventPrefix + "server_host_key_trusted" + eventSuffix
	EventServerRemoved   = eventPrefix + "server_removed" + eventSuffix
	EventDeployRequested = eventPrefix + "deploy_requested" + eventSuffix
	EventDeploySucceeded = eventPrefix + "deploy_succeeded" + eventSuffix
	EventDeployFailed    = eventPrefix + "deploy_failed" + eventSuffix
	EventAppRemoved      = eventPrefix + "app_removed" + eventSuffix
	EventWebServerSet    = eventPrefix + "server_web_server_changed" + eventSuffix
	EventSettingsSaved   = eventPrefix + "settings_saved" + eventSuffix
	EventSetupRequested  = eventPrefix + "server_setup_requested" + eventSuffix
	EventSetupSucceeded  = eventPrefix + "server_setup_succeeded" + eventSuffix
	EventSetupFailed     = eventPrefix + "server_setup_failed" + eventSuffix
	EventCertRequested   = eventPrefix + "certificate_requested" + eventSuffix
	EventDNSRequested    = eventPrefix + "dns_record_requested" + eventSuffix
	AggregateServer      = "server"
	AggregateApp         = "app"
)

type SettingOverrides struct {
	ACMEDirectoryURL    string `json:"acme_directory_url,omitempty"`
	ACMEEmail           string `json:"acme_email,omitempty"`
	ACMEHTTPPort        int    `json:"acme_http_port,omitempty"`
	TraefikImage        string `json:"traefik_image,omitempty"`
	CertAlertWindowDays int    `json:"cert_alert_window_days,omitempty"`
}

type UpdateSettingsRequest struct {
	SettingOverrides
	Version int64 `json:"version"`
	Reset   bool  `json:"reset,omitempty"`
}

type Setting struct {
	Value  any    `json:"value"`
	Source string `json:"source"`
}

type SettingsView struct {
	Settings map[string]Setting `json:"settings"`
	Version  int64              `json:"version"`
}

type Config struct {
	SSHDefaultPort        int    `yaml:"ssh_default_port"`
	SSHDialTimeoutSeconds int    `yaml:"ssh_dial_timeout_seconds"`
	CommandTimeoutSeconds int    `yaml:"command_timeout_seconds"`
	DeployTimeoutSeconds  int    `yaml:"deploy_timeout_seconds"`
	StartupCheckSeconds   int    `yaml:"startup_check_seconds"`
	LogFlushSeconds       int    `yaml:"log_flush_seconds"`
	MaxLogBytes           int    `yaml:"max_log_bytes"`
	RuntimeLogLines       int    `yaml:"runtime_log_lines"`
	MaxArchiveBytes       int    `yaml:"max_archive_bytes"`
	MaxPrivateKeyBytes    int    `yaml:"max_private_key_bytes"`
	MaxListLimit          int    `yaml:"max_list_limit"`
	NginxListenPort       int    `yaml:"nginx_listen_port"`
	NginxConfDir          string `yaml:"nginx_conf_dir"`
	RemoteWorkDir         string `yaml:"remote_work_dir"`
	ImagePrefix           string `yaml:"image_prefix"`
	AllowLoopbackHosts    bool   `yaml:"allow_loopback_hosts"`
	HTTPSListenPort       int    `yaml:"https_listen_port"`
	ApacheConfDir         string `yaml:"apache_conf_dir"`
	TraefikConfDir        string `yaml:"traefik_conf_dir"`
	TraefikImage          string `yaml:"traefik_image"`
	CertDir               string `yaml:"cert_dir"`
	ACMEDirectoryURL      string `yaml:"acme_directory_url"`
	ACMEEmail             string `yaml:"acme_email"`
	ACMEHTTPPort          int    `yaml:"acme_http_port"`
	CertAlertWindowDays   int    `yaml:"cert_alert_window_days"`

	DefaultWebServer    string   `yaml:"default_web_server"`
	CaddyImage          string   `yaml:"caddy_image"`
	HAProxyImage        string   `yaml:"haproxy_image"`
	EnvoyImage          string   `yaml:"envoy_image"`
	ProxyConfDir        string   `yaml:"proxy_conf_dir"`
	LighttpdConfDir     string   `yaml:"lighttpd_conf_dir"`
	ProxyTimeoutSeconds int      `yaml:"proxy_timeout_seconds"`
	K3sVersion          string   `yaml:"k3s_version"`
	K3sInstallURL       string   `yaml:"k3s_install_url"`
	K3sInstallArgs      []string `yaml:"k3s_install_args"`

	KubeNamespace string `yaml:"kube_namespace"`
	NginxImage    string `yaml:"nginx_image"`
	ApacheImage   string `yaml:"apache_image"`

	OSFamilies map[string]map[string][]string `yaml:"os_families"`
}

type Server struct {
	TenantID    string    `json:"-"`
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Host        string    `json:"host"`
	Port        int       `json:"port"`
	User        string    `json:"user"`
	HostKey     string    `json:"-"`
	Fingerprint string    `json:"fingerprint"`
	Trusted     bool      `json:"trusted"`
	WebServer   string    `json:"webServer"`
	ActiveWeb   string    `json:"activeWebServer"`
	Kubernetes  bool      `json:"kubernetes"`
	CreatedAt   time.Time `json:"createdAt"`
}

type App struct {
	TenantID      string    `json:"-"`
	ID            string    `json:"id"`
	ServerID      string    `json:"serverId"`
	Name          string    `json:"name"`
	RepositoryID  string    `json:"repositoryId"`
	Dockerfile    string    `json:"dockerfile"`
	ContainerPort int       `json:"containerPort"`
	Hostname      string    `json:"hostname"`
	URL           string    `json:"url"`
	Status        string    `json:"status"`
	LiveCommit    string    `json:"liveCommit,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`

	CertExpiresAt *time.Time `json:"certExpiresAt,omitempty"`
	CertError     string     `json:"-"`
	DNS           DNSRecord  `json:"-"`

	ServerHost string `json:"-"`
	ActiveWeb  string `json:"-"`
	LivePort   int    `json:"-"`
	Runtime    string `json:"runtime,omitempty"`
}

// DNSRecord is the record the platform created for an application; an empty Provider means none.
type DNSRecord struct {
	Provider     string
	Zone         string
	ConnectionID string
	Type         string
	Value        string
}

type Release struct {
	TenantID  string    `json:"-"`
	ID        string    `json:"id"`
	AppID     string    `json:"appId"`
	CommitSHA string    `json:"commitSha"`
	Image     string    `json:"-"`
	Reuse     bool      `json:"rollback"`
	Source    string    `json:"source"`
	RunID     string    `json:"runId,omitempty"`
	Runtime   string    `json:"runtime,omitempty"`
	ImageRef  string    `json:"image,omitempty"`
	HostPort  int       `json:"-"`
	Status    string    `json:"status"`
	Failure   string    `json:"failure,omitempty"`
	Log       string    `json:"log,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

type RegisterServerRequest struct {
	Name       string `json:"name"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	User       string `json:"user"`
	PrivateKey string `json:"privateKey"`
}

type TrustServerRequest struct {
	Fingerprint string `json:"fingerprint"`
}

type CreateAppRequest struct {
	ServerID      string `json:"serverId"`
	Name          string `json:"name"`
	RepositoryID  string `json:"repositoryId"`
	CommitSHA     string `json:"commitSha"`
	ContainerPort int    `json:"containerPort"`
	Hostname      string `json:"hostname"`
	Dockerfile    string `json:"dockerfile"`
	// Source image needs exactly one of Image (name:tag) or RunID and builds nothing.
	Source string `json:"source"`
	Image  string `json:"image"`
	RunID  string `json:"runId"`
}

type DeployRequest struct {
	Source    string `json:"source"`
	CommitSHA string `json:"commitSha"`
	RunID     string `json:"runId"`
	Image     string `json:"image"`
}

type UpdateServerRequest struct {
	WebServer string `json:"webServer"`
}

// SetupRequest is optional: an empty body sets up the server's stored web server without kubernetes.
type SetupRequest struct {
	WebServer         string `json:"webServer,omitempty"`
	InstallKubernetes bool   `json:"installKubernetes,omitempty"`
}

type SaveDNSRequest struct {
	Provider          string `json:"provider"`
	ZoneRef           string `json:"zoneRef"`
	CloudConnectionID string `json:"cloudConnectionId"`
	TTL               int    `json:"ttl"`
}

type SetupRun struct {
	TenantID          string    `json:"-"`
	ID                string    `json:"id"`
	ServerID          string    `json:"serverId"`
	WebServer         string    `json:"webServer"`
	InstallKubernetes bool      `json:"installKubernetes"`
	Status            string    `json:"status"`
	Failure           string    `json:"failure,omitempty"`
	Log               string    `json:"log,omitempty"`
	CreatedAt         time.Time `json:"createdAt"`
}

// LiveSite is a running application whose web server site must exist.
type LiveSite struct {
	AppID    string
	Hostname string
	HostPort int
	HasCert  bool
}

type Certificate struct {
	AppID     string     `json:"appId"`
	State     string     `json:"state"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	Error     string     `json:"error,omitempty"`
}

type DNSState struct {
	AppID             string `json:"appId"`
	Hostname          string `json:"hostname"`
	State             string `json:"state"`
	Provider          string `json:"provider,omitempty"`
	ZoneRef           string `json:"zoneRef,omitempty"`
	CloudConnectionID string `json:"cloudConnectionId,omitempty"`
	Type              string `json:"type,omitempty"`
	Value             string `json:"value,omitempty"`
	Detail            string `json:"detail,omitempty"`
}

// DNSEntry is one record set the provider holds for a name.
type DNSEntry struct {
	Type   string
	TTL    int
	Values []string
}

// BuildRun is a deployment run of the platform whose built image can be sent to a server.
type BuildRun struct {
	RunID           string
	ImageRepository string
	CommitSHA       string
	Status          string
}

type RollbackRequest struct {
	ReleaseID string `json:"releaseId"`
}

type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

type TestResult struct {
	Server Server  `json:"server"`
	Ready  bool    `json:"ready"`
	Checks []Check `json:"checks"`
}

type Actor struct {
	TenantID string
	ID       string
}

type Event struct {
	Type          string
	AggregateType string
	AggregateID   string
	ActorID       string
}

type Page[T any] struct {
	Items     []T  `json:"items"`
	Truncated bool `json:"truncated"`
}

type RuntimeLog struct {
	Log string `json:"log"`
}
