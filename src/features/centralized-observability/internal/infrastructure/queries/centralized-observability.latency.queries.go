/*
ALGORITHM & ARCHITECTURE BLUEPRINT: LATENCY CHART QUERIES (V.3 role 12, BR-LAT-01)

 1. Role:
    - The mesh latency quantile of one service or of all services.
 2. Invariants:
    - The service name is quoted into the matcher. Zero inline comments below this header.
*/
package queries

import "fmt"

func LatencyQuantile(quantile, serviceName string, seconds int) string {
	return fmt.Sprintf(quantileAll, quantile, MeshFilter{Service: serviceName}.Matchers(), seconds)
}
