#!/usr/bin/env bash
# Bring up the Lantern testbed on kind. Idempotent: safe to re-run.
# Image builds/loads run in parallel with the Helm installs.
set -euo pipefail
cd "$(dirname "$0")/.."
source scripts/versions.env
CLUSTER=lantern
T0=$(date +%s)
log() { printf '\033[1;34m[up %4ss]\033[0m %s\n' "$(( $(date +%s) - T0 ))" "$*"; }

if ! docker info >/dev/null 2>&1; then
  log "starting colima (6 CPU / 12 GiB)"
  colima start --cpu 6 --memory 12 --disk 60 --vm-type vz --mount-type virtiofs
fi
if ! kind get clusters 2>/dev/null | grep -qx "$CLUSTER"; then
  log "creating kind cluster (with API server audit log)"
  kind create cluster --config deploy/kind/cluster.yaml
fi
kubectl config use-context "kind-$CLUSTER" >/dev/null

mkdir -p .cache/logs
log "building + loading images in background (.cache/logs/images.log)"
( ./scripts/build-boutique.sh && ./scripts/build-lantern-images.sh ) > .cache/logs/images.log 2>&1 &
IMAGES_PID=$!

helm repo add prometheus-community https://prometheus-community.github.io/helm-charts >/dev/null 2>&1 || true
helm repo add grafana-community https://grafana-community.github.io/helm-charts >/dev/null 2>&1 || true
helm repo add open-telemetry https://open-telemetry.github.io/opentelemetry-helm-charts >/dev/null 2>&1 || true
helm repo update >/dev/null

kubectl create namespace observability --dry-run=client -o yaml | kubectl apply -f - >/dev/null
H="helm upgrade --install --namespace observability --wait --timeout 10m"

log "kube-prometheus-stack $KPS_CHART (CRDs first)"
$H kps prometheus-community/kube-prometheus-stack --version "$KPS_CHART" -f deploy/helm/kube-prometheus-stack.yaml >/dev/null

log "loki $LOKI_CHART, tempo $TEMPO_CHART, otel $OTEL_CHART (parallel)"
pids=()
$H loki grafana-community/loki --version "$LOKI_CHART" -f deploy/helm/loki.yaml >/dev/null & pids+=($!)
$H tempo grafana-community/tempo --version "$TEMPO_CHART" -f deploy/helm/tempo.yaml >/dev/null & pids+=($!)
$H otel-gateway open-telemetry/opentelemetry-collector --version "$OTEL_CHART" -f deploy/helm/otel-gateway.yaml >/dev/null & pids+=($!)
$H otel-agent open-telemetry/opentelemetry-collector --version "$OTEL_CHART" -f deploy/helm/otel-agent.yaml >/dev/null & pids+=($!)
for p in "${pids[@]}"; do wait "$p"; done

log "alert rules"
kubectl apply -k deploy/alerts >/dev/null

log "waiting for image builds"
if ! wait "$IMAGES_PID"; then
  tail -20 .cache/logs/images.log; exit 1
fi

log "online boutique $BOUTIQUE_REF (native arm64) + fault infrastructure"
go build -o bin/ ./cmd/chaos
bin/chaos setup
kubectl apply -k deploy/boutique >/dev/null
kubectl -n boutique wait --for=condition=available deploy --all --timeout=10m >/dev/null
log "done: $(kubectl -n boutique get pods --no-headers | wc -l | tr -d ' ') boutique pods; run 'bin/chaos doctor' after ~3 min of traffic"
