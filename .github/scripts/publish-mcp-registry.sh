#!/usr/bin/env bash
set -euo pipefail

name=$(jq --exit-status --raw-output '.name | strings | select(length > 0) | @uri' server.json)
version=$(jq --exit-status --raw-output '.version | strings | select(length > 0) | @uri' server.json)
registry_url="https://registry.modelcontextprotocol.io/v0.1/servers/${name}/versions/${version}"
response=$(mktemp)
trap 'rm -f "$response"' EXIT

version_exists() {
  local status
  status=$(curl --silent --show-error --retry 5 --retry-all-errors --connect-timeout 10 --max-time 30 \
    --output "$response" --write-out '%{http_code}' "$registry_url") || exit 1
  case "$status" in
    404) return 1 ;;
    200) ;;
    *) echo "MCP Registry lookup returned HTTP ${status} for ${version}" >&2; exit 1 ;;
  esac
  if ! jq --exit-status --slurp --slurpfile expected server.json '
    length == 1 and (.[0].server |
      .name == $expected[0].name and .version == $expected[0].version and .packages == $expected[0].packages)
  ' "$response" >/dev/null; then
    echo "immutable MCP Registry conflict for ${version}" >&2
    exit 1
  fi
}

if version_exists; then
  echo "Official MCP Registry already exposes version ${version}"
  exit 0
fi
./mcp-publisher login github-oidc
./mcp-publisher publish
for _ in {1..24}; do
  if version_exists; then
    exit 0
  fi
  sleep 5
done
echo "Official MCP Registry did not expose version ${version}" >&2
exit 1
