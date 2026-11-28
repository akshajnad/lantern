#!/usr/bin/env bash
# Build Lantern's own in-cluster images (faultgate) and load them into kind.
set -euo pipefail
cd "$(dirname "$0")/.."
out=.cache/images/faultgate
mkdir -p "$out"
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$out/faultgate" ./cmd/faultgate
cp deploy/images/faultgate.Dockerfile "$out/Dockerfile"
docker build -q -t lantern/faultgate:dev "$out" >/dev/null
kind load docker-image --name lantern lantern/faultgate:dev >/dev/null
echo "[build] faultgate loaded into kind"
