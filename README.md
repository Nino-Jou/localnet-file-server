# LocalNet File Server

English | [简体中文](README-CN.md)

An HTTP file service for **upload / download / listing / file management** (no delete), listening on port **54000** by default. It runs on Windows, Linux, and macOS. When no configuration file is present, files are stored in the **`files`** directory next to the executable.

Main features:
- Web UI: upload (drag and drop), download, browse subdirectories
- **File management**: create folders, rename, move to other directories
- **List sorting**: sort by name / size / modified time, toggle ascending/descending; **Chinese names are sorted by pinyin**
- **Scan / share**: use the QR code in the top-right corner to open the service (phones on the same LAN can open it directly in a browser); each file can share a link or a QR code
- **Responsive layout**: table view on desktop, card list + sorting controls on mobile
- **Shared clipboard**: text and images (PNG / JPEG / GIF / WebP / HEIC / HEIF) shared across LAN devices, with polling sync, delete and clear
- **Create from clipboard**: the **New** dropdown in the file view can create a file in the current directory from pasted local content or an existing shared clipboard item
- **Cross-platform autostart**:
  - Windows: native Windows Service (recommended) or Scheduled Task
  - Linux: systemd service (only systemd is supported)
  - macOS: LaunchDaemon

---

## Project Structure

```text
file_server/
├─ cmd/
│  └─ file-server/
│     └─ main.go                  # Program entry
├─ internal/
│  ├─ app/
│  │  ├─ app.go                   # CLI parsing, config loading, server lifecycle
│  │  └─ signal.go                # Console interrupt handling
│  ├─ clipboard/
│  │  ├─ detect.go                # Image magic-byte detection (PNG/JPEG/GIF/WebP/HEIC/HEIF)
│  │  └─ store.go                 # Clipboard records, blobs, TTL, quota, persistence
│  ├─ config/
│  │  └─ config.go                # Config struct, defaults, load/save
│  ├─ platform/
│  │  ├─ platform.go              # Shared installer options
│  │  ├─ exec.go                  # Command helper
│  │  ├─ install_windows.go       # Windows service install/uninstall
│  │  ├─ service_windows.go       # Windows service callback
│  │  ├─ install_linux.go         # systemd unit generation/install
│  │  ├─ install_darwin.go        # LaunchDaemon plist generation/install
│  │  ├─ service_unix.go          # Unix service-mode stubs
│  │  └─ unix_common.go           # Unix helpers
│  ├─ server/
│  │  ├─ server.go                # Server definition, routes, path resolution
│  │  ├─ browse.go                # Index page, list, download
│  │  ├─ manage.go                # Upload, mkdir, rename, move
│  │  ├─ clipboard.go             # Clipboard API and create-file-from-clipboard
│  │  ├─ names.go                 # Platform-aware file name validation
│  │  └─ share.go                 # Share URL, QR code, service info
│  ├─ version/
│  │  └─ version.go               # Version and app name constants
│  └─ web/
│     ├─ embed.go                 # go:embed entry
│     └─ index.html               # Front-end single page (no external deps)
├─ configs/
│  └─ config.example.json         # Config template
├─ scripts/
│  ├─ build.sh                    # Unix build script
│  ├─ package-release.sh          # Build release archives for all platforms
│  ├─ install_service.bat         # Windows service install (auto-elevate)
│  ├─ uninstall_service.bat       # Windows service uninstall
│  ├─ install_scheduled_task.bat  # Windows scheduled task install (auto-elevate)
│  ├─ uninstall_scheduled_task.bat
│  ├─ install_service.sh          # Linux systemd / macOS LaunchDaemon install
│  └─ uninstall_service.sh        # Linux systemd / macOS LaunchDaemon uninstall
├─ .github/workflows/
│  ├─ ci.yml                      # Tests and cross-platform build checks
│  └─ release.yml                 # Tag-driven automatic release
├─ build.ps1                      # Windows build script
├─ dist/                          # Local build output (not version controlled)
├─ data/                          # Runtime data (clipboard, not version controlled)
├─ go.mod / go.sum
├─ .gitignore
├─ README.md                      # English documentation (default)
└─ README-CN.md                   # Chinese documentation
```

