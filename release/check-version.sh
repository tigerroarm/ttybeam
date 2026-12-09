#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -ne 1 ]; then
  echo "usage: release/check-version.sh VERSION" >&2
  exit 2
fi

version="${1#v}"

case "$version" in
  ""|*[!A-Za-z0-9.+_-]*)
    echo "invalid release version: ${version:-<empty>}" >&2
    exit 2
    ;;
esac

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

fail() {
  echo "version mismatch: $1" >&2
  exit 1
}

read_value() {
  local pattern="$1"
  local file="$2"
  sed -n "$pattern" "$file" | sed -n '1p'
}

go_version="$(read_value 's/^var Version = "\([^"]*\)"/\1/p' internal/cli/cli.go)"
site_version="$(read_value 's/^[[:space:]]*"version": "\([^"]*\)",/\1/p' site/package.json)"
site_lock_version="$(read_value 's/^[[:space:]]*"version": "\([^"]*\)",/\1/p' site/package-lock.json)"
relay_version="$(read_value 's/^[[:space:]]*"version": "\([^"]*\)",/\1/p' relay/package.json)"
relay_lock_version="$(read_value 's/^[[:space:]]*"version": "\([^"]*\)",/\1/p' relay/package-lock.json)"
wire_version="$(read_value 's/^export const RELAY_VERSION = "\([^"]*\)";/\1/p' relay/src/protocol.ts)"

for pair in \
  "internal/cli/cli.go:$go_version" \
  "site/package.json:$site_version" \
  "site/package-lock.json:$site_lock_version" \
  "relay/package.json:$relay_version" \
  "relay/package-lock.json:$relay_lock_version" \
  "relay/src/protocol.ts:$wire_version"
do
  file="${pair%%:*}"
  found="${pair#*:}"
  [ "$found" = "$version" ] \
    || fail "$file has '${found:-<missing>}', expected '$version'"
done

grep -Fq "## [$version]" CHANGELOG.md \
  || fail "CHANGELOG.md has no '## [$version]' section"

echo "Release metadata matches v$version"
