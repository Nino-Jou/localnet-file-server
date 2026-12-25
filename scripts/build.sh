#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

ALL_TARGETS=(
  "windows-amd64"
  "linux-amd64"
  "linux-arm64"
  "darwin-amd64"
  "darwin-arm64"
)

host_os() {
  case "$(uname -s)" in
    Linux) echo "linux" ;;
    Darwin) echo "darwin" ;;
    *) echo "unsupported" ;;
  esac
}

host_arch() {
  case "$(uname -m)" in
    x86_64|amd64) echo "amd64" ;;
    aarch64|arm64) echo "arm64" ;;
    *) echo "unsupported" ;;
  esac
}

TARGETS=()
if [ "$#" -eq 0 ]; then
  TARGETS+=("$(host_os)-$(host_arch)")
else
  for arg in "$@"; do
    if [ "$arg" = "all" ]; then
      TARGETS+=("${ALL_TARGETS[@]}")
    else
      TARGETS+=("$arg")
    fi
  done
fi

is_supported() {
  local needle="$1"
  local item
  for item in "${ALL_TARGETS[@]}"; do
    if [ "$item" = "$needle" ]; then
      return 0
    fi
  done
  return 1
}

for target in "${TARGETS[@]}"; do
  if ! is_supported "$target"; then
    echo "[ERROR] Unknown target: $target"
    echo "Supported: all, ${ALL_TARGETS[*]}"
    exit 1
  fi

  goos="${target%%-*}"
  goarch="${target#*-}"
  out_dir="$ROOT/dist/$target"
  mkdir -p "$out_dir"

  bin="file_server"
  if [ "$goos" = "windows" ]; then
    bin="file_server.exe"
  fi
  out_bin="$out_dir/$bin"

  CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
    go build -trimpath -ldflags "-s -w" -o "$out_bin" ./cmd/file-server

  if [ ! -f "$out_dir/config.json" ]; then
    cp "$ROOT/configs/config.example.json" "$out_dir/config.json"
  fi
  if [ "$goos" != "windows" ]; then
    chmod +x "$out_bin"
  fi

  echo "Built $target:"
  echo "  Executable: $out_bin"
  echo "  Config:     $out_dir/config.json"
done
