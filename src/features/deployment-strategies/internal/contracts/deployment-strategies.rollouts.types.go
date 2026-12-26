package contracts

import "time"

type CreateAppRolloutRequest struct {
	PlanID            string `json:"planId"`
	Environment       string `json:"environment"`
	ClusterID         string `json:"clusterId"`
	Namespace         string `json:"namespace"`
	WorkloadID        string `json:"workloadId,omitempty"`
	TargetImage       string `json:"targetImage,omitempty"`
	DeployRunID       string `json:"deployRunId,omitempty"`
	MigrationMetadata string `json:"migrationMetadata,omitempty"`
}

type WeightedDestination struct {
	Subset string `json:"subset"`
	Weight int    `json:"weight"`
}

type SetRolloutTrafficRequest struct {
	Destinations []WeightedDestination `json:"destinations"`
}

type RolloutReasonRequest struct {
	Reason string `json:"reason"`
}

type RolloutView struct {
	ID               string    `json:"id"`
	AppID            string    `json:"appId"`
	PlanID           string    `json:"planId"`
	Environment      string    `json:"environment"`
	ClusterID        string    `json:"clusterId"`
	Namespace        string    `json:"namespace"`
	WorkloadID       string    `json:"workloadId"`
	TargetImage      string    `json:"targetImage"`
	Status           string    `json:"status"`
	CurrentStepIndex int       `json:"currentStepIndex"`
	CurrentWeightPct int       `json:"currentWeightPct"`
	ErrorMessage     string    `json:"errorMessage,omitempty"`
	Version          int64     `json:"version"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

type RolloutStatusView struct {
	ID               string                `json:"id"`
	Status           string                `json:"status"`
	CurrentStepIndex int                   `json:"currentStepIndex"`
	CurrentWeightPct int                   `json:"currentWeightPct"`
	Destinations     []WeightedDestination `json:"destinations,omitempty"`
}

type RolloutMetric struct {
	ID             string    `json:"-"`
	MetricName     string    `json:"metricName"`
	MeasuredValue  float64   `json:"measuredValue"`
	ThresholdValue float64   `json:"thresholdValue"`
	Verdict        string    `json:"verdict"`
	CreatedAt      time.Time `json:"createdAt"`
}

type RolloutEvent struct {
	ID         string    `json:"id"`
	Type       string    `json:"type"`
	FromStatus string    `json:"fromStatus,omitempty"`
	ToStatus   string    `json:"toStatus"`
	WeightPct  int       `json:"weightPct"`
	Detail     string    `json:"detail,omitempty"`
	ActorID    string    `json:"actorId"`
	OccurredAt time.Time `json:"occurredAt"`
}
