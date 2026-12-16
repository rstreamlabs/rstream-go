#!/usr/bin/env bash
set -euo pipefail

fixture="$PWD/test/release-candidate.sh"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"
paths=(
  out/cmd/rstream/stable/1.2.3/retained
  out/cmd/rstream/stable/0.0.0-test/linux/arm64/release/bin/rstream
  out/test-release-candidate/retained
)
for path in "${paths[@]}"; do
  mkdir -p "$(dirname "$path")"
  printf 'keep' >"$path"
done

# Missing release helpers force a failure after the fixture writes its binary.
if "$fixture" >fixture.log 2>&1 || ! grep -Fq 'create-release-candidate.sh' fixture.log; then
  cat fixture.log >&2
  echo 'expected the missing candidate helper to stop the fixture' >&2
  exit 1
fi
for path in "${paths[@]}"; do
  if [[ ! -f "$path" || "$(<"$path")" != keep ]]; then
    echo "fixture changed $path" >&2
    exit 1
  fi
done
