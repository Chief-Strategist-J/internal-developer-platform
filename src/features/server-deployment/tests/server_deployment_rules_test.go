package tests

import (
	"errors"
	"net"
	"os/exec"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"internal-developer-platform/src/features/server-deployment/internal/contracts"
	"internal-developer-platform/src/features/server-deployment/internal/domain/rules"
)

func TestQuoteKeepsHostileArgumentsLiteral(t *testing.T) {
	hostile := `a'; echo INJECTED; $(echo x) "` + "\n`id`"
	out, err := exec.Command("sh", "-c", rules.Quote([]string{"printf", "%s", hostile})).Output()
	require.NoError(t, err)
	require.Equal(t, hostile, string(out))
}

func TestAppRejectsHostileValues(t *testing.T) {
	good := contracts.CreateAppRequest{ServerID: "srv_1", Name: "web", RepositoryID: "r", CommitSHA: "0123456789012345678901234567890123456789", ContainerPort: 80, Hostname: "10.0.0.5", Dockerfile: "Dockerfile"}
	require.NoError(t, rules.App(good))
	for _, mutate := range []func(*contracts.CreateAppRequest){
		func(r *contracts.CreateAppRequest) { r.Hostname = "a.com; } server {" },
		func(r *contracts.CreateAppRequest) { r.Dockerfile = "../etc/passwd" },
		func(r *contracts.CreateAppRequest) { r.CommitSHA = "main" },
		func(r *contracts.CreateAppRequest) { r.Name = "-rm" },
	} {
		bad := good
		mutate(&bad)
		require.Error(t, rules.App(bad))
	}
}

func TestDialScreenAndPublishedPort(t *testing.T) {
	require.False(t, rules.DialAllowed(net.ParseIP("169.254.169.254"), false))
	require.False(t, rules.DialAllowed(net.ParseIP("127.0.0.1"), false))
	require.True(t, rules.DialAllowed(net.ParseIP("10.1.2.3"), false))
	port, err := rules.PublishedPort("127.0.0.1:49153\n")
	require.NoError(t, err)
	require.Equal(t, 49153, port)
}

func TestSharedProxyConfigsKeepEverySite(t *testing.T) {
	cfg := contracts.Config{NginxListenPort: 80, HTTPSListenPort: 443, CertDir: "/etc/letsencrypt", ProxyConfDir: "/etc/idp-proxy", ProxyTimeoutSeconds: 60}
	sites := []rules.Site{{AppID: "app_1", Hostname: "a.example.com", Upstream: 40001, TLS: true}, {AppID: "app_2", Hostname: "b.example.com", Upstream: 40002}}
	for _, web := range []string{contracts.WebCaddy, contracts.WebHAProxy, contracts.WebEnvoy, contracts.WebLighttpd} {
		out := rules.RenderShared(cfg, web, sites)
		require.Contains(t, out, "a.example.com", web)
		require.Contains(t, out, "b.example.com", web)
		require.Contains(t, out, "/etc/letsencrypt/live/idp-app_1/fullchain.pem", web)
		require.NotContains(t, out, "idp-app_2/fullchain.pem", web)
	}
}

func TestImageSourceAndKubeExposure(t *testing.T) {
	require.NoError(t, rules.ImageSource("registry.example.com:5000/team/web:1.2", ""))
	for _, bad := range []string{"", "-rm:1", "nginx", "registry.example.com:5000/web", "a b:1"} {
		require.Error(t, rules.ImageSource(bad, ""), bad)
	}
	require.Error(t, rules.ImageSource("nginx:1", "run_1"))
	cfg := contracts.Config{KubeNamespace: "idp"}
	require.Contains(t, rules.KubeAppManifest(cfg, "app_1", "idp/app_1:rel_1", "rel_1", 80, false), `"type":"NodePort"`)
	require.Contains(t, rules.KubeAppManifest(cfg, "app_1", "idp/app_1:rel_1", "rel_1", 80, true), `"type":"LoadBalancer"`)
}

func TestSitesAndRecordOwnership(t *testing.T) {
	cfg := contracts.Config{NginxListenPort: 80, HTTPSListenPort: 443, CertDir: "/etc/letsencrypt"}
	for _, web := range []string{contracts.WebNginx, contracts.WebApache, contracts.WebTraefik} {
		site := rules.Site{AppID: "app_1", Hostname: "a.example.com", Upstream: 49153}
		require.NotContains(t, rules.RenderSite(cfg, web, site), "fullchain.pem")
		site.TLS = true
		require.Contains(t, rules.RenderSite(cfg, web, site), "/etc/letsencrypt/live/idp-app_1/fullchain.pem")
	}
	owned := contracts.DNSRecord{Type: "A", Value: "10.0.0.5"}
	require.True(t, rules.SameRecord([]contracts.DNSEntry{{Type: "A", Values: []string{"10.0.0.5"}}}, owned))
	require.False(t, rules.SameRecord([]contracts.DNSEntry{{Type: "A", Values: []string{"10.0.0.5", "10.0.0.6"}}}, owned))
	require.False(t, rules.SameRecord(nil, owned))
}

