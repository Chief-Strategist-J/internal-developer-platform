/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES SETTINGS ADAPTER

  - Reads and writes run inside the tenant row-level security scope.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	stderrors "errors"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/features/service-templates/internal/infrastructure/ports"
	"internal-developer-platform/src/features/service-templates/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

var _ ports.PolicyStorePort = (*PostgresTemplateRepositoryAdapter)(nil)

func (a *PostgresTemplateRepositoryAdapter) PolicySettings(ctx context.Context, tenantID string) (contracts.PolicySettingsView, error) {
	return instrument.ClientSpanResult(ctx, "db.service_templates.get_policy", func(c context.Context) (contracts.PolicySettingsView, error) {
		var view contracts.PolicySettingsView
		err := a.withTenantTx(c, tenantID, func(tx *sql.Tx) error {
			var raw []byte
			err := tx.QueryRowContext(c, queries.PolicySettingsGet, tenantID).Scan(&raw, &view.Version)
			if stderrors.Is(err, sql.ErrNoRows) {
				return nil
			}
			if err != nil {
				return mapPGError("select policy settings", err)
			}
			view.Configured, view.Settings = true, &contracts.PolicySettings{}
			return mapPGError("decode policy settings", json.Unmarshal(raw, view.Settings))
		})
		return view, err
	}, attribute.String("tenant.id", tenantID))
}

func (a *PostgresTemplateRepositoryAdapter) SavePolicySettings(ctx context.Context, tenantID string, in contracts.PolicySettings, version int64) (int64, error) {
	return instrument.ClientSpanResult(ctx, "db.service_templates.save_policy", func(c context.Context) (int64, error) {
		raw, err := json.Marshal(in)
		if err != nil {
			return 0, instrument.NewError("PortErrorInternal", "marshal policy settings failed", err)
		}
		var next int64
		err = a.withTenantTx(c, tenantID, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(c, queries.PolicySettingsEnsureTenant, tenantID); err != nil {
				return mapPGError("ensure tenant ref", err)
			}
			err := tx.QueryRowContext(c, queries.PolicySettingsPut, tenantID, string(raw), version).Scan(&next)
			if stderrors.Is(err, sql.ErrNoRows) {
				return instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorConflict, Message: contracts.MsgPolicyStale, Cause: err})
			}
			return mapPGError("save policy settings", err)
		})
		return next, err
	}, attribute.String("tenant.id", tenantID))
}
