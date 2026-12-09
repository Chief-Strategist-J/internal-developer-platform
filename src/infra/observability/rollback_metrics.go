package observability

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

var (
	rollbackOutcomeTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "idp_automated_rollback_total",
		Help: "Automated rollbacks by mode and outcome (rolled_back, paged, failed, false_positive); false-rollback rate is false_positive over total.",
	}, []string{"mode", "outcome"})
	rollbackDetectToStableSeconds = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "idp_automated_rollback_detect_to_stable_seconds",
		Help:    "Seconds from rollback detection to the Rollout healthy on the stable revision (RB-14).",
		Buckets: prometheus.ExponentialBuckets(15, 2, 10),
	})
	rollbackGitSyncSeconds = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "idp_automated_rollback_git_sync_seconds",
		Help:    "Seconds from abort until Git and the cluster converge on the revert (RB-04).",
		Buckets: prometheus.ExponentialBuckets(15, 2, 10),
	})
)

func init() {
	prometheus.MustRegister(rollbackOutcomeTotal, rollbackDetectToStableSeconds, rollbackGitSyncSeconds)
}

func RecordRollbackOutcome(mode, outcome string) {
	rollbackOutcomeTotal.WithLabelValues(mode, outcome).Inc()
}

func ObserveRollbackDetectToStable(d time.Duration) {
	rollbackDetectToStableSeconds.Observe(d.Seconds())
}

func ObserveRollbackGitSync(d time.Duration) {
	rollbackGitSyncSeconds.Observe(d.Seconds())
}
