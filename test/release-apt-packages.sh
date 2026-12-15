#!/usr/bin/env bash

set -euo pipefail

temporary=$(mktemp -d)
trap 'rm -rf "$temporary"' EXIT
export PATH="$temporary:$PATH"
export APT_LOG="$temporary/commands"
cat > "$temporary/sudo" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$APT_LOG"
if [[ "${FAIL_UPDATE:-}" == 1 && "$*" == *" update" ]]; then
  exit 124
fi
STUB
chmod +x "$temporary/sudo"

./.github/scripts/install-apt-packages.sh ca-certificates gnupg
grep -q '^timeout 5m apt-get .* update$' "$APT_LOG"
grep -q '^DEBIAN_FRONTEND=noninteractive timeout 10m apt-get .* install -y ca-certificates gnupg$' "$APT_LOG"
for option in Acquire::Retries=3 Acquire::http::Timeout=30 Acquire::https::Timeout=30; do
  [[ $(grep -Fc "$option" "$APT_LOG") == 2 ]]
done

: > "$APT_LOG"
status=0
FAIL_UPDATE=1 ./.github/scripts/install-apt-packages.sh nuget || status=$?
[[ "$status" == 124 && $(wc -l < "$APT_LOG") -eq 1 ]]
