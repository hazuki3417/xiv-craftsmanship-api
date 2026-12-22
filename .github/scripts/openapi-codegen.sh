#!/usr/bin/env bash
set -euo pipefail

output_dir=internal/presentation/openapi
branch_prefix=chore/openapi-codegen-
model_pattern='^model_[A-Za-z0-9_]+\.go$'

validate_target() {
  local target="$1"
  if [[ ! "$target" =~ ^[A-Za-z0-9._/-]+$ || "$target" == HEAD || "$target" == -* || "$target" == refs/* || "$target" == "$branch_prefix"* || "$target" == develop || "$target" == main ]]; then
    echo 'Expected a work branch (not develop, main or a generated candidate).' >&2
    exit 1
  fi
  git check-ref-format "refs/heads/$target"
  git check-ref-format --branch "$target" >/dev/null
}

candidate_prefix() {
  printf '%s%s-' "$branch_prefix" "$(printf %s "$1" | sha256sum | cut -c1-14)"
}

resolve() {
  local target pattern='^/openapi generate ([A-Za-z0-9._/-]+)[[:space:]]*$'
  if [[ "$EVENT_NAME" == issue_comment ]]; then
    if [[ ! "$COMMENT_BODY" =~ $pattern ]]; then
      echo 'Expected: /openapi generate <target-branch>' >&2
      exit 1
    fi
    target="${BASH_REMATCH[1]}"
  elif [[ "$EVENT_NAME" == workflow_dispatch ]]; then
    target="$TARGET_INPUT"
  else
    exit 1
  fi
  validate_target "$target"
  printf 'target=%s\ncandidate_prefix=%s\n' "$target" "$(candidate_prefix "$target")" >> "$GITHUB_OUTPUT"
}

verify_models() {
  local part current='' file
  local -a parts models existing
  IFS=/ read -r -a parts <<< "$output_dir"
  for part in "${parts[@]}"; do
    current="${current:+$current/}$part"
    if [[ -L "$current" || ! -d "$current" ]]; then
      echo "Unexpected output path: $current" >&2
      exit 1
    fi
  done
  if [[ -L "$GENERATED_DIR" || ! -d "$GENERATED_DIR" ]]; then
    echo 'Invalid generated directory' >&2
    exit 1
  fi
  shopt -s nullglob dotglob
  models=("$GENERATED_DIR"/*)
  existing=("$output_dir"/model_*.go)
  if (( ${#models[@]} == 0 )); then
    echo 'No models generated' >&2
    exit 1
  fi
  for file in "${models[@]}" "${existing[@]}"; do
    if [[ -L "$file" || ! -f "$file" || ! "${file##*/}" =~ $model_pattern ]]; then
      echo "Unexpected model file: $file" >&2
      exit 1
    fi
  done
}

verify_source() {
  local remote_sha
  remote_sha="$(git -c http.extraheader="$auth" ls-remote --heads origin "refs/heads/$TARGET" | cut -f1)"
  if [[ "$(git rev-parse HEAD)" != "$SOURCE_SHA" || "$remote_sha" != "$SOURCE_SHA" ]]; then
    echo 'Target branch changed since generation. Please retry.' >&2
    exit 1
  fi
}

# Run only from the workflow's own commit, not from the work branch.
publish() {
  local auth prefix candidate open_prs file pr_url
  validate_target "$TARGET"
  [[ "$SOURCE_SHA" =~ ^[a-f0-9]{40}$ && "$GITHUB_RUN_ID" =~ ^[0-9]+$ && "$GITHUB_RUN_ATTEMPT" =~ ^[0-9]+$ ]]
  prefix="$(candidate_prefix "$TARGET")"
  candidate="$prefix$GITHUB_RUN_ID-$GITHUB_RUN_ATTEMPT"
  auth="AUTHORIZATION: basic $(printf 'x-access-token:%s' "$GH_TOKEN" | base64 -w0)"
  verify_source
  verify_models

  # Unlike the Web client directory, this package contains handwritten files.
  # Replace only direct model_*.go files, including removal of stale models.
  rm -f -- "$output_dir"/model_*.go
  cp -- "$GENERATED_DIR"/model_*.go "$output_dir/"
  git add -f -A -- ':(top,glob)internal/presentation/openapi/model_*.go'
  if git diff --cached --quiet; then
    echo 'No generated changes against the target branch.'
    echo 'status=unchanged' >> "$GITHUB_OUTPUT"
    return
  fi
  while IFS= read -r -d '' file; do
    if [[ "${file%/*}" != "$output_dir" || ! "${file##*/}" =~ $model_pattern ]]; then
      echo "Unexpected staged file: $file" >&2
      exit 1
    fi
  done < <(git diff --cached --name-only --no-renames -z)

  open_prs="$(gh api --paginate -X GET "repos/$GH_REPO/pulls" -f state=open -f base="$TARGET" -f per_page=100 --jq ".[] | select(.head.ref | startswith(\"$prefix\")) | .number")"
  if [[ -n "$open_prs" ]]; then
    echo "Existing candidate PR(s): $open_prs. Review or close before retrying." >&2
    exit 1
  fi
  verify_source
  git config user.name 'github-actions[bot]'
  git config user.email '41898282+github-actions[bot]@users.noreply.github.com'
  git switch -c "$candidate"
  git -c core.hooksPath=/dev/null commit -m "chore(openapi): generate models for $TARGET"
  git -c http.extraheader="$auth" push origin "HEAD:refs/heads/$candidate"
  # Do not open a candidate PR if the source moved while publishing.
  if [[ "$(git -c http.extraheader="$auth" ls-remote --heads origin "refs/heads/$TARGET" | cut -f1)" != "$SOURCE_SHA" ]]; then
    echo 'Target branch changed since generation. Please retry.' >&2
    exit 1
  fi
  pr_url="$(gh pr create --repo "$GH_REPO" --head "$candidate" --base "$TARGET" \
    --title "chore(openapi): review generated models for $TARGET" \
    --body "OpenAPI models generated from $TARGET at $SOURCE_SHA. Review and merge manually. No automatic approval or merge. Source run: $RUN_URL")"
  printf 'status=published\npr_url=%s\n' "$pr_url" >> "$GITHUB_OUTPUT"
}

notify() {
  local message
  case "$STATUS" in
    unchanged) message="OpenAPI models for $TARGET: no generated changes. No PR was created." ;;
    published) message="OpenAPI models for $TARGET: candidate PR $PR_URL. Review and merge manually." ;;
    *) message="OpenAPI generation for $TARGET: publishing failed. See the run log before retrying." ;;
  esac
  gh issue comment "$ISSUE" --repo "$GH_REPO" --body "$message $RUN_URL"
}

case "${1:-}" in
  resolve) resolve ;;
  publish) publish ;;
  notify) notify ;;
  *) echo 'Usage: openapi-codegen.sh {resolve|publish|notify}' >&2; exit 2 ;;
esac
