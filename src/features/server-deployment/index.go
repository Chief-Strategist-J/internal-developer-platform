/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER DEPLOYMENT PUBLIC SURFACE (V.3 role 13, X-05)

 1. Role:
    - Exports the module, its config and the capabilities the composition root supplies.
*/
package serverdeployment

import (
	"internal-developer-platform/src/features/server-deployment/internal/contracts"
	"internal-developer-platform/src/features/server-deployment/internal/infrastructure/ports"
)

type (
	Config = contracts.Config
	Keys   = ports.Keys
	Source = ports.Source
	Runs   = ports.Runs
	DNS    = ports.DNS

	BuildRun  = contracts.BuildRun
	DNSRecord = contracts.DNSRecord
	DNSEntry  = contracts.DNSEntry
)

type Server = contracts.Server
