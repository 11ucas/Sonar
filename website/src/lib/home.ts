import type { Lang } from "./assets";

export interface InstallCommandCopy {
  id: "macos" | "windows" | "linux";
  label: string;
  command: string;
  note: string;
}

export interface HeroCopy {
  eyebrow: string;
  titleLead: string;
  titleAccent: string;
  subtitle: string;
  downloadCta: string;
  featuresCta: string;
  docsCta: string;
  meta: string;
  installLabel: string;
  installNote: string;
  installTabs: InstallCommandCopy[];
  telemetryLabel: string;
  telemetryContext: string;
  telemetry: Array<{ value: string; label: string }>;
  stageLabel: string;
  stageHint: string;
  stageTabs: Array<{ id: "workspace" | "preview" | "mcp"; label: string; meta: string }>;
  previewModes: Array<{ id: "preview" | "wysiwyg" | "source"; label: string }>;
  stageUi: {
    locations: string;
    files: string;
    preview: string;
    policy: string;
    audit: string;
    allowed: string;
    denied: string;
    workspaceNote: string;
    previewNote: string;
    mcpNote: string;
  };
}

export interface EcosystemCopy {
  label: string;
  note: string;
  items: Array<{ code: string; label: string }>;
}

export interface AccessTabCopy {
  id: "remote" | "storage" | "connect";
  label: string;
  protocol: string;
  title: string;
  description: string;
  bullets: string[];
  specs: Array<{ label: string; value: string }>;
  visual: {
    title: string;
    rows: Array<{ name: string; kind: string; state: string }>;
    footer: string;
  };
}

export interface AccessCopy {
  eyebrow: string;
  title: string;
  description: string;
  tabs: AccessTabCopy[];
  note: string;
  cta: string;
}

export interface MountCopy {
  eyebrow: string;
  title: string;
  description: string;
  platformLabel: string;
  platforms: Array<{ name: string; req: string; note: string }>;
  featureLabel: string;
  features: Array<{ title: string; description: string }>;
  cliLabel: string;
  cliNote: string;
  cliCommands: string[];
  cliOutput: Array<{ line: string; tone: "ok" | "muted" | "warn" }>;
  limits: string;
  cta: string;
}

export interface McpHomeCopy {
  eyebrow: string;
  title: string;
  description: string;
  flow: {
    clientsLabel: string;
    clients: string[];
    gatewayLabel: string;
    gatewayTitle: string;
    gatewayNote: string;
    gatewayPoints: string[];
    sourcesLabel: string;
    sources: string[];
    allowedLabel: string;
    deniedLabel: string;
  };
  security: Array<{ title: string; description: string }>;
  commandLabel: string;
  command: string;
  auditLabel: string;
  auditNote: string;
  auditColumns: {
    result: string;
    tool: string;
    target: string;
    detail: string;
  };
  auditEvents: Array<{
    result: "ALLOW" | "DENY";
    tool: string;
    target: string;
    detail: string;
  }>;
  cta: string;
  manualCta: string;
}

export interface PreviewTabCopy {
  id: "markdown" | "pdf" | "office" | "image" | "media" | "code" | "archive";
  label: string;
  code: string;
  title: string;
  description: string;
  bullets: string[];
  status: string;
}

export interface PreviewCopy {
  eyebrow: string;
  title: string;
  description: string;
  badges: string[];
  tabs: PreviewTabCopy[];
  note: string;
  cta: string;
}

export interface WorkbenchCopy {
  eyebrow: string;
  title: string;
  description: string;
  openLabel: string;
  cells: Array<{
    code: string;
    label: string;
    title: string;
    description: string;
    bullets: string[];
    href: string;
  }>;
  cta: string;
}

export interface NativeCopy {
  eyebrow: string;
  title: string;
  description: string;
  baselineLabel: string;
  baseline: Array<{ value: string; label: string }>;
  tableLabel: string;
  tableNote: string;
  columns: [string, string, string];
  rows: Array<{ metric: string; macos: string; linux: string; windows: string }>;
  environment: string;
  pipeline: string[];
  webviewNote: string;
  gateNote: string;
  cta: string;
}

export interface HomeCopy {
  hero: HeroCopy;
  ecosystem: EcosystemCopy;
  access: AccessCopy;
  mount: MountCopy;
  mcp: McpHomeCopy;
  preview: PreviewCopy;
  workbench: WorkbenchCopy;
  native: NativeCopy;
}

