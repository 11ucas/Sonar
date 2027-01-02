import type { Lang } from "./assets";

export interface FeatureItem {
  id: string;
  title: string;
  description: string;
}

export interface FeatureGroup {
  id: string;
  code: string;
  title: string;
  description: string;
  items: FeatureItem[];
}

export interface FeaturesPageCopy {
  eyebrow: string;
  title: string;
  subtitle: string;
  tocLabel: string;
  versionLabel: string;
  backHome: string;
  download: string;
  mcpCta: string;
  footnote: string;
}

export const featuresPageCopyByLang: Record<Lang, FeaturesPageCopy> = {
  zh: {
    eyebrow: "SONAR 1.0 / FEATURE MANUAL",
    title: "全部能力，按工程手册展开。",
    subtitle:
      "从统一接入、原生预览到 MCP、Mount 与可撤销操作，按模块查阅 Sonar 1.0 的完整能力边界与已知限制。",
    tocLabel: "目录 / INDEX",
    versionLabel: "V1.0 · 2026-12",
    backHome: "返回首页",
    download: "下载 Sonar 1.0",
    mcpCta: "打开 MCP 接入手册",
    footnote:
      "Mount 仅支持 S3 与 Sonar Connect / Daemon，需要 macOS 26+ FSKit、Windows 官方 WinFsp 或 Linux fuse3，且默认关闭；Android 与 iOS 仅作为只读 Sonar Connect 共享端。Windows WebView2 与 Linux WebKitGTK 4.1 仅服务于可选的第三方 HTML 预览插件。",
  },
  en: {
    eyebrow: "SONAR 1.0 / FEATURE MANUAL",
    title: "Every capability, laid out as an engineering manual.",
    subtitle:
      "From unified access and native previews to MCP, Mount and undoable operations — each module documents the exact capability boundary and known limits of Sonar 1.0.",
    tocLabel: "INDEX / 目录",
    versionLabel: "V1.0 · 2026-12",
    backHome: "Back to home",
    download: "Download Sonar 1.0",
    mcpCta: "Open the MCP setup manual",
    footnote:
      "Mount supports S3 and Sonar Connect / Daemon only, requires macOS 26+ FSKit, official WinFsp on Windows or fuse3 on Linux, and starts off by default. Android and iOS are read-only Sonar Connect endpoints. Windows WebView2 and Linux WebKitGTK 4.1 serve optional third-party HTML preview plugins only.",
  },
};

