#!/usr/bin/env bash
# Collect the measurement environment as JSON on stdout.
set -euo pipefail

script_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)

k6_ref=$(docker compose -f "$TASK_COMPOSE_FILE" --profile api-test --profile k6 config --format json | jq -er '.services.k6.image')
k6_image=$(docker image inspect "$k6_ref" | jq -ce '.[0] | {id: .Id, repo_digests: .RepoDigests}')
k6_version=$(docker compose -f "$TASK_COMPOSE_FILE" --profile api-test --profile k6 run --no-deps -T --pull never k6 version)
api_image=$(docker inspect --format '{{.Image}}' "$(docker compose -f "$TASK_COMPOSE_FILE" --profile api-test --profile k6 ps -q api)")
db_image=$(docker inspect --format '{{.Image}}' "$(docker compose -f "$TASK_COMPOSE_FILE" --profile api-test --profile k6 ps -q db)")
docker_info=$(docker info --format '{"cpus":{{.NCPU}},"memory_bytes":{{.MemTotal}},"os":{{json .OperatingSystem}},"architecture":{{json .Architecture}},"server_version":{{json .ServerVersion}}}')
fixture_sha=$(sha256sum "$script_dir/../api-contract/fixtures/responses.json" | cut -d ' ' -f 1)
jq -n \
  --arg measurement_sha "$GITHUB_SHA" --arg api_sha "$SUBJECT_SHA" --arg db_sha "$DB_SHA" \
  --arg mode "${MODE:-measure}" --arg target "$TARGET" --arg fixture_sha256 "$fixture_sha" \
  --slurpfile config "$script_dir/config.json" \
  --arg k6_reference "$k6_ref" --arg k6_version "$k6_version" --argjson k6 "$k6_image" \
  --arg api_image "$api_image" --arg db_image "$db_image" \
  --argjson docker "$docker_info" --arg compose_version "$(docker compose version --short)" \
  --arg runner_os "$RUNNER_OS" --arg runner_arch "$RUNNER_ARCH" \
  --arg runner_image "${ImageOS:-}" --arg runner_image_version "${ImageVersion:-}" \
  --arg cpu_model "$(LC_ALL=C lscpu | grep -m1 '^Model name:' | cut -d: -f2- | xargs)" \
  --arg run_id "$GITHUB_RUN_ID" --arg run_attempt "$GITHUB_RUN_ATTEMPT" \
  --arg recorded_at "$(date -u +%FT%TZ)" \
  '{
    schema_version: 3, $measurement_sha, $api_sha, $db_sha, $mode, $target,
    $fixture_sha256, config: $config[0], $k6_reference, $k6_version,
    images: {k6: $k6, api: {id: $api_image}, db: {id: $db_image}},
    environment: {$docker, $compose_version, runner: {
      $runner_os, $runner_arch, $runner_image, $runner_image_version, $cpu_model
    }},
    $run_id, $run_attempt, $recorded_at
  }'
