#!/usr/bin/env bash

set -euo pipefail

version=0.0.0-test
release_root="out/cmd/rstream/stable/${version}"
candidate_root="out/test-release-candidate"
archive="${candidate_root}/release-candidate-${version}.tar.gz"

scripts="$PWD/.github/scripts"
test_root=$(mktemp -d)
cleanup() {
  rm -rf "$test_root"
}
trap cleanup EXIT HUP INT TERM
cd "$test_root"

mkdir -p "${release_root}/linux/arm64/release/bin"
mkdir -p "$candidate_root"
printf 'test binary\n' >"${release_root}/linux/arm64/release/bin/rstream"
mkdir -p "${release_root}/fips"
printf 'test FIPS artifact\n' >"${release_root}/fips/rstream-fips-${version}-linux-arm64.tar.gz"
(
  cd "${release_root}/fips"
  shasum -a 256 "rstream-fips-${version}-linux-arm64.tar.gz" \
    >"rstream-fips-${version}-linux-arm64.tar.gz.sha256"
)

if [[ "$OSTYPE" == darwin* ]]; then
  xattr -w org.rstream.test local "$release_root"
fi
"$scripts/create-release-candidate.sh" rstream stable "$version" "$archive"
if [[ "$OSTYPE" == darwin* ]]; then
  # The default macOS listing hides AppleDouble entries from the archive.
  entries=$(/usr/bin/tar --options '!mac-ext' -tzf "$archive")
  if grep -Eq '(^|/)\._' <<<"$entries"; then
    echo 'release candidate contains macOS metadata' >&2
    exit 1
  fi
fi
candidate_checksum=$(<"${archive}.sha256")
rm -rf "$release_root"
"$scripts/restore-release-candidate.sh" rstream stable "$version" "$archive"

if [[ "$(<"${release_root}/linux/arm64/release/bin/rstream")" != "test binary" ]]; then
  echo "restored release candidate content differs" >&2
  exit 1
fi
(
  cd "${release_root}/fips"
  shasum -a 256 --check "rstream-fips-${version}-linux-arm64.tar.gz.sha256"
)

candidate_digest=${candidate_checksum%% *}
printf '%s  %s\n' "$candidate_digest" different-archive.tar.gz >"${archive}.sha256"
if "$scripts/restore-release-candidate.sh" rstream stable "$version" "$archive"; then
  echo "restore accepted a checksum for a different archive" >&2
  exit 1
fi

printf '%s\n%s\n' "$candidate_checksum" "$candidate_checksum" >"${archive}.sha256"
if "$scripts/restore-release-candidate.sh" rstream stable "$version" "$archive"; then
  echo "restore accepted multiple checksum records" >&2
  exit 1
fi

printf 'Release candidate round trip succeeded.\n'
