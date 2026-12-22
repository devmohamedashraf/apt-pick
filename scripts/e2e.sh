#!/usr/bin/env bash
# Run real apt updates and removals of made-up packages in a throwaway container.
# Nothing on this computer changes. The container has no network.
# Needs Docker and any Debian or Ubuntu image: scripts/e2e.sh [image]
set -euo pipefail
cd "$(dirname "$0")/.."
image=${1:-ubuntu:24.04}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
CGO_ENABLED=0 go test -c -tags e2e -o "$tmp/e2e.test" .
cp scripts/e2e-inside.sh "$tmp/"
docker run --rm --network none -v "$tmp:/work:ro" "$image" bash /work/e2e-inside.sh
