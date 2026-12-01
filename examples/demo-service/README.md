# Demo Service (`examples/demo-service`)

Minimal target workload used to verify the Internal Developer Platform `deployment-orchestrator` golden path.

## Endpoints

- `GET /health` — liveness probe
- `GET /ready` — readiness probe
- `GET /api/v1/info` — service metadata & environment

## Local Run

```bash
go run .
```

## Container Build

```bash
docker build -t demo-orders-service:1.0.0 .
```

## Deploy via IDP Orchestrator

```bash
curl -sS -X POST http://localhost:8080/api/v1/deployments \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: demo-deploy-001" \
  -d '{
    "tenant_id": "default",
    "service_name": "demo-orders-service",
    "namespace": "staging",
    "environment": "staging",
    "image_repository": "ghcr.io/org/demo-orders-service",
    "image_digest": "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
    "port": 8080,
    "replicas": 2,
    "strategy": "rolling",
    "wait": true
  }'
```
