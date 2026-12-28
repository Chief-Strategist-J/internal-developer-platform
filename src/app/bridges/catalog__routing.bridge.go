/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CATALOG TO ROUTING BRIDGE (X-03)

  - The routing module serves the gateway attachment port; a missing module stays fail-closed.
*/
package bridges

import (
	"internal-developer-platform/src/features/routing"
	servicecatalog "internal-developer-platform/src/features/service-catalog"
)

func NewCatalogGatewayBridge(provider *routing.RoutingModule) servicecatalog.GatewayAttachmentBridge {
	if provider == nil {
		return nil
	}
	return provider
}
