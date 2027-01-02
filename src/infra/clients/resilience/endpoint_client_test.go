package resilience

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestTenantEndpointRules(t *testing.T) {
	ctx := context.Background()
	for raw, ok := range map[string]bool{
		"https://8.8.8.8":              true,
		"http://8.8.8.8":               false,
		"https://127.0.0.1":            false,
		"https://10.0.0.5":             false,
		"https://169.254.169.254":      false,
		"https://[::ffff:10.0.0.5]":    false,
		"https://user@8.8.8.8":         false,
		"ftp://8.8.8.8":                false,
		"http://10.1.2.3:3100":         false,
		"https://no-such-host.invalid": false,
	} {
		require.Equal(t, ok, CheckEndpoint(ctx, raw, nil) == nil, raw)
	}
	require.NoError(t, CheckEndpoint(ctx, "http://10.1.2.3:3100", []string{"10.0.0.0/8"}))

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := &http.Server{Handler: http.NotFoundHandler(), ReadHeaderTimeout: time.Second}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	target := "http://" + listener.Addr().String()
	_, err = NewEndpointHTTPClient(time.Second, nil).Get(target)
	require.ErrorIs(t, err, ErrBlockedAddress)
	res, err := NewEndpointHTTPClient(time.Second, []string{"127.0.0.0/8"}).Get(target)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
}
