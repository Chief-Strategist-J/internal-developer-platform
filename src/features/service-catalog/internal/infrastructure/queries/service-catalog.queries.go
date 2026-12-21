package queries

const (
	FlowInsertServiceDescriptor = `
		INSERT INTO service_catalog.service_descriptors (id, tenant_id, name, owner, lifecycle, status, version, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);
	`
	FlowSelectServiceDescriptorsByTenant = `
		SELECT id, tenant_id, name, owner, lifecycle, status, version, created_at, updated_at
		FROM service_catalog.service_descriptors
		WHERE tenant_id = $1
		ORDER BY id ASC
		LIMIT 100;
	`
	FlowListServiceDescriptorsPage = `
		SELECT id, tenant_id, name, owner, lifecycle, status, version, created_at, updated_at
		FROM service_catalog.service_descriptors
		WHERE tenant_id = $1 AND ($2 = '' OR id > $2)
		ORDER BY id ASC
		LIMIT $3;
	`
	FlowSelectServiceDescriptorByID = `
		SELECT id, tenant_id, name, owner, lifecycle, status, version, created_at, updated_at
		FROM service_catalog.service_descriptors
		WHERE tenant_id = $1 AND id = $2;
	`
)
