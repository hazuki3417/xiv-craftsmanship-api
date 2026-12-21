#!/usr/bin/env bash
set -euo pipefail

policy="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/dependabot-policy.jq"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
count=0

check() {
  local name=$1 expected=$2 deps=$3 files=$4 base=${5:-} head=${6:-} actual
  printf '%s\n' "$files" > "$tmp/files.json"
  printf '%s' "$base" > "$tmp/base.mod"
  printf '%s' "$head" > "$tmp/head.mod"
  actual=$(jq -c --slurpfile files "$tmp/files.json" --rawfile base_mod "$tmp/base.mod" \
    --rawfile head_mod "$tmp/head.mod" -f "$policy" <<< "$deps")
  if [[ "$actual" != "$expected" ]]; then
    printf 'FAIL: %s (expected %s, got %s)\n' "$name" "$expected" "$actual" >&2
    exit 1
  fi
  count=$((count + 1))
  printf 'PASS: %s\n' "$name"
}

go_dep='[{"dependencyName":"github.com/lib/pq","dependencyType":"direct:production","packageEcosystem":"go_modules","directory":"/","maintainerChanges":false,"updateType":"version-update:semver-patch","prevVersion":"1.10.9","newVersion":"1.10.10"}]'
base_mod=$'module example.com/project\n\ngo 1.22.1\n\nrequire (\n\tgithub.com/lib/pq v1.10.9\n\tgo.uber.org/zap v1.27.0\n)\n\nrequire go.uber.org/multierr v1.11.0 // indirect\n'
head_mod="${base_mod/v1.10.9/v1.10.10}"
go_files() {
  local old=$1 new=$2 patch
  printf -v patch '@@ -6 +6 @@\n-\tgithub.com/lib/pq v%s\n+\tgithub.com/lib/pq v%s' "$old" "$new"
  jq -cn --arg patch "$patch" '[{filename:"go.mod",status:"modified",additions:1,deletions:1,patch:$patch},{filename:"go.sum",status:"modified",additions:5,deletions:2}]'
}
files=$(go_files 1.10.9 1.10.10)
minor=$(jq -c '.[0] |= (.newVersion="1.12.3" | .updateType="version-update:semver-minor")' <<< "$go_dep")
check 'Go patch' true "$go_dep" "$files" "$base_mod" "$head_mod"
check 'Go patch with v prefix' true "$(jq -c '.[0] |= (.prevVersion="v1.10.9" | .newVersion="v1.10.10")' <<< "$go_dep")" "$files" "$base_mod" "$head_mod"
check 'Go minor' true "$minor" "$(go_files 1.10.9 1.12.3)" "$base_mod" "${base_mod/v1.10.9/v1.12.3}"
check 'Go mod only' true "$go_dep" "$(jq -c '.[0:1]' <<< "$files")" "$base_mod" "$head_mod"
single=$'module example.com/project\nrequire github.com/lib/pq v1.10.9\n'
single_files=$(jq -c '.[0].patch="@@ -2 +2 @@\n-require github.com/lib/pq v1.10.9\n+require github.com/lib/pq v1.10.10"' <<< "$files")
check 'Go single require' true "$go_dep" "$single_files" "$single" "${single/v1.10.9/v1.10.10}"
grouped=$(jq -c '. + [.[0] | .dependencyName="go.uber.org/zap" | .prevVersion="1.27.0" | .newVersion="1.28.0"]' <<< "$minor")
group_files=$(jq -c '.[0] |= (.additions=2 | .deletions=2 | .patch="@@ -6,2 +6,2 @@\n-\tgithub.com/lib/pq v1.10.9\n-\tgo.uber.org/zap v1.27.0\n+\tgithub.com/lib/pq v1.12.3\n+\tgo.uber.org/zap v1.28.0")' <<< "$files")
group_head="${base_mod/v1.10.9/v1.12.3}"
group_head="${group_head/v1.27.0/v1.28.0}"
check 'Go grouped minor (historical PR #24)' true "$grouped" "$group_files" "$base_mod" "$group_head"
check 'Go omitted grouped metadata' false "$minor" "$group_files" "$base_mod" "$group_head"
check 'Go duplicate metadata' false "$(jq -c '. + .' <<< "$go_dep")" "$group_files" "$base_mod" "$head_mod"
check 'Go major' false "$(jq -c '.[0] |= (.newVersion="2.0.0" | .updateType="version-update:semver-major")' <<< "$go_dep")" "$(go_files 1.10.9 2.0.0)" "$base_mod" "${base_mod/v1.10.9/v2.0.0}"
check 'Go 0.x' false "$(jq -c '.[0] |= (.prevVersion="0.10.9" | .newVersion="0.10.10")' <<< "$go_dep")" "$(go_files 0.10.9 0.10.10)" "${base_mod/v1.10.9/v0.10.9}" "${base_mod/v1.10.9/v0.10.10}"
check 'Go same version' false "$(jq -c '.[0].newVersion="1.10.9"' <<< "$go_dep")" "$files" "$base_mod" "$base_mod"
check 'Go pseudo version' false "$(jq -c '.[0].newVersion="1.10.10-0.20261201000000-abcdef123456"' <<< "$go_dep")" "$files" "$base_mod" "$head_mod"
check 'Go prerelease' false "$(jq -c '.[0].newVersion="1.10.10-beta"' <<< "$go_dep")" "$files" "$base_mod" "$head_mod"
check 'Go downgrade' false "$(jq -c '.[0].newVersion="1.10.8"' <<< "$go_dep")" "$(go_files 1.10.9 1.10.8)" "$base_mod" "${base_mod/v1.10.9/v1.10.8}"
check 'Go unknown update' false "$(jq -c '.[0].updateType=null' <<< "$go_dep")" "$files" "$base_mod" "$head_mod"
check 'Go missing previous version' false "$(jq -c '.[0].prevVersion=null' <<< "$go_dep")" "$files" "$base_mod" "$head_mod"
check 'Go wrong update type' false "$(jq -c '.[0].updateType="version-update:semver-minor"' <<< "$go_dep")" "$files" "$base_mod" "$head_mod"
check 'Go indirect metadata' false "$(jq -c '.[0].dependencyType="indirect"' <<< "$go_dep")" "$files" "$base_mod" "$head_mod"
check 'Go indirect line' false "$go_dep" "$files" "${base_mod/v1.10.9/v1.10.9 // indirect}" "${head_mod/v1.10.10/v1.10.10 // indirect}"
check 'Go direct development' true "$(jq -c '.[0].dependencyType="direct:development"' <<< "$go_dep")" "$files" "$base_mod" "$head_mod"
check 'Go maintainer change' false "$(jq -c '.[0].maintainerChanges=true' <<< "$go_dep")" "$files" "$base_mod" "$head_mod"
check 'Go mismatch version' false "$go_dep" "$files" "$base_mod" "${head_mod/v1.10.10/v1.10.11}"
check 'Go wrong module name' false "$go_dep" "$files" "$base_mod" "${head_mod/github.com\/lib\/pq/github.com\/other\/pq}"
check 'Go toolchain bump' false "$go_dep" "$files" "$base_mod" "${head_mod/go 1.22.1/go 1.23.0}"
check 'Go module directive change' false "$go_dep" "$files" "$base_mod" "${head_mod/example.com\/project/example.com\/other}"
check 'Go toolchain directive added' false "$go_dep" "$files" "$base_mod" "$head_mod"$'\ntoolchain go1.24.0\n'
check 'Go replace directive added' false "$go_dep" "$files" "$base_mod" "$head_mod"$'\nreplace github.com/lib/pq => ../pq\n'
check 'Go exclude block change' false "$go_dep" "$files" "${base_mod/require (/exclude (}" "${head_mod/require (/exclude (}"
check 'Go replace block change' false "$go_dep" "$files" "${base_mod/require (/replace (}" "${head_mod/require (/replace (}"
check 'Go retract block change' false "$go_dep" "$files" "${base_mod/require (/retract (}" "${head_mod/require (/retract (}"
commented_base=$'module example.com/project\nrequire (\n\tgo.uber.org/zap v1.27.0\n) // require\nexclude ( // exclude\n\tgithub.com/lib/pq v1.10.9\n)\n'
check 'Go exclude block with comments' false "$go_dep" "$files" "$commented_base" "${commented_base/v1.10.9/v1.10.10}"
check 'Go extra indirect update' false "$go_dep" "$files" "$base_mod" "${head_mod/v1.11.0/v1.12.0}"
check 'Go formatting change' false "$go_dep" "$files" "$base_mod" "${head_mod/v1.10.10/v1.10.10 }"
check 'Go patch differs from file contents' false "$go_dep" "$(go_files 1.10.9 1.10.11)" "$base_mod" "$head_mod"
check 'Go missing patch' false "$go_dep" "$(jq -c '.[0].patch=null' <<< "$files")" "$base_mod" "$head_mod"
check 'Go added file' false "$go_dep" "$(jq -c '.[1].status="added"' <<< "$files")" "$base_mod" "$head_mod"
check 'Go extra file' false "$go_dep" "$(jq -c '. + [{filename:"main.go",status:"modified"}]' <<< "$files")" "$base_mod" "$head_mod"
check 'Go sum only' false "$go_dep" "$(jq -c '.[1:]' <<< "$files")" "$base_mod" "$head_mod"
check 'Go wrong directory' false "$(jq -c '.[0].directory="/other"' <<< "$go_dep")" "$files" "$base_mod" "$head_mod"
check 'empty metadata' false '[]' "$files" "$base_mod" "$head_mod"
check 'empty files' false "$go_dep" '[]' "$base_mod" "$head_mod"
docker='[{"dependencyName":"golang","dependencyType":"direct:production","packageEcosystem":"docker","directory":"/docker/xiv-craftsmanship-api","maintainerChanges":false,"updateType":"version-update:semver-patch","prevVersion":"1.22.1","newVersion":"1.22.2"}]'
check 'Docker always manual' false "$docker" '[{"filename":"docker/xiv-craftsmanship-api/Dockerfile","status":"modified"}]'

