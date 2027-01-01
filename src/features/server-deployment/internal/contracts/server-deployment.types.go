/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER DEPLOYMENT TYPES (V.3 role 04)

 1. Role:
    - Entities, requests, tunable config and feature constants. Private keys are accepted on register only and never returned.
*/
package contracts

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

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
	LogRetentionHours   int    `json:"log_retention_hours,omitempty"`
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
	LogTailLines          int    `yaml:"log_tail_lines"`
	RuntimeLogLines       int    `yaml:"runtime_log_lines"`
	LogRetentionHours     int    `yaml:"log_retention_hours"`
	LogPollSeconds        int    `yaml:"log_poll_seconds"`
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
	CollectLogs bool      `json:"collectLogs"`
	// Chosen at registration and done once, when the fingerprint is confirmed.
	DiscoverOnTrust bool `json:"discoverOnTrust,omitempty"`
	SetUpOnTrust    bool `json:"setUpOnTrust,omitempty"`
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
	Name        string `json:"name"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	User        string `json:"user"`
	PrivateKey  string `json:"privateKey"`
	CollectLogs bool   `json:"collectLogs,omitempty"`
	Discover    bool   `json:"discover,omitempty"`
	SetUp       bool   `json:"setUp,omitempty"`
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

// UpdateServerRequest changes only the fields that are sent.
type UpdateServerRequest struct {
	Name        string `json:"name,omitempty"`
	WebServer   string `json:"webServer,omitempty"`
	CollectLogs *bool  `json:"collectLogs,omitempty"`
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
	// Refused says why something ticked at registration did not start.
	Refused []string `json:"refused,omitempty"`
}

type Actor struct {
	TenantID string
	ID       string
}

type Event struct {
	Subject       string
	Type          string
	AggregateType string
	AggregateID   string
	ActorID       string
}

// About names the job or plan an event belongs to.
func (e Event) About(subjectID string) Event {
	e.Subject = subjectID
	return e
}

type Page[T any] struct {
	Items     []T  `json:"items"`
	Truncated bool `json:"truncated"`
}

type RuntimeLog struct {
	Log string `json:"log"`
}

const (
	PathDiscovery        = PathServerByID + "/discovery"
	PathDiscoveryCheck   = PathDiscovery + ":validate"
	PathDiscoveryJob     = PathDiscovery + "/{jobId}"
	PathDiscoveryRetry   = PathDiscoveryJob + "/retry"
	PathDiscoveryCancel  = PathDiscoveryJob + "/cancel"
	PathCapabilities     = PathDiscoveryJob + "/capabilities"
	PathPermissions      = PathDiscoveryJob + "/permissions"
	PathWarnings         = PathDiscoveryJob + "/warnings"
	PathInventory        = PathServerByID + "/inventory"
	PathInventorySection = PathInventory + "/{section}"
	PathRuntimes         = PathInventory + "/runtimes"
	PathJobID            = "jobId"
	PathSection          = "section"
	DiscoveryIDPrefix    = "disc_"

	DiscoveryRunning   = "RUNNING"
	DiscoverySucceeded = "SUCCEEDED"
	DiscoveryFailed    = "FAILED"
	DiscoveryCancelled = "CANCELLED"

	DiscoveryUnreachable = "the server could not be reached over SSH; test the connection"
	DiscoveryTimedOut    = "the discovery did not finish in time"

	SectionRead    = "READ"
	SectionAbsent  = "NOT_INSTALLED"
	SectionStopped = "NOT_RUNNING"
	SectionDenied  = "PERMISSION_DENIED"
	SectionFailed  = "FAILED"

	EventDiscoveryCancelled = eventPrefix + "server_discovery_cancelled" + eventSuffix
	EventDiscoveryRequested = eventPrefix + "server_discovery_requested" + eventSuffix
	EventDiscoverySucceeded = eventPrefix + "server_discovery_succeeded" + eventSuffix
	EventDiscoveryFailed    = eventPrefix + "server_discovery_failed" + eventSuffix
)

type DiscoverySection struct {
	Name      string `json:"name"`
	State     string `json:"state"`
	Items     []any  `json:"items"`
	Truncated bool   `json:"truncated"`
}

type DiscoveryJob struct {
	TenantID  string             `json:"-"`
	ID        string             `json:"id"`
	ServerID  string             `json:"serverId"`
	Status    string             `json:"status"`
	Failure   string             `json:"failure,omitempty"`
	Sections  []DiscoverySection `json:"sections,omitempty"`
	CreatedAt time.Time          `json:"createdAt"`
}

type SectionSummary struct {
	Name      string `json:"name"`
	State     string `json:"state"`
	Count     int    `json:"count"`
	Truncated bool   `json:"truncated,omitempty"`
}

type Inventory struct {
	JobID        string           `json:"jobId"`
	DiscoveredAt time.Time        `json:"discoveredAt"`
	Sections     []SectionSummary `json:"sections"`
}

const (
	PathActivity          = PathServerByID + "/activity"
	PathRotate            = PathServerByID + "/credentials/rotate"
	PathRotateCheck       = PathRotate + ":validate"
	PathJobs              = "/api/v1/server-deployment/jobs"
	PathJob               = PathJobs + "/{id}"
	PathJobLogs           = PathJob + "/logs"
	EventCredentialsMoved = eventPrefix + "server_credentials_rotated" + eventSuffix
)

type Activity struct {
	ID         string    `json:"id"`
	Type       string    `json:"type"`
	ActorID    string    `json:"actorId"`
	OccurredAt time.Time `json:"occurredAt"`
}

// Job is a discovery, server setup or deployment; ResourceID is the server or, for a deployment, the application.
type Job struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	ResourceID string    `json:"resourceId"`
	Status     string    `json:"status"`
	Failure    string    `json:"failure,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
}

