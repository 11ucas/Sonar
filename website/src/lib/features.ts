import type { Lang } from "./assets";

export type FeatureStage = "new" | "rebuilt" | "core";

export interface FeatureItem {
  id: string;
  title: string;
  description: string;
  stage: FeatureStage;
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
  filterAll: string;
  filterV1: string;
  stageLabels: Record<FeatureStage, string>;
  footnote: string;
}

export const featuresPageCopyByLang: Record<Lang, FeaturesPageCopy> = {
  zh: {
    eyebrow: "SONAR 1.0 · FEATURE MANUAL",
    title: "全部能力与边界，一目了然。",
    subtitle:
      "按模块查阅 Sonar 1.0 的既有核心底座与 1.0 新增 / 重建能力，包括每一项技术的真实边界与已知限制。",
    tocLabel: "目录",
    versionLabel: "V1.0 · 2026-12",
    backHome: "返回首页",
    download: "下载 Sonar 1.0",
    mcpCta: "打开 MCP 指南",
    filterAll: "全部能力",
    filterV1: "仅看 1.0 新增与重建",
    stageLabels: {
      new: "1.0 NEW",
      rebuilt: "1.0 REBUILT",
      core: "CORE",
    },
    footnote:
      "Mount 仅支持 S3 与 Sonar Connect / Daemon，需要 macOS 26+ FSKit、Windows 官方 WinFsp 或 Linux fuse3，且默认关闭；Android 与 iOS 仅作为只读 Sonar Connect 共享端。Windows WebView2 与 Linux WebKitGTK 4.1 仅用于可选第三方 HTML 预览插件。",
  },
  en: {
    eyebrow: "SONAR 1.0 · FEATURE MANUAL",
    title: "Every capability and boundary, in one manual.",
    subtitle:
      "Browse Sonar 1.0's core foundation alongside everything added or rebuilt for 1.0, including exact technical boundaries and known limits.",
    tocLabel: "Index",
    versionLabel: "V1.0 · 2026-12",
    backHome: "Back to home",
    download: "Download Sonar 1.0",
    mcpCta: "Open MCP guide",
    filterAll: "All capabilities",
    filterV1: "1.0 new & rebuilt only",
    stageLabels: {
      new: "1.0 NEW",
      rebuilt: "1.0 REBUILT",
      core: "CORE",
    },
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
          stage: "rebuilt",
          description:
            "导入 ~/.ssh/config，支持 ProxyJump 多跳、known_hosts 校验、首次信任 SHA256 指纹确认与指纹变化告警；登录密码与加密私钥口令进入系统钥匙串。",
        },
        {
          id: "smb-webdav",
          title: "SMB 与 WebDAV",
          stage: "new",
          description:
            "纯 Go SMB2/3（读写、重命名、删除与能力降级声明）与 WebDAV（HTTP / HTTPS、Basic / Bearer）；SFTP / SMB / WebDAV 共用统一主机模型与凭据。",
        },
        {
          id: "connect",
          title: "Sonar Connect",
          stage: "rebuilt",
          description:
            "持久链接或二维码配对；同局域网优先 mTLS 直连，跨网自动回落官方或自建中转。Android 13+ 与 iOS 17+ 作为只读共享端，支持进程回收自动恢复与离线即时重连。",
        },
        {
          id: "storage",
          title: "对象存储",
          stage: "core",
          description:
            "内置 AWS S3、Cloudflare R2、阿里云 OSS、腾讯云 COS、七牛云 Kodo、火山引擎 TOS，以及 MinIO / Ceph / 自定义 S3；条件写保护、公开外链与临时链接。",
        },
        {
          id: "rclone",
          title: "rclone 导入",
          stage: "new",
          description:
            "从 rclone.conf 预览并导入 S3 系 / SFTP / SMB / WebDAV 设备，凭据直入系统钥匙串，不落明文数据库。",
        },
        {
          id: "locations",
          title: "位置与设备",
          stage: "rebuilt",
          description:
            "移除旧版左上角设备切换，本机位置与远程设备统一收纳于侧边栏并共用添加弹窗；远程收藏带主机徽标，支持拖拽排序、置顶与悬停连接卡片。",
        },
      ],
    },
    {
      id: "preview",
      code: "02",
      title: "100% 原生预览与编辑",
      description:
        "内置格式全部由 MyGo 原生 GPU 渲染，彻底移除旧版内置 WebView 插件；PDF 使用内嵌 PDFium WebAssembly。",
      items: [
        {
          id: "markdown",
          title: "Markdown 三态",
          stage: "rebuilt",
          description:
            "原生预览、所见即所得与源码三态切换。预览支持 GFM、Callout、脚注与可折叠 frontmatter；所见即所得支持常规富文本，frontmatter、脚注、Callout、原始 HTML、公式与 Mermaid 保留为可编辑源码框；MDX、引用式链接或超过 256 KB 的文档整篇回退源码并说明原因。公式显示 TeX 源码、Mermaid 显示高亮代码块，不执行页面脚本。",
        },
        {
          id: "code",
          title: "代码与 JSON",
          stage: "rebuilt",
          description:
            "原生 MyGo 编辑器覆盖几十种语言与配置文件，本地和 SSH / SMB / WebDAV / 对象存储均可原地保存，移除 4 MiB 限制，保留 BOM / CRLF 并检测外部修改冲突，JSON 支持格式化与压缩。",
        },
        {
          id: "pdf",
          title: "PDF（PDFium WASM）",
          stage: "rebuilt",
          description:
            "内嵌 PDFium（WebAssembly）直接绘制：远程大文件 Range 流式加载、未嵌入中文字体、缩略图、大纲、全文搜索、文本复制、缩放、暗色反色与加密 PDF 密码输入。",
        },
        {
          id: "office",
          title: "Word / Excel / CSV / TSV",
          stage: "rebuilt",
          description:
            "Word 原生排版、嵌套表格、大纲（默认收起）、查找与缩放；Excel 虚拟网格支持多表懒加载、排序筛选、冻结首行、合并单元格与 TSV 复制；CSV / TSV 虚拟滚动。",
        },
        {
          id: "images",
          title: "图片预览与独立编辑器",
          stage: "rebuilt",
          description:
            "预览支持缩放、拖拽、旋转、1:1 与两级清晰度；独立原生编辑器提供旋转、翻转、裁剪、调整大小、格式转换、压缩、撤销重做与另存为，全程保留 EXIF / ICC。",
        },
        {
          id: "media",
          title: "音频与视频",
          stage: "rebuilt",
          description:
            "原生本地与远程播放器，支持进度拖动、倍速、音量 / 静音、全屏与快捷键；远程视频失败时可临时下载后播放。",
        },
        {
          id: "archives",
          title: "压缩包与扩展",
          stage: "core",
          description:
            "多栏浏览 .zip / .tar.gz / .7z / .rar 无需解压，微信 .dat 只读预览；第三方预览插件与 CLI 适配器保持兼容，仅第三方 HTML 插件可能使用 WebView2 / WebKitGTK 4.1。",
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
          stage: "core",
          description:
            "单窗口最多 4 个独立目录窗格，支持垂直、水平与拖拽贴边分屏；预览区也可向右或向下分屏。",
        },
        {
          id: "quickjump",
          title: "Quick Jump",
          stage: "rebuilt",
          description:
            "⌘K / Ctrl+K：/ 目录 · # macOS Finder 标签 · ? 正文 · @host / @all 联邦搜索 · $ 命令。可选语义搜索默认关闭、不内置模型，服务失败自动回退关键词。",
        },
        {
          id: "command-panel",
          title: "$ 命令面板",
          stage: "new",
          description:
            "在当前本机或 SSH 目录执行命令，流式输出到只读标签页并保存为工具动作；经过白名单 / 确认策略门、超时取消与审计。Provider Exec v1 仅覆盖本机与 SSH。",
        },
        {
          id: "workspaces",
          title: "工作区 Workspaces",
          stage: "new",
          description:
            "把任意主机的文件与文件夹汇聚到虚拟目录；两步编辑器与左右穿梭框选择成员，离线主机自动尝试连接。",
        },
        {
          id: "staging",
          title: "暂存区 Staging Area",
          stage: "rebuilt",
          description:
            "底部小网格跨本机、远端与云桶收集文件，支持多选、全选、框选与归位；拖出即移动，归位不移动源文件。",
        },
        {
          id: "dev-mode",
          title: "Dev Mode",
          stage: "core",
          description:
            "打开 Git 仓库自动启用树形视图、隐藏文件与右侧 Dev 侧栏，管理分支 / worktree、Changes diff、GitHub PR 与默认代码编辑器。",
        },
        {
          id: "sync",
          title: "Sonar Sync",
          stage: "rebuilt",
          description:
            "单向文件夹同步到已配对的 S3 / SSH / Sonar Connect 目标，离线自动重连与续传，底层复用 Compare / Apply 引擎。",
        },
        {
          id: "system",
          title: "Finder 标签与系统集成",
          stage: "core",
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
          stage: "new",
          description:
            "记录移动、删除、覆盖与传输；操作历史采用表格 + 抽屉详情，支持搜索、分页与跨会话撤销。",
        },
        {
          id: "transfer",
          title: "传输加固",
          stage: "new",
          description: "带宽限制、完成后校验和、持久化队列历史与重试恢复。",
        },
        {
          id: "compare-apply",
          title: "Compare / Apply 与哈希置信度",
          stage: "new",
          description:
            "跨 Provider 递归对比、过滤、置信度分级与两阶段执行；支持校验和、重试、幂等并联动回滚，明确区分强内容哈希与弱 size+mtime 比较。",
        },
        {
          id: "policy-audit",
          title: "共享策略与审计",
          stage: "new",
          description:
            "MCP、Provider Exec、传输、文件操作、Sync 与回滚统一复用本地策略守卫和 operation_logs 审计存储。",
        },
        {
          id: "credentials",
          title: "凭据与隐私",
          stage: "core",
          description:
            "密码与密钥进入系统钥匙串；iCloud CloudOnly 文件不会被预览、同步或 MCP 静默下载。",
        },
      ],
    },
    {
      id: "ai",
      code: "05",
      title: "AI 安全文件网关（MCP）",
      description:
        "让 AI 客户端像访问本地文件一样访问全部已连接存储与设备，但权限、路径与审计始终由 Sonar 管控。",
      items: [
        {
          id: "everywhere",
          title: "覆盖所有连接",
          stage: "new",
          description: "本机、SSH、SMB、WebDAV、对象存储、Sonar Connect 与手机共享端统一暴露。",
        },
        {
          id: "clients",
          title: "客户端配置",
          stage: "new",
          description:
            "内置 Claude Code、Codex CLI、Cursor、Claude Desktop 一键写入（保留已有 MCP 服务器），并提供 /mcp 专题页的 5 套可复制配置（含通用 headless）。",
        },
        {
          id: "tools-resources",
          title: "6 工具 / 4 资源",
          stage: "new",
          description:
            "工具：sonar_list_hosts、sonar_search、sonar_list_dir、sonar_stat、sonar_read_file、sonar_space_stage；资源：sonar://hosts、sonar://space、sonar://host/{host_id}/{path}、sonar://wechat/{filter}。",
        },
        {
          id: "permissions",
          title: "权限与硬编码敏感路径",
          stage: "new",
          description:
            "默认关闭、开启后默认只读；按设备和根目录授权，敏感路径在允许列表前硬编码拦截；仅 Sonar 控制面目录永远不可通过 denylist_exceptions 放行，其余类别可按精确 / 前缀 / glob 配置例外。",
        },
        {
          id: "transport",
          title: "本机通信与审计",
          stage: "new",
          description:
            "Unix Socket（0600）或 Windows Named Pipe；可选回环 Streamable HTTP 仅绑定 127.0.0.1 并校验 Host / Origin / Bearer。允许、拒绝与错误全部写入本地审计。",
        },
        {
          id: "formats",
          title: "预算化多格式读取",
          stage: "new",
          description:
            "文本 / 代码、Word、Excel / CSV、PDF、图片、压缩包成员与微信 .dat 统一限制字节、行数、页数与分辨率；返回内容标记 untrusted_content。",
        },
        {
          id: "semantic",
          title: "可选语义搜索",
          stage: "new",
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
          stage: "new",
          description:
            "macOS 26+ 使用签名 / 公证的 FSKit 扩展，Windows 10/11 使用官方 WinFsp（设置内引导安装），Linux 使用 fuse3；Android / iOS 不提供。",
        },
        {
          id: "storage",
          title: "S3 与 Sonar Connect",
          stage: "new",
          description: "将 S3 与 Connect / Daemon 设备挂载为系统原生文件系统，本地 App 与终端可直接访问。",
        },
        {
          id: "writable",
          title: "可写暂存与冲突保护",
          stage: "new",
          description:
            "Copy-on-write 本地暂存，在 fsync / flush / 关闭 / 重命名 / 卸载前提交；Connect 校验 mtime，S3 使用 ETag 条件写或 HEAD 预检，冲突绝不静默覆盖。",
        },
        {
          id: "recovery",
          title: "配额与崩溃恢复",
          stage: "new",
          description:
            "默认每挂载 1 GiB 暂存配额；提交失败保留暂存，崩溃残留可识别并清理或恢复。",
        },
        {
          id: "cli",
          title: "设置与 CLI",
          stage: "new",
          description:
            "默认关闭的主开关、依赖检测与重新检测；CLI 提供 mount / unmount / list [--json] / doctor。",
        },
        {
          id: "limits",
          title: "已知限制",
          stage: "new",
          description:
            "仅支持 S3 与 Sonar Connect / Daemon；S3 不支持原子重命名 / 移动并返回 ENOTSUP；只读连接保持只读。",
        },
      ],
    },
    {
      id: "native",
      code: "07",
      title: "原生 GPU、性能与平台",
      description: "Go + MyGo 直接绘制，不携带 Electron 或 Chromium；性能、体验与平台边界均有实测门禁。",
      items: [
        {
          id: "gpu",
          title: "Go + MyGo 原生 GPU",
          stage: "core",
          description: "主窗口、列表、预览与编辑器均由 MyGo GPU 绘制，无 Electron / Chromium，CGO_ENABLED=0 单文件分发。",
        },
        {
          id: "metrics",
          title: "实测基线与性能门禁",
          stage: "rebuilt",
          description:
            "Apple M1 Pro 基线约 180 ms 冷启动、约 137 MiB 空闲 RSS、9.6 / 11.4 ms 20 万路径搜索 p50 / p95、47.9 MiB 单文件；万级目录改用 FSEvents 与批量列举优化，三端热点数据见 perf-gate。",
        },
        {
          id: "liquid-glass",
          title: "液态玻璃组件与矢量图标",
          stage: "rebuilt",
          description:
            "设置页、工具栏、弹窗与编辑器采用开源 MyGo Liquid Glass 组件；文件与文件夹改用 macOS 风格内置矢量图标并优化大目录浏览性能。",
        },
        {
          id: "linux-updater",
          title: "Linux 路径索引与断点续传更新",
          stage: "rebuilt",
          description:
            "为缺少系统索引的 Linux 桌面与无头 Daemon 新增轻量路径索引回退；应用内更新与 Connect 请求支持断点续传、重试及系统代理（含 PAC）。",
        },
        {
          id: "mobile",
          title: "移动共享端（Android & iOS）",
          stage: "new",
          description:
            "Android 13+ 与新增 iOS 17+（iPhone & iPad，TestFlight 分发、不提供公开邀请链接）作为只读 Sonar Connect 共享端，不提供 Mount。",
        },
        {
          id: "signing-license",
          title: "代码签名、WebView 边界与 Apache-2.0",
          stage: "rebuilt",
          description:
            "macOS 使用 Apple Developer ID 签名公证，Windows 通过 SignPath Foundation 签名；内置预览零 WebView（WebView2 / WebKitGTK 4.1 仅用于可选第三方 HTML 插件）；1.0 起采用 Apache-2.0 协议并附 NOTICE。",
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
          stage: "rebuilt",
          description:
            "Import ~/.ssh/config with multi-hop ProxyJump, known_hosts checks, first-use SHA256 fingerprint trust and change warnings; passwords and encrypted key passphrases live in the system keychain.",
        },
        {
          id: "smb-webdav",
          title: "SMB and WebDAV",
          stage: "new",
          description:
            "Pure-Go SMB2/3 (read, write, rename, delete and capability downgrade reporting) and WebDAV (HTTP / HTTPS, Basic / Bearer); SFTP, SMB and WebDAV share one host model and credential store.",
        },
        {
          id: "connect",
          title: "Sonar Connect",
          stage: "rebuilt",
          description:
            "Pair with a persistent link or QR code. Same-LAN peers prefer mTLS direct; remote networks fall back to official or self-hosted relays. Android 13+ and iOS 17+ join as read-only endpoints with auto-resume and instant reconnect.",
        },
        {
          id: "storage",
          title: "Object storage",
          stage: "core",
          description:
            "Built-in AWS S3, Cloudflare R2, Alibaba Cloud OSS, Tencent Cloud COS, Qiniu Kodo, Volcengine TOS plus MinIO / Ceph / custom S3; conditional writes, public links and temporary URLs.",
        },
        {
          id: "rclone",
          title: "rclone import",
          stage: "new",
          description:
            "Preview and import S3-family, SFTP, SMB and WebDAV devices from rclone.conf; credentials go straight to the system keychain, never plaintext storage.",
        },
        {
          id: "locations",
          title: "Locations & Devices",
          stage: "rebuilt",
          description:
            "Unified sidebar merges local locations and remote devices with a shared add dialog, host-badged favorites, drag reorder, pinning and hover connection details.",
        },
      ],
    },
    {
      id: "preview",
      code: "02",
      title: "100% native preview and editing",
      description:
        "Every built-in format is rendered natively by MyGo with zero built-in WebView plugins; PDF uses embedded PDFium WebAssembly.",
      items: [
        {
          id: "markdown",
          title: "Three-state Markdown",
          stage: "rebuilt",
          description:
            "Native preview, WYSIWYG and source editing. Preview supports GFM, callouts, footnotes and collapsible frontmatter; WYSIWYG supports regular rich text and keeps frontmatter, footnotes, callouts, raw HTML, math and Mermaid as editable source boxes; MDX, reference links or documents over 256 KB fall back to source as a whole with a clear reason. Math shows TeX source and Mermaid shows a highlighted code block; no page scripts execute.",
        },
        {
          id: "code",
          title: "Code and JSON",
          stage: "rebuilt",
          description:
            "Native MyGo editor for dozens of languages and configs across local, SSH, SMB, WebDAV and object storage; no 4 MiB limit, BOM / CRLF preserved, external-change conflict checks and native JSON format / minify.",
        },
        {
          id: "pdf",
          title: "PDF (PDFium WASM)",
          stage: "rebuilt",
          description:
            "Embedded PDFium (WebAssembly) renders directly: streamed Range loading for large remote files, unembedded CJK fonts, thumbnails, outline, full-text search, text copy, zoom, dark invert and encrypted PDFs.",
        },
        {
          id: "office",
          title: "Word / Excel / CSV / TSV",
          stage: "rebuilt",
          description:
            "Native Word layout with nested tables, outline (collapsed by default), search and zoom; Excel virtual grid with lazy sheets, sort/filter, frozen header, merged cells and TSV copy; virtualized CSV / TSV.",
        },
        {
          id: "images",
          title: "Image preview and standalone editor",
          stage: "rebuilt",
          description:
            "Preview supports zoom, pan, rotate, 1:1 and two-stage clarity. The standalone native editor provides rotate, flip, crop, resize, format conversion, compression, undo/redo and Save As while preserving EXIF / ICC.",
        },
        {
          id: "media",
          title: "Audio and video",
          stage: "rebuilt",
          description:
            "Native local and remote players with seek, playback speed, volume / mute, fullscreen and shortcuts; remote video can fall back to a temporary download.",
        },
        {
          id: "archives",
          title: "Archives and extensions",
          stage: "core",
          description:
            "Multi-column browsing for .zip / .tar.gz / .7z / .rar without extracting and read-only WeChat .dat previews. Third-party preview plugins and CLI adapters remain supported; only third-party HTML plugins may use WebView2 / WebKitGTK 4.1.",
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
          stage: "core",
          description:
            "Up to four independent directory panes in one window with vertical, horizontal and drag-edge splits; previews can split right or down too.",
        },
        {
          id: "quickjump",
          title: "Quick Jump",
          stage: "rebuilt",
          description:
            "⌘K / Ctrl+K: / folders · # macOS Finder tags · ? file contents · @host / @all federated search · $ commands. Optional semantic search is off by default with no bundled model and falls back to keywords.",
        },
        {
          id: "command-panel",
          title: "$ command panel",
          stage: "new",
          description:
            "Run commands in the current local or SSH directory, stream output to a read-only tab and save reusable tool actions behind allowlist / confirmation gates, timeout cancellation and audit. Provider Exec v1 covers local and SSH only.",
        },
        {
          id: "workspaces",
          title: "Workspaces",
          stage: "new",
          description:
            "Gather files and folders from any host into a virtual directory with a two-step editor and shuttle member picker; offline hosts auto-connect.",
        },
        {
          id: "staging",
          title: "Staging Area",
          stage: "rebuilt",
          description:
            "A bottom grid collects files across local, remote and cloud folders with multi-select, select-all, marquee and return; dragging out moves, returning leaves the source untouched.",
        },
        {
          id: "dev-mode",
          title: "Dev Mode",
          stage: "core",
          description:
            "Opening a Git repository enables tree view, hidden files and a right-hand Dev sidebar for branches / worktrees, Changes diffs, GitHub PRs and the default code editor.",
        },
        {
          id: "sync",
          title: "Sonar Sync",
          stage: "rebuilt",
          description:
            "One-way folder sync to paired S3 / SSH / Sonar Connect targets with automatic reconnect and resume, backed by the Compare / Apply engine.",
        },
        {
          id: "system",
          title: "Finder tags and OS integration",
          stage: "core",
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
          stage: "new",
          description:
            "Records moves, deletes, overwrites and transfers; history uses a table + detail drawer timeline with search, pagination and cross-session undo.",
        },
        {
          id: "transfer",
          title: "Transfer hardening",
          stage: "new",
          description: "Bandwidth limits, post-transfer checksums, persistent queue history and retry recovery.",
        },
        {
          id: "compare-apply",
          title: "Compare / Apply and hash confidence",
          stage: "new",
          description:
            "Provider-agnostic recursive comparison, filters, confidence tiers and two-phase execution with checksums, retries, idempotency and rollback — explicitly separating strong content hashes from weak size+mtime checks.",
        },
        {
          id: "policy-audit",
          title: "Shared policy and audit",
          stage: "new",
          description:
            "MCP, Provider Exec, transfer, file operations, Sync and rollback share the local policy guard and operation_logs audit store.",
        },
        {
          id: "credentials",
          title: "Credentials and privacy",
          stage: "core",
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
          stage: "new",
          description:
            "Local files, SSH, SMB, WebDAV, object storage, Sonar Connect and phone share endpoints through one gateway.",
        },
        {
          id: "clients",
          title: "Client configuration",
          stage: "new",
          description:
            "Built-in setup for Claude Code, Codex CLI, Cursor and Claude Desktop preserves existing MCP servers; the /mcp page also ships five copyable configs including generic headless.",
        },
        {
          id: "tools-resources",
          title: "6 tools / 4 resources",
          stage: "new",
          description:
            "Tools: sonar_list_hosts, sonar_search, sonar_list_dir, sonar_stat, sonar_read_file, sonar_space_stage. Resources: sonar://hosts, sonar://space, sonar://host/{host_id}/{path}, sonar://wechat/{filter}.",
        },
        {
          id: "permissions",
          title: "Permissions and hardcoded sensitive paths",
          stage: "new",
          description:
            "Off by default and read-only when enabled; per-host and allowed-root grants. Sensitive paths are blocked before the allowlist by a hardcoded denylist; only Sonar control-plane directories can never be exempted through denylist_exceptions, while other categories accept exact / prefix / glob exceptions.",
        },
        {
          id: "transport",
          title: "Local transport and audit",
          stage: "new",
          description:
            "Unix Socket (0600) or Windows Named Pipe; optional loopback Streamable HTTP binds 127.0.0.1 and validates Host / Origin / Bearer. Every allow, deny and error is written to local audit.",
        },
        {
          id: "formats",
          title: "Budgeted multi-format reads",
          stage: "new",
          description:
            "Text / code, Word, Excel / CSV, PDF, images, archive members and WeChat .dat use byte, line, page and resolution budgets; returned content is marked untrusted_content.",
        },
        {
          id: "semantic",
          title: "Optional semantic search",
          stage: "new",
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
          stage: "new",
          description:
            "macOS 26+ uses a signed / notarized FSKit extension, Windows 10/11 uses official WinFsp with guided setup, and Linux uses fuse3; Android / iOS do not provide Mount.",
        },
        {
          id: "storage",
          title: "S3 and Sonar Connect",
          stage: "new",
          description:
            "Mount S3 buckets and Connect / Daemon devices as native file systems readable by local apps and terminals.",
        },
        {
          id: "writable",
          title: "Writable staging and conflict guards",
          stage: "new",
          description:
            "Copy-on-write local staging commits on fsync / flush / close / rename / unmount. Connect checks mtime; S3 uses ETag conditional writes or a HEAD pre-check. Conflicts never overwrite silently.",
        },
        {
          id: "recovery",
          title: "Quota and crash recovery",
          stage: "new",
          description:
            "Default quota is 1 GiB per mount; failed commits retain staging, and crash leftovers are detected for cleanup or recovery.",
        },
        {
          id: "cli",
          title: "Settings and CLI",
          stage: "new",
          description:
            "Default-off master switch with dependency checks and re-checks; CLI provides mount / unmount / list [--json] / doctor.",
        },
        {
          id: "limits",
          title: "Known limits",
          stage: "new",
          description:
            "S3 and Sonar Connect / Daemon only; S3 has no atomic rename / move and returns ENOTSUP; read-only connections stay read-only.",
        },
      ],
    },
    {
      id: "native",
      code: "07",
      title: "Native GPU, speed and platforms",
      description:
        "Go + MyGo draw directly with no Electron or Chromium; performance, UX and platform boundaries are measured and gated.",
      items: [
        {
          id: "gpu",
          title: "Go + MyGo native GPU",
          stage: "core",
          description:
            "Main window, lists, previews and editors are painted by MyGo GPU with no Electron or Chromium, packaged as a single CGO_ENABLED=0 binary.",
        },
        {
          id: "metrics",
          title: "Measured baseline & perf-gate",
          stage: "rebuilt",
          description:
            "Apple M1 Pro baseline: ~180 ms cold start, ~137 MiB idle RSS, 9.6 / 11.4 ms p50 / p95 over 200k paths, 47.9 MiB single binary; 10k-dir FSEvents & bulk listing optimizations with cross-platform perf-gate.",
        },
        {
          id: "liquid-glass",
          title: "Liquid Glass & vector icons",
          stage: "rebuilt",
          description:
            "Settings, toolbar, modals and editors use the open-source MyGo Liquid Glass components; files and folders render built-in macOS-style vector icons.",
        },
        {
          id: "linux-updater",
          title: "Linux path index & resilient updater",
          stage: "rebuilt",
          description:
            "Lightweight path-index fallback restores global and federated search on Linux desktops and headless Daemons; updates and Connect follow system proxies (including PAC) with resume and retry.",
        },
        {
          id: "mobile",
          title: "Mobile endpoints (Android & iOS)",
          stage: "new",
          description:
            "Android 13+ and new iOS 17+ (iPhone & iPad via TestFlight with no public invite link) join as read-only Sonar Connect endpoints without Mount.",
        },
        {
          id: "signing-license",
          title: "Code signing, WebView boundary & Apache-2.0",
          stage: "rebuilt",
          description:
            "macOS uses Apple Developer ID signing and notarization; Windows is signed through SignPath Foundation. Built-in previews use zero WebView (WebView2 / WebKitGTK 4.1 serve optional third-party HTML plugins only); v1.0 adopts Apache-2.0 with NOTICE.",
        },
      ],
    },
  ],
};
