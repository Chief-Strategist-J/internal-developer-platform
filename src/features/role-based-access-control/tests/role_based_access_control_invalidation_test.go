package tests

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"internal-developer-platform/src/features/role-based-access-control/internal/service"
)

func TestInvalidationFromAnotherCopyClosesLiveStreams(t *testing.T) {
	read, write, err := os.Pipe()
	require.NoError(t, err)
	defer func() { require.NoError(t, write.Close()) }()

	svc := &service.RBACService{}
	svc.TrackStreamingSession("session-1", "user-1", "token-1", read, time.Now().Add(time.Minute))
	svc.HandleInvalidation("user-1")

	require.ErrorIs(t, read.Close(), os.ErrClosed)
}
