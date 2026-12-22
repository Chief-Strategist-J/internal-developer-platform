/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GKE CLUSTER CLIENT (V.3 role 11, I-146)

 1. Role:
    - Real GKE REST client (container.googleapis.com v1): clusters.create, operations polling, clusters.list; no state is kept in the process.
 2. Invariants:
    - Every call goes through the shared resilient HTTP client and executor; creates are never retried, reads are.
    - The GCP project, base URL and token come from the calling tenant's saved connection, never from server config.
    - The base URL is only used when it matches an origin on the configured allowlist, and the allowlist entry (not the tenant value) is what is called.
    - Fields GKE does not expose on the cluster resource (service mesh, data access logs) come from the requested spec on provision and are empty on lookup.
    - Upstream bodies are never echoed; zero inline comments below this header.
*/
package cluster

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/shared/errors"
)

const (
	gkeBodyLimit       = 4 << 20
	gkeAnyLocation     = "-"
	gkeClustersPath    = "/projects/%s/locations/%s/clusters"
	gkeOperationsPath  = "/projects/%s/locations/%s/operations/%s"
	gkeOperationDone   = "DONE"
	gkeClusterRunning  = "RUNNING"
	gkeClusterCreating = "PROVISIONING"
	gkeClusterError    = "ERROR"
	gkeBearerPrefix    = "Bearer "
)

type GKEConfig struct {
	BaseURL          string
	AllowedBaseURLs  []string
	Token            string
	ProjectID        string
	RequestTimeout   time.Duration
	PollInterval     time.Duration
	OperationTimeout time.Duration
	MaxResponseBytes int64
}

type GKEClusterClient struct {
	cfg      GKEConfig
	http     *http.Client
	executor *resilience.ResilienceExecutor
}

func ResolveAllowedBaseURL(allowed []string, requested string) (string, bool) {
	want := strings.TrimRight(strings.TrimSpace(requested), "/")
	for _, entry := range allowed {
		origin := strings.TrimRight(strings.TrimSpace(entry), "/")
		if origin != "" && strings.EqualFold(origin, want) {
			return origin, true
		}
	}
	return "", false
}

func NewGKEClusterClient(cfg GKEConfig, resConfig resilience.ResilienceConfig) *GKEClusterClient {
	cfg.BaseURL, _ = ResolveAllowedBaseURL(cfg.AllowedBaseURLs, cfg.BaseURL)
	if cfg.MaxResponseBytes <= 0 {
		cfg.MaxResponseBytes = gkeBodyLimit
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 5 * time.Second
	}
	return &GKEClusterClient{
		cfg:      cfg,
		http:     resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: cfg.RequestTimeout, BlockRedirects: true}),
		executor: resilience.NewResilienceExecutor(resConfig),
	}
}

type gkeToggle struct {
	Enabled bool `json:"enabled"`
}

type gkeChannel struct {
	Channel string `json:"channel"`
}

type gkePool struct {
	WorkloadPool string `json:"workloadPool"`
}

type gkePrivate struct {
	EnablePrivateNodes    bool   `json:"enablePrivateNodes"`
	EnablePrivateEndpoint bool   `json:"enablePrivateEndpoint"`
	MasterIPv4CIDRBlock   string `json:"masterIpv4CidrBlock"`
}

type gkeEncryption struct {
	State   string `json:"state"`
	KeyName string `json:"keyName"`
}

type gkeBinAuth struct {
	EvaluationMode string `json:"evaluationMode"`
}

type gkeAddons struct {
	GkeBackupAgentConfig *gkeToggle `json:"gkeBackupAgentConfig,omitempty"`
}

