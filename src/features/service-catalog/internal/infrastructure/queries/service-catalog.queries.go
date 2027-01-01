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

const (
	FlowListServiceDescriptorsByOwner = `
		SELECT id, name
		FROM service_catalog.service_descriptors
		WHERE tenant_id = $1 AND lower(owner) = ANY($2)
		ORDER BY id ASC;
	`
	FlowReassignServiceDescriptorOwner = `
		UPDATE service_catalog.service_descriptors
		SET owner = $3, version = version + 1, updated_at = NOW()
		WHERE tenant_id = $1 AND id = $2 AND (lower(owner) = ANY($4) OR owner = $3);
	`
)
