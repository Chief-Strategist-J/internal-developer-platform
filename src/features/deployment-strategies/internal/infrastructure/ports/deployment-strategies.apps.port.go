/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APPLICATION DIRECTORY PORT

  - Answers whether an application belongs to the tenant; wired by a composition root bridge.
*/
package ports

import "context"

type AppDirectoryPort interface {
	AppExists(ctx context.Context, tenantID, appID string) (bool, error)
}
