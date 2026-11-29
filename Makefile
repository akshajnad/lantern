SHELL := /bin/bash
.DEFAULT_GOAL := help
BIN := bin
GO_PKGS := ./...

# Local secrets (OPENAI_API_KEY, GEMINI_API_KEY, GCP_PROJECT); gitignored.
-include .env
export GEMINI_API_KEY OPENAI_API_KEY GCP_PROJECT

.PHONY: help up down down-vm status forward build test lint chaos-smoke record verify revert eval readme demo cloud-plan cloud-apply cloud-image cloud-secret cloud-destroy cloud-export-on cloud-export-off fixtures

help: ## Show targets
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-14s\033[0m %s\n",$$1,$$2}'

up: ## Bring up colima + kind + observability + Online Boutique
	./scripts/up.sh

down: ## Delete the kind cluster
	./scripts/down.sh

down-vm: ## Delete the cluster and stop colima (frees ~12 GiB)
	./scripts/down.sh --vm

status: ## Pod status and per-namespace memory usage
	./scripts/status.sh

forward: ## Port-forward Grafana/Prometheus/Loki/Tempo/Alertmanager to localhost
	./scripts/forward.sh

build: ## Build all Go binaries into ./bin
	go build -o $(BIN)/ ./cmd/...

test: ## Run unit tests
	go test -race -count=1 $(GO_PKGS)

lint: ## Run golangci-lint
	golangci-lint run

chaos-smoke: build ## Inject, verify and revert every fault class once (~1h)
	$(BIN)/chaos smoke

N ?= 60
record: build ## Record a campaign of N incidents into fixtures/v1 (resumable)
	mkdir -p .cache/logs
	caffeinate -dims $(BIN)/chaos campaign --count $(N) 2>&1 | tee -a .cache/logs/campaign.log

fixtures: ## Download the recorded fixtures (GitHub release fixtures-v1) and check them against fixtures/v1.sha256
	mkdir -p .cache/release
	gh release download fixtures-v1 --repo akshajnad/lantern --dir .cache/release --clobber
	cd .cache/release && shasum -a 256 -c fixtures-v1.tar.sha256
	tar -xf .cache/release/fixtures-v1.tar -C fixtures
	cd fixtures && shasum -a 256 -c --quiet v1.sha256 && echo "fixtures/v1 OK"

verify: build ## Verify every fixture against its label (Phase 1 acceptance)
	$(BIN)/lantern fixtures verify fixtures/v1

revert: build ## Emergency: revert every active fault
	$(BIN)/chaos revert --all

SPLIT ?= dev
METHOD ?= rules
eval: build ## Score investigations against ground truth (SPLIT=dev|heldout|ci, METHOD=rules)
	$(BIN)/lantern eval --split $(SPLIT) --method $(METHOD)

readme: build ## Regenerate the README results table from eval/reports (never hand-edit it)
	$(BIN)/lantern readme --split dev

eval-ci: build ## Replay eval on the committed 8-incident CI subset
	$(BIN)/lantern fixtures verify --labels labels/ci.jsonl fixtures/ci
	$(BIN)/lantern eval --split ci --labels labels/ci.jsonl --out .cache/eval-ci

demo: ## Run the 2-minute demo script
	./scripts/demo.sh

# --- Cloud path (Phase 3, docs/CLOUD.md). Every apply needs owner approval. ---
TF := terraform -chdir=deploy/terraform
TF_VARS = -var project_id=$(GCP_PROJECT) $(if $(IMAGE),-var image=$(IMAGE))

cloud-plan: ## Show what Terraform would create/change (no changes made)
	$(TF) init -input=false >/dev/null
	$(TF) plan $(TF_VARS)

cloud-apply: ## Create/update the cloud resources (ask the owner first; IMAGE=... adds Cloud Run)
	$(TF) apply $(TF_VARS)

cloud-image: ## Build and push the Cloud Run image; prints IMAGE
	./scripts/cloud-image.sh

cloud-secret: ## Store OPENAI_API_KEY in Secret Manager (never in Terraform state)
	@printf %s "$$OPENAI_API_KEY" | gcloud secrets versions add openai-api-key --project $(GCP_PROJECT) --data-file=- >/dev/null && echo "secret version added"

cloud-destroy: ## Delete every cloud resource Terraform created
	$(TF) destroy $(TF_VARS)

GCP_KEY ?= .cache/gcp/exporter.sa-key.json
OTEL_CHART := $(shell . scripts/versions.env && echo $$OTEL_CHART)
HELM_OTEL = helm --kube-context kind-lantern -n observability upgrade --reuse-values=false

cloud-export-on: ## Start exporting the filtered telemetry slice to Cloud Ops (billable while on; see docs/CLOUD.md)
	@test -f $(GCP_KEY) || { echo "missing $(GCP_KEY): see docs/CLOUD.md (exporter key)"; exit 1; }
	kubectl --context kind-lantern -n observability create secret generic gcp-exporter \
	  --from-file=key.json=$(GCP_KEY) --from-literal=project=$(GCP_PROJECT) --dry-run=client -o yaml | kubectl --context kind-lantern apply -f -
	$(HELM_OTEL) otel-gateway open-telemetry/opentelemetry-collector --version $(OTEL_CHART) -f deploy/helm/otel-gateway.yaml -f deploy/helm/gcp-export/otel-gateway.yaml
	$(HELM_OTEL) otel-agent open-telemetry/opentelemetry-collector --version $(OTEL_CHART) -f deploy/helm/otel-agent.yaml -f deploy/helm/gcp-export/otel-agent.yaml
	@echo "exporting to Cloud Ops; run 'make cloud-export-off' when the demo is over"

cloud-export-off: ## Stop exporting to Cloud Ops (local stack unchanged)
	$(HELM_OTEL) otel-gateway open-telemetry/opentelemetry-collector --version $(OTEL_CHART) -f deploy/helm/otel-gateway.yaml
	$(HELM_OTEL) otel-agent open-telemetry/opentelemetry-collector --version $(OTEL_CHART) -f deploy/helm/otel-agent.yaml
	kubectl --context kind-lantern -n observability delete secret gcp-exporter --ignore-not-found