export const featureGroupsByLang: Record<Lang, FeatureGroup[]> = {
  zh: [
    {
      id: "connect",
      code: "01",
      title: "统一接入层",
      description: "本机、远程主机、局域网共享、对象存储与移动共享端共用一个侧边栏和主机模型。",
      items: [
        {
          id: "ssh",
          title: "SSH / SFTP",
          description:
            "导入 ~/.ssh/config，支持 ProxyJump 多跳、known_hosts 校验、首次信任 SHA256 指纹确认与指纹变化告警；登录密码与加密私钥口令进入系统钥匙串。",
        },
        {
          id: "smb-webdav",
          title: "SMB 与 WebDAV",
          description:
            "纯 Go SMB2/3（读写、重命名、删除与能力降级声明）与 WebDAV（HTTP / HTTPS、Basic / Bearer）；SFTP / SMB / WebDAV 共用统一主机模型与凭据。",
        },
        {
          id: "connect",
          title: "Sonar Connect",
          description:
            "持久链接或二维码配对；同局域网优先 mTLS 直连，跨网自动回落官方或自建中转。Android 13+ 与 iOS 17+ 可作为只读共享端，共享范围可随时收回。",
        },
        {
          id: "storage",
          title: "对象存储",
          description:
            "内置 AWS S3、Cloudflare R2、阿里云 OSS、腾讯云 COS、七牛云 Kodo、火山引擎 TOS，以及 MinIO / Ceph / 自定义 S3；条件写保护、公开外链与临时链接。",
        },
        {
          id: "rclone",
          title: "rclone 导入",
          description:
            "从 rclone.conf 预览并导入 S3 系 / SFTP / SMB / WebDAV 设备，凭据直入系统钥匙串，不落明文数据库。",
        },
        {
          id: "locations",
          title: "位置与设备",
          description:
            "本机位置与远程设备统一管理，共用添加弹窗；远程收藏带主机徽标，支持拖拽排序、置顶与离线重连。",
        },
      ],
    },
    {
      id: "preview",
      code: "02",
      title: "100% 原生预览与编辑",
      description: "内置格式全部由 MyGo 原生 GPU 渲染，不挂旧版内置 WebView 插件；PDF 使用内嵌 PDFium WebAssembly。",
      items: [
        {
          id: "markdown",
          title: "Markdown 三态",
          description:
            "原生预览、所见即所得与源码三态切换。预览支持 GFM、Callout、脚注与可折叠 frontmatter；所见即所得支持常规富文本，frontmatter、脚注、Callout、原始 HTML、公式与 Mermaid 保留为可编辑源码框；MDX、引用式链接或超过 256 KB 的文档整篇回退源码并说明原因。公式显示 TeX 源码、Mermaid 显示高亮代码块，不执行页面脚本。",
        },
        {
          id: "code",
          title: "代码与 JSON",
          description:
            "原生 MyGo 编辑器覆盖几十种语言与配置文件，本地和 SSH / SMB / WebDAV / 对象存储均可原地保存，移除 4 MiB 限制，保留 BOM / CRLF 并检测外部修改冲突。",
        },
        {
          id: "pdf",
          title: "PDF（PDFium WASM）",
          description:
            "内嵌 PDFium（WebAssembly）直接绘制：远程大文件 Range 流式加载、未嵌入中文字体、缩略图、大纲、全文搜索、文本复制、缩放、暗色反色与加密 PDF。",
        },
        {
          id: "office",
          title: "Word / Excel / CSV / TSV",
          description:
            "Word 原生排版、大纲（默认收起）、查找与缩放；Excel 虚拟网格支持多表、排序筛选、冻结首行、合并单元格与 TSV 复制；CSV / TSV 虚拟滚动。",
        },
        {
          id: "images",
          title: "图片预览与独立编辑器",
          description:
            "预览支持缩放、拖拽、旋转、1:1 与两级清晰度；独立原生编辑器提供旋转、翻转、裁剪、调整大小、格式转换、压缩、撤销重做与另存为，保留 EXIF / ICC。",
        },
        {
          id: "media",
          title: "音频与视频",
          description:
            "原生本地与远程播放器，支持进度拖动、倍速、音量 / 静音、全屏与快捷键；远程视频失败时可临时下载后播放。",
        },
        {
          id: "archives",
          title: "压缩包与扩展",
          description:
            "多栏浏览 .zip / .tar.gz / .7z / .rar 无需解压，微信 .dat 只读预览；第三方预览插件与 CLI 适配器保持兼容，第三方 HTML 插件才可能使用 WebView2 / WebKitGTK。",
        },
      ],
    },
    {
      id: "workflow",
      code: "03",
      title: "跨机器工作台",
      description: "为每天在多台主机、多个目录和多种布局之间切换而设计。",
      items: [
        {
          id: "tabs-splits",
          title: "多标签与自由分屏",
          description:
            "单窗口最多 4 个独立目录窗格，支持垂直、水平与拖拽贴边分屏；预览区也可向右或向下分屏。",
        },
        {
          id: "quickjump",
          title: "Quick Jump",
          description:
            "⌘K / Ctrl+K：/ 目录 · # macOS Finder 标签 · ? 正文 · @host / @all 联邦搜索 · $ 命令。可选语义搜索默认关闭、不内置模型，服务失败自动回退关键词。",
        },
        {
          id: "command-panel",
          title: "$ 命令面板",
          description:
            "在当前本机或 SSH 目录执行命令，流式输出到只读标签页并保存为工具动作；经过白名单 / 确认策略门、超时取消与审计。Provider Exec v1 不开放 Daemon / Connect 远程执行。",
        },
        {
          id: "workspaces",
          title: "工作区 Workspaces",
          description:
            "把任意主机的文件与文件夹汇聚到虚拟目录；两步编辑器与左右穿梭框选择成员，离线主机自动尝试连接。",
        },
        {
          id: "staging",
          title: "暂存区 Staging Area",
          description:
            "底部小网格跨本机、远端与云桶收集文件，支持多选、全选、框选与归位；拖出即移动，归位不移动源文件。",
        },
        {
          id: "dev-mode",
          title: "Dev Mode",
          description:
            "打开 Git 仓库自动启用树形视图、隐藏文件与右侧 Dev 侧栏，管理分支 / worktree、Changes diff、GitHub PR 与默认代码编辑器。",
        },
        {
          id: "sync",
          title: "Sonar Sync",
          description:
            "单向文件夹同步到已配对的 S3 / SSH / Sonar Connect 目标，离线自动重连与续传，底层复用 Compare / Apply 引擎。",
        },
        {
          id: "system",
          title: "Finder 标签与系统集成",
          description:
            "原生彩色标签读写与批量编辑；Finder / 资源管理器剪贴板互通、Open With 路由、应用内废纸篓放回与清空、跨卷校验移动。",
        },
      ],
    },
    {
      id: "trust",
      code: "04",
      title: "操作与安全闭环",
      description: "跨机器操作既要快，也要可撤销、可追溯，并共享同一套策略与审计存储。",
      items: [
        {
          id: "history",
          title: "操作时间线与跨会话回滚",
          description:
            "记录移动、删除、覆盖与传输；操作历史采用表格 + 抽屉详情，支持搜索、分页与跨会话撤销。",
        },
        {
          id: "transfer",
          title: "传输加固",
          description: "带宽限制、完成后校验和、持久化队列历史与重试恢复。",
        },
        {
          id: "compare-apply",
          title: "Compare / Apply 与哈希置信度",
          description:
            "跨 Provider 递归对比、过滤、置信度分级与两阶段执行；支持校验和、重试、幂等并联动回滚，明确区分强内容哈希与弱 size+mtime 比较。",
        },
        {
          id: "policy-audit",
          title: "共享策略与审计",
          description:
            "MCP、Provider Exec、传输、文件操作、Sync 与回滚统一复用本地策略守卫和 operation_logs 审计存储。",
        },
        {
          id: "credentials",
          title: "凭据与隐私",
          description:
            "密码与密钥进入系统钥匙串；iCloud CloudOnly 文件不会被预览、同步或 MCP 静默下载。",
        },
      ],
    },
    {
      id: "ai",
      code: "05",
      title: "AI 安全文件网关（MCP）",
      description: "让 AI 客户端像访问本地文件一样访问全部已连接存储与设备，但权限、路径与审计始终由 Sonar 管控。",
      items: [
        {
          id: "everywhere",
          title: "覆盖所有连接",
          description: "本机、SSH、SMB、WebDAV、对象存储、Sonar Connect 与手机共享端统一暴露。",
        },
        {
          id: "clients",
          title: "客户端配置",
          description:
            "内置 Claude Code、Codex CLI、Cursor、Claude Desktop 配置；写入时保留已有 MCP 服务器，并提供 /mcp 专题页的 5 套可复制配置（含通用 headless）。",
        },
        {
          id: "tools-resources",
          title: "6 工具 / 4 资源",
          description:
            "工具：sonar_list_hosts、sonar_search、sonar_list_dir、sonar_stat、sonar_read_file、sonar_space_stage；资源：sonar://hosts、sonar://space、sonar://host/{host_id}/{path}、sonar://wechat/{filter}。",
        },
        {
          id: "permissions",
          title: "权限与硬编码敏感路径",
          description:
            "默认关闭、开启后默认只读；按设备和根目录授权，敏感路径在允许列表前硬编码拦截；仅 Sonar 控制面目录永远不可通过 denylist_exceptions 放行，其余类别可按精确 / 前缀 / glob 配置例外。",
        },
        {
          id: "transport",
          title: "本机通信与审计",
          description:
            "Unix Socket（0600）或 Windows Named Pipe；可选回环 Streamable HTTP 仅绑定 127.0.0.1 并校验 Host / Origin / Bearer。允许、拒绝与错误全部写入本地审计。",
        },
        {
          id: "formats",
          title: "预算化多格式读取",
          description:
            "文本 / 代码、Word、Excel / CSV、PDF、图片、压缩包成员与微信 .dat 统一限制字节、行数、页数与分辨率；返回内容标记为不可信数据。",
        },
        {
          id: "semantic",
          title: "可选语义搜索",
          description:
            "接入 Ollama 或 OpenAI 兼容 Embedding 服务，默认关闭、不内置模型、增量索引；结果混入 ? 搜索，服务不可用自动回退关键词。",
        },
      ],
    },
    {
      id: "mount",
      code: "06",
      title: "系统原生挂载 Mount",
      description: "把 S3 与 Sonar Connect / Daemon 挂载为系统原生磁盘，支持暂存写入与显式冲突保护。",
      items: [
        {
          id: "platforms",
          title: "macOS · Windows · Linux",
          description:
            "macOS 26+ 使用签名 / 公证的 FSKit 扩展，Windows 10/11 使用官方 WinFsp（设置内引导安装），Linux 使用 fuse3；Android / iOS 不提供。",
        },
        {
          id: "storage",
          title: "S3 与 Sonar Connect",
          description: "将 S3 与 Connect / Daemon 设备挂载为系统原生文件系统，本地 App 与终端可直接访问。",
        },
        {
          id: "writable",
          title: "可写暂存与冲突保护",
          description:
            "Copy-on-write 本地暂存，在 fsync / flush / 关闭 / 重命名 / 卸载前提交；Connect 校验 mtime，S3 使用 ETag 条件写或 HEAD 预检，冲突绝不静默覆盖。",
        },
        {
          id: "recovery",
          title: "配额与崩溃恢复",
          description:
            "默认每挂载 1 GiB 暂存配额；提交失败保留暂存，崩溃残留可识别并清理或恢复。",
        },
        {
          id: "cli",
          title: "设置与 CLI",
          description:
            "默认关闭的主开关、依赖检测与重新检测；CLI 提供 mount / unmount / list [--json] / doctor。",
        },
        {
          id: "limits",
          title: "已知限制",
          description:
            "仅支持 S3 与 Sonar Connect / Daemon；S3 不支持原子重命名 / 移动并返回 ENOTSUP；只读连接保持只读。",
        },
      ],
    },
    {
      id: "native",
      code: "07",
      title: "原生 GPU 与平台",
      description: "Go + MyGo 直接绘制，不携带 Electron 或 Chromium；性能与平台边界均有实测数据和门禁。",
      items: [
        {
          id: "gpu",
          title: "Go + MyGo 原生 GPU",
          description: "主窗口、列表、预览与编辑器均由 MyGo GPU 绘制，不携带 Electron 或 Chromium。",
        },
        {
          id: "metrics",
          title: "实测基线",
          description:
            "Apple M1 Pro 基线约 180 ms 冷启动、约 137 MiB 空闲 RSS、9.6 / 11.4 ms 20 万路径搜索 p50 / p95、47.9 MiB 单文件；Linux / Windows 热点数据见性能门禁文档。",
        },
        {
          id: "desktop",
          title: "三端一致与签名",
          description:
            "macOS、Windows、Linux 共用交互模型与快捷键；macOS Developer ID 签名公证，Windows 通过 SignPath Foundation 签名。",
        },
        {
          id: "mobile",
          title: "移动共享端",
          description: "Android 13+ 与 iOS 17+ 通过 Sonar Connect 作为只读共享端；iOS 使用 TestFlight 分发，不提供公开邀请链接。",
        },
        {
          id: "webview",
          title: "WebView 边界",
          description:
            "内置预览与编辑零 WebView；Windows WebView2 与 Linux WebKitGTK 4.1 仅用于可选的第三方 HTML 预览插件。",
        },
      ],
    },
  ],
  en: [
    {
      id: "connect",
      code: "01",
      title: "Unified access layer",
      description:
        "Local drives, remote hosts, LAN shares, object storage and mobile endpoints share one sidebar and host model.",
      items: [
        {
          id: "ssh",
          title: "SSH / SFTP",
          description:
            "Import ~/.ssh/config with multi-hop ProxyJump, known_hosts checks, first-use SHA256 fingerprint trust and change warnings; passwords and encrypted key passphrases live in the system keychain.",
        },
        {
          id: "smb-webdav",
          title: "SMB and WebDAV",
          description:
            "Pure-Go SMB2/3 (read, write, rename, delete and capability downgrade reporting) and WebDAV (HTTP / HTTPS, Basic / Bearer); SFTP, SMB and WebDAV share one host model and credential store.",
        },
        {
          id: "connect",
          title: "Sonar Connect",
          description:
            "Pair with a persistent link or QR code. Same-LAN peers prefer mTLS direct; remote networks fall back to the official or self-hosted relay. Android 13+ and iOS 17+ join as read-only endpoints with revocable scope.",
        },
        {
          id: "storage",
          title: "Object storage",
          description:
            "Built-in AWS S3, Cloudflare R2, Alibaba Cloud OSS, Tencent Cloud COS, Qiniu Kodo, Volcengine TOS plus MinIO / Ceph / custom S3; conditional writes, public links and temporary URLs.",
        },
        {
          id: "rclone",
          title: "rclone import",
          description:
            "Preview and import S3-family, SFTP, SMB and WebDAV devices from rclone.conf; credentials go straight to the system keychain, never plaintext storage.",
        },
        {
          id: "locations",
          title: "Locations & Devices",
          description:
            "Local locations and remote devices share one add dialog, remote favorites with host badges, drag reorder, pinning and offline reconnect.",
        },
      ],
    },
    {
      id: "preview",
      code: "02",
      title: "100% native preview and editing",
      description:
        "Every built-in format is rendered by MyGo natively and never mounts the old built-in WebView plugins; PDF uses embedded PDFium WebAssembly.",
      items: [
        {
          id: "markdown",
          title: "Three-state Markdown",
          description:
            "Native preview, WYSIWYG and source editing. Preview supports GFM, callouts, footnotes and collapsible frontmatter; WYSIWYG supports regular rich text and keeps frontmatter, footnotes, callouts, raw HTML, math and Mermaid as editable source boxes; MDX, reference links or documents over 256 KB fall back to source as a whole with a clear reason. Math shows TeX source and Mermaid shows a highlighted code block; no page scripts execute.",
        },
        {
          id: "code",
          title: "Code and JSON",
          description:
            "Native MyGo editor for dozens of languages and configs across local, SSH, SMB, WebDAV and object storage; no 4 MiB limit, BOM / CRLF preserved, external-change conflict checks.",
        },
        {
          id: "pdf",
          title: "PDF (PDFium WASM)",
          description:
            "Embedded PDFium (WebAssembly) renders directly: streamed Range loading for large remote files, unembedded CJK fonts, thumbnails, outline, full-text search, text copy, zoom, dark invert and encrypted PDFs.",
        },
        {
          id: "office",
          title: "Word / Excel / CSV / TSV",
          description:
            "Native Word layout with outline (collapsed by default), search and zoom; Excel virtual grid with multiple sheets, sort/filter, frozen header, merged cells and TSV copy; virtualized CSV / TSV.",
        },
        {
          id: "images",
          title: "Image preview and standalone editor",
          description:
            "Preview supports zoom, pan, rotate, 1:1 and two-stage clarity. The standalone native editor provides rotate, flip, crop, resize, format conversion, compression, undo/redo and save as while preserving EXIF / ICC.",
        },
        {
          id: "media",
          title: "Audio and video",
          description:
            "Native local and remote players with seek, playback speed, volume / mute, fullscreen and shortcuts; remote video can fall back to a temporary download.",
        },
        {
          id: "archives",
          title: "Archives and extensions",
          description:
            "Multi-column browsing for .zip / .tar.gz / .7z / .rar without extracting and read-only WeChat .dat previews. Third-party preview plugins and CLI adapters remain supported; only third-party HTML plugins may use WebView2 / WebKitGTK.",
        },
      ],
    },
    {
      id: "workflow",
      code: "03",
      title: "Cross-machine workbench",
      description: "Built for switching between hosts, directories and layouts all day.",
      items: [
        {
          id: "tabs-splits",
          title: "Tabs and free splits",
          description:
            "Up to four independent directory panes in one window with vertical, horizontal and drag-edge splits; previews can split right or down too.",
        },
        {
          id: "quickjump",
          title: "Quick Jump",
          description:
            "⌘K / Ctrl+K: / folders · # macOS Finder tags · ? file contents · @host / @all federated search · $ commands. Optional semantic search is off by default with no bundled model and falls back to keywords.",
        },
        {
          id: "command-panel",
          title: "$ command panel",
          description:
            "Run commands in the current local or SSH directory, stream output to a read-only tab and save reusable tool actions. Execution passes allowlist / confirmation policy gates, timeout cancellation and audit. Provider Exec v1 does not enable Daemon / Connect remote execution.",
        },
        {
          id: "workspaces",
          title: "Workspaces",
          description:
            "Gather files and folders from any host into a virtual directory with a two-step editor and shuttle member picker; offline hosts auto-connect.",
        },
        {
          id: "staging",
          title: "Staging Area",
          description:
            "A bottom grid collects files across local, remote and cloud folders with multi-select, select-all, marquee and return; dragging out moves, returning leaves the source untouched.",
        },
        {
          id: "dev-mode",
          title: "Dev Mode",
          description:
            "Opening a Git repository enables tree view, hidden files and a right-hand Dev sidebar for branches / worktrees, Changes diffs, GitHub PRs and the default code editor.",
        },
        {
          id: "sync",
          title: "Sonar Sync",
          description:
            "One-way folder sync to paired S3 / SSH / Sonar Connect targets with automatic reconnect and resume, backed by the Compare / Apply engine.",
        },
        {
          id: "system",
          title: "Finder tags and OS integration",
          description:
            "Native color tags with batch editing; shared clipboard with Finder / Explorer, Open With routing, in-app Trash restore and empty, checksum-verified cross-volume moves.",
        },
      ],
    },
    {
      id: "trust",
      code: "04",
      title: "Operations and safety loop",
      description:
        "Cross-host work should be fast, undoable, auditable and backed by one shared policy and audit store.",
      items: [
        {
          id: "history",
          title: "Operation timeline and cross-session rollback",
          description:
            "Records moves, deletes, overwrites and transfers; history uses a table + detail drawer timeline with search, pagination and cross-session undo.",
        },
        {
          id: "transfer",
          title: "Transfer hardening",
          description: "Bandwidth limits, post-transfer checksums, persistent queue history and retry recovery.",
        },
        {
          id: "compare-apply",
          title: "Compare / Apply and hash confidence",
          description:
            "Provider-agnostic recursive comparison, filters, confidence tiers and two-phase execution with checksums, retries, idempotency and rollback — explicitly separating strong content hashes from weak size+mtime checks.",
        },
        {
          id: "policy-audit",
          title: "Shared policy and audit",
          description:
            "MCP, Provider Exec, transfer, file operations, Sync and rollback share the local policy guard and operation_logs audit store.",
        },
        {
          id: "credentials",
          title: "Credentials and privacy",
          description:
            "Passwords and keys live in the system keychain; CloudOnly iCloud files are never downloaded silently by preview, Sync or MCP.",
        },
      ],
    },
    {
      id: "ai",
      code: "05",
      title: "AI secure file gateway (MCP)",
      description:
        "Let AI clients work with every connected storage and device like local files while Sonar controls permissions, paths and audit.",
      items: [
        {
          id: "everywhere",
          title: "Every connection",
          description:
            "Local files, SSH, SMB, WebDAV, object storage, Sonar Connect and phone share endpoints through one gateway.",
        },
        {
          id: "clients",
          title: "Client configuration",
          description:
            "Built-in setup for Claude Code, Codex CLI, Cursor and Claude Desktop preserves existing MCP servers; the /mcp page also ships five copyable configs including generic headless.",
        },
        {
          id: "tools-resources",
          title: "6 tools / 4 resources",
          description:
            "Tools: sonar_list_hosts, sonar_search, sonar_list_dir, sonar_stat, sonar_read_file, sonar_space_stage. Resources: sonar://hosts, sonar://space, sonar://host/{host_id}/{path}, sonar://wechat/{filter}.",
        },
        {
          id: "permissions",
          title: "Permissions and hardcoded sensitive paths",
          description:
            "Off by default and read-only when enabled; per-host and allowed-root grants. Sensitive paths are blocked before the allowlist by a hardcoded denylist; only Sonar control-plane directories can never be exempted through denylist_exceptions, while other categories accept exact / prefix / glob exceptions.",
        },
        {
          id: "transport",
          title: "Local transport and audit",
          description:
            "Unix Socket (0600) or Windows Named Pipe; optional loopback Streamable HTTP binds 127.0.0.1 and validates Host / Origin / Bearer. Every allow, deny and error is written to local audit.",
        },
        {
          id: "formats",
          title: "Budgeted multi-format reads",
          description:
            "Text / code, Word, Excel / CSV, PDF, images, archive members and WeChat .dat use byte, line, page and resolution budgets; returned content is marked untrusted.",
        },
        {
          id: "semantic",
          title: "Optional semantic search",
          description:
            "Connect Ollama or an OpenAI-compatible embedding service; off by default, no bundled model, incremental indexing, blended into ? search with automatic keyword fallback.",
        },
      ],
    },
    {
      id: "mount",
      code: "06",
      title: "Native OS Mount",
      description:
        "Mount S3 and Sonar Connect / Daemon as native system disks with staged writes and explicit conflict protection.",
      items: [
        {
          id: "platforms",
          title: "macOS · Windows · Linux",
          description:
            "macOS 26+ uses a signed / notarized FSKit extension, Windows 10/11 uses official WinFsp with guided setup, and Linux uses fuse3; Android / iOS do not provide Mount.",
        },
        {
          id: "storage",
          title: "S3 and Sonar Connect",
          description:
            "Mount S3 buckets and Connect / Daemon devices as native file systems readable by local apps and terminals.",
        },
        {
          id: "writable",
          title: "Writable staging and conflict guards",
          description:
            "Copy-on-write local staging commits on fsync / flush / close / rename / unmount. Connect checks mtime; S3 uses ETag conditional writes or a HEAD pre-check. Conflicts never overwrite silently.",
        },
        {
          id: "recovery",
          title: "Quota and crash recovery",
          description:
            "Default quota is 1 GiB per mount; failed commits retain staging, and crash leftovers are detected for cleanup or recovery.",
        },
        {
          id: "cli",
          title: "Settings and CLI",
          description:
            "Default-off master switch with dependency checks and re-checks; CLI provides mount / unmount / list [--json] / doctor.",
        },
        {
          id: "limits",
          title: "Known limits",
          description:
            "S3 and Sonar Connect / Daemon only; S3 has no atomic rename / move and returns ENOTSUP; read-only connections stay read-only.",
        },
      ],
    },
    {
      id: "native",
      code: "07",
      title: "Native GPU and platforms",
      description:
        "Go + MyGo draw directly with no Electron or Chromium; performance and platform boundaries are measured and gated.",
      items: [
        {
          id: "gpu",
          title: "Go + MyGo native GPU",
          description:
            "Main window, lists, previews and editors are painted by MyGo GPU with no Electron or Chromium runtime.",
        },
        {
          id: "metrics",
          title: "Measured baseline",
          description:
            "Apple M1 Pro baseline: ~180 ms cold start, ~137 MiB idle RSS, 9.6 / 11.4 ms p50 / p95 over 200k paths, 47.9 MiB single binary; Linux / Windows hotpath data is in the performance gate.",
        },
        {
          id: "desktop",
          title: "Three-desktop consistency and signing",
          description:
            "macOS, Windows and Linux share one interaction model and shortcuts. macOS uses Developer ID signing and notarization; Windows is signed through SignPath Foundation.",
        },
        {
          id: "mobile",
          title: "Mobile endpoints",
          description:
            "Android 13+ and iOS 17+ join through Sonar Connect as read-only endpoints; iOS is distributed through TestFlight with no public invite link.",
        },
        {
          id: "webview",
          title: "WebView boundary",
          description:
            "Built-in previews and editors use zero WebView; Windows WebView2 and Linux WebKitGTK 4.1 serve optional third-party HTML preview plugins only.",
        },
      ],
    },
  ],
};
