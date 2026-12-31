package tests

import (
	"testing"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
)

func TestConnectionRules(t *testing.T) {
	token, empty, spaced := "abc", "", "a b"
	base, err := rules.NormalizeConnection("prometheus", contracts.SaveConnectionRequest{BaseURL: " https://prom.example.com/base/ ", Token: &token})
	require.NoError(t, err)
	require.Equal(t, "https://prom.example.com/base", base)

	for _, bad := range []string{"", "prom:9090", "file:///etc/passwd", "http://u:p@host", "http://host?x=1", "http://host#f"} {
		_, err = rules.NormalizeConnection("prometheus", contracts.SaveConnectionRequest{BaseURL: bad})
		require.ErrorIs(t, err, contracts.ErrInvalid, bad)
	}
	_, err = rules.NormalizeConnection("unknown", contracts.SaveConnectionRequest{BaseURL: "http://host"})
	require.ErrorIs(t, err, contracts.ErrInvalid)
	_, err = rules.NormalizeConnection("loki", contracts.SaveConnectionRequest{BaseURL: "http://host", Token: &spaced})
	require.ErrorIs(t, err, contracts.ErrInvalid)

	saved := contracts.ConnectionRecord{BaseURL: "http://a:9090", SecretRef: "ref"}
	require.NoError(t, rules.CheckKeptToken(saved, "http://a:9090", nil))
	require.NoError(t, rules.CheckKeptToken(saved, "http://a:9090/prefix", nil))
	require.ErrorIs(t, rules.CheckKeptToken(saved, "http://b:9090", nil), contracts.ErrInvalid)
	require.ErrorIs(t, rules.CheckKeptToken(saved, "https://a:9090", nil), contracts.ErrInvalid)
	require.NoError(t, rules.CheckKeptToken(saved, "http://b:9090", &token))
	require.NoError(t, rules.CheckKeptToken(saved, "http://b:9090", &empty))

	require.NoError(t, rules.CheckIfMatch(false, 0, ""))
	require.NoError(t, rules.CheckIfMatch(true, 2, `"2"`))
	require.Error(t, rules.CheckIfMatch(true, 2, ""))
	require.Error(t, rules.CheckIfMatch(true, 2, `"1"`))
	require.Error(t, rules.CheckIfMatch(false, 0, `"1"`))

	ranges, err := rules.PrivateRanges([]string{" 10.0.0.0/8 ", ""})
	require.NoError(t, err)
	require.Equal(t, []string{"10.0.0.0/8"}, ranges)
	for _, bad := range []string{"nonsense", "169.254.0.0/16", "169.254.169.254/32", "0.0.0.0/0", "::/0", "fe80::/64"} {
		_, err = rules.PrivateRanges([]string{bad})
		require.Error(t, err, bad)
	}
}
