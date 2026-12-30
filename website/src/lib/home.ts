import type { Lang } from "./assets";

export interface InstallTabCopy {
  id: "macos" | "linux" | "windows";
  label: string;
  command: string;
  note: string;
  isShell: boolean;
}

export interface HeroCopy {
  badge: string;
  titleLead: string;
  titleAccent: string;
  subtitle: string;
  downloadCta: string;
  featuresCta: string;
  mcpLink: string;
  installTabs: InstallTabCopy[];
  windowsDownloadLink: string;
  telemetry: Array<{ value: string; label: string }>;
  telemetryNote: string;
  protocols: string[];
  stageTabs: Array<{ id: "workspace" | "mount" | "mcp" | "quickjump"; label: string }>;
  stageUi: {
    locations: string;
    files: string;
    preview: string;
    mountTitle: string;
    mountHint: string;
    mcpTitle: string;
    quickJumpPlaceholder: string;
    quickJumpHint: string;
  };
}

export interface AccessTabCopy {
  id: "remote" | "storage" | "connect";
  label: string;
  headline: string;
  summary: string;
  points: Array<{ title: string; description: string }>;
  canvasTitle: string;
  canvasMeta: string;
  rows: Array<{
    name: string;
    kind: string;
    state: string;
    detail: string;
    readonly?: boolean;
  }>;
}

export interface AccessCopy {
  eyebrow: string;
  title: string;
  description: string;
  tabs: AccessTabCopy[];
  cta: string;
}

export interface MountCliItem {
  id: "doctor" | "mount" | "list" | "unmount";
  label: string;
  command: string;
  output: Array<{ line: string; tone: "ok" | "muted" | "accent" }>;
}

export interface MountCopy {
  eyebrow: string;
  title: string;
  description: string;
  platforms: Array<{ name: string; req: string; note: string }>;
  highlights: Array<{ title: string; description: string }>;
  cliTitle: string;
  cliMeta: string;
  cliItems: MountCliItem[];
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
    guardLabel: string;
    guardTitle: string;
    guardSummary: string;
    sourcesLabel: string;
    sources: string[];
  };
  guarantees: Array<{ title: string; description: string }>;
  commandLabel: string;
  command: string;
  auditTitle: string;
  auditMeta: string;
  auditFilters: Array<{ id: "all" | "ALLOW" | "DENY"; label: string }>;
  auditEvents: Array<{
    result: "ALLOW" | "DENY";
    tool: string;
    target: string;
    detail: string;
  }>;
  cta: string;
  docsCta: string;
}

export interface PreviewTabCopy {
  id: "markdown" | "pdf" | "office" | "image" | "media" | "code" | "archive";
  label: string;
  engine: string;
  fileName: string;
  headline: string;
  summary: string;
  facts: string[];
}

export interface PreviewCopy {
  eyebrow: string;
  title: string;
  description: string;
  markdownModes: Array<{ id: "preview" | "wysiwyg" | "source"; label: string }>;
  tabs: PreviewTabCopy[];
  webviewNote: string;
  cta: string;
}

export interface WorkbenchCopy {
  eyebrow: string;
  title: string;
  description: string;
  cards: Array<{
    tag: string;
    title: string;
    description: string;
    href: string;
  }>;
  perfEyebrow: string;
  perfTitle: string;
  perfSubtitle: string;
  perfColumns: [string, string, string];
  perfRows: Array<{ metric: string; macos: string; linux: string; windows: string }>;
  perfEnvironment: string;
  perfCta: string;
  manualCta: string;
}

export interface HomeCopy {
  hero: HeroCopy;
  access: AccessCopy;
  mount: MountCopy;
  mcp: McpHomeCopy;
  preview: PreviewCopy;
  workbench: WorkbenchCopy;
}

