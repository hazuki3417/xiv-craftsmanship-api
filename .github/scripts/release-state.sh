#!/usr/bin/env bash
set -euo pipefail

# Inputs are supplied by the workflow, never evaluated as shell source.
: "${VERSION:?}" "${RELEASE_SHA:?}" "${GITHUB_REPOSITORY:?}" "${GH_TOKEN:?}"
[[ "$VERSION" =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]
[[ "$RELEASE_SHA" =~ ^[0-9a-f]{40}$ ]]

check_state() {
  main=$(gh api "repos/$GITHUB_REPOSITORY/git/ref/heads/main" --jq '.object.sha')
  comparison=$(gh api "repos/$GITHUB_REPOSITORY/compare/$RELEASE_SHA...$main")
  jq -e '.behind_by == 0' <<< "$comparison" >/dev/null
  # Only release the current main head. Older tag pushes are rejected, not promoted.
  [[ "$main" == "$RELEASE_SHA" ]] || { echo "Release target is no longer main HEAD" >&2; return 1; }
  refs=$(gh api --paginate "repos/$GITHUB_REPOSITORY/git/matching-refs/tags/$VERSION" | jq -r --arg version "$VERSION" '.[] | select(.ref == ("refs/tags/"+$version)) | .object.sha')
  if [[ -n "$refs" ]]; then
    # Dereference annotated tags via the commits endpoint.
    resolved=$(gh api "repos/$GITHUB_REPOSITORY/commits/$VERSION" --jq .sha)
    [[ "$resolved" == "$RELEASE_SHA" ]] || { echo "Git tag points to another commit" >&2; return 1; }
  fi
  releases=$(gh api --paginate "repos/$GITHUB_REPOSITORY/releases?per_page=100" --jq '.[] | [.tag_name,.draft,.prerelease] | @tsv')
  while IFS=$'\t' read -r tag draft prerelease; do
    [[ "$tag" =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] || continue
    [[ "$tag" != "$VERSION" ]] || continue
    [[ "$(printf '%s\n%s\n' "$tag" "$VERSION" | sort -V | tail -1)" == "$VERSION" ]] || { echo "A newer release exists: $tag" >&2; return 1; }
  done <<< "$releases"
}

check_state
case "${1:?}" in
  check) ;;
  publish)
    : "${RELEASE_IMAGE:=}" "${RELEASE_DIGEST:=}"
    metadata=$(printf 'Source-SHA: %s\n' "$RELEASE_SHA")
    if [[ -n "$RELEASE_IMAGE" ]]; then
      [[ "$RELEASE_DIGEST" =~ ^sha256:[0-9a-f]{64}$ ]]
      metadata=$(printf '%s\nImage: %s@%s\nVersion-tag: %s:%s' "$metadata" "$RELEASE_IMAGE" "$RELEASE_DIGEST" "$RELEASE_IMAGE" "$VERSION")
    fi
    # An existing release is reusable only if its immutable metadata matches.
    existing=$(gh api --paginate "repos/$GITHUB_REPOSITORY/releases?per_page=100" | jq -c --arg version "$VERSION" '.[] | select(.tag_name == $version)')
    if [[ -n "$existing" ]]; then
      jq -e '.draft == false and .prerelease == false' <<< "$existing" >/dev/null
      [[ -n "$refs" ]] || { echo "Existing release has no Git tag" >&2; exit 1; }
      body=$(jq -r .body <<< "$existing")
      while IFS= read -r line; do
        grep -Fxq "$line" <<< "$body" || { echo "Existing release metadata differs" >&2; exit 1; }
      done <<< "$metadata"
    else
      if [[ -z "$refs" ]]; then
        gh api --method POST "repos/$GITHUB_REPOSITORY/git/refs" -f "ref=refs/tags/$VERSION" -f "sha=$RELEASE_SHA" >/dev/null
      fi
      check_state
      notes=$(printf '%s\n\nValidation: %s/%s/actions/runs/%s\n' "$metadata" "$GITHUB_SERVER_URL" "$GITHUB_REPOSITORY" "$GITHUB_RUN_ID")
      gh release create "$VERSION" --repo "$GITHUB_REPOSITORY" --verify-tag --generate-notes --title "$VERSION" --notes "$notes" --latest
    fi
    printf '### Release %s\n%s\n' "$VERSION" "$metadata" >> "$GITHUB_STEP_SUMMARY"
    ;;
  *) exit 2 ;;
esac
