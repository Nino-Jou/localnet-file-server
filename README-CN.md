# 文件服务 (LocalNet File Server)

[English](README.md) | 简体中文

一个用于 **上传 / 下载 / 列表展示 / 文件管理**（不提供删除）的 HTTP 文件服务，默认监听 **54000** 端口，支持 Windows、Linux 和 macOS。未提供配置文件时，文件默认存放在可执行文件同目录下的 **`files`** 目录中。

主要功能：
- 网页界面：上传（拖拽）、下载、浏览子目录
- **文件管理**：新建文件夹、重命名、移动到其他目录
- **列表排序**：按 名称 / 大小 / 修改时间 排序，升降序切换；**中文按拼音排序**
- **扫码 / 分享**：右上角扫码打开服务（手机同局域网可直接用浏览器访问）；每个文件可分享链接或分享二维码
- **自适应布局**：电脑显示表格，手机自动切换为卡片列表 + 排序控件
- **共享剪贴板**：支持文本和图片（PNG / JPEG / GIF / WebP / HEIC / HEIF）在局域网设备间共享，轮询同步，支持删除和清空
- **从粘贴板创建**：文件页顶部「新建」下拉菜单可在当前目录从本机粘贴内容或共享剪贴板记录创建文件
- **跨平台自启动**：
  - Windows：原生 Windows 服务（推荐）或计划任务
  - Linux：systemd 服务（仅支持 systemd）
  - macOS：LaunchDaemon

---

## 项目结构

```text
file_server/
├─ cmd/
│  └─ file-server/
│     └─ main.go                  # 程序入口
├─ internal/
│  ├─ app/
│  │  ├─ app.go                   # 命令行解析、配置加载、服务生命周期
│  │  └─ signal.go                # 控制台中断信号处理
│  ├─ clipboard/
│  │  ├─ detect.go                # 图片魔数检测（PNG/JPEG/GIF/WebP/HEIC/HEIF）
│  │  └─ store.go                 # 剪贴板记录、图片 blob、TTL、容量、持久化
│  ├─ config/
│  │  └─ config.go                # 配置结构、默认值、读写
│  ├─ platform/
│  │  ├─ platform.go              # 安装器公共参数
│  │  ├─ exec.go                  # 命令执行辅助
│  │  ├─ install_windows.go       # Windows 服务安装/卸载
│  │  ├─ service_windows.go       # Windows 服务回调
│  │  ├─ install_linux.go         # systemd unit 生成/安装
│  │  ├─ install_darwin.go        # LaunchDaemon plist 生成/安装
│  │  ├─ service_unix.go          # Unix 服务模式占位
│  │  └─ unix_common.go           # Unix 公共辅助
│  ├─ server/
│  │  ├─ server.go                # Server 定义、路由、路径解析
│  │  ├─ browse.go                # 首页、列表、下载
│  │  ├─ manage.go                # 上传、新建目录、重命名、移动
│  │  ├─ clipboard.go             # 剪贴板 API 与从剪贴板创建文件
│  │  ├─ names.go                 # 按平台校验文件/文件夹名
│  │  └─ share.go                 # 分享地址推导、二维码、服务信息
│  ├─ version/
│  │  └─ version.go               # 版本号与程序名常量
│  └─ web/
│     ├─ embed.go                 # go:embed 入口
│     └─ index.html               # 前端单页（无外部依赖）
├─ configs/
│  └─ config.example.json         # 配置模板
├─ scripts/
│  ├─ build.sh                    # Unix 构建脚本
│  ├─ package-release.sh          # 构建全平台发布压缩包
│  ├─ install_service.bat         # 安装 Windows 服务（自动提权）
│  ├─ uninstall_service.bat       # 卸载 Windows 服务
│  ├─ install_scheduled_task.bat  # 安装计划任务（自动提权）
│  ├─ uninstall_scheduled_task.bat
│  ├─ install_service.sh          # Linux systemd / macOS LaunchDaemon 安装
│  └─ uninstall_service.sh        # Linux systemd / macOS LaunchDaemon 卸载
├─ .github/workflows/
│  ├─ ci.yml                      # 测试与跨平台编译检查
│  └─ release.yml                 # tag 驱动的自动发布
├─ build.ps1                      # Windows 构建脚本
├─ dist/                          # 本地构建产物（不纳入版本管理）
├─ data/                          # 运行期数据（剪贴板，不纳入版本管理）
├─ go.mod / go.sum
├─ .gitignore
├─ README.md                      # 英文文档（默认）
└─ README-CN.md                   # 中文文档
```

