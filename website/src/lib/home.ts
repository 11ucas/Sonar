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
  title: string;
  description: string;
  platforms: Array<{ name: string; req: string; note: string }>;
  highlights: Array<{ title: string; description: string }>;
  cliTitle: string;
  cliItems: MountCliItem[];
  limits: string;
  cta: string;
}

export interface McpHomeCopy {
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
  title: string;
  description: string;
  markdownModes: Array<{ id: "preview" | "wysiwyg" | "source"; label: string }>;
  tabs: PreviewTabCopy[];
  webviewNote: string;
  cta: string;
}

export type WorkbenchStageId =
  | "splits"
  | "command"
  | "workspaces"
  | "staging"
  | "devmode"
  | "rollback";

export interface WorkbenchTabCopy {
  id: WorkbenchStageId;
  label: string;
  badge: "1.0 NEW" | "1.0 REBUILT" | "CORE";
  canvasTitle: string;
  canvasMeta: string;
  headline: string;
  summary: string;
  facts: string[];
}

export interface WorkbenchCopy {
  title: string;
  description: string;
  tabs: WorkbenchTabCopy[];
  splitModes: Array<{ id: "dual" | "quad" | "preview"; label: string }>;
  extras: Array<{
    badge: "1.0 NEW" | "1.0 REBUILT" | "CORE";
    title: string;
    description: string;
    href: string;
  }>;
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
    titleLead: "所有文件，",
    titleAccent: "一个原生窗口。",
    subtitle:
      "连接本机、远程主机与云存储，原生挂载为系统磁盘，并向 AI 安全开放。原生 GPU 驱动，极速轻量。",
    downloadCta: "下载 Sonar 1.0",
    featuresCta: "查看全部功能",
    mcpLink: "AI 网关",
    installTabs: [
      {
        id: "macos",
        label: "macOS",
        command:
          "curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash",
        note: "Apple Silicon / Intel · 已公证",
        isShell: true,
      },
      {
        id: "linux",
        label: "Linux",
        command: "tar -xzf Sonar-<version>-linux-<arch>.tar.gz && ./install.sh --with-daemon",
        note: "GTK 3 · 可选 systemd 服务",
        isShell: true,
      },
      {
        id: "windows",
        label: "Windows",
        command: "Sonar-<version>-windows-<arch>-setup.exe",
        note: "安装向导或便携版 · 含 sonar-cli.exe",
        isShell: false,
      },
    ],
    windowsDownloadLink: "前往下载",
    telemetry: [
      { value: "~180 ms", label: "冷启动首帧" },
      { value: "~137 MiB", label: "空闲内存" },
      { value: "9.6 ms", label: "20 万路径搜索" },
      { value: "47.9 MiB", label: "单文件体积" },
      { value: "0", label: "内置 WebView" },
    ],
    telemetryNote: "Apple M1 Pro 实测 · Go + MyGo 原生 GPU 构建",
    protocols: [
      "SSH / SFTP",
      "SMB 2 / 3",
      "WebDAV",
      "S3 / R2 / OSS / COS / Kodo / TOS",
      "rclone.conf",
      "Sonar Connect",
      "MCP 网关",
      "macOS FSKit",
      "Windows WinFsp",
      "Linux FUSE3",
      "Android · iOS",
    ],
    stageTabs: [
      { id: "workspace", label: "工作台" },
      { id: "mount", label: "原生挂载" },
      { id: "mcp", label: "AI 网关" },
      { id: "quickjump", label: "Quick Jump" },
    ],
    stageUi: {
      locations: "位置与设备",
      files: "prod-eu-1 / release",
      preview: "原生预览",
      mountTitle: "系统磁盘挂载",
      mountHint: "S3 与 Sonar Connect 在任意应用与终端中直接读写",
      mcpTitle: "MCP 本地策略守卫 · operation_logs",
      quickJumpPlaceholder: "输入 / 目录、# 标签、? 正文、@all 跨设备、$ 命令...",
      quickJumpHint: "点击前缀切换",
    },
  },
  access: {
    title: "万物互联，一处直达。",
    description: "本机、远程主机、对象存储与手机，统一收进侧边栏，像打开本地文件夹一样自然。",
    tabs: [
      {
        id: "remote",
        label: "远程主机",
        points: [
          {
            title: "即开即连 SSH",
            description: "直接导入 ~/.ssh/config 与多跳配置，凭据托管于系统钥匙串。",
          },
          {
            title: "原生 SMB 与 WebDAV",
            description: "轻松访问局域网 NAS 与网盘，统一读写、重命名与预览。",
          },
          {
            title: "统一体验",
            description: "一个弹窗管理所有连接，离线设备点击即连。",
          },
        ],
        canvasTitle: "位置与设备 · 网络主机",
        canvasMeta: "SSH · SMB · WEBDAV",
        rows: [
          {
            name: "~/Projects",
            kind: "LOCAL",
            state: "READY",
            detail: "本机目录 · 毫秒级响应",
          },
          {
            name: "prod-eu-1",
            kind: "SSH / SFTP",
            state: "DIRECT",
            detail: "导入自 ~/.ssh/config · 指纹已校验",
          },
          {
            name: "studio-nas",
            kind: "SMB 3",
            state: "READY",
            detail: "局域网 NAS · 凭据托管于系统钥匙串",
          },
          {
            name: "docs.example",
            kind: "WEBDAV",
            state: "READY",
            detail: "HTTPS 认证 · 支持原生原地预览与编辑",
          },
        ],
      },
      {
        id: "storage",
        label: "对象存储",
        points: [
          {
            title: "主流云桶预设",
            description: "内置 S3、R2、OSS、COS、Kodo、TOS 与任意自定义 S3。",
          },
          {
            title: "安全写入与分享",
            description: "条件写保护防止误覆盖，一键复制外链或临时链接。",
          },
          {
            title: "rclone 一键导入",
            description: "直接导入已有 rclone.conf 配置，省去重复填写。",
          },
        ],
        canvasTitle: "位置与设备 · 对象存储",
        canvasMeta: "S3 FAMILY · RCLONE",
        rows: [
          {
            name: "media-2026",
            kind: "AWS S3",
            state: "READY",
            detail: "条件写保护已开启 · 支持挂载为本地磁盘",
          },
          {
            name: "static-cdn",
            kind: "CLOUDFLARE R2",
            state: "READY",
            detail: "一键复制公开外链与临时链接",
          },
          {
            name: "assets-cn",
            kind: "ALIYUN OSS",
            state: "READY",
            detail: "导入自 rclone.conf · 密钥安全存放于钥匙串",
          },
          {
            name: "archive-cold",
            kind: "VOLCENGINE TOS",
            state: "READ ONLY",
            detail: "只读归档桶 · 远程大文件流式预览",
            readonly: true,
          },
        ],
      },
      {
        id: "connect",
        label: "Sonar Connect",
        points: [
          {
            title: "扫码即配对",
            description: "无需数据线与端口映射，复制链接或扫码即可跨设备互通。",
          },
          {
            title: "局域网高速直连",
            description: "同网自动加密直连，跨网平滑回落官方或自建中转。",
          },
          {
            title: "手机只读共享",
            description: "支持 Android 与 iOS 共享端，授权目录随时收回。",
          },
        ],
        canvasTitle: "位置与设备 · Sonar Connect",
        canvasMeta: "mTLS · RELAY",
        rows: [
          {
            name: "Studio Mac",
            kind: "MACOS",
            state: "LAN mTLS",
            detail: "同局域网加密直连 · 支持远程浏览与磁盘挂载",
          },
          {
            name: "Build Box",
            kind: "LINUX DAEMON",
            state: "RELAY",
            detail: "跨网自动中转 · 支持全局跨设备搜索",
          },
          {
            name: "Pixel 9",
            kind: "ANDROID 13+",
            state: "READ ONLY",
            detail: "Android 只读共享端 · 重开自动恢复",
            readonly: true,
          },
          {
            name: "iPad Pro",
            kind: "IOS 17+",
            state: "READ ONLY",
            detail: "iOS TestFlight 只读共享端 · 授权仅留本机",
            readonly: true,
          },
        ],
      },
    ],
    cta: "了解全部接入能力",
  },
  mount: {
    title: "云端空间，原生磁盘。",
    description: "把对象存储与远端设备挂进系统，在 Finder、资源管理器与任意应用中直接读写。",
    platforms: [
      { name: "macOS 26+", req: "FSKit", note: "随应用签名公证分发" },
      { name: "Windows 10 / 11", req: "WinFsp", note: "设置内引导安装" },
      { name: "Linux", req: "fuse3", note: "普通用户免 root 挂载" },
    ],
    highlights: [
      {
        title: "本地暂存，放心读写",
        description: "写入先经本地暂存再提交，异常中断也可安全恢复。",
      },
      {
        title: "冲突绝不静默覆盖",
        description: "提交前自动校验版本，发现远端变更立即明确提示。",
      },
      {
        title: "默认关闭，按需启用",
        description: "设置页与命令行统一管理，不打扰日常使用。",
      },
    ],
    cliTitle: "Terminal · sonar mount",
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
    limits: "支持 S3 与 Sonar Connect / Daemon；不提供移动端挂载。",
    cta: "阅读 Mount 文档",
  },
  mcp: {
    title: "让 AI 读懂文件，更守住边界。",
    description:
      "主流 AI 编程工具一键接入你的全部存储。默认只读、敏感路径自动隔离、每次调用清晰可查。",
    flow: {
      clientsLabel: "AI 工具",
      clients: ["Claude Code", "Codex CLI", "Cursor", "Claude Desktop"],
      guardLabel: "SONAR MCP",
      guardTitle: "默认只读 · 本地守卫",
      guardSummary: "按目录精细授权，自动拦截密钥与凭据，所有访问仅限本机并全程记录。",
      sourcesLabel: "已授权文件",
      sources: ["本机", "SSH", "SMB", "WebDAV", "对象存储", "Connect", "手机"],
    },
    guarantees: [
      {
        title: "默认关闭、默认只读",
        description: "按设备与文件夹逐项开放，不给多余权限。",
      },
      {
        title: "敏感路径硬编码隔离",
        description: "自动拦截密钥、凭据、钥匙串与系统目录，安全可控。",
      },
      {
        title: "仅本机通信",
        description: "不暴露公网端口，本地审计日志随时可查。",
      },
      {
        title: "一键写入客户端",
        description: "内置主流 AI 工具配置，亦支持无桌面 Headless 模式。",
      },
    ],
    commandLabel: "快速启动",
    command: "sonar mcp --when-closed=launch",
    auditTitle: "本地审计流 · operation_logs",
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
        detail: "reference only",
      },
    ],
    cta: "查看 /mcp 接入指南",
    docsCta: "安全模型文档",
  },
  preview: {
    title: "全格式原生预览，即点即看。",
    description: "文档、表格、PDF、代码、图片与音视频，全部原生 GPU 渲染，零内置 WebView。",
    markdownModes: [
      { id: "preview", label: "预览" },
      { id: "wysiwyg", label: "所见即所得" },
      { id: "source", label: "源码" },
    ],
    tabs: [
      {
        id: "markdown",
        label: "Markdown",
        engine: "NATIVE 3-STATE",
        fileName: "README.md",
        headline: "预览、所见即所得、源码，自由切换。",
        summary: "原生排版流畅顺滑，复杂片段自动保护，不执行页面脚本。",
        facts: [
          "完整支持表格、任务清单、Callout 与大纲",
          "公式显示 TeX、Mermaid 显示高亮代码块",
          "超长或特殊语法文档自动安全切回源码编辑",
        ],
      },
      {
        id: "pdf",
        label: "PDF",
        engine: "PDFIUM WASM",
        fileName: "release-plan.pdf",
        headline: "大文件秒开，远程也能流式翻阅。",
        summary: "内嵌 PDFium 直接绘制，不是浏览器内核。",
        facts: [
          "支持未嵌入中文字体、全文搜索与文本复制",
          "支持缩略图、大纲、暗色反色与加密 PDF",
          "远程大文件按需分块加载，无需完整下载",
        ],
      },
      {
        id: "office",
        label: "Word / Excel",
        engine: "NATIVE OFFICE",
        fileName: "metrics.xlsx",
        headline: "万行表格丝滑滚动，文档原样呈现。",
        summary: "原生文档引擎与虚拟网格，打开即看。",
        facts: [
          "Word 原生排版、嵌套表格、大纲与查找",
          "Excel 多表懒加载、排序筛选、冻结首行与复制",
          "CSV / TSV 流畅虚拟滚动",
        ],
      },
      {
        id: "image",
        label: "图片编辑",
        engine: "NATIVE IMAGE",
        fileName: "hero.png",
        headline: "看图够快，轻修图就在眼前。",
        summary: "内置独立原生图片编辑器，保留 EXIF / ICC。",
        facts: [
          "支持缩放、旋转、1:1 与清晰度渐进加载",
          "支持裁剪、翻转、缩放尺寸、格式转换与压缩",
          "支持撤销重做与另存为",
        ],
      },
      {
        id: "media",
        label: "音视频",
        engine: "NATIVE MEDIA",
        fileName: "field-recording.wav",
        headline: "本地与云端音视频，点开即播。",
        summary: "原生流式播放，支持倍速、全屏与快捷键。",
        facts: [
          "支持进度拖动、倍速播放与静音控制",
          "远程媒体分块流式加载",
          "兼容系统原生视频呈现",
        ],
      },
      {
        id: "code",
        label: "代码 / JSON",
        engine: "NATIVE EDITOR",
        fileName: "config.toml",
        headline: "本地与远程代码，直接改、直接存。",
        summary: "覆盖几十种语言与配置，无旧版 4 MiB 限制。",
        facts: [
          "语法高亮、搜索与 JSON 一键格式化 / 压缩",
          "自动保留编码与换行，防止覆盖外部修改",
          "直连 SSH、NAS 与云桶原地保存",
        ],
      },
      {
        id: "archive",
        label: "压缩包",
        engine: "MULTI-COLUMN",
        fileName: "release-1.0.tar.gz",
        headline: "免解压直接浏览，需要哪个取哪个。",
        summary: "像普通文件夹一样展开压缩包，选中即预览。",
        facts: [
          "支持 .zip / .tar.gz / .7z / .rar 多栏浏览",
          "支持只读浏览微信 .dat 资源",
          "兼容第三方插件与 CLI 扩展",
        ],
      },
    ],
    webviewNote: "内置预览与编辑零 WebView；第三方 HTML 插件可选使用系统 WebView2 / WebKitGTK 4.1。",
    cta: "查看全部格式与细节",
  },
  workbench: {
    title: "跨机器工作台，顺手更值得托付。",
    description: "分屏、命令、工作区、暂存区、Git 与跨会话撤销融为一体，多机切换如在同一台电脑。",
    splitModes: [
      { id: "dual", label: "双窗格" },
      { id: "quad", label: "四窗格" },
      { id: "preview", label: "对照预览" },
    ],
    tabs: [
      {
        id: "splits",
        label: "自由分屏",
        badge: "CORE",
        canvasTitle: "Sonar · 多标签与自由分屏",
        canvasMeta: "UP TO 4 PANES",
        headline: "最多四个独立窗格，随手拖边分屏。",
        summary: "本机、服务器与云桶同屏对照，预览区也可向右或向下展开。",
        facts: [
          "支持水平、垂直与拖拽贴边自由分屏",
          "每个窗格独立标签页与位置历史",
          "拖拽文件跨窗格直接复制或移动",
        ],
      },
      {
        id: "command",
        label: "$ 命令面板",
        badge: "1.0 NEW",
        canvasTitle: "Terminal Tab · prod-eu-1:/srv/app",
        canvasMeta: "POLICY GUARDED",
        headline: "不用切终端，在当前目录直接执行。",
        summary: "本机或 SSH 目录一键运行命令，流式查看只读输出并存为常用动作。",
        facts: [
          "⌘K 输入 $ 即可在当前目录发起命令",
          "内置策略白名单、确认门与审计记录",
          "常用命令一键存为可复用工具动作",
        ],
      },
      {
        id: "workspaces",
        label: "工作区",
        badge: "1.0 NEW",
        canvasTitle: "Workspace · Release 1.0",
        canvasMeta: "CROSS-HOST VIRTUAL DIR",
        headline: "跨主机文件，聚进同一个虚拟目录。",
        summary: "把分散在笔记本、服务器与云桶的项目素材归整一处，随取随用。",
        facts: [
          "自由组合任意主机上的文件与文件夹",
          "离线主机打开工作区时自动尝试重连",
          "虚拟聚合，不移动也不打乱源目录",
        ],
      },
      {
        id: "staging",
        label: "暂存区",
        badge: "1.0 REBUILT",
        canvasTitle: "Staging Area · 底部跨设备暂存",
        canvasMeta: "COLLECT & MOVE",
        headline: "一路逛，一路收，最后一次到位。",
        summary: "文件目录底部小网格跨本机、远端与云桶暂存，拖出即移动。",
        facts: [
          "支持多选、全选、框选与一键归位",
          "跨主机穿梭整理不再反复来回切目录",
          "归位仅清出暂存区，不改动源文件",
        ],
      },
      {
        id: "devmode",
        label: "Dev Mode",
        badge: "CORE",
        canvasTitle: "Dev Mode · 11ucas/Sonar",
        canvasMeta: "GIT WORKSPACE",
        headline: "打开 Git 仓库，秒变开发者工作台。",
        summary: "自动启用树形视图与右侧 Dev 侧栏，代码、分支与 PR 一眼掌握。",
        facts: [
          "一处切换分支、管理 worktree 与隐藏文件",
          "直观查看 Changes diff 与 GitHub PR",
          "选中代码文件默认原地原生编辑",
        ],
      },
      {
        id: "rollback",
        label: "跨会话回滚",
        badge: "1.0 NEW",
        canvasTitle: "操作时间线 · 跨会话撤销",
        canvasMeta: "OPERATION LOGS",
        headline: "每一步操作，重开也能安心反悔。",
        summary: "持久化记录移动、删除、覆盖与同步，随时按日期检索并一键撤销。",
        facts: [
          "表格 + 抽屉时间线，支持搜索与分页",
          "传输限速校验，Compare / Apply 区分强弱哈希",
          "所有文件与同步操作统一可追溯",
        ],
      },
    ],
    extras: [
      {
        badge: "1.0 REBUILT",
        title: "Quick Jump 与可选语义搜索",
        description: "⌘K 一框直达目录、标签、正文与跨设备文件，可选接入本地 Embedding。",
        href: "/features/#workflow",
      },
      {
        badge: "1.0 REBUILT",
        title: "Sonar Sync",
        description: "单向同步到 S3、SSH 与 Sonar Connect，离线自动重连续传。",
        href: "/features/#workflow",
      },
      {
        badge: "CORE",
        title: "Finder 标签与系统集成",
        description: "原生彩色标签批量编辑、系统剪贴板互通、打开方式与应用内废纸篓。",
        href: "/features/#workflow",
      },
      {
        badge: "1.0 NEW",
        title: "共享策略与隐私边界",
        description: "钥匙串凭据托管、统一审计日志，绝不静默下载 iCloud 云端文件。",
        href: "/features/#trust",
      },
    ],
    perfTitle: "快，是三端的默认表现。",
    perfSubtitle: "Go + MyGo 原生构建，全平台热点指标持续受 CI 门禁守卫。",
    perfColumns: ["macOS", "Linux", "Windows"],
    perfRows: [
      { metric: "万级目录启动首帧", macos: "157–178 ms", linux: "144 ms", windows: "140–238 ms" },
      { metric: "万级目录加载", macos: "~20–22 ms", linux: "17.9 ms", windows: "17.1–46.4 ms" },
      { metric: "PDF 热缓存打开", macos: "0.36–0.50 s", linux: "93 ms", windows: "353 ms" },
      { metric: "Excel 万行首屏", macos: "47–50 ms", linux: "48.9 ms", windows: "54.9 ms" },
      { metric: "20 万路径搜索", macos: "9.6–9.7 ms", linux: "9.63 ms", windows: "9.63 ms" },
    ],
    perfEnvironment: "Apple M1 Pro 跨平台实测 · 单文件 47.9 MiB",
    perfCta: "查看完整性能报告",
    manualCta: "查阅全部功能手册",
  },
};

