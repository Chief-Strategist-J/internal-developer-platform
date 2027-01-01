/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING REST ROUTER (V.3 role 01)

 1. Role:
    - Mounts cluster and cloud resource offering HTTP endpoints under self-service-provisioning.
 2. Invariants:
    - Zero inline comments; enforces RBAC middleware when wired.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

const (
	spanHandlerCloudRead           = "self_service.handler.cloud_read"
	spanHandlerCloudAction         = "self_service.handler.cloud_action"
	spanHandlerCloudResourceList   = "self_service.handler.cloud_resource_list"
	spanHandlerCloudResourceGet    = "self_service.handler.cloud_resource_get"
	spanHandlerCloudResourceDelete = "self_service.handler.cloud_resource_delete"
)

type SelfServiceProvisioningRouter struct {
	handler      *SelfServiceProvisioningHandler
	cloudHandler *SSPCloudHandler
	choiceLists  *ChoiceListHandler
	voting       *VotingHandler
	rbacMiddle   *middleware.RBACMiddleware
	idempMiddle  *middleware.IdempotencyMiddleware
}

func NewSelfServiceProvisioningRouter(handler *SelfServiceProvisioningHandler, rbacM *middleware.RBACMiddleware, idempM *middleware.IdempotencyMiddleware) *SelfServiceProvisioningRouter {
	return &SelfServiceProvisioningRouter{
		handler:     handler,
		rbacMiddle:  rbacM,
		idempMiddle: idempM,
	}
}

func (r *SelfServiceProvisioningRouter) SetCloudHandler(ch *SSPCloudHandler) {
	r.cloudHandler = ch
}

func (r *SelfServiceProvisioningRouter) SetChoiceListHandler(ch *ChoiceListHandler) {
	r.choiceLists = ch
}

func (r *SelfServiceProvisioningRouter) SetVotingHandler(vh *VotingHandler) {
	r.voting = vh
}

func methodOnlyHandler(method string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method == method {
			next(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, method)
	}
}

func (r *SelfServiceProvisioningRouter) guard(action authz.Action, next http.HandlerFunc) http.HandlerFunc {
	if r.rbacMiddle == nil {
		return next
	}
	return r.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, action, next)
}

func (r *SelfServiceProvisioningRouter) wrapIdemp(pattern string, next http.HandlerFunc) http.HandlerFunc {
	if r.idempMiddle == nil {
		return next
	}
	return r.idempMiddle.WrapRequired(pattern, next)
}

func (r *SelfServiceProvisioningRouter) RegisterRoutes(mux *http.ServeMux) {
	r.registerClusterRootRoutes(mux)
	r.registerChoiceListRoutes(mux)
	r.registerVotingRoutes(mux)
	getPosture := r.guard(authz.ActionRead, middleware.BindPrincipalDBScope(middleware.IsPlatformPrincipal, r.handler.ValidatePosture))
	evalPosture := r.guard(authz.ActionWrite, r.wrapIdemp(constants.EndpointClustersPosture, middleware.BindPrincipalDBScope(middleware.IsPlatformPrincipal, r.handler.ValidatePosture)))
	mux.HandleFunc(constants.EndpointClustersPosture, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			getPosture(w, req)
		case http.MethodPost:
			evalPosture(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	})
	r.registerCloudResourcesRoot(mux)
	mux.HandleFunc(constants.EndpointCloudResourcesReconcile, r.guard(authz.ActionWrite, r.wrapIdemp(constants.EndpointCloudResourcesReconcile, methodOnlyHandler(http.MethodPost, r.handler.ReconcileLedger))))
	if r.cloudHandler != nil {
		r.registerCloudResourceRoutes(mux)
		r.registerAWSRoutes(mux)
		r.registerGCPRoutes(mux)
		r.registerClusterInfraRoutes(mux)
	}
}

func (r *SelfServiceProvisioningRouter) registerClusterRootRoutes(mux *http.ServeMux) {
	readCluster := r.guard(authz.ActionRead, middleware.BindPrincipalDBScope(middleware.IsPlatformPrincipal, r.handler.GetCluster))
	writeCluster := r.guard(authz.ActionWrite, r.wrapIdemp(constants.EndpointClusters, middleware.BindPrincipalDBScope(middleware.IsPlatformPrincipal, r.handler.ProvisionCluster)))
	mux.HandleFunc(constants.EndpointClusters, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			readCluster(w, req)
		case http.MethodPost:
			writeCluster(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	})
	readGCP := r.guard(authz.ActionRead, middleware.BindPrincipalDBScope(middleware.IsPlatformPrincipal, r.handler.GetGCPConnection))
	writeGCP := r.guard(authz.ActionWrite, middleware.BindPrincipalDBScope(middleware.IsPlatformPrincipal, r.handler.PutGCPConnection))
	mux.HandleFunc(constants.EndpointClustersGCPConnection, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			readGCP(w, req)
		case http.MethodPut:
			writeGCP(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPut)
		}
	})
}

