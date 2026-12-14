/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MESSAGING METRICS (D-06)

 1. Role:
    - Counts events moved to the dead-letter subject; the MessagingDeadLetters alert reads it.
 2. Invariants:
    - Zero inline comments below this header.
*/
package observability

import "github.com/prometheus/client_golang/prometheus"

var deadLetterTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
	Name: "idp_messaging_dead_letters_total",
	Help: "Events moved to the dead-letter subject, by durable consumer (D-06).",
}, []string{"consumer"})

func init() {
	prometheus.MustRegister(deadLetterTotal)
}

func RecordDeadLetter(consumer string) {
	deadLetterTotal.WithLabelValues(consumer).Inc()
}
