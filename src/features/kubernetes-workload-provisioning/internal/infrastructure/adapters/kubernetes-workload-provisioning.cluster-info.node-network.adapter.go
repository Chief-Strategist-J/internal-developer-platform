/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER NODE NETWORK ADAPTER (V.3 role 11)

 1. Role:
    - Reads each node's kubelet stats summary through the API server proxy; works on local and cloud clusters alike.
 2. Invariants:
    - A node that does not answer marks the result partial; if none answers the call fails. Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"encoding/json"
	"time"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (a *ClusterInfoAdapter) nodeNetwork(ctx context.Context, node string) (contracts.NodeNetwork, error) {
	cs, err := a.clientset()
	if err != nil {
		return contracts.NodeNetwork{}, err
	}
	var raw []byte
	err = a.call(ctx, true, func(c context.Context) (e error) {
		raw, e = cs.CoreV1().RESTClient().Get().AbsPath("/api/v1/nodes", node, "proxy/stats/summary").DoRaw(c)
		return e
	})
	if err != nil {
		return contracts.NodeNetwork{}, err
	}
	var summary struct {
		Node struct {
			Network struct {
				Time       time.Time                     `json:"time"`
				Interfaces []contracts.InterfaceCounters `json:"interfaces"`
			} `json:"network"`
		} `json:"node"`
	}
	if err := json.Unmarshal(raw, &summary); err != nil {
		return contracts.NodeNetwork{}, sharedErrors.NewDownstreamUnavailableError("kubelet summary is not readable")
	}
	return contracts.NodeNetwork{Node: node, ObservedAt: summary.Node.Network.Time.UTC(), Interfaces: summary.Node.Network.Interfaces}, nil
}

func (a *ClusterInfoAdapter) NodeNetworks(ctx context.Context) (contracts.ClusterNetwork, error) {
	nodes, err := a.Nodes(ctx)
	if err != nil {
		return contracts.ClusterNetwork{}, err
	}
	out := contracts.ClusterNetwork{Nodes: []contracts.NodeNetwork{}, Partial: nodes.Truncated || nodes.Partial}
	var failure error
	for _, node := range nodes.Items {
		found, err := a.nodeNetwork(ctx, node.Name)
		if err != nil {
			failure, out.Partial = err, true
			continue
		}
		out.Nodes = append(out.Nodes, found)
	}
	if len(out.Nodes) == 0 && failure != nil {
		return contracts.ClusterNetwork{}, failure
	}
	return out, nil
}
