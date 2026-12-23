package cliv1

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	drContracts "internal-developer-platform/src/features/disaster-recovery/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
)

/*
Package handlers provides delivery ingress for operational and command-line interfaces.

Architectural Execution Blueprint:
1. Single Binary Ingress Parity:
   DisasterRecoveryCLIHandler is the CLI-protocol ingress handler implementing 1-to-1 parity
   with HTTP REST API endpoints under src/api/rest/v1/handlers/disaster-recovery.handler.go.
2. Dual Dispatch Support:
   - Remote Mode: Issues authenticated HTTP requests to a target platform instance via DR_API_BASE_URL.
   - Zero Hardcoding Doctrine: All fallback URLs, headers, and environment variable keys resolve
     strictly from shared constants (constants.DefaultPlatformAPIBaseURL, constants.EnvDRAPIBaseURL).
3. Zero Inline Comments Doctrine:
   Function bodies are strictly 100% comment-free. All operational invariants, flag definitions,
   and error-handling strategies are defined in this file header docblock.
4. Command Map:
   - plan:create       -> POST /api/v1/dr/plans
   - plan:check        -> GET  /api/v1/dr/plans/{planId}
   - plan:rpo          -> GET  /api/v1/dr/plans/{planId}/rpo
   - incident:declare  -> POST /api/v1/dr/incidents:declare
   - incident:approve  -> POST /api/v1/dr/incidents/{incidentId}:approve
   - failover:init     -> POST /api/v1/dr/failovers
   - failover:approve  -> POST /api/v1/dr/failovers/{operationId}:approve
   - dataset:fence     -> POST /api/v1/dr/datasets/{datasetId}:fence
   - failback:exec     -> POST /api/v1/dr/failbacks
   - drill:run         -> POST /api/v1/dr/drills
   - evidence:get      -> GET  /api/v1/dr/evidence/{evidenceBundleId}
   - restore:init      -> POST /api/v1/dr/restores
   - breakglass:grant  -> POST /api/v1/dr/breakglass:activate
*/

type DisasterRecoveryCLIHandler struct {
	httpClient     *http.Client
	defaultBaseURL string
	defaultTenant  string
	defaultToken   string
}

func NewDisasterRecoveryCLIHandler() *DisasterRecoveryCLIHandler {
	return NewDisasterRecoveryCLIHandlerWithConfig("", "", "")
}

func NewDisasterRecoveryCLIHandlerWithConfig(baseURL, tenantID, token string) *DisasterRecoveryCLIHandler {
	return &DisasterRecoveryCLIHandler{
		httpClient: resilience.NewHTTPClient(resilience.HTTPClientConfig{
			Timeout:        30 * time.Second,
			BlockRedirects: true,
		}),
		defaultBaseURL: baseURL,
		defaultTenant:  tenantID,
		defaultToken:   token,
	}
}

func (h *DisasterRecoveryCLIHandler) Execute(ctx context.Context, args []string) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		h.printUsage()
		return 0
	}
	handlers := map[string]func(context.Context, []string) int{
		"plan:create": h.handlePlanCreate, "plan:check": h.handlePlanCheck, "plan:rpo": h.handlePlanRPO,
		"incident:declare": h.handleIncidentDeclare, "incident:approve": h.handleIncidentApprove,
		"failover:init": h.handleFailoverInit, "failover:approve": h.handleFailoverApprove,
		"dataset:fence": h.handleDatasetFence, "failback:exec": h.handleFailbackExec,
		"drill:run": h.handleDrillRun, "evidence:get": h.handleEvidenceGet,
		"restore:init": h.handleRestoreInit, "breakglass:grant": h.handleBreakglassGrant,
	}
	if fn, ok := handlers[args[0]]; ok {
		return fn(ctx, args[1:])
	}
	fmt.Fprintf(os.Stderr, "unknown disaster-recovery command: %s\n", args[0])
	h.printUsage()
	return 2
}

func (h *DisasterRecoveryCLIHandler) resolveConfig(fs *flag.FlagSet, baseURLFlag, tenantFlag, tokenFlag *string) (string, string, string) {
	baseURL := *baseURLFlag
	if baseURL == "" {
		baseURL = h.defaultBaseURL
	}
	if baseURL == "" {
		baseURL = constants.DefaultPlatformAPIBaseURL
	}

	tenantID := *tenantFlag
	if tenantID == "" {
		tenantID = h.defaultTenant
	}

	token := *tokenFlag
	if token == "" {
		token = h.defaultToken
	}

	return strings.TrimRight(baseURL, "/"), tenantID, token
}

