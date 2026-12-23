package tests

import (
	"internal-developer-platform/src/infra/clients/cluster"
)

func createTestClusterSpec(id string) cluster.GKEClusterSpec {
	return cluster.GKEClusterSpec{
		ClusterID:      id,
		ProjectID:      "gov-cloud-prod",
		Location:       "us-central1",
		ReleaseChannel: cluster.ReleaseChannelRegular,
		WorkloadPool:   "gov-cloud-prod" + cluster.WorkloadPoolSuffix,
		PrivateCluster: cluster.PrivateClusterConfig{
			EnablePrivateNodes:    true,
			EnablePrivateEndpoint: true,
			MasterIPv4CIDRBlock:   "172.16.0.0/28",
		},
		ShieldedNodes: cluster.ShieldedNodesConfig{
			Enabled:             true,
			SecureBoot:          true,
			IntegrityMonitoring: true,
		},
		DatabaseEncryption: cluster.DatabaseEncryptionConfig{
			State:   cluster.DatabaseEncryptionStateEncrypted,
			KeyName: "projects/gov-cloud-prod/locations/us-central1/keyRings/ring/cryptoKeys/key",
		},
		BinaryAuthorization: cluster.BinaryAuthorizationConfig{
			EvaluationMode: cluster.BinaryAuthModeEnforce,
		},
		BackupAgentEnabled:   true,
		CloudServiceMeshMode: cluster.MeshModeManaged,
		DataAccessLogsActive: true,
	}
}
