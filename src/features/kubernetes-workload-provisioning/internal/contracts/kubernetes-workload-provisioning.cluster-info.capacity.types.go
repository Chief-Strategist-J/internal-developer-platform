/*
ALGORITHM & ARCHITECTURE BLUEPRINT: NODE CAPACITY LIMIT TYPES (V.3 role 09)

 1. Role:
    - Person-entered per-node CPU limits; there is no default, an absent row means no limit.
 2. Invariants:
    - Zero inline comments below this header.
*/
package contracts

const (
	SpanCapacityLimitList       = "kubernetes-workload-provisioning.capacity-limit.list"
	SpanCapacityLimitSave       = "kubernetes-workload-provisioning.capacity-limit.save"
	AuditActionSetCapacityLimit = "SET_CAPACITY_LIMIT"
	ETagNoLimit                 = `"0"`
)

type CapacityLimit struct {
	NodeName  string `json:"nodeName"`
	CPUMillis int64  `json:"cpuMillis"`
	Version   int64  `json:"version"`
}

type CapacityLimitList struct {
	Items []CapacityLimit `json:"items"`
}

type SetCapacityLimitRequest struct {
	CPUMillis *int64 `json:"cpuMillis"`
}
