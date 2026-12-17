/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDP CLI CLUSTER-MANAGEMENT COMMAND SPEC

 1. Role:
    - Declarative table mapping every `idp <resource> <action>` command to one operation of
    kubernetes-workload-provisioning/v1/openapi.yaml (plus GET/POST /clusters of self-service-provisioning/v1).
    - Positional arguments are the path placeholders in order; flags come from query params and body schema fields.
 2. Invariants:
    - Paths come from src/shared/constants; headers, query names and body keys mirror the contract exactly.
    - Zero inline comments below this header; the table holds data only.
*/
package main

import "internal-developer-platform/src/shared/constants"

type fieldKind int

const (
	kindString fieldKind = iota
	kindInt
	kindBool
	kindMap
	kindList
	kindBodyOnly
)

type ifMatchMode int

const (
	ifMatchNone ifMatchMode = iota
	ifMatchOptional
	ifMatchRequired
)

type bodyField struct {
	Key      string
	Kind     fieldKind
	Required bool
	Min      int
	Max      int
	Enum     []string
	Parent   string
	Flag     string
}

type queryParam struct {
	Name string
	Bool bool
	Int  bool
	Min  int
	Max  int
	Enum []string
}

type clusterCommand struct {
	Resource    string
	Action      string
	Method      string
	Path        string
	Query       []queryParam
	Body        []bodyField
	HasBody     bool
	Idempotent  bool
	IfMatch     ifMatchMode
	DryRun      bool
	Conditional bool
}

const (
	resCluster       = "cluster"
	resNode          = "node"
	resNamespace     = "namespace"
	resWorkload      = "workload"
	resPod           = "pod"
	resService       = "service"
	resIngress       = "ingress"
	resNetworkPolicy = "network-policy"
	resEndpoints     = "endpoints"
	resStorageClass  = "storage-class"
	resPV            = "pv"
	resPVC           = "pvc"
	resConfigMap     = "config-map"
	resSecret        = "secret"
	resLocalCluster  = "local-cluster"
	resProvision     = "provision"
	resCloudResource = "cloud-resource"

	actList       = "list"
	actGet        = "get"
	actCreate     = "create"
	actUpdate     = "update"
	actDelete     = "delete"
	actRegister   = "register"
	actUnregister = "unregister"
	actConnect    = "connect"
	actHealth     = "health"
	actVersion    = "version"
	actCapability = "capabilities"
	actEvents     = "events"
	actRefresh    = "refresh"
	actPods       = "pods"
	actMetrics    = "metrics"
	actCordon     = "cordon"
	actUncordon   = "uncordon"
	actDrain      = "drain"
	actQuotas     = "quotas"
	actLimits     = "limits"
	actScale      = "scale"
	actRestart    = "restart"
	actHistory    = "history"
	actStatus     = "status"
	actRollback   = "rollback"
	actContainers = "containers"
	actLogs       = "logs"
	actExec       = "exec"

	actOverview         = "overview"
	actNodes            = "nodes"
	actNamespaces       = "namespaces"
	actCreateNamespace  = "create-namespace"
	actServices         = "services"
	actIngresses        = "ingresses"
	actNetworkPolicies  = "network-policies"
	actClaims           = "claims"
	actCreateNamespace  = "create-namespace"
	actCreateClaim      = "create-claim"
	actCreateClaim      = "create-claim"
	actPersistentVolume = "persistent-volumes"
	actStorageClasses   = "storage-classes"
	actWorkloads        = "workloads"
	actAutoscalers      = "autoscalers"
	actFootprint        = "footprint"
	actTimeline         = "timeline"
	actRecordTimeline   = "record-timeline"
	actPosture          = "posture"
	actProvision        = "provision"
	actReconcile        = "reconcile"

	queryNamespace    = "namespace"
	queryLimit        = "limit"
	queryCursor       = "cursor"
	queryKind         = "kind"
	queryType         = "type"
	queryNode         = "node"
	queryPhase        = "phase"
	queryService      = "service"
	queryContainer    = "container"
	queryTailLines    = "tailLines"
	querySinceSeconds = "sinceSeconds"
	queryTimestamps   = "timestamps"
	queryPrevious     = "previous"
	queryRunID        = "runId"

	listLimitMin = 1
	listLimitMax = 200
	scaleMax     = 1000

	queryClusterID = "clusterId"

	provisionReplicasMax = 100
)

