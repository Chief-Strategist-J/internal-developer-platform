/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MONITORING CONNECTIONS SCHEMA (V.3 role 04)

  - The tenant's saved address and optional token per monitoring source; the token is write-only and only its secret reference is stored.
  - Zero inline comments below this header.
*/
package contracts

import (
	"strconv"
	"time"
)

const (
	ConnectionSchema         = "centralized_observability"
	ConnectionRole           = "svc_centralized_observability"
	ConnectionPublicIDPrefix = "omc_"

	PathConnections      = "/api/v1/monitoring/connections"
	PathConnectionSource = "source"
	PathConnectionByID   = PathConnections + "/{" + PathConnectionSource + "}"

	BodyPointerPrefix = "/body/"

	MsgInvalidConnection   = "the monitoring connection is not valid"
	MsgUnknownConnSource   = "unknown monitoring source"
	MsgBaseURL             = "baseUrl must be an http or https URL with a host and without user info, query or fragment"
	MsgToken               = "token must not contain spaces or control characters"
	MsgTokenReentry        = "enter the token again: the saved token is not sent to a different scheme, host or port"
	MsgSourceNotConfigured = "no connection is saved for this monitoring source"
	MsgConnectionNotFound  = "connection not found"
	MsgConnectionConflict  = "the connection was changed by another request; reload and retry"
	MsgConnectionStore     = "monitoring connection store is unavailable"
	MsgConnectionSecrets   = "the connection token store is unavailable"
	MsgConnectionAudit     = "the change was not made because it could not be audited"
	MsgIfMatchRequired     = "If-Match header is required"
	MsgIfMatchStale        = "the connection was changed since it was read; reload and retry"
	MsgPrivateRange        = "allowed_private_cidrs: %q is not a CIDR range or covers link-local addresses"

	VerbConnectionSave   = "connection_save_requested"
	VerbConnectionDelete = "connection_delete_requested"
	ConnectionTarget     = "monitoring_connection"
)

var connectionSources = map[string]bool{
	"prometheus": true, "grafana": true, "loki": true, "tempo": true, "otel": true, "alertmanager": true,
	"node_exporter": true, "blackbox": true, "snmp": true, "cadvisor": true, "hubble": true, "calico": true,
	"apiserver": true, "kubelet": true, "scheduler": true, "controller_manager": true, "etcd": true,
	"aws": true, "gcp": true, "application": true,
}

func KnownSource(source string) bool { return connectionSources[source] }

type ConnectionRecord struct {
	ID        string
	PublicID  string
	TenantID  string
	Source    string
	BaseURL   string
	SecretRef string
	Version   int64
	UpdatedAt time.Time
}

type ConnectionView struct {
	Source    string    `json:"source"`
	BaseURL   string    `json:"baseUrl"`
	HasToken  bool      `json:"hasToken"`
	UpdatedAt time.Time `json:"updatedAt"`
	Version   int64     `json:"version"`
}

type ConnectionWrite struct {
	TenantID string
	ActorID  string
	Source   string
	IfMatch  string
}

func ConnectionETag(version int64) string { return `"` + strconv.FormatInt(version, 10) + `"` }

func (r ConnectionRecord) View() ConnectionView {
	return ConnectionView{Source: r.Source, BaseURL: r.BaseURL, HasToken: r.SecretRef != "", UpdatedAt: r.UpdatedAt, Version: r.Version}
}

type SaveConnectionRequest struct {
	BaseURL string  `json:"baseUrl"`
	Token   *string `json:"token,omitempty"`
}

type DeletedConnection struct {
	Source string `json:"source"`
}
