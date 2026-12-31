/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER WATCH TYPES (V.3 role 04)

 1. Role:
    - One change of a watched pod or event, sent as a server-sent event when a list is called with watch=true.
 2. Invariants:
    - Object is the same view the list returns. Zero inline comments below this header.
*/
package contracts

const (
	QueryWatch          = "watch"
	QueryWatchOn        = "true"
	WatchResourcePods   = "pods"
	WatchResourceEvents = "events"
)

type WatchEvent struct {
	Type  string     `json:"type"`
	Pod   *PodInfo   `json:"pod,omitempty"`
	Event *EventInfo `json:"event,omitempty"`
}