func (r *SelfServiceProvisioningRouter) registerCloudResourcesRoot(mux *http.ServeMux) {
	createRes := r.guard(authz.ActionWrite, r.wrapIdemp(constants.EndpointCloudResources, r.handler.ProvisionResource))
	if r.cloudHandler == nil {
		mux.HandleFunc(constants.EndpointCloudResources, methodOnlyHandler(http.MethodPost, createRes))
		return
	}
	listRes := r.guard(authz.ActionRead, instrument.TracedHandler(spanHandlerCloudResourceList, r.cloudHandler.HandleListCloudResources))
	mux.HandleFunc(constants.EndpointCloudResources, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			listRes(w, req)
		case http.MethodPost:
			createRes(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	})
}

func (r *SelfServiceProvisioningRouter) sspGet(pattern string, mux *http.ServeMux, h http.HandlerFunc) {
	mux.HandleFunc(pattern, r.guard(authz.ActionRead, methodOnlyHandler(http.MethodGet, instrument.TracedHandler(spanHandlerCloudRead, h))))
}

func (r *SelfServiceProvisioningRouter) sspPost(pattern string, mux *http.ServeMux, h http.HandlerFunc) {
	mux.HandleFunc(pattern, r.guard(authz.ActionWrite, r.wrapIdemp(pattern, methodOnlyHandler(http.MethodPost, instrument.TracedHandler(spanHandlerCloudAction, h)))))
}

func (r *SelfServiceProvisioningRouter) registerCloudResourceRoutes(mux *http.ServeMux) {
	getOne := r.guard(authz.ActionRead, instrument.TracedHandler(spanHandlerCloudResourceGet, r.cloudHandler.HandleGetCloudResource))
	delOne := r.guard(authz.ActionWrite, r.wrapIdemp(constants.EndpointCloudResourceByID, instrument.TracedHandler(spanHandlerCloudResourceDelete, r.cloudHandler.HandleDeleteCloudResource)))
	mux.HandleFunc(constants.EndpointCloudResourceByID, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			getOne(w, req)
		case http.MethodDelete:
			delOne(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodDelete)
		}
	})
	r.sspGet(constants.EndpointCloudResourceRelationships, mux, r.cloudHandler.HandleListRelationships)
	r.sspGet(constants.EndpointCloudResourceHistory, mux, r.cloudHandler.HandleListHistory)
	r.sspGet(constants.EndpointCloudResourceTags, mux, r.cloudHandler.HandleGetTags)
	r.sspGet(constants.EndpointCloudResourceMetrics, mux, r.cloudHandler.HandleGetMetrics)
	r.sspGet(constants.EndpointCloudResourceTerraform, mux, r.cloudHandler.HandleGetTerraform)
	r.sspPost(constants.EndpointCloudResourceRefresh, mux, r.cloudHandler.HandleRefreshResource)
	r.sspGet(constants.EndpointCloudOperationByID, mux, r.cloudHandler.HandleGetOperation)
}

func (r *SelfServiceProvisioningRouter) registerAWSRoutes(mux *http.ServeMux) {
	r.sspGet(constants.EndpointCloudAWSAccounts, mux, r.cloudHandler.HandleListAwsAccounts)
	r.sspGet(constants.EndpointCloudAWSRegions, mux, middleware.BindPrincipalDBScope(middleware.IsPlatformPrincipal, r.cloudHandler.HandleListAwsRegions))
	r.sspGet(constants.EndpointCloudAWSEC2Instances, mux, r.cloudHandler.HandleListAwsEc2)
	r.sspGet(constants.EndpointCloudAWSEC2InstanceByID, mux, r.cloudHandler.HandleGetAwsEc2)
	r.sspPost(constants.EndpointCloudAWSEC2InstanceStart, mux, r.cloudHandler.HandleAwsEc2Power("INSTANCE_START"))
	r.sspPost(constants.EndpointCloudAWSEC2InstanceStop, mux, r.cloudHandler.HandleAwsEc2Power("INSTANCE_STOP"))
	r.sspGet(constants.EndpointCloudAWSECSClusters, mux, r.cloudHandler.HandleListAwsEcsClusters)
	r.sspGet(constants.EndpointCloudAWSECSClusterServices, mux, r.cloudHandler.HandleListAwsEcsServices)
	r.sspGet(constants.EndpointCloudAWSEKSClusters, mux, r.cloudHandler.HandleListAwsEksClusters)
	r.sspGet(constants.EndpointCloudAWSRDSInstances, mux, r.cloudHandler.HandleListAwsRds)
	r.sspGet(constants.EndpointCloudAWSS3Buckets, mux, r.cloudHandler.HandleListAwsS3)
	r.sspGet(constants.EndpointCloudAWSECRRepositories, mux, r.cloudHandler.HandleListAwsEcr)
	r.sspGet(constants.EndpointCloudAWSVPCs, mux, r.cloudHandler.HandleListAwsVpcs)
	r.sspGet(constants.EndpointCloudAWSLoadBalancers, mux, r.cloudHandler.HandleListAwsLoadBalancers)
}