type RotateKeyRequest struct {
	PrivateKey string `json:"privateKey"`
}

const (
	PathAPI              = "/api/v1/server-deployment"
	PathIntegrations     = PathAPI + "/monitoring-integrations"
	PathIntegration      = PathIntegrations + "/{name}"
	PathPlans            = PathAPI + "/monitoring-plans"
	PathPlanGenerate     = PathPlans + "/generate"
	PathPlan             = PathPlans + "/{id}"
	PathConnections      = PathAPI + "/connections"
	PathConnection       = PathConnections + "/{id}"
	PathDisconnect       = PathServerByID + "/disconnect"
	PathAgents           = PathAPI + "/agents"
	PathCollectors       = PathAPI + "/collectors"
	PathEnrollment       = PathAgents + "/enrollment-tokens"
	PathAgentRegister    = PathAgents + "/register"
	PathAdopt            = PathConnections + "/agents/register"
	PathRemoteCommands   = PathAPI + "/audit/remote-commands"
	PathChanges          = PathAPI + "/audit/monitoring-changes"
	PathDiscoveryAudit   = PathDiscoveryJob + "/audit"
	PathApplications     = PathServerByID + "/applications"
	PathApplication      = PathApplications + "/{appId}"
	PathHealthChecks     = PathApplication + "/health-checks"
	PathHealthCheck      = PathHealthChecks + "/{checkId}"
	PathJobEvents        = PathJob + "/events"
	PathJobCancel        = PathJob + "/cancel"
	PathJobRetry         = PathJob + "/retry"
	PathName             = "name"
	PathAppID            = "appId"
	PathCheckID          = "checkId"
	PlanIDPrefix         = "plan_"
	ComponentIDPrefix    = "cmp_"
	CommandIDPrefix      = "cmd_"
	EnrollmentIDPrefix   = "enr_"
	ContainerPrefix      = "idp-mon-"
	AggregatePlan        = "monitoring_plan"
	AggregateIntegration = "monitoring_integration"
	AggregateComponent   = "monitoring_component"
	MonitorsHost         = "host"

	KindAgent     = "agent"
	KindCollector = "collector"

	ActionInstall = "INSTALL"
	ActionReplace = "REPLACE"
	ActionRemove  = "REMOVE"
	ActionRestart = "RESTART"

	ItemPending = "PENDING"
	ItemDone    = "DONE"
	ItemFailed  = "FAILED"

	PlanDraft       = "DRAFT"
	PlanApproved    = "APPROVED"
	PlanRejected    = "REJECTED"
	PlanExecuting   = "EXECUTING"
	PlanExecuted    = "EXECUTED"
	PlanFailed      = "FAILED"
	PlanRollingBack = "ROLLING_BACK"
	PlanRolledBack  = "ROLLED_BACK"

	CheckHTTP = "http"
	CheckTCP  = "tcp"

	EventIntegrationSaved   = eventPrefix + "monitoring_integration_saved" + eventSuffix
	EventIntegrationDeleted = eventPrefix + "monitoring_integration_deleted" + eventSuffix
	EventCheckSaved         = eventPrefix + "health_check_saved" + eventSuffix
	EventCheckDeleted       = eventPrefix + "health_check_deleted" + eventSuffix
	EventPlanCreated        = eventPrefix + "monitoring_plan_created" + eventSuffix
	EventPlanModified       = eventPrefix + "monitoring_plan_modified" + eventSuffix
	EventPlanApproved       = eventPrefix + "monitoring_plan_approved" + eventSuffix
	EventPlanRejected       = eventPrefix + "monitoring_plan_rejected" + eventSuffix
	EventPlanExecuting      = eventPrefix + "monitoring_plan_execution_requested" + eventSuffix
	EventPlanExecuted       = eventPrefix + "monitoring_plan_executed" + eventSuffix
	EventPlanFailed         = eventPrefix + "monitoring_plan_failed" + eventSuffix
	EventPlanRollingBack    = eventPrefix + "monitoring_plan_rollback_requested" + eventSuffix
	EventPlanRolledBack     = eventPrefix + "monitoring_plan_rolled_back" + eventSuffix
	EventDisconnected       = eventPrefix + "server_connection_revoked" + eventSuffix
	EventComponentAdopted   = eventPrefix + "monitoring_component_adopted" + eventSuffix
	EventComponentRevoked   = eventPrefix + "monitoring_component_revoked" + eventSuffix
	EventTokenIssued        = eventPrefix + "agent_enrollment_token_issued" + eventSuffix
)

