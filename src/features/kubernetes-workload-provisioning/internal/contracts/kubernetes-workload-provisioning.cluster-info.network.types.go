/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER NODE NETWORK TYPES (V.3 role 04)

 1. Role:
    - Network interface counters of each node, as its kubelet reports them.
 2. Invariants:
    - Counters are totals since the interface came up, not rates. Zero inline comments below this header.
*/
package contracts

import "time"

type InterfaceCounters struct {
	Name     string `json:"name"`
	RxBytes  uint64 `json:"rxBytes"`
	TxBytes  uint64 `json:"txBytes"`
	RxErrors uint64 `json:"rxErrors"`
	TxErrors uint64 `json:"txErrors"`
}

type NodeNetwork struct {
	Node       string              `json:"node"`
	ObservedAt time.Time           `json:"observedAt"`
	Interfaces []InterfaceCounters `json:"interfaces"`
}

type ClusterNetwork struct {
	ClusterID string        `json:"clusterId"`
	Nodes     []NodeNetwork `json:"nodes"`
	Partial   bool          `json:"partial"`
}
