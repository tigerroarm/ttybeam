#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 1 ] || [ "$#" -gt 2 ]; then
  echo "usage: release/homebrew.sh VERSION [DIST_DIR]" >&2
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
sums="$dist/SHA256SUMS"

if [ ! -f "$sums" ]; then
  echo "missing $sums" >&2
  exit 1
fi

checksum() {
  local archive="$1"
  local value
  value="$(awk -v file="$archive" '$2 == file { print $1 }' "$sums")"
  if [[ ! "$value" =~ ^[0-9a-f]{64}$ ]]; then
    echo "missing or invalid checksum for $archive" >&2
    exit 1
  fi
  printf '%s' "$value"
}

darwin_amd64="$(checksum "ttybeam_${version}_darwin_amd64.tar.gz")"
darwin_arm64="$(checksum "ttybeam_${version}_darwin_arm64.tar.gz")"
linux_amd64="$(checksum "ttybeam_${version}_linux_amd64.tar.gz")"
linux_arm64="$(checksum "ttybeam_${version}_linux_arm64.tar.gz")"

cat <<EOF
class Ttybeam < Formula
  desc "Remote terminal workspace in the browser"
  homepage "https://ttybeam.pages.dev"
  license "Apache-2.0"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/tigerroarm/ttybeam/releases/download/v${version}/ttybeam_${version}_darwin_arm64.tar.gz"
      sha256 "${darwin_arm64}"
    else
      url "https://github.com/tigerroarm/ttybeam/releases/download/v${version}/ttybeam_${version}_darwin_amd64.tar.gz"
      sha256 "${darwin_amd64}"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/tigerroarm/ttybeam/releases/download/v${version}/ttybeam_${version}_linux_arm64.tar.gz"
      sha256 "${linux_arm64}"
    else
      url "https://github.com/tigerroarm/ttybeam/releases/download/v${version}/ttybeam_${version}_linux_amd64.tar.gz"
      sha256 "${linux_amd64}"
    end
  end

  def install
    bin.install "ttybeam"
  end

  test do
    assert_match "TTYBeam ${version}", shell_output("#{bin}/ttybeam --version")
  end
end
EOF
