package observability

import "github.com/prometheus/client_golang/prometheus"

var secretsOrphanedLeases = prometheus.NewCounter(prometheus.CounterOpts{
	Name: "idp_secrets_leases_orphaned_total",
	Help: "Leases whose database account could not be removed and needs an operator (I-152).",
})

func init() { prometheus.MustRegister(secretsOrphanedLeases) }

func RecordOrphanedLease() { secretsOrphanedLeases.Inc() }
