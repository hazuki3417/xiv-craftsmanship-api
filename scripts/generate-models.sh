#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
image="openapitools/openapi-generator-cli:v7.12.0"
out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT
generate() {
  docker run --rm --user "$(id -u):$(id -g)" -v "$PWD/openapi/reference:/spec:ro" -v "$1:/out" "$image" generate -i /spec/root.yaml -g go-server -o /out --global-property models,modelDocs=false,modelTests=false --additional-properties packageName=openapi,hideGenerationTimestamp=true
}
mkdir "$out/first" "$out/second"
generate "$out/first"
generate "$out/second"
diff -ru "$out/first/go" "$out/second/go"
# Only models may be copied into the existing package.
shopt -s nullglob
models=("$out/first/go"/model_*.go)
if (( ${#models[@]} == 0 )); then echo "No models generated" >&2; exit 1; fi
case "${1:-preview}" in
  preview)
    for model in "${models[@]}"; do
      echo "=== $(basename "$model") ==="
      cat "$model"
    done
    ;;
  write)
    # Delete stale models only after both generations succeed.
    rm -f internal/presentation/openapi/model_*.go
    cp "${models[@]}" internal/presentation/openapi/
    ;;
  check)
    mkdir "$out/current"
    cp internal/presentation/openapi/model_*.go "$out/current/"
    diff -ru "$out/current" "$out/first/go"
    ;;
  *) echo "Usage: $0 [preview|write|check]" >&2; exit 2 ;;
esac
