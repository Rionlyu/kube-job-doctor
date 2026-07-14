#!/usr/bin/env sh

set -eu

root_dir=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
output_file="$root_dir/llms-full.txt"
mode=${1:-"--check"}

temporary_file=$(mktemp "${TMPDIR:-/tmp}/queueflight-llms-full.XXXXXX")
trap 'rm -f "$temporary_file"' EXIT HUP INT TERM

{
  printf '%s\n\n' '# QueueFlight full model context'
  printf '%s\n' 'This file is generated from the public sources named below.'
  for source in \
    README.md \
    docs/diagnosis-model.md \
    docs/evidence-and-confidence.md \
    docs/privacy-and-security.md \
    docs/compatibility.md \
    docs/for-agents.md \
    schemas/queueflight.diagnosis.v1alpha1.schema.json
  do
    printf '\n---\n\n## Source: `%s`\n\n' "$source"
    case "$source" in
      docs/*.md)
        # The aggregate lives at the repository root, so rebase relative links
        # that were authored for files inside docs/. Schemes, root paths, and
        # anchors are intentionally left unchanged.
        sed -E \
          -e 's#\]\(([^#/:][^):]*)\)#](docs/\1)#g' \
          -e 's#\]\(docs/\.\./#](#g' \
          "$root_dir/$source"
        ;;
      *)
        cat "$root_dir/$source"
        ;;
    esac
  done
} >"$temporary_file"

case "$mode" in
  --write)
    cp "$temporary_file" "$output_file"
    ;;
  --check)
    if ! cmp -s "$temporary_file" "$output_file"; then
      printf '%s\n' 'llms-full.txt is stale; run hack/generate-llms-full.sh --write' >&2
      exit 1
    fi
    ;;
  *)
    printf '%s\n' 'usage: hack/generate-llms-full.sh --check|--write' >&2
    exit 2
    ;;
esac
