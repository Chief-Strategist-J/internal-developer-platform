/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SSP AWS AND GCP PROVIDER INVENTORY HANDLER (SSP-11)

 1. Role:
    - Exposes AWS & GCP cloud inventory list/detail/action HTTP handlers under self-service-provisioning.
 2. Invariants:
    - Paginates every list endpoint (400 if limit > max); returns 202 for async start/stop actions.
    - Functions <= 30 non-blank lines, <= 5 parameters, zero inline comments below header.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
)

func (h *SSPCloudHandler) HandleListAwsAccounts(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	connID := r.URL.Query().Get("connectionId")
	items, err := h.svc.ListAwsAccounts(r.Context(), tenantID, connID)
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.AwsAccount) string { return it.AccountID + ":" + it.ConnectionID }, middleware.BuildFilterHash(connID))
}

func (h *SSPCloudHandler) HandleListAwsRegions(w http.ResponseWriter, r *http.Request) {
	h.listRegions(w, r, "AWS")
}

func (h *SSPCloudHandler) HandleListAwsEc2(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, err := h.svc.ListAwsEc2(r.Context(), tenantID, q.Get("connectionId"), q.Get("region"), q.Get("status"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.AwsEc2Instance) string { return it.InstanceID }, middleware.BuildFilterHash(q.Get("connectionId"), q.Get("region"), q.Get("status")))
}

func (h *SSPCloudHandler) HandleGetAwsEc2(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	item, err := h.svc.GetAwsEc2(r.Context(), tenantID, r.PathValue("instanceId"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, item)
}

func (h *SSPCloudHandler) HandleAwsEc2Power(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantID, actorID, ok := sspPrincipal(w, r)
		if !ok {
			return
		}
		var req contracts.AwsInstanceActionRequest
		if status, code, dErr := middleware.DecodeStrictJSON(r, &req); dErr != nil {
			middleware.WriteProblem(w, r, status, code, dErr.Error())
			return
		}
		op, err := h.svc.StartOrStopInstance(r.Context(), contracts.InstanceActionInput{
			TenantID: tenantID, ActorID: actorID, Provider: "AWS", InstanceID: r.PathValue("instanceId"),
			ConnectionID: req.ConnectionID, Location: req.Region, Action: action,
		})
		sspAcceptedOperation(w, r, h.opPref, op, err)
	}
}

func (h *SSPCloudHandler) HandleListAwsEcsClusters(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, err := h.svc.ListAwsEcsClusters(r.Context(), tenantID, q.Get("connectionId"), q.Get("region"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.AwsEcsCluster) string { return it.ClusterARN }, middleware.BuildFilterHash(q.Get("connectionId"), q.Get("region")))
}

func (h *SSPCloudHandler) HandleListAwsEcsServices(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, err := h.svc.ListAwsEcsServices(r.Context(), tenantID, q.Get("connectionId"), r.PathValue("clusterId"), q.Get("region"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.AwsEcsService) string { return it.ServiceARN }, middleware.BuildFilterHash(q.Get("connectionId"), r.PathValue("clusterId"), q.Get("region")))
}

func (h *SSPCloudHandler) HandleListAwsEksClusters(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, err := h.svc.ListAwsEksClusters(r.Context(), tenantID, q.Get("connectionId"), q.Get("region"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.AwsEksCluster) string { return it.ClusterARN }, middleware.BuildFilterHash(q.Get("connectionId"), q.Get("region")))
}

func (h *SSPCloudHandler) HandleListAwsRds(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, err := h.svc.ListAwsRds(r.Context(), tenantID, q.Get("connectionId"), q.Get("region"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.AwsRdsInstance) string { return it.DBInstanceID }, middleware.BuildFilterHash(q.Get("connectionId"), q.Get("region")))
}

func (h *SSPCloudHandler) HandleListAwsS3(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, err := h.svc.ListAwsS3(r.Context(), tenantID, q.Get("connectionId"), q.Get("region"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.AwsS3Bucket) string { return it.BucketName }, middleware.BuildFilterHash(q.Get("connectionId"), q.Get("region")))
}

func (h *SSPCloudHandler) HandleListAwsEcr(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, err := h.svc.ListAwsEcr(r.Context(), tenantID, q.Get("connectionId"), q.Get("region"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.AwsEcrRepository) string { return it.RepositoryName }, middleware.BuildFilterHash(q.Get("connectionId"), q.Get("region")))
}

func (h *SSPCloudHandler) HandleListAwsVpcs(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, err := h.svc.ListAwsVpcs(r.Context(), tenantID, q.Get("connectionId"), q.Get("region"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.AwsVpc) string { return it.VpcID }, middleware.BuildFilterHash(q.Get("connectionId"), q.Get("region")))
}

func (h *SSPCloudHandler) HandleListAwsLoadBalancers(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, err := h.svc.ListAwsLoadBalancers(r.Context(), tenantID, q.Get("connectionId"), q.Get("region"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.AwsLoadBalancer) string { return it.LoadBalancerARN }, middleware.BuildFilterHash(q.Get("connectionId"), q.Get("region")))
}

