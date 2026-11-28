SHELL := /bin/bash
.DEFAULT_GOAL := help
BIN := bin
GO_PKGS := ./...

# Local secrets (GEMINI_API_KEY, GCP_PROJECT); gitignored.
-include .env
export GEMINI_API_KEY GCP_PROJECT

.PHONY: help up down down-vm status forward build test lint chaos-smoke record verify revert eval readme demo

help: ## Show targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-14s\033[0m %s\n",$$1,$$2}'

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
