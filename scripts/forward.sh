#!/usr/bin/env bash
# Port-forward the observability backends to localhost. Ctrl-C stops all.
set -euo pipefail
trap 'kill 0' EXIT
kubectl -n observability port-forward svc/kps-grafana 3000:80 >/dev/null &
kubectl -n observability port-forward svc/kps-prometheus 9090:9090 >/dev/null &
kubectl -n observability port-forward svc/kps-alertmanager 9093:9093 >/dev/null &
kubectl -n observability port-forward svc/loki 3100:3100 >/dev/null &
kubectl -n observability port-forward svc/tempo 3200:3200 >/dev/null &
echo "grafana :3000 (admin/lantern)  prometheus :9090  alertmanager :9093  loki :3100  tempo :3200"
wait
