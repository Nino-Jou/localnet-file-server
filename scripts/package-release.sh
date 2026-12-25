#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

VERSION="$(sed -n 's/^const Version = "\([^"]*\)"/\1/p' internal/version/version.go | head -n 1)"
if [ -z "$VERSION" ]; then
  echo "[ERROR] Failed to read Version from internal/version/version.go"
  exit 1
fi

OUT_DIR="$ROOT/dist/release"
STAGE_ROOT="$ROOT/dist/stage"
rm -rf "$OUT_DIR" "$STAGE_ROOT"
mkdir -p "$OUT_DIR"

TARGETS=(
  "windows-amd64"
  "linux-amd64"
  "linux-arm64"
  "darwin-amd64"
  "darwin-arm64"
)

for target in "${TARGETS[@]}"; do
  goos="${target%%-*}"
  goarch="${target#*-}"
  bin="file_server"
  if [ "$goos" = "windows" ]; then
    bin="file_server.exe"
  fi

  pkg="$STAGE_ROOT/$target/localnet-file-server"
  mkdir -p "$pkg/scripts"

  CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
    go build -trimpath -ldflags "-s -w" -o "$pkg/$bin" ./cmd/file-server

  cp configs/config.example.json "$pkg/config.json"
  cp LICENSE README.md README-CN.md "$pkg/"

  if [ "$goos" = "windows" ]; then
    cp scripts/install_service.bat scripts/uninstall_service.bat \
       scripts/install_scheduled_task.bat scripts/uninstall_scheduled_task.bat \
       "$pkg/scripts/"
    archive="$OUT_DIR/localnet-file-server-v${VERSION}-${target}.zip"
    python3 - "$archive" "$STAGE_ROOT/$target" <<'PY'
import os
import sys
import zipfile

archive, base = sys.argv[1], sys.argv[2]
with zipfile.ZipFile(archive, "w", zipfile.ZIP_DEFLATED) as zf:
    for root, _, files in os.walk(base):
        for name in files:
            full = os.path.join(root, name)
            zf.write(full, os.path.relpath(full, base))
PY
  else
    cp scripts/install_service.sh scripts/uninstall_service.sh "$pkg/scripts/"
    chmod +x "$pkg/$bin" "$pkg/scripts/install_service.sh" "$pkg/scripts/uninstall_service.sh"
    archive="$OUT_DIR/localnet-file-server-v${VERSION}-${target}.tar.gz"
    python3 - "$archive" "$STAGE_ROOT/$target" <<'PY'
import os
import sys
import tarfile

archive, stage = sys.argv[1], sys.argv[2]
base = os.path.join(stage, "localnet-file-server")
stage_parent = os.path.dirname(base)
with tarfile.open(archive, "w:gz") as tf:
    for root, dirs, files in os.walk(base):
        dirs.sort()
        files.sort()
        rel_dir = os.path.relpath(root, stage_parent)
        dir_info = tf.gettarinfo(root, arcname=rel_dir)
        dir_info.mode = 0o755
        tf.addfile(dir_info)
        for name in files:
            full = os.path.join(root, name)
            arcname = os.path.relpath(full, stage_parent)
            info = tf.gettarinfo(full, arcname=arcname)
            if name == "file_server" or name.endswith(".sh"):
                info.mode = 0o755
            else:
                info.mode = 0o644
            with open(full, "rb") as fh:
                tf.addfile(info, fh)
PY
  fi
  echo "Packaged $archive"
done

(
  cd "$OUT_DIR"
  sha256sum *.tar.gz *.zip > SHA256SUMS.txt
)

rm -rf "$STAGE_ROOT"
echo "Release packages are in: $OUT_DIR"
