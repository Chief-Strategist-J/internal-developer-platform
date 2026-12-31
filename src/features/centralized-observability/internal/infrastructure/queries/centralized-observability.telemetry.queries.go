/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY TELEMETRY QUERIES (V.3 role 12)

 1. Role:
    - The fixed expressions behind the network latency, probe, DNS and error views.
 2. Invariants:
    - Metric names are blackbox_exporter and node_exporter exports. No caller text enters them.
    - Zero inline comments below this header.
*/
package queries

const (
	NetworkLatency = `probe_duration_seconds`
	NetworkProbes  = `probe_success`
	NetworkDNS     = `probe_dns_lookup_time_seconds`
	NetworkErrors  = `{__name__=~"node_network_(receive|transmit)_(errs|drop)_total"}`
)
