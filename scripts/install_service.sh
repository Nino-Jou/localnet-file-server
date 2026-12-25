#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

OS_RAW="$(uname -s)"
case "$OS_RAW" in
  Linux)
    PLATFORM="linux"
    INSTALL_DIR="/opt/localnet-file-server"
    CONFIG_DIR="/etc/localnet-file-server"
    ;;
  Darwin)
    PLATFORM="darwin"
    INSTALL_DIR="/usr/local/opt/localnet-file-server"
    CONFIG_DIR="/usr/local/etc/localnet-file-server"
    ;;
  *)
    echo "[ERROR] Unsupported OS: $OS_RAW"
    exit 1
    ;;
esac

ARCH_RAW="$(uname -m)"
case "$ARCH_RAW" in
  x86_64|amd64)
    ARCH="amd64"
    ;;
  aarch64|arm64)
    ARCH="arm64"
    ;;
  *)
    echo "[ERROR] Unsupported architecture: $ARCH_RAW"
    exit 1
    ;;
esac

if [ "$(id -u)" -ne 0 ]; then
  echo "Requesting administrator privileges via sudo..."
  exec sudo bash "$0" "$@"
fi

if [ -x "$ROOT/file_server" ]; then
  SRC_DIR="$ROOT"
else
  SRC_DIR="$ROOT/dist/${PLATFORM}-${ARCH}"
fi

if [ ! -x "$SRC_DIR/file_server" ]; then
  echo "[ERROR] Executable not found: $SRC_DIR/file_server"
  echo "Please build first (dist/${PLATFORM}-${ARCH}/file_server) or use a release package."
  exit 1
fi

CONFIG_FILE="$CONFIG_DIR/config.json"

echo "Deploying LocalNet File Server to $INSTALL_DIR ..."
install -d -m 0755 "$INSTALL_DIR"
install -m 0755 "$SRC_DIR/file_server" "$INSTALL_DIR/file_server"
install -d -m 0755 "$CONFIG_DIR"

if [ ! -f "$CONFIG_FILE" ]; then
  if [ -f "$SRC_DIR/config.json" ]; then
    install -m 0644 "$SRC_DIR/config.json" "$CONFIG_FILE"
  elif [ -f "$ROOT/config.json" ]; then
    install -m 0644 "$ROOT/config.json" "$CONFIG_FILE"
  elif [ -f "$ROOT/configs/config.example.json" ]; then
    install -m 0644 "$ROOT/configs/config.example.json" "$CONFIG_FILE"
  else
    echo "[ERROR] Config template not found."
    exit 1
  fi
  echo "Config created: $CONFIG_FILE"
else
  echo "Existing config kept: $CONFIG_FILE"
fi

"$INSTALL_DIR/file_server" install --config "$CONFIG_FILE"