type Mount struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

// Spec is how one component runs on a server; Container is set only for one the user already ran.
type Spec struct {
	Image         string   `json:"image"`
	ContainerPort int      `json:"containerPort,omitempty"`
	HostPort      int      `json:"hostPort,omitempty"`
	Arguments     []string `json:"arguments,omitempty"`
	Mounts        []Mount  `json:"mounts,omitempty"`
	Container     string   `json:"container,omitempty"`
}

type SaveIntegrationRequest struct {
	Kind     string `json:"kind"`
	Monitors string `json:"monitors"`
	Spec     Spec   `json:"spec"`
}

type Integration struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Monitors string `json:"monitors"`
	Spec     Spec   `json:"spec"`
	Version  int64  `json:"version"`
}

type PlanItem struct {
	Action   string `json:"action"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Monitors string `json:"monitors"`
	Spec     Spec   `json:"spec"`
	Previous *Spec  `json:"previous,omitempty"`
	State    string `json:"state"`
}

type Plan struct {
	ID          string     `json:"id"`
	ServerID    string     `json:"serverId"`
	DiscoveryID string     `json:"discoveryId"`
	Status      string     `json:"status"`
	Items       []PlanItem `json:"items"`
	Warnings    []string   `json:"warnings"`
	Failure     string     `json:"failure,omitempty"`
	ApprovedBy  string     `json:"approvedBy,omitempty"`
	Version     int64      `json:"version"`
	CreatedAt   time.Time  `json:"createdAt"`
}

type GeneratePlanRequest struct {
	ServerID string `json:"serverId"`
}

// ModifyPlanRequest keeps only the named items.
type ModifyPlanRequest struct {
	Items []string `json:"items"`
}

type Component struct {
	ID        string    `json:"id"`
	ServerID  string    `json:"serverId"`
	PlanID    string    `json:"planId,omitempty"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind"`
	Spec      Spec      `json:"spec"`
	CreatedAt time.Time `json:"createdAt"`
}