const en: HomeCopy = {
  hero: {
    badge: "Sonar 1.0 · Apache-2.0",
    titleLead: "Every file.",
    titleAccent: "One native window.",
    subtitle:
      "Unite local drives, remote hosts and cloud storage. Mount them as native disks and share safely with AI — powered by native GPU rendering.",
    downloadCta: "Download Sonar 1.0",
    featuresCta: "All features",
    mcpLink: "AI Gateway",
    installTabs: [
      {
        id: "macos",
        label: "macOS",
        command:
          "curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash",
        note: "Apple Silicon / Intel · Notarized",
        isShell: true,
      },
      {
        id: "linux",
        label: "Linux",
        command: "tar -xzf Sonar-<version>-linux-<arch>.tar.gz && ./install.sh --with-daemon",
        note: "GTK 3 · Optional systemd daemon",
        isShell: true,
      },
      {
        id: "windows",
        label: "Windows",
        command: "Sonar-<version>-windows-<arch>-setup.exe",
        note: "Installer or portable .zip · Includes sonar-cli.exe",
        isShell: false,
      },
    ],
    windowsDownloadLink: "Download",
    telemetry: [
      { value: "~180 ms", label: "Cold start" },
      { value: "~137 MiB", label: "Idle memory" },
      { value: "9.6 ms", label: "200k-path search" },
      { value: "47.9 MiB", label: "Single binary" },
      { value: "0", label: "Built-in WebViews" },
    ],
    telemetryNote: "Measured on Apple M1 Pro · Built natively on GPU with Go + MyGo",
    protocols: [
      "SSH / SFTP",
      "SMB 2 / 3",
      "WebDAV",
      "S3 / R2 / OSS / COS / Kodo / TOS",
      "rclone.conf",
      "Sonar Connect",
      "MCP Gateway",
      "macOS FSKit",
      "Windows WinFsp",
      "Linux FUSE3",
      "Android · iOS",
    ],
    stageTabs: [
      { id: "workspace", label: "Workspace" },
      { id: "mount", label: "Native Mount" },
      { id: "mcp", label: "AI Gateway" },
      { id: "quickjump", label: "Quick Jump" },
    ],
    stageUi: {
      locations: "Locations & Devices",
      files: "prod-eu-1 / release",
      preview: "Native preview",
      mountTitle: "Native OS Disk Mounts",
      mountHint: "Read and write S3 and Sonar Connect straight from any app or terminal",
      mcpTitle: "MCP Local Policy Guard · operation_logs",
      quickJumpPlaceholder: "Type / folders, # tags, ? content, @all hosts, $ command...",
      quickJumpHint: "Switch prefix",
    },
  },
  access: {
    title: "Every device. One place.",
    description:
      "Local folders, servers, NAS, cloud buckets and phones — united in one sidebar that feels completely local.",
    tabs: [
      {
        id: "remote",
        label: "Remote hosts",
        points: [
          {
            title: "Effortless SSH",
            description: "Import ~/.ssh/config and multi-hop hosts with OS keychain security.",
          },
          {
            title: "Native SMB & WebDAV",
            description: "Browse and edit LAN NAS and WebDAV shares with zero extra setup.",
          },
          {
            title: "One unified flow",
            description: "Manage every host from a single dialog with instant reconnect.",
          },
        ],
        canvasTitle: "Locations & Devices · Network Hosts",
        canvasMeta: "SSH · SMB · WEBDAV",
        rows: [
          {
            name: "~/Projects",
            kind: "LOCAL",
            state: "READY",
            detail: "Local folder · instant response",
          },
          {
            name: "prod-eu-1",
            kind: "SSH / SFTP",
            state: "DIRECT",
            detail: "Imported from ~/.ssh/config · fingerprint verified",
          },
          {
            name: "studio-nas",
            kind: "SMB 3",
            state: "READY",
            detail: "LAN NAS · credentials stored in OS keychain",
          },
          {
            name: "docs.example",
            kind: "WEBDAV",
            state: "READY",
            detail: "HTTPS auth · native preview and in-place editing",
          },
        ],
      },
      {
        id: "storage",
        label: "Object storage",
        points: [
          {
            title: "Major cloud presets",
            description: "S3, R2, OSS, COS, Kodo, TOS plus any custom S3 endpoint.",
          },
          {
            title: "Safe writes & sharing",
            description: "Conditional writes prevent clobbering; copy share links in one click.",
          },
          {
            title: "Import from rclone",
            description: "Bring in existing rclone.conf remotes cleanly in seconds.",
          },
        ],
        canvasTitle: "Locations & Devices · Object Storage",
        canvasMeta: "S3 FAMILY · RCLONE",
        rows: [
          {
            name: "media-2026",
            kind: "AWS S3",
            state: "READY",
            detail: "Conditional writes enabled · ready for native OS Mount",
          },
          {
            name: "static-cdn",
            kind: "CLOUDFLARE R2",
            state: "READY",
            detail: "One-click public and temporary share links",
          },
          {
            name: "assets-cn",
            kind: "ALIYUN OSS",
            state: "READY",
            detail: "Imported from rclone.conf · secrets stored in keychain",
          },
          {
            name: "archive-cold",
            kind: "VOLCENGINE TOS",
            state: "READ ONLY",
            detail: "Read-only archive · streamed remote preview",
            readonly: true,
          },
        ],
      },
      {
        id: "connect",
        label: "Sonar Connect",
        points: [
          {
            title: "Pair in seconds",
            description: "Scan a QR code or paste a link — no cables or port forwarding.",
          },
          {
            title: "Fast LAN direct",
            description: "Encrypted direct LAN transfers with seamless relay fallback.",
          },
          {
            title: "Read-only mobile",
            description: "Android and iOS share endpoints with instantly revocable access.",
          },
        ],
        canvasTitle: "Locations & Devices · Sonar Connect",
        canvasMeta: "mTLS · RELAY",
        rows: [
          {
            name: "Studio Mac",
            kind: "MACOS",
            state: "LAN mTLS",
            detail: "Encrypted LAN direct · browse or mount natively",
          },
          {
            name: "Build Box",
            kind: "LINUX DAEMON",
            state: "RELAY",
            detail: "Automatic relay · federated cross-device search",
          },
          {
            name: "Pixel 9",
            kind: "ANDROID 13+",
            state: "READ ONLY",
            detail: "Android read-only endpoint · auto-resumes",
            readonly: true,
          },
          {
            name: "iPad Pro",
            kind: "IOS 17+",
            state: "READ ONLY",
            detail: "iOS TestFlight read-only endpoint · local credentials",
            readonly: true,
          },
        ],
      },
    ],
    cta: "Explore all access options",
  },
  mount: {
    title: "Cloud storage, as a local disk.",
    description:
      "Mount S3 buckets and remote peers straight into Finder, Explorer and terminals.",
    platforms: [
      { name: "macOS 26+", req: "FSKit", note: "Signed & notarized in app" },
      { name: "Windows 10 / 11", req: "WinFsp", note: "Guided setup in Settings" },
      { name: "Linux", req: "fuse3", note: "Rootless user mounts" },
    ],
    highlights: [
      {
        title: "Staged writes, safe recovery",
        description: "Writes stage locally before commit and recover cleanly from crashes.",
      },
      {
        title: "Never silently overwrites",
        description: "Checks remote versions before committing and reports conflicts clearly.",
      },
      {
        title: "Off by default",
        description: "Enable only when needed via Settings or the sonar mount CLI.",
      },
    ],
    cliTitle: "Terminal · sonar mount",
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
    limits: "Supports S3 and Sonar Connect / Daemon; desktop only.",
    cta: "Read Mount docs",
  },
  mcp: {
    title: "AI access, on your terms.",
    description:
      "Connect your favorite AI tools to every authorized file. Read-only by default, sensitive paths blocked, every call audited.",
    flow: {
      clientsLabel: "AI tools",
      clients: ["Claude Code", "Codex CLI", "Cursor", "Claude Desktop"],
      guardLabel: "SONAR MCP",
      guardTitle: "Read-only · Local guard",
      guardSummary: "Per-folder grants, automatic credential blocking and local audit logs.",
      sourcesLabel: "Authorized files",
      sources: ["Local", "SSH", "SMB", "WebDAV", "S3", "Connect", "Mobile"],
    },
    guarantees: [
      {
        title: "Off & read-only by default",
        description: "Grant exact devices and folders — nothing more.",
      },
      {
        title: "Sensitive paths blocked",
        description: "Keys, credentials, keychains and system folders stay protected.",
      },
      {
        title: "Local-only & audited",
        description: "No public ports; every allow and deny is logged locally.",
      },
      {
        title: "One-click client setup",
        description: "Built-in setup for major AI clients plus headless mode.",
      },
    ],
    commandLabel: "Quick start",
    command: "sonar mcp --when-closed=launch",
    auditTitle: "Local Audit Stream · operation_logs",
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
        detail: "reference only",
      },
    ],
    cta: "Open /mcp setup guide",
    docsCta: "Security model",
  },
  preview: {
    title: "All-native preview. Zero WebView.",
    description:
      "Documents, sheets, PDFs, code, images and media — rendered directly on GPU without launching a browser engine.",
    markdownModes: [
      { id: "preview", label: "Preview" },
      { id: "wysiwyg", label: "WYSIWYG" },
      { id: "source", label: "Source" },
    ],
    tabs: [
      {
        id: "markdown",
        label: "Markdown",
        engine: "NATIVE 3-STATE",
        fileName: "README.md",
        headline: "Preview, WYSIWYG and source in one view.",
        summary: "Smooth native typography with safe handling of complex blocks and zero scripts.",
        facts: [
          "Full support for GFM tables, tasks, callouts and outline",
          "Math renders TeX source; Mermaid renders highlighted code",
          "Complex or large docs fall back cleanly to native source",
        ],
      },
      {
        id: "pdf",
        label: "PDF",
        engine: "PDFIUM WASM",
        fileName: "release-plan.pdf",
        headline: "Instant local opens. Streamed remote PDFs.",
        summary: "Powered by embedded PDFium — never a WebView.",
        facts: [
          "CJK fonts, full-text search and text copy built in",
          "Thumbnails, outline, dark invert and encrypted PDFs",
          "Streams large remote files on demand",
        ],
      },
      {
        id: "office",
        label: "Word / Excel",
        engine: "NATIVE OFFICE",
        fileName: "metrics.xlsx",
        headline: "10k-row sheets stay effortless.",
        summary: "Native document layout and virtualized grids built for speed.",
        facts: [
          "Native Word layout, nested tables, outline and search",
          "Multi-sheet Excel with sort, filter, frozen headers and copy",
          "Smooth virtualized CSV / TSV browsing",
        ],
      },
      {
        id: "image",
        label: "Image Editor",
        engine: "NATIVE IMAGE",
        fileName: "hero.png",
        headline: "Fast viewing. Built-in editing.",
        summary: "Standalone native image editor that preserves EXIF / ICC.",
        facts: [
          "Zoom, pan, rotate, 1:1 and two-stage clarity preview",
          "Crop, flip, resize, convert and compress natively",
          "Undo, redo and Save As",
        ],
      },
      {
        id: "media",
        label: "Audio / Video",
        engine: "NATIVE MEDIA",
        fileName: "field-recording.wav",
        headline: "Play local and cloud media immediately.",
        summary: "Native streaming playback with speed control and shortcuts.",
        facts: [
          "Seek, playback speed, volume and fullscreen shortcuts",
          "Chunked streaming for remote files",
          "Native OS video playback",
        ],
      },
      {
        id: "code",
        label: "Code / JSON",
        engine: "NATIVE EDITOR",
        fileName: "config.toml",
        headline: "Edit locally or remotely, right in place.",
        summary: "Dozens of languages and configs with no 4 MiB ceiling.",
        facts: [
          "Syntax highlighting, search and JSON format / minify",
          "Preserves encoding and warns on external edits",
          "Save directly back to SSH, NAS or cloud storage",
        ],
      },
      {
        id: "archive",
        label: "Archives",
        engine: "MULTI-COLUMN",
        fileName: "release-1.0.tar.gz",
        headline: "Browse archives without extracting.",
        summary: "Inspect archive contents in columns and extract only what you need.",
        facts: [
          "Multi-column browsing for .zip, .tar.gz, .7z and .rar",
          "Read-only WeChat .dat previews",
          "Extensible via third-party plugins and CLI adapters",
        ],
      },
    ],
    webviewNote:
      "Built-in previews use zero WebView; optional third-party HTML plugins may use WebView2 / WebKitGTK 4.1.",
    cta: "See all formats & details",
  },
  workbench: {
    title: "Cross-machine workbench. Built to trust.",
    description:
      "Splits, commands, Workspaces, Staging, Git and cross-session undo — working across machines feels effortless.",
    splitModes: [
      { id: "dual", label: "2-pane" },
      { id: "quad", label: "4-pane" },
      { id: "preview", label: "Split preview" },
    ],
    tabs: [
      {
        id: "splits",
        label: "Free Splits",
        badge: "CORE",
        canvasTitle: "Sonar · Multi-tab & Free Splits",
        canvasMeta: "UP TO 4 PANES",
        headline: "Up to four panes, split however you work.",
        summary: "Compare local drives, remote hosts and cloud buckets side by side.",
        facts: [
          "Vertical, horizontal and drag-to-edge pane splits",
          "Independent tabs and history per pane",
          "Drag files across panes to copy or move directly",
        ],
      },
      {
        id: "command",
        label: "$ Command",
        badge: "1.0 NEW",
        canvasTitle: "Terminal Tab · prod-eu-1:/srv/app",
        canvasMeta: "POLICY GUARDED",
        headline: "Run commands right where your files are.",
        summary: "Execute in local or SSH directories, stream read-only output and save actions.",
        facts: [
          "Press ⌘K and type $ to run in the active folder",
          "Protected by allowlist confirmation and local audit",
          "Save frequent commands as reusable tool actions",
        ],
      },
      {
        id: "workspaces",
        label: "Workspaces",
        badge: "1.0 NEW",
        canvasTitle: "Workspace · Release 1.0",
        canvasMeta: "CROSS-HOST VIRTUAL DIR",
        headline: "Files from any host, in one virtual folder.",
        summary: "Gather project assets across laptops, servers and buckets without moving originals.",
        facts: [
          "Mix files and folders from any connected host",
          "Automatically reconnects offline peers on open",
          "Virtual grouping leaves every source path untouched",
        ],
      },
      {
        id: "staging",
        label: "Staging Area",
        badge: "1.0 REBUILT",
        canvasTitle: "Staging Area · Cross-device tray",
        canvasMeta: "COLLECT & MOVE",
        headline: "Collect as you browse. Move in one step.",
        summary: "A compact bottom tray gathers items across hosts; drag out to move, return safely.",
        facts: [
          "Multi-select, select-all, marquee and instant return",
          "Stop bouncing back and forth between distant folders",
          "Returning items never touches the source files",
        ],
      },
      {
        id: "devmode",
        label: "Dev Mode",
        badge: "CORE",
        canvasTitle: "Dev Mode · 11ucas/Sonar",
        canvasMeta: "GIT WORKSPACE",
        headline: "Open a Git repo. Step into Dev Mode.",
        summary: "Tree view and a right-hand Dev sidebar put branches, diffs and PRs in view.",
        facts: [
          "Switch branches, inspect worktrees and hidden files",
          "Review Changes diffs and GitHub PRs side by side",
          "Open code files straight in the native editor",
        ],
      },
      {
        id: "rollback",
        label: "Rollback",
        badge: "1.0 NEW",
        canvasTitle: "Operation Timeline · Cross-session Undo",
        canvasMeta: "OPERATION LOGS",
        headline: "Every step is reversible, even next session.",
        summary: "Persistent history logs moves, deletes, overwrites and syncs with one-click undo.",
        facts: [
          "Searchable timeline table with detail drawer",
          "Checksummed transfers & hash-aware Compare / Apply",
          "Unified audit trail across every file operation",
        ],
      },
    ],
    extras: [
      {
        badge: "1.0 REBUILT",
        title: "Quick Jump & semantic search",
        description: "Press ⌘K for folders, tags, contents, remote hosts and optional local embeddings.",
        href: "/features/#workflow",
      },
      {
        badge: "1.0 REBUILT",
        title: "Sonar Sync",
        description: "One-way folder sync to S3, SSH and Sonar Connect with automatic resume.",
        href: "/features/#workflow",
      },
      {
        badge: "CORE",
        title: "Finder tags & OS integration",
        description: "Native color tags, shared OS clipboard, Open With routing and in-app Trash.",
        href: "/features/#workflow",
      },
      {
        badge: "1.0 NEW",
        title: "Shared policy & privacy",
        description: "Keychain secrets, unified audit logs and strict CloudOnly iCloud protection.",
        href: "/features/#trust",
      },
    ],
    perfTitle: "Fast on every desktop.",
    perfSubtitle: "Native Go + MyGo performance guarded continuously by CI.",
    perfColumns: ["macOS", "Linux", "Windows"],
    perfRows: [
      { metric: "10k-dir first frame", macos: "157–178 ms", linux: "144 ms", windows: "140–238 ms" },
      { metric: "10k-dir load", macos: "~20–22 ms", linux: "17.9 ms", windows: "17.1–46.4 ms" },
      { metric: "Warm PDF open", macos: "0.36–0.50 s", linux: "93 ms", windows: "353 ms" },
      { metric: "Excel 10k-row view", macos: "47–50 ms", linux: "48.9 ms", windows: "54.9 ms" },
      { metric: "200k-path search", macos: "9.6–9.7 ms", linux: "9.63 ms", windows: "9.63 ms" },
    ],
    perfEnvironment: "Measured on Apple M1 Pro · 47.9 MiB single binary",
    perfCta: "Read benchmark report",
    manualCta: "Open full feature manual",
  },
};

export const homeCopyByLang: Record<Lang, HomeCopy> = { zh, en };
