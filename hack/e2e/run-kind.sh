#!/usr/bin/env bash

set -euo pipefail

readonly root_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"

for tool in docker kind kubectl go; do
  if ! command -v "${tool}" >/dev/null 2>&1; then
    echo "QueueFlight E2E not executed: required tool '${tool}' is unavailable" >&2
    exit 1
  fi
done

if ! docker info >/dev/null 2>&1; then
  echo "QueueFlight E2E not executed: Docker daemon is unavailable" >&2
  exit 1
fi

cd "${root_dir}"
export QUEUEFLIGHT_E2E=1

exec go test -count=1 -timeout=30m -v ./test/e2e "$@"
