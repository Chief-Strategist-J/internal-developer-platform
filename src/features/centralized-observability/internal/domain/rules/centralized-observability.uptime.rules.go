/*
ALGORITHM & ARCHITECTURE BLUEPRINT: UPTIME RULES (V.3 role 09, BR-UPT-02..04)

 1. Role:
    - Colours each day and folds daily rows into per service bars.
 2. Invariants:
    - DOWN before SLOW before UP; no checks is NO_DATA. Zero inline comments below this header.
*/
package rules

import (
	"slices"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

type UptimeWindow struct {
	From        time.Time
	Days        int
	DownSeconds int
	SlowPercent *int
}

func DayStatus(row contracts.UptimeRow, w UptimeWindow) string {
	switch {
	case row.TotalChecks == 0:
		return contracts.DayNoData
	case row.DowntimeSeconds >= w.DownSeconds:
		return contracts.DayDown
	case w.SlowPercent != nil && row.SlowChecks*100 >= *w.SlowPercent*row.TotalChecks:
		return contracts.DaySlow
	}
	return contracts.DayUp
}

func uptimeService(name string, rows map[string]contracts.UptimeRow, w UptimeWindow, down map[string]bool) contracts.UptimeService {
	out := contracts.UptimeService{Name: name, Days: make([]contracts.UptimeDay, 0, w.Days)}
	total, failed := 0, 0
	for i := range w.Days {
		date := w.From.AddDate(0, 0, i).Format(time.DateOnly)
		row := rows[date]
		status := DayStatus(row, w)
		if status != contracts.DayNoData {
			out.ObservedDays, total, failed = out.ObservedDays+1, total+row.TotalChecks, failed+row.FailedChecks
		}
		down[date] = down[date] || status == contracts.DayDown
		out.Days = append(out.Days, contracts.UptimeDay{Date: date, Status: status, TotalChecks: row.TotalChecks,
			FailedChecks: row.FailedChecks, DowntimeSeconds: row.DowntimeSeconds, P95Ms: row.P95Ms})
	}
	if total > 0 {
		percent := 100 * float64(total-failed) / float64(total)
		out.UptimePercent = &percent
	}
	return out
}

func Uptime(rows []contracts.UptimeRow, w UptimeWindow) (services []contracts.UptimeService, downDays int) {
	byService, names, down := map[string]map[string]contracts.UptimeRow{}, []string{}, map[string]bool{}
	for _, row := range rows {
		if byService[row.Service] == nil {
			byService[row.Service], names = map[string]contracts.UptimeRow{}, append(names, row.Service)
		}
		byService[row.Service][row.Day.UTC().Format(time.DateOnly)] = row
	}
	slices.Sort(names)
	services = []contracts.UptimeService{}
	for _, name := range names {
		services = append(services, uptimeService(name, byService[name], w, down))
	}
	for _, isDown := range down {
		if isDown {
			downDays++
		}
	}
	return services, downDays
}
