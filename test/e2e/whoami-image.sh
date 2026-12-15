#!/usr/bin/env bash
# See LICENSE file in the project root for license information.
set -euo pipefail

image=${1:?provide the locally loaded image}
arch=${2:?provide amd64 or arm64}
test "$(docker image inspect -f '{{.Os}}/{{.Architecture}} {{.Config.User}}' "$image")" = "linux/$arch 65532:65532"
id=$(docker run --pull=never --platform "linux/$arch" --read-only --cap-drop=ALL -d \
  -p 127.0.0.1::8080 "$image")
trap 'docker rm -f "$id" >/dev/null' EXIT
address=$(docker port "$id" 8080/tcp)
[[ "$address" == 127.0.0.1:* ]]
curl --noproxy '*' -fsS --retry 5 --retry-all-errors --max-time 3 --retry-max-time 12 \
  -H 'Authorization: Bearer test' "http://$address/hello?from=rstream" |
  jq -e --arg host "$address" '
    .method == "GET" and .host == $host and .path == "/hello?from=rstream"
    and .proto == "HTTP/1.1" and (has("headers") | not)
  '
