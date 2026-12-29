package tests

import (
	"net"
	"os/exec"
	"testing"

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