func (r *SelfServiceProvisioningRouter) registerGCPRoutes(mux *http.ServeMux) {
	r.sspGet(constants.EndpointCloudGCPProjects, mux, r.cloudHandler.HandleListGcpProjects)
	r.sspGet(constants.EndpointCloudGCPRegions, mux, middleware.BindPrincipalDBScope(middleware.IsPlatformPrincipal, r.cloudHandler.HandleListGcpRegions))
	r.sspGet(constants.EndpointCloudGCPComputeInstances, mux, r.cloudHandler.HandleListGcpCompute)
	r.sspGet(constants.EndpointCloudGCPComputeInstanceByID, mux, r.cloudHandler.HandleGetGcpCompute)
	r.sspPost(constants.EndpointCloudGCPComputeInstanceStart, mux, r.cloudHandler.HandleGcpComputePower("INSTANCE_START"))
	r.sspPost(constants.EndpointCloudGCPComputeInstanceStop, mux, r.cloudHandler.HandleGcpComputePower("INSTANCE_STOP"))
	r.sspGet(constants.EndpointCloudGCPGKEClusters, mux, r.cloudHandler.HandleListGcpGke)
	r.sspGet(constants.EndpointCloudGCPCloudRunServices, mux, r.cloudHandler.HandleListGcpCloudRun)
	r.sspGet(constants.EndpointCloudGCPCloudSQLInstances, mux, r.cloudHandler.HandleListGcpCloudSql)
	r.sspGet(constants.EndpointCloudGCPStorageBuckets, mux, r.cloudHandler.HandleListGcpStorage)
	r.sspGet(constants.EndpointCloudGCPArtifactRepos, mux, r.cloudHandler.HandleListGcpArtifactRepos)
	r.sspGet(constants.EndpointCloudGCPNetworks, mux, r.cloudHandler.HandleListGcpNetworks)
	r.sspGet(constants.EndpointCloudGCPLoadBalancers, mux, r.cloudHandler.HandleListGcpLoadBalancers)
}

func (r *SelfServiceProvisioningRouter) registerClusterInfraRoutes(mux *http.ServeMux) {
	r.sspPost(constants.EndpointClusterRegisterFromInfra, mux, r.cloudHandler.HandleRegisterClusterFromInfra)
	r.sspGet(constants.EndpointClusterInfrastructure, mux, r.cloudHandler.HandleGetClusterInfra)
	r.sspPost(constants.EndpointClusterReconnect, mux, r.cloudHandler.HandleReconnectCluster)
	r.sspGet(constants.EndpointClusterConnectionStatus, mux, r.cloudHandler.HandleGetClusterConnStatus)
}

func (r *SelfServiceProvisioningRouter) registerChoiceListRoutes(mux *http.ServeMux) {
	if r.choiceLists == nil {
		return
	}
	list := r.guard(authz.ActionRead, middleware.BindPrincipalDBScope(middleware.IsPlatformPrincipal, r.choiceLists.List))
	put := r.guard(authz.ActionWrite, r.wrapIdemp(constants.EndpointChoiceListByKey, middleware.BindPrincipalDBScope(middleware.IsPlatformPrincipal, r.choiceLists.Put)))
	mux.HandleFunc(constants.EndpointChoiceLists, methodOnlyHandler(http.MethodGet, list))
	mux.HandleFunc(constants.EndpointChoiceListByKey, methodOnlyHandler(http.MethodPut, put))
}

func (r *SelfServiceProvisioningRouter) votingRoute(action authz.Action, next http.HandlerFunc) http.HandlerFunc {
	return r.guard(action, middleware.BindPrincipalDBScope(middleware.IsPlatformPrincipal, next))
}

func (r *SelfServiceProvisioningRouter) registerVotingRoutes(mux *http.ServeMux) {
	if r.voting == nil {
		return
	}
	list := r.votingRoute(authz.ActionRead, r.voting.List)
	create := r.guard(authz.ActionWrite, r.wrapIdemp(constants.EndpointVotingRounds, middleware.BindPrincipalDBScope(middleware.IsPlatformPrincipal, r.voting.Create)))
	mux.HandleFunc(constants.EndpointVotingRounds, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			list(w, req)
		case http.MethodPost:
			create(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	})
	r.registerVoteRoute(mux)
}

func (r *SelfServiceProvisioningRouter) registerVoteRoute(mux *http.ServeMux) {
	cast := r.guard(authz.ActionRead, r.wrapIdemp(constants.EndpointVotingItemVotes, middleware.BindPrincipalDBScope(middleware.IsPlatformPrincipal, r.voting.Cast)))
	takeBack := r.votingRoute(authz.ActionRead, r.voting.TakeBack)
	mux.HandleFunc(constants.EndpointVotingItemVotes, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodPost:
			cast(w, req)
		case http.MethodDelete:
			takeBack(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodPost, http.MethodDelete)
		}
	})
}