---

## 配置

### 配置文件查找顺序

1. 命令行参数 `--config <路径>`
2. 环境变量 `LOCALNET_FS_CONFIG`
3. 可执行文件同目录下的 `config.json`

程序始终以**可执行文件所在目录**作为工作目录。

### 默认配置与缺少配置文件的行为

| 场景 | 行为 |
|------|------|
| 未指定配置路径，exe 同目录存在 `config.json` | 正常加载 |
| 未指定配置路径，exe 同目录没有 `config.json` | 直接使用默认配置启动，不报错，不写文件 |
| 显式指定 `--config` / `LOCALNET_FS_CONFIG`，但文件不存在 | 启动报错退出 |
| 配置文件存在但 `root_dir` 为空 | 使用 exe 同目录下的默认 `files` 目录 |

默认配置：

- `port`：`54000`
- `root_dir`：`files`（相对于可执行文件所在目录解析）
- `data_dir`：`data`（相对于可执行文件所在目录解析）
- `max_upload_gb`：`10`

`root_dir` 和 `data_dir` 的相对路径统一相对于可执行文件所在目录解析，也支持绝对路径。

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

- `port`：监听端口（默认 54000）
- `root_dir`：文件根目录，相对于可执行文件所在目录（默认 `files`），也可填绝对路径
- `data_dir`：应用数据目录，用于剪贴板持久化（默认 `data`），可填相对 exe 目录的路径或绝对路径
- `max_upload_gb`：单次上传大小上限（GB）
- `public_url`：**对外访问地址**（用于扫码/分享二维码与分享链接），例如 `http://192.168.1.10:54000`。留空则自动推导：手机/局域网访问时用其访问的 Host，否则用本机局域网 IP + 端口
- `service_name` / `service_display_name` / `service_description`：注册 Windows 服务时使用。Linux 的 unit 名固定为 `localnet-file-server`，macOS 的 label 固定为 `com.localnet-file-server`

修改配置后需重启服务/任务生效。

---

## 构建

需要本机已安装 Go（`go` 在 `PATH` 中）。所有依赖均为纯 Go，可以使用 `CGO_ENABLED=0` 交叉编译。

### Windows

```powershell
powershell -ExecutionPolicy Bypass -File .\build.ps1
```

默认构建 `windows-amd64`，输出：

```text
dist/
└─ windows-amd64/
   ├─ file_server.exe
   └─ config.json
```

构建其他或全部目标：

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

支持的目标：`windows-amd64`、`linux-amd64`、`linux-arm64`、`darwin-amd64`、`darwin-arm64`。

### 本地生成发布包

```bash
bash scripts/package-release.sh
```

会在 `dist/release/` 下生成各平台发布包和 `SHA256SUMS.txt`。

---

## 使用方法

### 1) 调试运行（前台控制台）

Windows：

```bat
dist\windows-amd64\file_server.exe console
```

Linux / macOS：

```bash
./dist/linux-amd64/file_server console
```

指定配置文件运行：

```bash
file_server console --config /path/to/config.json
```

浏览器打开 <http://127.0.0.1:54000/> 即可使用网页界面。

### 共享剪贴板与从粘贴板创建

- 顶部导航可在「文件」和「剪贴板」之间切换。
- 剪贴板页面支持粘贴文本和图片，展示所有局域网设备最近发送的内容，支持复制、删除单条和清空全部。数据保存在 `data/clipboard/`，默认最多 100 条、保留 7 天、图片总容量 200 MB（单条文本上限 64 KB，单张图片上限 20 MB）。
- 文件页顶部「新建」按钮为下拉菜单：
  - **新建文件夹**：逻辑保持不变
  - **从粘贴板创建**：可以粘贴本机文本/图片，或选择共享剪贴板中的已有记录，填写可选文件名后在当前目录创建文件。