const zh: HomeCopy = {
  hero: {
    badge: "Sonar 1.0 · Apache-2.0",
    titleLead: "所有设备、云端与 AI，",
    titleAccent: "一个原生文件窗口。",
    subtitle:
      "Go + MyGo 原生 GPU 构建，零 Electron。统一连接本机、远程主机与对象存储，原生挂载为系统磁盘，并向 AI 安全开放文件。",
    downloadCta: "下载 Sonar 1.0",
    featuresCta: "探索全部功能",
    mcpLink: "AI 网关（MCP）",
    installTabs: [
      {
        id: "macos",
        label: "macOS",
        command:
          "curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash",
        note: "Apple Silicon / Intel · Developer ID 签名并公证",
        isShell: true,
      },
      {
        id: "linux",
        label: "Linux",
        command: "tar -xzf Sonar-<version>-linux-<arch>.tar.gz && ./install.sh --with-daemon",
        note: "GTK 3 · Mount 需 fuse3 · 可选启用 systemd --user",
        isShell: true,
      },
      {
        id: "windows",
        label: "Windows",
        command: "Sonar-<version>-windows-<arch>-setup.exe",
        note: "每用户安装向导或便携 .zip，均含 sonar-cli.exe · SignPath 签名",
        isShell: false,
      },
    ],
    windowsDownloadLink: "前往下载安装包",
    telemetry: [
      { value: "~180 ms", label: "冷启动首帧" },
      { value: "~137 MiB", label: "空闲内存 RSS" },
      { value: "9.6 ms", label: "20 万路径搜索 p50" },
      { value: "47.9 MiB", label: "单文件发布体积" },
      { value: "0", label: "内置 WebView" },
    ],
    telemetryNote: "Apple M1 Pro / macOS 27.3.1 / Go 1.27.4 实测 · perf-gate 持续守门",
    protocols: [
      "SSH / SFTP",
      "SMB 2 / 3",
      "WebDAV",
      "AWS S3 / R2 / OSS / COS / Kodo / TOS",
      "rclone.conf",
      "Sonar Connect",
      "MCP Gateway",
      "macOS FSKit",
      "Windows WinFsp",
      "Linux FUSE3",
      "Android 13+ · iOS 17+",
    ],
    stageTabs: [
      { id: "workspace", label: "统一工作台" },
      { id: "mount", label: "原生挂载" },
      { id: "mcp", label: "MCP 网关" },
      { id: "quickjump", label: "Quick Jump" },
    ],
    stageUi: {
      locations: "位置与设备",
      files: "prod-eu-1 / release",
      preview: "原生预览",
      mountTitle: "系统磁盘挂载",
      mountHint: "S3 与 Sonar Connect 像本地卷一样被 Finder、终端与任意 App 读写",
      mcpTitle: "MCP 本地策略守卫 · operation_logs",
      quickJumpPlaceholder: "输入 / 目录、# 标签、? 正文或语义、@all 跨设备、$ 命令...",
      quickJumpHint: "点击前缀切换检索模式",
    },
  },
  access: {
    eyebrow: "01 / 统一接入",
    title: "本机、主机、云桶与手机，一个入口。",
    description:
      "位置与设备共用同一套侧边栏、凭据钥匙串与搜索管线，远程目录像本地文件夹一样打开。",
    tabs: [
      {
        id: "remote",
        label: "远程主机",
        headline: "SSH / SFTP、SMB2/3 与 WebDAV 统一接入。",
        summary: "导入 ~/.ssh/config，纯 Go 零 CGO 实现，凭据进入系统钥匙串。",
        points: [
          {
            title: "专业级 SSH",
            description: "多跳 ProxyJump、known_hosts SHA256 指纹校验与变化告警，私钥口令入钥匙串。",
          },
          {
            title: "纯 Go SMB & WebDAV",
            description: "SMB2/3 读写、重命名与删除；WebDAV 支持 HTTP/HTTPS 与 Basic / Bearer。",
          },
          {
            title: "统一主机模型",
            description: "共用添加表单、能力降级声明、收藏徽标与离线自动重连。",
          },
        ],
        canvasTitle: "位置与设备 · 网络主机",
        canvasMeta: "SSH · SMB · WEBDAV",
        rows: [
          {
            name: "~/Projects",
            kind: "LOCAL",
            state: "READY",
            detail: "本机索引与 FSEvents 监听 · 10k 目录约 20 ms 加载",
          },
          {
            name: "prod-eu-1",
            kind: "SSH / SFTP",
            state: "DIRECT",
            detail: "导入自 ~/.ssh/config · ProxyJump 2 跳 · known_hosts SHA256 已校验",
          },
          {
            name: "studio-nas",
            kind: "SMB 3",
            state: "READY",
            detail: "纯 Go SMB2/3 客户端 · 凭据托管于系统钥匙串",
          },
          {
            name: "docs.example",
            kind: "WEBDAV",
            state: "READY",
            detail: "HTTPS Bearer 认证 · 支持原生原地预览与编辑",
          },
        ],
      },
      {
        id: "storage",
        label: "对象存储",
        headline: "6 家主流云桶原生预设，自定义 S3 一键接入。",
        summary: "直接预览、上传、条件写保护与复制外链，不必反复切进云控制台。",
        points: [
          {
            title: "全主流覆盖",
            description: "AWS S3、Cloudflare R2、阿里云 OSS、腾讯云 COS、七牛 Kodo、火山 TOS 及 MinIO / Ceph。",
          },
          {
            title: "条件写与外链",
            description: "优先 If-Match / If-None-Match 防止覆盖他人改动；一键生成公开或临时链接。",
          },
          {
            title: "rclone.conf 导入",
            description: "预览映射并批量导入 S3 系、SFTP、SMB 与 WebDAV 设备，密钥直入钥匙串。",
          },
        ],
        canvasTitle: "位置与设备 · 对象存储",
        canvasMeta: "S3 FAMILY · RCLONE",
        rows: [
          {
            name: "media-2026",
            kind: "AWS S3",
            state: "READY",
            detail: "条件写入已开启（ETag If-Match）· 支持 Mount 挂载为原生磁盘",
          },
          {
            name: "static-cdn",
            kind: "CLOUDFLARE R2",
            state: "READY",
            detail: "一键复制公开外链与签名临时链接 · 零额外代理",
          },
          {
            name: "assets-cn",
            kind: "ALIYUN OSS",
            state: "READY",
            detail: "导入自 rclone.conf · 凭据已迁入系统钥匙串",
          },
          {
            name: "archive-cold",
            kind: "VOLCENGINE TOS",
            state: "READ ONLY",
            detail: "只读保护策略 · 支持 Range 流式预览远程大 PDF 与视频",
            readonly: true,
          },
        ],
      },
      {
        id: "connect",
        label: "Sonar Connect",
        headline: "扫码或链接配对，局域网直连、跨网自动中转。",
        summary: "无需数据线与端口映射，Android 13+ 与 iOS 17+ 随时作为只读共享端加入。",
        points: [
          {
            title: "同网 mTLS 直连",
            description: "局域网自动优先加密直连，跨网络平滑回落官方或自建中转服务。",
          },
          {
            title: "移动端只读边界",
            description: "Android APK 与 iOS TestFlight 共享端默认只读，共享目录可随时收回。",
          },
          {
            title: "断线自愈恢复",
            description: "移动端重启后自动恢复共享，桌面端点击离线设备立即重连。",
          },
        ],
        canvasTitle: "位置与设备 · Sonar Connect",
        canvasMeta: "mTLS · RELAY",
        rows: [
          {
            name: "Studio Mac",
            kind: "MACOS",
            state: "LAN mTLS",
            detail: "同局域网 mTLS 直连 · 支持远程浏览与 Mount 挂载",
          },
          {
            name: "Build Box",
            kind: "LINUX DAEMON",
            state: "RELAY",
            detail: "跨网中转连接 · 轻量路径索引支持 @all 联邦搜索",
          },
          {
            name: "Pixel 9",
            kind: "ANDROID 13+",
            state: "READ ONLY",
            detail: "Android 共享端 · 进程回收重开后自动恢复连接",
            readonly: true,
          },
          {
            name: "iPad Pro",
            kind: "IOS 17+",
            state: "READ ONLY",
            detail: "iOS TestFlight 只读共享端 · 凭据与授权仅留本机",
            readonly: true,
          },
        ],
      },
    ],
    cta: "查看接入层完整手册",
  },
  mount: {
    eyebrow: "02 / 系统原生挂载",
    title: "把云存储与远端，挂成系统原生磁盘。",
    description:
      "在 Finder、资源管理器、终端与任意 App 中直接读写 S3 与 Sonar Connect。默认关闭，冲突绝不静默覆盖。",
    platforms: [
      {
        name: "macOS 26+",
        req: "FSKit 扩展",
        note: "随 Sonar.app 签名公证分发；macOS 13–15 不提供。",
      },
      {
        name: "Windows 10 / 11",
        req: "官方 WinFsp",
        note: "开启时引导安装（最多一次 UAC，不静默）；关闭只卸载挂载。",
      },
      {
        name: "Linux",
        req: "fuse3",
        note: "纯 Go go-fuse v2，普通用户挂载卸载，无需 root。",
      },
    ],
    highlights: [
      {
        title: "Copy-on-write 本地暂存",
        description: "在 fsync / flush / 关闭 / 卸载前提交，默认每挂载 1 GiB 配额，崩溃残留可恢复。",
      },
      {
        title: "显式冲突保护",
        description: "Connect 校验修改时间，S3 使用 ETag 条件写或 HEAD 预检，冲突报错绝不覆盖。",
      },
      {
        title: "缓存加速与 CLI 完备",
        description: "元数据与范围读缓存支持顺序预读；设置页与 `sonar mount` CLI 能力一致。",
      },
    ],
    cliTitle: "Terminal · sonar mount",
    cliMeta: "CLICK COMMAND",
    cliItems: [
      {
        id: "doctor",
        label: "doctor",
        command: "sonar mount doctor",
        output: [
          { line: "backend : darwin / FSKit (macOS 26+)", tone: "ok" },
          { line: "helper  : sonar-mount ready", tone: "ok" },
          { line: "quota   : 1 GiB staging / mount", tone: "muted" },
          { line: "conflict: explicit-fail (ETag / mtime)", tone: "muted" },
        ],
      },
      {
        id: "mount",
        label: "mount",
        command: "sonar mount s3-media /Volumes/s3-media",
        output: [
          { line: "connecting provider s3-media (AWS S3)...", tone: "muted" },
          { line: "mounted s3-media -> /Volumes/s3-media (read_write)", tone: "ok" },
          { line: "staging dir ready · copy-on-write enabled", tone: "accent" },
        ],
      },
      {
        id: "list",
        label: "list",
        command: "sonar mount list --json",
        output: [
          { line: '[{"device":"s3-media","mountpoint":"/Volumes/s3-media",', tone: "accent" },
          { line: '  "mode":"read_write","staged_bytes":0,"status":"active"}]', tone: "accent" },
        ],
      },
      {
        id: "unmount",
        label: "unmount",
        command: "sonar unmount /Volumes/s3-media",
        output: [
          { line: "flushing pending staged commits...", tone: "muted" },
          { line: "unmounted /Volumes/s3-media cleanly (0 leftovers)", tone: "ok" },
        ],
      },
    ],
    limits:
      "仅支持 S3 与 Sonar Connect / Daemon；S3 重命名/移动返回 ENOTSUP；只读连接保持只读；Android / iOS 不提供。",
    cta: "阅读 Mount 使用文档",
  },
  mcp: {
    eyebrow: "03 / AI 安全文件网关（MCP）",
    title: "让 AI 访问所有文件，边界仍在你手里。",
    description:
      "Claude Code、Codex CLI、Cursor 与 Claude Desktop 通过标准 MCP 像读本地文件一样访问你授权的设备与云桶。",
    flow: {
      clientsLabel: "AI 客户端",
      clients: ["Claude Code", "Codex CLI", "Cursor", "Claude Desktop"],
      guardLabel: "SONAR MCP GATEWAY",
      guardTitle: "默认关闭 · 默认只读 · 本机 IPC",
      guardSummary: "先验路径规范化与 8 类硬编码敏感路径，再校验授权根目录，全程写入本地审计。",
      sourcesLabel: "已授权存储",
      sources: ["本机", "SSH", "SMB", "WebDAV", "对象存储", "Connect", "手机共享端"],
    },
    guarantees: [
      {
        title: "8 类硬编码敏感路径拦截",
        description: "~/.ssh、云凭据、钥匙串、.env 与私钥先于白名单拦截；仅 Sonar 控制面永不可豁免，其余可配 denylist_exceptions。",
      },
      {
        title: "仅本机通信",
        description: "0600 Unix Socket / Windows Named Pipe；可选回环 HTTP 仅绑 127.0.0.1 并校验 Host、Origin 与 Bearer。",
      },
      {
        title: "6 工具 / 4 资源 · 预算读取",
        description: "多格式读取受字节、行数与页数约束，结果标记 untrusted_content，CloudOnly 不静默下载。",
      },
      {
        title: "支持无桌面 Headless",
        description: "--when-closed 支持 launch、headless 与 error 三种模式，按需开启隔离只读访问。",
      },
    ],
    commandLabel: "MCP QUICK START",
    command: "sonar mcp --when-closed=launch",
    auditTitle: "本地审计流 · operation_logs",
    auditMeta: "source=mcp",
    auditFilters: [
      { id: "all", label: "全部" },
      { id: "ALLOW", label: "允许" },
      { id: "DENY", label: "拦截" },
    ],
    auditEvents: [
      {
        result: "ALLOW",
        tool: "sonar_list_hosts",
        target: "7 authorized hosts",
        detail: "local · s3-media · ssh-prod",
      },
      {
        result: "ALLOW",
        tool: "sonar_read_file",
        target: "local:~/Documents/spec.md",
        detail: "budget 8 KiB · 14 ms",
      },
      {
        result: "DENY",
        tool: "sonar_read_file",
        target: "local:~/.ssh/id_ed25519",
        detail: "sensitive_path_blocked",
      },
      {
        result: "DENY",
        tool: "sonar_read_file",
        target: "ssh-prod:/srv/app/.env",
        detail: "sensitive_path_blocked",
      },
      {
        result: "ALLOW",
        tool: "sonar_space_stage",
        target: "s3-media:/drafts/v1.pdf",
        detail: "reference only · source untouched",
      },
    ],
    cta: "打开 /mcp 接入指南",
    docsCta: "配置与安全文档",
  },
  preview: {
    eyebrow: "04 / 100% 原生预览与编辑",
    title: "全格式原生渲染。零内置 WebView。",
    description:
      "内置预览与编辑全部由 MyGo 原生绘制，PDF 由内嵌 PDFium（WebAssembly）直接渲染，不启动任何内置浏览器内核。",
    markdownModes: [
      { id: "preview", label: "预览" },
      { id: "wysiwyg", label: "所见即所得" },
      { id: "source", label: "源码" },
    ],
    tabs: [
      {
        id: "markdown",
        label: "Markdown",
        engine: "MYGO NATIVE · 3-STATE",
        fileName: "README.md",
        headline: "预览、所见即所得与源码三态。",
        summary: "常规 GFM 原生所见即所得，复杂片段保留可编辑源码框，不执行页面脚本。",
        facts: [
          "预览支持 GFM 表格、任务清单、Callout、脚注与可折叠 frontmatter",
          "公式显示 TeX 源码，Mermaid 显示高亮代码块，无损往返校验",
          "MDX、引用式链接或超 256 KB 文档整篇回退原生源码编辑器",
        ],
      },
      {
        id: "pdf",
        label: "PDF",
        engine: "PDFIUM WASM",
        fileName: "release-plan.pdf",
        headline: "内嵌 PDFium（WebAssembly）直接绘制。",
        summary: "远程大文件走 Range 流式加载，无需等整份文件下载完成。",
        facts: [
          "支持未嵌入中文字体、缩略图、大纲、全文搜索与文本复制",
          "支持缩放、暗色反色与加密 PDF 密码输入",
          "后台预热缓存，热缓存打开约 0.4 秒",
        ],
      },
      {
        id: "office",
        label: "Word / Excel",
        engine: "NATIVE LAYOUT & GRID",
        fileName: "metrics.xlsx",
        headline: "Word 流式排版，Excel 虚拟网格。",
        summary: "按 sheet 懒加载，万行表格瞬间可见，CSV / TSV 同步原生虚拟滚动。",
        facts: [
          "Word 原生段落、嵌套表格、图片、大纲（默认收起）与查找缩放",
          "Excel 多工作表、排序筛选、冻结首行、合并单元格与 TSV 复制",
          "CSV / TSV 虚拟滚动、排序筛选与列宽调整",
        ],
      },
      {
        id: "image",
        label: "图片编辑",
        engine: "NATIVE IMAGE EDITOR",
        fileName: "hero.png",
        headline: "原生预览与独立图片编辑器。",
        summary: "常用改图直接在本地完成，全程保留 EXIF / ICC 元数据。",
        facts: [
          "预览支持缩放、拖拽、旋转、1:1 与两级清晰度加载",
          "独立编辑器支持旋转、翻转、裁剪、调整大小、格式转换与压缩",
          "支持撤销重做与另存为，零 WebView 开销",
        ],
      },
      {
        id: "media",
        label: "音视频",
        engine: "NATIVE MEDIA PLAYER",
        fileName: "field-recording.wav",
        headline: "本地与远程流原生播放。",
        summary: "支持远程 Range 分块流读取，远程视频失败时自动提供临时下载回退。",
        facts: [
          "支持进度拖动、倍速播放、音量静音、全屏与快捷键",
          "音频原生解码与远程分块缓存流",
          "视频 512 KiB Range 流路径交由系统原生呈现",
        ],
      },
      {
        id: "code",
        label: "代码 / JSON",
        engine: "NATIVE CODE EDITOR",
        fileName: "config.toml",
        headline: "本地与远程原地编辑，移除 4 MiB 限制。",
        summary: "覆盖几十种语言与配置，覆盖本地、SSH、SMB、WebDAV 与对象存储。",
        facts: [
          "语法高亮、行号、括号匹配、搜索与 JSON 原生格式化 / 压缩",
          "保留 BOM / CRLF，保存前检测外部修改并提示冲突",
          "不再受旧版 4 MiB 编辑上限约束",
        ],
      },
      {
        id: "archive",
        label: "压缩包",
        engine: "MULTI-COLUMN ARCHIVE",
        fileName: "release-1.0.tar.gz",
        headline: "免解压多栏浏览，按需提取。",
        summary: "像普通文件夹一样展开 .zip / .tar.gz / .7z / .rar，选中即可预览。",
        facts: [
          "本地与远程压缩包统一多栏浏览体验",
          "支持只读浏览微信 .dat 图片 / 音频 / 视频资源",
          "兼容第三方预览插件与 config.toml CLI 适配器",
        ],
      },
    ],
    webviewNote:
      "Windows WebView2 Runtime 与 Linux WebKitGTK 4.1 仅用于可选第三方 HTML 预览插件；内置预览与编辑不依赖它们。",
    cta: "查看全部格式与能力边界",
  },
  workbench: {
    eyebrow: "05 / 工作台与原生性能",
    title: "为高频跨机器工作流而造，每一步都可托付。",
    description:
      "不止看得见、改得了，更能快速定位、执行命令、撤销回滚，并由 Go + MyGo 原生性能兜底。",
    cards: [
      {
        tag: "⌘K / SEARCH",
        title: "Quick Jump 与可选语义搜索",
        description:
          "/ 目录、# 标签、? 正文、@all 跨设备联邦搜索与 $ 命令；可选接入 Ollama / OpenAI 兼容 Embedding，失败自动回退关键词。",
        href: "/features/#workflow",
      },
      {
        tag: "$ EXEC",
        title: "$ 命令面板",
        description:
          "在当前本机或 SSH 目录执行命令，流式输出到只读标签页并存为可复用工具动作，经过策略门确认与审计。",
        href: "/features/#workflow",
      },
      {
        tag: "LAYOUT",
        title: "四窗格分屏 · 工作区 · 暂存区",
        description:
          "单窗口最多 4 个独立目录窗格与预览分屏；Workspaces 汇聚跨主机虚拟目录，底部暂存区跨设备收集文件。",
        href: "/features/#workflow",
      },
      {
        tag: "GIT",
        title: "Dev Mode",
        description:
          "打开 Git 仓库自动切换树形视图与右侧 Dev 侧栏，一处管理分支、worktree、Changes diff 与 GitHub PR。",
        href: "/features/#workflow",
      },
      {
        tag: "ROLLBACK",
        title: "跨会话回滚与 Compare / Apply",
        description:
          "持久化操作时间线支持跨会话撤销；传输限速校验与 Compare / Apply 引擎明确区分强内容哈希与弱 size+mtime。",
        href: "/features/#trust",
      },
      {
        tag: "TRUST",
        title: "共享策略审计与系统集成",
        description:
          "MCP、命令执行、Sync 与回滚共用 operation_logs；Finder 标签、剪贴板互通、系统钥匙串与 iCloud CloudOnly 保护。",
        href: "/features/#trust",
      },
    ],
    perfEyebrow: "NATIVE GPU · 跨平台实测",
    perfTitle: "三端一致，性能有门禁。",
    perfSubtitle:
      "同一台 Apple M1 Pro 宿主机真机与虚拟机实测；每次改动由 perf-gate CI 守门。",
    perfColumns: ["macOS arm64", "Ubuntu 26.04 arm64", "Windows 11 arm64"],
    perfRows: [
      { metric: "10k 目录启动首帧", macos: "157–178 ms", linux: "144 ms", windows: "140–238 ms" },
      { metric: "10k 目录加载", macos: "~20–22 ms", linux: "17.9 ms", windows: "17.1–46.4 ms" },
      { metric: "PDF 热缓存打开", macos: "0.36–0.50 s", linux: "93 ms", windows: "353 ms" },
      { metric: "Excel 10k 行首次视图", macos: "47–50 ms", linux: "48.9 ms", windows: "54.9 ms" },
      { metric: "20 万路径模糊搜索", macos: "9.6–9.7 ms", linux: "9.63 ms", windows: "9.63 ms" },
    ],
    perfEnvironment: "Apple M1 Pro / 32 GB · Go 1.27.4 · 2026-12-26 · CGO_ENABLED=0 单文件 47.9 MiB",
    perfCta: "查看性能门禁报告",
    manualCta: "查阅完整功能手册（40+ 项）",
  },
};