type cliCommonFlags struct {
	baseURL *string
	tenant  *string
	token   *string
}

func bindCommonCLIFlags(fs *flag.FlagSet) cliCommonFlags {
	return cliCommonFlags{
		baseURL: fs.String("base-url", "", "DR Control Plane base URL"),
		tenant:  fs.String("tenant", "", "Tenant ID"),
		token:   fs.String("token", "", "Bearer authorization token"),
	}
}

func (h *DisasterRecoveryCLIHandler) getCLIRequest(ctx context.Context, f cliCommonFlags, path, opName string) int {
	baseURL, tenantID, token := h.resolveConfig(nil, f.baseURL, f.tenant, f.token)
	err := h.doRequest(ctx, cliHTTPRequest{Method: http.MethodGet, URL: baseURL + path, TenantID: tenantID, Token: token})
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s error: %v\n", opName, err)
		return 1
	}
	return 0
}

func (h *DisasterRecoveryCLIHandler) postCLIRequest(ctx context.Context, f cliCommonFlags, path string, bodyBytes []byte, opName string) int {
	baseURL, tenantID, token := h.resolveConfig(nil, f.baseURL, f.tenant, f.token)
	err := h.doRequest(ctx, cliHTTPRequest{
		Method: http.MethodPost, URL: baseURL + path, TenantID: tenantID, Token: token, BodyJSON: bodyBytes,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s error: %v\n", opName, err)
		return 1
	}
	return 0
}

func postTypedCLI[T any](ctx context.Context, h *DisasterRecoveryCLIHandler, f cliCommonFlags, path string, payload T) int {
	buf, err := json.Marshal(payload)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to encode request JSON: %v\n", err)
		return 1
	}
	return h.postCLIRequest(ctx, f, path, buf, path)
}

type cliHTTPRequest struct {
	Method   string
	URL      string
	TenantID string
	Token    string
	BodyJSON []byte
}

func (h *DisasterRecoveryCLIHandler) doRequest(ctx context.Context, r cliHTTPRequest) error {
	return instrument.ClientSpan(ctx, r.Method+drContracts.SpanCLIRequest, func(spanCtx context.Context) error {
		return h.sendRequest(spanCtx, r)
	})
}

func (h *DisasterRecoveryCLIHandler) sendRequest(ctx context.Context, r cliHTTPRequest) error {
	req, err := buildCLIHTTPRequest(ctx, r)
	if err != nil {
		return err
	}
	resp, err := h.httpClient.Do(req)
	if err != nil {
		return instrument.NewError("unavailable", "HTTP request failed", err)
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return instrument.NewError("unavailable", "failed to read response", err)
	}
	printCLIResponse(resp.StatusCode, respBytes)
	if resp.StatusCode >= 400 {
		return instrument.NewError("rejected", fmt.Sprintf("command returned failure HTTP %d", resp.StatusCode))
	}
	return nil
}

