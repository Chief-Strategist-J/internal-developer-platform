/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TENANT SETTINGS RULES

  - Names the first check-default field that is not usable.
*/
package rules

import "internal-developer-platform/src/features/centralized-observability/internal/contracts"

func InvalidCheckDefault(d contracts.CheckDefaultsInput) string {
	switch {
	case d.PeriodSeconds < 1:
		return "periodSeconds"
	case d.TimeoutSeconds < 1 || d.TimeoutSeconds > d.PeriodSeconds:
		return "timeoutSeconds"
	case d.FailureThreshold < 1:
		return "failureThreshold"
	case d.SuccessThreshold < 1:
		return "successThreshold"
	case d.TCPPort < 1 || d.TCPPort > 65535:
		return "tcpPort"
	}
	return ""
}
