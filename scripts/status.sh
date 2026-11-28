#!/usr/bin/env bash
# Pod health and memory footprint per namespace (needs metrics from Prometheus
# via kubectl top fallback: we read cAdvisor through the Prometheus API).
set -euo pipefail
kubectl get pods -A --no-headers | awk '{print $1, $4}' | sort | uniq -c | sort -k2
echo
echo "VM memory (colima):"
colima ssh -- free -m 2>/dev/null | sed -n '1,2p' || true
echo
echo "Container working set by namespace (MiB):"
docker stats --no-stream --format '{{.Name}} {{.MemUsage}}' 2>/dev/null | grep lantern || true
kubectl -n observability exec sts/prometheus-kps-prometheus -c prometheus -- \
  wget -qO- 'http://localhost:9090/api/v1/query?query=sum%20by%20(namespace)(container_memory_working_set_bytes%7Bcontainer!%3D%22%22%7D)/1048576' 2>/dev/null \
  | jq -r '.data.result[] | "\(.metric.namespace)\t\(.value[1]|tonumber|floor)"' | sort -k2 -n -r || true
