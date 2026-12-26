# Sonar 架构设计文档

> **定位**：面向 macOS 与 Linux（远期扩展至 Android）的跨平台文件管理器。以 **全栈 Go + MyGo** 构建原生级流畅体验，围绕「路径模糊直达」「类 VSCode 插件化多格式预览」「本地索引与 Finder 标签」「去中心化跨主机互搜」四大核心能力设计。

---

## 1. 设计目标与核心原则

### 1.1 解决的痛点
1. **找文件慢**：层级深、路径难记 → 通过本地实时索引 + 路径段模糊匹配 + Frecency 排序 + 全局快捷键浮窗，实现毫秒级定位与一键直达。
2. **预览能力弱**：原生 Quick Look 扩展难、格式少、交互弱 → 主窗口保持原生 GPU 渲染，右侧预览区按文件类型按需内嵌 WebView，以类 VSCode 插件协议复用 Web 生态。
3. **文件归类分散**：Finder 标签往往只存在于系统文件管理器 → 读取并保留文件系统原生标签，按标签聚合浏览，同时在全局快搜中用 `#` 直接定位标签集合。
4. **多设备文件割裂**：macOS、Linux 服务器/台式机与 Android 之间查找不便 → 抽象统一 `Provider` 接口，支持无头 `daemon` 与 SSH/SFTP 双接入模式，去中心化跨主机联邦检索。

