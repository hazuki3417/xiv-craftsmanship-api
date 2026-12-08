#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
: "${BASELINE_API:?Set absolute path to baseline API checkout}"
: "${FIXTURE_DB:?Set absolute path to fixture DB checkout}"
: "${CAPTURE_DIR:?Set absolute path to a new capture directory}"
export BASELINE_API FIXTURE_DB
export COMPOSE_PROJECT_NAME="${COMPOSE_PROJECT_NAME:-api-contract-capture}"
python3 - "$BASELINE_API" "$FIXTURE_DB" <<'PY'
import json, subprocess, sys
from pathlib import Path
baseline = json.loads(Path("baseline.json").read_text())
for key, path in zip(("api", "db"), sys.argv[1:]):
    actual = subprocess.check_output(["git", "-C", path, "rev-parse", "HEAD"], text=True).strip()
    if actual != baseline[key]:
        raise SystemExit(f"{key}: expected {baseline[key]}, got {actual}")
    if subprocess.check_output(["git", "-C", path, "status", "--porcelain", "--untracked-files=all"], text=True).strip():
        raise SystemExit(f"{key}: checkout is not clean")
PY
mkdir "$CAPTURE_DIR"
cp baseline.json cases.json "$CAPTURE_DIR/"
cleanup() {
  rc=$?
  trap - EXIT
  docker compose logs --no-color > "$CAPTURE_DIR/compose.log" 2>&1 || true
  docker compose down --volumes --remove-orphans || rc=1
  exit "$rc"
}
trap cleanup EXIT
docker compose up -d --build --wait --wait-timeout 480
address="$(docker compose port api 8080)"
result=0
python3 capture.py "http://$address" "$CAPTURE_DIR" normal || result=1
docker compose stop db
python3 capture.py "http://$address" "$CAPTURE_DIR" db-down || result=1
exit "$result"
