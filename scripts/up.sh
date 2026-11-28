#!/usr/bin/env bash
# Bring up the Lantern testbed on kind. Idempotent: safe to re-run.
set -euo pipefail
cd "$(dirname "$0")/.."
source scripts/versions.env
CLUSTER=lantern
log() { printf '\033[1;34m[up]\033[0m %s\n' "$*"; }

if ! docker info >/dev/null 2>&1; then
  log "starting colima (6 CPU / 12 GiB)"
  colima start --cpu 6 --memory 12 --disk 60 --vm-type vz --mount-type virtiofs
fi
if ! kind get clusters 2>/dev/null | grep -qx "$CLUSTER"; then
  log "creating kind cluster"
  kind create cluster --config deploy/kind/cluster.yaml
fi
kubectl config use-context "kind-$CLUSTER" >/dev/null

helm repo add prometheus-community https://prometheus-community.github.io/helm-charts >/dev/null 2>&1 || true
helm repo add grafana-community https://grafana-community.github.io/helm-charts >/dev/null 2>&1 || true
helm repo add open-telemetry https://open-telemetry.github.io/opentelemetry-helm-charts >/dev/null 2>&1 || true
helm repo update >/dev/null

kubectl create namespace observability --dry-run=client -o yaml | kubectl apply -f - >/dev/null
H="helm upgrade --install --namespace observability --wait --timeout 10m"

log "kube-prometheus-stack $KPS_CHART"
$H kps prometheus-community/kube-prometheus-stack --version "$KPS_CHART" -f deploy/helm/kube-prometheus-stack.yaml
log "loki $LOKI_CHART"
$H loki grafana-community/loki --version "$LOKI_CHART" -f deploy/helm/loki.yaml
log "tempo $TEMPO_CHART"
$H tempo grafana-community/tempo --version "$TEMPO_CHART" -f deploy/helm/tempo.yaml
log "otel collectors $OTEL_CHART"
$H otel-gateway open-telemetry/opentelemetry-collector --version "$OTEL_CHART" -f deploy/helm/otel-gateway.yaml
$H otel-agent open-telemetry/opentelemetry-collector --version "$OTEL_CHART" -f deploy/helm/otel-agent.yaml

if [ -d deploy/boutique ] && [ -f deploy/boutique/kustomization.yaml ]; then
  log "online boutique $BOUTIQUE_REF (native arm64 build)"
  ./scripts/build-boutique.sh
  ./scripts/build-lantern-images.sh
  go build -o bin/ ./cmd/chaos
  bin/chaos setup
  kubectl apply -k deploy/boutique
  kubectl -n boutique wait --for=condition=available deploy --all --timeout=10m
fi
if [ -f deploy/alerts/kustomization.yaml ]; then
  log "alert rules"
  kubectl apply -k deploy/alerts
fi
log "done"
