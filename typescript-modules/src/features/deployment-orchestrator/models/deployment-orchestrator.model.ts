export interface DeployRunRequestModel {
  tenant_id: string;
  service_name: string;
  namespace?: string;
  environment: string;
  image_repository: string;
  image_digest: string;
  port?: number;
  replicas?: number;
  strategy?: string;
  wait?: boolean;
}

export interface DeploymentStageResultModel {
  stage: string;
  status: string;
  message?: string;
  duration_ms: number;
}

export interface DeploymentRunModel {
  id: string;
  tenant_id: string;
  service_name: string;
  namespace: string;
  environment: string;
  image_repository: string;
  image_digest: string;
  port: number;
  replicas: number;
  strategy: string;
  status: string;
  endpoint_url?: string;
  failure_reason?: string;
  stages: DeploymentStageResultModel[];
  created_at: string;
  updated_at: string;
}