type gkeCluster struct {
	Name                   string         `json:"name"`
	Location               string         `json:"location,omitempty"`
	Status                 string         `json:"status,omitempty"`
	CreateTime             string         `json:"createTime,omitempty"`
	Autopilot              *gkeToggle     `json:"autopilot,omitempty"`
	ReleaseChannel         *gkeChannel    `json:"releaseChannel,omitempty"`
	WorkloadIdentityConfig *gkePool       `json:"workloadIdentityConfig,omitempty"`
	PrivateClusterConfig   *gkePrivate    `json:"privateClusterConfig,omitempty"`
	ShieldedNodes          *gkeToggle     `json:"shieldedNodes,omitempty"`
	DatabaseEncryption     *gkeEncryption `json:"databaseEncryption,omitempty"`
	BinaryAuthorization    *gkeBinAuth    `json:"binaryAuthorization,omitempty"`
	AddonsConfig           *gkeAddons     `json:"addonsConfig,omitempty"`
}

type gkeCreateRequest struct {
	Cluster gkeCluster `json:"cluster"`
}

type gkeListResponse struct {
	Clusters []gkeCluster `json:"clusters"`
}

type gkeOperation struct {
	Name          string `json:"name"`
	Status        string `json:"status"`
	StatusMessage string `json:"statusMessage"`
	Error         *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (c *GKEClusterClient) ProvisionCluster(ctx context.Context, spec GKEClusterSpec) (*GKEClusterRecord, error) {
	if spec.ClusterID == "" || spec.ProjectID == "" || spec.Location == "" {
		return nil, errors.NewValidationError("clusterId, projectId and location are required")
	}
	if c.cfg.ProjectID == "" {
		return nil, errors.NewPreconditionFailedError("gcp project id is not configured")
	}
	var op gkeOperation
	if _, err := c.call(ctx, http.MethodPost, c.clustersURL(c.cfg.ProjectID, spec.Location), gkeCreateRequest{Cluster: specToGKE(spec)}, &op); err != nil {
		return nil, err
	}
	if err := c.awaitOperation(ctx, c.cfg.ProjectID, spec.Location, op); err != nil {
		return nil, err
	}
	live, err := c.findCluster(ctx, c.cfg.ProjectID, spec.Location, spec.ClusterID)
	if err != nil {
		return nil, err
	}
	return gkeToRecord(live, spec), nil
}

func (c *GKEClusterClient) GetCluster(ctx context.Context, clusterID string) (*GKEClusterRecord, error) {
	if clusterID == "" {
		return nil, errors.NewValidationError("clusterId is required")
	}
	if c.cfg.ProjectID == "" {
		return nil, errors.NewPreconditionFailedError("gcp project id is not configured")
	}
	live, err := c.findCluster(ctx, c.cfg.ProjectID, gkeAnyLocation, clusterID)
	if err != nil {
		return nil, err
	}
	return gkeToRecord(live, GKEClusterSpec{ClusterID: clusterID, ProjectID: c.cfg.ProjectID, Location: live.Location}), nil
}

func (c *GKEClusterClient) ValidatePosture(ctx context.Context, clusterID string) (*ClusterPostureReport, error) {
	rec, err := c.GetCluster(ctx, clusterID)
	if err != nil {
		return nil, err
	}
	report := ValidateClusterPosture(rec.Spec)
	return &report, nil
}

func (c *GKEClusterClient) Resilience() *resilience.ResilienceExecutor {
	return c.executor
}

func (c *GKEClusterClient) clustersURL(project, location string) string {
	return c.cfg.BaseURL + sprintPath(gkeClustersPath, project, location)
}

func (c *GKEClusterClient) findCluster(ctx context.Context, project, location, clusterID string) (gkeCluster, error) {
	var list gkeListResponse
	if _, err := c.call(ctx, http.MethodGet, c.clustersURL(project, location), nil, &list); err != nil {
		return gkeCluster{}, err
	}
	for _, live := range list.Clusters {
		if live.Name == clusterID {
			return live, nil
		}
	}
	return gkeCluster{}, errors.NewNotFoundError("cluster not found: " + clusterID)
}

func (c *GKEClusterClient) awaitOperation(ctx context.Context, project, location string, op gkeOperation) error {
	waitCtx, cancel := ctx, context.CancelFunc(func() {})
	if c.cfg.OperationTimeout > 0 {
		waitCtx, cancel = context.WithTimeout(ctx, c.cfg.OperationTimeout)
	}
	defer cancel()
	opURL := c.cfg.BaseURL + sprintPath(gkeOperationsPath, project, location, op.Name)
	for {
		if op.Error != nil {
			return errors.NewDownstreamUnavailableError("gke operation failed")
		}
		if op.Status == gkeOperationDone {
			return nil
		}
		select {
		case <-waitCtx.Done():
			return errors.NewDeadlineExceededError("gke operation did not finish in time")
		case <-time.After(c.cfg.PollInterval):
		}
		if _, err := c.call(waitCtx, http.MethodGet, opURL, nil, &op); err != nil {
			return err
		}
	}
}

func (c *GKEClusterClient) call(ctx context.Context, method, target string, in, out any) (int, error) {
	if c.cfg.BaseURL == "" {
		return 0, errors.NewPreconditionFailedError("gcp api base url is not in the allowed list")
	}
	var raw []byte
	if in != nil {
		var err error
		if raw, err = json.Marshal(in); err != nil {
			return 0, errors.NewDownstreamUnavailableError("encode gke request")
		}
	}
	status := 0
	err := c.executor.Execute(ctx, method == http.MethodGet, func(callCtx context.Context) error {
		var err error
		status, err = c.roundTrip(callCtx, method, target, raw, out)
		return err
	})
	return status, err
}

// sameOriginURL returns target only when it stays on the allowlisted base URL's scheme and host.
func (c *GKEClusterClient) sameOriginURL(target string) (string, error) {
	base, bErr := url.Parse(c.cfg.BaseURL)
	parsed, tErr := url.Parse(target)
	if bErr != nil || tErr != nil || parsed.Scheme != base.Scheme || parsed.Host != base.Host || parsed.User != nil {
		return "", errors.NewPreconditionFailedError("gcp api base url is not in the allowed list")
	}
	safe := *base
	safe.Path, safe.RawPath, safe.RawQuery = parsed.Path, parsed.RawPath, parsed.RawQuery
	return safe.String(), nil
}

func (c *GKEClusterClient) roundTrip(ctx context.Context, method, target string, raw []byte, out any) (int, error) {
	target, err := c.sameOriginURL(target)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(raw))
	if err != nil {
		return 0, errors.NewDownstreamUnavailableError("build gke request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", gkeBearerPrefix+c.cfg.Token)
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, errors.NewDownstreamUnavailableError("gke unreachable")
	}
	defer resp.Body.Close()
	body, readErr := c.readBoundedBody(resp.Body)
	if readErr != nil {
		return resp.StatusCode, readErr
	}
	if sErr := statusError(resp.StatusCode); sErr != nil {
		return resp.StatusCode, sErr
	}
	if err := json.Unmarshal(body, out); err != nil {
		return resp.StatusCode, errors.NewDownstreamUnavailableError("decode gke response")
	}
	return resp.StatusCode, nil
}

