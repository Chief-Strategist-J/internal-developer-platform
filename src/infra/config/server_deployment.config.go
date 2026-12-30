package config

type ServerDeploymentConfig struct {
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

	OSFamilies map[string]map[string][]string `yaml:"os_families"`
}
