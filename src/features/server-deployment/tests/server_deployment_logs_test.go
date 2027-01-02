package tests

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
	"internal-developer-platform/src/features/server-deployment/internal/domain/rules"
	"internal-developer-platform/src/features/server-deployment/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/server-deployment/internal/service"
)

// Captured on 2027-01-01 from `docker logs --timestamps <container> 2>&1`.
const dockerCapture = `2027-01-01T07:48:58.309731274Z db password=hunter2 rejected
2027-01-01T07:48:58.309847967Z server started on :8080
2027-01-01T07:48:58.309858658Z ` + `
2027-01-01T07:48:58.309864527Z request done  status=200
`

// Captured on 2027-01-01 from `journalctl --utc --output=short-iso-precise`; the host name is replaced.
const journalCapture = `2027-01-01T07:49:02.866324+0000 host idp-logcap-204765[205402]: probe started
2027-01-01T07:49:02.884568+0000 host idp-logcap-204765[205404]: token=abc123 refused
2027-01-01T07:49:02.884568+0000 host idp-logcap-204765[205404]: second line of message
`

func texts(lines []contracts.LogLine) (out []string) {
	for _, l := range lines {
		out = append(out, l.Line)
	}
	return out
}

func TestParseCapturedLogs(t *testing.T) {
	docker := rules.ParseLogs("web", dockerCapture, time.Time{})
	require.Equal(t, []string{"db password=[redacted] rejected", "server started on :8080", "", "request done  status=200"}, texts(docker))
	require.Equal(t, time.Date(2027, 1, 1, 7, 48, 58, 309731000, time.UTC), docker[0].At)
	require.Equal(t, "web", docker[0].Source)
	require.Len(t, rules.ParseLogs("web", dockerCapture, docker[1].At), 2, "lines up to the last stored one are dropped")

	journal := rules.ParseLogs(contracts.LogJournal, journalCapture, time.Time{})
	require.Len(t, journal, 3)
	require.Equal(t, "host idp-logcap-204765[205404]: token=[redacted] refused", journal[1].Line)
}

func TestCutAnswerLeavesTheLastInstantForTheNextRead(t *testing.T) {
	cut := journalCapture[:len(journalCapture)-5]
	require.Len(t, rules.ParseChunk(contracts.LogJournal, cut, time.Time{}, true), 1, "both lines of one instant are read again")
	long := dockerCapture[:strings.Index(dockerCapture, "rejected")]
	require.Equal(t, []string{"db password=[redacted] "}, texts(rules.ParseChunk("web", long, time.Time{}, true)), "a line over the limit is kept cut")
}

func TestDrainReadsEveryLineOfABusyContainer(t *testing.T) {
	const image, limit, count = "haproxy:3.4.11-alpine", 512, 100
	if err := exec.Command("docker", "image", "inspect", image).Run(); err != nil {
		t.Skipf("docker or %s is not available: %v", image, err)
	}
	name := fmt.Sprintf("idp-logtest-%d", time.Now().UnixNano())
	script := fmt.Sprintf(`i=0; while [ $i -lt %d ]; do echo "line $i"; echo "err $i" >&2; i=$((i+1)); done; printf '%%0%dd\n' 7; echo the-end`, count, limit*3)
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
	require.NoError(t, exec.Command("docker", "run", "--name", name, "--entrypoint", "sh", image, "-c", script).Run())

	// The command the collector sends over SSH, run here against the same docker CLI.
	read := func(stream contracts.LogStream, after time.Time) (string, bool, error) {
		argv := rules.DockerLogs(stream, after, limit, count*3)
		out, err := exec.Command(argv[0], argv[1:]...).Output()
		require.LessOrEqual(t, len(out), limit)
		if cut := len(out) >= limit; cut {
			return string(out), true, nil
		}
		return string(out), false, err
	}
	seen, reads := map[string]bool{}, 0
	require.NoError(t, rules.DrainLogs(map[contracts.LogStream]time.Time{{Source: name}: {}, {Source: name, Stderr: true}: {}}, read, func(lines []contracts.LogLine) error {
		reads++
		for _, l := range lines {
			seen[l.Line] = true
		}
		return nil
	}))
	require.Greater(t, reads, 1)
	for i := range count {
		require.True(t, seen[fmt.Sprintf("line %d", i)], "line %d", i)
		require.True(t, seen[fmt.Sprintf("err %d", i)], "err %d", i)
	}
	require.True(t, seen["the-end"], "reading moves past a line longer than the limit")

	_, _, err := read(contracts.LogStream{Source: name + "-missing"}, time.Time{})
	require.Error(t, err, "a failing command is still reported")
}

