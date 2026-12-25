# LocalNet File Server

English | [简体中文](README-CN.md)

An HTTP file service for **upload / download / listing / file management** (no delete), listening on port **54000** by default, with the file root at **`F:\AppCache\LocalNetServerFile`**.

Main features:
- Web UI: upload (drag and drop), download, browse subdirectories
- **File management**: create folders, rename, move to other directories
- **List sorting**: sort by name / size / modified time, toggle ascending/descending; **Chinese names are sorted by pinyin**
- **Scan / share**: use the QR code in the top-right corner to open the service (phones on the same LAN can open it directly in a browser); each file can share a link or a QR code
- **Responsive layout**: table view on desktop, card list + sorting controls on mobile

Two autostart methods are supported; choose either one:

| Method | Permissions | Description | Use case |
|--------|-------------|-------------|----------|
| **Windows Service** (recommended) | Administrator | Native service, starts at boot without login, most stable | Servers / unattended machines |
| **Scheduled Task** | Standard user | Starts at user logon, simple installation | Personal PC |

---

## Project Structure

```text
file_server/
├─ cmd/
│  └─ file-server/
│     └─ main.go                  # Program entry (only calls internal/app)
├─ internal/
│  ├─ app/
│  │  ├─ app.go                   # Startup flow, config loading, HTTP lifecycle
│  │  ├─ service.go               # Windows service callback, console signals
│  │  └─ install.go               # Windows service install / uninstall
│  ├─ config/
│  │  └─ config.go                # Config struct, defaults, load/save
│  ├─ server/
│  │  ├─ server.go                # Server definition, routes, path resolution
│  │  ├─ browse.go                # Index page, list, download
│  │  ├─ manage.go                # Upload, mkdir, rename, move
│  │  └─ share.go                 # Share URL, QR code, service info
│  ├─ version/
│  │  └─ version.go               # Version and app name constants
│  └─ web/
│     ├─ embed.go                 # go:embed entry
│     └─ index.html               # Front-end single page (no external deps)
├─ configs/
│  └─ config.example.json         # Config template
├─ scripts/
│  ├─ install_service.bat         # Install as Windows service (auto-elevate)
│  ├─ uninstall_service.bat       # Uninstall Windows service
│  ├─ install_scheduled_task.bat  # Install as scheduled task (auto-elevate)
│  └─ uninstall_scheduled_task.bat
├─ build.ps1                      # Build and output to dist/
├─ dist/                          # Build output (not version controlled)
│  ├─ file_server.exe
│  └─ config.json
├─ go.mod / go.sum
├─ .gitignore
├─ README.md                      # English documentation (default)
└─ README-CN.md                   # Chinese documentation
```

**Deployment location: `C:\Program Files\GoFileService\`** (`file_server.exe` + `config.json`).

All four scripts are **pure English** scripts (no garbled characters under cmd code page 936) and **automatically request administrator privileges** (UAC prompt, click "Yes"). The scripts read build output from the project's `dist/` directory; if the deployment directory has no `config.json`, a copy is taken from `dist/` without overwriting an existing configuration.

---

## Build

Requires Go to be installed (`go` available in `PATH`).

```powershell
powershell -ExecutionPolicy Bypass -File .\build.ps1
```

Build output:
- `dist\file_server.exe`
- `dist\config.json` (generated from `configs\config.example.json` on first build; existing config is preserved afterwards)

Manual build:

```powershell
go build -trimpath -ldflags "-s -w" -o dist\file_server.exe .\cmd\file-server
```

---

## Configuration (config.json)

The program uses **the directory containing the executable** as its working directory and reads `config.json` from there. The template in the source tree is `configs\config.example.json`; the runtime config is `dist\config.json` (after deployment: `C:\Program Files\GoFileService\config.json`).

```json
{
  "port": "54000",
  "root_dir": "F:\\AppCache\\LocalNetServerFile",
  "max_upload_gb": 10,
  "public_url": "",
  "service_name": "GoFileServer",
  "service_display_name": "Go File Server",
  "service_description": "HTTP file server for upload / download / list (port 54000)."
}
```

- `port`: listening port (default 54000)
- `root_dir`: file root directory (default `F:\AppCache\LocalNetServerFile`, created automatically if missing)
- `max_upload_gb`: maximum size per upload (GB)
- `public_url`: **external access URL** (used for scan/share QR codes and share links), e.g. `http://192.168.1.10:54000`. If empty, it is derived automatically: use the request Host when accessed from phone/LAN, otherwise use the local LAN IP + port
- `service_name` / `service_display_name` / `service_description`: used when registering the Windows service

Restart the service/task after changing the configuration.

---

## Usage

### 1) Debug run (foreground console)

```bat
dist\file_server.exe console
```

Open <http://127.0.0.1:54000/> in a browser to use the web UI.

### 2) Install as a Windows service (recommended, starts at boot)

**Double-click `scripts\install_service.bat`** and click "Yes" on the UAC prompt; or run manually as administrator:

```bat
"C:\Program Files\GoFileService\file_server.exe" install    :: install and start service
"C:\Program Files\GoFileService\file_server.exe" uninstall  :: stop and uninstall service
```

- The service is set to **automatic start**, runs at boot without login.
- Check status: `sc query GoFileServer`
- It also appears as `Go File Server` in Services (services.msc).
- Updating: run `build.ps1` again, then double-click `scripts\install_service.bat` to deploy the new build and restart the service.

### 3) Install as a scheduled task (alternative)

**Double-click `scripts\install_scheduled_task.bat`** (auto-elevates and deploys to `C:\Program Files\GoFileService\`), and the service starts at user logon.

- Run once immediately or view/edit it in Task Scheduler.
- Uninstall: double-click `scripts\uninstall_scheduled_task.bat`.

---

## Version

Current version: **v1.0.4** (see the `Version` constant in `internal/version/version.go`).

- The web UI badge, page `<title>`, startup log, and `GET /api/version` all use this version.
- **Bumping the version**: update `Version` in `internal/version/version.go`, run `build.ps1` again, and deploy; all other places follow automatically.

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

> Security: all paths are normalized and validated to block `../` path traversal; uploads use only the file name to prevent writing outside the root; rename/mkdir validate illegal characters and Windows reserved names; move forbids moving a directory into itself or one of its subdirectories.

---

## Behavior Notes

- The program uses the executable's directory as its working directory and reads `config.json` from there, consistent across service/task/double-click runs.
- The file root directory is created automatically if it does not exist.
- No delete API is provided.
- File management (mkdir / rename / move) is restricted to inside the root directory; the frontend refreshes the current directory after each operation.
- A port conflict is logged as an error and the process exits.
- The frontend is embedded into the exe via `go:embed`; deployment only needs `file_server.exe` and `config.json`.

---

## Dependencies

- `golang.org/x/sys/windows/svc` (Windows service)
- `golang.org/x/text/collate` (Chinese pinyin sorting)
- `github.com/skip2/go-qrcode` (offline QR code generation)
