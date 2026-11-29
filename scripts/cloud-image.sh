#!/usr/bin/env bash
# Build the Cloud Run image (linux/amd64) and push it to Artifact Registry.
# Prints the pushed image reference (pass it to Terraform as var.image).
set -euo pipefail
cd "$(dirname "$0")/.."
: "${GCP_PROJECT:?set GCP_PROJECT (in .env)}"
region=${GCP_REGION:-us-central1}
tag=$(git rev-parse --short HEAD)$(git diff --quiet || echo -dirty)
repo="$region-docker.pkg.dev/$GCP_PROJECT/lantern/lantern"
out=.cache/images/lantern
rm -rf "$out" && mkdir -p "$out"
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$out/lantern" ./cmd/lantern
cp -r config "$out/config"
cp deploy/images/lantern.Dockerfile "$out/Dockerfile"
docker buildx build -q --platform linux/amd64 -t "$repo:$tag" --push "$out" >/dev/null
echo "$repo:$tag"
