/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES FEATURE INDEX (V.3 role 13, X-05)

 1. Public Surface:
    - Exports only ServiceTemplatesModule, BuildModule, ModuleDeps, PolicyConfig,
      and ServiceTemplatesBridgeProvider.
    - Keeps internal domain, service, ports, and adapters encapsulated behind internal/.
 2. Invariants:
    - Zero comments below the package declaration.
*/
package servicetemplates

import "context"

type ServiceLineageSummary struct {
	ID                string
	ServiceName       string
	TemplateID        string
	TemplateVersion   string
	TemplateCommitSHA string
	OffPath           bool
}

type ServiceTemplatesBridgeProvider interface {
	GetServiceLineage(ctx context.Context, tenantID string, serviceName string) (ServiceLineageSummary, error)
}
