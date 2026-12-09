#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 1 ] || [ "$#" -gt 2 ]; then
  echo "usage: release/verify.sh VERSION [DIST_DIR]" >&2
  exit 2
fi

version="${1#v}"
dist="${2:-dist}"

case "$version" in
  ""|*[!A-Za-z0-9.+_-]*)
    echo "invalid release version: ${version:-<empty>}" >&2
    exit 2
    ;;
esac

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"
dist="$(cd "$dist" && pwd)"

targets=(
  darwin/amd64
  darwin/arm64
  linux/amd64
  linux/arm64
)

sha256_of() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    echo "sha256sum or shasum is required" >&2
    return 1
  fi
}

tmp="$(mktemp -d "${TMPDIR:-/tmp}/ttybeam-verify.XXXXXX")"
trap 'rm -rf "$tmp"' EXIT INT TERM

if [ ! -f "$dist/SHA256SUMS" ]; then
  echo "missing $dist/SHA256SUMS" >&2
  exit 1
fi

sum_lines="$(wc -l < "$dist/SHA256SUMS" | tr -d ' ')"
if [ "$sum_lines" -ne "${#targets[@]}" ]; then
  echo "SHA256SUMS has $sum_lines entries; expected ${#targets[@]}" >&2
  exit 1
fi

expected_files="$(
  printf '%s\n' LICENSE SECURITY.md install.sh ttybeam | LC_ALL=C sort
)"

for target in "${targets[@]}"; do
  goos="${target%/*}"
  goarch="${target#*/}"
  archive="ttybeam_${version}_${goos}_${goarch}.tar.gz"
  archive_path="$dist/$archive"

  if [ ! -f "$archive_path" ]; then
    echo "missing $archive" >&2
    exit 1
  fi

  expected="$(awk -v file="$archive" '$2 == file { print $1 }' "$dist/SHA256SUMS")"
  if [ -z "$expected" ]; then
    echo "SHA256SUMS has no entry for $archive" >&2
    exit 1
  fi

  actual="$(sha256_of "$archive_path")"
  if [ "$actual" != "$expected" ]; then
    echo "checksum mismatch for $archive" >&2
    exit 1
  fi

  if tar -tzf "$archive_path" | grep -E '(^/|(^|/)\.\.(/|$))' >/dev/null; then
    echo "$archive contains an unsafe path" >&2
    exit 1
  fi

  actual_files="$(
    tar -tzf "$archive_path" \
      | sed 's#^\./##' \
      | LC_ALL=C sort
  )"
  if [ "$actual_files" != "$expected_files" ]; then
    echo "$archive has unexpected contents:" >&2
    printf '%s\n' "$actual_files" >&2
    exit 1
  fi

  echo "Verified $archive"
done

host_os="$(uname -s)"
case "$host_os" in
  Darwin) host_os="darwin" ;;
  Linux) host_os="linux" ;;
  *) host_os="" ;;
esac

host_arch="$(uname -m)"
case "$host_arch" in
  x86_64|amd64) host_arch="amd64" ;;
  arm64|aarch64) host_arch="arm64" ;;
  *) host_arch="" ;;
esac

if [ -n "$host_os" ] && [ -n "$host_arch" ]; then
  native_archive="ttybeam_${version}_${host_os}_${host_arch}.tar.gz"
  if [ -f "$dist/$native_archive" ]; then
    mkdir -p "$tmp/native"
    tar -xzf "$dist/$native_archive" -C "$tmp/native"
    actual_version="$("$tmp/native/ttybeam" --version)"
    expected_version="TTYBeam $version"
    if [ "$actual_version" != "$expected_version" ]; then
      echo "version mismatch: got '$actual_version', want '$expected_version'" >&2
      exit 1
    fi
    echo "Verified native binary reports $expected_version"
  fi
fi

echo "All release assets passed verification"
