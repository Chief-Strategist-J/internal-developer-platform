package tests

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
)

func TestPagerDutyAddressAndNightPages(t *testing.T) {
	in := contracts.SaveOncallSettings{Provider: contracts.OncallPagerDuty, QuietStart: "22:00", QuietEnd: "07:00", TimeZone: "UTC", PagerDutyPolicyID: "P1"}
	for address, field := range map[string]string{
		"":                               "",
		"https://api.eu.pagerduty.com":   "",
		"http://api.eu.pagerduty.com":    "pagerDutyApiUrl",
		"https://pagerduty.com.evil.dev": "pagerDutyApiUrl",
		"https://a@api.pagerduty.com":    "pagerDutyApiUrl",
		"https://api.pagerduty.com/v2":   "pagerDutyApiUrl",
	} {
		in.PagerDutyAPIURL = address
		require.Equal(t, field, contracts.InvalidOncallField(in), address)
	}
	at := func(hour int) time.Time { return time.Date(2027, 1, 2, hour, 0, 0, 0, time.UTC) }
	require.True(t, contracts.NightPage(at(23), time.UTC, "22:00", "07:00"))
	require.False(t, contracts.NightPage(at(7), time.UTC, "22:00", "07:00"))
	require.True(t, contracts.NightPage(at(2), time.UTC, "01:00", "03:00"))
}
