/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh PROMQL QUERIES

  - Istio standard metrics; label values are validated DNS labels before they reach a matcher.
*/
package queries

const (
	FlowProbeSeries = `count(istio_requests_total)`
	FlowRateByPeer  = `sum by (source_workload_namespace, source_workload, destination_service_namespace, destination_service_name, response_code) (rate(istio_requests_total{%s}[%ds]))`

	MatchReporterDestination = `reporter="destination"`
	MatchReporterSource      = `reporter="source"`
	MatchDestinationNS       = `destination_service_namespace="%s"`
	MatchDestinationService  = `destination_service_name="%s"`
	MatchSourceNS            = `source_workload_namespace="%s"`
	MatchSourceWorkloads     = `source_workload=~"%s"`
)
