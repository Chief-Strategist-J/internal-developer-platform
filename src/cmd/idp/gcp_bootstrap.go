/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDP TERMINAL GCP SA/IAM API BOOTSTRAPPER

 1. Role:
    - Executes GCP Service Account, Folder/Org IAM, and serviceAccountTokenCreator provisioning
    from the user's terminal with explicit interactive confirmation, ADC OAuth2 token, and
    the IDP /v1/environments/bootstrap:gcp HTTP API (zero gcloud shell execution).
 2. Invariants:
    - Strictly typed request/response payloads; <= 30 lines per function; zero inline comments below header.
*/
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"golang.org/x/oauth2/google"

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
)

type gcpBootstrapFlags struct {
	enabled    bool
	project    string
	folder     string
	runtime    string
	topology   string
	configPath string
	dryRun     bool
	yes        bool
}

type gcpBootstrapAPIPayload struct {
	ProjectID         string `json:"project_id"`
	TargetFolderOrOrg string `json:"target_folder_or_org"`
	RuntimeSA         string `json:"runtime_sa"`
	Topology          string `json:"topology"`
	DryRun            bool   `json:"dry_run"`
	AdminAccessToken  string `json:"admin_access_token,omitempty"`
}

type gcpBootstrapAPIResponse struct {
	Success bool `json:"success"`
	Data    struct {
		ProjectID          string            `json:"project_id"`
		Topology           string            `json:"topology"`
		ServiceAccountsMap map[string]string `json:"service_accounts_map"`
	} `json:"data"`
	Error string `json:"error"`
}

func runInstallWithArgs(ctx context.Context, args []string) error {
	force := false
	for _, a := range args {
		if a == "--bootstrap-gcp" || strings.HasPrefix(a, "--bootstrap-gcp=") {
			return runGCPBootstrapCLI(ctx, args)
		}
		if a == "--force" {
			force = true
		}
	}
	return runInstallWithForce(ctx, force)
}

func parseGCPBootstrapFlags(args []string) (gcpBootstrapFlags, error) {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	var f gcpBootstrapFlags
	fs.BoolVar(&f.enabled, "bootstrap-gcp", false, "Provision GCP control-plane SAs via Go REST APIs")
	fs.StringVar(&f.project, "gcp-project", "", "Control-plane GCP Project ID")
	fs.StringVar(&f.folder, "gcp-folder", "", "Target folders/<id> or organizations/<id>")
	fs.StringVar(&f.runtime, "gcp-runtime-sa", "", "Runtime SA email allowed to impersonate")
	fs.StringVar(&f.topology, "gcp-topology", "dual", "SA topology: dual or nine_role")
	fs.StringVar(&f.configPath, "config", "config/default.yaml", "Path to config file or directory")
	fs.BoolVar(&f.dryRun, "dry-run", false, "Plan without calling GCP IAM APIs")
	fs.BoolVar(&f.yes, "yes", false, "Skip interactive terminal confirmation")
	if err := fs.Parse(args); err != nil {
		return gcpBootstrapFlags{}, err
	}
	return f, nil
}

func runGCPBootstrapCLI(ctx context.Context, args []string) error {
	f, err := parseGCPBootstrapFlags(args)
	if err != nil {
		return err
	}
	if !f.dryRun && !f.yes && !confirmTerminalPrompt(f) {
		return fmt.Errorf("aborted by user before calling GCP IAM APIs")
	}
	cfg, cfgErr := config.LoadConfig(f.configPath)
	adminTok, err := resolveCLIAdminToken(cfg, cfgErr, f.dryRun)
	if err != nil {
		return err
	}
	jwtTok, err := fetchAuthToken(ctx, "platform-admin")
	if err != nil {
		return err
	}
	res, err := invokeBootstrapEndpoint(ctx, f, adminTok, jwtTok)
	if err != nil {
		return err
	}
	printBootstrapYAML(res.Data.ServiceAccountsMap)
	return nil
}

func confirmTerminalPrompt(f gcpBootstrapFlags) bool {
	fmt.Printf("About to provision GCP SAs (%s topology) in project %q for %q (runtime SA: %q).\nProceed via GCP IAM APIs? [y/N]: ", f.topology, f.project, f.folder, f.runtime)
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	ans := strings.ToLower(strings.TrimSpace(line))
	return ans == "y" || ans == "yes"
}

func resolveCLIAdminToken(cfg *config.AppConfig, cfgErr error, dryRun bool) (string, error) {
	if dryRun {
		return "", nil
	}
	if cfgErr != nil {
		return "", fmt.Errorf("failed to load config (%v): pass --config=path/to/default.yaml", cfgErr)
	}
	scope := cfg.Endpoints.External["environment_management"][constants.ExtEndpointKeyGCPOAuthScope]
	if strings.TrimSpace(scope) == "" {
		return "", fmt.Errorf("missing %s in config/endpoints.yaml", constants.ExtEndpointKeyGCPOAuthScope)
	}
	ts, err := google.DefaultTokenSource(context.Background(), scope)
	if err != nil {
		return "", fmt.Errorf("gcp application-default credentials unavailable (run gcloud auth application-default login): %w", err)
	}
	tok, err := ts.Token()
	if err != nil {
		return "", err
	}
	return tok.AccessToken, nil
}

func invokeBootstrapEndpoint(ctx context.Context, f gcpBootstrapFlags, adminTok, jwtTok string) (gcpBootstrapAPIResponse, error) {
	return instrument.ClientSpanResult(ctx, "idp-cli.http.bootstrap_gcp", func(spanCtx context.Context) (gcpBootstrapAPIResponse, error) {
		bodyBytes, _ := json.Marshal(gcpBootstrapAPIPayload{
			ProjectID: f.project, TargetFolderOrOrg: f.folder, RuntimeSA: f.runtime,
			Topology: f.topology, DryRun: f.dryRun, AdminAccessToken: adminTok,
		})
		req, err := http.NewRequestWithContext(spanCtx, http.MethodPost, apiURL()+constants.EndpointEnvironmentsBootstrapGCP, bytes.NewReader(bodyBytes))
		if err != nil {
			return gcpBootstrapAPIResponse{}, err
		}
		req.Header.Set("Authorization", "Bearer "+jwtTok)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", fmt.Sprintf("bootstrap-gcp-%d", time.Now().UnixNano()))
		instrument.InjectHTTPHeaders(spanCtx, req.Header)
		return executeBootstrapHTTP(req)
	})
}

func executeBootstrapHTTP(req *http.Request) (gcpBootstrapAPIResponse, error) {
	resp, err := resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		return gcpBootstrapAPIResponse{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	var parsed gcpBootstrapAPIResponse
	if err := json.Unmarshal(raw, &parsed); err != nil || resp.StatusCode >= 300 {
		return gcpBootstrapAPIResponse{}, fmt.Errorf("bootstrap failed (%d): %s", resp.StatusCode, string(raw))
	}
	return parsed, nil
}

func printBootstrapYAML(saMap map[string]string) {
	fmt.Println("[SUCCESS] GCP Service Accounts & IAM bindings ready. Add to config/default.yaml:")
	fmt.Println("environment_management:\n  service_accounts:")
	keys := make([]string, 0, len(saMap))
	for k := range saMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("    %s: %q\n", k, saMap[k])
	}
}