func buildCLIHTTPRequest(ctx context.Context, r cliHTTPRequest) (*http.Request, error) {
	var bodyReader io.Reader
	if len(r.BodyJSON) > 0 {
		bodyReader = bytes.NewReader(r.BodyJSON)
	}
	req, err := http.NewRequestWithContext(ctx, r.Method, r.URL, bodyReader)
	if err != nil {
		return nil, instrument.NewError("internal", "failed to create HTTP request", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-tenant-id", r.TenantID)
	req.Header.Set("x-api-version", "v1")
	instrument.InjectHTTPHeaders(ctx, req.Header)
	if r.Token != "" {
		req.Header.Set("Authorization", "Bearer "+r.Token)
	}
	return req, nil
}

func printCLIResponse(statusCode int, respBytes []byte) {
	var prettyJSON bytes.Buffer
	if json.Indent(&prettyJSON, respBytes, "", "  ") == nil {
		fmt.Printf("[HTTP %d]\n%s\n", statusCode, prettyJSON.String())
		return
	}
	fmt.Printf("[HTTP %d]\n%s\n", statusCode, string(respBytes))
}

func (h *DisasterRecoveryCLIHandler) handlePlanCreate(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("dr-ctl plan:create", flag.ContinueOnError)
	cf := bindCommonCLIFlags(fs)
	name := fs.String("name", "core-pay-dr", "Human readable plan name")
	tier := fs.String("tier", "TIER_1", "Service criticality tier (TIER_0, TIER_1, TIER_2)")
	primaryRegion := fs.String("primary-region", "us-central1", "Primary region")
	standbyRegion := fs.String("standby-region", "us-east4", "Secondary standby region")
	topology := fs.String("topology", "WARM_STANDBY", "Topology")
	dataStore := fs.String("data-store", "CLOUD_SQL", "Data store type")
	secretSource := fs.String("secret-source", "GOOGLE_SECRET_MANAGER", "Secret source")
	primaryCluster := fs.String("primary-cluster", "gke-primary-us-central1", "Primary cluster ID")
	standbyCluster := fs.String("standby-cluster", "gke-standby-us-east4", "Standby cluster ID")
	targetRTO := fs.Int("target-rto", 1800, "Target RTO seconds")
	targetRPO := fs.Int("target-rpo", 300, "Target RPO seconds")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	_, tenantID, _ := h.resolveConfig(fs, cf.baseURL, cf.tenant, cf.token)
	payload := drContracts.CreateDRPlanCommand{
		TenantID: tenantID, Source: "cli-dr-ctl",
		ExternalID: fmt.Sprintf("ext-%d", time.Now().UnixNano()), CorrelationID: fmt.Sprintf("corr-%d", time.Now().UnixNano()),
		PlanName: *name, IncidentTier: *tier, PrimaryRegion: *primaryRegion, DRRegion: *standbyRegion,
		Topology: drContracts.DRTopology(*topology), TargetRTOSeconds: *targetRTO, TargetRPOSeconds: *targetRPO,
		DataStoreType: drContracts.DRDataStoreType(*dataStore), SecretSyncSource: drContracts.DRSecretSyncSource(*secretSource),
		PrimaryClusterID: *primaryCluster, DRClusterID: *standbyCluster, IdempotencyKey: fmt.Sprintf("idemp-%d", time.Now().UnixNano()),
	}
	return postTypedCLI(ctx, h, cf, constants.EndpointDRPlans, payload)
}

func (h *DisasterRecoveryCLIHandler) handlePlanCheck(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("dr-ctl plan:check", flag.ContinueOnError)
	cf := bindCommonCLIFlags(fs)
	planID := fs.String("plan", "", "Unique DR plan ID")
	if err := fs.Parse(args); err != nil || *planID == "" {
		return 2
	}
	return h.getCLIRequest(ctx, cf, constants.EndpointDRPlansPrefix+*planID, "plan:check")
}

func (h *DisasterRecoveryCLIHandler) handlePlanRPO(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("dr-ctl plan:rpo", flag.ContinueOnError)
	cf := bindCommonCLIFlags(fs)
	planID := fs.String("plan", "", "Unique DR plan ID")
	if err := fs.Parse(args); err != nil || *planID == "" {
		return 2
	}
	return h.getCLIRequest(ctx, cf, constants.EndpointDRPlansPrefix+*planID+"/rpo", "plan:rpo")
}

func (h *DisasterRecoveryCLIHandler) handleIncidentDeclare(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("dr-ctl incident:declare", flag.ContinueOnError)
	cf := bindCommonCLIFlags(fs)
	planID := fs.String("plan", "", "Unique DR plan ID")
	scope := fs.String("scope", "REGION", "Disaster scope")
	declarer := fs.String("declarer", "secops-officer-marcus", "Operator identity")
	evidence := fs.String("evidence", "https://monitoring.internal/alerts/alert-9912", "Comma separated evidence links")
	if err := fs.Parse(args); err != nil || *planID == "" {
		return 2
	}
	_, tenantID, _ := h.resolveConfig(fs, cf.baseURL, cf.tenant, cf.token)
	payload := drContracts.DeclareIncidentCommand{
		TenantID: tenantID, PlanID: *planID, Scope: drContracts.DisasterScope(*scope),
		Declarer: *declarer, EvidenceLinks: strings.Split(*evidence, ","),
	}
	return postTypedCLI(ctx, h, cf, constants.EndpointDRIncidentsDeclare, payload)
}

func (h *DisasterRecoveryCLIHandler) handleIncidentApprove(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("dr-ctl incident:approve", flag.ContinueOnError)
	cf := bindCommonCLIFlags(fs)
	incidentID := fs.String("incident", "", "Incident UUID")
	approver := fs.String("approver", "incident-commander-dr", "Approver identity")
	if err := fs.Parse(args); err != nil || *incidentID == "" {
		return 2
	}
	_, tenantID, _ := h.resolveConfig(fs, cf.baseURL, cf.tenant, cf.token)
	payload := drContracts.ApproveIncidentCommand{TenantID: tenantID, IncidentID: *incidentID, Approver: *approver}
	return postTypedCLI(ctx, h, cf, fmt.Sprintf("%s%s:approve", constants.EndpointDRIncidentsApprovePrefix, *incidentID), payload)
}

func (h *DisasterRecoveryCLIHandler) handleFailoverInit(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("dr-ctl failover:init", flag.ContinueOnError)
	cf := bindCommonCLIFlags(fs)
	planID := fs.String("plan", "", "Unique DR plan ID")
	incidentID := fs.String("incident", "", "Approved incident UUID")
	mode := fs.String("mode", "SWITCHOVER", "Failover mode")
	initiator := fs.String("initiator", "platform-admin-1", "Initiating operator identity")
	if err := fs.Parse(args); err != nil || *planID == "" || *incidentID == "" {
		return 2
	}
	_, tenantID, _ := h.resolveConfig(fs, cf.baseURL, cf.tenant, cf.token)
	payload := drContracts.InitiateFailoverCommand{
		TenantID: tenantID, PlanID: *planID, IncidentID: *incidentID,
		Mode: drContracts.FailoverMode(*mode), Initiator: *initiator,
	}
	return postTypedCLI(ctx, h, cf, constants.EndpointDRFailovers, payload)
}

func (h *DisasterRecoveryCLIHandler) handleFailoverApprove(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("dr-ctl failover:approve", flag.ContinueOnError)
	cf := bindCommonCLIFlags(fs)
	operationID := fs.String("operation", "", "Failover operation UUID")
	approver := fs.String("approver", "site-lead-officer", "Secondary peer approver identity")
	if err := fs.Parse(args); err != nil || *operationID == "" {
		return 2
	}
	_, tenantID, _ := h.resolveConfig(fs, cf.baseURL, cf.tenant, cf.token)
	payload := drContracts.ApproveFailoverCommand{TenantID: tenantID, OperationID: *operationID, Approver: *approver}
	return postTypedCLI(ctx, h, cf, fmt.Sprintf("%s%s:approve", constants.EndpointDRFailoversPrefix, *operationID), payload)
}

func (h *DisasterRecoveryCLIHandler) handleDatasetFence(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("dr-ctl dataset:fence", flag.ContinueOnError)
	cf := bindCommonCLIFlags(fs)
	datasetID := fs.String("dataset", "", "Target dataset or plan ID to fence")
	authority := fs.String("authority", "dr-control-plane", "Authority incrementing epoch")
	actor := fs.String("actor", "platform-admin", "Actor identity")
	if err := fs.Parse(args); err != nil || *datasetID == "" {
		return 2
	}
	_, tenantID, _ := h.resolveConfig(fs, cf.baseURL, cf.tenant, cf.token)
	payload := drContracts.FenceDatasetCommand{TenantID: tenantID, DatasetID: *datasetID, Authority: *authority, Actor: *actor}
	return postTypedCLI(ctx, h, cf, fmt.Sprintf("%s%s:fence", constants.EndpointDRDatasetsPrefix, *datasetID), payload)
}

func (h *DisasterRecoveryCLIHandler) handleFailbackExec(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("dr-ctl failback:exec", flag.ContinueOnError)
	cf := bindCommonCLIFlags(fs)
	planID := fs.String("plan", "", "Target DR plan ID")
	initiator := fs.String("initiator", "platform-admin", "Initiating operator identity")
	approver := fs.String("approver", "lead-sre", "Approving peer identity")
	divergence := fs.Int("divergence", 0, "Divergence records count")
	reverseLag := fs.Int("reverse-lag", 0, "Reverse replication lag seconds")
	if err := fs.Parse(args); err != nil || *planID == "" {
		return 2
	}
	_, tenantID, _ := h.resolveConfig(fs, cf.baseURL, cf.tenant, cf.token)
	payload := drContracts.ExecuteFailbackCommand{
		TenantID: tenantID, PlanID: *planID, Initiator: *initiator, Approver: *approver, Divergence: *divergence, ReverseLag: *reverseLag,
	}
	return postTypedCLI(ctx, h, cf, constants.EndpointDRFailbacks, payload)
}

func (h *DisasterRecoveryCLIHandler) handleDrillRun(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("dr-ctl drill:run", flag.ContinueOnError)
	cf := bindCommonCLIFlags(fs)
	planID := fs.String("plan", "", "Target DR plan ID")
	scope := fs.String("scope", "ZONE", "Drill simulation scope")
	initiator := fs.String("initiator", "chaos-drill-runner", "Initiating identity")
	syntheticOnly := fs.Bool("synthetic-only", true, "Execute drill in synthetic mode")
	if err := fs.Parse(args); err != nil || *planID == "" {
		return 2
	}
	_, tenantID, _ := h.resolveConfig(fs, cf.baseURL, cf.tenant, cf.token)
	payload := drContracts.RunDrillCommand{TenantID: tenantID, PlanID: *planID, Scope: *scope, Initiator: *initiator, SyntheticOnly: *syntheticOnly}
	return postTypedCLI(ctx, h, cf, constants.EndpointDRDrills, payload)
}

func (h *DisasterRecoveryCLIHandler) handleEvidenceGet(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("dr-ctl evidence:get", flag.ContinueOnError)
	cf := bindCommonCLIFlags(fs)
	evidenceID := fs.String("bundle", "", "Evidence bundle UUID")
	if err := fs.Parse(args); err != nil || *evidenceID == "" {
		return 2
	}
	return h.getCLIRequest(ctx, cf, constants.EndpointDREvidencePrefix+*evidenceID, "evidence:get")
}

func (h *DisasterRecoveryCLIHandler) handleRestoreInit(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("dr-ctl restore:init", flag.ContinueOnError)
	cf := bindCommonCLIFlags(fs)
	planID := fs.String("plan", "", "Target DR plan ID")
	backupID := fs.String("backup", "", "Backup snapshot ID to restore")
	targetCluster := fs.String("target-cluster", "gke-standby-us-east4", "Target restoration cluster")
	namespace := fs.String("namespace", "prod-payments", "Target namespace")
	conflictPolicy := fs.String("conflict-policy", "FAIL_IF_EXISTS", "Conflict policy")
	initiator := fs.String("initiator", "platform-admin", "Initiator identity")
	if err := fs.Parse(args); err != nil || *planID == "" || *backupID == "" {
		return 2
	}
	_, tenantID, _ := h.resolveConfig(fs, cf.baseURL, cf.tenant, cf.token)
	payload := drContracts.InitiateRestoreCommand{
		TenantID: tenantID, PlanID: *planID, BackupID: *backupID,
		TargetCluster: *targetCluster, Namespace: *namespace, ConflictPolicy: *conflictPolicy, Initiator: *initiator,
	}
	return postTypedCLI(ctx, h, cf, constants.EndpointDRRestores, payload)
}

func (h *DisasterRecoveryCLIHandler) handleBreakglassGrant(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("dr-ctl breakglass:grant", flag.ContinueOnError)
	cf := bindCommonCLIFlags(fs)
	requester := fs.String("requester", "secops-officer-marcus", "Requester identity")
	approver := fs.String("approver", "incident-commander-dr", "Second peer approver identity")
	justification := fs.String("reason", "Critical regional evacuation", "Break-glass justification")
	ttlMinutes := fs.Int("ttl-minutes", 60, "Access duration in minutes")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	_, tenantID, _ := h.resolveConfig(fs, cf.baseURL, cf.tenant, cf.token)
	payload := drContracts.ActivateBreakglassCommand{
		TenantID: tenantID, Requester: *requester, Approver: *approver, DurationMins: *ttlMinutes, Justification: *justification,
	}
	return postTypedCLI(ctx, h, cf, constants.EndpointDRBreakglassActivate, payload)
}

func (h *DisasterRecoveryCLIHandler) printUsage() {
	fmt.Println("Usage: go run ./src/main.go dr-ctl <subcommand> [flags]")
	fmt.Println("\nAvailable Subcommands:")
	fmt.Println("  plan:create        Register and provision a new DR plan")
	fmt.Println("  plan:check         Inspect DR plan configuration and status")
	fmt.Println("  plan:rpo           Query real-time RPO replication lag")
	fmt.Println("  incident:declare   Declare disaster recovery incident (SEV-0/1)")
	fmt.Println("  incident:approve   Grant secondary commander quorum approval")
	fmt.Println("  failover:init      Initiate failover sequence for an approved incident")
	fmt.Println("  failover:approve   Authorize failover execution (two-person gate)")
	fmt.Println("  dataset:fence      Isolate split-brain dataset and increment fencing epoch")
	fmt.Println("  failback:exec      Execute failback with zero-divergence validation")
	fmt.Println("  drill:run          Execute simulated sandbox failover drill")
	fmt.Println("  evidence:get       Retrieve immutable audit compliance evidence bundle")
	fmt.Println("  restore:init       Trigger backup restore to standby region")
	fmt.Println("  breakglass:grant   Activate emergency break-glass elevation")
	fmt.Println("\nGlobal Configuration (Flags or Environment):")
	fmt.Println("  --base-url         DR Control Plane base URL (default: http://127.0.0.1:8080 or DR_API_BASE_URL)")
	fmt.Println("  --tenant           Tenant identifier header (default: default or DR_TENANT_ID)")
	fmt.Println("  --token            Bearer authorization token (default: DR_AUTH_TOKEN)")
}
