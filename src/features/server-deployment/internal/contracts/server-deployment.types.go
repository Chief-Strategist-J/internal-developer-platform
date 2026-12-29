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

	PathServers     = "/api/v1/server-deployment/servers"
	PathServerByID  = PathServers + "/{id}"
	PathServerTrust = PathServerByID + "/trust"
	PathServerTest  = PathServerByID + "/test"
	PathApps        = "/api/v1/server-deployment/apps"
	PathAppByID     = PathApps + "/{id}"
	PathAppDeploy   = PathAppByID + "/deploy"
	PathAppRollback = PathAppByID + "/rollback"
	PathAppReleases = PathAppByID + "/releases"
	PathAppLogs     = PathAppByID + "/logs"
	PathReleaseByID = "/api/v1/server-deployment/releases/{id}"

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
	AggregateServer      = "server"
	AggregateApp         = "app"
)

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
}

type Release struct {
	TenantID  string    `json:"-"`
	ID        string    `json:"id"`
	AppID     string    `json:"appId"`
	CommitSHA string    `json:"commitSha"`
	Image     string    `json:"-"`
	Reuse     bool      `json:"rollback"`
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
}

type DeployRequest struct {
	CommitSHA string `json:"commitSha"`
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