- 默认文件名为 `CB_<Unix秒级时间戳>.<扩展名>`。文本默认 `.txt`；图片按实际检测格式使用 `.png` / `.jpg` / `.gif` / `.webp` / `.heic` / `.heif`。手动输入名称未带扩展名时会自动追加检测到的扩展名；同名冲突返回冲突错误，不覆盖已有文件。
- 图片格式通过粘贴得到的字节魔数检测，不固定为 JPEG。iPhone Safari 在粘贴照片时可能先转成 JPEG/PNG，此时按实际收到的格式命名；若直接提供 HEIC/HEIF 则原样保存，浏览器不能预览时降级为打开/下载。
- 当前局域网使用 HTTP，浏览器剪贴板 API 可能不可用；页面通过用户粘贴事件捕获内容，复制失败时提供手动复制弹窗，图片复制失败时打开图片供长按或右键复制。

### 2) Windows 服务（推荐，开机自启）

**双击 `scripts\install_service.bat`**，在 UAC 弹窗点“是”即可。

- 部署到 `C:\Program Files\GoFileService\`
- 默认文件目录：`C:\Program Files\GoFileService\files\`
- 服务名：`GoFileServer`

管理员手动运行：

```bat
"C:\Program Files\GoFileService\file_server.exe" install
"C:\Program Files\GoFileService\file_server.exe" uninstall
```

查看状态：`sc query GoFileServer`。

### 3) Windows 计划任务（备选）

**双击 `scripts\install_scheduled_task.bat`**（会自动提权并部署到 `C:\Program Files\GoFileService\`），用户登录时自动启动。

卸载：双击 `scripts\uninstall_scheduled_task.bat`。

### 4) Linux systemd 服务

发布包已包含 Linux 二进制文件，脚本会自动部署并注册：

```bash
chmod +x scripts/install_service.sh scripts/uninstall_service.sh
sudo ./scripts/install_service.sh
```

安装器执行内容：

- 部署二进制到 `/opt/localnet-file-server/file_server`
- 若缺失则创建配置 `/etc/localnet-file-server/config.json`（已有配置不会被覆盖）
- 创建系统用户 `localnet-file-server`
- 创建默认文件目录 `/opt/localnet-file-server/files/` 并授权给运行用户
- 生成 `/etc/systemd/system/localnet-file-server.service`
- 执行 `systemctl daemon-reload`、`systemctl enable`、`systemctl restart`
- 日志输出到 journald：`journalctl -u localnet-file-server`

查看状态：`systemctl status localnet-file-server`。

直接使用已部署的二进制安装/卸载：

```bash
sudo /opt/localnet-file-server/file_server install --config /etc/localnet-file-server/config.json
sudo /opt/localnet-file-server/file_server uninstall --config /etc/localnet-file-server/config.json
```

卸载脚本：

```bash
sudo ./scripts/uninstall_service.sh
```

卸载会移除 systemd 服务，但保留配置和数据文件。

### 5) macOS LaunchDaemon

```bash
chmod +x scripts/install_service.sh scripts/uninstall_service.sh
sudo ./scripts/install_service.sh
```

安装器执行内容：

- 部署二进制到 `/usr/local/opt/localnet-file-server/file_server`
- 若缺失则创建配置 `/usr/local/etc/localnet-file-server/config.json`（已有配置不会被覆盖）
- 默认文件目录：`/usr/local/opt/localnet-file-server/files/`
- 生成 `/Library/LaunchDaemons/com.localnet-file-server.plist`，设置 `RunAtLoad` 与 `KeepAlive`
- 通过 `launchctl bootstrap system` 加载
- 日志输出到 `/Library/Logs/LocalNetFileServer/`

查看状态：`launchctl print system/com.localnet-file-server`。

直接使用已部署的二进制安装/卸载：

```bash
sudo /usr/local/opt/localnet-file-server/file_server install --config /usr/local/etc/localnet-file-server/config.json
sudo /usr/local/opt/localnet-file-server/file_server uninstall --config /usr/local/etc/localnet-file-server/config.json
```

卸载脚本：

```bash
sudo ./scripts/uninstall_service.sh
```

卸载会移除 LaunchDaemon，但保留配置和数据文件。macOS 上从网络下载的未签名二进制可能被 Gatekeeper 拦截，如遇拦截可移除隔离属性：

```bash
xattr -d com.apple.quarantine ./file_server
```

### 统一安装命令

三个平台共用同一套命令行命令：

```text
file_server [console|run] [--config PATH]
file_server install [--config PATH]
file_server uninstall [--config PATH]
```

各平台具体实现位于 `internal/platform`。

---

## 自动构建与发布（GitHub Actions）

仓库包含两个 workflow：

### CI（`.github/workflows/ci.yml`）

由推送到 `main`、Pull Request 和手动触发：

- 在 `ubuntu-latest`、`macos-latest`、`windows-latest` 上运行 `go vet ./...` 和 `go test ./...`
- 在 `ubuntu-latest` 上交叉编译全部支持的目标平台

### Release（`.github/workflows/release.yml`）

由推送匹配 `v*` 的版本 tag 触发：

1. 校验 tag 与 `internal/version/version.go` 中的 `Version` 常量一致
2. 运行 `go test ./...`
3. 构建全部五个目标平台的发布包
4. 生成 `SHA256SUMS.txt`
5. 创建 GitHub Release 并上传所有资产

发布资产：

- `localnet-file-server-v<version>-windows-amd64.zip`
- `localnet-file-server-v<version>-linux-amd64.tar.gz`
- `localnet-file-server-v<version>-linux-arm64.tar.gz`
- `localnet-file-server-v<version>-darwin-amd64.tar.gz`
- `localnet-file-server-v<version>-darwin-arm64.tar.gz`
- `SHA256SUMS.txt`

每个压缩包内包含可执行文件、便携版 `config.json`、安装/卸载脚本、`LICENSE` 以及中英文 README。

### 如何发布版本

1. 修改 `internal/version/version.go` 中的 `Version`
2. 同步更新 `README.md` 和 `README-CN.md`
3. 提交并推送到 `main`
4. 创建并推送 tag：

```bash
git tag v1.2.0
git push origin v1.2.0
```

GitHub Actions 会自动完成构建与发布。无需额外配置 Secret，workflow 使用自带的 `GITHUB_TOKEN` 并声明了 `permissions: contents: write`。如果仓库策略限制了 workflow 权限，请在以下位置开启读写权限：

`Settings → Actions → General → Workflow permissions`

私有仓库会消耗 Actions 分钟数，公开仓库免费。

---

## 版本号

当前版本：**v1.2.0**（见 `internal/version/version.go` 中的 `Version` 常量）。

- 网页右上角标签、页面 `<title>`、启动日志、`GET /api/version` 均显示该版本号。
- 升级版本时修改 `internal/version/version.go` 的 `Version`，并保持 Git tag 与中英文 README 同步。

---

## HTTP 接口

| 方法 | 路径 | 参数 | 说明 |
|------|------|------|------|
| GET | `/` | — | 网页界面 |
| GET | `/api/list` | `path`（相对路径，可空=根目录）、`sort`=name\|size\|date、`order`=asc\|desc | 列出目录，返回 JSON（含 `root`、`files`） |
| GET | `/api/download` | `path`（相对路径） | 下载文件 |
| GET | `/api/version` | — | 返回程序名与版本号 JSON |
| GET | `/api/info` | — | 返回服务信息 JSON（`name`/`version`/`base`/`root`），`base` 为对外访问地址 |
| GET | `/api/qrcode` | `text`（编码内容）\|`size`（像素，默认320，80~1024） | 返回二维码 PNG |
| POST | `/api/upload` | 表单 `file`（可多个）、`path`（目标子目录，可空） | 上传文件 |
| POST | `/api/mkdir` | 表单 `path`（父目录）、`name`（新文件夹名） | 新建文件夹 |
| POST | `/api/rename` | 表单 `path`（原相对路径）、`name`（新名称） | 重命名 |
| POST | `/api/move` | 表单 `path`（源）、`dest`（目标目录相对路径） | 移动 |
| GET | `/api/clipboard` | `since`（可选 revision） | 获取剪贴板快照或未变化响应 |
| POST | `/api/clipboard` | multipart `kind`=text\|image、`text` 或 `file`、`device` | 新增文本或图片到共享剪贴板 |
| GET | `/api/clipboard/{id}/content` | — | 获取剪贴板原始内容（图片字节或文本） |
| DELETE | `/api/clipboard/{id}` | — | 删除单条剪贴板内容 |
| DELETE | `/api/clipboard` | — | 清空共享剪贴板 |
| POST | `/api/clipboard/create-file` | multipart `path`、可选 `name`、`item_id` 或 `kind` +（`text` \| `file`） | 从剪贴板内容在当前目录创建文件 |

> 排序：目录始终排在文件前；`sort=name` 中文按拼音、英文按字母、数字按大小（`golang.org/x/text/collate` 中文排序，前端用 `Intl.Collator('zh')` 同步）。

### 扫码 / 分享（v1.0.3 新增）
- 右上角「扫码」：弹出二维码，内容为服务地址（由 `public_url` 或自动推导），手机扫码即可用浏览器打开文件服务。
- 每个文件行「分享 ▾」二级菜单：
  - **分享链接**：把该文件的下载地址 `…/api/download?path=…` 复制到剪贴板，并提示“复制成功”。
  - **分享二维码**：把该文件链接生成二维码图片并弹窗显示。
- 二维码均在后端离线生成（`github.com/skip2/go-qrcode`），不依赖外网。

### 响应式布局（v1.0.4 新增）

- **宽屏（≥ 760px）**：表格视图，表头可点击排序（名称/大小/修改时间）。
- **窄屏（< 760px，手机）**：
  - 文件以**卡片列表**展示（名称 + 大小/时间 + 操作按钮），不再被压缩。
  - 顶部提供**排序栏**：名称 / 大小 / 时间 + 升降序切换。
  - 头部按钮自动缩为图标（📱扫码 / 📁新建 / ⬆上传），节省空间。
  - 分享菜单手机端居中弹出，二维码自适应屏宽；所有宽度均无横向溢出。
- 采用流式 `table-layout:fixed`，表格列宽随屏宽自适应、文件名过长自动省略号。

示例：

```bash
# 列表（按名称拼音升序 / 按大小降序 / 按时间升序）
curl "http://127.0.0.1:54000/api/list?sort=name&order=asc"
curl "http://127.0.0.1:54000/api/list?path=sub/dir&sort=size&order=desc"