func (c *GKEClusterClient) readBoundedBody(body io.Reader) ([]byte, error) {
	limit := c.cfg.MaxResponseBytes
	if limit <= 0 {
		limit = gkeBodyLimit
	}
	raw, readErr := io.ReadAll(io.LimitReader(body, limit+1))
	if readErr != nil || int64(len(raw)) > limit {
		return nil, errors.NewDownstreamUnavailableError("gke response exceeded size limit")
	}
	return raw, nil
}

func statusError(status int) error {
	switch {
	case status == http.StatusNotFound:
		return errors.NewNotFoundError("gke resource not found")
	case status == http.StatusConflict:
		return errors.NewConflictError("cluster already exists")
	case status == http.StatusBadRequest:
		return errors.NewValidationError("gke rejected the cluster specification")
	case status >= http.StatusBadRequest:
		return errors.NewDownstreamUnavailableError("gke unavailable")
	}
	return nil
}

func sprintPath(form string, segments ...string) string {
	args := make([]any, len(segments))
	for i, s := range segments {
		args[i] = url.PathEscape(s)
	}
	return fmt.Sprintf(form, args...)
}

func specToGKE(spec GKEClusterSpec) gkeCluster {
	return gkeCluster{
		Name:                   spec.ClusterID,
		Autopilot:              &gkeToggle{Enabled: true},
		ShieldedNodes:          &gkeToggle{Enabled: spec.ShieldedNodes.Enabled},
		ReleaseChannel:         &gkeChannel{Channel: string(spec.ReleaseChannel)},
		WorkloadIdentityConfig: &gkePool{WorkloadPool: spec.WorkloadPool},
		PrivateClusterConfig:   &gkePrivate{spec.PrivateCluster.EnablePrivateNodes, spec.PrivateCluster.EnablePrivateEndpoint, spec.PrivateCluster.MasterIPv4CIDRBlock},
		DatabaseEncryption:     &gkeEncryption{State: spec.DatabaseEncryption.State, KeyName: spec.DatabaseEncryption.KeyName},
		BinaryAuthorization:    &gkeBinAuth{EvaluationMode: spec.BinaryAuthorization.EvaluationMode},
		AddonsConfig:           &gkeAddons{GkeBackupAgentConfig: &gkeToggle{Enabled: spec.BackupAgentEnabled}},
	}
}