var (
	qNamespace = []queryParam{{Name: queryNamespace}}
	qLimitPage = []queryParam{{Name: queryLimit, Int: true, Min: listLimitMin, Max: listLimitMax}, {Name: queryCursor}}
	qClusters  = []queryParam{{Name: queryLimit, Int: true, Min: listLimitMin, Max: listLimitMax}, {Name: queryCursor}, {Name: queryClusterID}}

	workloadKinds = []string{"Deployment", "StatefulSet", "DaemonSet", "Job", "CronJob"}
	serviceTypes  = []string{"ClusterIP", "NodePort", "LoadBalancer"}
	strategies    = []string{"CANARY", "ROLLING_UPDATE", "BLUE_GREEN"}
	releaseChans  = []string{"RAPID", "REGULAR", "STABLE"}
	encStates     = []string{"ENCRYPTED", "DECRYPTED"}
	binAuthModes  = []string{"PROJECT_SINGLETON_POLICY_ENFORCE", "DISABLED"}
	qLogs         = []queryParam{
		{Name: queryContainer}, {Name: queryTailLines}, {Name: querySinceSeconds},
		{Name: queryTimestamps, Bool: true}, {Name: queryPrevious, Bool: true},
	}

	fLabels      = bodyField{Key: "labels", Kind: kindMap}
	fAnnotations = bodyField{Key: "annotations", Kind: kindMap}
	fCPUMem      = []bodyField{
		{Key: "cpuRequest"}, {Key: "cpuLimit"}, {Key: "memoryRequest"}, {Key: "memoryLimit"},
	}

	bodyClusterUpdate = []bodyField{{Key: "displayName"}, {Key: "description"}, {Key: "environment"}, fLabels, fAnnotations}
	bodyNamespaceNew  = []bodyField{{Key: "name", Required: true}, {Key: "quotaPreset"}, fLabels, fAnnotations}
	bodyNamespaceUp   = []bodyField{fLabels, fAnnotations}
	bodyWorkloadNew   = append([]bodyField{
		{Key: "kind", Enum: workloadKinds}, {Key: "namespace", Required: true}, {Key: "name", Required: true}, {Key: "image", Required: true},
		{Key: "replicas", Kind: kindInt}, {Key: "port", Kind: kindInt}, {Key: "containerName"},
		{Key: "command", Kind: kindList}, {Key: "args", Kind: kindList}, {Key: "env", Kind: kindBodyOnly},
		{Key: "schedule"}, fLabels, fAnnotations,
	}, fCPUMem...)
	bodyWorkloadUp = append([]bodyField{
		{Key: "image"}, {Key: "replicas", Kind: kindInt}, {Key: "paused", Kind: kindBool}, {Key: "suspend", Kind: kindBool},
		fLabels, fAnnotations,
	}, fCPUMem...)
	bodyScale      = []bodyField{{Key: "replicas", Kind: kindInt, Required: true, Max: scaleMax}}
	bodyServiceNew = []bodyField{
		{Key: "namespace", Required: true}, {Key: "name", Required: true}, {Key: "type", Enum: serviceTypes},
		{Key: "selector", Kind: kindMap}, {Key: "ports", Kind: kindBodyOnly, Required: true}, fLabels,
	}
	bodyServiceUp = []bodyField{{Key: "type", Enum: serviceTypes}, {Key: "selector", Kind: kindMap}, {Key: "ports", Kind: kindBodyOnly}, fLabels}
	bodyPVCNew    = []bodyField{
		{Key: "namespace", Required: true}, {Key: "name", Required: true}, {Key: "size", Required: true},
		{Key: "storageClass", Required: true}, {Key: "accessMode", Required: true},
	}
	bodyWorkloadProvision = []bodyField{
		{Key: "id", Required: true}, {Key: "publicId"}, {Key: "tenantId", Required: true}, {Key: "source"}, {Key: "externalId"},
		{Key: "correlationId"}, {Key: "serviceId", Required: true}, {Key: "namespace", Required: true},
		{Key: "workloadName", Required: true}, {Key: "image", Required: true}, {Key: "imagePullPolicy"},
		{Key: "cpuRequest", Required: true}, {Key: "cpuLimit", Required: true},
		{Key: "memoryRequest", Required: true}, {Key: "memoryLimit", Required: true},
		{Key: "replicas", Kind: kindInt, Required: true, Min: 1, Max: provisionReplicasMax},
		{Key: "strategy", Enum: strategies}, {Key: "idempotencyKey", Required: true},
	}
	bodyDrain = []bodyField{
		{Key: "gracePeriodSeconds", Kind: kindInt}, {Key: "ignoreDaemonSets", Kind: kindBool},
		{Key: "deleteEmptyDirData", Kind: kindBool}, {Key: "force", Kind: kindBool}, {Key: "dryRun", Kind: kindBool},
	}
	bodyRollback   = []bodyField{{Key: "revision", Kind: kindInt}}
	bodyPodExec    = []bodyField{{Key: "container"}, {Key: "command", Kind: kindList}, {Key: "tty", Kind: kindBool}}
	bodyGKECluster = []bodyField{
		{Key: "clusterId", Required: true}, {Key: "projectId", Required: true}, {Key: "location", Required: true},
		{Key: "releaseChannel", Required: true, Enum: releaseChans}, {Key: "workloadPool", Required: true},
		{Key: "enablePrivateNodes", Kind: kindBool, Required: true, Parent: "privateCluster", Flag: "private-nodes"},
		{Key: "enablePrivateEndpoint", Kind: kindBool, Required: true, Parent: "privateCluster", Flag: "private-endpoint"},
		{Key: "masterIpv4CidrBlock", Required: true, Parent: "privateCluster", Flag: "master-ipv4-cidr-block"},
		{Key: "enabled", Kind: kindBool, Required: true, Parent: "shieldedNodes", Flag: "shielded-nodes"},
		{Key: "secureBoot", Kind: kindBool, Required: true, Parent: "shieldedNodes", Flag: "secure-boot"},
		{Key: "integrityMonitoring", Kind: kindBool, Required: true, Parent: "shieldedNodes", Flag: "integrity-monitoring"},
		{Key: "state", Required: true, Enum: encStates, Parent: "databaseEncryption", Flag: "database-encryption-state"},
		{Key: "keyName", Required: true, Parent: "databaseEncryption", Flag: "database-encryption-key-name"},
		{Key: "evaluationMode", Required: true, Enum: binAuthModes, Parent: "binaryAuthorization", Flag: "binary-authorization-mode"},
		{Key: "backupAgentEnabled", Kind: kindBool, Required: true}, {Key: "cloudServiceMeshMode", Required: true},
		{Key: "dataAccessLogsActive", Kind: kindBool, Required: true},
	}
	bodyConfigMapNew = []bodyField{{Key: "namespace", Required: true}, {Key: "name", Required: true}, {Key: "data", Kind: kindMap}, fLabels}
	bodyConfigMapUp  = []bodyField{{Key: "data", Kind: kindMap}, fLabels}
	bodySecretNew    = []bodyField{
		{Key: "namespace", Required: true}, {Key: "name", Required: true}, {Key: "type"},
		{Key: "data", Kind: kindMap}, {Key: "stringData", Kind: kindMap}, fLabels, {Key: "upsert", Kind: kindBool},
	}
)

