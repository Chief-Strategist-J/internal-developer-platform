/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CONNECTOR CALL METRICS (I-10, I-11)

 1. Role:
    - One counter of outbound connector calls by provider and outcome; no tenant label (M-151 cardinality).
*/
package observability

import "github.com/prometheus/client_golang/prometheus"

var iacConnectorCalls = prometheus.NewCounterVec(prometheus.CounterOpts{
	Name: "idp_iac_connector_calls_total",
	Help: "Outbound cloud and HTTP connector calls by provider and outcome.",
}, []string{"provider", "outcome"})

func init() {
	prometheus.MustRegister(iacConnectorCalls)
}

func RecordConnectorCall(provider, outcome string) {
	iacConnectorCalls.WithLabelValues(provider, outcome).Inc()
}