func applyLiveGKEConfig(live gkeCluster, spec GKEClusterSpec) GKEClusterSpec {
	if live.ReleaseChannel != nil {
		spec.ReleaseChannel = ReleaseChannel(live.ReleaseChannel.Channel)
	}
	if live.WorkloadIdentityConfig != nil {
		spec.WorkloadPool = live.WorkloadIdentityConfig.WorkloadPool
	}
	if p := live.PrivateClusterConfig; p != nil {
		spec.PrivateCluster = PrivateClusterConfig{EnablePrivateNodes: p.EnablePrivateNodes, EnablePrivateEndpoint: p.EnablePrivateEndpoint, MasterIPv4CIDRBlock: p.MasterIPv4CIDRBlock}
	}
	if live.ShieldedNodes != nil {
		spec.ShieldedNodes.Enabled = live.ShieldedNodes.Enabled
	}
	if live.DatabaseEncryption != nil {
		spec.DatabaseEncryption = DatabaseEncryptionConfig{State: live.DatabaseEncryption.State, KeyName: live.DatabaseEncryption.KeyName}
	}
	if live.BinaryAuthorization != nil {
		spec.BinaryAuthorization = BinaryAuthorizationConfig{EvaluationMode: live.BinaryAuthorization.EvaluationMode}
	}
	if live.AddonsConfig != nil && live.AddonsConfig.GkeBackupAgentConfig != nil {
		spec.BackupAgentEnabled = live.AddonsConfig.GkeBackupAgentConfig.Enabled
	}
	return spec
}

func gkeToRecord(live gkeCluster, base GKEClusterSpec) *GKEClusterRecord {
	spec := applyLiveGKEConfig(live, base)
	posture := ValidateClusterPosture(spec)
	now := time.Now().UTC()
	created, err := time.Parse(time.RFC3339, live.CreateTime)
	if err != nil {
		created = now
	}
	return &GKEClusterRecord{Spec: spec, Status: gkeStatus(live.Status, posture), Posture: posture, Version: 1, CreatedAt: created, UpdatedAt: now}
}

func gkeStatus(status string, posture ClusterPostureReport) ClusterStatus {
	switch status {
	case gkeClusterRunning:
		if posture.Compliant {
			return ClusterStatusReady
		}
		return ClusterStatusNonCompliant
	case gkeClusterCreating:
		return ClusterStatusProvisioning
	case gkeClusterError:
		return ClusterStatusFailed
	}
	return ClusterStatusDegraded
}
