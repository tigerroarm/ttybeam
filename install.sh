#!/bin/sh
set -eu

REPO="tigerroarm/ttybeam"
BIN="ttybeam"
INSTALL_DIR="${TTYBEAM_INSTALL_DIR:-${HOME}/.local/bin}"

say() {
  printf '%s\n' "$*"
}

die() {
  printf 'ttybeam install: %s\n' "$*" >&2
  exit 1
}

need() {
  command -v "$1" >/dev/null 2>&1 || die "缺少命令：$1"
}

case "$(uname -s)" in
  Darwin) os="darwin" ;;
  Linux) os="linux" ;;
  *) die "目前支持 macOS 和 Linux；Windows 请使用 WSL" ;;
esac

case "$(uname -m)" in
  x86_64|amd64) arch="amd64" ;;
  arm64|aarch64) arch="arm64" ;;
  *) die "不支持的架构：$(uname -m)" ;;
esac

need curl
need tar

version="${TTYBEAM_VERSION:-}"
if [ -z "$version" ]; then
  version="$(curl -fsSLI -o /dev/null -w '%{url_effective}' \
    "https://github.com/${REPO}/releases/latest" 2>/dev/null \
    | sed -n 's#.*/releases/tag/v\{0,1\}\([^/?#]*\).*#\1#p' \
    | sed -n '1p')"
  if [ -z "$version" ]; then
    version="$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" \
      | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"v\{0,1\}\([^"]*\)".*/\1/p' \
      | sed -n '1p')"
  fi
fi
[ -n "$version" ] || die "无法确定最新版本；可设置 TTYBEAM_VERSION=0.1.0"

archive="${BIN}_${version}_${os}_${arch}.tar.gz"
base="https://github.com/${REPO}/releases/download/v${version}"
tmp="$(mktemp -d "${TMPDIR:-/tmp}/ttybeam.XXXXXX")"
trap 'rm -rf "$tmp"' EXIT INT TERM

say "下载 TTYBeam v${version} (${os}/${arch})…"
curl -fL --retry 3 --connect-timeout 15 "${base}/${archive}" -o "${tmp}/${archive}"
curl -fL --retry 3 --connect-timeout 15 "${base}/SHA256SUMS" -o "${tmp}/SHA256SUMS"

expected="$(awk -v file="$archive" '$2 == file { print $1 }' "${tmp}/SHA256SUMS")"
[ -n "$expected" ] || die "SHA256SUMS 中没有 ${archive}"

if command -v sha256sum >/dev/null 2>&1; then
  actual="$(sha256sum "${tmp}/${archive}" | awk '{print $1}')"
elif command -v shasum >/dev/null 2>&1; then
  actual="$(shasum -a 256 "${tmp}/${archive}" | awk '{print $1}')"
else
  die "需要 sha256sum 或 shasum 校验下载"
fi

[ "$actual" = "$expected" ] || die "SHA-256 校验失败"

mkdir -p "$tmp/unpack" "$INSTALL_DIR"
tar -xzf "${tmp}/${archive}" -C "${tmp}/unpack"
[ -f "${tmp}/unpack/${BIN}" ] || die "压缩包中没有 ${BIN}"
install -m 0755 "${tmp}/unpack/${BIN}" "${INSTALL_DIR}/${BIN}" 2>/dev/null \
  || { cp "${tmp}/unpack/${BIN}" "${INSTALL_DIR}/${BIN}"; chmod 0755 "${INSTALL_DIR}/${BIN}"; }

say ""
say "已安装到 ${INSTALL_DIR}/${BIN}"
case ":${PATH}:" in
  *":${INSTALL_DIR}:"*) ;;
  *)
    say ""
    say "把下面一行加入 shell 配置后重开终端："
    say "  export PATH=\"${INSTALL_DIR}:\$PATH\""
    ;;
esac
say ""
"${INSTALL_DIR}/${BIN}" --version
say ""
say "开始分享（默认只读）：  ttybeam share"
say "需要远端协作：          ttybeam share --writable"
