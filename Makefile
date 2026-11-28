SHELL := /bin/bash
.DEFAULT_GOAL := help
BIN := bin
GO_PKGS := ./...

.PHONY: help up down down-vm status forward build test lint chaos-smoke record eval demo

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

chaos-smoke: build ## Inject, verify and revert every fault class once
	$(BIN)/chaos smoke

record: build ## Run a recording campaign (N incidents)
	$(BIN)/chaos campaign --count $${N:-60}

eval: build ## Score investigations against ground truth (SPLIT=dev|heldout)
	$(BIN)/lantern eval --split $${SPLIT:-dev}

demo: ## Run the 2-minute demo script
	./scripts/demo.sh
