#!/usr/bin/env bash
# Called only by the protected promotion job after archive verification.
set -euo pipefail

[[ "$RELEASE_TAG" =~ ^v[0-9]+(\.[0-9]+){2}$ && "$RELEASE_SHA" =~ ^[0-9a-f]{40}$ ]]
git_api="repos/$GITHUB_REPOSITORY/git"
ref="refs/tags/$RELEASE_TAG"
matches=$(gh api --paginate --slurp "$git_api/matching-refs/tags/$RELEASE_TAG")
existing=$(jq -ec --arg ref "$ref" '[.[][] | select(.ref == $ref)]' <<<"$matches")
if [[ "$existing" == '[]' ]]; then
  gh api --method POST "$git_api/refs" -f ref="$ref" -f sha="$RELEASE_SHA" >/dev/null
fi
# Re-read on retries too. Never replace a ref or accept another source.
gh api "$git_api/ref/tags/$RELEASE_TAG" |
  jq -e --arg sha "$RELEASE_SHA" --arg ref "$ref" \
    '.ref == $ref and .object.type == "commit" and .object.sha == $sha' >/dev/null
