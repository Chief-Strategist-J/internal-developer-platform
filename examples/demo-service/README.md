# Demo Service (`examples/demo-service`)

Small service used to try the platform's build and deploy flow.

## Endpoints

- `GET /health` — liveness probe
- `GET /ready` — readiness probe
- `GET /api/v1/info` — service name, environment and version

## Run it on your machine

```bash
go run .
```

## Deploy it with the platform

From the repository root, start the local backend and choose `backend`:

```bash
bash scripts/run/dev.sh
```

Then, in another terminal:

```bash
IDP_API_URL=http://127.0.0.1:8090 idp deploy examples/demo-service --tenant <tenant-id> --env staging
```

`idp deploy` builds the image with Docker, loads it into the local cluster and asks the API to deploy it.
The port comes from `EXPOSE` in the `Dockerfile`. Run `idp help deploy` for the other options.

## Known limit: the deploy stops with `503`

The build succeeds, but the deploy request is refused because the platform checks every image first and
no image scanner is configured (`image_security.self_hosted_scanner_url` in `config/default.yaml`).
The server log says `endpoint not configured: fail-closed`.

Setting that address to the Trivy server in the dev cluster does not work: the platform expects a scanner
that answers `GET /v1/scans`, which Trivy's server does not offer.