func (h *SSPCloudHandler) HandleListGcpProjects(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	connID := r.URL.Query().Get("connectionId")
	items, err := h.svc.ListGcpProjects(r.Context(), tenantID, connID)
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.GcpProject) string { return it.ProjectID }, middleware.BuildFilterHash(connID))
}

func (h *SSPCloudHandler) HandleListGcpRegions(w http.ResponseWriter, r *http.Request) {
	h.listRegions(w, r, "GCP")
}

func (h *SSPCloudHandler) HandleListGcpCompute(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, err := h.svc.ListGcpCompute(r.Context(), tenantID, q.Get("connectionId"), q.Get("region"), q.Get("status"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.GcpComputeInstance) string { return it.InstanceID }, middleware.BuildFilterHash(q.Get("connectionId"), q.Get("region"), q.Get("status")))
}

func (h *SSPCloudHandler) HandleGetGcpCompute(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	item, err := h.svc.GetGcpCompute(r.Context(), tenantID, r.PathValue("instanceId"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, item)
}

func (h *SSPCloudHandler) HandleGcpComputePower(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantID, actorID, ok := sspPrincipal(w, r)
		if !ok {
			return
		}
		var req contracts.GcpInstanceActionRequest
		if status, code, dErr := middleware.DecodeStrictJSON(r, &req); dErr != nil {
			middleware.WriteProblem(w, r, status, code, dErr.Error())
			return
		}
		op, err := h.svc.StartOrStopInstance(r.Context(), contracts.InstanceActionInput{
			TenantID: tenantID, ActorID: actorID, Provider: "GCP", InstanceID: r.PathValue("instanceId"),
			ConnectionID: req.ConnectionID, Location: req.Zone, Action: action,
		})
		sspAcceptedOperation(w, r, h.opPref, op, err)
	}
}

func (h *SSPCloudHandler) HandleListGcpGke(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, err := h.svc.ListGcpGke(r.Context(), tenantID, q.Get("connectionId"), q.Get("region"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.GcpGkeCluster) string { return it.Name }, middleware.BuildFilterHash(q.Get("connectionId"), q.Get("region")))
}

func (h *SSPCloudHandler) HandleListGcpCloudRun(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, err := h.svc.ListGcpCloudRun(r.Context(), tenantID, q.Get("connectionId"), q.Get("region"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.GcpCloudRunService) string { return it.Name }, middleware.BuildFilterHash(q.Get("connectionId"), q.Get("region")))
}

func (h *SSPCloudHandler) HandleListGcpCloudSql(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, err := h.svc.ListGcpCloudSql(r.Context(), tenantID, q.Get("connectionId"), q.Get("region"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.GcpCloudSqlInstance) string { return it.Name }, middleware.BuildFilterHash(q.Get("connectionId"), q.Get("region")))
}

func (h *SSPCloudHandler) HandleListGcpStorage(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, err := h.svc.ListGcpStorage(r.Context(), tenantID, q.Get("connectionId"), q.Get("region"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.GcpStorageBucket) string { return it.Name }, middleware.BuildFilterHash(q.Get("connectionId"), q.Get("region")))
}

func (h *SSPCloudHandler) HandleListGcpArtifactRepos(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, err := h.svc.ListGcpArtifactRepos(r.Context(), tenantID, q.Get("connectionId"), q.Get("region"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.GcpArtifactRegistryRepository) string { return it.Name }, middleware.BuildFilterHash(q.Get("connectionId"), q.Get("region")))
}

func (h *SSPCloudHandler) HandleListGcpNetworks(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, err := h.svc.ListGcpNetworks(r.Context(), tenantID, q.Get("connectionId"), q.Get("region"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.GcpNetwork) string { return it.Name }, middleware.BuildFilterHash(q.Get("connectionId"), q.Get("region")))
}

func (h *SSPCloudHandler) HandleListGcpLoadBalancers(w http.ResponseWriter, r *http.Request) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, err := h.svc.ListGcpLoadBalancers(r.Context(), tenantID, q.Get("connectionId"), q.Get("region"))
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.GcpLoadBalancer) string { return it.Name }, middleware.BuildFilterHash(q.Get("connectionId"), q.Get("region")))
}

func (h *SSPCloudHandler) listRegions(w http.ResponseWriter, r *http.Request, provider string) {
	tenantID, _, ok := sspPrincipal(w, r)
	if !ok {
		return
	}
	connID := r.URL.Query().Get("connectionId")
	items, err := h.svc.ListRegions(r.Context(), tenantID, provider, connID)
	if err != nil {
		middleware.WriteError(w, r, err)
		return
	}
	sspPaged(w, r, items, func(it contracts.CloudRegion) string { return it.RegionCode }, middleware.BuildFilterHash(provider, connID))
}