const (
	methodGet    = "GET"
	methodPost   = "POST"
	methodPatch  = "PATCH"
	methodDelete = "DELETE"
)

func plainRead(res, act, path string, q []queryParam) clusterCommand {
	return clusterCommand{Resource: res, Action: act, Method: methodGet, Path: path, Query: q}
}

func readCmd(res, act, path string, q []queryParam) clusterCommand {
	c := plainRead(res, act, path, q)
	c.Conditional = true
	return c
}

func pagedCmd(res, act, path string, q []queryParam) clusterCommand {
	return readCmd(res, act, path, append(append([]queryParam{}, q...), qLimitPage...))
}

func writeCmd(res, act, path string, body []bodyField) clusterCommand {
	return clusterCommand{Resource: res, Action: act, Method: methodPost, Path: path, Body: body, HasBody: body != nil, Idempotent: true}
}

func createCmd(res, path string, body []bodyField) clusterCommand {
	return createAs(res, actCreate, path, body)
}

func createAs(res, act, path string, body []bodyField) clusterCommand {
	c := writeCmd(res, act, path, body)
	c.DryRun = true
	return c
}

func patchCmd(res, path string, body []bodyField, im ifMatchMode) clusterCommand {
	c := writeCmd(res, actUpdate, path, body)
	c.Method, c.IfMatch = methodPatch, im
	return c
}

