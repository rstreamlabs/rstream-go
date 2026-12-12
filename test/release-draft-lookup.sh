#!/usr/bin/env bash
set -euo pipefail
repo_root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
selector="${repo_root}/.github/scripts/select-release-by-tag.sh"
pages='[{"id":11,"tag_name":"v1.29.2","draft":true}]
[{"id":12,"tag_name":"v1.29.3","draft":true}]'
selected=$(printf '%s\n' "$pages" | "$selector" v1.29.3)
jq --exit-status '.id == 12 and .draft == true' <<<"$selected" >/dev/null
if printf '%s\n' "$pages" | "$selector" v9.9.9 >/dev/null 2>&1; then
  printf 'A missing draft release tag must fail closed.\n' >&2
  exit 1
fi
duplicate_pages='[{"id":12,"tag_name":"v1.29.3","draft":true}]
[{"id":13,"tag_name":"v1.29.3","draft":true}]'
if printf '%s\n' "$duplicate_pages" | "$selector" v1.29.3 >/dev/null 2>&1; then
  printf 'Duplicate release tags must fail closed.\n' >&2
  exit 1
fi
workflow="${repo_root}/.github/workflows/promote-release.yml"
grep -F 'releases?per_page=100' "$workflow" >/dev/null
prepare_job=$(sed -n '/^  prepare:/,/^  publish-package-api:/p' "$workflow")
grep -F 'actions: read' <<<"$prepare_job" >/dev/null
grep -F 'contents: write' <<<"$prepare_job" >/dev/null
# Promotion helpers must be loaded from the trusted default branch. A release
# candidate predating this helper cannot provide it itself.
# shellcheck disable=SC2016
grep -F 'ref: ${{ github.event.repository.default_branch }}' "$workflow" >/dev/null
grep -F 'uses: ./.promotion-policy/.github/actions/restore-release-candidate' "$workflow" >/dev/null
# shellcheck disable=SC2016
grep -F '${{ github.action_path }}/../../scripts/restore-release-candidate.sh' \
  "${repo_root}/.github/actions/restore-release-candidate/action.yml" >/dev/null
# These are literal workflow expressions, not shell expansions in this test.
# shellcheck disable=SC2016
grep -F 'select-release-by-tag.sh "$RELEASE_TAG"' "$workflow" >/dev/null
# shellcheck disable=SC2016
if grep -F 'release=$(gh api "repos/${GITHUB_REPOSITORY}/releases/tags/${RELEASE_TAG}")' "$workflow" >/dev/null; then
  printf 'Draft release lookup must not use the published-only tag endpoint.\n' >&2
  exit 1
fi
notes_filter="${repo_root}/.github/scripts/winget-release-notes.jq"
guide=https://example.com/winget
notes() {
  jq -er --arg guide "$guide" -f "$notes_filter"
}
original=$'### Changes\r\n\r\nKeep `$input` and **links**.\r\n'
initial=$(jq -n --arg body "$original" '{tag_name:"v1.2.3",body:$body}' | notes)
[[ "$initial" == "$original"* ]]
pending="- [ ] Submit \`rstream.rstream\` v1.2.3 to Microsoft and link the pull request here."
[[ "$initial" == *"$pending"* ]]
[[ "$initial" == *"- [ ] Verify this exact version in the default \`winget\` source."* ]]
[[ "$initial" == *"$guide"* ]]
submitted=${initial/"$pending"/"- [x] Submitted via Microsoft PR."}
[[ "$submitted" != "$initial" ]]
retried=$(jq -n --arg body "$submitted" '{tag_name:"v1.2.3",body:$body}' | notes)
[[ "$retried" == "$submitted" ]]
empty=$(jq -n '{tag_name:"v1.2.3",body:null}' | notes)
[[ "$empty" == '<!-- rstream-winget -->'* ]]