# 下载
curl -O "http://127.0.0.1:54000/api/download?path=sub/dir/a.txt"

# 上传（可多文件，上传到 sub/dir）
curl -F "file=@a.txt" -F "file=@b.bin" -F "path=sub/dir" http://127.0.0.1:54000/api/upload

# 新建文件夹 / 重命名 / 移动
curl -X POST -d "path=&name=新目录" http://127.0.0.1:54000/api/mkdir
curl -X POST -d "path=sub/dir/a.txt&name=b.txt" http://127.0.0.1:54000/api/rename
curl -X POST -d "path=sub/dir/b.txt&dest=归档" http://127.0.0.1:54000/api/move
```

> 安全性：服务对所有路径做了规范化校验，禁止 `../` 路径穿越；上传仅取文件名，防止客户端伪造路径写入根目录之外；重命名/新建校验非法字符（按平台规则，Windows 额外校验保留名）；移动禁止把目录移入其自身或子目录。剪贴板内容在界面中以纯文本渲染；服务端通过魔数校验图片格式（拒绝 SVG 和未知格式）；目前局域网内所有访问者都可查看/删除剪贴板内容并清空，请勿粘贴密码、令牌等敏感信息。

---

## 行为说明

- 程序以 **可执行文件所在目录** 为工作目录，服务/任务/控制台运行行为一致。
- 配置的文件根目录不存在时自动创建。
- 文件不提供删除接口；剪贴板内容允许所有局域网客户端删除单条和清空全部。
- 文件管理（新建文件夹 / 重命名 / 移动）均限定在根目录内，操作后前端自动刷新当前目录。
- 端口被占用会在启动日志中报错退出。
- 前端页面通过 `go:embed` 编译进可执行文件，部署时只需可执行文件和 `config.json` 两个文件。
- 默认配置文件缺失时，自动回退到端口 `54000` 和 `<可执行文件目录>/files` 目录。
- 剪贴板持久化路径为 `<data_dir>/clipboard/state.json`，图片保存在 `<data_dir>/clipboard/blobs/`，过期、超量及孤立 blob 会自动清理。
- Linux systemd / macOS LaunchDaemon 安装时，安装器会同时创建并授权 `data` 目录，保证服务用户可写入剪贴板数据。

---

## 依赖

- `golang.org/x/sys/windows/svc`（Windows 服务）
- `golang.org/x/text/collate`（中文拼音排序）
- `github.com/skip2/go-qrcode`（离线二维码生成）
