package contracts

import "encoding/json"

const (
	SourceHubble               = "hubble"
	RouteTelemetryNetworkFlows = "/api/v1/observability/network/flows"
	MsgFlowsUnreadable         = "the flow source could not be read"
	MsgFlowsDisabled           = "network flows are disabled by their kill switch"
)

type NetworkFlow struct {
	Key   string
	Value json.RawMessage
}