func TestLogStorageSearchExpiryAndTrustChoices(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, db.Ping())

	ctx := t.Context()
	store := adapters.NewPostgresStore(db)
	tenant := fmt.Sprintf("srvlog-%d", time.Now().UnixNano())
	id := "srv_" + tenant
	event := func(kind string) contracts.Event {
		return contracts.Event{Type: kind, AggregateType: contracts.AggregateServer, AggregateID: id, ActorID: tenant}
	}
	require.NoError(t, store.InsertServer(ctx, contracts.Server{
		TenantID: tenant, ID: id, Name: "web-1", Host: "10.0.0.5", Port: 22, User: "root", HostKey: "key", Fingerprint: "print",
		WebServer: contracts.WebNone, ActiveWeb: contracts.WebNone, CreatedAt: time.Now().UTC(), CollectLogs: true, DiscoverOnTrust: true, SetUpOnTrust: true,
	}, event(contracts.EventServerAdded)))
	t.Cleanup(func() {
		require.NoError(t, store.DeleteServer(context.Background(), tenant, id, event(contracts.EventServerRemoved)))
	})

	now := time.Now().UTC().Truncate(time.Microsecond)
	require.NoError(t, store.InsertLogs(ctx, tenant, id, []contracts.LogLine{
		{Source: "web", At: now.Add(-2 * time.Hour), Line: "expired"},
		{Source: "web", At: now.Add(-2 * time.Minute), Line: "GET /health"},
		{Source: "web", At: now.Add(-time.Minute), Line: "Error: timeout"},
		{Source: contracts.LogJournal, At: now, Line: "unit started"},
	}))

	svc := service.New(contracts.Config{MaxListLimit: 2, LogRetentionHours: 1}, service.Deps{Store: store})
	first, err := svc.Logs(ctx, tenant, id, "", "", "")
	require.NoError(t, err)
	require.Equal(t, []string{"unit started", "Error: timeout"}, texts(first.Items))
	require.Equal(t, []string{contracts.LogJournal, "web"}, first.Sources)
	second, err := svc.Logs(ctx, tenant, id, "", "", first.NextCursor)
	require.NoError(t, err)
	require.Equal(t, []string{"GET /health"}, texts(second.Items), "an expired line is not served")
	require.Empty(t, second.NextCursor)
	found, err := svc.Logs(ctx, tenant, id, "web", "error", "")
	require.NoError(t, err)
	require.Equal(t, []string{"Error: timeout"}, texts(found.Items))
	other, err := store.Logs(ctx, tenant+"-other", id, contracts.LogQuery{Limit: 10})
	require.NoError(t, err)
	require.Empty(t, other, "another tenant sees nothing")

	require.NoError(t, store.PurgeLogs(ctx, tenant, id, now.Add(-time.Hour)))
	kept, err := store.Logs(ctx, tenant, id, contracts.LogQuery{Limit: 10})
	require.NoError(t, err)
	require.Len(t, kept, 3, "expired lines are deleted")

	summary, err := svc.LogSummary(ctx, tenant, id)
	require.NoError(t, err)
	require.Equal(t, 1, summary.ErrorGroups)
	require.Len(t, summary.TopErrors, 1)
	require.Equal(t, 1, summary.TopErrors[0].Count)
	require.Len(t, summary.Sources, 2)

	srv, err := store.Server(ctx, tenant, id)
	require.NoError(t, err)
	require.True(t, srv.DiscoverOnTrust && srv.SetUpOnTrust)
	require.NoError(t, store.TrustServer(ctx, tenant, id, event(contracts.EventServerTrusted)))
	srv, err = store.Server(ctx, tenant, id)
	require.NoError(t, err)
	require.True(t, srv.Trusted)
	require.False(t, srv.DiscoverOnTrust || srv.SetUpOnTrust, "the choices are used once")
}

func TestLogActivitiesFillEveryHour(t *testing.T) {
	since := time.Date(2027, 1, 1, 7, 30, 0, 0, time.UTC)
	got := rules.LogActivities([]contracts.LogHour{{Source: "web", Hour: since.Add(90 * time.Minute).Truncate(time.Hour), Lines: 4, Errors: 1}}, since, since.Add(3*time.Hour))
	require.Equal(t, []contracts.LogActivity{{Source: "web", Lines: 4, Errors: 1, Hourly: []int{0, 0, 4, 0}}}, got)
}