---

## Configuration

### Config file lookup order

1. `--config <path>` command-line option
2. `LOCALNET_FS_CONFIG` environment variable
3. `config.json` in the executable's directory

The program uses the **directory containing the executable** as its working directory.

### Defaults and missing-config behavior

| Scenario | Behavior |
|----------|----------|
| No config path specified, `config.json` exists next to the exe | Load it |
| No config path specified, `config.json` is missing next to the exe | Start with defaults, no error, no file is written |
| `--config` / `LOCALNET_FS_CONFIG` is specified but the file does not exist | Fail to start with an error |
| Config exists but `root_dir` is empty | Use the default `files` directory next to the exe |

Default settings:

- `port`: `54000`
- `root_dir`: `files` (resolved relative to the executable's directory)
- `data_dir`: `data` (resolved relative to the executable's directory)
- `max_upload_gb`: `10`

Relative `root_dir` and `data_dir` values are always resolved against the executable's directory; absolute paths are also supported.

### config.json

```json
{
  "port": "54000",
  "root_dir": "files",
  "data_dir": "data",
  "max_upload_gb": 10,
  "public_url": "",
  "service_name": "GoFileServer",
  "service_display_name": "Go File Server",
  "service_description": "HTTP file server for upload / download / list (port 54000)."
}
```

- `port`: listening port (default 54000)
- `root_dir`: file root directory, relative to the executable's directory (default `files`), or an absolute path
- `data_dir`: application data directory for clipboard persistence (default `data`), relative to the executable's directory or an absolute path
- `max_upload_gb`: maximum size per upload (GB)
- `public_url`: **external access URL** (used for scan/share QR codes and share links), e.g. `http://192.168.1.10:54000`. If empty, it is derived automatically: use the request Host when accessed from phone/LAN, otherwise use the local LAN IP + port
- `service_name` / `service_display_name` / `service_description`: used when registering the Windows service. On Linux the unit is fixed as `localnet-file-server`; on macOS the label is fixed as `com.localnet-file-server`

Restart the service/task after changing the configuration.

---

## Build

Requires Go to be installed (`go` available in `PATH`). All dependencies are pure Go, so `CGO_ENABLED=0` cross-compilation works.

### Windows

```powershell
powershell -ExecutionPolicy Bypass -File .\build.ps1
```

Default target is `windows-amd64`, output:

```text
dist/
└─ windows-amd64/
   ├─ file_server.exe
   └─ config.json
```

Build other or all targets:

```powershell
powershell -ExecutionPolicy Bypass -File .\build.ps1 -Targets all
powershell -ExecutionPolicy Bypass -File .\build.ps1 -Targets linux-amd64,darwin-arm64
```

### Linux / macOS

```bash
bash scripts/build.sh
bash scripts/build.sh all
bash scripts/build.sh linux-amd64 darwin-arm64
```

Supported targets: `windows-amd64`, `linux-amd64`, `linux-arm64`, `darwin-amd64`, `darwin-arm64`.

### Build release archives locally

```bash
bash scripts/package-release.sh
```

This creates packages and `SHA256SUMS.txt` under `dist/release/`.

---

## Usage

### 1) Console / debug run

Windows:

```bat
dist\windows-amd64\file_server.exe console
```

Linux / macOS:

```bash
./dist/linux-amd64/file_server console
```

Use a custom config file:

```bash
file_server console --config /path/to/config.json
```

Open <http://127.0.0.1:54000/> in a browser to use the web UI.

### Shared clipboard and create from clipboard

- Top navigation switches between **Files** and **Clipboard**.
- The Clipboard page accepts pasted text and images, shows recent items from all LAN devices, and supports copy / delete / clear all. Items are saved under `data/clipboard/` with a default retention of 100 items / 7 days / 200 MB total images (text limit 64 KB, image limit 20 MB).
- In the Files view, the top **New** button opens a dropdown:
  - **New Folder**: unchanged behavior
  - **Create from Clipboard**: paste local text/image or pick an existing shared clipboard item, optionally enter a file name, and create a file in the current directory.
- Default file names are `CB_<Unix seconds>.<ext>`. Text files default to `.txt`; images automatically use the detected extension (`.png`, `.jpg`, `.gif`, `.webp`, `.heic`, `.heif`). A manually entered name without an extension gets the detected extension appended; conflicting names return a conflict error instead of overwriting.
- Image format is detected from the pasted bytes by magic number, not fixed to JPEG. Browsers may convert iPhone HEIC photos to JPEG/PNG before pasting; the actual received format is used. HEIC/HEIF files are stored as-is and preview may fall back to open/download if the browser cannot display them.
- Over plain HTTP LAN, browser clipboard APIs may be unavailable; the page uses user paste events and copy fallbacks (manual copy dialog / open image) as described above.

### 2) Windows service (recommended, starts at boot)

**Double-click `scripts\install_service.bat`** and click "Yes" on the UAC prompt.

- Deployed to `C:\Program Files\GoFileService\`
- Default file directory: `C:\Program Files\GoFileService\files\`
- Service name: `GoFileServer`

Manual commands as administrator:

```bat
"C:\Program Files\GoFileService\file_server.exe" install
"C:\Program Files\GoFileService\file_server.exe" uninstall
```

Check status: `sc query GoFileServer`.

### 3) Windows scheduled task (alternative)

**Double-click `scripts\install_scheduled_task.bat`** (auto-elevates and deploys to `C:\Program Files\GoFileService\`). It starts at user logon.

Uninstall with `scripts\uninstall_scheduled_task.bat`.

### 4) Linux systemd service

Releases build the binary for Linux; the script deploys and registers it automatically:

```bash
chmod +x scripts/install_service.sh scripts/uninstall_service.sh
sudo ./scripts/install_service.sh
```

What the installer does:

- Deploys binary to `/opt/localnet-file-server/file_server`
- Creates config at `/etc/localnet-file-server/config.json` if missing (existing config is preserved)
- Creates a system user `localnet-file-server`
- Creates the default file directory `/opt/localnet-file-server/files/` and grants ownership to the service user
- Writes `/etc/systemd/system/localnet-file-server.service`
- Runs `systemctl daemon-reload`, `systemctl enable`, and `systemctl restart`
- Logs go to journald: `journalctl -u localnet-file-server`

Check status: `systemctl status localnet-file-server`.

Manual install/uninstall from the deployed binary:

```bash
sudo /opt/localnet-file-server/file_server install --config /etc/localnet-file-server/config.json
sudo /opt/localnet-file-server/file_server uninstall --config /etc/localnet-file-server/config.json
```

Uninstall script:

```bash
sudo ./scripts/uninstall_service.sh
```

Uninstalling removes the systemd unit but keeps configuration and data files.

### 5) macOS LaunchDaemon

```bash
chmod +x scripts/install_service.sh scripts/uninstall_service.sh
sudo ./scripts/install_service.sh
```

What the installer does:

- Deploys binary to `/usr/local/opt/localnet-file-server/file_server`
- Creates config at `/usr/local/etc/localnet-file-server/config.json` if missing (existing config is preserved)
- Default file directory: `/usr/local/opt/localnet-file-server/files/`
- Writes `/Library/LaunchDaemons/com.localnet-file-server.plist` with `RunAtLoad` and `KeepAlive`
- Loads it with `launchctl bootstrap system`
- Logs go to `/Library/Logs/LocalNetFileServer/`

Check status: `launchctl print system/com.localnet-file-server`.

Manual install/uninstall from the deployed binary:

```bash
sudo /usr/local/opt/localnet-file-server/file_server install --config /usr/local/etc/localnet-file-server/config.json
sudo /usr/local/opt/localnet-file-server/file_server uninstall --config /usr/local/etc/localnet-file-server/config.json
```

Uninstall script:

```bash
sudo ./scripts/uninstall_service.sh
```

Uninstalling removes the LaunchDaemon but keeps configuration and data files. On macOS, unsigned binaries downloaded from the internet may be blocked by Gatekeeper; remove the quarantine attribute if needed:

```bash
xattr -d com.apple.quarantine ./file_server
```

### Shared installer commands

All platforms use the same CLI commands:

```text
file_server [console|run] [--config PATH]
file_server install [--config PATH]
file_server uninstall [--config PATH]
```

The platform-specific implementation lives in `internal/platform`.

---

## Automatic Build and Release (GitHub Actions)

Two workflows are included:

### CI (`.github/workflows/ci.yml`)

Triggered by pushes to `main`, pull requests, and manual dispatch:

- Runs `go vet ./...` and `go test ./...` on `ubuntu-latest`, `macos-latest`, and `windows-latest`
- Cross-compiles all supported targets on `ubuntu-latest`

### Release (`.github/workflows/release.yml`)

Triggered by pushing a version tag matching `v*`:

1. Checks that the tag matches the `Version` constant in `internal/version/version.go`
2. Runs `go test ./...`
3. Builds all five target packages
4. Generates `SHA256SUMS.txt`
5. Creates a GitHub Release and uploads all assets

Release assets:

- `localnet-file-server-v<version>-windows-amd64.zip`
- `localnet-file-server-v<version>-linux-amd64.tar.gz`
- `localnet-file-server-v<version>-linux-arm64.tar.gz`
- `localnet-file-server-v<version>-darwin-amd64.tar.gz`
- `localnet-file-server-v<version>-darwin-arm64.tar.gz`
- `SHA256SUMS.txt`

Each archive contains the executable, a portable `config.json`, the install/uninstall scripts, `LICENSE`, and both README files.

### How to publish a release

1. Update `Version` in `internal/version/version.go`
2. Update `README.md` and `README-CN.md`
3. Commit and push to `main`
4. Create and push a tag:

```bash
git tag v1.2.0
git push origin v1.2.0
```

GitHub Actions then builds and publishes the release automatically. No repository secrets are required; the workflow uses the automatic `GITHUB_TOKEN` with `permissions: contents: write`. If repository policy restricts workflow permissions, enable read/write permissions under:

`Settings → Actions → General → Workflow permissions`

Private repositories consume Actions minutes; public repositories are free.

---

## Version

Current version: **v1.2.0** (see `Version` in `internal/version/version.go`).

- The web UI badge, page `<title>`, startup log, and `GET /api/version` all use this version.
- To bump the version, update `Version` in `internal/version/version.go`, and keep the git tag and both READMEs in sync.

---

## HTTP API

| Method | Path | Parameters | Description |
|--------|------|------------|-------------|
| GET | `/` | — | Web UI |
| GET | `/api/list` | `path` (relative path, empty = root), `sort`=name\|size\|date, `order`=asc\|desc | List directory, returns JSON (`root`, `files`) |
| GET | `/api/download` | `path` (relative path) | Download file |
| GET | `/api/version` | — | Return app name and version as JSON |
| GET | `/api/info` | — | Return service info JSON (`name`/`version`/`base`/`root`); `base` is the external URL |
| GET | `/api/qrcode` | `text` (content to encode) \| `size` (pixels, default 320, 80–1024) | Return QR code PNG |
| POST | `/api/upload` | form `file` (multiple allowed), `path` (target subdirectory, optional) | Upload files |
| POST | `/api/mkdir` | form `path` (parent directory), `name` (new folder name) | Create folder |
| POST | `/api/rename` | form `path` (original relative path), `name` (new name) | Rename |
| POST | `/api/move` | form `path` (source), `dest` (destination directory relative path) | Move |
| GET | `/api/clipboard` | `since` (optional revision) | Get clipboard snapshot or lightweight unchanged response |
| POST | `/api/clipboard` | multipart `kind`=text\|image, `text` or `file`, `device` | Add text or image to shared clipboard |
| GET | `/api/clipboard/{id}/content` | — | Return raw clipboard content (image bytes or text) |
| DELETE | `/api/clipboard/{id}` | — | Delete one clipboard item |
| DELETE | `/api/clipboard` | — | Clear the shared clipboard |
| POST | `/api/clipboard/create-file` | multipart `path`, optional `name`, `item_id` or `kind` + (`text` \| `file`) | Create a file in the current directory from clipboard content |

> Sorting: directories always come before files; `sort=name` sorts Chinese by pinyin, English alphabetically, and numbers naturally (`golang.org/x/text/collate` on the backend, `Intl.Collator('zh')` on the frontend).

### Scan / Share (added in v1.0.3)
- Top-right "Scan": opens a QR code containing the service URL (from `public_url` or derived automatically); scan with a phone to open the file service in the browser.
- Per-file "Share ▾" submenu:
  - **Share link**: copies the file download URL `…/api/download?path=…` to the clipboard and shows "Copied".
  - **Share QR code**: generates and displays a QR code for the file link.
- QR codes are generated offline on the backend (`github.com/skip2/go-qrcode`), no internet required.

### Responsive Layout (added in v1.0.4)

- **Wide screens (≥ 760px)**: table view with clickable column headers (name/size/modified time) for sorting.
- **Narrow screens (< 760px, mobile)**:
  - Files are shown as a **card list** (name + size/time + action buttons) instead of being squeezed.
  - A **sort bar** at the top: name / size / time + ascending/descending toggle.
  - Header buttons collapse to icons (📱 Scan / 📁 New / ⬆ Upload) to save space.
  - The share menu is centered on mobile and the QR code adapts to screen width; no horizontal overflow at any width.
- Uses streaming `table-layout: fixed` so column widths adapt to the screen and long names are truncated with an ellipsis.

Examples:

```bash
# List (sorted by name pinyin ascending / size descending / time ascending)
curl "http://127.0.0.1:54000/api/list?sort=name&order=asc"
curl "http://127.0.0.1:54000/api/list?path=sub/dir&sort=size&order=desc"

# Download
curl -O "http://127.0.0.1:54000/api/download?path=sub/dir/a.txt"

# Upload (multiple files allowed, upload to sub/dir)
curl -F "file=@a.txt" -F "file=@b.bin" -F "path=sub/dir" http://127.0.0.1:54000/api/upload

# Create folder / rename / move
curl -X POST -d "path=&name=NewFolder" http://127.0.0.1:54000/api/mkdir
curl -X POST -d "path=sub/dir/a.txt&name=b.txt" http://127.0.0.1:54000/api/rename
curl -X POST -d "path=sub/dir/b.txt&dest=archive" http://127.0.0.1:54000/api/move
```

> Security: all paths are normalized and validated to block `../` path traversal; uploads use only the file name to prevent writing outside the root; rename/mkdir validate illegal characters (platform-aware, including Windows reserved names on Windows); move forbids moving a directory into itself or one of its subdirectories. Clipboard content is rendered as plain text in the UI, image formats are validated by magic bytes on the server (SVG and unknown formats rejected), and all LAN users can view/delete clipboard items and clear the clipboard. Do not paste passwords, tokens, or other sensitive data.

---

## Behavior Notes

- The program uses the executable's directory as its working directory, consistent across service/task/console runs.
- The configured root directory is created automatically if it does not exist.
- No delete API is provided for files; clipboard items can be deleted/cleared by any LAN client.
- File management (mkdir / rename / move) is restricted to inside the root directory; the frontend refreshes the current directory after each operation.
- A port conflict is logged as an error and the process exits.
- The frontend is embedded into the executable via `go:embed`; deployment only needs the binary and `config.json`.
- A missing default config file falls back to port `54000` and the `<executable directory>/files` folder.
- Clipboard persistence uses `<data_dir>/clipboard/state.json` plus image blobs in `<data_dir>/clipboard/blobs/`; expired, overflow, and orphan blob files are cleaned automatically.
- On Linux systemd / macOS LaunchDaemon install, the installer also creates the data directory so the service user can write clipboard data.

---

## Dependencies

- `golang.org/x/sys/windows/svc` (Windows service)
- `golang.org/x/text/collate` (Chinese pinyin sorting)
- `github.com/skip2/go-qrcode` (offline QR code generation)
