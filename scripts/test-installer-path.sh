#!/bin/sh
# Exercise the release installer without network calls or user shell changes.
set -eu
root="$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT INT TERM
mkdir -p "$tmp/fixture" "$tmp/old" "$tmp/new" "$tmp/tools"
case "$(uname -s)" in Darwin) os=darwin;; Linux) os=linux;; *) exit 1;; esac
case "$(uname -m)" in x86_64|amd64) arch=amd64;; arm64|aarch64) arch=arm64;; *) exit 1;; esac
archive="ttybeam_0.3.4_${os}_${arch}.tar.gz"
printf '%s\n' '#!/bin/sh' 'echo TTYBeam 0.3.4' > "$tmp/fixture/ttybeam"
chmod +x "$tmp/fixture/ttybeam"
tar -czf "$tmp/fixture/$archive" -C "$tmp/fixture" ttybeam
(cd "$tmp/fixture"; if command -v sha256sum >/dev/null; then sha256sum "$archive"; else shasum -a 256 "$archive"; fi > SHA256SUMS)
cat > "$tmp/tools/curl" <<'MOCK'
#!/bin/sh
set -eu
file= out=
while [ "$#" -gt 0 ]; do
  case "$1" in
    https://github.com/tigerroarm/ttybeam/releases/download/v0.3.4/*) file="${1##*/}";;
    -o) shift; out="$1";;
  esac
  shift
done
test -n "$file" && test -n "$out"
cp "$FIXTURE/$file" "$out"
MOCK
chmod +x "$tmp/tools/curl"
printf '%s\n' '#!/bin/sh' 'echo OLD_BINARY_EXECUTED >&2; exit 97' > "$tmp/old/ttybeam"
chmod +x "$tmp/old/ttybeam"
run_install() {
  FIXTURE="$tmp/fixture" TTYBEAM_VERSION=0.3.4 TTYBEAM_INSTALL_DIR="$tmp/new" TTYBEAM_LANG=en \
    PATH="$tmp/tools:$1:/usr/bin:/bin" sh "$root/install.sh"
}
run_install "$tmp/old:$tmp/new" > "$tmp/shadow.log" 2>&1
grep -F "Warning: PATH resolves ttybeam to $tmp/old/ttybeam" "$tmp/shadow.log" >/dev/null
grep -F 'TTYBeam 0.3.4' "$tmp/shadow.log" >/dev/null
! grep -F OLD_BINARY_EXECUTED "$tmp/shadow.log"
run_install "$tmp/new:$tmp/old" > "$tmp/current.log" 2>&1
! grep -F 'Warning: PATH resolves' "$tmp/current.log"
ln -s "$tmp/new" "$tmp/alias"
run_install "$tmp/alias:$tmp/new" > "$tmp/alias.log" 2>&1
! grep -F 'Warning: PATH resolves' "$tmp/alias.log"
echo 'installer PATH regressions passed (shadowed, current, symlink)'
