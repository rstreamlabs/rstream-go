#!/usr/bin/env bash
set -euo pipefail

repo_root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
validator="${repo_root}/.github/scripts/validate-release-candidate-run.sh"
repository=rstreamlabs/rstream-go
allowed_actor=release-operator
candidate='{
  "name": "build release candidates",
  "path": ".github/workflows/cross-compile.yml",
  "event": "push",
  "status": "completed",
  "conclusion": "success",
  "actor": {"login": "release-operator"},
  "head_repository": {"full_name": "rstreamlabs/rstream-go"},
  "head_branch": "v1.29.3",
  "head_sha": "0123456789abcdef0123456789abcdef01234567"
}'

printf '%s\n' "$candidate" |
  "$validator" "$repository" "$allowed_actor" |
  jq --exit-status '.head_branch == "v1.29.3"' >/dev/null

assert_rejected() {
  local filter=$1
  if jq "$filter" <<<"$candidate" |
    "$validator" "$repository" "$allowed_actor" >/dev/null 2>&1; then
    printf 'candidate mutation was unexpectedly accepted: %s\n' "$filter" >&2
    exit 1
  fi
}

jq '.head_branch = "candidate-v1.29.3"' <<<"$candidate" |
  "$validator" "$repository" "$allowed_actor" |
  jq --exit-status '.head_branch == "candidate-v1.29.3"' >/dev/null
assert_rejected '.head_branch = "candidate-v1.29.3-rc.1"'
assert_rejected '.head_branch = "candidate-v1.29.3/extra"'
assert_rejected '.head_branch = "candidate-v1.29.3\n"'
assert_rejected '.path = ".github/workflows/tests.yml"'
assert_rejected '.event = "workflow_dispatch"'
assert_rejected '.status = "in_progress"'
assert_rejected '.conclusion = "failure"'
assert_rejected '.actor.login = "untrusted"'
assert_rejected '.head_repository.full_name = "fork/rstream-go"'
assert_rejected '.head_branch = "main"'
assert_rejected '.head_sha = "not-a-sha"'

workflow="${repo_root}/.github/workflows/promote-release.yml"
grep -F 'workflow_dispatch:' "$workflow" >/dev/null
grep -F 'candidate_run_id:' "$workflow" >/dev/null
# These are literal workflow expressions, not shell expansions in this test.
# shellcheck disable=SC2016
grep -F 'actions/runs/${CANDIDATE_RUN_ID}' "$workflow" >/dev/null
grep -F 'validate-release-candidate-run.sh' "$workflow" >/dev/null
# shellcheck disable=SC2016
grep -F 'run-id: ${{ steps.release.outputs.run-id }}' "$workflow" >/dev/null

# Exercise the tag writer offline, including retries and similarly named tags.
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
export GITHUB_REPOSITORY="$repository" RELEASE_TAG=v1.29.3
export RELEASE_SHA=0123456789abcdef0123456789abcdef01234567
export TAG_STATE="$stage/ref.json"
cat >"$stage/gh" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
case "$*" in
  "api --paginate --slurp repos/$GITHUB_REPOSITORY/git/matching-refs/tags/$RELEASE_TAG")
    if [[ -f "$TAG_STATE" ]]; then
      jq -s '[.]' "$TAG_STATE"
    else
      printf '[[{"ref":"refs/tags/v1.29.30"}]]\n'
    fi
    ;;
  "api --method POST repos/$GITHUB_REPOSITORY/git/refs -f ref=refs/tags/$RELEASE_TAG -f sha=$RELEASE_SHA")
    [[ ! -e "$TAG_STATE" ]]
    jq -n --arg ref "refs/tags/$RELEASE_TAG" --arg sha "$RELEASE_SHA" \
      '{ref:$ref,object:{type:"commit",sha:$sha}}' >"$TAG_STATE"
    ;;
  "api repos/$GITHUB_REPOSITORY/git/ref/tags/$RELEASE_TAG")
    cat "$TAG_STATE"
    ;;
  *) exit 2 ;;
esac
STUB
chmod +x "$stage/gh"
export PATH="$stage:$PATH"
writer="$repo_root/.github/scripts/promote-module-tag.sh"
"$writer"
"$writer"
if RELEASE_SHA=ffffffffffffffffffffffffffffffffffffffff "$writer"; then
  echo "accepted a conflicting existing tag" >&2
  exit 1
fi
if RELEASE_TAG=main "$writer"; then
  echo "accepted a non-version ref" >&2
  exit 1
fi
