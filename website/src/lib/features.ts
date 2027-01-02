import type { Lang } from "./assets";

export type FeatureBadge = "1.0 NEW" | "1.0 REBUILT" | "CORE";

export interface FeatureItem {
  id: string;
  title: string;
  description: string;
  badge: FeatureBadge;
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
  filterLabel: string;
  allLabel: string;
  v1FilterLabel: string;
  versionLabel: string;
  backHome: string;
  download: string;
  mcpCta: string;
  footnote: string;
}

export const featuresPageCopyByLang: Record<Lang, FeaturesPageCopy> = {
  zh: {
    eyebrow: "SONAR 1.0 / ENGINEERING MANUAL",
    title: "每一项能力，都写清边界。",
    subtitle:
      "按模块查阅 Sonar 1.0 的已有核心能力、新增能力与重建能力；只保留经过验证的行为和明确的已知限制。",
    tocLabel: "手册目录",
    filterLabel: "筛选能力",
    allLabel: "全部",
    v1FilterLabel: "仅看 1.0 新增与重建",
    versionLabel: "V1.0 · 2026-12",
    backHome: "返回首页",
    download: "下载 Sonar 1.0",
    mcpCta: "打开 MCP 手册",
    footnote:
      "Mount 仅支持 S3 与 Sonar Connect / Daemon，需要 macOS 26+ FSKit、Windows 官方 WinFsp 或 Linux fuse3，且默认关闭。Android 与 iOS 仅作为只读 Sonar Connect 共享端。内置预览与编辑零 WebView；Windows WebView2 与 Linux WebKitGTK 4.1 仅服务于可选的第三方 HTML 预览插件。",
  },
  en: {
    eyebrow: "SONAR 1.0 / ENGINEERING MANUAL",
    title: "Every capability, with its boundary written down.",
    subtitle:
      "Browse the verified core, new and rebuilt capabilities of Sonar 1.0 by module, including the exact behavior and known limits.",
    tocLabel: "Manual index",
    filterLabel: "Filter capabilities",
    allLabel: "All",
    v1FilterLabel: "1.0 new & rebuilt only",
    versionLabel: "V1.0 · 2026-12",
    backHome: "Back to home",
    download: "Download Sonar 1.0",
    mcpCta: "Open the MCP manual",
    footnote:
      "Mount supports S3 and Sonar Connect / Daemon only, requires macOS 26+ FSKit, official WinFsp on Windows or fuse3 on Linux, and starts off by default. Android and iOS are read-only Sonar Connect endpoints. Built-in preview and editing use zero WebView; Windows WebView2 and Linux WebKitGTK 4.1 serve optional third-party HTML preview plugins only.",
  },
};

