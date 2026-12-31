/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MONITORING QUERIES (V.3 role 12)

 1. Role:
    - The closed set of metric names POST /api/v1/monitoring/query accepts, and the node_exporter expressions behind hosts and networks.
 2. Invariants:
    - A metric name is only ever a map key. An id enters a query only as a quoted exact label value.
    - Metric names are node_exporter and cAdvisor exports. The 5m rate window follows the application metrics query of this feature.
    - Zero inline comments below this header.
*/
package queries

import (
	"fmt"
	"strconv"
)

var MonitoringMetrics = map[string]string{
	"up":                               `up`,
	"host_cpu_utilization":             `100 * (1 - avg by (instance) (rate(node_cpu_seconds_total{mode="idle"}[5m])))`,
	"host_memory_utilization":          `100 * (1 - node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes)`,
	"host_filesystem_utilization":      `100 * (1 - node_filesystem_avail_bytes / node_filesystem_size_bytes)`,
	"host_network_receive_bytes":       `rate(node_network_receive_bytes_total[5m])`,
	"host_network_transmit_bytes":      `rate(node_network_transmit_bytes_total[5m])`,
	"container_cpu_usage":              `rate(container_cpu_usage_seconds_total[5m])`,
	"container_memory_bytes":           `container_memory_working_set_bytes`,
	"container_network_receive_bytes":  `rate(container_network_receive_bytes_total[5m])`,
	"container_network_transmit_bytes": `rate(container_network_transmit_bytes_total[5m])`,
}

const NetworkDevices = `count by (device, instance) (node_network_receive_bytes_total)`

type Expression struct {
	Name, Unit, PromQL string
}

func HostExpressions(instance string) []Expression {
	at := "instance=" + strconv.Quote(instance)
	return []Expression{
		{"cpu_utilization", "percent", fmt.Sprintf(`100 * (1 - avg(rate(node_cpu_seconds_total{mode="idle",%s}[5m])))`, at)},
		{"memory_utilization", "percent", fmt.Sprintf(`100 * (1 - node_memory_MemAvailable_bytes{%s} / node_memory_MemTotal_bytes{%s})`, at, at)},
		{"network_receive", "bytes/s", fmt.Sprintf(`sum(rate(node_network_receive_bytes_total{%s}[5m]))`, at)},
		{"network_transmit", "bytes/s", fmt.Sprintf(`sum(rate(node_network_transmit_bytes_total{%s}[5m]))`, at)},
	}
}

func NetworkExpressions(device string) []Expression {
	at := "device=" + strconv.Quote(device)
	sum := func(metric string) string { return fmt.Sprintf(`sum(rate(%s{%s}[5m]))`, metric, at) }
	return []Expression{
		{"receive", "bytes/s", sum("node_network_receive_bytes_total")},
		{"transmit", "bytes/s", sum("node_network_transmit_bytes_total")},
		{"receive_dropped", "packets/s", sum("node_network_receive_drop_total")},
		{"transmit_dropped", "packets/s", sum("node_network_transmit_drop_total")},
		{"receive_errors", "packets/s", sum("node_network_receive_errs_total")},
		{"transmit_errors", "packets/s", sum("node_network_transmit_errs_total")},
	}
}
