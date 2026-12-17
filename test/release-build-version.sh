#!/usr/bin/env bash
set -euo pipefail

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cp Makefile go.mod "$work/"
cd "$work"
mkdir cmd examples test
git init -q
git config user.name "Build test"
git config user.email "build@example.org"
git commit -qm "Test revision" --allow-empty
git switch -q --detach
unset CHANNEL VERSION
export GOWORK=off

check_version() {
  local expected=$1 actual
  shift
  actual=$(make --no-print-directory -s -f Makefile -f - "$@" show-version <<'MAKE'
show-version:
	@printf '%s %s\n' '$(CHANNEL)' '$(VERSION)'
MAKE
  )
  if [[ "$actual" != "$expected" ]]; then
    printf 'Expected %s, got %s\n' "$expected" "$actual" >&2
    exit 1
  fi
}

check_version 'dev dev'
git tag candidate-v1.2.3
check_version 'dev dev'
CHANNEL=stable VERSION=1.2.3 check_version 'stable 1.2.3'

# Promotion creates the module tag on the same commit as the candidate.
git tag v1.2.3
check_version 'stable 1.2.3'
git tag -a -m 'Unrelated tag' v1.2.3-preview
check_version 'stable 1.2.3'
check_version 'dev local' CHANNEL=dev VERSION=local