actions='[{"dependencyName":"github/codeql-action/init","dependencyType":"direct:production","packageEcosystem":"github_actions","directory":"/","maintainerChanges":false,"updateType":"version-update:semver-patch","prevVersion":"4.39.5","newVersion":"4.39.6"}]'
printf -v old_sha '%040d' 1
printf -v new_sha '%040d' 2
action_files() {
  local name=${1:-github/codeql-action/init} path=${2:-.github/workflows/codeql.yml}
  local target=${3:-$name} ref=${4:-$new_sha} patch
  printf -v patch '@@ -1 +1 @@\n-        uses: %s@%s # v4.39.5\n+        uses: %s@%s # v4.39.6' "$name" "$old_sha" "$target" "$ref"
  jq -cn --arg path "$path" --arg patch "$patch" '[{filename:$path,status:"modified",additions:1,deletions:1,patch:$patch}]'
}
check 'Actions patch' true "$actions" "$(action_files)"
check 'Actions minor with v prefix' true "$(jq -c '.[0] |= (.prevVersion="v4.39.5" | .newVersion="v4.40.0" | .updateType="version-update:semver-minor")' <<< "$actions")" "$(action_files)"
check 'Actions major' false "$(jq -c '.[0] |= (.newVersion="5.0.0" | .updateType="version-update:semver-major")' <<< "$actions")" "$(action_files)"
check 'Actions downgrade' false "$(jq -c '.[0].newVersion="4.39.4"' <<< "$actions")" "$(action_files)"
check 'Actions prerelease' false "$(jq -c '.[0].newVersion="4.39.6-beta"' <<< "$actions")" "$(action_files)"
check 'Actions indirect' false "$(jq -c '.[0].dependencyType="indirect"' <<< "$actions")" "$(action_files)"
check 'Actions added file' false "$actions" "$(action_files | jq -c '.[0].status="added"')"
check 'Actions extra line' false "$actions" "$(action_files | jq -c '.[0] |= (.additions=2 | .deletions=2 | .patch += "\n-        timeout-minutes: 5\n+        timeout-minutes: 10")')"
check 'Actions non-SHA reference' false "$actions" "$(action_files github/codeql-action/init .github/workflows/codeql.yml github/codeql-action/init v4.39.6)"
check 'Actions changed source' false "$actions" "$(action_files github/codeql-action/init .github/workflows/codeql.yml other/action)"
check 'Actions policy workflow' false "$actions" "$(action_files github/codeql-action/init .github/workflows/dependabot-policy.yml)"
check 'Actions policy dependency' false "$(jq -c '.[0].dependencyName="dependabot/fetch-metadata"' <<< "$actions")" "$(action_files dependabot/fetch-metadata)"
check 'Actions additional metadata without diff' false "$(jq -c '. + [.[0] | .dependencyName="other/action"]' <<< "$actions")" "$(action_files)"
check 'Actions composite' true "$actions" "$(action_files github/codeql-action/init .github/actions/setup-project/action.yml)"
check 'Actions missing patch' false "$actions" "$(action_files | jq -c '.[0].patch=null')"
check 'mixed ecosystems' false "$(jq -cn --argjson a "$go_dep" --argjson b "$actions" '$a+$b')" "$files" "$base_mod" "$head_mod"

printf '%s policy cases passed\n' "$count"
