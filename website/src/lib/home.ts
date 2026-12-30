import type { Lang } from "./assets";

export type StageTabId = "workspace" | "preview" | "gateway" | "mount";
export type PreviewFormatId =
  | "markdown"
  | "code"
  | "pdf"
  | "office"
  | "images"
  | "media"
  | "archives";
export type MarkdownStateId = "preview" | "wysiwyg" | "source";
export type AuditKind = "allow" | "deny";

export interface HomeCopy {
  hero: {
    eyebrow: string;
    title: string;
    subtitle: string;
    primaryCta: string;
    secondaryCta: string;
    meta: string;
    installLabel: string;
    stageLabel: string;
    stageNote: string;
    stageTabs: Array<{
      id: StageTabId;
      label: string;
      meta: string;
      title: string;
      description: string;
      items: string[];
    }>;
    telemetryLabel: string;
    telemetryContext: string;
    telemetry: Array<{ value: string; label: string }>;
    protocolsLabel: string;
    protocols: string[];
  };
  access: {
    eyebrow: string;
    title: string;
    description: string;
    topologyLabel: string;
    nodes: Array<{
      id: "remote" | "storage" | "connect";
      label: string;
      meta: string;
      title: string;
      description: string;
      points: string[];
      statLabel: string;
      statValue: string;
    }>;
    columns: Array<{ title: string; description: string }>;
  };
  mount: {
    eyebrow: string;
    title: string;
    description: string;
    platformsLabel: string;
    platforms: Array<{
      id: "macos" | "windows" | "linux";
      name: string;
      requirement: string;
      detail: string;
    }>;
    terminalLabel: string;
    terminalHint: string;
    commands: Array<{
      id: "mount" | "list" | "unmount" | "doctor";
      label: string;
      command: string;
      description: string;
      output: string[];
    }>;
    note: string;
  };
  mcp: {
    eyebrow: string;
    title: string;
    description: string;
    flowLabel: string;
    flow: Array<{ step: string; title: string; meta: string; description: string }>;
    auditLabel: string;
    auditNote: string;
    auditFilters: Array<{ id: "all" | AuditKind; label: string }>;
    auditEvents: Array<{
      id: string;
      time: string;
      kind: AuditKind;
      tool: string;
      path: string;
      detail: string;
    }>;
    quickLabel: string;
    quickCommands: Array<{ label: string; command: string }>;
    cta: string;
    docsNote: string;
  };
  preview: {
    eyebrow: string;
    title: string;
    description: string;
    zeroWebviewLabel: string;
    formatsLabel: string;
    formats: Array<{ id: PreviewFormatId; label: string; meta: string }>;
    details: Record<
      PreviewFormatId,
      { title: string; description: string; points: string[] }
    >;
    markdown: {
      label: string;
      states: Array<{ id: MarkdownStateId; label: string }>;
      previewTitle: string;
      previewMeta: string;
      richLines: Array<{ kind: "heading" | "paragraph" | "task"; text: string }>;
      source: string;
      note: string;
    };
    webviewNote: string;
  };
  workbench: {
    eyebrow: string;
    title: string;
    description: string;
    gridLabel: string;
    items: Array<{ code: string; title: string; description: string; meta: string }>;
    nativeEyebrow: string;
    nativeTitle: string;
    nativeDescription: string;
    headline: Array<{ value: string; label: string }>;
    tableLabel: string;
    tableContext: string;
    tableRows: Array<{
      metric: string;
      macos: string;
      linux: string;
      windows: string;
    }>;
    tableNote: string;
  };
}

