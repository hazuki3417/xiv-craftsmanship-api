#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
: "${API_SOURCE:?Set absolute path to API checkout}"
: "${FIXTURE_DB:?Set absolute path to DB checkout}"
: "${COMPOSE_PROJECT_NAME:?Set unique isolated Compose project name}"
export API_SOURCE FIXTURE_DB COMPOSE_PROJECT_NAME
compose=(docker compose -f "$(cd ../.. && pwd)/compose.tasks.yaml" --profile api-test --profile k6)
python3 - "$API_SOURCE" "$FIXTURE_DB" <<'PY'
import json, subprocess, sys, hashlib
from pathlib import Path
baseline = json.loads(Path("baseline.json").read_text())
for key, path in zip(("api", "db"), sys.argv[1:]):
    sha = subprocess.check_output(["git", "-C", path, "rev-parse", "HEAD"], text=True).strip()
    print(f"{key} SHA: {sha}")
    if key == "db" and sha != baseline[key]:
        raise SystemExit("incorrect DB revision")
    if key == "db" and subprocess.check_output(["git", "-C", path, "status", "--porcelain", "--untracked-files=all"], text=True).strip():
        raise SystemExit("DB checkout is not clean")
digest = hashlib.sha256(Path("fixtures/responses.json").read_bytes()).hexdigest()
if digest != "5886b82e574785aaacf3cc7c63cae270ff1467bfd23a46bb4d5073052dbe6c8b":
    raise SystemExit("fixture digest differs from reviewed fixture")
PY
cleanup() {
  rc=$?
  trap - EXIT
  "${compose[@]}" logs --no-color || true
  "${compose[@]}" down --volumes --remove-orphans || rc=1
  exit "$rc"
}
trap cleanup EXIT
"${compose[@]}" up -d --build --wait --wait-timeout 480 db api
result=0
"${compose[@]}" run --rm --no-deps -e TEST_PHASE=normal k6 run /tests/contract.test.js || result=1
"${compose[@]}" stop db
"${compose[@]}" run --rm --no-deps -e TEST_PHASE=db-down k6 run /tests/contract.test.js || result=1
exit "$result"
