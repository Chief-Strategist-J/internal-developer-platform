/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing SCHEMA

  - Anti-corruption layer: the closed request type of every write.
*/
package contracts

func NewCreateRequest(kind string) any {
	switch kind {
	case ResourceKindGateway:
		return &CreateGatewayRequest{}
	case ResourceKindVirtualService:
		return &CreateVirtualServiceRequest{}
	case ResourceKindDestinationRule:
		return &CreateDestinationRuleRequest{}
	case ResourceKindServiceEntry:
		return &CreateServiceEntryRequest{}
	}
	return &CreateEgressGatewayRequest{}
}

func NewUpdateRequest(kind string) any {
	switch kind {
	case ResourceKindGateway:
		return &UpdateGatewayRequest{}
	case ResourceKindVirtualService:
		return &UpdateVirtualServiceRequest{}
	case ResourceKindDestinationRule:
		return &UpdateDestinationRuleRequest{}
	case ResourceKindServiceEntry:
		return &UpdateServiceEntryRequest{}
	}
	return &UpdateEgressGatewayRequest{}
}
