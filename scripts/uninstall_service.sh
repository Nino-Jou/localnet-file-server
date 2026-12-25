#!/usr/bin/env bash
set -euo pipefail

OS_RAW="$(uname -s)"
case "$OS_RAW" in
  Linux)
    PLATFORM="linux"
    INSTALL_DIR="/opt/localnet-file-server"
    CONFIG_FILE="/etc/localnet-file-server/config.json"
    ;;
  Darwin)
    PLATFORM="darwin"
    INSTALL_DIR="/usr/local/opt/localnet-file-server"
    CONFIG_FILE="/usr/local/etc/localnet-file-server/config.json"
    ;;
  *)
    echo "[ERROR] Unsupported OS: $OS_RAW"
    exit 1
    ;;
esac

if [ "$(id -u)" -ne 0 ]; then
  echo "Requesting administrator privileges via sudo..."
  exec sudo bash "$0" "$@"
fi

if [ -x "$INSTALL_DIR/file_server" ]; then
  if [ -f "$CONFIG_FILE" ]; then
    "$INSTALL_DIR/file_server" uninstall --config "$CONFIG_FILE"
  else
    "$INSTALL_DIR/file_server" uninstall
  fi
  exit 0
fi

echo "[WARN] $INSTALL_DIR/file_server not found, using system fallback..."
if [ "$PLATFORM" = "linux" ]; then
  systemctl disable --now localnet-file-server.service >/dev/null 2>&1 || true
  rm -f /etc/systemd/system/localnet-file-server.service
  systemctl daemon-reload >/dev/null 2>&1 || true
else
  launchctl bootout system/com.localnet-file-server >/dev/null 2>&1 || true
  rm -f /Library/LaunchDaemons/com.localnet-file-server.plist
fi
echo "[OK] Service removed."
