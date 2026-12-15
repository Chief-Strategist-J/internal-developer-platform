package bridges

import (
	"context"
	"slices"
	"testing"
	"time"

	secretsmanagement "internal-developer-platform/src/features/secrets-management"
)

type grantRecorder struct {
	secretsmanagement.Secrets
	granted []string
}

func (g *grantRecorder) BindSubject(_ context.Context, cmd secretsmanagement.AccessCommand) error {
	g.granted = append(g.granted, cmd.Path)
	return nil
}

func (g *grantRecorder) ReadSecret(context.Context, secretsmanagement.AccessCommand) (secretsmanagement.SecretValue, error) {
	return secretsmanagement.NewSecretValue([]byte("value")), nil
}

func (g *grantRecorder) ListSecrets(context.Context, secretsmanagement.ListQuery) ([]secretsmanagement.Secret, error) {
	return []secretsmanagement.Secret{{PublicID: "sec_other", Path: "db/password"}}, nil
}

func TestSourceControlSecretsBridge_GrantsOnlyItsOwnNamespace(t *testing.T) {
	recorder := &grantRecorder{}
	bridge := NewSourceControlSecretsBridge(recorder, time.Second)
	for _, ref := range []string{"source-control/github", "sec_other"} {
		if _, err := bridge.Resolve(context.Background(), "tenant-a", ref); err != nil {
			t.Fatalf("resolve %s: %v", ref, err)
		}
	}
	if !slices.Equal(recorder.granted, []string{"source-control/github"}) {
		t.Fatalf("only source-control/ secrets may be granted, got %v", recorder.granted)
	}
}