func deleteCmd(res, act, path string, im ifMatchMode) clusterCommand {
	return clusterCommand{Resource: res, Action: act, Method: methodDelete, Path: path, IfMatch: im}
}

var clusterCommands = []clusterCommand{
	plainRead(resCluster, actList, constants.EndpointClusters, qClusters),
	{Resource: resCluster, Action: actRegister, Method: methodPost, Path: constants.EndpointClusters, Body: bodyGKECluster, HasBody: true, Idempotent: true},
	plainRead(resCluster, actGet, constants.EndpointClusterByID, nil),
	patchCmd(resCluster, constants.EndpointClusterByID, bodyClusterUpdate, ifMatchRequired),
	deleteCmd(resCluster, actUnregister, constants.EndpointClusterByID, ifMatchOptional),
	writeCmd(resCluster, actConnect, constants.EndpointClusterByIDConnect, nil),
	readCmd(resCluster, actHealth, constants.EndpointClusterByIDHealth, nil),
	readCmd(resCluster, actVersion, constants.EndpointClusterByIDVersion, nil),
	readCmd(resCluster, actCapability, constants.EndpointClusterByIDCapabilities, nil),
	pagedCmd(resCluster, actEvents, constants.EndpointClusterByIDEvents, []queryParam{{Name: queryNamespace}, {Name: queryType}}),
	writeCmd(resCluster, actRefresh, constants.EndpointClusterByIDRefresh, nil),

	pagedCmd(resNode, actList, constants.EndpointClusterByIDNodes, nil),
	readCmd(resNode, actGet, constants.EndpointClusterNodeByName, nil),
	pagedCmd(resNode, actPods, constants.EndpointClusterNodePods, nil),
	readCmd(resNode, actMetrics, constants.EndpointClusterNodeMetrics, nil),
	pagedCmd(resNode, actEvents, constants.EndpointClusterNodeEvents, nil),
	writeCmd(resNode, actCordon, constants.EndpointClusterNodeCordon, nil),
	writeCmd(resNode, actUncordon, constants.EndpointClusterNodeUncordon, nil),
	writeCmd(resNode, actDrain, constants.EndpointClusterNodeDrain, bodyDrain),

	pagedCmd(resNamespace, actList, constants.EndpointClusterByIDNamespaces, nil),
	createCmd(resNamespace, constants.EndpointClusterByIDNamespaces, bodyNamespaceNew),
	readCmd(resNamespace, actGet, constants.EndpointClusterNamespaceByName, nil),
	patchCmd(resNamespace, constants.EndpointClusterNamespaceByName, bodyNamespaceUp, ifMatchOptional),
	deleteCmd(resNamespace, actDelete, constants.EndpointClusterNamespaceByName, ifMatchNone),
	pagedCmd(resNamespace, actQuotas, constants.EndpointClusterNamespaceQuotas, nil),
	pagedCmd(resNamespace, actLimits, constants.EndpointClusterNamespaceLimits, nil),
	pagedCmd(resNamespace, actEvents, constants.EndpointClusterNamespaceEvents, nil),

	pagedCmd(resWorkload, actList, constants.EndpointClusterWorkloadsList, []queryParam{{Name: queryNamespace}, {Name: queryKind, Enum: workloadKinds}}),
	createCmd(resWorkload, constants.EndpointClusterWorkloadsList, bodyWorkloadNew),
	readCmd(resWorkload, actGet, constants.EndpointClusterWorkloadByKey, nil),
	patchCmd(resWorkload, constants.EndpointClusterWorkloadByKey, bodyWorkloadUp, ifMatchNone),
	deleteCmd(resWorkload, actDelete, constants.EndpointClusterWorkloadByKey, ifMatchNone),
	writeCmd(resWorkload, actScale, constants.EndpointClusterWorkloadScale, bodyScale),
	writeCmd(resWorkload, actRestart, constants.EndpointClusterWorkloadRestart, nil),
	pagedCmd(resWorkload, actHistory, constants.EndpointClusterWorkloadHistory, nil),
	readCmd(resWorkload, actStatus, constants.EndpointClusterWorkloadStatus, nil),
	writeCmd(resWorkload, actRollback, constants.EndpointClusterWorkloadRollback, bodyRollback),

	pagedCmd(resPod, actList, constants.EndpointClusterPodsList, []queryParam{{Name: queryNamespace}, {Name: queryNode}, {Name: queryPhase}}),
	readCmd(resPod, actGet, constants.EndpointClusterPodByName, nil),
	pagedCmd(resPod, actContainers, constants.EndpointClusterPodContainers, nil),
	readCmd(resPod, actLogs, constants.EndpointClusterPodLogs, qLogs),
	pagedCmd(resPod, actEvents, constants.EndpointClusterPodEvents, nil),
	readCmd(resPod, actMetrics, constants.EndpointClusterPodMetrics, nil),
	writeCmd(resPod, actDelete, constants.EndpointClusterPodDelete, nil),
	writeCmd(resPod, actExec, constants.EndpointClusterPodExec, bodyPodExec),

	pagedCmd(resService, actList, constants.EndpointClusterServicesList, qNamespace),
	createCmd(resService, constants.EndpointClusterServicesList, bodyServiceNew),
	readCmd(resService, actGet, constants.EndpointClusterServiceByName, nil),
	patchCmd(resService, constants.EndpointClusterServiceByName, bodyServiceUp, ifMatchNone),
	deleteCmd(resService, actDelete, constants.EndpointClusterServiceByName, ifMatchNone),

	pagedCmd(resIngress, actList, constants.EndpointClusterIngressesList, qNamespace),
	readCmd(resIngress, actGet, constants.EndpointClusterIngressByName, nil),
	readCmd(resNetworkPolicy, actList, constants.EndpointClusterNetworkPoliciesList, qNamespace),
	pagedCmd(resEndpoints, actList, constants.EndpointClusterEndpointsList, []queryParam{{Name: queryNamespace}, {Name: queryService}}),

	pagedCmd(resStorageClass, actList, constants.EndpointClusterStorageClassesList, nil),
	pagedCmd(resPV, actList, constants.EndpointClusterPVsList, qNamespace),
	pagedCmd(resPVC, actList, constants.EndpointClusterPVCsList, qNamespace),
	createCmd(resPVC, constants.EndpointClusterPVCsList, bodyPVCNew),
	readCmd(resPVC, actGet, constants.EndpointClusterPVCByName, nil),
	deleteCmd(resPVC, actDelete, constants.EndpointClusterPVCByName, ifMatchNone),

	pagedCmd(resConfigMap, actList, constants.EndpointClusterConfigMapsList, qNamespace),
	createCmd(resConfigMap, constants.EndpointClusterConfigMapsList, bodyConfigMapNew),
	readCmd(resConfigMap, actGet, constants.EndpointClusterConfigMapByName, nil),
	patchCmd(resConfigMap, constants.EndpointClusterConfigMapByName, bodyConfigMapUp, ifMatchNone),
	deleteCmd(resConfigMap, actDelete, constants.EndpointClusterConfigMapByName, ifMatchNone),

	pagedCmd(resSecret, actList, constants.EndpointClusterSecretsList, qNamespace),
	createCmd(resSecret, constants.EndpointClusterSecretsList, bodySecretNew),
	readCmd(resSecret, actGet, constants.EndpointClusterSecretByName, nil),

	{Resource: resCluster, Action: actPosture, Method: methodPost, Path: constants.EndpointClustersPosture, HasBody: true, Idempotent: true},

	readCmd(resLocalCluster, actOverview, constants.EndpointClusterOverview, nil),
	pagedCmd(resLocalCluster, actNodes, constants.EndpointClusterNodes, nil),
	pagedCmd(resLocalCluster, actNamespaces, constants.EndpointClusterNamespaces, nil),
	createAs(resLocalCluster, actCreateNamespace, constants.EndpointClusterNamespaces, bodyNamespaceNew),
	pagedCmd(resLocalCluster, actServices, constants.EndpointClusterServices, qNamespace),
	pagedCmd(resLocalCluster, actIngresses, constants.EndpointClusterIngresses, qNamespace),
	readCmd(resLocalCluster, actNetworkPolicies, constants.EndpointClusterNetworkPolicies, qNamespace),
	pagedCmd(resLocalCluster, actClaims, constants.EndpointClusterClaims, qNamespace),
	createAs(resLocalCluster, actCreateClaim, constants.EndpointClusterClaims, bodyPVCNew),
	pagedCmd(resLocalCluster, actPersistentVolume, constants.EndpointClusterVolumes, qNamespace),
	pagedCmd(resLocalCluster, actStorageClasses, constants.EndpointClusterStorageClasses, nil),
	pagedCmd(resLocalCluster, actWorkloads, constants.EndpointClusterWorkloads, []queryParam{{Name: queryNamespace}, {Name: queryKind, Enum: workloadKinds}}),
	pagedCmd(resLocalCluster, actPods, constants.EndpointClusterPods, qNamespace),
	pagedCmd(resLocalCluster, actAutoscalers, constants.EndpointClusterAutoscalers, qNamespace),
	pagedCmd(resLocalCluster, actEvents, constants.EndpointClusterEvents, qNamespace),
	readCmd(resLocalCluster, actFootprint, constants.EndpointClusterFootprint, []queryParam{{Name: queryRunID}, {Name: queryService}, {Name: queryNamespace}}),

	plainRead(resProvision, actList, constants.EndpointWorkloads, nil),
	{Resource: resProvision, Action: actCreate, Method: methodPost, Path: constants.EndpointWorkloads, Body: bodyWorkloadProvision, HasBody: true},
	plainRead(resProvision, actGet, constants.EndpointWorkloadProvisionByID, nil),
	plainRead(resProvision, actTimeline, constants.EndpointTimelinePrefix, qLimitPage),
	{Resource: resProvision, Action: actRecordTimeline, Method: methodPost, Path: constants.EndpointTimelinePrefix, HasBody: true, Idempotent: true},

	{Resource: resCloudResource, Action: actProvision, Method: methodPost, Path: constants.EndpointCloudResources, HasBody: true, Idempotent: true},
	plainRead(resCloudResource, actGet, constants.EndpointCloudResourceByID, nil),
	deleteCmd(resCloudResource, actDelete, constants.EndpointCloudResourceByID, ifMatchNone),
	{Resource: resCloudResource, Action: actReconcile, Method: methodPost, Path: constants.EndpointCloudResourcesReconcile, HasBody: true, Idempotent: true},
}