### 1.2 核心架构原则
* **纯 Go 零 CGO 优先**：基于 [MyGo](https://mygo.run/zh)（`purego` + GPU 原生 UI）与纯 Go SQLite（`modernc.org/sqlite`），默认保持 `CGO_ENABLED=0`，最大化简化 macOS/Linux 交叉编译与单文件分发。
* **单一代码库，双运行模式**：核心引擎（索引、监听、搜索、文件操作）与桌面 UI 解耦；桌面端常驻托盘内嵌引擎，远程服务器通过 `sonar daemon` 无头模式运行。
* **原生壳 + 按需 WebView**：主界面（目录树、文件列表、多标签、全局快搜浮窗）纯原生 GPU 渲染；代码、JSON、图片、视频、Markdown 与 PDF（内嵌 PDFium WebAssembly）均已由原生预览接管，仅在音频、Office、表格等内置插件格式或第三方 / CLI 插件时在右侧预览区挂载内嵌 `ui.WebView`，兼顾极致性能与生态扩展。
* **安全与无损默认**：文件操作不会绕过用户确认批量移动文件；预览插件默认禁网、仅授权访问当前文件且默认只读；文件删除默认走系统回收站并保留操作撤销栈。

---

## 2. 整体系统架构

```mermaid
flowchart TB
    subgraph Desktop["桌面端 (macOS / Linux - MyGo 单二进制)"]
        NativeUI["MyGo GPU Native UI\n三栏主窗口 / 多标签 / 全局快搜浮窗 / 系统托盘"]
        WebPreview["Embedded ui.WebView\n右侧富媒体预览宿主 (按需挂载)"]
        Bridge["Local Preview Bridge\n(Loopback HTTP + Session Nonce + Range Streaming)"]
        NativeUI --> WebPreview
        WebPreview <--> Bridge
    end

    subgraph Core["Go Core Engine (internal/engine)"]
        Registry["Host & Provider Registry"]
        Search["Unified Search Router\n(路径模糊 / Frecency / 前缀路由 / 联邦汇总)"]
        Indexer["Layered Indexer\n(Watcher + 元数据层 + 内容提取层)"]
        PreviewMgr["Preview Manager\n(WebView 插件调度 + CLI 适配器)"]
        FileOps["FileOps & Undo Stack\n(OS Trash / 批量重命名 / 跨主机传输)"]
        DB[("SQLite + FTS5\n(modernc.org/sqlite)")]
    end

    subgraph Providers["Unified File/Search Providers"]
        LocalP["LocalProvider\n(本机文件系统 + 本地索引)"]
        DaemonP["RemoteDaemonProvider\n(直连或 Sonar Connect 中转 + mTLS)"]
        SSHP["SSHProvider\n(零部署 SFTP 浏览 + 流式预览)"]
    end

    subgraph Relay["Cloudflare Sonar Connect（可选，自建）"]
        Worker["Worker\n(房间创建 / 短时票据 / 限流)"]
        RoomDO["Room Durable Object\n(SQLite + Hibernatable WebSocket)"]
        Worker --> RoomDO
    end

    subgraph Remote["远程设备 / 移动端 (v0.3)"]
        LinuxDaemon["Linux / macOS\nsonar daemon"]
        SSHHost["任意 SSH 服务器"]
        AndroidApp["Android App\n(gomobile 复用 Core)"]
    end

    NativeUI <--> Core
    Bridge <--> PreviewMgr
    PreviewMgr <--> Registry
    Search <--> Registry
    Search <--> DB
    Indexer --> DB
    FileOps <--> Registry
    Registry --> LocalP
    Registry --> DaemonP
    Registry --> SSHP

    DaemonP <-->|直连 mTLS / LAN / Tailscale| LinuxDaemon
    DaemonP <-->|内层 mTLS over WSS| Worker
    RoomDO <-->|主机控制 + 每连接隧道 WSS| LinuxDaemon
    SSHP <-->|SSH / SFTP| SSHHost
    AndroidApp <-->|仅接受电脑连接 / mTLS| Desktop
```

---

## 3. 代码仓库与模块划分

```text
sonar/
├── connectivity/               # 自建 Cloudflare Worker + Durable Object 中转
├── cmd/
│   ├── sonar/          # 桌面主程序入口（支持子命令：gui / daemon / cli）
│   └── mobile/                # (v0.3) gomobile 导出桥接层
├── internal/
│   ├── app/                   # 应用生命周期、配置加载、单实例锁、系统托盘与全局快捷键
│   ├── engine/                # 核心引擎组装器（统一协调 Provider / Search / Index / Preview）
│   ├── connectivity/          # 邀请 URL、中转客户端、主机管理、WebSocket net.Conn、私有 token 文件
│   ├── provider/              # 统一抽象层：LocalProvider / DaemonProvider / SSHProvider
│   │   ├── local/             # 本机 FS、Trash 适配、目录监听
│   │   ├── ssh/               # (v0.3) SFTP 客户端与连接池
│   │   └── remote/            # 远程 daemon 客户端（直连或 Sonar Connect 中转）
│   ├── index/                 # 分层索引器：扫描器、Ignore 规则、Watcher、内容文本提取器
│   ├── store/                 # SQLite(FTS5) 持久化层、Migration、查询仓储
│   ├── search/                # 路径段模糊匹配、Frecency 打分、前缀解析器、联邦查询聚合
│   ├── preview/               # 预览路由器、WebView 插件加载器、Loopback Bridge、CLI 适配器
│   ├── pdfnative/             # PDFium WebAssembly 原生 PDF 引擎（流式读取、字体挂载、渲染/文本/大纲）
│   ├── fileops/               # 复制/移动/删除(回收站)/重命名/压缩包浏览、事务与撤销栈
│   ├── daemon/                # 无头服务端、mTLS 配对、受信客户端证书
│   └── ui/                    # MyGo 原生 UI 层
│       ├── mainwin/           # 三栏主窗口（侧边栏、多标签/双栏文件区、右侧混合预览区）
│       ├── quickjump/         # 全局快捷键模糊快搜浮窗
│       ├── components/        # 虚拟滚动文件列表、面包屑、目录树、弹窗、键位/Vim 处理器
│       └── theme/             # 深浅主题与跨平台字体/图标规范
├── plugins/                   # 内置 WebView 预览插件源码（构建后 embed 进二进制）
│   ├── sdk/                   # TypeScript 插件 SDK (@sonar/preview-sdk)
│   ├── code/                  # 代码高亮 / 搜索 / 可选轻量编辑（CodeMirror 6）
│   ├── markdown/              # Markdown 路由 manifest（原生预览 / 所见即所得 / 源码编辑）
│   ├── pdf/                   # 旧 PDF.js 插件（宿主已升级为原生 PDF，仅保留兼容清单）
│   ├── media/                 # 图片缩放/EXIF、音视频播放
│   ├── table/                 # CSV / TSV / JSON / Parquet 表格排序与筛选
│   └── archive/               # Zip / Tar / Gz / 7z 压缩包虚拟目录树浏览与单文件解压
├── docs/
│   └── architecture.md        # 本文档
└── go.mod
```

---

## 4. 核心抽象：Unified Provider & Engine 接口

为了确保 UI、预览、搜索和文件操作对「本机」和「远程主机」完全透明，所有文件系统与检索能力都通过 `Provider` 接口暴露。

```go
package provider

import (
	"context"
	"io"
	"time"
)

type HostID string // "local" 或远程主机唯一 ID（如公钥指纹前缀）

type Entry struct {
	HostID   HostID
	Path     string // 规范化路径（POSIX 风格）
	Name     string
	IsDir    bool
	Size     int64
	ModTime  time.Time
	MimeType string
	IsHidden bool
	Symlink  string // 若为软链，记录目标路径
}

type ReadRange struct {
	Offset int64
	Length int64 // <= 0 表示读至末尾（受单次分片上限约束）
}

// FileProvider 负责基础目录浏览、流式读写与文件变更操作
type FileProvider interface {
	HostID() HostID
	Capabilities() Capabilities // 标记是否支持索引、Finder 标签、实时监听、写入等

	ListDir(ctx context.Context, path string) ([]Entry, error)
	Stat(ctx context.Context, path string) (Entry, error)
	OpenRead(ctx context.Context, path string, r ReadRange) (io.ReadCloser, int64, error)
	WriteFile(ctx context.Context, path string, r io.Reader, expectedModTime time.Time) error

	Mkdir(ctx context.Context, path string) error
	Rename(ctx context.Context, oldPath, newPath string) error
	MoveToTrash(ctx context.Context, path string) error
	DeletePermanent(ctx context.Context, path string) error
}

// SearchProvider 负责路径、内容与原生标签检索（LocalProvider 与 RemoteDaemonProvider 实现）
type SearchProvider interface {
	Search(ctx context.Context, q SearchQuery) ([]SearchHit, error)
}
```

### 能力降级矩阵（`Capabilities`）

| 能力 | LocalProvider | RemoteDaemonProvider | SSHProvider (无 Agent) |
| :--- | :---: | :---: | :---: |
| 目录浏览 / 文件读写 | ✅ | ✅ | ✅ |
| 流式分片预览（大文件/视频） | ✅ | ✅ | ✅ (SFTP Seek) |
| 毫秒级路径模糊索引 | ✅ | ✅ | ⚠️ 仅当前目录实时过滤 / 缓存 |
| 内容全文搜索 | ✅ | ✅ | ❌ |
| Finder 原生标签（macOS） | ✅ | ✅ | ❌ |
| 实时文件变更推送 | ✅ | ✅ | ❌ (按需刷新) |

---

## 5. 桌面 UI 与交互架构（MyGo）

### 5.1 窗口与渲染策略
基于 MyGo 的双渲染融合能力，整个桌面端包含两个核心窗口 + 系统托盘：
1. **主窗口（MyGo GPU Native UI + 内嵌 `ui.WebView`）**：
   * 侧边栏、顶部工具栏/面包屑、多标签栏、虚拟滚动文件列表/网格、双栏分屏分割器全部由 `package ui` GPU 直接绘制，万级文件目录滚动无 DOM 性能瓶颈。
   * 右侧预览容器采用**混合策略**：
     * 文件夹摘要、基础元数据、轻量缩略图等由原生 `ui` 绘制；
     * 命中仍需插件呈现的格式时，在右侧容器内挂载通过 `win.NewWebView(...)` 创建的 **`ui.WebView`** 实例，并通过持久化复用的单 WebView 实例切换内容（避免每次点选文件重建 WebView 带来的闪烁和内存抖动）；代码、JSON、图片、视频、音频、Markdown、CSV/Excel/Word 与 PDF 已由原生 MyGo 视图接管（PDF 通过内嵌 PDFium WebAssembly 渲染并支持 Range 流式加载）。
2. **全局快搜浮窗（MyGo GPU Native UI）**：
   * 通过 `mygo.GlobalShortcut.Register(...)` 注册系统级快捷键（如 macOS `Cmd+Shift+F` / Linux `Alt+Space`，支持自定义）。
   * 浮窗常驻内存并保持隐藏，触发快捷键时瞬间置顶居中显示，零 WebView 启动开销。
3. **系统托盘（Tray）**：
   * 关闭主窗口时默认最小化至托盘，保持本机索引监听与（可选的）远程服务在线。

### 5.2 三栏布局与键位体系
* **左栏（导航栏）**：
  * 置顶收藏夹（Home / Desktop / Downloads / 自定义项目目录）
  * Finder 标签视图（按文件系统已有标签聚合浏览，支持分页、排序、过滤与拖拽编辑）
  * 主机与设备列表（本机 + 已连接的远程 daemon / SSH 主机，显示在线状态）
  * 可折叠的实时目录树
* **中栏（工作区）**：
  * 多标签页（`Cmd/Ctrl+T` 新建、`Cmd/Ctrl+W` 关闭）
  * 列表视图 / 网格视图切换 + 可选双栏分屏（`Cmd/Ctrl+\` 开启双面板，方便跨目录或本机↔远程主机拖拽/拷贝）
* **独立图片编辑窗口（MyGo GPU Native UI）**：图片画布、裁剪/调整大小浮层、加载态与缩放平移均由原生 `ui.Painter` + `ui.Bitmap` 绘制，ops 预览与最终保存共用 `internal/imageedit` 引擎，不再挂载 WebView。
* **右栏（混合预览区）**：
  * 可拖拽调整宽度、`Space` 或 `Cmd/Ctrl+P` 快捷折叠/展开
  * 顶部精简操作条：文件元信息、切换「只读预览 / 轻量编辑」、切换可用预览插件、「外部应用打开」「在终端打开」
* **双栖键位模式**：
  * 默认遵循 macOS / Linux 常规文件管理器快捷键（方向键、回车打开/进入、`Cmd/Ctrl+C/V/Z`）；
  * 支持设置开关启用 **Vim 导航模式**（`j/k` 上下、`h/l` 返回父目录/进入目录、`gg/G` 首尾、`/` 聚焦搜索、`yy/dd/p` 复制剪切粘贴、`v` 多选）。

---

## 6. 本地分层索引与模糊搜索引擎

### 6.1 分层索引管线
1. **基础层（Path & Metadata Layer）**：
   * **覆盖范围**：默认索引 `$HOME`（用户可增减根路径）。
   * **默认排除规则**：内置高性能忽略规则（`.git`、`node_modules`、`target`、`dist`、`.cache`、`Library/Caches`、`Trash` 等），并支持遵循 `.gitignore` 或自定义 `.sonarignore`。
   * **增量同步**：首次启动使用并发目录遍历建立基线快照；运行期间通过 OS 事件监听器（macOS FSEvents / Linux inotify + 目录重扫兜底）防抖批处理更新（每 200ms 批量事务写入 SQLite，同时刷新内存路径索引）。
2. **内容层（Content Extraction Layer）**：
   * 仅针对用户启用的目录（如 `~/Documents`、`~/Downloads`、`~/Desktop` 及自定义工作区）与白名单文本/文档类型（`.md`, `.txt`, `.pdf`, `.docx`, `.csv`, `.json`, 常见代码文件）执行后台低优先级增量提取。
   * 单个文件按大小上限（如默认提取前 64KB 有效文本）切分，记录 `content_hash`（基于 `size + mtime` 或部分 SHA-256），未变更文件绝不重复提取。

### 6.2 核心 SQLite Schema（`modernc.org/sqlite` + WAL + FTS5）

```sql
PRAGMA journal_mode = WAL;
PRAGMA synchronous = NORMAL;

-- 1. 文件基础元数据表（支持本机与远程元数据快照）
CREATE TABLE files (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    host_id       TEXT NOT NULL DEFAULT 'local',
    path          TEXT NOT NULL,
    parent_path   TEXT NOT NULL,
    name          TEXT NOT NULL,
    ext           TEXT NOT NULL DEFAULT '',
    is_dir        INTEGER NOT NULL DEFAULT 0,
    size          INTEGER NOT NULL DEFAULT 0,
    mtime_ns      INTEGER NOT NULL DEFAULT 0,
    mime_type     TEXT NOT NULL DEFAULT '',
    content_hash  TEXT NOT NULL DEFAULT '',
    indexed_at    INTEGER NOT NULL,
    UNIQUE(host_id, path)
);
CREATE INDEX idx_files_parent ON files(host_id, parent_path);
CREATE INDEX idx_files_ext ON files(host_id, ext);

-- 2. Frecency 访问热度表（支撑模糊搜索智能排序）
CREATE TABLE frecency (
    host_id       TEXT NOT NULL DEFAULT 'local',
    path          TEXT NOT NULL,
    score         REAL NOT NULL DEFAULT 0,
    visit_count   INTEGER NOT NULL DEFAULT 0,
    last_visit_at INTEGER NOT NULL,
    PRIMARY KEY (host_id, path)
);

-- 3. Finder 原生标签表
CREATE TABLE file_native_tags (
    file_id       INTEGER NOT NULL REFERENCES files(id) ON DELETE CASCADE,
    tag_name      TEXT NOT NULL,
    tag_key       TEXT NOT NULL,
    color         INTEGER NOT NULL DEFAULT 0,
    ordinal       INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (file_id, tag_key)
);
CREATE INDEX idx_file_native_tags_key ON file_native_tags(tag_key, file_id);

-- 4. 内容层全文检索表（FTS5）
CREATE VIRTUAL TABLE content_fts USING fts5(
    host_id UNINDEXED,
    path UNINDEXED,
    title,
    body,
    tokenize = 'unicode61'
);

-- 5. 远程主机注册与状态表（v0.3）
CREATE TABLE hosts (
    id            TEXT PRIMARY KEY,
    name          TEXT NOT NULL,
    kind          TEXT NOT NULL,             -- 'daemon' | 'ssh'
    endpoint      TEXT NOT NULL,
    fingerprint   TEXT NOT NULL DEFAULT '',
    last_seen_at  INTEGER NOT NULL DEFAULT 0,
    config_json   TEXT NOT NULL DEFAULT '{}'
);
```

### 6.3 模糊匹配算法、排序与前缀语法
* **内存路径索引加速**：桌面引擎启动后将活跃路径表加载至轻量内存结构（约 20 万条路径仅占用 ~30MB 内存），按键输入 10ms 内完成全量路径段模糊匹配。
* **路径段模糊匹配**：支持斜杠分段与跨词匹配（例如输入 `sf/int/pv` 可命中 `~/projects/sonar/internal/preview`；输入 `inv 2026` 可命中 `~/Documents/2026_Q1_invoice.pdf`）。
* **综合打分公式**：
  $$\text{TotalScore} = 0.55 \cdot \text{FuzzyMatchScore} + 0.30 \cdot \text{FrecencyDecayScore} + 0.10 \cdot \text{DirBonus} + 0.05 \cdot \text{ShallowPathBonus}$$
  其中 `FrecencyDecayScore` 采用半衰期衰减（如 7 天半衰期），用户高频直达的目录会自动排在首位。
* **轻量前缀路由**：
  * 无前缀：默认搜本机路径与文件名（支持跨层级模糊匹配）；
  * `/`：仅搜索目录（极速目录跳转）；
  * `#`：按 Finder 原生标签筛选（如 `#票据 2026`）；
  * `?`：检索内容层全文（FTS5 命中代码/文档正文）；
  * `@`：限定或跨远程主机查询（如 `@nas docker` 或 `@all 简历`）；
  * `$`：命令模式，在光标所在设备与目录通过 `execx` 执行命令（如 `$ echo hi`）或按名称/别名执行 `[[tool_actions]]` 中保存的工具动作；输出流式写入只读预览 Tab 并记录审计；
* **直达动作**：选中候选结果后：
  * `Enter`：主窗口立刻定位到对应目录并高亮选中该文件（同步刷新右侧预览）；
  * `Cmd/Ctrl+Enter`：用系统默认应用打开；
  * `Alt+Enter`：在终端中打开所在目录；
  * `Cmd/Ctrl+Shift+C`：复制完整路径。

---

## 7. 多格式预览与双轨插件体系

### 7.1 预览调度流程
选中文件时，`PreviewManager` 按优先级决策渲染器：
1. **原生快路径**：目录（统计子项数与体积分布）、空文件、二进制不可预览文件 → 直接由 MyGo Native UI 渲染，无需唤醒 WebView。
2. **WebView 插件路径（主）**：按扩展名 + Magic Bytes（MIME 检测）+ 用户默认优先级匹配已注册的 WebView 插件（内置插件与第三方插件共享完全一致的协议）。
3. **CLI 适配器路径（辅）**：若无 WebView 插件或用户显式指定，调用配置的本地 CLI 命令将冷门格式转换输出至通用 HTML/Text/Image 预览壳。

### 7.2 WebView 插件协议（类 VSCode Custom Editor）

#### 目录与清单（`manifest.json`）
用户第三方插件存放于 `~/.config/sonar/plugins/<plugin-id>/`，内置插件在编译时通过 `//go:embed` 打包进主程序。

```json
{
  "id": "sonar.code-preview",
  "name": "Code & Text Preview",
  "version": "0.1.0",
  "entry": "index.html",
  "priority": 100,
  "match": {
    "extensions": [".go", ".rs", ".ts", ".js", ".py", ".json", ".yaml", ".toml", ".sh"],
    "mimePrefixes": ["text/"]
  },
  "capabilities": {
    "editable": true,
    "streaming": true,
    "toolbar": 1
  },
  "permissions": [
    "fs:read-current",
    "fs:write-current"
  ]
}
```

#### 安全沙箱与宿主 Bridge
* **本地 Loopback 托管 + 会话令牌**：Go 宿主在 `127.0.0.1:<ephemeral-port>` 启动受保护的本地资源服务，每次启动生成随机 `Session Nonce` 校验请求来源，防止本机其他进程访问插件或文件流。
* **严格 CSP 策略**：默认注入 `Content-Security-Policy: default-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; connect-src 'self';`，默认**彻底禁止插件外连互联网**。
* **最小文件权限与流式读取**：插件永远拿不到真实磁盘全盘权限，只能通过宿主注入的 `window.sonar` SDK 请求**当前选中文件的句柄（`token`）**：
  * `getFileMeta()` → 返回文件名、大小、MIME、只读/可写状态、HostID；
  * `readRange(offset, length)` → 支持 HTTP Range 分片流式拉取（预览 2GB 日志、4K 视频或远程主机大文件时零全量内存加载）；
  * `listArchiveEntries(path)` / `readArchiveEntry(innerPath)` → 专供压缩包插件展开内部目录树；
  * `saveContent(bytes, expectedMtime)` → 仅当用户在原生工具栏显式点击「进入编辑模式」且插件具备 `fs:write-current` 权限时放行，携带 `expectedMtime` 乐观锁防止覆盖外部修改；
  * `openExternal()` / `copyText()` → 受控宿主能力。

#### 原生工具栏协议（v1）
WebView 插件不再自绘顶部动作条；顶部工具栏由宿主统一绘制，插件通过 SDK 声明动作和同步状态。插件必须在 `manifest.json` 的 `capabilities.toolbar` 声明 `1`。未声明或版本低于宿主要求的插件不会获得预览 token 和 WebView URL，宿主改为显示包含插件名称、路径与所需协议版本的升级提示卡。

```js
window.sonar.setToolbar({
  primary: [
    { id: "find", kind: "search", icon: "search", tooltip: "Find", shortcut: "Ctrl+F" },
    { id: "wrap", kind: "toggle", icon: "wrap", tooltip: "Wrap", active: false }
  ],
  secondary: [
    { id: "view", kind: "segmented", icon: "tree", tooltip: "View", selected: "tree",
      items: [{ id: "tree", label: "Tree", icon: "tree" }, { id: "raw", label: "Raw", icon: "code" }] }
  ],
  meta: ["UTF-8", "1,240 lines"]
});

window.sonar.setToolbarState({ id: "wrap", active: true });
window.sonar.onToolbarAction((id, event) => {
  // event.type: click | open | query | prev | next | close | menu | segment
});
```

* **动作类型**：`button`、`toggle`、`segmented`、`menu`、`search`、`stepper`。动作字段包括 `id/icon/tooltip/shortcut/active/disabled/items/value/total/min/max/placeholder`；`segmented`/`menu` 的 `items` 使用 `id/label/icon/active/disabled`。
* **布局与降级**：`primary` 是高优先级主行动作，`secondary` 是低频动作，`meta` 是短文本信息。宿主保证主行不换行；窄栏时按优先级把主行动作降到 `secondary`，第二行仍溢出时收纳到「更多」菜单。插件只负责声明动作，不控制具体摆放。
* **图标词表**：插件只能使用宿主 SDK 暴露的线性图标名称，包括 `search/filter/sliders/wrap/copy/save/outline/tree/code/back/forward/zoom-in/zoom-out/fit/rotate/transparency/freeze/expand-all/collapse-all/format/minify/invert/extract/sidebar/split/split-down/terminal/external/info/sparkles/close/more/plus` 等。未知名称回退为通用命令图标；`window.sonar.icon(name)` 可用于内容区内的轻量图标按钮。
* **鉴权与状态**：`POST /api/toolbar/register` 与 `POST /api/toolbar/state` 都要求当前预览的 session nonce 与 file token；工具栏快照按 token 保存，状态补丁只更新指定动作并触发原生重绘。预览标签关闭、WebView 销毁或 LRU 驱逐时同步清理快照。
* **数据限制**：每行最多 18 个动作，每个菜单最多 24 项，单个文本字段最多 240 字符，动作 ID 必须在整份工具栏中唯一。超出限制、未知字段或非法动作类型会被拒绝。
* **本地化**：语言切换时插件应重新调用 `setToolbar`，使用当前 `window.sonar.t()` 文本更新 tooltip、占位符与菜单项；宿主的展开状态和当前查找输入不会因重新注册而改变。
* **内置插件**：内置插件与第三方插件遵守同一协议，内容区仍可使用纯图标按钮，但顶部动作必须由原生工具栏承载。

### 7.3 轻量 CLI 适配器（面向极客与冷门格式）
在 `config.toml` 中允许用户用几行配置接入任意命令行渲染器（支持超时控制与最大输出体积保护）：

```toml
[[preview.cli_adapters]]
name = "exif-inspect"
extensions = [".raw", ".cr2", ".nef", ".dng"]
command = ["exiftool", "-j", "{path}"]
output_type = "json"      # 支持 text | html | image | json
timeout_ms = 2000
max_output_bytes = 2097152
```

### 7.4 v0.1 内置插件清单
1. **代码与纯文本（`code`）**：基于 CodeMirror 6，支持语法高亮、行内搜索、大文件分片只读浏览、显式开关进入轻量编辑并保存。
2. **Markdown（`markdown`）**：支持 GFM 表格、代码高亮、Mermaid 图表、数学公式与源码编辑切换。
3. **图像与音视频（`media`）**：图片缩放/旋转/元数据查看，音频/视频基于 Range Streaming 无卡顿拖动播放。
4. **PDF（`pdf`）**：原生预览，内嵌 PDFium WebAssembly（`internal/pdfnative`）逐页渲染并支持远程 Range 流式加载；自动挂载系统字体目录（并支持追加自定义字体目录）以正确显示未嵌入字体的中文 PDF，提供连续滚动、缩放/适应、缩略图与大纲、全文搜索、文本选择复制、暗色反色与加密 PDF 密码输入。
5. **结构化数据（`table`）**：CSV/TSV/JSON 树与虚拟滚动表格查看、列排序与关键词过滤。
6. **压缩包（`archive`）**：Go 侧直接解析 `.zip` / `.tar.gz` / `.tar.zst` 索引结构，右侧预览区直接以目录树展示包内文件，支持选中包内单个文件即时二次预览或单独解压。
7. **Word（`word`）**：Go 侧直接解析 OOXML（`.docx` / `.docm` / `.dotx` / `.dotm`）的段落、标题样式、列表编号、表格合并单元格、内嵌图片与超链接，右侧以连续纸张视图分块展示，支持缩放、适应宽度、标题大纲导航与文档内查找；旧版二进制 `.doc` 保持原生信息页回退。

---

## 8. 远程主机与多端互联设计（v0.3）

### 8.1 去中心化双接入模式
1. **`sonar daemon`（全功能高速节点）**：
   * 在目标 Linux / macOS 主机运行 `sonar daemon`，复用同一份索引器与搜索核心。
   * **传输与接口**：HTTP/1.1 文件/搜索 API，支持 Range 流式读写与实时联邦搜索。
   * **鉴权与加密**：首次接入采用「一次性 6 位配对码 / QR 码 + 设备 Ed25519 公钥交换」，随后建立 **mTLS 双向证书加密连接**，全程无中心账号服务器。
   * **网络发现**：局域网通过 mDNS（`_sonar._tcp.local`）自动发现同网段设备；跨外网推荐直接绑定 Tailscale / WireGuard / 自建内网 IP 或域名。
2. **SSH / SFTP Provider（零部署兜底）**：
   * 直接复用本机 `~/.ssh/config` 与 SSH Agent / 密钥，免去在远程生产服务器或跳板机安装任何守护进程，即可享受与本机一致的三栏浏览与右侧 WebView 流式预览。

### 8.2 Sonar Connect 自建中转

Sonar Connect 让处于 NAT、防火墙或不同网络后的两台 Sonar 设备只凭一个 HTTPS URL 与二维码完成连接，不依赖中心账号或公网入站端口。

1. **Cloudflare Worker + 每个房间一个 Durable Object**：
   * `connectivity/` 是可独立部署的 TypeScript Worker。创建房间时生成随机 room ID 与 host token；Durable Object 以 SQLite 保存 host-token hash、受信 client-token hash、访客窗口、30 秒 session ticket 和早到帧缓冲。
   * 主机保持一条控制 WebSocket。每个内层 HTTP/TLS 连接使用一条独立隧道 WebSocket；Durable Object 将客户端与主机的临时隧道配对，只转发不透明二进制帧（每帧上限 64 KiB），不解析 HTTP、文件内容或搜索词。
   * WebSocket 使用 Hibernatable API 与 attachment/tag，Durable Object 休眠后仍能恢复控制连接和隧道。可选 `CONNECT_HOST_SECRET` 只限制房间创建，不参与隧道内 mTLS；`CONNECT_RATE_LIMITER` 限制公网滥用。
2. **配对与证书固定**：
   * 主机在设置页或 `sonar daemon --connect` 中以 `127.0.0.1` 随机端口启动现有 mTLS daemon，再将中转隧道接入该 loopback 服务。显式 `--listen` 仍可额外开放局域网。
   * **同一局域网直连**：桌面与 Android 主机在开启 Sonar Connect 时默认额外启动局域网 mTLS listener（与 loopback 共用同一 daemon、身份证书、信任库和上传 session），通过需要已配对客户端证书的 `GET /v1/direct` 向客户端公告私有网段候选地址。客户端优先通过局域网直连；不可达、直连中断或 Relay 离线时自动回落，并在客户端与主机界面显示「局域网直连 / 经中转」状态与原因。局域网地址不进入邀请 URL 或 Relay 明文，撤销设备时两条路径同时失效；Android 应用通过 `ConnectivityManager` / `NetworkInterface` 采集本地地址并动态传给 Go core，避免受限应用进程无法直接枚举网卡。
   * 邀请 URL 形如 `https://relay.example.com/c/<room>#invite=<secret>&fp=<host-fingerprint>`。secret 与指纹只存在于 fragment，不发送给 Worker。
   * 客户端先经中转建立 WebSocket，再在隧道内完成原有 Ed25519 mTLS 与证书指纹校验；配对请求、token 下发与后续文件操作全部位于内层 TLS 中。
   * 邀请在连接页签中自动生成，重新生成前持续有效并可供多台设备配对（不再有 10 分钟倒计时与一次性限制）。重新生成邀请会轮换主机端配对 secret，旧链接立即无法配对，已配对设备的 reconnect token 不受影响。成功配对后主机登记 client-token hash 与客户端平台信息，客户端将原始 reconnect token 存入 identity 目录下独立 `0600` JSON 文件；Worker 只保存 hash。
3. **生命周期与设备管理**：
   * 设置页 Sonar Connect 分类默认关闭：未开启时展示像素极客风开启页（Connect Logo、Slogan、「开启」按钮与二次确认）；开启后只有「连接」「已配对」两个页签。「连接」页签展示持续有效的二维码与链接（可重新生成）、关闭服务按钮，以及重连/错误时的简洁状态与重试；「已配对」页签展示设备名称、平台、配对时间与指纹，悬停设备项可断开匹配并二次确认。默认使用内置官方 Relay `https://connect.mysonar.app`（Worker 仅绑定该自定义域，`workers.dev` 关闭）；自建部署仍可通过 `config.toml`、环境变量或 CLI 覆盖。界面不再展示高级配置。关闭 Connect 会暂停服务、清空邀请并断开连接但保留配对，重新开启自动恢复。
   * 升级时会把旧 `workers.dev` 内置中转地址自动迁移到新域名并保留房间与配对；中转拒绝已保存房间时进入显式错误状态，由用户二次确认后重置连接并重新配对客户端。
   * 撤销客户端时先删除本地证书信任并断开现有隧道，再尽力删除 Worker token；直连 daemon 的信任记录不受影响。
   * CLI 主机使用 `sonar daemon --connect`，默认连接官方 Relay；自建部署可追加 `--relay <url>`。启动后打印邀请 URL 与终端二维码，`SIGHUP` 重新生成邀请；`sonar connect clients list|revoke` 在主机停止时管理客户端。合入 `main` 的 `connectivity` 变更由 GitHub Actions 自动测试并部署 Worker。

### 8.3 跨主机联邦搜索与离线快照
* **实时联邦查询**：搜索 `@all <关键词>` 或 `@<host> <关键词>` 时，本地 `SearchRouter` 并发向所有在线 `RemoteDaemonProvider` 派发查询（设 800ms 超时预算），结果返回后结合主机权重与匹配分实时流式归并展示。
* **可选元数据快照**：对常连远程主机，支持后台增量拉取压缩后的轻量路径与基础元数据快照存入本地 SQLite（`host_id != 'local'`），即便远程主机休眠或断网，依然可离线查目录结构，点击预览/打开时提示主机离线。

### 8.4 Android 端定位与代码复用
* Android 是仅接受电脑连接的共享端：Kotlin Jetpack Compose 采用与桌面统一的黑白灰设计语言，分为「连接 / 目录 / 设置」三页，管理共享状态、目录授权、已配对电脑与设备设置，不提供主动浏览远程主机或传输入口。
* 核心扫码链路仍走 Sonar Connect：电脑端「添加设备 → Sonar Connect → 用手机扫码」展示 2 分钟有效、单次使用的一次性配对二维码；手机 CameraX + ML Kit 扫码并确认目录后，将自身邀请 URL 用电脑临时 X25519 公钥加密回传中转，电脑解密后走原有 `PairWithInvite` + Ed25519 mTLS 配对。中转只保存密文与 claim token 哈希，不接触邀请密钥；手机出示二维码/链接由电脑粘贴的既有流程保留为备选。
* 通过 `gomobile` 导出共享文件系统、邀请、配对二维码解析/认领和客户端撤销能力；Android 的 Storage Access Framework 适配器只向已授权目录暴露 `SharedDocuments`，电脑端仍可读写这些目录。可选的只读媒体开关通过 MediaStore 暴露 `/Photos`、`/Videos`、`/Audio` 虚拟目录并以 `readOnly` favorites 上报，Go 与 Kotlin 两层都拒绝写入，电脑端常用位置只读显示。
* 移动端启动时禁用持久化远程主机恢复，并幂等删除旧出站 host、离线缓存与 client token；设备身份、共享房间、入站信任和目录授权保留。

---

## 9. 跨平台 OS 适配与工程注意事项

| 平台/领域 | 关键适配点与对策 |
| :--- | :--- |
| **macOS** | • 本机构建使用固定钥匙串签名身份；公开 Release 使用 Developer ID Application 签名并启用 Hardened Runtime，经 Apple 公证与 stapler 装订；<br>• 首次启动完成首帧后检查「完全磁盘访问权限（Full Disk Access）」，授权前暂停主目录全量扫描、内容索引与文件监听，通过 MyGo `permissionflow` 引导用户拖入应用；<br>• 全局快捷键需要辅助功能权限，回收站调用 macOS 原生 Trash API / `~/.Trash` 语义；<br>• WebView 底层为系统 `WKWebView`，需注意大视频 Range 请求响应头（`Accept-Ranges: bytes`、`206 Partial Content`）规范。 |
| **Linux** | • 遵循 XDG Base Directory（配置 `~/.config/sonar`，数据 `~/.local/share/sonar`，缓存 `~/.cache/sonar`）与 FreeDesktop Trash 规范；<br>• WebView 依赖 `WebKitGTK 4.1`，系统托盘需检测 `libayatana-appindicator3`（缺失时优雅降级不崩溃）；<br>• **Wayland 全局快捷键限制**：X11 可直接用 `GlobalShortcut.Register`，Wayland 下优先尝试 XDG Desktop Portal `GlobalShortcuts`，并提供 CLI 触发命令 `sonar toggle-search` 供用户在 GNOME/KDE/Hyprland 系统快捷键中一键绑定。 |
| **大目录与大文件保护** | • 目录列表严格使用虚拟滚动，单目录 10 万文件渲染耗时 < 16ms；<br>• 预览与内容提取均有大小与超时阈值，防止打开数 GB 日志或异常压缩包导致 OOM。 |
| **操作安全与撤销** | • 文件复制/移动/重命名/移入回收站均记录到持久化操作日志，支持 `Cmd/Ctrl+Z` 多步撤销；<br>• WebView 插件写回文件必须做 `mtime` 冲突检测，冲突时弹窗提供「另存为 / 覆盖 / 放弃」。 |

---

## 10. 分阶段开发路线图与验收标准

### 阶段一：v0.1 — 日常可用的新 Finder 底座
* **目标**：在 macOS 与 Linux 上跑通日常主力文件管理、毫秒级模糊直达与核心格式一体化预览。
* **交付物**：
  1. Go + MyGo 项目骨架、配置系统与 `LocalProvider` 实现；
  2. MyGo GPU 原生三栏主窗口（目录树、多标签文件列表/网格、双栏分屏、标准快捷键 + 可选 Vim 模式、系统托盘）；
  3. SQLite(FTS5) 基础层实时路径索引 + 内存模糊匹配（支持路径段匹配、Frecency、`/` 前缀）+ 全局快捷键快搜浮窗；
  4. 基础文件操作（复制/移动/重命名/OS 回收站/新建/撤销栈/终端打开/外部应用打开）；
  5. 混合预览宿主（原生摘要 + 内嵌 `ui.WebView` + Loopback Bridge + CLI 适配器）与首批 6 个内置插件（代码含轻量编辑、Markdown、图片/音视频、PDF、CSV/JSON 表格、压缩包树浏览）。
* **验收标准**：20 万文件 `$HOME` 模糊搜索延迟 < 30ms；主窗口冷启动 < 500ms；预览区可在代码/PDF/图片/压缩包之间丝滑切换无内存泄漏。

### 阶段二：v0.2 — 内容层索引与 Finder 标签浏览
* **目标**：补齐正文检索与文件系统原生标签能力，让已有归类在 Sonar 内继续可用。
* **交付物**：
  1. 内容层增量文本提取器 + FTS5 `?` 内容检索；
  2. Finder 原生标签读写、标签编辑弹窗与跨主机能力降级提示；
  3. 侧边栏标签集合、分页/排序/过滤、`#` 标签检索与拖拽更新；
  4. 标签集合与目录视图之间的统一选择、预览和文件操作体验。

### 阶段三：v0.3 — 远程主机互联与移动端扩展
* **目标**：打通 macOS / Linux / Android 跨设备查找与流式预览。
* **交付物**：
  1. `sonar daemon` 无头模式、mTLS 配对、mDNS 局域网发现；
  2. `RemoteDaemonProvider`、Sonar Connect 自建 Cloudflare 中转与 `SSHProvider`（免部署 SFTP 接入）；
  3. `@host` / `@all` 实时联邦搜索 + 离线元数据快照缓存 + 跨主机拖拽传输；
  4. `gomobile` 核心导出与 Android 客户端原型。
