#!/bin/sh
set -eu

REPO="tigerroarm/ttybeam"
BIN="ttybeam"
INSTALL_DIR="${TTYBEAM_INSTALL_DIR:-${HOME}/.local/bin}"
locale="${TTYBEAM_LANG:-${LC_ALL:-${LC_MESSAGES:-${LANG:-}}}}"
case "$locale" in
  [zZ][hH]*) language="zh" ;;
  *) language="en" ;;
esac

say() {
  printf '%s\n' "$*"
}

msg() {
  if [ "$language" = "zh" ]; then
    printf '%s' "$2"
  else
    printf '%s' "$1"
  fi
}

die() {
  printf 'ttybeam install: %s\n' "$(msg "$1" "$2")" >&2
  exit 1
}

need() {
  command -v "$1" >/dev/null 2>&1 \
    || die "missing required command: $1" "缺少命令：$1"
}

case "$(uname -s)" in
  Darwin) os="darwin" ;;
  Linux) os="linux" ;;
  *)
    die "TTYBeam supports macOS and Linux; use WSL on Windows" \
      "目前支持 macOS 和 Linux；Windows 请使用 WSL"
    ;;
esac

case "$(uname -m)" in
  x86_64|amd64) arch="amd64" ;;
  arm64|aarch64) arch="arm64" ;;
  *) die "unsupported architecture: $(uname -m)" "不支持的架构：$(uname -m)" ;;
esac

need curl
need tar

version="${TTYBEAM_VERSION:-}"
if [ -z "$version" ]; then
  version="$(curl -fsSLI --proto '=https' --proto-redir '=https' --tlsv1.2 \
    --connect-timeout 15 --max-time 30 -o /dev/null -w '%{url_effective}' \
    "https://github.com/${REPO}/releases/latest" 2>/dev/null \
    | sed -n 's#.*/releases/tag/v\{0,1\}\([^/?#]*\).*#\1#p' \
    | sed -n '1p')"
  if [ -z "$version" ]; then
    version="$(curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 \
      --connect-timeout 15 --max-time 30 \
      "https://api.github.com/repos/${REPO}/releases/latest" \
      | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"v\{0,1\}\([^"]*\)".*/\1/p' \
      | sed -n '1p')"
  fi
fi
version="${version#v}"
[ -n "$version" ] \
  || die "could not determine the latest version; set TTYBEAM_VERSION to the release you want" \
    "无法确定最新版本；可设置 TTYBEAM_VERSION 为需要的版本"

archive="${BIN}_${version}_${os}_${arch}.tar.gz"
base="https://github.com/${REPO}/releases/download/v${version}"
tmp="$(mktemp -d "${TMPDIR:-/tmp}/ttybeam.XXXXXX")"
trap 'rm -rf "$tmp"' EXIT INT TERM

say "$(msg "Downloading TTYBeam v${version} (${os}/${arch})…" "下载 TTYBeam v${version} (${os}/${arch})…")"
curl -fL --proto '=https' --proto-redir '=https' --tlsv1.2 \
  --retry 3 --connect-timeout 15 "${base}/${archive}" -o "${tmp}/${archive}"
curl -fL --proto '=https' --proto-redir '=https' --tlsv1.2 \
  --retry 3 --connect-timeout 15 "${base}/SHA256SUMS" -o "${tmp}/SHA256SUMS"

expected="$(awk -v file="$archive" '$2 == file { print $1 }' "${tmp}/SHA256SUMS")"
[ -n "$expected" ] \
  || die "SHA256SUMS does not contain ${archive}" \
    "SHA256SUMS 中没有 ${archive}"

if command -v sha256sum >/dev/null 2>&1; then
  actual="$(sha256sum "${tmp}/${archive}" | awk '{print $1}')"
elif command -v shasum >/dev/null 2>&1; then
  actual="$(shasum -a 256 "${tmp}/${archive}" | awk '{print $1}')"
else
  die "sha256sum or shasum is required to verify the download" \
    "需要 sha256sum 或 shasum 校验下载"
fi

[ "$actual" = "$expected" ] \
  || die "SHA-256 verification failed" "SHA-256 校验失败"

mkdir -p "$tmp/unpack" "$INSTALL_DIR"
tar -xzf "${tmp}/${archive}" -C "${tmp}/unpack"
[ -f "${tmp}/unpack/${BIN}" ] \
  || die "the archive does not contain ${BIN}" "压缩包中没有 ${BIN}"
install -m 0755 "${tmp}/unpack/${BIN}" "${INSTALL_DIR}/${BIN}" 2>/dev/null \
  || { cp "${tmp}/unpack/${BIN}" "${INSTALL_DIR}/${BIN}"; chmod 0755 "${INSTALL_DIR}/${BIN}"; }

say ""
say "$(msg "Installed to ${INSTALL_DIR}/${BIN}" "已安装到 ${INSTALL_DIR}/${BIN}")"
case ":${PATH}:" in
  *":${INSTALL_DIR}:"*) ;;
  *)
    say ""
    say "$(msg "Add this line to your shell config, then open a new terminal:" \
      "把下面一行加入 shell 配置后重开终端：")"
    say "  export PATH=\"${INSTALL_DIR}:\$PATH\""
    ;;
esac
say ""
"${INSTALL_DIR}/${BIN}" --version
resolved="$(command -v "$BIN" 2>/dev/null || true)"
# A successful install is not necessarily the executable the shell will choose.
# Do not execute the other path or change shell startup files automatically.
if [ -n "$resolved" ] && ! [ "$resolved" -ef "${INSTALL_DIR}/${BIN}" ]; then
  say ""
  say "$(msg "Warning: PATH resolves ttybeam to ${resolved}, not the newly installed copy." \
    "注意：当前 PATH 找到的是 ${resolved}，不是刚安装的程序。")"
  say "$(msg "Put ${INSTALL_DIR} before that directory on PATH, or run the new binary by its full path; then check ttybeam --version." \
    "把 ${INSTALL_DIR} 放到 PATH 里那个目录前面，或直接运行新程序的完整路径；再检查 ttybeam --version。")"
fi
say ""
say "$(msg "Start a writable share: ttybeam share" "开始分享（默认可操作）：  ttybeam share")"
say "$(msg "Watch-only share:       ttybeam share --read-only" "只让对方查看：            ttybeam share --read-only")"