type RegisterComponentRequest struct {
	ServerID    string `json:"serverId"`
	Integration string `json:"integration"`
}

// AdoptRequest records a container the user already runs.
type AdoptRequest struct {
	ServerID  string `json:"serverId"`
	Name      string `json:"name"`
	Container string `json:"container"`
}

type EnrollmentRequest struct {
	ServerID   string `json:"serverId"`
	TTLSeconds int    `json:"ttlSeconds"`
}

// Enrollment carries the token once; only its hash is stored.
type Enrollment struct {
	Token     string    `json:"token"`
	ServerID  string    `json:"serverId"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type EnrollRequest struct {
	Token     string `json:"token"`
	Name      string `json:"name"`
	Container string `json:"container"`
}

// ChangeComponentRequest replaces only the fields that are sent.
type ChangeComponentRequest struct {
	Image         string    `json:"image,omitempty"`
	ContainerPort *int      `json:"containerPort,omitempty"`
	HostPort      *int      `json:"hostPort,omitempty"`
	Arguments     *[]string `json:"arguments,omitempty"`
	Mounts        *[]Mount  `json:"mounts,omitempty"`
}

type ComponentState struct {
	State    string `json:"state"`
	Running  bool   `json:"running"`
	Restarts int    `json:"restarts"`
	ImageID  string `json:"imageId"`
}

type ConnectionRequest struct {
	ServerID string `json:"serverId"`
}

type HostKeyRequest struct {
	ServerID    string `json:"serverId"`
	Fingerprint string `json:"fingerprint"`
}

// Connection is the SSH access to one server and shares its id.
type Connection struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	User        string `json:"user"`
	Fingerprint string `json:"fingerprint"`
	Trusted     bool   `json:"trusted"`
}

type RemoteCommand struct {
	ID        string    `json:"id"`
	ServerID  string    `json:"serverId"`
	PlanID    string    `json:"planId"`
	Target    string    `json:"target"`
	ActorID   string    `json:"actorId"`
	Command   string    `json:"command"`
	Succeeded bool      `json:"succeeded"`
	CreatedAt time.Time `json:"createdAt"`
}

type Application struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Source     string   `json:"source"`
	Technology string   `json:"technology"`
	Status     string   `json:"status"`
	Ports      string   `json:"ports,omitempty"`
	LogSources []string `json:"logSources"`
	Processes  []string `json:"processes"`
}

// SaveCheckRequest has no default: every timing is the caller's.
type SaveCheckRequest struct {
	Type             string `json:"type"`
	Target           string `json:"target"`
	PeriodSeconds    int    `json:"periodSeconds"`
	TimeoutSeconds   int    `json:"timeoutSeconds"`
	FailureThreshold int    `json:"failureThreshold"`
	SuccessThreshold int    `json:"successThreshold"`
}

type HealthCheck struct {
	TenantID      string `json:"-"`
	ID            string `json:"id"`
	ServerID      string `json:"serverId"`
	ApplicationID string `json:"applicationId"`
	SaveCheckRequest
	CreatedAt time.Time `json:"createdAt"`
}

const idBytes = 13

func NewID(prefix string) (string, error) {
	b := make([]byte, idBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(b), nil
}

// RetentionFlag is how the metrics store takes its retention; only a component that already passes it can be replanned.
const (
	RetentionFlag     = "--storage.tsdb.retention.time="
	AggregateCheck    = "application_health_check"
	CheckIDPrefix     = "chk_"
	SectionContainers = "containers"
)
