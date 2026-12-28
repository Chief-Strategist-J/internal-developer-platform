package errors

import "strings"

// internalTextMarkers are fragments of driver, network and file errors that must not reach a client (API-002.04).
var internalTextMarkers = []string{
	"pq: ", "sql: ", "sqlstate", "violates ", "relation \"", "column \"",
	"dial tcp", "dial udp", "connection refused", "no such host", "i/o timeout", "x509: ", "tls: ",
	"rpc error:", "open /", "stat /", "goroutine ", "into go ", "strconv.",
}

func revealsInternals(detail string) bool {
	lower := strings.ToLower(detail)
	for _, marker := range internalTextMarkers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}