const zh: HomeCopy = {
  hero: {
    eyebrow: "SONAR 1.0 · NATIVE FILE WORKSPACE",
    title: "所有文件，\n一个窗口。",
    subtitle:
      "本机、远程主机、对象存储、AI 客户端与系统磁盘，在同一个原生窗口里无缝工作。",
    primaryCta: "下载 Sonar 1.0",
    secondaryCta: "浏览核心能力",
    meta: "免费 · Apache-2.0 开源 · macOS / Windows / Linux",
    installLabel: "一行安装",
    stageLabel: "四个真实工作场景",
    stageNote: "点击切换场景，查看对应交互与结果。",
    stageTabs: [
      {
        id: "workspace",
        label: "工作台",
        meta: "4 窗格 · Devices",
        title: "远在本机的文件夹，像本地一样打开。",
        description:
          "侧边栏统一管理本机、SSH、SMB、WebDAV、对象存储与 Sonar Connect；最多四个目录窗格自由分屏。",
        items: ["MacBook Pro · 本机", "Studio NAS · SMB", "S3 / 团队归档", "Pixel 9 · 只读共享"],
      },
      {
        id: "preview",
        label: "原生预览",
        meta: "0 WebView",
        title: "常用格式，原生地看和改。",
        description:
          "Markdown 三态、PDFium WASM、Word / Excel、图片编辑、音视频与压缩包都由 MyGo 原生绘制。",
        items: ["Markdown · 三态", "Excel · 虚拟网格", "PDF · PDFium WASM", "Image · 独立编辑器"],
      },
      {
        id: "gateway",
        label: "MCP 网关",
        meta: "LOCAL IPC",
        title: "AI 会访问文件，但权限仍在你手里。",
        description:
          "默认关闭、默认只读，按设备和目录授权；敏感路径先拦截，每次调用都写入本地审计。",
        items: ["Claude Code", "Codex CLI", "Cursor", "Claude Desktop"],
      },
      {
        id: "mount",
        label: "系统挂载",
        meta: "FSKit · WinFsp · FUSE3",
        title: "S3 与 Connect，变成系统原生磁盘。",
        description:
          "Finder、资源管理器和终端直接读写；本地暂存、冲突报错、失败保留数据，绝不静默覆盖。",
        items: ["/Volumes/Studio-S3", "/Volumes/Team-Daemon", "S3 · 可写暂存", "Connect · 冲突保护"],
      },
    ],
    telemetryLabel: "实测基线 / Apple M1 Pro",
    telemetryContext: "macOS 27.3.1 · Go 1.27.4 · 2026-12-26",
    telemetry: [
      { value: "~180 ms", label: "冷启动到首帧" },
      { value: "~137 MiB", label: "空闲 RSS" },
      { value: "9.6 / 11.4 ms", label: "20 万路径 p50 / p95" },
      { value: "47.9 MiB", label: "单文件体积" },
    ],
    protocolsLabel: "协议与格式",
    protocols: [
      "SSH",
      "SFTP",
      "SMB 2/3",
      "WebDAV",
      "S3",
      "R2 / OSS / COS",
      "Sonar Connect",
      "MCP",
      "FSKit / WinFsp / FUSE3",
    ],
  },
  access: {
    eyebrow: "01 / UNIFIED ACCESS",
    title: "所有入口，汇成一层。",
    description:
      "位置与设备共享同一个侧边栏、凭据库和主机模型；远程、云存储与手机都能像本地目录一样工作。",
    topologyLabel: "选择一条接入路径",
    nodes: [
      {
        id: "remote",
        label: "远程主机",
        meta: "SSH / SFTP · SMB · WebDAV",
        title: "零部署，把远端变成当前目录。",
        description:
          "导入现有 SSH 配置即可开始；纯 Go 的 SMB 与 WebDAV 接入同一主机模型，凭据保存到系统钥匙串。",
        points: [
          "导入 ~/.ssh/config，支持多跳 ProxyJump",
          "known_hosts / SHA256 指纹确认与变化告警",
          "SMB2/3 读写、重命名、删除与能力降级声明",
        ],
        statLabel: "统一主机模型",
        statValue: "4 protocols",
      },
      {
        id: "storage",
        label: "对象存储",
        meta: "S3 · R2 · OSS · COS · Kodo · TOS",
        title: "主流对象存储，一窗直管。",
        description:
          "六大云厂商原生预设与自定义 S3 共存；支持条件写入保护、公开外链、临时链接与 rclone.conf 导入。",
        points: [
          "AWS S3、Cloudflare R2、阿里云、腾讯云、七牛、火山引擎",
          "MinIO / Ceph / 自定义 S3；条件写保护避免误覆盖",
          "rclone.conf 预览后导入，凭据不落明文数据库",
        ],
        statLabel: "原生预设",
        statValue: "6 clouds",
      },
      {
        id: "connect",
        label: "Sonar Connect",
        meta: "LAN DIRECT · RELAY FALLBACK",
        title: "扫码或链接，把设备拉进同一工作区。",
        description:
          "持久链接或二维码配对；同局域网优先 mTLS 直连，跨网自动回落官方或自建中转，无需暴露公网端口。",
        points: [
          "局域网 mTLS 直连，跨网自动中转接力",
          "Android 13+ 与 iOS 17+ 作为只读共享端",
          "共享范围随时收回，离线设备自动重连",
        ],
        statLabel: "公网端口",
        statValue: "0 exposed",
      },
    ],
    columns: [
      {
        title: "一套凭据库",
        description: "SSH、SMB、WebDAV、对象存储和 Connect 共用系统钥匙串，密码与私钥不落入数据库。",
      },
      {
        title: "一套主机模型",
        description: "本机、远程和云端共享收藏、标签、搜索、分屏与操作历史，不必记五套交互。",
      },
      {
        title: "一套隐私边界",
        description: "CloudOnly 文件不会被预览、同步或 MCP 静默下载；敏感路径在策略层前置拦截。",
      },
    ],
  },
  mount: {
    eyebrow: "02 / NATIVE MOUNT",
    title: "云存储，也是本机磁盘。",
    description:
      "把 S3 与 Sonar Connect / Daemon 挂载为系统原生文件系统；Finder、资源管理器、终端和其他应用直接读写。",
    platformsLabel: "三端原生要求",
    platforms: [
      {
        id: "macos",
        name: "macOS 26+",
        requirement: "FSKit",
        detail: "签名 / 公证的文件系统扩展随 Sonar.app 分发；macOS 13–15 不提供 Mount。",
      },
      {
        id: "windows",
        name: "Windows 10 / 11",
        requirement: "官方 WinFsp",
        detail: "设置页检测并引导安装；最多一次 UAC，从不静默安装。",
      },
      {
        id: "linux",
        name: "Linux",
        requirement: "fuse3",
        detail: "普通用户通过 fusermount3 挂载与卸载，无需 root。",
      },
    ],
    terminalLabel: "交互式 CLI",
    terminalHint: "切换 4 条命令，查看真实输出结构",
    commands: [
      {
        id: "mount",
        label: "挂载",
        command: "sonar mount studio-s3 /Volumes/Studio-S3 --read-only",
        description: "把已配置的 S3 设备挂载到指定目录；连接为只读时保持只读。",
        output: [
          "device: s3 / studio-s3",
          "mountpoint: /Volumes/Studio-S3",
          "cache: metadata + range blocks ready",
          "mode: read-only · ready",
        ],
      },
      {
        id: "list",
        label: "列表",
        command: "sonar mount list --json",
        description: "输出当前挂载、设备、模式与暂存状态，便于脚本使用。",
        output: [
          "[",
          '  {"mountpoint":"/Volumes/Studio-S3","provider":"s3","mode":"read-only"},',
          '  {"mountpoint":"/Volumes/Team-Daemon","provider":"connect","mode":"read-write"}',
          "]",
        ],
      },
      {
        id: "unmount",
        label: "卸载",
        command: "sonar unmount /Volumes/Studio-S3",
        description: "卸载前提交或保留暂存数据；冲突与失败不会静默覆盖。",
        output: [
          "flush pending writes: 0",
          "unmount: /Volumes/Studio-S3",
          "status: clean",
        ],
      },
      {
        id: "doctor",
        label: "检查",
        command: "sonar mount doctor",
        description: "检查 FSKit / WinFsp / fuse3、挂载残留、暂存配额与平台限制。",
        output: [
          "platform dependency: ready",
          "staging quota: 1 GiB / mount",
          "crash leftovers: none",
          "S3 atomic rename: unavailable (ENOTSUP)",
        ],
      },
    ],
    note: "Mount 默认关闭，仅支持 S3 与 Sonar Connect / Daemon；Android、iOS 不提供。S3 不支持原子重命名 / 移动并返回 ENOTSUP，只读连接保持只读。",
  },
  mcp: {
    eyebrow: "03 / AI SAFE FILE GATEWAY",
    title: "让 AI 访问文件，但不越过你的边界。",
    description:
      "Claude Code、Codex CLI、Cursor 与 Claude Desktop 通过标准 MCP 访问全部已连接位置；权限、敏感路径与审计都由 Sonar 在本机管控。",
    flowLabel: "三段架构流",
    flow: [
      {
        step: "01",
        title: "AI 客户端",
        meta: "STDIO MCP",
        description: "现有 AI 客户端无需改造，发起标准 MCP 工具与资源请求。",
      },
      {
        step: "02",
        title: "Sonar 本机网关",
        meta: "UNIX SOCKET / NAMED PIPE",
        description: "统一判定权限、模式、硬编码敏感路径与根目录边界，并记录每次结果。",
      },
      {
        step: "03",
        title: "已授权数据源",
        meta: "LOCAL · SSH · S3 · CONNECT",
        description: "只读取授权范围内内容；返回标记 untrusted_content，CloudOnly 不静默下载。",
      },
    ],
    auditLabel: "可筛选审计流",
    auditNote: "每次允许、拒绝与错误都会写入 operation_logs（source = mcp）。",
    auditFilters: [
      { id: "all", label: "ALL" },
      { id: "allow", label: "ALLOW" },
      { id: "deny", label: "DENY" },
    ],
    auditEvents: [
      {
        id: "a1",
        time: "09:41:02",
        kind: "allow",
        tool: "sonar_list_hosts",
        path: "authorized hosts",
        detail: "3 hosts · 2 online",
      },
      {
        id: "a2",
        time: "09:41:04",
        kind: "allow",
        tool: "sonar_search",
        path: "~/Projects",
        detail: "20 hits · 14 ms",
      },
      {
        id: "d1",
        time: "09:41:06",
        kind: "deny",
        tool: "sonar_read_file",
        path: "~/.ssh/id_ed25519",
        detail: "sensitive path",
      },
      {
        id: "a3",
        time: "09:41:09",
        kind: "allow",
        tool: "sonar_read_file",
        path: "/Volumes/Team/report.pdf",
        detail: "budgeted · 3 pages",
      },
      {
        id: "d2",
        time: "09:41:12",
        kind: "deny",
        tool: "sonar_stat",
        path: "/etc/passwd",
        detail: "outside allowed root",
      },
      {
        id: "a4",
        time: "09:41:15",
        kind: "allow",
        tool: "sonar_space_stage",
        path: "Design/spec.fig",
        detail: "reference only · source untouched",
      },
    ],
    quickLabel: "快速启动",
    quickCommands: [
      {
        label: "本地网关",
        command: "sonar mcp --when-closed=launch",
      },
      {
        label: "Claude Code",
        command:
          "claude mcp add --transport stdio --scope user sonar -- sonar mcp --when-closed=launch",
      },
      {
        label: "Codex CLI",
        command: "codex mcp add sonar -- sonar mcp --when-closed=launch",
      },
    ],
    cta: "查看完整 MCP 手册",
    docsNote:
      "默认关闭、默认只读。8 类硬编码敏感路径先于允许列表拦截；仅 Sonar 控制面目录与 config.toml 永不可通过 denylist_exceptions 豁免。",
  },
  preview: {
    eyebrow: "04 / NATIVE PREVIEW",
    title: "常用格式，100% 原生。",
    description:
      "内置预览与编辑全部由 MyGo 在 GPU 上绘制，不挂载内置 WebView；PDF 使用内嵌 PDFium WebAssembly。",
    zeroWebviewLabel: "0 内置 WebView",
    formatsLabel: "7 种原生格式",
    formats: [
      { id: "markdown", label: "Markdown", meta: "三态编辑" },
      { id: "code", label: "Code / JSON", meta: "无 4 MiB 限制" },
      { id: "pdf", label: "PDF", meta: "PDFium WASM" },
      { id: "office", label: "Office", meta: "Word · Excel · CSV" },
      { id: "images", label: "Images", meta: "独立编辑器" },
      { id: "media", label: "Audio / Video", meta: "本地与远程" },
      { id: "archives", label: "Archives", meta: "免解压多栏" },
    ],
    details: {
      markdown: {
        title: "Markdown 三态",
        description:
          "预览、所见即所得与源码共用同一份文档；公式显示 TeX 源码，Mermaid 显示高亮代码块，不执行页面脚本。",
        points: [
          "GFM 表格、任务清单、Callout、脚注与可折叠 frontmatter",
          "WYSIWYG 中无法无损往返的片段保留为可编辑源码框",
          "MDX、引用式链接或超过 256 KB 的文档整篇回退源码并说明原因",
        ],
      },
      code: {
        title: "代码与 JSON",
        description:
          "覆盖本地、SSH、SMB、WebDAV 与对象存储上的几十种语言和配置，直接原地保存。",
        points: [
          "移除 4 MiB 文件大小限制",
          "保留 BOM / CRLF，保存前检测外部修改冲突",
          "JSON 原生格式化与压缩",
        ],
      },
      pdf: {
        title: "PDF（PDFium WASM）",
        description:
          "内嵌 PDFium WebAssembly 直接渲染，远程大文件通过 Range 流式加载。",
        points: [
          "未嵌入中文字体、缩略图、大纲与全文搜索",
          "文本选择复制、缩放、暗色反色与加密 PDF",
          "不依赖 WebView",
        ],
      },
      office: {
        title: "Word / Excel / CSV / TSV",
        description:
          "Word 原生排版与虚拟网格 Excel，针对大表格做按需加载。",
        points: [
          "Word：样式、列表、合并 / 嵌套表格、图片、链接、大纲与查找",
          "Excel：多工作表、排序筛选、冻结首行、合并单元格与 TSV 复制",
          "CSV / TSV 虚拟滚动",
        ],
      },
      images: {
        title: "图片预览与独立编辑器",
        description:
          "预览支持缩放、拖拽、旋转、1:1 与两级清晰度；独立窗口完成常用编辑并保留元数据。",
        points: [
          "旋转、翻转、裁剪、调整大小",
          "格式转换、压缩、撤销重做与另存为",
          "保留 EXIF / ICC",
        ],
      },
      media: {
        title: "音频与视频",
        description:
          "原生本地与远程播放器，不通过内置 WebView。",
        points: [
          "进度拖动、倍速、音量 / 静音、全屏与快捷键",
          "远程流失败时回退临时下载后播放",
          "原生 WAV / 视频 Range 流路径",
        ],
      },
      archives: {
        title: "压缩包与扩展",
        description:
          "在 Sonar 内直接浏览归档结构，需要时再解压；第三方扩展仍可选择启用。",
        points: [
          ".zip / .tar.gz / .7z / .rar 多栏浏览，无需整体解压",
          "微信 .dat 只读预览图片、音频与视频",
          "第三方 HTML 预览插件可使用 WebView2 / WebKitGTK 4.1",
        ],
      },
    },
    markdown: {
      label: "Markdown 三态交互",
      states: [
        { id: "preview", label: "预览" },
        { id: "wysiwyg", label: "WYSIWYG" },
        { id: "source", label: "源码" },
      ],
      previewTitle: "Sonar 1.0 发布清单",
      previewMeta: "~/Projects/release-notes.md",
      richLines: [
        { kind: "heading", text: "Sonar 1.0 Release checklist" },
        { kind: "paragraph", text: "原生预览、所见即所得与源码编辑共用同一份文档。" },
        { kind: "task", text: "已接入 6 个只读 MCP 工具" },
        { kind: "task", text: "已在三端验证 Mount 挂载卸载" },
      ],
      source: `# Sonar 1.0 Release checklist

原生预览、所见即所得与源码编辑共用同一份文档。

- [x] 已接入 6 个只读 MCP 工具
- [x] 已在三端验证 Mount 挂载卸载

> 公式显示 TeX 源码，Mermaid 显示高亮代码块；页面脚本不会执行。`,
      note: "WYSIWYG 中无法无损往返的片段保留为可编辑源码框；MDX、引用式链接或超过 256 KB 的文档整篇回退源码并说明原因。",
    },
    webviewNote:
      "Windows WebView2 与 Linux WebKitGTK 4.1 仅用于可选的第三方 HTML 预览插件，与内置预览和编辑无关。",
  },
  workbench: {
    eyebrow: "05 / WORKBENCH + NATIVE",
    title: "跨机器工作，快且可撤销。",
    description:
      "从搜索、命令执行到跨主机暂存与回滚，共用同一套策略、审计和原生渲染底座。",
    gridLabel: "3 × 2 / 核心工作台",
    items: [
      {
        code: "01",
        title: "Quick Jump",
        description: "在目录、Finder 标签、文件正文、联邦主机与命令之间直接切换；可选语义搜索自动回退关键词。",
        meta: "/  #  ?  @host  $",
      },
      {
        code: "02",
        title: "$ 命令面板",
        description: "在本机或 SSH 当前目录执行命令，输出流式进入只读标签页并可保存为工具动作。",
        meta: "LOCAL / SSH ONLY",
      },
      {
        code: "03",
        title: "Workspaces",
        description: "把任意主机的文件与文件夹汇聚到同一个虚拟目录，离线主机自动尝试重连。",
        meta: "CROSS-HOST",
      },
      {
        code: "04",
        title: "Staging Area",
        description: "跨本机、远端与云桶收集文件；拖出即移动，归位不会改动源文件。",
        meta: "MOVE / RESTORE",
      },
      {
        code: "05",
        title: "操作时间线",
        description: "持久记录移动、删除、覆盖与传输，支持搜索、分页、悬停撤销与跨会话回滚。",
        meta: "ROLLBACK",
      },
      {
        code: "06",
        title: "Sonar Sync",
        description: "单向同步到 S3 / SSH / Connect，底层 Compare / Apply 明确区分强哈希与弱 size + mtime。",
        meta: "COMPARE / APPLY",
      },
    ],
    nativeEyebrow: "NATIVE / MEASURED",
    nativeTitle: "原生 GPU，不打包浏览器。",
    nativeDescription:
      "Go + MyGo 直接绘制；没有 Electron 或 Chromium。性能由 CI 基线与热点守卫持续保护。",
    headline: [
      { value: "~180 ms", label: "冷启动到首帧" },
      { value: "~137 MiB", label: "空闲 RSS" },
      { value: "47.9 MiB", label: "单文件" },
      { value: "0", label: "Electron / Chromium" },
    ],
    tableLabel: "跨平台热路径实测",
    tableContext: "同一台 Apple M1 Pro 宿主机；Ubuntu 26.04 / Windows 11 26H2 虚拟机",
    tableRows: [
      { metric: "10k 目录启动首帧", macos: "157–178 ms", linux: "144 ms", windows: "140–238 ms" },
      { metric: "10k 目录加载", macos: "~20–22 ms", linux: "17.9 ms", windows: "17.1–46.4 ms" },
      { metric: "20 万路径模糊搜索", macos: "9.6–9.7 ms", linux: "9.63 ms", windows: "9.63 ms" },
      { metric: "Mount VFS Stat（缓存）", macos: "0.59–0.85 µs", linux: "0.51 µs", windows: "0.31 µs" },
      { metric: "本机 Hash 32 MB", macos: "16.5 ms", linux: "16.3 ms", windows: "22.2 ms" },
    ],
    tableNote:
      "完整测量口径与门禁阈值见 docs/perf-gate.md；实际表现会随机型、文件库规模与运行状态变化。",
  },
};

