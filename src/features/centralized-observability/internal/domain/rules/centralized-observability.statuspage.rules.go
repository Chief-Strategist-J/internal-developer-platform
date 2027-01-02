/*
ALGORITHM & ARCHITECTURE BLUEPRINT: STATUS PAGE RULES (V.3 role 09, BR-STS-01)

 1. Role:
    - Validates a status page and reduces internal data to its public view.
 2. Invariants:
    - Only aliases, states and day colours leave. Zero inline comments below this header.
*/
package rules

import (
	"strings"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func CheckStatusPage(spec contracts.StatusPageSpec, maxComponents int) error {
	invalid := sharedErrors.NewValidationError(contracts.MsgPageInvalid)
	if strings.TrimSpace(spec.Name) == "" || len(spec.Components) == 0 || len(spec.Components) > maxComponents {
		return invalid
	}
	aliases := map[string]bool{}
	for _, c := range spec.Components {
		alias := strings.TrimSpace(c.Alias)
		if strings.TrimSpace(c.ServiceName) == "" || alias == "" || aliases[alias] {
			return invalid
		}
		aliases[alias] = true
	}
	return nil
}

func PublicView(page contracts.StatusPage, status contracts.ServiceStatusReport, uptime contracts.UptimeReport) contracts.StatusView {
	states, bars := map[string]string{}, map[string]contracts.UptimeService{}
	for _, s := range status.Services {
		states[s.Name] = s.State
	}
	for _, s := range uptime.Services {
		bars[s.Name] = s
	}
	out := contracts.StatusView{AsOf: status.AsOf, Name: page.Name, Components: []contracts.PublicComponent{}}
	for _, c := range page.Components {
		item := contracts.PublicComponent{Alias: c.Alias, State: contracts.ServiceUnknown, UptimePercent: bars[c.ServiceName].UptimePercent, Days: []contracts.PublicDay{}}
		if state, ok := states[c.ServiceName]; ok {
			item.State = state
		}
		for _, d := range bars[c.ServiceName].Days {
			item.Days = append(item.Days, contracts.PublicDay{Date: d.Date, Status: d.Status})
		}
		out.Components = append(out.Components, item)
	}
	return out
}