export const featureGroupsByLang: Record<Lang, FeatureGroup[]> = {
  zh: [
    {
      id: "connect",
      code: "01",
      title: "统一接入层",
      description: "本机、远程主机、局域网共享、对象存储与移动共享端共用一个侧边栏与主机模型。",
      items: [
        {
          id: "ssh",
          title: "SSH / SFTP",
          badge: "CORE",
          description:
            "零部署直连；导入 ~/.ssh/config，支持多跳 ProxyJump、known_hosts 校验、首次信任 SHA256 指纹确认与变化告警；登录密码和加密私钥口令进入系统钥匙串。",
        },
        {
          id: "smb-webdav",
          title: "SMB 2/3 与 WebDAV",
          badge: "1.0 NEW",
          description:
            "纯 Go SMB2/3，支持读写、重命名、删除与能力降级声明；WebDAV 支持 HTTP / HTTPS 与 Basic / Bearer 凭据；两者与 SFTP 共用统一网络主机模型和钥匙串存储。",
        },
        {
          id: "connect",
          title: "Sonar Connect",
          badge: "CORE",
          description:
            "持久链接或二维码配对；同局域网优先 mTLS 直连，跨网自动回落官方或自建中转。Android 13+ 与 iOS 17+ 作为只读共享端，共享范围可随时收回。",
        },
        {
          id: "storage",
          title: "对象存储",
          badge: "CORE",
          description:
            "内置 AWS S3、Cloudflare R2、阿里云 OSS、腾讯云 COS、七牛云 Kodo、火山引擎 TOS，并支持 MinIO / Ceph / 自定义 S3；提供条件写保护、公开外链与临时链接。",
        },
        {
          id: "rclone",
          title: "rclone.conf 导入",
          badge: "1.0 NEW",
          description:
            "导入前预览映射结果，可将支持的 S3 系、SFTP、SMB 与 WebDAV 设备写入 Sonar；凭据直接进入系统钥匙串，不落明文数据库。",
        },
        {
          id: "locations",
          title: "位置与设备",
          badge: "1.0 REBUILT",
          description:
            "本机位置与远程设备统一管理并共用添加弹窗；远程收藏并入常用位置并带主机徽标，支持拖拽排序、置顶与离线重连。",
        },
      ],
    },
    {
      id: "preview",
      code: "02",
      title: "100% 原生预览与编辑",
      description:
        "所有内置预览与编辑均由 MyGo 原生 GPU 绘制，不挂载旧版内置 WebView 插件；PDF 使用内嵌 PDFium WebAssembly。",
      items: [
        {
          id: "markdown",
          title: "Markdown 三态",
          badge: "1.0 REBUILT",
          description:
            "原生预览、所见即所得与源码三态。预览支持 GFM 表格、任务清单、Callout、脚注、代码高亮、大纲与可折叠 frontmatter；公式显示 TeX 源码、Mermaid 显示高亮代码块。WYSIWYG 中无法无损往返的 frontmatter、脚注、Callout、原始 HTML、公式与 Mermaid 保留为可编辑源码框；MDX、引用式链接或超过 256 KB 的文档整篇回退源码并说明原因。不执行页面脚本。",
        },
        {
          id: "code",
          title: "代码与 JSON",
          badge: "1.0 REBUILT",
          description:
            "覆盖本地、SSH、SMB、WebDAV 与对象存储上的几十种语言和配置文件；移除 4 MiB 限制，保留 BOM / CRLF，保存前检查外部修改冲突，JSON 支持格式化与压缩。",
        },
        {
          id: "pdf",
          title: "PDF（PDFium WASM）",
          badge: "1.0 REBUILT",
          description:
            "内嵌 PDFium WebAssembly 直接绘制：远程大文件 Range 流式加载、未嵌入中文字体、缩略图、大纲、全文搜索、文本复制、缩放、暗色反色与加密 PDF。",
        },
        {
          id: "office",
          title: "Word / Excel / CSV / TSV",
          badge: "1.0 REBUILT",
          description:
            "Word 原生排版支持段落样式、列表、合并 / 嵌套表格、图片、链接、大纲（默认收起）、查找与缩放；Excel 虚拟网格支持多工作表、排序筛选、冻结首行、合并单元格与 TSV 复制；CSV / TSV 虚拟滚动。",
        },
        {
          id: "images",
          title: "图片预览与独立编辑器",
          badge: "1.0 REBUILT",
          description:
            "预览支持缩放、拖拽、旋转、1:1 与两级清晰度；独立原生编辑器支持旋转、翻转、裁剪、调整大小、格式转换、压缩、撤销重做与另存为，并保留 EXIF / ICC。",
        },
        {
          id: "media",
          title: "音频与视频",
          badge: "1.0 REBUILT",
          description:
            "原生本地与远程播放器，支持进度拖动、倍速、音量 / 静音、全屏与快捷键；远程视频播放失败时可临时下载后播放。",
        },
        {
          id: "archives",
          title: "压缩包与扩展边界",
          badge: "1.0 REBUILT",
          description:
            "多栏浏览 .zip / .tar.gz / .7z / .rar 无需解压，微信 .dat 只读预览，保留第三方预览插件与 CLI 适配器。WebView2 与 WebKitGTK 4.1 仅用于可选的第三方 HTML 预览插件。",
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
          badge: "CORE",
          description:
            "单窗口最多 4 个独立目录窗格，支持垂直、水平与边缘拖拽分屏；预览区也可向右或向下分屏对照。",
        },
        {
          id: "quickjump",
          title: "Quick Jump 与语义搜索",
          badge: "1.0 REBUILT",
          description:
            "⌘K / Ctrl+K：/ 目录、# macOS Finder 标签、? 正文、@host / @all 联邦搜索、$ 命令。可选本地语义搜索接入 Ollama 或 OpenAI 兼容 Embedding，默认关闭、不内置模型、增量索引，服务不可用时自动回退关键词。",
        },
        {
          id: "linux-daemon-index",
          title: "Linux / Daemon 路径索引回退",
          badge: "1.0 NEW",
          description:
            "缺少系统索引的 Linux 桌面与无头 Daemon 使用轻量路径索引回退，恢复全局文件名、目录、媒体搜索与跨设备联邦搜索。",
        },
        {
          id: "command-panel",
          title: "$ 命令面板",
          badge: "1.0 NEW",
          description:
            "在当前本机或 SSH 目录执行命令，输出流式进入只读标签页并可保存为工具动作；经过白名单 / 确认策略门、超时取消与审计。Provider Exec v1 不向 Daemon / Sonar Connect 开放远程执行。",
        },
        {
          id: "workspaces",
          title: "工作区 Workspaces",
          badge: "1.0 NEW",
          description:
            "把任意主机的文件与文件夹汇聚到虚拟目录；两步编辑器配左右穿梭框选择成员，离线主机自动尝试连接。",
        },
        {
          id: "staging",
          title: "暂存区 Staging Area",
          badge: "1.0 REBUILT",
          description:
            "底部小网格跨本机、远端与云桶收集文件，支持多选、全选、框选与归位；拖出即移动，归位不移动源文件。",
        },
        {
          id: "dev-mode",
          title: "Dev Mode",
          badge: "CORE",
          description:
            "打开 Git 仓库自动启用树形视图、隐藏文件与右侧 Dev 侧栏，管理分支 / worktree、Changes diff、GitHub PR，并默认进入代码编辑。",
        },
        {
          id: "sync",
          title: "Sonar Sync",
          badge: "CORE",
          description:
            "单向文件夹同步到已配对的 S3 / SSH / Sonar Connect 目标，离线自动重连与续传，底层复用 Compare / Apply 引擎。",
        },
        {
          id: "system",
          title: "Finder 标签与系统集成",
          badge: "CORE",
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
          badge: "1.0 NEW",
          description:
            "记录移动、删除、覆盖与传输；操作历史采用表格 + 抽屉详情，支持搜索、分页、悬停撤销与跨会话回滚。",
        },
        {
          id: "transfer",
          title: "传输加固",
          badge: "1.0 NEW",
          description:
            "带宽限制、完成后校验和、持久化队列历史、重试恢复；远程传输支持单文件、多文件与文件夹的异步队列。",
        },
        {
          id: "compare-apply",
          title: "Compare / Apply 与哈希置信度",
          badge: "1.0 NEW",
          description:
            "作用于 Sonar Sync 与安全文件操作的跨 Provider 递归对比、过滤与置信度分级引擎；支持两阶段执行、校验和、重试、幂等并联动回滚，明确区分强内容哈希与弱 size + mtime 比较。",
        },
        {
          id: "policy-audit",
          title: "共享策略与审计",
          badge: "CORE",
          description:
            "MCP、Provider Exec、传输、文件操作、Sync 与回滚统一复用本地策略守卫和 operation_logs 审计存储。",
        },
        {
          id: "credentials",
          title: "凭据与隐私",
          badge: "CORE",
          description:
            "密码与密钥进入系统钥匙串；iCloud CloudOnly 文件不会被预览、同步或 MCP 静默下载。",
        },
      ],
    },
    {
      id: "ai",
      code: "05",
      title: "AI 安全文件网关（MCP）",
      description: "让 AI 客户端像访问本地文件一样访问已连接存储与设备，权限、路径与审计始终由 Sonar 管控。",
      items: [
        {
          id: "clients",
          title: "5 套客户端配置",
          badge: "1.0 NEW",
          description:
            "覆盖 Claude Code、Codex CLI、Cursor、Claude Desktop 与通用 stdio / headless；支持 --when-closed=launch|headless|error，一键写入时保留已有 MCP 服务器。",
        },
        {
          id: "tools-resources",
          title: "6 工具 / 4 资源",
          badge: "1.0 NEW",
          description:
            "工具：sonar_list_hosts、sonar_search、sonar_list_dir、sonar_stat、sonar_read_file、sonar_space_stage；资源：sonar://hosts、sonar://space、sonar://host/{host_id}/{path}、sonar://wechat/{filter}。",
        },
        {
          id: "permissions",
          title: "权限与硬编码敏感路径",
          badge: "1.0 NEW",
          description:
            "默认关闭、开启后默认只读；按设备和根目录授权。8 类敏感路径在允许列表之前硬编码拦截；仅 Sonar 控制面目录与 config.toml 永不豁免，其余类别可通过 denylist_exceptions 配置精确路径、前缀或 shell glob 例外。",
        },
        {
          id: "transport",
          title: "本机通信与审计",
          badge: "1.0 NEW",
          description:
            "macOS / Linux 使用 0600 Unix Domain Socket，Windows 使用 Named Pipe；可选 Streamable HTTP 仅绑定 127.0.0.1 并校验 Host、Origin 与 Bearer。允许、拒绝与错误全部写入本地审计。",
        },
        {
          id: "formats",
          title: "预算化多格式读取",
          badge: "1.0 NEW",
          description:
            "文本 / 代码、Word、Excel / CSV、PDF、图片、压缩包成员与微信 .dat 统一受字节、行数、页数与分辨率预算约束；返回内容标记为 untrusted_content，CloudOnly 文件不会静默下载。",
        },
        {
          id: "semantic",
          title: "可选本地语义搜索",
          badge: "1.0 NEW",
          description:
            "接入 Ollama 或 OpenAI 兼容 Embedding 服务，默认关闭、不内置模型、增量索引；语义结果混入 ? 搜索，服务不可用自动回退关键词。",
        },
      ],
    },
    {
      id: "mount",
      code: "06",
      title: "系统原生挂载 Mount",
      description: "把 S3 与 Sonar Connect / Daemon 挂载为系统原生磁盘，提供暂存写入与显式冲突保护。",
      items: [
        {
          id: "platforms",
          title: "macOS · Windows · Linux",
          badge: "1.0 NEW",
          description:
            "macOS 26+ 使用随 app 签名 / 公证的 FSKit 文件系统扩展；Windows 10/11 使用官方 WinFsp（设置页引导，最多一次 UAC，不静默安装）；Linux 使用 fuse3 / fusermount3。Android 与 iOS 不提供。",
        },
        {
          id: "storage",
          title: "S3 与 Sonar Connect",
          badge: "1.0 NEW",
          description:
            "将 S3 与 Connect / Daemon 设备挂载为系统原生文件系统，Finder、资源管理器、终端和其他应用可直接访问。",
        },
        {
          id: "writable",
          title: "可写暂存与冲突保护",
          badge: "1.0 NEW",
          description:
            "本地 copy-on-write 暂存，在 fsync / flush / 关闭 / 重命名 / 卸载前提交；Connect 校验 mtime，S3 优先 ETag If-Match / If-None-Match 并回退 HEAD 预检；冲突或失败绝不静默覆盖。",
        },
        {
          id: "recovery",
          title: "配额与崩溃恢复",
          badge: "1.0 NEW",
          description:
            "默认每挂载 1 GiB 暂存配额；提交失败保留暂存与恢复元数据，崩溃残留可识别并清理或恢复。",
        },
        {
          id: "cli",
          title: "设置与 CLI",
          badge: "1.0 NEW",
          description:
            "设置页主开关默认关闭，提供依赖检测与重新检测；CLI 支持 sonar mount、sonar mount list [--json]、sonar unmount 与 sonar mount doctor。",
        },
        {
          id: "limits",
          title: "已知限制",
          badge: "1.0 NEW",
          description:
            "仅支持 S3 与 Sonar Connect / Daemon；S3 不支持原子重命名 / 移动并返回 ENOTSUP；只读连接保持只读。",
        },
      ],
    },
    {
      id: "native",
      code: "07",
      title: "原生 GPU、界面与平台",
      description: "Go + MyGo 直接绘制，不携带 Electron 或 Chromium；界面、性能、更新与许可边界均公开说明。",
      items: [
        {
          id: "gpu",
          title: "Go + MyGo 原生 GPU",
          badge: "CORE",
          description:
            "主窗口、列表、预览与编辑器均由 MyGo 在 GPU 上直接绘制，不携带 Electron 或 Chromium；默认以 CGO_ENABLED=0 构建为单文件。",
        },
        {
          id: "metrics",
          title: "实测基线与性能门禁",
          badge: "1.0 NEW",
          description:
            "Apple M1 Pro 基线约 180 ms 冷启动、约 137 MiB 空闲 RSS、20 万路径模糊搜索 p50 / p95 为 9.6 / 11.4 ms、单文件 47.9 MiB；CI 基线、热点守卫与跨平台数据见 docs/perf-gate.md。",
        },
        {
          id: "liquid-glass",
          title: "Liquid Glass 组件模块",
          badge: "1.0 NEW",
          description:
            "设置页、工具栏、弹窗与编辑器采用独立开源的 MyGo Liquid Glass 组件模块，支持真实背景折射与弹簧动效；Reduce Transparency 时回退不透明表面，Reduce Motion 时关闭动效。",
        },
        {
          id: "updater-resume",
          title: "更新下载断点续传",
          badge: "1.0 NEW",
          description:
            "应用内更新在建连超时、连接中断或卡死时自动重试，以 HTTP Range 断点续传；服务端不支持 Range 时自动回退重下，并引入 45 秒空闲超时及 macOS 系统代理 / PAC 修复。",
        },
        {
          id: "desktop",
          title: "三端一致与签名",
          badge: "CORE",
          description:
            "macOS、Windows、Linux 共用交互模型与快捷键；macOS 使用 Developer ID 签名并公证，Windows 通过 SignPath Foundation 签名。",
        },
        {
          id: "mobile",
          title: "移动共享端",
          badge: "CORE",
          description:
            "Android 13+ 与 iOS 17+ 通过 Sonar Connect 作为只读共享端；iOS 使用 TestFlight 分发且不提供公开邀请链接，不提供 Mount。",
        },
        {
          id: "webview",
          title: "WebView 边界",
          badge: "CORE",
          description:
            "内置预览与编辑零 WebView；Windows WebView2 Runtime 与 Linux WebKitGTK 4.1 仅用于可选的第三方 HTML 预览插件。",
        },
        {
          id: "license",
          title: "Apache-2.0 开源协议",
          badge: "1.0 NEW",
          description:
            "自 1.0 起项目采用 Apache-2.0 许可证，并新增 NOTICE 说明版权与第三方组件；此前发布的版本仍按 MIT 许可证提供。",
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
          badge: "CORE",
          description:
            "Zero-deploy access with ~/.ssh/config import, multi-hop ProxyJump, known_hosts verification, first-use SHA256 fingerprint trust and change warnings; passwords and encrypted key passphrases live in the system keychain.",
        },
        {
          id: "smb-webdav",
          title: "SMB 2/3 and WebDAV",
          badge: "1.0 NEW",
          description:
            "Pure-Go SMB2/3 with read, write, rename, delete and capability downgrade reporting; WebDAV supports HTTP / HTTPS with Basic or Bearer credentials; both share one host model and keychain store with SFTP.",
        },
        {
          id: "connect",
          title: "Sonar Connect",
          badge: "CORE",
          description:
            "Pair with a persistent link or QR code. Same-LAN peers prefer mTLS direct; remote networks fall back to the official or self-hosted relay. Android 13+ and iOS 17+ join as read-only endpoints with revocable scope.",
        },
        {
          id: "storage",
          title: "Object storage",
          badge: "CORE",
          description:
            "Built-in AWS S3, Cloudflare R2, Alibaba Cloud OSS, Tencent Cloud COS, Qiniu Kodo, Volcengine TOS plus MinIO / Ceph / custom S3; conditional writes, public links and temporary URLs.",
        },
        {
          id: "rclone",
          title: "rclone.conf import",
          badge: "1.0 NEW",
          description:
            "Preview mapped devices before importing S3-family, SFTP, SMB and WebDAV entries from rclone.conf; credentials go straight to the system keychain, never a plaintext database.",
        },
        {
          id: "locations",
          title: "Locations & Devices",
          badge: "1.0 REBUILT",
          description:
            "Local locations and remote devices share one add dialog; remote favorites merge into the top list with host badges, drag reorder, pinning and offline reconnect.",
        },
      ],
    },
    {
      id: "preview",
      code: "02",
      title: "100% native preview and editing",
      description:
        "Every built-in preview and editor is drawn natively by MyGo without the old built-in WebView plugins; PDF uses embedded PDFium WebAssembly.",
      items: [
        {
          id: "markdown",
          title: "Markdown three states",
          badge: "1.0 REBUILT",
          description:
            "Native preview, native WYSIWYG and source editing. Preview renders GFM tables, task lists, callouts, footnotes, highlighted code, outline and collapsible frontmatter; formulas show TeX source and Mermaid shows a highlighted code block. In WYSIWYG, frontmatter, footnotes, callouts, raw HTML, formulas and Mermaid that cannot round-trip losslessly remain editable source boxes; MDX, reference-style links or documents over 256 KB fall back to the source editor as a whole with a clear reason. No page scripts execute.",
        },
        {
          id: "code",
          title: "Code and JSON",
          badge: "1.0 REBUILT",
          description:
            "Native editing for dozens of languages and configs across local, SSH, SMB, WebDAV and object storage; removes the 4 MiB limit, preserves BOM / CRLF, checks external-change conflicts before save, and formats or minifies JSON.",
        },
        {
          id: "pdf",
          title: "PDF (PDFium WASM)",
          badge: "1.0 REBUILT",
          description:
            "Embedded PDFium WebAssembly with streaming Range loads for large remote files, unembedded CJK fonts, thumbnails, outline, full-text search, text copy, zoom, dark invert and encrypted PDFs.",
        },
        {
          id: "office",
          title: "Word / Excel / CSV / TSV",
          badge: "1.0 REBUILT",
          description:
            "Native Word rendering with paragraph styles, lists, merged / nested tables, images, links, outline (collapsed by default), search and zoom; virtual-grid Excel with sheets, sort / filter, frozen header, merged cells and TSV copy; virtualized CSV / TSV.",
        },
        {
          id: "images",
          title: "Image preview and standalone editor",
          badge: "1.0 REBUILT",
          description:
            "Preview supports zoom, pan, rotate, 1:1 and two-stage clarity; the standalone native editor supports rotate, flip, crop, resize, format conversion, compression, undo / redo and Save As while preserving EXIF / ICC.",
        },
        {
          id: "media",
          title: "Audio and video",
          badge: "1.0 REBUILT",
          description:
            "Native local and remote players with seek, playback speed, volume / mute, fullscreen and shortcuts; remote video falls back to a temporary download when playback fails.",
        },
        {
          id: "archives",
          title: "Archives and extension boundary",
          badge: "1.0 REBUILT",
          description:
            "Browse .zip / .tar.gz / .7z / .rar in multiple columns without extraction, preview WeChat .dat read-only, and keep third-party preview plugins and CLI adapters extensible. WebView2 and WebKitGTK 4.1 serve optional third-party HTML preview plugins only.",
        },
      ],
    },
    {
      id: "workflow",
      code: "03",
      title: "Cross-machine workbench",
      description: "Built for moving between multiple hosts, directories and layouts every day.",
      items: [
        {
          id: "tabs-splits",
          title: "Tabs and free splits",
          badge: "CORE",
          description:
            "Up to four independent directory panes per window with vertical, horizontal and drag-to-edge splits; previews also split right or down for side-by-side comparison.",
        },
        {
          id: "quickjump",
          title: "Quick Jump and semantic search",
          badge: "1.0 REBUILT",
          description:
            "⌘K / Ctrl+K: / folders, # macOS Finder tags, ? file contents, @host / @all federated search, $ command. Optional local semantic search connects to Ollama or OpenAI-compatible embeddings: off by default, no bundled model, incremental indexing and automatic keyword fallback.",
        },
        {
          id: "linux-daemon-index",
          title: "Linux / Daemon path-index fallback",
          badge: "1.0 NEW",
          description:
            "Linux desktops and headless Daemons without a system index use a lightweight path-index fallback to restore global filename, directory, media and cross-device federated search.",
        },
        {
          id: "command-panel",
          title: "$ command panel",
          badge: "1.0 NEW",
          description:
            "Run a command in the current local or SSH directory, stream output into a read-only tab and save it as a reusable tool action; execution passes the allowlist / confirmation gate, timeout cancellation and audit log. Provider Exec v1 does not open remote execution to Daemon / Sonar Connect.",
        },
        {
          id: "workspaces",
          title: "Workspaces",
          badge: "1.0 NEW",
          description:
            "Collect files and folders from any host into one virtual directory; a two-step editor with a dual-list member picker automatically tries to reconnect offline hosts.",
        },
        {
          id: "staging",
          title: "Staging Area",
          badge: "1.0 REBUILT",
          description:
            "A compact bottom grid collects files across local, remote and cloud folders with multi-select, select-all, marquee and put-back; dragging out moves, while put-back never touches the source.",
        },
        {
          id: "dev-mode",
          title: "Dev Mode",
          badge: "CORE",
          description:
            "Opening a Git repository enables tree view, hidden files and the right-hand Dev sidebar for branches / worktrees, Changes diffs, GitHub PRs and default code editing.",
        },
        {
          id: "sync",
          title: "Sonar Sync",
          badge: "CORE",
          description:
            "One-way folder sync to paired S3 / SSH / Sonar Connect targets with automatic offline reconnect and resume, powered by the Compare / Apply engine.",
        },
        {
          id: "system",
          title: "Finder tags and OS integration",
          badge: "CORE",
          description:
            "Native color tags with batch editing; Finder / Explorer clipboard bridge, Open With routing, in-app Trash restore / empty and checksum-verified cross-volume moves.",
        },
      ],
    },
    {
      id: "trust",
      code: "04",
      title: "Operations and safety loop",
      description: "Cross-machine work stays fast, undoable, auditable and backed by one shared policy store.",
      items: [
        {
          id: "history",
          title: "Operation timeline and cross-session rollback",
          badge: "1.0 NEW",
          description:
            "Records moves, deletes, overwrites and transfers; the operation history uses a table plus detail drawer with search, pagination, hover undo and cross-session rollback.",
        },
        {
          id: "transfer",
          title: "Transfer hardening",
          badge: "1.0 NEW",
          description:
            "Bandwidth limits, post-transfer checksums, persistent queue history and retry recovery; remote transfers support asynchronous single-file, multi-file and folder queues.",
        },
        {
          id: "compare-apply",
          title: "Compare / Apply and hash confidence",
          badge: "1.0 NEW",
          description:
            "Provider-agnostic recursive comparison, filters and confidence levels behind Sonar Sync and safe file operations; two-phase execution, checksums, retries, idempotency and rollback, explicitly separating strong content hashes from weak size + mtime checks.",
        },
        {
          id: "policy-audit",
          title: "Shared policy and audit",
          badge: "CORE",
          description:
            "MCP, Provider Exec, transfers, file operations, Sync and rollback share one local policy guard and operation_logs audit store.",
        },
        {
          id: "credentials",
          title: "Credentials and privacy",
          badge: "CORE",
          description:
            "Passwords and keys live in the system keychain; iCloud CloudOnly files are never silently downloaded by preview, Sync or MCP.",
        },
      ],
    },
    {
      id: "ai",
      code: "05",
      title: "AI secure file gateway (MCP)",
      description:
        "Let AI clients reach connected storage and devices like local files while Sonar keeps permissions, paths and audit in control.",
      items: [
        {
          id: "clients",
          title: "Five client configurations",
          badge: "1.0 NEW",
          description:
            "Claude Code, Codex CLI, Cursor, Claude Desktop and generic stdio / headless configs; supports --when-closed=launch|headless|error and preserves existing MCP servers when writing a client config.",
        },
        {
          id: "tools-resources",
          title: "6 tools / 4 resources",
          badge: "1.0 NEW",
          description:
            "Tools: sonar_list_hosts, sonar_search, sonar_list_dir, sonar_stat, sonar_read_file, sonar_space_stage. Resources: sonar://hosts, sonar://space, sonar://host/{host_id}/{path}, sonar://wechat/{filter}.",
        },
        {
          id: "permissions",
          title: "Permissions and hardcoded sensitive paths",
          badge: "1.0 NEW",
          description:
            "Off by default and read-only after enabling; authorization is per device and root. Eight hardcoded sensitive-path categories run before the allowlist; only Sonar control-plane paths and config.toml are never exemptible, while other categories accept exact, prefix or shell-glob denylist_exceptions.",
        },
        {
          id: "transport",
          title: "Local transport and audit",
          badge: "1.0 NEW",
          description:
            "0600 Unix Domain Socket on macOS / Linux and Named Pipe on Windows; optional Streamable HTTP binds 127.0.0.1 only and validates Host, Origin and Bearer. Every allow, deny and error is written to local audit.",
        },
        {
          id: "formats",
          title: "Budgeted multi-format reads",
          badge: "1.0 NEW",
          description:
            "Text / code, Word, Excel / CSV, PDF, images, archive members and WeChat .dat share byte, line, page and resolution budgets; returned content is marked untrusted_content and CloudOnly files are never downloaded silently.",
        },
        {
          id: "semantic",
          title: "Optional local semantic search",
          badge: "1.0 NEW",
          description:
            "Connects to Ollama or OpenAI-compatible embeddings: off by default, no bundled model, incremental indexing; semantic results blend into ? search and fall back to keywords when unavailable.",
        },
      ],
    },
    {
      id: "mount",
      code: "06",
      title: "Native OS Mount",
      description: "Mount S3 and Sonar Connect / Daemon as native disks with copy-on-write staging and explicit conflict protection.",
      items: [
        {
          id: "platforms",
          title: "macOS · Windows · Linux",
          badge: "1.0 NEW",
          description:
            "macOS 26+ uses a signed / notarized FSKit file system extension; Windows 10/11 uses official WinFsp (guided from Settings, at most one UAC, never silent); Linux uses fuse3 / fusermount3. Android and iOS do not provide Mount.",
        },
        {
          id: "storage",
          title: "S3 and Sonar Connect",
          badge: "1.0 NEW",
          description:
            "Mount S3 and Connect / Daemon devices as native file systems accessible from Finder, Explorer, terminals and other apps.",
        },
        {
          id: "writable",
          title: "Writable staging and conflict protection",
          badge: "1.0 NEW",
          description:
            "Local copy-on-write staging commits on fsync / flush / close / rename / unmount; Connect validates mtime, S3 prefers ETag If-Match / If-None-Match with HEAD pre-check fallback, and conflicts or failures never overwrite silently.",
        },
        {
          id: "recovery",
          title: "Quota and crash recovery",
          badge: "1.0 NEW",
          description:
            "Default staging quota is 1 GiB per mount; failed commits keep staging and recovery metadata, and crashed leftovers can be identified, cleaned or recovered.",
        },
        {
          id: "cli",
          title: "Settings and CLI",
          badge: "1.0 NEW",
          description:
            "The master switch in Settings is off by default with dependency detection and recheck; CLI provides sonar mount, sonar mount list [--json], sonar unmount and sonar mount doctor.",
        },
        {
          id: "limits",
          title: "Known limits",
          badge: "1.0 NEW",
          description:
            "Supports S3 and Sonar Connect / Daemon only; S3 has no atomic rename / move and returns ENOTSUP; read-only connections stay read-only.",
        },
      ],
    },
    {
      id: "native",
      code: "07",
      title: "Native GPU, UI and platform",
      description: "Go + MyGo draw directly with no Electron or Chromium; UI, performance, updates and licensing boundaries stay explicit.",
      items: [
        {
          id: "gpu",
          title: "Go + MyGo native GPU",
          badge: "CORE",
          description:
            "The main window, lists, previews and editors are painted directly by MyGo on the GPU with no Electron or Chromium; built by default as one CGO_ENABLED=0 executable.",
        },
        {
          id: "metrics",
          title: "Measured baseline and perf gates",
          badge: "1.0 NEW",
          description:
            "Apple M1 Pro baseline: ~180 ms cold start, ~137 MiB idle RSS, 9.6 / 11.4 ms p50 / p95 for 200k-path fuzzy search and a 47.9 MiB single binary; CI baselines, hot-path guards and cross-platform data live in docs/perf-gate.md.",
        },
        {
          id: "liquid-glass",
          title: "Liquid Glass component module",
          badge: "1.0 NEW",
          description:
            "Settings, toolbars, dialogs and editors use an independent open-source MyGo Liquid Glass component module with real backdrop refraction and spring motion; Reduce Transparency falls back to opaque surfaces and Reduce Motion disables motion.",
        },
        {
          id: "updater-resume",
          title: "Resumable update downloads",
          badge: "1.0 NEW",
          description:
            "In-app updates retry after connect timeouts, interruptions or stalls and resume with HTTP Range; when Range is unsupported, the download restarts automatically. Adds a 45-second idle timeout and fixes macOS system proxy / PAC handling.",
        },
        {
          id: "desktop",
          title: "Three-platform consistency and signing",
          badge: "CORE",
          description:
            "macOS, Windows and Linux share one interaction model and shortcut set; macOS uses Developer ID signing with notarization, and Windows is signed through the SignPath Foundation.",
        },
        {
          id: "mobile",
          title: "Mobile endpoints",
          badge: "CORE",
          description:
            "Android 13+ and iOS 17+ join Sonar Connect as read-only endpoints; iOS ships through TestFlight with no public invite link and no Mount.",
        },
        {
          id: "webview",
          title: "WebView boundary",
          badge: "CORE",
          description:
            "Built-in preview and editing use zero WebView; Windows WebView2 Runtime and Linux WebKitGTK 4.1 serve optional third-party HTML preview plugins only.",
        },
        {
          id: "license",
          title: "Apache-2.0 license",
          badge: "1.0 NEW",
          description:
            "Starting with 1.0 the project uses Apache-2.0 and adds a NOTICE file for copyright and third-party components; releases published earlier remain available under the MIT license.",
        },
      ],
    },
  ],
};