const en: HomeCopy = {
  hero: {
    badge: "Sonar 1.0 · Apache-2.0",
    titleLead: "Every device, cloud and AI.",
    titleAccent: "One native file window.",
    subtitle:
      "Built natively on GPU with Go + MyGo — zero Electron. Connect local drives, remote hosts and cloud buckets, mount them as OS disks, and expose files safely to AI agents.",
    downloadCta: "Download Sonar 1.0",
    featuresCta: "Explore all features",
    mcpLink: "AI Gateway (MCP)",
    installTabs: [
      {
        id: "macos",
        label: "macOS",
        command:
          "curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash",
        note: "Apple Silicon / Intel · Developer ID signed & notarized",
        isShell: true,
      },
      {
        id: "linux",
        label: "Linux",
        command: "tar -xzf Sonar-<version>-linux-<arch>.tar.gz && ./install.sh --with-daemon",
        note: "GTK 3 · fuse3 for Mount · optional systemd --user daemon",
        isShell: true,
      },
      {
        id: "windows",
        label: "Windows",
        command: "Sonar-<version>-windows-<arch>-setup.exe",
        note: "Per-user installer or portable .zip, both with sonar-cli.exe · SignPath signed",
        isShell: false,
      },
    ],
    windowsDownloadLink: "Go to installer downloads",
    telemetry: [
      { value: "~180 ms", label: "Cold start" },
      { value: "~137 MiB", label: "Idle RSS" },
      { value: "9.6 ms", label: "200k-path search p50" },
      { value: "47.9 MiB", label: "Single binary" },
      { value: "0", label: "Built-in WebViews" },
    ],
    telemetryNote: "Measured on Apple M1 Pro / macOS 27.3.1 / Go 1.27.4 · guarded by perf-gate CI",
    protocols: [
      "SSH / SFTP",
      "SMB 2 / 3",
      "WebDAV",
      "AWS S3 / R2 / OSS / COS / Kodo / TOS",
      "rclone.conf",
      "Sonar Connect",
      "MCP Gateway",
      "macOS FSKit",
      "Windows WinFsp",
      "Linux FUSE3",
      "Android 13+ · iOS 17+",
    ],
    stageTabs: [
      { id: "workspace", label: "Workspace" },
      { id: "mount", label: "Native Mount" },
      { id: "mcp", label: "MCP Gateway" },
      { id: "quickjump", label: "Quick Jump" },
    ],
    stageUi: {
      locations: "Locations & Devices",
      files: "prod-eu-1 / release",
      preview: "Native preview",
      mountTitle: "Native OS Disk Mounts",
      mountHint: "S3 and Sonar Connect behave like local volumes across Finder, terminals and apps",
      mcpTitle: "MCP Local Policy Guard · operation_logs",
      quickJumpPlaceholder: "Type / folders, # tags, ? content or semantic, @all hosts, $ command...",
      quickJumpHint: "Select a prefix to switch mode",
    },
  },
  access: {
    eyebrow: "01 / Unified Access",
    title: "Local, remote, cloud and mobile — one entry.",
    description:
      "One sidebar, one system keychain and one search pipeline. Open remote folders just like local drives.",
    tabs: [
      {
        id: "remote",
        label: "Remote hosts",
        headline: "SSH / SFTP, SMB2/3 and WebDAV under one host model.",
        summary: "Import ~/.ssh/config in seconds. Pure Go with zero CGO; secrets stay in your OS keychain.",
        points: [
          {
            title: "Production-ready SSH",
            description: "Multi-hop ProxyJump, known_hosts SHA256 verification, mismatch alerts and keychain passphrases.",
          },
          {
            title: "Pure-Go SMB & WebDAV",
            description: "SMB2/3 read, write, rename and delete; WebDAV over HTTP/HTTPS with Basic or Bearer auth.",
          },
          {
            title: "Shared host workflow",
            description: "Unified add modal, capability downgrade reporting, host badges and auto-reconnect.",
          },
        ],
        canvasTitle: "Locations & Devices · Network Hosts",
        canvasMeta: "SSH · SMB · WEBDAV",
        rows: [
          {
            name: "~/Projects",
            kind: "LOCAL",
            state: "READY",
            detail: "Local index + FSEvents watcher · ~20 ms 10k-entry directory load",
          },
          {
            name: "prod-eu-1",
            kind: "SSH / SFTP",
            state: "DIRECT",
            detail: "Imported from ~/.ssh/config · 2-hop ProxyJump · known_hosts SHA256 verified",
          },
          {
            name: "studio-nas",
            kind: "SMB 3",
            state: "READY",
            detail: "Pure-Go SMB2/3 client · credentials stored in OS keychain",
          },
          {
            name: "docs.example",
            kind: "WEBDAV",
            state: "READY",
            detail: "HTTPS Bearer auth · native preview and in-place editing",
          },
        ],
      },
      {
        id: "storage",
        label: "Object storage",
        headline: "Six major cloud presets plus any custom S3.",
        summary: "Preview, upload, guard writes and copy share links without switching to cloud consoles.",
        points: [
          {
            title: "Built-in presets",
            description: "AWS S3, Cloudflare R2, Alibaba OSS, Tencent COS, Qiniu Kodo, Volcengine TOS and MinIO / Ceph.",
          },
          {
            title: "Conditional writes & links",
            description: "If-Match / If-None-Match guards prevent clobbering; copy public or temporary URLs in one click.",
          },
          {
            title: "rclone.conf import",
            description: "Preview and import S3-family, SFTP, SMB and WebDAV remotes with secrets saved to the keychain.",
          },
        ],
        canvasTitle: "Locations & Devices · Object Storage",
        canvasMeta: "S3 FAMILY · RCLONE",
        rows: [
          {
            name: "media-2026",
            kind: "AWS S3",
            state: "READY",
            detail: "Conditional writes (ETag If-Match) · ready for native OS Mount",
          },
          {
            name: "static-cdn",
            kind: "CLOUDFLARE R2",
            state: "READY",
            detail: "One-click public and presigned temporary URLs · zero extra proxy",
          },
          {
            name: "assets-cn",
            kind: "ALIYUN OSS",
            state: "READY",
            detail: "Imported from rclone.conf · credentials migrated to OS keychain",
          },
          {
            name: "archive-cold",
            kind: "VOLCENGINE TOS",
            state: "READ ONLY",
            detail: "Read-only policy · streamed Range preview for large remote PDFs & video",
            readonly: true,
          },
        ],
      },
      {
        id: "connect",
        label: "Sonar Connect",
        headline: "Pair via QR or link. LAN direct, relay fallback.",
        summary: "No cables or port forwarding. Android 13+ and iOS 17+ join cleanly as read-only endpoints.",
        points: [
          {
            title: "Same-LAN mTLS direct",
            description: "Prefers encrypted direct LAN transfers and falls back automatically to official or self-hosted relays.",
          },
          {
            title: "Mobile read-only boundary",
            description: "Android APK and iOS TestFlight endpoints stay read-only with instantly revocable folder scope.",
          },
          {
            title: "Resilient reconnect",
            description: "Mobile shares restore automatically after restarts; clicking an offline peer reconnects immediately.",
          },
        ],
        canvasTitle: "Locations & Devices · Sonar Connect",
        canvasMeta: "mTLS · RELAY",
        rows: [
          {
            name: "Studio Mac",
            kind: "MACOS",
            state: "LAN mTLS",
            detail: "Encrypted LAN direct link · remote browse and OS Mount ready",
          },
          {
            name: "Build Box",
            kind: "LINUX DAEMON",
            state: "RELAY",
            detail: "Relay-backed peer · lightweight path index powers @all search",
          },
          {
            name: "Pixel 9",
            kind: "ANDROID 13+",
            state: "READ ONLY",
            detail: "Android share endpoint · auto-resumes after app restart",
            readonly: true,
          },
          {
            name: "iPad Pro",
            kind: "IOS 17+",
            state: "READ ONLY",
            detail: "iOS TestFlight read-only endpoint · credentials stay local",
            readonly: true,
          },
        ],
      },
    ],
    cta: "Read the full access manual",
  },
  mount: {
    eyebrow: "02 / Native OS Mount",
    title: "Cloud buckets and peers, mounted as native disks.",
    description:
      "Read and write S3 and Sonar Connect straight from Finder, Explorer, terminals and any app. Off by default; never silently overwrites.",
    platforms: [
      {
        name: "macOS 26+",
        req: "FSKit extension",
        note: "Signed & notarized inside Sonar.app; not available on macOS 13–15.",
      },
      {
        name: "Windows 10 / 11",
        req: "Official WinFsp",
        note: "Guided setup (at most one UAC, never silent); disabling only unmounts.",
      },
      {
        name: "Linux",
        req: "fuse3",
        note: "Pure-Go go-fuse v2; regular users mount and unmount without root.",
      },
    ],
    highlights: [
      {
        title: "Copy-on-write local staging",
        description: "Commits on fsync / flush / close / unmount with 1 GiB default quota and crash-leftover recovery.",
      },
      {
        title: "Explicit conflict protection",
        description: "Connect checks mtime; S3 uses ETag conditional writes or HEAD pre-check and fails explicitly on conflict.",
      },
      {
        title: "Cached reads & full CLI",
        description: "Metadata and chunked range caches with read-ahead; Settings and `sonar mount` share one engine.",
      },
    ],
    cliTitle: "Terminal · sonar mount",
    cliMeta: "SELECT COMMAND",
    cliItems: [
      {
        id: "doctor",
        label: "doctor",
        command: "sonar mount doctor",
        output: [
          { line: "backend : darwin / FSKit (macOS 26+)", tone: "ok" },
          { line: "helper  : sonar-mount ready", tone: "ok" },
          { line: "quota   : 1 GiB staging / mount", tone: "muted" },
          { line: "conflict: explicit-fail (ETag / mtime)", tone: "muted" },
        ],
      },
      {
        id: "mount",
        label: "mount",
        command: "sonar mount s3-media /Volumes/s3-media",
        output: [
          { line: "connecting provider s3-media (AWS S3)...", tone: "muted" },
          { line: "mounted s3-media -> /Volumes/s3-media (read_write)", tone: "ok" },
          { line: "staging dir ready · copy-on-write enabled", tone: "accent" },
        ],
      },
      {
        id: "list",
        label: "list",
        command: "sonar mount list --json",
        output: [
          { line: '[{"device":"s3-media","mountpoint":"/Volumes/s3-media",', tone: "accent" },
          { line: '  "mode":"read_write","staged_bytes":0,"status":"active"}]', tone: "accent" },
        ],
      },
      {
        id: "unmount",
        label: "unmount",
        command: "sonar unmount /Volumes/s3-media",
        output: [
          { line: "flushing pending staged commits...", tone: "muted" },
          { line: "unmounted /Volumes/s3-media cleanly (0 leftovers)", tone: "ok" },
        ],
      },
    ],
    limits:
      "Supports S3 and Sonar Connect / Daemon only; S3 rename/move returns ENOTSUP; read-only peers stay read-only; not provided on Android / iOS.",
    cta: "Read the Mount guide",
  },
  mcp: {
    eyebrow: "03 / Secure AI Gateway (MCP)",
    title: "Give AI access to every file — on your terms.",
    description:
      "Claude Code, Codex CLI, Cursor and Claude Desktop read authorized hosts, NAS and cloud buckets over standard MCP while Sonar enforces policy and audit.",
    flow: {
      clientsLabel: "AI clients",
      clients: ["Claude Code", "Codex CLI", "Cursor", "Claude Desktop"],
      guardLabel: "SONAR MCP GATEWAY",
      guardTitle: "Off by default · Read-only · Local IPC",
      guardSummary: "Normalizes symlinks, enforces the 8-category sensitive-path denylist before allowlists, and logs every call locally.",
      sourcesLabel: "Authorized storage",
      sources: ["Local", "SSH", "SMB", "WebDAV", "Object storage", "Connect", "Mobile"],
    },
    guarantees: [
      {
        title: "8-category hardcoded denylist",
        description: "Blocks ~/.ssh, cloud creds, keychains, .env and private keys before allowlists; only Sonar control plane can never be exempted via denylist_exceptions.",
      },
      {
        title: "Local-only transport",
        description: "0600 Unix Socket or Windows Named Pipe; optional loopback HTTP binds 127.0.0.1 and checks Host, Origin and Bearer.",
      },
      {
        title: "6 tools / 4 resources · Budgeted reads",
        description: "Multi-format reads obey byte, line and page budgets, tag results as untrusted_content, and skip CloudOnly auto-downloads.",
      },
      {
        title: "Desktop-free headless mode",
        description: "--when-closed supports launch, headless and error for seamless desktop or Linux server workflows.",
      },
    ],
    commandLabel: "MCP QUICK START",
    command: "sonar mcp --when-closed=launch",
    auditTitle: "Local Audit Stream · operation_logs",
    auditMeta: "source=mcp",
    auditFilters: [
      { id: "all", label: "All" },
      { id: "ALLOW", label: "Allow" },
      { id: "DENY", label: "Deny" },
    ],
    auditEvents: [
      {
        result: "ALLOW",
        tool: "sonar_list_hosts",
        target: "7 authorized hosts",
        detail: "local · s3-media · ssh-prod",
      },
      {
        result: "ALLOW",
        tool: "sonar_read_file",
        target: "local:~/Documents/spec.md",
        detail: "budget 8 KiB · 14 ms",
      },
      {
        result: "DENY",
        tool: "sonar_read_file",
        target: "local:~/.ssh/id_ed25519",
        detail: "sensitive_path_blocked",
      },
      {
        result: "DENY",
        tool: "sonar_read_file",
        target: "ssh-prod:/srv/app/.env",
        detail: "sensitive_path_blocked",
      },
      {
        result: "ALLOW",
        tool: "sonar_space_stage",
        target: "s3-media:/drafts/v1.pdf",
        detail: "reference only · source untouched",
      },
    ],
    cta: "Open the /mcp setup guide",
    docsCta: "Security & config docs",
  },
  preview: {
    eyebrow: "04 / 100% Native Preview & Edit",
    title: "All-native rendering. Zero built-in WebViews.",
    description:
      "Every built-in preview and editor is painted natively on GPU with MyGo. PDF uses embedded PDFium (WebAssembly) — never a browser engine.",
    markdownModes: [
      { id: "preview", label: "Preview" },
      { id: "wysiwyg", label: "WYSIWYG" },
      { id: "source", label: "Source" },
    ],
    tabs: [
      {
        id: "markdown",
        label: "Markdown",
        engine: "MYGO NATIVE · 3-STATE",
        fileName: "README.md",
        headline: "Preview, WYSIWYG and source in three native states.",
        summary: "Edit regular GFM richly while complex blocks stay editable source boxes — no page scripts execute.",
        facts: [
          "Preview supports GFM tables, tasks, callouts, footnotes and collapsible frontmatter",
          "Math renders TeX source and Mermaid shows a highlighted code block with lossless round-trip checks",
          "MDX, reference links or >256 KB docs fall back cleanly to the native source editor",
        ],
      },
      {
        id: "pdf",
        label: "PDF",
        engine: "PDFIUM WASM",
        fileName: "release-plan.pdf",
        headline: "Embedded PDFium (WebAssembly) direct draw.",
        summary: "Streams large remote PDFs over HTTP Range without waiting for full download.",
        facts: [
          "Unembedded CJK fonts, thumbnails, outline, full-text search and text copy",
          "Zoom, dark invert and password prompts for encrypted PDFs",
          "Background cache warm-up opens warm PDFs in ~0.4 s",
        ],
      },
      {
        id: "office",
        label: "Word / Excel",
        engine: "NATIVE LAYOUT & GRID",
        fileName: "metrics.xlsx",
        headline: "Native Word layout and virtual-grid Excel.",
        summary: "Lazy per-sheet parsing makes 10k-row workbooks instant alongside virtualized CSV / TSV.",
        facts: [
          "Word paragraphs, nested tables, images, collapsed-by-default outline, search and zoom",
          "Excel multi-sheet, sort/filter, frozen header, merged cells and TSV copy",
          "Virtualized CSV / TSV scrolling, sorting, filtering and column resize",
        ],
      },
      {
        id: "image",
        label: "Image Editor",
        engine: "NATIVE IMAGE EDITOR",
        fileName: "hero.png",
        headline: "Fast preview plus a standalone native image editor.",
        summary: "Edit directly without launching heavy apps while preserving EXIF / ICC metadata.",
        facts: [
          "Preview supports zoom, pan, rotate, 1:1 and two-stage clarity loading",
          "Standalone editor supports rotate, flip, crop, resize, convert and compress",
          "Undo / redo and Save As with zero WebView overhead",
        ],
      },
      {
        id: "media",
        label: "Audio / Video",
        engine: "NATIVE MEDIA PLAYER",
        fileName: "field-recording.wav",
        headline: "Native local and remote stream playback.",
        summary: "Chunked remote Range streams with automatic temporary-download fallback when needed.",
        facts: [
          "Seek, playback speed, volume / mute, fullscreen and keyboard shortcuts",
          "Native audio decoding over cached remote range streams",
          "512 KiB Range video streaming delivered to native system playback",
        ],
      },
      {
        id: "code",
        label: "Code / JSON",
        engine: "NATIVE CODE EDITOR",
        fileName: "config.toml",
        headline: "Edit locally or remotely with no 4 MiB ceiling.",
        summary: "Dozens of languages and configs across local, SSH, SMB, WebDAV and object storage.",
        facts: [
          "Syntax highlighting, line numbers, bracket match, search and native JSON format / minify",
          "Preserves BOM / CRLF and warns on external edits before saving",
          "No legacy 4 MiB file-size cap",
        ],
      },
      {
        id: "archive",
        label: "Archives",
        engine: "MULTI-COLUMN ARCHIVE",
        fileName: "release-1.0.tar.gz",
        headline: "Browse archives in columns without extracting.",
        summary: "Inspect .zip, .tar.gz, .7z and .rar like folders and extract only what you need.",
        facts: [
          "Consistent multi-column browsing for local and remote archives",
          "Read-only WeChat .dat previews for images, audio and video",
          "Extensible via third-party plugins and config.toml CLI adapters",
        ],
      },
    ],
    webviewNote:
      "Windows WebView2 Runtime and Linux WebKitGTK 4.1 are used only for optional third-party HTML preview plugins; built-in previews and editing do not depend on them.",
    cta: "See every format & capability boundary",
  },
  workbench: {
    eyebrow: "05 / Workbench & Native Speed",
    title: "Built for cross-machine speed. Designed to be trusted.",
    description:
      "Locate, execute, arrange and undo across machines in one cohesive workspace backed by measured Go + MyGo performance.",
    cards: [
      {
        tag: "⌘K / SEARCH",
        title: "Quick Jump & optional semantic search",
        description:
          "/ folders, # tags, ? contents, @all federated search and $ commands; optional local Ollama / OpenAI-compatible embeddings with keyword fallback.",
        href: "/features/#workflow",
      },
      {
        tag: "$ EXEC",
        title: "$ Command Panel",
        description:
          "Run commands in the current local or SSH folder, stream output to a read-only tab and save reusable tool actions behind policy confirmation and audit.",
        href: "/features/#workflow",
      },
      {
        tag: "LAYOUT",
        title: "4-pane splits · Workspaces · Staging",
        description:
          "Up to four independent panes plus split preview; gather cross-host items in Workspaces and stage transfers in the bottom grid.",
        href: "/features/#workflow",
      },
      {
        tag: "GIT",
        title: "Dev Mode",
        description:
          "Open any Git repo for tree view, hidden files and a Dev sidebar covering branches, worktrees, Changes diffs and GitHub PRs.",
        href: "/features/#workflow",
      },
      {
        tag: "ROLLBACK",
        title: "Cross-session rollback & Compare / Apply",
        description:
          "Persistent operation timeline with cross-session undo; checksummed transfers and Compare / Apply distinguish strong hashes from weak size+mtime.",
        href: "/features/#trust",
      },
      {
        tag: "TRUST",
        title: "Shared policy, audit & OS integration",
        description:
          "MCP, Exec, Sync and rollback share operation_logs; native Finder tags, clipboard bridge, OS keychain and iCloud CloudOnly protection.",
        href: "/features/#trust",
      },
    ],
    perfEyebrow: "NATIVE GPU · MEASURED ACROSS OS",
    perfTitle: "Consistent on all three desktops. Guarded by CI.",
    perfSubtitle:
      "Measured on the same Apple M1 Pro host (native + VMs) and continuously checked by perf-gate.",
    perfColumns: ["macOS arm64", "Ubuntu 26.04 arm64", "Windows 11 arm64"],
    perfRows: [
      { metric: "10k-dir startup first frame", macos: "157–178 ms", linux: "144 ms", windows: "140–238 ms" },
      { metric: "10k-dir load", macos: "~20–22 ms", linux: "17.9 ms", windows: "17.1–46.4 ms" },
      { metric: "Warm PDF open", macos: "0.36–0.50 s", linux: "93 ms", windows: "353 ms" },
      { metric: "Excel 10k-row first view", macos: "47–50 ms", linux: "48.9 ms", windows: "54.9 ms" },
      { metric: "200k-path fuzzy search", macos: "9.6–9.7 ms", linux: "9.63 ms", windows: "9.63 ms" },
    ],
    perfEnvironment: "Apple M1 Pro / 32 GB · Go 1.27.4 · 2026-12-26 · 47.9 MiB CGO_ENABLED=0 binary",
    perfCta: "Read perf-gate benchmarks",
    manualCta: "Open the full feature manual (40+ items)",
  },
};

export const homeCopyByLang: Record<Lang, HomeCopy> = { zh, en };