const zh: HomeCopy = {
  hero: {
    eyebrow: "SONAR 1.0 / NATIVE FILE WORKSPACE",
    titleLead: "不止 Finder。",
    titleAccent: "所有文件，一个原生窗口。",
    subtitle:
      "把本机、SSH / SMB / WebDAV、对象存储、手机共享端、系统原生挂载与 AI 安全文件网关，收进同一个 Go + MyGo 原生 GPU 工作台。",
    downloadCta: "下载 Sonar 1.0",
    featuresCta: "查看核心能力",
    docsCta: "阅读 README",
    meta: "Apache-2.0 · macOS / Windows / Linux · Android / iOS 只读共享端",
    installLabel: "ONE-LINE INSTALL",
    installNote: "macOS 默认一键命令；Windows 与 Linux 可切换后复制。",
    installTabs: [
      {
        id: "macos",
        label: "macOS",
        command:
          "curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash",
        note: "自动识别 Apple Silicon / Intel 并安装最新稳定版。",
      },
      {
        id: "windows",
        label: "Windows",
        command: "Sonar-<version>-windows-<arch>-setup.exe",
        note: "运行安装向导，或使用便携版 .zip；两者均附带 sonar-cli.exe。",
      },
      {
        id: "linux",
        label: "Linux",
        command: "tar -xzf Sonar-<version>-linux-<arch>.tar.gz && ./install.sh --with-daemon",
        note: "解压后运行安装脚本；--with-daemon 同时启用 systemd --user 服务。",
      },
    ],
    telemetryLabel: "MEASURED BASELINE / APPLE M1 PRO",
    telemetryContext: "macOS 27.3.1 · Go 1.27.4 · 2026-12-26 · 由 perf-gate CI 持续守门",
    telemetry: [
      { value: "~180 ms", label: "冷启动到首帧" },
      { value: "~137 MiB", label: "启动 5 秒空闲 RSS" },
      { value: "9.6 / 11.4 ms", label: "20 万路径搜索 p50 / p95" },
      { value: "47.9 MiB", label: "单文件发布体积" },
    ],
    stageLabel: "INTERACTIVE PLACEHOLDER STAGE",
    stageHint: "点击舞台标签切换工作区、Markdown 三态与 MCP 审计流；后续可直接替换为暗色实拍。",
    stageTabs: [
      { id: "workspace", label: "WORKSPACE", meta: "NATIVE GPU / 3-PANE" },
      { id: "preview", label: "MARKDOWN", meta: "PREVIEW / WYSIWYG / SOURCE" },
      { id: "mcp", label: "MCP POLICY", meta: "LOCAL IPC / AUDITED" },
    ],
    previewModes: [
      { id: "preview", label: "预览" },
      { id: "wysiwyg", label: "所见即所得" },
      { id: "source", label: "源码" },
    ],
    stageUi: {
      locations: "位置与设备",
      files: "文件",
      preview: "预览",
      policy: "策略守卫",
      audit: "审计流",
      allowed: "允许",
      denied: "拒绝",
      workspaceNote: "本机 + SSH + 媒体桶，同一窗口内浏览、对照与操作。",
      previewNote: "Markdown 三态全部原生渲染，不挂内置 WebView。",
      mcpNote: "客户端请求先经过本机策略守卫，再按授权根目录访问。",
    },
  },
  ecosystem: {
    label: "ECOSYSTEM / 互操作",
    note: "协议与系统层原生互操作；FSKit / WinFsp / FUSE3 仅用于 Mount，WebView2 / WebKitGTK 仅用于可选第三方 HTML 插件。",
    items: [
      { code: "SSH", label: "SSH / SFTP" },
      { code: "SMB", label: "SMB 2 / 3" },
      { code: "DAV", label: "WebDAV" },
      { code: "S3", label: "S3 family" },
      { code: "RCL", label: "rclone.conf" },
      { code: "LINK", label: "Sonar Connect" },
      { code: "MCP", label: "MCP clients" },
      { code: "FSK", label: "FSKit" },
      { code: "WFP", label: "WinFsp" },
      { code: "FUSE", label: "FUSE3" },
      { code: "DROID", label: "Android 13+" },
      { code: "IOS", label: "iOS 17+" },
    ],
  },
  access: {
    eyebrow: "01 / UNIFIED ACCESS",
    title: "一个接入层，连接所有位置。",
    description:
      "位置与设备共用同一套侧边栏与添加流程；本机、远程主机、云桶和手机共享端不再是四套割裂的功能。",
    tabs: [
      {
        id: "remote",
        label: "远程主机",
        protocol: "SSH / SFTP · SMB · WebDAV",
        title: "一个网络主机模型，覆盖远程与局域网。",
        description:
          "从 ~/.ssh/config 导入，或直接添加 SSH / SFTP、SMB、WebDAV 连接；凭据进系统钥匙串，远程目录像本地一样打开。",
        bullets: [
          "SSH 支持 ProxyJump 多跳、known_hosts / SHA256 指纹确认与首次信任，登录密码及加密私钥口令进入系统钥匙串。",
          "SMB2/3 与 WebDAV 为纯 Go 实现，支持读写、重命名与删除；WebDAV 支持 HTTP / HTTPS、Basic 或 Bearer。",
          "SFTP / SMB / WebDAV 共用主机模型、凭据、添加弹窗与能力降级声明，离线设备可重连。",
        ],
        specs: [
          { label: "PROTOCOLS", value: "SSH · SFTP · SMB · WebDAV" },
          { label: "TRUST", value: "known_hosts / TOFU" },
          { label: "SECRETS", value: "系统钥匙串" },
        ],
        visual: {
          title: "网络主机 / 已连接",
          rows: [
            { name: "~/Projects", kind: "LOCAL", state: "READY" },
            { name: "prod-eu-1", kind: "SSH", state: "DIRECT" },
            { name: "studio-nas", kind: "SMB", state: "READY" },
            { name: "docs.example", kind: "WEBDAV", state: "READY" },
          ],
          footer: "统一主机模型 · 凭据不进数据库明文",
        },
      },
      {
        id: "storage",
        label: "对象存储",
        protocol: "S3 · R2 · OSS · COS · KODO · TOS",
        title: "主流云桶原生预设，自定义 S3 也能接。",
        description:
          "AWS S3、Cloudflare R2、阿里云 OSS、腾讯云 COS、七牛云 Kodo、火山引擎 TOS 与 MinIO / Ceph / 自定义 S3，在同一个文件列表里预览、上传与分享。",
        bullets: [
          "条件写入保护：优先 If-Match / If-None-Match，兼容端点回退 HEAD 预检，避免覆盖他人改动。",
          "复制公开外链或生成临时链接，不必切到云厂商控制台。",
          "支持从 rclone.conf 预览并导入 S3 系 / SFTP / SMB / WebDAV 设备，凭据直入系统钥匙串。",
        ],
        specs: [
          { label: "PRESETS", value: "6 家 + 自定义 S3" },
          { label: "WRITES", value: "Conditional / If-Match" },
          { label: "IMPORT", value: "rclone.conf 预览导入" },
        ],
        visual: {
          title: "对象存储 / 6 个连接",
          rows: [
            { name: "media-2026", kind: "AWS S3", state: "READY" },
            { name: "static-cdn", kind: "CLOUDFLARE R2", state: "READY" },
            { name: "assets-cn", kind: "ALIYUN OSS", state: "READY" },
            { name: "archive", kind: "VOLCENGINE TOS", state: "READ ONLY" },
          ],
          footer: "条件写 · 外链 / 临时链接 · rclone 导入",
        },
      },
      {
        id: "connect",
        label: "Sonar Connect",
        protocol: "QR / LINK · mTLS · RELAY",
        title: "扫码或粘贴链接，跨网络加入同一工作区。",
        description:
          "持久链接或二维码配对；同局域网优先 mTLS 直连，跨网自动回落官方或自建中转。Android 13+ 与 iOS 17+ 可作为只读共享端。",
        bullets: [
          "同局域网优先直连，跨网自动中转，不需要数据线、FTP 或端口映射。",
          "共享范围可随时收回；凭据留在本机，移动端仅作为只读共享端。",
          "已配对设备离线重开后可恢复共享，桌面点击离线设备会立即重连。",
        ],
        specs: [
          { label: "DIRECT", value: "同局域网 mTLS" },
          { label: "RELAY", value: "官方 / 自建中转" },
          { label: "MOBILE", value: "Android / iOS 只读" },
        ],
        visual: {
          title: "Sonar Connect / 4 台设备",
          rows: [
            { name: "MacBook Pro", kind: "LOCAL", state: "SHARING" },
            { name: "Studio PC", kind: "CONNECT", state: "LAN mTLS" },
            { name: "Pixel 9", kind: "ANDROID", state: "ENDPOINT" },
            { name: "iPad Pro", kind: "IOS", state: "ENDPOINT" },
          ],
          footer: "扫码 / 链接配对 · 局域网优先 · 跨网自动中转",
        },
      },
    ],
    note: "所有接入都复用同一套权限、凭据、搜索与传输管线；Sonar Connect 的移动端只读边界不会被桌面目录权限绕过。",
    cta: "查看接入层完整能力",
  },
  mount: {
    eyebrow: "02 / NATIVE OS MOUNT",
    title: "云存储，也是系统原生磁盘。",
    description:
      "Mount 把 S3 与 Sonar Connect / Daemon 挂载进 Finder、Explorer 与终端；主开关默认关闭，按平台检查依赖，写入走本地暂存并拒绝静默覆盖。",
    platformLabel: "平台依赖",
    platforms: [
      {
        name: "macOS 26+",
        req: "FSKit 文件系统扩展",
        note: "随 Sonar.app 签名与公证分发，在「系统设置 → 通用 → 登录项与扩展 → 文件系统扩展」启用；macOS 13–15 不提供。",
      },
      {
        name: "Windows 10 / 11",
        req: "官方 WinFsp",
        note: "设置内检测并引导安装，最多一次 UAC，绝不静默安装；关闭 Mount 只卸载 Sonar 挂载，不卸载 WinFsp。",
      },
      {
        name: "Linux",
        req: "fuse3 / fusermount3",
        note: "普通用户即可挂载与卸载，无需 root；通过纯 Go go-fuse v2 适配。",
      },
    ],
    featureLabel: "读写与可靠性",
    features: [
      {
        title: "Copy-on-write 本地暂存",
        description:
          "写入先进入暂存，在 fsync / flush / 关闭 / 重命名 / 卸载前提交；默认每挂载 1 GiB 配额，失败保留暂存与恢复元数据。",
      },
      {
        title: "冲突显式报错，绝不静默覆盖",
        description:
          "Connect 校验修改时间；S3 优先 ETag If-Match / If-None-Match，兼容端点回退 HEAD 预检。",
      },
      {
        title: "崩溃残留可恢复",
        description: "异常退出后识别残留暂存并提示清理或恢复；目录、元数据与范围读取带短缓存、预读与重试。",
      },
      {
        title: "设置页与 CLI 同一套能力",
        description:
          "默认关闭的主开关、依赖检测与重新检测；CLI 支持 mount、unmount、list [--json] 与 doctor。",
      },
    ],
    cliLabel: "CLI SESSION / MOUNT",
    cliNote: "Windows 使用 sonar-cli.exe；以下命令在终端中直接运行。",
    cliCommands: [
      "sonar mount doctor",
      "sonar mount s3-media /Volumes/s3-media",
      "sonar mount list --json",
      "sonar unmount /Volumes/s3-media",
    ],
    cliOutput: [
      { line: "mount backend: ready", tone: "ok" },
      { line: "staging quota: 1 GiB / mount", tone: "muted" },
      { line: "conflict policy: explicit-fail", tone: "muted" },
      { line: "mounted: s3-media -> /Volumes/s3-media (read_write)", tone: "ok" },
    ],
    limits:
      "限制：仅支持 S3 与 Sonar Connect / Daemon；S3 不支持原子重命名 / 移动并返回 ENOTSUP；只读连接保持只读；Android / iOS 不提供 Mount。",
    cta: "阅读 Mount 文档",
  },
  mcp: {
    eyebrow: "03 / SECURE MCP GATEWAY",
    title: "让 AI 访问所有文件，权限仍由 Sonar 掌控。",
    description:
      "Claude Code、Codex CLI、Cursor 与 Claude Desktop 通过标准 MCP 访问本机、SSH、SMB、WebDAV、对象存储、Sonar Connect 与手机共享端；默认关闭、默认只读，每次允许与拒绝都落入本地审计。",
    flow: {
      clientsLabel: "AI 客户端",
      clients: ["Claude Code", "Codex CLI", "Cursor", "Claude Desktop"],
      gatewayLabel: "SONAR MCP",
      gatewayTitle: "本地策略守卫",
      gatewayNote: "先校验设备、根目录、敏感路径与符号链接，再经本机 IPC 转发。",
      gatewayPoints: ["默认关闭 · 默认只读", "按设备 / 文件夹授权", "硬编码敏感路径黑名单", "允许与拒绝全程审计"],
      sourcesLabel: "授权数据源",
      sources: ["本机", "SSH", "SMB", "WebDAV", "对象存储", "Connect", "手机共享端"],
      allowedLabel: "ALLOW",
      deniedLabel: "DENY",
    },
    security: [
      {
        title: "默认最小权限",
        description: "网关先关闭，开启后仍为只读；按设备与文件夹逐项授权，写入能力需明确配置。",
      },
      {
        title: "硬编码敏感路径守卫",
        description:
          "~/.ssh、云凭据、钥匙串、浏览器凭据、.env、私钥、系统目录与 Sonar 控制面均在白名单前拦截；仅控制面永远不可豁免，其余类别可用 denylist_exceptions 精确放宽。",
      },
      {
        title: "仅本机通信",
        description:
          "Unix Socket（0600）或 Windows Named Pipe；可选回环 Streamable HTTP 仅绑定 127.0.0.1 并校验 Host、Origin 与 Bearer。",
      },
      {
        title: "预算化读取与不可信内容标记",
        description:
          "文本、Office、PDF、图片、压缩包成员与微信 .dat 都受限；CloudOnly 不静默下载，返回内容标记为不可信数据。",
      },
    ],
    commandLabel: "QUICK START",
    command: "sonar mcp --when-closed=launch",
    auditLabel: "POLICY / AUDIT STREAM",
    auditNote: "模拟审计占位；真实记录写入本地 operation_logs，可在「设置 → AI 网关（MCP）」筛选。",
    auditColumns: {
      result: "结果",
      tool: "工具",
      target: "目标",
      detail: "原因 / 耗时",
    },
    auditEvents: [
      {
        result: "ALLOW",
        tool: "sonar_list_hosts",
        target: "7 authorized",
        detail: "local · s3-media · ssh-prod",
      },
      {
        result: "ALLOW",
        tool: "sonar_read_file",
        target: "local:~/Documents/plan.md",
        detail: "budget 8 KiB · 14 ms",
      },
      {
        result: "DENY",
        tool: "sonar_read_file",
        target: "local:~/.ssh/id_ed25519",
        detail: "sensitive_path_blocked",
      },
      {
        result: "ALLOW",
        tool: "sonar_space_stage",
        target: "s3-media:/drafts/spec.pdf",
        detail: "reference only · source untouched",
      },
    ],
    cta: "打开 /mcp 专题页",
    manualCta: "阅读配置文档",
  },
  preview: {
    eyebrow: "04 / NATIVE PREVIEW & EDIT",
    title: "100% 原生预览与编辑。零内置 WebView。",
    description:
      "内置预览与编辑全部由 MyGo 原生 GPU 绘制：PDF 通过内嵌 PDFium（WebAssembly）直接渲染，不是 WebView；Office、Markdown、代码、图片、音视频与压缩包同样不挂旧版内置 WebView 插件。",
    badges: ["ZERO BUILT-IN WEBVIEW", "PDFIUM WASM", "NATIVE GPU", "OFFICE NATIVE", "MEDIA NATIVE"],
    tabs: [
      {
        id: "markdown",
        label: "Markdown",
        code: "MD / 3-STATE",
        title: "预览、所见即所得、源码三态。",
        description:
          "原生预览、原生所见即所得与源码编辑三态；预览完整渲染 GFM 与可折叠 frontmatter，所见即所得编辑常规富文本，难以无损排版的片段保留为可编辑源码框，整篇不兼容时回退源码并说明原因。",
        bullets: [
          "支持 GFM 表格、任务清单、Callout、脚注、代码高亮、大纲与可折叠 frontmatter。",
          "所见即所得支持常规 GFM 富文本；frontmatter、脚注、Callout、原始 HTML、公式与 Mermaid 保留为可编辑源码框。",
          "MDX、引用式链接或超过 256 KB 的文档整篇回退原生源码编辑器，并保留编码、换行与外部修改冲突提示。",
          "公式显示 TeX 源码、Mermaid 显示高亮代码块；不执行页面脚本。",
        ],
        status: "三态切换 · 原生块降级 · 无损往返校验",
      },
      {
        id: "pdf",
        label: "PDF",
        code: "PDFIUM / WASM",
        title: "PDFium（WebAssembly）直接绘制。",
        description: "内嵌 PDFium 在预览区直接绘制，不是 WebView；远程大文件通过 Range 流式加载。",
        bullets: [
          "支持未嵌入中文字体、缩略图、大纲、全文搜索、文本选择与复制。",
          "支持缩放、暗色反色与加密 PDF 密码输入。",
          "后台预热编译缓存，热缓存打开约 0.4 秒；主进程不保留大块编译临时堆。",
        ],
        status: "PDFium WASM · Range 流式加载 · 加密 PDF",
      },
      {
        id: "office",
        label: "Word / Excel",
        code: "DOCX / XLSX / CSV",
        title: "Word 与表格全部原生渲染。",
        description:
          "Word 采用流式 XML 解析与原生排版；Excel 使用虚拟网格并按 sheet 懒加载；CSV / TSV 虚拟滚动。",
        bullets: [
          "Word：段落样式、列表、合并与嵌套表格、图片、链接、大纲、查找与缩放；大纲默认收起。",
          "Excel：多工作表、排序筛选、冻结首行、合并单元格、TSV 复制与虚拟网格。",
          "CSV / TSV：虚拟滚动、排序、筛选与列宽调整。",
        ],
        status: "原生文档渲染 · 虚拟网格 · 懒加载",
      },
      {
        id: "image",
        label: "图片",
        code: "PREVIEW / IMAGE EDITOR",
        title: "预览与独立原生图片编辑器。",
        description:
          "预览支持缩放、拖拽、旋转、1:1 与两级清晰度；独立原生编辑器提供旋转、翻转、裁剪、调整大小、格式转换、压缩、撤销重做与另存为。",
        bullets: [
          "独立原生窗口，不挂载 WebView。",
          "保留 EXIF / ICC 元数据。",
          "操作预览与最终保存共用同一套原生图片编辑引擎。",
        ],
        status: "原生画布 · EXIF / ICC 保留 · 另存为",
      },
      {
        id: "media",
        label: "音视频",
        code: "AUDIO / VIDEO",
        title: "本地与远程原生播放器。",
        description: "音视频内置播放器已原生化，支持本地与远程流；远程视频失败时可临时下载后播放。",
        bullets: [
          "支持进度拖动、倍速、音量 / 静音、全屏与快捷键。",
          "音频走原生解码与远程分块缓存流读取。",
          "视频使用 512 KiB Range 流路径并交由系统原生播放器呈现。",
        ],
        status: "原生播放器 · Range 流 · 全屏快捷键",
      },
      {
        id: "code",
        label: "代码 / JSON",
        code: "NATIVE CODE EDITOR",
        title: "几十种语言与配置，本地和远程直接保存。",
        description:
          "原生 MyGo 编辑器覆盖几十种语言与配置文件，支持本地、SSH、SMB、WebDAV 与对象存储。",
        bullets: [
          "移除旧版 4 MiB 文件大小限制。",
          "保留 BOM / CRLF，保存前检测外部修改并提示冲突。",
          "JSON 支持原生格式化与压缩，语法高亮、行号、括号匹配与搜索。",
        ],
        status: "无 4 MiB 限制 · 远端原地保存 · 冲突保护",
      },
      {
        id: "archive",
        label: "压缩包",
        code: "ZIP / TAR / 7Z / RAR",
        title: "多栏直览，按需解压。",
        description: "无需先解压，压缩包在多栏视图中逐层展开，选中文件即可预览。",
        bullets: [
          "支持 .zip / .tar.gz / .7z / .rar 多栏浏览。",
          "本地与远程压缩包统一体验，只解压需要的文件。",
          "只读浏览微信 .dat 资源，并支持图片 / 音频 / 视频预览。",
        ],
        status: "多栏浏览 · 按需解压 · 微信 .dat",
      },
    ],
    note: "Windows WebView2 Runtime 与 Linux WebKitGTK 4.1 只用于可选的第三方 HTML 预览插件；内置预览与编辑不依赖它们。",
    cta: "查看功能手册",
  },
  workbench: {
    eyebrow: "05 / WORKBENCH & TRUST LOOP",
    title: "跨机器工作台，可托付的操作闭环。",
    description:
      "从定位、执行、对照到撤销与审计，同一套工作台贯穿本机、远端与云端；不再把文件名、传输、回滚与权限拆散在多个工具里。",
    openLabel: "打开模块",
    cells: [
      {
        code: "A",
        label: "LOCATE & EXECUTE",
        title: "从 Quick Jump 到 $ 命令面板。",
        description: "先用前缀直达目标，再在当前本机或 SSH 目录执行命令，输出流式进入只读标签页。",
        bullets: [
          "Quick Jump：/ 目录 · # Finder 标签 · ? 正文 · @host / @all 联邦搜索 · $ 命令。",
          "可选语义搜索接入 Ollama 或 OpenAI 兼容服务，默认关闭、增量索引、不内置模型，失败自动回退关键词。",
          "$ 命令经过白名单 / 确认策略门与审计，可保存为可复用工具动作；Provider Exec v1 仅覆盖本机与 SSH。",
        ],
        href: "/features/#workflow",
      },
      {
        code: "B",
        label: "ARRANGE & COMPARE",
        title: "多标签、自由分屏、工作区与暂存区。",
        description: "在同一个窗口里对照四个目录、跨设备收集文件，并在 Git 仓库中切换到 Dev Mode。",
        bullets: [
          "最多 4 个独立目录窗格，支持垂直 / 水平 / 拖拽边缘分屏与预览分屏。",
          "Workspaces 把任意主机的文件和文件夹汇聚到虚拟目录；双列表成员选择器与离线自动连接。",
          "Staging Area 底部网格支持多选、全选、框选与归位；Dev Mode 提供分支、worktree、Changes 与 GitHub PR。",
        ],
        href: "/features/#workflow",
      },
      {
        code: "C",
        label: "TRANSFER & RECOVER",
        title: "传输、操作时间线与跨会话回滚。",
        description: "每次移动、删除、覆盖与传输都有可追溯记录；失败重试与撤销都进入同一套审计闭环。",
        bullets: [
          "持久化操作日志记录移动 / 删除 / 覆盖 / 传输，表格 + 抽屉时间线支持搜索、分页与跨会话撤销。",
          "传输支持带宽限制、完成后校验和与持久化队列历史。",
          "Compare / Apply 引擎支持递归比较、过滤、两阶段执行、幂等与回滚，并区分强内容哈希与弱 size+mtime 置信度。",
        ],
        href: "/features/#trust",
      },
      {
        code: "D",
        label: "SYSTEM & AUDIT",
        title: "共享策略、系统集成与隐私边界。",
        description: "MCP、命令执行与回滚共用同一套策略守卫和 operation_logs，不在各处重复实现权限逻辑。",
        bullets: [
          "共享策略守卫与操作 / 审计存储统一服务 MCP、Provider Exec、传输、文件操作与 Sync。",
          "Finder 标签、系统剪贴板、Open With、应用内废纸篓与跨卷校验移动。",
          "iCloud CloudOnly 文件不会被预览、同步或 MCP 静默下载；密码与密钥进入系统钥匙串。",
        ],
        href: "/features/#trust",
      },
    ],
    cta: "打开完整功能手册",
  },
  native: {
    eyebrow: "06 / NATIVE GPU / MEASURED",
    title: "Go + MyGo 原生 GPU，跨平台实测。",
    description:
      "桌面端直接由 Go 与 MyGo 在 GPU 上绘制，不携带 Electron 或 Chromium；macOS、Windows 与 Linux 共用同一套交互模型和快捷键，并以 CGO_ENABLED=0 构建单文件。",
    baselineLabel: "APPLE M1 PRO BASELINE",
    baseline: [
      { value: "~180 ms", label: "冷启动到首帧" },
      { value: "~137 MiB", label: "空闲 RSS" },
      { value: "47.9 MiB", label: "发布单文件" },
    ],
    tableLabel: "CROSS-PLATFORM HOTPATH BASELINE",
    tableNote:
      "同一台 Apple M1 Pro 宿主机上的真机 / VMPal 虚拟机实测；远程 Provider 使用本地回环测试服务，覆盖真实协议路径。",
    columns: ["macOS arm64", "Ubuntu 26.04 arm64", "Windows 11 arm64"],
    rows: [
      {
        metric: "10k 目录启动首帧",
        macos: "157–178 ms",
        linux: "144 ms",
        windows: "140–238 ms",
      },
      {
        metric: "10k 目录加载",
        macos: "~20–22 ms",
        linux: "17.9 ms",
        windows: "17.1–46.4 ms",
      },
      {
        metric: "PDF 热缓存打开",
        macos: "0.36–0.50 s",
        linux: "93 ms",
        windows: "353 ms",
      },
      {
        metric: "Excel 10k 行首次视图",
        macos: "47–50 ms",
        linux: "48.9 ms",
        windows: "54.9 ms",
      },
      {
        metric: "20 万路径模糊搜索",
        macos: "9.6–9.7 ms",
        linux: "9.63 ms",
        windows: "9.63 ms",
      },
      {
        metric: "本机 Hash 32 MB",
        macos: "16.5 ms",
        linux: "16.3 ms",
        windows: "22.2 ms",
      },
    ],
    environment:
      "Apple M1 Pro / 32 GB · macOS 27.3.1 · Ubuntu 26.04 (Wayland / llvmpipe) · Windows 11 26H2 · Go 1.27.4 · 2026-12-26",
    pipeline: ["GO CORE", "MYGO GPU PAINTER", "OS SURFACE", "NO ELECTRON"],
    webviewNote:
      "Windows WebView2 与 Linux WebKitGTK 仅用于可选的第三方 HTML 预览插件；内置预览、编辑与主界面均为原生渲染。",
    gateNote:
      "冷启动、空闲 RSS、发布体积与热点路径由 perf-gate 和 Go benchmark 持续守门；实际数字随机器与文件库变化。",
    cta: "查看性能门禁",
  },
};

