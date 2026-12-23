package app

import (
	"testing"

	"internal-developer-platform/src/infra/config"

	"github.com/stretchr/testify/require"
)

func TestShippedObservabilitySettingsStartTheFeature(t *testing.T) {
	t.Setenv("LOKI_URL", "http://127.0.0.1:3100")
	t.Setenv("TEMPO_URL", "http://127.0.0.1:3200")
	cfg, err := config.LoadConfig("../../config/default.yaml")
	require.NoError(t, err)
	conf := observabilityConfig(cfg.CentralizedObservability)
	require.True(t, conf.Enabled)
	require.NoError(t, conf.Validate())
}