func TestTenantSettings(t *testing.T) {
	for _, bad := range []contracts.SettingOverrides{
		{ACMEDirectoryURL: "http://ca.example.com/directory"},
		{ACMEEmail: "-oops@example.com"},
		{ACMEHTTPPort: 80},
		{ACMEHTTPPort: 70000},
		{TraefikImage: "-v /:/host"},
		{CertAlertWindowDays: -1},
	} {
		require.Error(t, rules.Settings(bad), "%+v", bad)
	}
	require.NoError(t, rules.Settings(contracts.SettingOverrides{}))
	base := contracts.Config{ACMEHTTPPort: 8089, TraefikImage: "traefik:v3"}
	stored := rules.MergeSettings(contracts.SettingOverrides{ACMEHTTPPort: 9000}, contracts.SettingOverrides{ACMEEmail: "ops@example.com"})
	got := rules.ApplySettings(base, stored)
	require.Equal(t, 9000, got.ACMEHTTPPort)
	require.Equal(t, "ops@example.com", got.ACMEEmail)
	require.Equal(t, "traefik:v3", got.TraefikImage)
}

func TestDiscoverySectionStates(t *testing.T) {
	failed := errors.New("Process exited with status 1")
	require.Equal(t, contracts.SectionRead, rules.SectionState("anything", nil))
	require.Equal(t, contracts.SectionDenied, rules.SectionState("permission denied while trying to connect to the Docker daemon socket", failed))
	require.Equal(t, contracts.SectionAbsent, rules.SectionState("sh: 1: docker: not found", errors.New("Process exited with status 127")))
	require.Equal(t, contracts.SectionStopped, rules.SectionState("Cannot connect to the Docker daemon", failed))
	require.Equal(t, contracts.SectionFailed, rules.SectionState("boom", failed))
}

func TestDiscoveryProbesAreUnprivileged(t *testing.T) {
	for _, p := range rules.Probes() {
		require.False(t, slices.Contains(p.Argv, "sudo"), p.Section)
		require.True(t, rules.KnownSection(p.Section))
	}
}

func TestDiscoverySectionItems(t *testing.T) {
	require.Equal(t, []any{}, rules.SectionItems(" \n"))
	require.Len(t, rules.SectionItems(`[{"a":1},{"a":2}]`), 2)
	require.Equal(t, []any{"Linux 6.8", "x86_64"}, rules.SectionItems("Linux 6.8\nx86_64"))
}

func TestDiscoveryReportsAndRuntimes(t *testing.T) {
	denied := contracts.DiscoverySection{Name: "containers", State: contracts.SectionDenied}
	require.True(t, rules.Permission(denied))
	require.True(t, rules.Warning(denied))
	require.False(t, rules.Warning(contracts.DiscoverySection{Name: "os", State: contracts.SectionRead}))
	require.Equal(t, []contracts.SectionSummary{{Name: "docker", State: contracts.SectionDenied}},
		rules.Runtimes([]contracts.DiscoverySection{denied, {Name: "os"}}))
}

func TestMonitoringPlanRules(t *testing.T) {
	spec := contracts.Spec{Image: "registry.example/agent:1.2.0", HostPort: 9100, ContainerPort: 9100}
	require.NoError(t, rules.Spec(spec))
	require.Error(t, rules.Spec(contracts.Spec{Image: "registry.example/agent:latest"}))
	require.Error(t, rules.Spec(contracts.Spec{Image: "registry.example/agent"}))

	install := contracts.PlanItem{Action: contracts.ActionInstall, Name: "node", Spec: spec}
	remove := contracts.PlanItem{Action: contracts.ActionRemove, Name: "node", Spec: spec}
	replace := contracts.PlanItem{Action: contracts.ActionReplace, Name: "node", Spec: spec, Previous: &contracts.Spec{Image: "registry.example/agent:1.1.0"}}

	gone, _ := rules.Observe("Error: No such object: idp-mon-node", true)
	lost, _ := rules.Observe("connection closed", true)
	require.Equal(t, rules.ObservedGone, gone)
	require.Equal(t, rules.ObservedUnknown, lost)

	require.False(t, rules.Judge(remove, "p.2", lost, "", true).Done, "an unreadable server does not prove a removal")
	require.True(t, rules.Judge(remove, "p.2", gone, "", true).Forget)
	require.True(t, rules.Judge(install, "p.2", lost, "", true).Save, "a possibly installed container stays recorded")
	require.False(t, rules.Judge(install, "p.2", rules.ObservedRunning, "other", true).Save)
	require.True(t, rules.Judge(install, "p.2", rules.ObservedRunning, "p.2", true).Done)
	require.True(t, rules.Judge(replace, "p.2", gone, "", true).Restore)
	require.False(t, rules.Judge(replace, "p.2", rules.ObservedRunning, "p.1", true).Restore)

	require.True(t, rules.NeedsFreePort(replace), "the host port changes")
	adopted := contracts.PlanItem{Action: contracts.ActionRemove, Spec: contracts.Spec{Container: "mine"}}
	require.Empty(t, rules.PlanCommands("p.2", adopted), "the user's own container is never removed")

	replace.State = contracts.ItemDone
	undo := rules.Inverse([]contracts.PlanItem{replace})
	require.Equal(t, "registry.example/agent:1.1.0", undo[0].Spec.Image)
	require.Equal(t, spec.Image, undo[0].Previous.Image)
}

