#!/usr/bin/env bash
set -euo pipefail
repo_root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
directory=$(mktemp -d)
trap 'rm -rf "$directory"' EXIT
cd "$directory"
mkdir bin
export PATH="$directory/bin:$PATH"
publish="$repo_root/.github/scripts/publish-mcp-registry.sh"
jq '.version = "1.39.0" | .packages[0].identifier = "docker.io/rstream/rstream:1.39.0"' "$repo_root/server.json" >server.json
jq '{server: ., _meta: {}}' server.json >registered.json

cat >bin/curl <<'SH'
#!/usr/bin/env bash
set -euo pipefail
while [[ $# -gt 1 ]]; do
  case "$1" in
    --output) output=$2; shift 2 ;;
    --retry|--connect-timeout|--max-time|--write-out) shift 2 ;;
    --silent|--show-error|--retry-all-errors) shift ;;
    *) exit 2 ;;
  esac
done
[[ "$1" == 'https://registry.modelcontextprotocol.io/v0.1/servers/io.github.rstreamlabs%2Frstream/versions/1.39.0' ]]
read -r status <responses
tail -n +2 responses >remaining && mv remaining responses
case "$status" in
  match) cp registered.json "$output"; printf 200 ;;
  conflict) jq '.server.packages[0].transport.type="streamable-http"' registered.json >"$output"; printf 200 ;;
  malformed) echo '{' >"$output"; printf 200 ;;
  network-error) exit 7 ;;
  *) : >"$output"; printf '%s' "$status" ;;
esac
SH
cat >mcp-publisher <<'SH'
#!/usr/bin/env bash
set -euo pipefail
echo "$*" >>commands
SH
printf '#!/usr/bin/env bash\nexit 0\n' >bin/sleep
chmod +x bin/curl bin/sleep mcp-publisher

printf 'match\n' >responses
"$publish"
test ! -e commands
printf '404\n404\nmatch\n' >responses
"$publish"
printf 'login github-oidc\npublish\n' >expected
cmp expected commands
rm commands
for rejected in conflict malformed network-error 200 403 503; do
  echo "$rejected" >responses
  if "$publish"; then
    echo "expected registry response $rejected to fail" >&2
    exit 1
  fi
  test ! -e commands
done
printf '404\nconflict\n' >responses
if "$publish"; then
  echo "accepted conflicting metadata after publication" >&2
  exit 1
fi
cmp expected commands