const en: HomeCopy = {
  hero: {
    eyebrow: "SONAR 1.0 · NATIVE FILE WORKSPACE",
    title: "Every file.\nOne window.",
    subtitle:
      "Local drives, remote hosts, object storage, AI clients and native disks — all working in one native window.",
    primaryCta: "Download Sonar 1.0",
    secondaryCta: "Explore capabilities",
    meta: "Free · Apache-2.0 open source · macOS / Windows / Linux",
    installLabel: "One-line install",
    stageLabel: "Four working scenarios",
    stageNote: "Select a scenario to inspect its interaction and result.",
    stageTabs: [
      {
        id: "workspace",
        label: "Workspace",
        meta: "4 PANES · DEVICES",
        title: "Remote folders feel like local folders.",
        description:
          "Manage local drives, SSH, SMB, WebDAV, object storage and Sonar Connect in one sidebar, with up to four independent panes.",
        items: ["MacBook Pro · Local", "Studio NAS · SMB", "S3 / Team archive", "Pixel 9 · Read-only"],
      },
      {
        id: "preview",
        label: "Native preview",
        meta: "0 WEBVIEW",
        title: "Open and edit everyday formats natively.",
        description:
          "Markdown, PDFium WASM, Word / Excel, image editing, audio / video and archives are all drawn natively by MyGo.",
        items: ["Markdown · 3 states", "Excel · Virtual grid", "PDF · PDFium WASM", "Image · Standalone editor"],
      },
      {
        id: "gateway",
        label: "MCP gateway",
        meta: "LOCAL IPC",
        title: "AI reaches your files. You keep the boundary.",
        description:
          "Off and read-only by default, granted per device and folder; sensitive paths are blocked first and every call is audited locally.",
        items: ["Claude Code", "Codex CLI", "Cursor", "Claude Desktop"],
      },
      {
        id: "mount",
        label: "OS Mount",
        meta: "FSKIT · WINFSP · FUSE3",
        title: "S3 and Connect become native disks.",
        description:
          "Finder, Explorer and terminals read and write directly; writes stage locally, report conflicts and never overwrite silently.",
        items: ["/Volumes/Studio-S3", "/Volumes/Team-Daemon", "S3 · Staged writes", "Connect · Conflict guard"],
      },
    ],
    telemetryLabel: "Measured baseline / Apple M1 Pro",
    telemetryContext: "macOS 27.3.1 · Go 1.27.4 · 2026-12-26",
    telemetry: [
      { value: "~180 ms", label: "Cold start to first frame" },
      { value: "~137 MiB", label: "Idle RSS" },
      { value: "9.6 / 11.4 ms", label: "200k paths p50 / p95" },
      { value: "47.9 MiB", label: "Single binary" },
    ],
    protocolsLabel: "Protocols & formats",
    protocols: [
      "SSH",
      "SFTP",
      "SMB 2/3",
      "WebDAV",
      "S3",
      "R2 / OSS / COS",
      "Sonar Connect",
      "MCP",
      "FSKit / WinFsp / FUSE3",
    ],
  },
  access: {
    eyebrow: "01 / UNIFIED ACCESS",
    title: "Every entry point. One layer.",
    description:
      "Locations and devices share one sidebar, credential store and host model, so remote hosts, clouds and phones behave like local folders.",
    topologyLabel: "Choose an access path",
    nodes: [
      {
        id: "remote",
        label: "Remote hosts",
        meta: "SSH / SFTP · SMB · WEBDAV",
        title: "Turn a remote machine into the current directory.",
        description:
          "Start from your existing SSH config; pure-Go SMB and WebDAV share one host model and keep credentials in the system keychain.",
        points: [
          "Import ~/.ssh/config with multi-hop ProxyJump",
          "known_hosts / SHA256 trust and change warnings",
          "SMB2/3 read, write, rename, delete and capability reporting",
        ],
        statLabel: "Unified host model",
        statValue: "4 protocols",
      },
      {
        id: "storage",
        label: "Object storage",
        meta: "S3 · R2 · OSS · COS · KODO · TOS",
        title: "Every major object store in one pane.",
        description:
          "Six built-in presets sit beside custom S3; conditional writes, public links, temporary URLs and rclone.conf import are built in.",
        points: [
          "AWS S3, Cloudflare R2, Alibaba Cloud, Tencent Cloud, Qiniu and Volcengine",
          "MinIO / Ceph / custom S3 with conditional-write protection",
          "Preview and import rclone.conf without plaintext credential storage",
        ],
        statLabel: "Built-in presets",
        statValue: "6 clouds",
      },
      {
        id: "connect",
        label: "Sonar Connect",
        meta: "LAN DIRECT · RELAY FALLBACK",
        title: "Scan or paste a link to join the workspace.",
        description:
          "Pair with a persistent link or QR code. Same-LAN peers prefer mTLS direct; remote networks fall back to an official or self-hosted relay without exposing a public port.",
        points: [
          "mTLS direct on the LAN, automatic relay across networks",
          "Android 13+ and iOS 17+ join as read-only endpoints",
          "Revocable share scope and automatic reconnect for offline devices",
        ],
        statLabel: "Public ports",
        statValue: "0 exposed",
      },
    ],
    columns: [
      {
        title: "One credential store",
        description: "SSH, SMB, WebDAV, object storage and Connect share the system keychain; passwords and keys never land in a database.",
      },
      {
        title: "One host model",
        description: "Local, remote and cloud entries share favorites, tags, search, splits and operation history instead of five separate tools.",
      },
      {
        title: "One privacy boundary",
        description: "CloudOnly files are never downloaded silently by preview, Sync or MCP, and sensitive paths are blocked at the policy layer.",
      },
    ],
  },
  mount: {
    eyebrow: "02 / NATIVE MOUNT",
    title: "Cloud storage, as a native disk.",
    description:
      "Mount S3 and Sonar Connect / Daemon as native file systems readable and writable from Finder, Explorer, terminals and every other app.",
    platformsLabel: "Native requirements",
    platforms: [
      {
        id: "macos",
        name: "macOS 26+",
        requirement: "FSKit",
        detail: "A signed / notarized file system extension ships inside Sonar.app; macOS 13–15 has no Mount.",
      },
      {
        id: "windows",
        name: "Windows 10 / 11",
        requirement: "Official WinFsp",
        detail: "Settings detects and guides installation with at most one UAC prompt; never silent.",
      },
      {
        id: "linux",
        name: "Linux",
        requirement: "fuse3",
        detail: "Regular users mount and unmount through fusermount3 with no root access.",
      },
    ],
    terminalLabel: "Interactive CLI",
    terminalHint: "Switch across four commands and inspect their output",
    commands: [
      {
        id: "mount",
        label: "Mount",
        command: "sonar mount studio-s3 /Volumes/Studio-S3 --read-only",
        description: "Mount a configured S3 device at a chosen path; read-only connections stay read-only.",
        output: [
          "device: s3 / studio-s3",
          "mountpoint: /Volumes/Studio-S3",
          "cache: metadata + range blocks ready",
          "mode: read-only · ready",
        ],
      },
      {
        id: "list",
        label: "List",
        command: "sonar mount list --json",
        description: "Emit current mounts, devices, modes and staging state for scripts.",
        output: [
          "[",
          '  {"mountpoint":"/Volumes/Studio-S3","provider":"s3","mode":"read-only"},',
          '  {"mountpoint":"/Volumes/Team-Daemon","provider":"connect","mode":"read-write"}',
          "]",
        ],
      },
      {
        id: "unmount",
        label: "Unmount",
        command: "sonar unmount /Volumes/Studio-S3",
        description: "Commit or preserve staged data before unmounting; conflicts never overwrite silently.",
        output: [
          "flush pending writes: 0",
          "unmount: /Volumes/Studio-S3",
          "status: clean",
        ],
      },
      {
        id: "doctor",
        label: "Doctor",
        command: "sonar mount doctor",
        description: "Check FSKit / WinFsp / fuse3, leftover mounts, staging quota and platform limits.",
        output: [
          "platform dependency: ready",
          "staging quota: 1 GiB / mount",
          "crash leftovers: none",
          "S3 atomic rename: unavailable (ENOTSUP)",
        ],
      },
    ],
    note: "Mount is off by default and supports S3 and Sonar Connect / Daemon only; Android and iOS do not provide Mount. S3 has no atomic rename / move and returns ENOTSUP; read-only connections stay read-only.",
  },
  mcp: {
    eyebrow: "03 / AI SAFE FILE GATEWAY",
    title: "AI access, without handing over the boundary.",
    description:
      "Claude Code, Codex CLI, Cursor and Claude Desktop reach every connected location through standard MCP while Sonar keeps permissions, sensitive paths and audit local.",
    flowLabel: "Three-stage architecture",
    flow: [
      {
        step: "01",
        title: "AI client",
        meta: "STDIO MCP",
        description: "Existing AI clients issue standard MCP tool and resource requests with no client rewrite.",
      },
      {
        step: "02",
        title: "Sonar local gateway",
        meta: "UNIX SOCKET / NAMED PIPE",
        description: "Checks permission, mode, hardcoded sensitive paths and root boundaries in one place, then records every result.",
      },
      {
        step: "03",
        title: "Authorized source",
        meta: "LOCAL · SSH · S3 · CONNECT",
        description: "Reads only inside granted scope; content is marked untrusted_content and CloudOnly files stay untouched.",
      },
    ],
    auditLabel: "Filterable audit stream",
    auditNote: "Every allow, deny and error writes to operation_logs (source = mcp).",
    auditFilters: [
      { id: "all", label: "ALL" },
      { id: "allow", label: "ALLOW" },
      { id: "deny", label: "DENY" },
    ],
    auditEvents: [
      {
        id: "a1",
        time: "09:41:02",
        kind: "allow",
        tool: "sonar_list_hosts",
        path: "authorized hosts",
        detail: "3 hosts · 2 online",
      },
      {
        id: "a2",
        time: "09:41:04",
        kind: "allow",
        tool: "sonar_search",
        path: "~/Projects",
        detail: "20 hits · 14 ms",
      },
      {
        id: "d1",
        time: "09:41:06",
        kind: "deny",
        tool: "sonar_read_file",
        path: "~/.ssh/id_ed25519",
        detail: "sensitive path",
      },
      {
        id: "a3",
        time: "09:41:09",
        kind: "allow",
        tool: "sonar_read_file",
        path: "/Volumes/Team/report.pdf",
        detail: "budgeted · 3 pages",
      },
      {
        id: "d2",
        time: "09:41:12",
        kind: "deny",
        tool: "sonar_stat",
        path: "/etc/passwd",
        detail: "outside allowed root",
      },
      {
        id: "a4",
        time: "09:41:15",
        kind: "allow",
        tool: "sonar_space_stage",
        path: "Design/spec.fig",
        detail: "reference only · source untouched",
      },
    ],
    quickLabel: "Quick start",
    quickCommands: [
      {
        label: "Local gateway",
        command: "sonar mcp --when-closed=launch",
      },
      {
        label: "Claude Code",
        command:
          "claude mcp add --transport stdio --scope user sonar -- sonar mcp --when-closed=launch",
      },
      {
        label: "Codex CLI",
        command: "codex mcp add sonar -- sonar mcp --when-closed=launch",
      },
    ],
    cta: "Open the complete MCP manual",
    docsNote:
      "Off and read-only by default. Eight hardcoded sensitive-path categories are blocked before the allowlist; only Sonar control-plane directories and config.toml can never be exempted through denylist_exceptions.",
  },
  preview: {
    eyebrow: "04 / NATIVE PREVIEW",
    title: "Everyday formats. 100% native.",
    description:
      "Every built-in preview and editor is painted by MyGo on the GPU with no built-in WebView; PDF runs on embedded PDFium WebAssembly.",
    zeroWebviewLabel: "0 built-in WebView",
    formatsLabel: "7 native formats",
    formats: [
      { id: "markdown", label: "Markdown", meta: "3 editing states" },
      { id: "code", label: "Code / JSON", meta: "No 4 MiB limit" },
      { id: "pdf", label: "PDF", meta: "PDFium WASM" },
      { id: "office", label: "Office", meta: "Word · Excel · CSV" },
      { id: "images", label: "Images", meta: "Standalone editor" },
      { id: "media", label: "Audio / Video", meta: "Local & remote" },
      { id: "archives", label: "Archives", meta: "No-extract browsing" },
    ],
    details: {
      markdown: {
        title: "Markdown three states",
        description:
          "Preview, WYSIWYG and source operate on the same document; formulas show TeX source, Mermaid shows a highlighted code block and page scripts never run.",
        points: [
          "GFM tables, task lists, callouts, footnotes and collapsible frontmatter",
          "Fragments that cannot round-trip losslessly remain editable source boxes in WYSIWYG",
          "MDX, reference-style links or documents over 256 KB fall back to source as a whole with a clear reason",
        ],
      },
      code: {
        title: "Code and JSON",
        description:
          "Dozens of languages and configs across local, SSH, SMB, WebDAV and object storage save in place.",
        points: [
          "Removes the 4 MiB file-size limit",
          "Preserves BOM / CRLF and checks external conflicts before saving",
          "Native JSON format and minify",
        ],
      },
      pdf: {
        title: "PDF (PDFium WASM)",
        description:
          "Drawn directly by embedded PDFium WebAssembly, with streaming Range loads for large remote files.",
        points: [
          "Unembedded CJK fonts, thumbnails, outline and full-text search",
          "Text copy, zoom, dark invert and encrypted PDFs",
          "No WebView involved",
        ],
      },
      office: {
        title: "Word / Excel / CSV / TSV",
        description:
          "Native Word layout plus a virtual-grid Excel viewer optimized for large sheets.",
        points: [
          "Word: styles, lists, merged / nested tables, images, links, outline and search",
          "Excel: multiple sheets, sort / filter, frozen header, merged cells and TSV copy",
          "Virtualized CSV / TSV scrolling",
        ],
      },
      images: {
        title: "Image preview and standalone editor",
        description:
          "Preview adds zoom, pan, rotate, 1:1 and two-stage clarity; a separate window handles everyday edits while preserving metadata.",
        points: [
          "Rotate, flip, crop and resize",
          "Format conversion, compression, undo / redo and Save As",
          "Preserve EXIF / ICC",
        ],
      },
      media: {
        title: "Audio and video",
        description:
          "Native local and remote players with no built-in WebView.",
        points: [
          "Seek, playback speed, volume / mute, fullscreen and shortcuts",
          "Remote playback falls back to a temporary download on failure",
          "Native WAV / video Range stream path",
        ],
      },
      archives: {
        title: "Archives and extensions",
        description:
          "Browse archive structure inside Sonar and extract only when needed; third-party extensions remain optional.",
        points: [
          "Multi-column .zip / .tar.gz / .7z / .rar browsing without extracting everything",
          "Read-only WeChat .dat previews for images, audio and video",
          "Optional third-party HTML preview plugins may use WebView2 / WebKitGTK 4.1",
        ],
      },
    },
    markdown: {
      label: "Markdown three-state demo",
      states: [
        { id: "preview", label: "Preview" },
        { id: "wysiwyg", label: "WYSIWYG" },
        { id: "source", label: "Source" },
      ],
      previewTitle: "Sonar 1.0 release checklist",
      previewMeta: "~/Projects/release-notes.md",
      richLines: [
        { kind: "heading", text: "Sonar 1.0 Release checklist" },
        { kind: "paragraph", text: "Native preview, WYSIWYG and source editing share one document." },
        { kind: "task", text: "Six read-only MCP tools connected" },
        { kind: "task", text: "Mount verified across three platforms" },
      ],
      source: `# Sonar 1.0 Release checklist

Native preview, WYSIWYG and source editing share one document.

- [x] Six read-only MCP tools connected
- [x] Mount verified across three platforms

> Formulas show TeX source, Mermaid shows a highlighted code block and page scripts never run.`,
      note: "Fragments that cannot round-trip losslessly remain editable source boxes in WYSIWYG; MDX, reference-style links or documents over 256 KB fall back to source as a whole with a clear reason.",
    },
    webviewNote:
      "Windows WebView2 and Linux WebKitGTK 4.1 serve optional third-party HTML preview plugins only and are unrelated to built-in preview and editing.",
  },
  workbench: {
    eyebrow: "05 / WORKBENCH + NATIVE",
    title: "Cross-machine work, fast and undoable.",
    description:
      "Search, command execution, cross-host staging and rollback share one policy layer, audit store and native rendering base.",
    gridLabel: "3 × 2 / Core workbench",
    items: [
      {
        code: "01",
        title: "Quick Jump",
        description: "Move across folders, Finder tags, file contents, federated hosts and commands; optional semantic search falls back to keywords.",
        meta: "/  #  ?  @host  $",
      },
      {
        code: "02",
        title: "$ command panel",
        description: "Run a command in the current local or SSH directory, stream output into a read-only tab and save it as a tool action.",
        meta: "LOCAL / SSH ONLY",
      },
      {
        code: "03",
        title: "Workspaces",
        description: "Collect files and folders from any host into one virtual directory, reconnecting offline hosts automatically.",
        meta: "CROSS-HOST",
      },
      {
        code: "04",
        title: "Staging Area",
        description: "Collect files across local, remote and cloud folders; drag out to move, put back without touching the source.",
        meta: "MOVE / RESTORE",
      },
      {
        code: "05",
        title: "Operation timeline",
        description: "Persistently record moves, deletes, overwrites and transfers with search, pagination, hover undo and cross-session rollback.",
        meta: "ROLLBACK",
      },
      {
        code: "06",
        title: "Sonar Sync",
        description: "One-way sync to S3 / SSH / Connect, powered by Compare / Apply with a clear split between strong hashes and weak size + mtime checks.",
        meta: "COMPARE / APPLY",
      },
    ],
    nativeEyebrow: "NATIVE / MEASURED",
    nativeTitle: "Native GPU. No browser bundled.",
    nativeDescription:
      "Go + MyGo draw directly, with no Electron or Chromium. CI baselines and hot-path guards keep performance honest.",
    headline: [
      { value: "~180 ms", label: "Cold start to first frame" },
      { value: "~137 MiB", label: "Idle RSS" },
      { value: "47.9 MiB", label: "Single binary" },
      { value: "0", label: "Electron / Chromium" },
    ],
    tableLabel: "Cross-platform hot-path measurements",
    tableContext: "Same Apple M1 Pro host; Ubuntu 26.04 / Windows 11 26H2 virtual machines",
    tableRows: [
      { metric: "10k-dir first frame", macos: "157–178 ms", linux: "144 ms", windows: "140–238 ms" },
      { metric: "10k-dir load", macos: "~20–22 ms", linux: "17.9 ms", windows: "17.1–46.4 ms" },
      { metric: "200k-path fuzzy search", macos: "9.6–9.7 ms", linux: "9.63 ms", windows: "9.63 ms" },
      { metric: "Mount VFS Stat (cached)", macos: "0.59–0.85 µs", linux: "0.51 µs", windows: "0.31 µs" },
      { metric: "Local Hash 32 MB", macos: "16.5 ms", linux: "16.3 ms", windows: "22.2 ms" },
    ],
    tableNote:
      "Full methodology and gate thresholds live in docs/perf-gate.md; actual numbers depend on hardware, library size and runtime state.",
  },
};

export const homeCopyByLang: Record<Lang, HomeCopy> = { zh, en };
