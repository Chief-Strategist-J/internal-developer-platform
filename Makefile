.PHONY: run all build test clean docker-build help k8s-render k8s-cluster k8s-load k8s-up k8s-status k8s-down k8s-destroy

all: build test

build: build-go build-ts

build-go:
	@echo "==> Compiling Go platform core..."
	go build -v ./...

build-ts:
	@echo "==> Compiling TypeScript modules..."
	cd typescript-modules && npm run build --if-present

run:
	idp start
	./scripts/run/dev.sh

test:
	@echo "==> Executing Go unit tests..."
	go test -v ./...

REGISTRY ?= ghcr.io/scaibu
TAG ?= latest
APP_BUILD_REVISION = $(shell git rev-parse HEAD)

docker-build:
	@echo "==> Building Docker images..."
	DOCKER_BUILDKIT=1 docker build -f deploy/docker/service/Dockerfile -t $(REGISTRY)/platform-api:$(TAG) --build-arg APP_BUILD_REVISION=$(APP_BUILD_REVISION) .
	DOCKER_BUILDKIT=1 docker build -f deploy/docker/service/Dockerfile.typescript -t $(REGISTRY)/developer-portal:$(TAG) --build-arg APP_BUILD_REVISION=$(APP_BUILD_REVISION) .

docker-build-all: docker-build

K8S_OVERLAY ?= deploy/k8s/overlays/local-polyglot
K8S_NAMESPACE ?= idp
KIND_CLUSTER ?= idp
IDP_IMAGES ?= ghcr.io/scaibu/platform-api:latest ghcr.io/scaibu/developer-portal:latest

k8s-render:
	@echo "==> Rendering $(K8S_OVERLAY)..."
	kubectl kustomize $(K8S_OVERLAY)

k8s-cluster:
	@echo "==> Creating kind cluster $(KIND_CLUSTER)..."
	kind get clusters | grep -qx $(KIND_CLUSTER) || kind create cluster --config deploy/k8s/local/kind-config.yaml

k8s-load:
	@echo "==> Loading service images into kind cluster $(KIND_CLUSTER)..."
	for image in $(IDP_IMAGES); do kind load docker-image $$image --name $(KIND_CLUSTER); done

k8s-up: k8s-cluster
	@echo "==> Deploying $(K8S_OVERLAY) to namespace $(K8S_NAMESPACE)..."
	[ ! -d $(K8S_OVERLAY)/secrets ] || scripts/run/dev.sh secrets $(K8S_OVERLAY)/secrets $(K8S_NAMESPACE)
	kubectl delete job platform-migrate -n $(K8S_NAMESPACE) --ignore-not-found
	kubectl apply -k $(K8S_OVERLAY)
	kubectl rollout status statefulset/db -n $(K8S_NAMESPACE) --timeout=180s
	kubectl wait --for=condition=complete job/platform-migrate -n $(K8S_NAMESPACE) --timeout=300s
	kubectl rollout status deployment --timeout=180s -n $(K8S_NAMESPACE)

k8s-status:
	kubectl get pods,svc,job -n $(K8S_NAMESPACE)

k8s-down:
	@echo "==> Removing $(K8S_OVERLAY)..."
	kubectl delete -k $(K8S_OVERLAY) --ignore-not-found

k8s-destroy:
	@echo "==> Deleting kind cluster $(KIND_CLUSTER)..."
	kind delete cluster --name $(KIND_CLUSTER)

clean:
	@echo "==> Cleaning build artifacts..."
	rm -rf dist/ typescript-modules/dist/ typescript-modules/node_modules/
