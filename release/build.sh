#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 1 ] || [ "$#" -gt 2 ]; then
  echo "usage: release/build.sh VERSION [OUTDIR]" >&2
  exit 2
fi

version="${1#v}"
outdir="${2:-dist}"

case "$version" in
  ""|*[!A-Za-z0-9.+_-]*)
    echo "invalid release version: ${version:-<empty>}" >&2
    exit 2
    ;;
esac

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

mkdir -p "$outdir"
outdir="$(cd "$outdir" && pwd)"
rm -f "$outdir"/ttybeam_*.tar.gz "$outdir/SHA256SUMS"

targets=(
  # The PTY layer uses Unix signals; Windows users run the linux build via WSL.
  darwin/amd64
  darwin/arm64
  linux/amd64
  linux/arm64
)

stage="$(mktemp -d "${TMPDIR:-/tmp}/ttybeam-release.XXXXXX")"
trap 'rm -rf "$stage"' EXIT INT TERM

for target in "${targets[@]}"; do
  goos="${target%/*}"
  goarch="${target#*/}"
  name="ttybeam_${version}_${goos}_${goarch}"
  package_dir="$stage/$name"

  mkdir -p "$package_dir"
  echo "Building $name"
  GOOS="$goos" GOARCH="$goarch" CGO_ENABLED=0 go build \
    -buildvcs=false \
    -trimpath \
    -ldflags="-s -w -X github.com/tigerroarm/ttybeam/internal/cli.Version=${version}" \
    -o "$package_dir/ttybeam" ./cmd/ttybeam

  cp LICENSE SECURITY.md install.sh "$package_dir/"
  tar -C "$package_dir" -czf "$outdir/${name}.tar.gz" \
    ttybeam LICENSE SECURITY.md install.sh
done

(
  cd "$outdir"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum ./*.tar.gz | sed 's#  \./#  #' > SHA256SUMS
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 ./*.tar.gz | sed 's#  \./#  #' > SHA256SUMS
  else
    echo "sha256sum or shasum is required" >&2
    exit 1
  fi
)

echo "Release assets written to $outdir"
