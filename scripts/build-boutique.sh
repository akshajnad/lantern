#!/usr/bin/env bash
# Build native arm64 Online Boutique images from source and load them into kind.
# Upstream publishes amd64-only images; under emulation .NET (cartservice)
# won't start and CPU faults would be distorted (see ADR-014).
set -euo pipefail
cd "$(dirname "$0")/.."
source scripts/versions.env
SRC=.cache/microservices-demo-${BOUTIQUE_REF#v}
TAG=${BOUTIQUE_REF}
SERVICES=(adservice cartservice checkoutservice currencyservice emailservice frontend
          loadgenerator paymentservice productcatalogservice recommendationservice shippingservice)
mkdir -p .cache
if [ ! -d "$SRC" ]; then
  curl -sSfL "https://github.com/GoogleCloudPlatform/microservices-demo/archive/refs/tags/${BOUTIQUE_REF}.tar.gz" | tar xz -C .cache
fi
build() {
  local s=$1 ctx="$SRC/src/$1"
  [ "$s" = cartservice ] && ctx="$SRC/src/cartservice/src"
  if docker image inspect "lantern/$s:$TAG" >/dev/null 2>&1 && [ -z "${FORCE:-}" ]; then
    echo "[build] $s cached"; return
  fi
  echo "[build] $s"
  # Upstream Dockerfiles declare `ARG BUILDPLATFORM=linux/amd64` / `ARG
  # TARGETARCH=amd64`, which shadow BuildKit's automatic values, so pass them.
  docker buildx build --platform linux/arm64 \
    --build-arg BUILDPLATFORM=linux/arm64 --build-arg TARGETARCH=arm64 --build-arg TARGETOS=linux \
    --load -q -t "lantern/$s:$TAG" "$ctx" >/dev/null
}
export -f build; export SRC TAG
printf '%s\n' "${SERVICES[@]}" | xargs -P "${JOBS:-3}" -I{} bash -c 'build {}'
for s in "${SERVICES[@]}"; do
  kind load docker-image --name lantern "lantern/$s:$TAG" >/dev/null
done
echo "[build] loaded ${#SERVICES[@]} images into kind"
