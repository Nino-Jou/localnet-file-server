# 文件服务 (Go File Server)

[English](README.md) | 简体中文

一个用于 **上传 / 下载 / 列表展示 / 文件管理**（不提供删除）的 HTTP 文件服务，默认监听 **54000** 端口，文件根目录 **`F:\AppCache\LocalNetServerFile`**。

主要功能：
- 网页界面：上传（拖拽）、下载、浏览子目录
- **文件管理**：新建文件夹、重命名、移动到其他目录
- **列表排序**：按 名称 / 大小 / 修改时间 排序，升降序切换；**中文按拼音排序**
- **扫码 / 分享**：右上角扫码打开服务（手机同局域网可直接用浏览器访问）；每个文件可分享链接或分享二维码
- **自适应布局**：电脑显示表格，手机自动切换为卡片列表 + 排序控件

支持两种开机自启方式，可任选其一：

| 方式 | 权限要求 | 说明 | 适用场景 |
|------|----------|------|----------|
| **Windows 服务**（推荐） | 管理员 | 原生服务，开机即启动、无需登录，最稳定 | 服务器 / 无人值守 |
| **计划任务** | 普通用户 | 用户登录时启动，安装简单 | 个人电脑 |

---

## 项目结构

```text
file_server/
├─ cmd/
│  └─ file-server/
│     └─ main.go                  # 程序入口（仅调用 internal/app）
├─ internal/
│  ├─ app/
│  │  ├─ app.go                   # 启动流程、配置加载、HTTP 服务生命周期
│  │  ├─ service.go               # Windows 服务回调、控制台信号处理
│  │  └─ install.go               # Windows 服务安装 / 卸载
│  ├─ config/
│  │  └─ config.go                # 配置结构、默认值、读写
│  ├─ server/
│  │  ├─ server.go                # Server 定义、路由注册、路径解析
│  │  ├─ browse.go                # 首页、列表、下载
│  │  ├─ manage.go                # 上传、新建目录、重命名、移动
│  │  └─ share.go                 # 分享地址推导、二维码、服务信息
│  ├─ version/
│  │  └─ version.go               # 版本号与程序名常量
│  └─ web/
│     ├─ embed.go                 # go:embed 入口
│     └─ index.html               # 前端单页（无外部依赖）
├─ configs/
│  └─ config.example.json         # 配置模板
├─ scripts/
│  ├─ install_service.bat         # 安装为 Windows 服务（自动提权）
│  ├─ uninstall_service.bat       # 卸载 Windows 服务
│  ├─ install_scheduled_task.bat  # 安装为计划任务（自动提权）
│  └─ uninstall_scheduled_task.bat
├─ build.ps1                      # 构建并产出到 dist/
├─ dist/                          # 构建产物（不纳入版本管理）
│  ├─ file_server.exe
│  └─ config.json
├─ go.mod / go.sum
├─ .gitignore
├─ README.md                      # 英文文档（默认）
└─ README-CN.md                   # 中文文档
```

**部署位置：`C:\Program Files\GoFileService\`**（`file_server.exe` + `config.json`）。

四个脚本均为**纯英文**脚本（不会因 cmd 代码页 936 出现乱码），会**自动请求管理员权限**（弹出 UAC，点“是”即可）。脚本从项目 `dist/` 读取构建产物；若部署目录缺少 `config.json`，会从 `dist/` 复制一份过去，已有配置不会被覆盖。

---

## 构建

需要本机已安装 Go（`go` 在 `PATH` 中）。

```powershell
powershell -ExecutionPolicy Bypass -File .\build.ps1
```

构建结果：
- `dist\file_server.exe`
- `dist\config.json`（首次构建时由 `configs\config.example.json` 生成，之后保留已有配置）

也可手动编译：

```powershell
go build -trimpath -ldflags "-s -w" -o dist\file_server.exe .\cmd\file-server
```

---

## 配置 config.json

程序以**可执行文件所在目录**为工作目录，就近读取 `config.json`。源码目录中的模板位于 `configs\config.example.json`，实际运行配置文件位于 `dist\config.json`（部署后位于 `C:\Program Files\GoFileService\config.json`）。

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

- `port`：监听端口（默认 54000）
- `root_dir`：文件根目录（默认 `F:\AppCache\LocalNetServerFile`，不存在会自动创建）
- `max_upload_gb`：单次上传大小上限（GB）
- `public_url`：**对外访问地址**（用于扫码/分享二维码与分享链接），例如 `http://192.168.1.10:54000`。留空则自动推导：手机/局域网访问时用其访问的 Host，否则用本机局域网 IP + 端口
- `service_name` / `service_display_name` / `service_description`：注册 Windows 服务时使用

修改配置后需重启服务/任务生效。

---

## 使用方法

### 1) 调试运行（前台控制台）

```bat
dist\file_server.exe console
```

浏览器打开 <http://127.0.0.1:54000/> 即可使用网页界面。

### 2) 安装为 Windows 服务（推荐，开机自启）

**双击 `scripts\install_service.bat`**，在 UAC 弹窗点“是”即可；或手动以管理员运行：

```bat
"C:\Program Files\GoFileService\file_server.exe" install    :: 安装并启动服务
"C:\Program Files\GoFileService\file_server.exe" uninstall  :: 停止并卸载服务
```

- 服务已设为 **自动启动**，开机即运行，无需登录。
- 查看状态：`sc query GoFileServer`
- 也可在「服务」管理器（services.msc）中看到 `Go File Server`。
- 更新版本：重新运行 `build.ps1`，再双击 `scripts\install_service.bat` 覆盖部署并重启服务。

### 3) 安装为计划任务（备选）

**双击 `scripts\install_scheduled_task.bat`**（会自动提权并部署到 `C:\Program Files\GoFileService\`），即可在用户登录时自动启动。

- 立即运行一次、查看/修改：打开「任务计划程序」。
- 卸载：双击 `scripts\uninstall_scheduled_task.bat`。

---

## 版本号

当前版本：**v1.0.4**（见 `internal/version/version.go` 的 `Version` 常量）。

- 网页右上角标签、页面 `<title>`、启动日志、`GET /api/version` 均显示该版本号。
- **升级版本**：修改 `internal/version/version.go` 中的 `Version`，重新运行 `build.ps1` 并部署即可，其余位置自动跟随。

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

> 安全性：服务对所有路径做了规范化校验，禁止 `../` 路径穿越；上传仅取文件名，防止客户端伪造路径写入根目录之外；重命名/新建校验非法字符与 Windows 保留名；移动禁止把目录移入其自身或子目录。

---

## 行为说明

- 程序以 **可执行文件所在目录** 为工作目录，`config.json` 就近读取，服务/任务/双击运行都一致。
- 文件根目录不存在时自动创建。
- 不提供任何删除接口。
- 文件管理（新建文件夹 / 重命名 / 移动）均限定在根目录内，操作后前端自动刷新当前目录。
- 端口被占用会在启动日志中报错退出。
- 前端页面通过 `go:embed` 编译进 exe，部署时只需 `file_server.exe` 和 `config.json` 两个文件。

---

## 依赖

- `golang.org/x/sys/windows/svc`（Windows 服务）
- `golang.org/x/text/collate`（中文拼音排序）
- `github.com/skip2/go-qrcode`（离线二维码生成）
