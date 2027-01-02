#!/usr/bin/env bash
# Download/cache the official ReportPortal goRP CLI release binary.
set -euo pipefail

VERSION="${GORP_VERSION:-v5.3.0}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
BIN_DIR="$ROOT/.tools"
BIN="$BIN_DIR/gorp"
VERSION_FILE="$BIN_DIR/.gorp-version"

if [ -x "$BIN" ] && [ -f "$VERSION_FILE" ] && [ "$(cat "$VERSION_FILE")" = "$VERSION" ]; then
  echo "$BIN"
  exit 0
fi

os="$(uname -s)"
arch="$(uname -m)"
case "$os" in
  Linux) platform_os="Linux" ;;
  Darwin) platform_os="Darwin" ;;
  *) echo "unsupported OS: $os" >&2; exit 1 ;;
esac
case "$arch" in
  x86_64|amd64) platform_arch="x86_64" ;;
  arm64|aarch64) platform_arch="arm64" ;;
  *) echo "unsupported arch: $arch" >&2; exit 1 ;;
esac

url="https://github.com/reportportal/goRP/releases/download/${VERSION}/goRP_${platform_os}_${platform_arch}.tar.gz"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$BIN_DIR"
echo "[reportportal] downloading goRP ${VERSION} (${platform_os}_${platform_arch})" >&2
curl -fsSL --retry 3 --max-time 120 "$url" -o "$tmp/gorp.tar.gz"
tar -xzf "$tmp/gorp.tar.gz" -C "$tmp"
if [ ! -f "$tmp/gorp" ]; then
  echo "goRP archive did not contain gorp binary" >&2
  exit 1
fi
install -m 0755 "$tmp/gorp" "$BIN"
echo "$VERSION" > "$VERSION_FILE"
echo "$BIN"