const en: HomeCopy = {
  hero: {
    eyebrow: "SONAR 1.0 / NATIVE FILE WORKSPACE",
    titleLead: "Beyond Finder.",
    titleAccent: "Every file, one native window.",
    subtitle:
      "Local drives, SSH / SMB / WebDAV, object storage, mobile endpoints, native OS mounts and a secure AI file gateway — in one Go + MyGo native GPU workspace.",
    downloadCta: "Download Sonar 1.0",
    featuresCta: "Explore capabilities",
    docsCta: "Read the README",
    meta: "Apache-2.0 · macOS / Windows / Linux · Android / iOS read-only endpoints",
    installLabel: "ONE-LINE INSTALL",
    installNote: "macOS is the default one-liner; switch to Windows or Linux to copy their install instruction.",
    installTabs: [
      {
        id: "macos",
        label: "macOS",
        command:
          "curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash",
        note: "Detects Apple Silicon / Intel and installs the latest stable release.",
      },
      {
        id: "windows",
        label: "Windows",
        command: "Sonar-<version>-windows-<arch>-setup.exe",
        note: "Run the installer wizard or use the portable .zip; both include sonar-cli.exe.",
      },
      {
        id: "linux",
        label: "Linux",
        command: "tar -xzf Sonar-<version>-linux-<arch>.tar.gz && ./install.sh --with-daemon",
        note: "Extract and run the install script; --with-daemon also enables a systemd --user service.",
      },
    ],
    telemetryLabel: "MEASURED BASELINE / APPLE M1 PRO",
    telemetryContext: "macOS 27.3.1 · Go 1.27.4 · 2026-12-26 · guarded by perf-gate CI",
    telemetry: [
      { value: "~180 ms", label: "Cold start to first frame" },
      { value: "~137 MiB", label: "Idle RSS at 5 s" },
      { value: "9.6 / 11.4 ms", label: "200k-path search p50 / p95" },
      { value: "47.9 MiB", label: "Single release binary" },
    ],
    stageLabel: "INTERACTIVE PLACEHOLDER STAGE",
    stageHint:
      "Switch between workspace, Markdown modes and the MCP audit stream. Replace the slot with dark captures or video later.",
    stageTabs: [
      { id: "workspace", label: "WORKSPACE", meta: "NATIVE GPU / 3-PANE" },
      { id: "preview", label: "MARKDOWN", meta: "PREVIEW / WYSIWYG / SOURCE" },
      { id: "mcp", label: "MCP POLICY", meta: "LOCAL IPC / AUDITED" },
    ],
    previewModes: [
      { id: "preview", label: "Preview" },
      { id: "wysiwyg", label: "WYSIWYG" },
      { id: "source", label: "Source" },
    ],
    stageUi: {
      locations: "Locations & Devices",
      files: "Files",
      preview: "Preview",
      policy: "Policy guard",
      audit: "Audit stream",
      allowed: "ALLOW",
      denied: "DENY",
      workspaceNote: "Local, SSH and media bucket side by side in one window.",
      previewNote: "All three Markdown modes render natively; no built-in WebView.",
      mcpNote: "Client requests pass the local policy guard before reaching authorized roots.",
    },
  },
  ecosystem: {
    label: "ECOSYSTEM / INTEROP",
    note: "Native protocol and OS interoperability. FSKit / WinFsp / FUSE3 apply to Mount only; WebView2 / WebKitGTK are only for optional third-party HTML plugins.",
    items: [
      { code: "SSH", label: "SSH / SFTP" },
      { code: "SMB", label: "SMB 2 / 3" },
      { code: "DAV", label: "WebDAV" },
      { code: "S3", label: "S3 family" },
      { code: "RCL", label: "rclone.conf" },
      { code: "LINK", label: "Sonar Connect" },
      { code: "MCP", label: "MCP clients" },
      { code: "FSK", label: "FSKit" },
      { code: "WFP", label: "WinFsp" },
      { code: "FUSE", label: "FUSE3" },
      { code: "DROID", label: "Android 13+" },
      { code: "IOS", label: "iOS 17+" },
    ],
  },
  access: {
    eyebrow: "01 / UNIFIED ACCESS",
    title: "One access layer for every location.",
    description:
      "Locations and devices share one sidebar and add flow. Local folders, remote hosts, cloud buckets and mobile endpoints stop being four separate products.",
    tabs: [
      {
        id: "remote",
        label: "Remote hosts",
        protocol: "SSH / SFTP · SMB · WEBDAV",
        title: "One network host model for remote and LAN resources.",
        description:
          "Import ~/.ssh/config or add SSH / SFTP, SMB and WebDAV directly. Credentials live in the system keychain and remote folders open like local ones.",
        bullets: [
          "SSH supports multi-hop ProxyJump, known_hosts / SHA256 verification and first-use trust; passwords and encrypted key passphrases go to the system keychain.",
          "SMB2/3 and WebDAV are pure Go, with read, write, rename and delete; WebDAV supports HTTP / HTTPS with Basic or Bearer auth.",
          "SFTP, SMB and WebDAV share the host model, credential store, add dialog and capability downgrades; offline hosts can reconnect.",
        ],
        specs: [
          { label: "PROTOCOLS", value: "SSH · SFTP · SMB · WebDAV" },
          { label: "TRUST", value: "known_hosts / TOFU" },
          { label: "SECRETS", value: "System keychain" },
        ],
        visual: {
          title: "Network hosts / connected",
          rows: [
            { name: "~/Projects", kind: "LOCAL", state: "READY" },
            { name: "prod-eu-1", kind: "SSH", state: "DIRECT" },
            { name: "studio-nas", kind: "SMB", state: "READY" },
            { name: "docs.example", kind: "WEBDAV", state: "READY" },
          ],
          footer: "Unified host model · no plaintext credentials in the database",
        },
      },
      {
        id: "storage",
        label: "Object storage",
        protocol: "S3 · R2 · OSS · COS · KODO · TOS",
        title: "Native presets for major clouds, plus custom S3.",
        description:
          "AWS S3, Cloudflare R2, Alibaba Cloud OSS, Tencent Cloud COS, Qiniu Kodo, Volcengine TOS, MinIO / Ceph and custom S3 share one file browser for preview, upload and sharing.",
        bullets: [
          "Conditional writes: prefer If-Match / If-None-Match, then fall back to a HEAD pre-check on compatible endpoints, so other writers are not overwritten silently.",
          "Copy public URLs or mint temporary links without opening a provider console.",
          "Import S3-family, SFTP, SMB and WebDAV devices from rclone.conf with a preview; credentials go straight to the system keychain.",
        ],
        specs: [
          { label: "PRESETS", value: "6 providers + custom S3" },
          { label: "WRITES", value: "Conditional / If-Match" },
          { label: "IMPORT", value: "rclone.conf preview" },
        ],
        visual: {
          title: "Object storage / 6 connections",
          rows: [
            { name: "media-2026", kind: "AWS S3", state: "READY" },
            { name: "static-cdn", kind: "CLOUDFLARE R2", state: "READY" },
            { name: "assets-cn", kind: "ALIYUN OSS", state: "READY" },
            { name: "archive", kind: "VOLCENGINE TOS", state: "READ ONLY" },
          ],
          footer: "Conditional writes · public / temporary URLs · rclone import",
        },
      },
      {
        id: "connect",
        label: "Sonar Connect",
        protocol: "QR / LINK · MTLS · RELAY",
        title: "Scan a code or paste a link to join the same workspace.",
        description:
          "Pair with a persistent link or QR code. Same-LAN peers prefer mTLS direct connections; remote networks fall back to the official or self-hosted relay. Android 13+ and iOS 17+ join as read-only endpoints.",
        bullets: [
          "Same-LAN direct first, automatic relay across networks — no cable, FTP or port forwarding.",
          "Revoke shared scope at any time; credentials stay local and mobile clients remain read-only endpoints.",
          "Paired devices can restore sharing after reopening while offline, and clicking an offline desktop peer reconnects immediately.",
        ],
        specs: [
          { label: "DIRECT", value: "Same-LAN mTLS" },
          { label: "RELAY", value: "Official / self-hosted" },
          { label: "MOBILE", value: "Android / iOS read-only" },
        ],
        visual: {
          title: "Sonar Connect / 4 devices",
          rows: [
            { name: "MacBook Pro", kind: "LOCAL", state: "SHARING" },
            { name: "Studio PC", kind: "CONNECT", state: "LAN mTLS" },
            { name: "Pixel 9", kind: "ANDROID", state: "ENDPOINT" },
            { name: "iPad Pro", kind: "IOS", state: "ENDPOINT" },
          ],
          footer: "QR / link pairing · LAN direct first · automatic relay fallback",
        },
      },
    ],
    note: "Every connection reuses the same permission, credential, search and transfer pipeline; mobile read-only boundaries cannot be bypassed by desktop folder grants.",
    cta: "Explore the full access layer",
  },
  mount: {
    eyebrow: "02 / NATIVE OS MOUNT",
    title: "Cloud storage, as a native system disk.",
    description:
      "Mount exposes S3 and Sonar Connect / Daemon inside Finder, Explorer and terminals. The master switch is off by default, dependencies are checked per platform, writes stage locally and conflicts never overwrite silently.",
    platformLabel: "Platform requirements",
    platforms: [
      {
        name: "macOS 26+",
        req: "FSKit file system extension",
        note: "Signed and notarized inside Sonar.app; enable under System Settings → General → Login Items & Extensions → File System Extensions. macOS 13–15 has no Mount.",
      },
      {
        name: "Windows 10 / 11",
        req: "Official WinFsp",
        note: "Detected and guided from Settings with at most one UAC and never a silent install. Turning Mount off unmounts Sonar volumes only and leaves WinFsp installed.",
      },
      {
        name: "Linux",
        req: "fuse3 / fusermount3",
        note: "Regular users mount and unmount without root through a pure-Go go-fuse v2 adapter.",
      },
    ],
    featureLabel: "Writes and reliability",
    features: [
      {
        title: "Copy-on-write local staging",
        description:
          "Writes stage first and commit on fsync / flush / close / rename / unmount. Default quota is 1 GiB per mount; failed commits keep staging and recovery metadata.",
      },
      {
        title: "Explicit conflicts, never silent overwrite",
        description:
          "Connect validates modification time; S3 prefers ETag If-Match / If-None-Match and falls back to a HEAD pre-check on compatible endpoints.",
      },
      {
        title: "Crash leftovers can be recovered",
        description:
          "Leftover staging is detected after an abnormal exit for cleanup or recovery; directory, metadata and range reads use short caches, read-ahead and retries.",
      },
      {
        title: "Settings and CLI share one surface",
        description:
          "Default-off master switch, dependency checks and re-checks; CLI supports mount, unmount, list [--json] and doctor.",
      },
    ],
    cliLabel: "CLI SESSION / MOUNT",
    cliNote: "On Windows use sonar-cli.exe; the session below runs directly in a terminal.",
    cliCommands: [
      "sonar mount doctor",
      "sonar mount s3-media /Volumes/s3-media",
      "sonar mount list --json",
      "sonar unmount /Volumes/s3-media",
    ],
    cliOutput: [
      { line: "mount backend: ready", tone: "ok" },
      { line: "staging quota: 1 GiB / mount", tone: "muted" },
      { line: "conflict policy: explicit-fail", tone: "muted" },
      { line: "mounted: s3-media -> /Volumes/s3-media (read_write)", tone: "ok" },
    ],
    limits:
      "Limits: S3 and Sonar Connect / Daemon only; S3 has no atomic rename / move and returns ENOTSUP; read-only connections stay read-only; Android and iOS do not provide Mount.",
    cta: "Read the Mount guide",
  },
  mcp: {
    eyebrow: "03 / SECURE MCP GATEWAY",
    title: "Give AI access to every file. Keep permissions in Sonar.",
    description:
      "Claude Code, Codex CLI, Cursor and Claude Desktop reach local files, SSH, SMB, WebDAV, object storage, Sonar Connect and phone endpoints over standard MCP. Off by default, read-only by default, with every allow and deny written to local audit.",
    flow: {
      clientsLabel: "AI clients",
      clients: ["Claude Code", "Codex CLI", "Cursor", "Claude Desktop"],
      gatewayLabel: "SONAR MCP",
      gatewayTitle: "Local policy guard",
      gatewayNote: "Checks host, allowed roots, sensitive paths and symlink escapes before local IPC forwarding.",
      gatewayPoints: [
        "Off by default · read-only by default",
        "Per-host / per-folder grants",
        "Hardcoded sensitive-path denylist",
        "Every allow and deny audited",
      ],
      sourcesLabel: "Authorized sources",
      sources: ["Local", "SSH", "SMB", "WebDAV", "Object storage", "Connect", "Phone endpoints"],
      allowedLabel: "ALLOW",
      deniedLabel: "DENY",
    },
    security: [
      {
        title: "Least privilege by default",
        description:
          "The gateway starts off and stays read-only when enabled; devices and folders are granted individually and write access is explicit.",
      },
      {
        title: "Hardcoded sensitive-path guard",
        description:
          "~/.ssh, cloud credentials, keychains, browser credentials, .env, private keys, system directories and Sonar control-plane paths are blocked before the allowlist; only control-plane paths can never be exempted, while other categories can be explicitly exempted through denylist_exceptions.",
      },
      {
        title: "Local transport only",
        description:
          "Unix Socket (0600) or Windows Named Pipe. Optional loopback Streamable HTTP binds 127.0.0.1 and validates Host, Origin and Bearer token.",
      },
      {
        title: "Budgeted reads and untrusted content",
        description:
          "Text, Office, PDF, images, archive members and WeChat .dat are bounded; CloudOnly files are never downloaded silently and returned content is marked untrusted.",
      },
    ],
    commandLabel: "QUICK START",
    command: "sonar mcp --when-closed=launch",
    auditLabel: "POLICY / AUDIT STREAM",
    auditNote:
      "Simulated audit placeholder. Real rows are stored in local operation_logs and filterable in Settings → AI Gateway (MCP).",
    auditColumns: {
      result: "Result",
      tool: "Tool",
      target: "Target",
      detail: "Reason / latency",
    },
    auditEvents: [
      {
        result: "ALLOW",
        tool: "sonar_list_hosts",
        target: "7 authorized",
        detail: "local · s3-media · ssh-prod",
      },
      {
        result: "ALLOW",
        tool: "sonar_read_file",
        target: "local:~/Documents/plan.md",
        detail: "budget 8 KiB · 14 ms",
      },
      {
        result: "DENY",
        tool: "sonar_read_file",
        target: "local:~/.ssh/id_ed25519",
        detail: "sensitive_path_blocked",
      },
      {
        result: "ALLOW",
        tool: "sonar_space_stage",
        target: "s3-media:/drafts/spec.pdf",
        detail: "reference only · source untouched",
      },
    ],
    cta: "Open the /mcp guide",
    manualCta: "Read configuration docs",
  },
  preview: {
    eyebrow: "04 / NATIVE PREVIEW & EDIT",
    title: "100% native preview and editing. Zero built-in WebView.",
    description:
      "Every built-in preview and editor is painted directly by MyGo: PDF renders through embedded PDFium (WebAssembly), not a WebView, and Office, Markdown, code, images, audio/video and archives no longer mount the old built-in WebView plugins.",
    badges: ["ZERO BUILT-IN WEBVIEW", "PDFIUM WASM", "NATIVE GPU", "OFFICE NATIVE", "MEDIA NATIVE"],
    tabs: [
      {
        id: "markdown",
        label: "Markdown",
        code: "MD / 3-STATE",
        title: "Preview, WYSIWYG and source — three native states.",
        description:
          "Native preview, WYSIWYG and source editing. Preview renders GFM and collapsible frontmatter; WYSIWYG edits regular rich text, keeps fragments that cannot round-trip losslessly as editable source boxes, and falls back to source with a clear reason when a document cannot round-trip.",
        bullets: [
          "GFM tables, checklists, callouts, footnotes, code highlighting, outline and collapsible frontmatter.",
          "WYSIWYG supports regular GFM rich text; frontmatter, footnotes, callouts, raw HTML, math and Mermaid stay as editable source boxes.",
          "MDX, reference-style links or documents over 256 KB fall back to the native source editor as a whole, preserving encoding, line endings and external-change conflict prompts.",
          "Math shows TeX source and Mermaid shows a highlighted code block; no page scripts execute.",
        ],
        status: "Three-state switch · native block fallback · lossless round-trip check",
      },
      {
        id: "pdf",
        label: "PDF",
        code: "PDFIUM / WASM",
        title: "PDFium (WebAssembly) painted directly.",
        description:
          "Embedded PDFium renders inside the preview pane, not a WebView; large remote files stream over Range requests.",
        bullets: [
          "Unembedded CJK fonts, thumbnails, outline, full-text search, text selection and copy.",
          "Zoom, dark invert and password entry for encrypted PDFs.",
          "Background warm-up builds the wazero cache so warm opens take about 0.4 s without retaining a large compile heap in the main process.",
        ],
        status: "PDFium WASM · streamed Range loading · encrypted PDFs",
      },
      {
        id: "office",
        label: "Word / Excel",
        code: "DOCX / XLSX / CSV",
        title: "Word and spreadsheets, fully native.",
        description:
          "Word uses streaming XML parsing and native layout; Excel uses a virtual grid with lazy sheets; CSV / TSV virtualize rows.",
        bullets: [
          "Word: paragraph styles, lists, merged and nested tables, images, links, outline, search and zoom; outline starts collapsed.",
          "Excel: multiple sheets, sort and filter, frozen header, merged cells, TSV copy and virtual grid.",
          "CSV / TSV: virtual scrolling, sort, filter and column resizing.",
        ],
        status: "Native document rendering · virtual grid · lazy loading",
      },
      {
        id: "image",
        label: "Images",
        code: "PREVIEW / IMAGE EDITOR",
        title: "Preview and a standalone native image editor.",
        description:
          "Preview supports zoom, pan, rotate, 1:1 and two-stage clarity. The standalone editor provides rotate, flip, crop, resize, format conversion, compression, undo/redo and save as.",
        bullets: [
          "Standalone native window with no WebView.",
          "EXIF / ICC metadata preserved.",
          "Interactive previews and final saves share one native image-edit engine.",
        ],
        status: "Native canvas · EXIF / ICC preserved · save as",
      },
      {
        id: "media",
        label: "Audio & video",
        code: "AUDIO / VIDEO",
        title: "Native players for local and remote media.",
        description:
          "Built-in audio and video players are native and stream both local and remote sources; remote video falls back to a temporary download if needed.",
        bullets: [
          "Seek, playback speed, volume / mute, fullscreen and shortcuts.",
          "Native audio decoding and remote block-cache streaming.",
          "Video uses a 512 KiB Range stream path and system-native playback surfaces.",
        ],
        status: "Native players · Range streams · fullscreen shortcuts",
      },
      {
        id: "code",
        label: "Code / JSON",
        code: "NATIVE CODE EDITOR",
        title: "Dozens of languages and configs, local or remote.",
        description:
          "A native MyGo editor covers dozens of languages and configs across local disks, SSH, SMB, WebDAV and object storage.",
        bullets: [
          "Removed the old 4 MiB file-size limit.",
          "Preserves BOM / CRLF and detects external modifications before saving.",
          "Native JSON format / minify, syntax highlighting, line numbers, bracket matching and search.",
        ],
        status: "No 4 MiB limit · direct remote save · conflict guard",
      },
      {
        id: "archive",
        label: "Archives",
        code: "ZIP / TAR / 7Z / RAR",
        title: "Multi-column browsing, extract only what you need.",
        description:
          "Open archives without extracting first. Columns expand the tree and selected files preview immediately.",
        bullets: [
          "Multi-column browsing for .zip / .tar.gz / .7z / .rar.",
          "The same experience for local and remote archives, extracting only requested files.",
          "Read-only WeChat .dat resources with image / audio / video previews.",
        ],
        status: "Column browsing · extract on demand · WeChat .dat",
      },
    ],
    note: "Windows WebView2 Runtime and Linux WebKitGTK 4.1 are used only for optional third-party HTML preview plugins; built-in previews and editors do not depend on them.",
    cta: "Open the feature manual",
  },
  workbench: {
    eyebrow: "05 / WORKBENCH & TRUST LOOP",
    title: "A cross-machine workbench with a trustworthy loop.",
    description:
      "Locate, execute, compare, undo and audit in one workbench across local, remote and cloud sources — instead of splitting names, transfers, rollback and permissions across separate tools.",
    openLabel: "Open module",
    cells: [
      {
        code: "A",
        label: "LOCATE & EXECUTE",
        title: "From Quick Jump to the $ command panel.",
        description:
          "Jump straight to a target with prefixes, then run a command in the current local or SSH directory with output streamed to a read-only tab.",
        bullets: [
          "Quick Jump: / folders · # Finder tags · ? file contents · @host / @all federated search · $ commands.",
          "Optional semantic search connects to Ollama or an OpenAI-compatible service: off by default, incremental, no bundled model, automatic keyword fallback.",
          "$ commands pass the allowlist / confirmation policy gate and audit log and can be saved as reusable tool actions; Provider Exec v1 covers local and SSH only.",
        ],
        href: "/features/#workflow",
      },
      {
        code: "B",
        label: "ARRANGE & COMPARE",
        title: "Tabs, free splits, Workspaces and Staging Area.",
        description:
          "Compare four directories in one window, collect files across hosts and switch into Dev Mode for Git repositories.",
        bullets: [
          "Up to four independent directory panes with vertical / horizontal / drag-edge splits and split previews.",
          "Workspaces gather files and folders from any host into a virtual directory with a dual-list member picker and automatic offline reconnects.",
          "Staging Area is a bottom grid with multi-select, select-all, marquee and return; Dev Mode adds branches, worktrees, Changes and GitHub PRs.",
        ],
        href: "/features/#workflow",
      },
      {
        code: "C",
        label: "TRANSFER & RECOVER",
        title: "Transfers, operation timeline and cross-session rollback.",
        description:
          "Every move, delete, overwrite and transfer is traceable; retries and undo enter the same audit loop.",
        bullets: [
          "Persistent operation log records moves / deletes / overwrites / transfers with a table + drawer timeline, search, pagination and cross-session undo.",
          "Transfers support bandwidth limits, post-transfer checksums and persistent queue history.",
          "Compare / Apply supports recursive comparison, filters, two-phase execution, idempotency and rollback, distinguishing strong content hashes from weak size+mtime confidence.",
        ],
        href: "/features/#trust",
      },
      {
        code: "D",
        label: "SYSTEM & AUDIT",
        title: "Shared policy, OS integration and privacy boundaries.",
        description:
          "MCP, command execution and rollback share one policy guard and operation_logs store instead of duplicating permissions.",
        bullets: [
          "Shared policy guard and operation / audit storage serve MCP, Provider Exec, transfer, file operations and Sync.",
          "Finder tags, shared clipboard, Open With, in-app Trash and checksum-verified cross-volume moves.",
          "CloudOnly iCloud files are never downloaded silently by preview, Sync or MCP; passwords and keys live in the system keychain.",
        ],
        href: "/features/#trust",
      },
    ],
    cta: "Open the full feature manual",
  },
  native: {
    eyebrow: "06 / NATIVE GPU / MEASURED",
    title: "Go + MyGo native GPU, measured across platforms.",
    description:
      "The desktop UI is drawn directly on the GPU with Go and MyGo — no Electron, no Chromium. macOS, Windows and Linux share one interaction model and shortcut set and build as a single CGO_ENABLED=0 binary.",
    baselineLabel: "APPLE M1 PRO BASELINE",
    baseline: [
      { value: "~180 ms", label: "Cold start to first frame" },
      { value: "~137 MiB", label: "Idle RSS" },
      { value: "47.9 MiB", label: "Release binary" },
    ],
    tableLabel: "CROSS-PLATFORM HOTPATH BASELINE",
    tableNote:
      "Measured on one Apple M1 Pro host across native macOS and VMPal virtual machines; remote providers use local loopback test servers over real protocol paths.",
    columns: ["macOS arm64", "Ubuntu 26.04 arm64", "Windows 11 arm64"],
    rows: [
      {
        metric: "10k-dir first frame",
        macos: "157–178 ms",
        linux: "144 ms",
        windows: "140–238 ms",
      },
      {
        metric: "10k-dir load",
        macos: "~20–22 ms",
        linux: "17.9 ms",
        windows: "17.1–46.4 ms",
      },
      {
        metric: "PDF warm-cache open",
        macos: "0.36–0.50 s",
        linux: "93 ms",
        windows: "353 ms",
      },
      {
        metric: "Excel 10k first view",
        macos: "47–50 ms",
        linux: "48.9 ms",
        windows: "54.9 ms",
      },
      {
        metric: "200k-path fuzzy search",
        macos: "9.6–9.7 ms",
        linux: "9.63 ms",
        windows: "9.63 ms",
      },
      {
        metric: "Local hash 32 MB",
        macos: "16.5 ms",
        linux: "16.3 ms",
        windows: "22.2 ms",
      },
    ],
    environment:
      "Apple M1 Pro / 32 GB · macOS 27.3.1 · Ubuntu 26.04 (Wayland / llvmpipe) · Windows 11 26H2 · Go 1.27.4 · 2026-12-26",
    pipeline: ["GO CORE", "MYGO GPU PAINTER", "OS SURFACE", "NO ELECTRON"],
    webviewNote:
      "Windows WebView2 and Linux WebKitGTK are only for optional third-party HTML preview plugins; built-in previews, editors and the main window are native.",
    gateNote:
      "Cold start, idle RSS, release size and hot paths are guarded by perf-gate and Go benchmarks; real numbers vary by machine and library.",
    cta: "Read the performance gate",
  },
};

export const homeCopyByLang: Record<Lang, HomeCopy> = { zh, en };