func TestMountsRefuseControlOfTheServer(t *testing.T) {
	for _, source := range []string{"/", "//", "/etc", "/etc/shadow", "/proc", "/sys/fs", "/root/.ssh", "/var/run/docker.sock", "/run/docker.sock", "/var/run", "/run", "/var", "/srv/../etc", "/./proc"} {
		require.Error(t, rules.Mounts([]contracts.Mount{{Source: source, Target: "/data"}}), source)
	}
	for _, source := range []string{"/srv/data", "/var/log", "/etcetera", "/opt/root"} {
		require.NoError(t, rules.Mounts([]contracts.Mount{{Source: source, Target: "/data"}}), source)
	}
}

func TestRedactMasksCredentials(t *testing.T) {
	for _, line := range []string{
		"DB_PASSWORD=hunter2secret",
		`{"api_key": "hunter2secret"}`,
		"Authorization: Bearer hunter2secret",
		"sending bearer hunter2secret",
		"dial postgres://app:hunter2secret@db:5432/x",
		"-----BEGIN PRIVATE KEY-----\nhunter2secret\n-----END PRIVATE KEY-----",
	} {
		require.NotContains(t, rules.Redact(line), "hunter2secret", line)
	}
	require.Equal(t, "listening on :8080", rules.Redact("listening on :8080"))
}

func TestGoneNeedsDockerToSayIt(t *testing.T) {
	seen, _ := rules.Observe("error: no such object: idp-x", true)
	require.Equal(t, rules.ObservedGone, seen)
	seen, _ = rules.Observe("ssh: connection lost", true)
	require.Equal(t, rules.ObservedUnknown, seen)
	item := contracts.PlanItem{Action: contracts.ActionReplace}
	require.True(t, rules.Judge(item, "p.1", rules.ObservedGone, "", true).Absent)
	require.False(t, rules.Judge(item, "p.1", rules.ObservedUnknown, "", true).Restore)
}

func TestCertificateImageAndAddressRules(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	expires, err := rules.NotAfter("notAfter=Jan  5 10:00:00 2027 GMT\n")
	require.NoError(t, err)
	require.Equal(t, contracts.CertExpiring, rules.CertState(&expires, "", 30*24*time.Hour, now))
	require.Equal(t, contracts.CertActive, rules.CertState(&expires, "", time.Hour, now))
	require.Equal(t, contracts.CertExpired, rules.CertState(&now, "", time.Hour, now))
	require.Equal(t, contracts.CertFailed, rules.CertState(nil, "challenge failed", time.Hour, now))
	require.Equal(t, contracts.CertNone, rules.CertState(nil, "", time.Hour, now))

	require.Equal(t, "repo/web:run_a", rules.ImageTag("repo/web", "RUN_A"))
	require.Equal(t, "host:5000/web:v1", rules.ImageTag("host:5000/web:v1", "RUN_A"))
	require.Equal(t, "A", rules.RecordType("10.0.0.5"))
	require.Equal(t, "AAAA", rules.RecordType("2001:db8::1"))
	require.Equal(t, "CNAME", rules.RecordType("app.example.com"))
	require.Equal(t, "http://[2001:db8::1]:8080", rules.URL("2001:db8::1", 8080, 443, false))
	require.Equal(t, "https://app.example.com", rules.URL("app.example.com", 80, 443, true))
	require.Equal(t, []string{"docker", "ps"}, rules.Privileged(contracts.RootUser, "docker", "ps"))
	require.Equal(t, []string{"sudo", "-n", "docker", "ps"}, rules.Privileged("deploy", "docker", "ps"))
	require.Error(t, rules.Commit("main"))
}
