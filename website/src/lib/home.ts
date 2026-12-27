import type { Lang } from "./assets";

export interface DeviceRowCopy {
  id: "devices" | "storage" | "mount";
  tag: string;
  title: string;
  description: string;
  bullets: string[];
}

export interface DeviceHubCopy {
  title: string;
  subtitle: string;
  rows: DeviceRowCopy[];
}

export interface McpCopy {
  title: string;
  subtitle: string;
  clientsLabel: string;
  clients: string[];
  gatewayLabel: string;
  gatewayTitle: string;
  gatewayNote: string;
  gatewayPoints: string[];
  sourcesLabel: string;
  sources: string[];
  flowIn: string;
  flowOut: string;
  permissionsTitle: string;
  permissionsSubtitle: string;
  permissions: Array<{
    device: string;
    detail: string;
    paths: string[];
  }>;
  security: Array<{ title: string; description: string }>;
  cta: string;
}

export interface PreviewTabCopy {
  id: "markdown" | "code" | "archive" | "image";
  label: string;
  short: string;
  heading: string;
  description: string;
  bullets: string[];
  status: string;
}

export interface PreviewCopy {
  title: string;
  subtitle: string;
  tabs: PreviewTabCopy[];
  formatsLabel: string;
  formats: string[];
}

export interface SplitTabCopy {
  id: "vertical" | "horizontal" | "quad" | "preview";
  label: string;
  description: string;
}

export interface SplitCopy {
  title: string;
  subtitle: string;
  tabs: SplitTabCopy[];
  hint: string;
}

export interface ConnectCopy {
  title: string;
  subtitle: string;
  methods: Array<{ id: "scan" | "link"; label: string; description: string }>;
  bullets: string[];
  devices: Array<{ name: string; tag: string; status: string }>;
  qrTitle: string;
  qrHint: string;
  linkTitle: string;
  linkValue: string;
  linkHint: string;
  copyLabel: string;
  openLabel: string;
  directLabel: string;
  relayLabel: string;
}

export interface NativeCopy {
  title: string;
  subtitle: string;
  bullets: string[];
  noElectron: string;
  platforms: Array<{ name: string; req: string }>;
}

export interface MoreCopy {
  title: string;
  subtitle: string;
  cta: string;
}

export interface HomeCopy {
  deviceHub: DeviceHubCopy;
  mcp: McpCopy;
  preview: PreviewCopy;
  split: SplitCopy;
  connect: ConnectCopy;
  native: NativeCopy;
  more: MoreCopy;
}

const zh: HomeCopy = {
  deviceHub: {
    title: "一个入口，管理你所有的终端文件。",
    subtitle:
      "文件散落在 MacBook、公司 Windows、Linux 服务器和 Android 手机里，却要在好几个工具间来回切？把它们全部添加进 Sonar，左上角一键切换，远程就像本地一样顺手。",
    rows: [
      {
        id: "devices",
        tag: "本机 · SSH / SFTP · SMB / WebDAV · Sonar Connect",
        title: "所有设备与云，一个入口。",
        description:
          "把本机、远程主机、局域网共享、对象存储和手机共享端都放进侧边栏。点一下就能切换设备，远程目录和本地文件夹一样顺手。",
        bullets: [
          "SSH / SFTP 零部署，复用现有密钥与 ~/.ssh/config",
          "SMB 与 WebDAV 纯 Go 直连，无需配置系统共享",
          "Sonar Connect 局域网优先直连，跨网自动中转",
        ],
      },
      {
        id: "storage",
        tag: "AWS S3 · Cloudflare R2 · 阿里云 OSS · 腾讯云 COS · 七牛云 Kodo · 火山引擎 TOS",
        title: "AWS、R2 与主流云存储，一窗直管。",
        description:
          "无需在多家云厂商的网页控制台反复登录切换。原生预设开箱即用，预览、上传、防覆盖与复制外链一窗搞定。",
        bullets: [
          "主流对象存储原生预设，也支持自定义 S3 与 MinIO",
          "条件写入保护（If-Match），避免覆盖他人改动",
          "复制外链、生成临时链接，无需打开浏览器",
        ],
      },
      {
        id: "mount",
        tag: "Mount · macOS FSKit · Windows WinFsp · Linux FUSE3",
        title: "云存储，也是本机磁盘。",
        description:
          "把 S3 与 Sonar Connect 挂载成系统磁盘，访达、资源管理器和终端都能像本地磁盘一样访问。",
        bullets: [
          "默认关闭的主开关，依赖检测与一键就绪",
          "本地暂存写入，冲突时明确报错，绝不静默覆盖",
          "异常退出后可识别并清理残留",
        ],
      },
    ],
  },
  mcp: {
    title: "让 AI 安全访问所有文件。",
    subtitle:
      "Claude Code、Codex CLI、Cursor 和 Claude Desktop 通过 Sonar MCP，像访问本地文件一样访问本机、SSH、SMB、WebDAV、对象存储、Sonar Connect 与手机共享端——权限由 Sonar 管控。",
    clientsLabel: "AI 客户端",
    clients: ["Claude Code", "Codex CLI", "Cursor", "Claude Desktop"],
    gatewayLabel: "Sonar MCP 网关",
    gatewayTitle: "权限由 Sonar 管控",
    gatewayNote: "所有请求都经过本机网关校验，再转发到目标存储。",
    gatewayPoints: ["按设备与目录授权", "默认关闭 · 默认只读", "仅本机 IPC 通信", "允许与拒绝全程审计"],
    sourcesLabel: "数据源",
    sources: ["本机", "SSH", "SMB", "WebDAV", "对象存储", "Sonar Connect", "手机共享端"],
    flowIn: "本机 IPC",
    flowOut: "按权限访问",
    permissionsTitle: "授权设备与目录",
    permissionsSubtitle: "默认仅开放指定目录，敏感路径永远不可访问。",
    permissions: [
      { device: "本机", detail: "已授权 2 个文件夹", paths: ["~/Documents", "~/Projects"] },
      { device: "Ubuntu Server", detail: "已授权 1 个文件夹", paths: ["/home/ops/Projects"] },
      { device: "摄影素材", detail: "已授权 1 个文件夹", paths: ["/photography/2026"] },
    ],
    security: [
      { title: "权限由 Sonar 管控", description: "按设备、文件夹与权限范围授权，敏感路径永远不可访问。" },
      { title: "默认只读，按需开放", description: "网关默认关闭，每个目录单独授权；写入能力需明确开启。" },
      { title: "只在本机通信", description: "仅通过本机 IPC 与 AI 客户端连接，不暴露公网端口。" },
      { title: "每次调用都有记录", description: "允许与拒绝都会写入审计日志，随时可查。" },
    ],
    cta: "了解 AI 网关",
  },
  preview: {
    title: "不止能看，常用文件直接原地编辑。",
    subtitle:
      "只是想改两行 Markdown、调一个配置、翻一下压缩包内部文件，或顺手把图片裁剪压缩？不必等重型 IDE 或修图软件启动，一切在 Sonar 里即开即改。",
    tabs: [
      {
        id: "markdown",
        label: "Markdown 所见即所得",
        short: "所见即所得写作 / 一键切源码",
        heading: "像专业笔记软件一样直接写 Markdown",
        description:
          "编辑 Markdown 默认进入所见即所得界面：标题、任务清单、引用、Callout 提示框、表格、代码块、公式与图片实时渲染，随时一键切回源码。",
        bullets: [
          "斜杠命令菜单、选中文字气泡格式条与表格工具条",
          "一键切换源码编辑，保留原始编码与换行符",
          "自动检测外部文件修改冲突，避免误覆盖他人改动",
        ],
        status: "已自动保留编码与换行 · mtime 冲突保护",
      },
      {
        id: "code",
        label: "代码与配置编辑",
        short: "语法高亮 · 远端主机也能直接改",
        heading: "打开远程配置，改完直接保存",
        description:
          "几十种语言与配置文件语法高亮，支持本地、SSH、SMB、WebDAV 与对象存储上的文件直接编辑，不必先下载再上传。",
        bullets: [
          "语法高亮、行号、括号匹配与搜索替换",
          "远端保存走原有连接，不产生临时本地副本",
          "保存前检查文件变更，冲突时明确提示",
        ],
        status: "SSH 直连保存 · 无临时下载",
      },
      {
        id: "archive",
        label: "压缩包多栏直览",
        short: "免解压横向多栏展开浏览",
        heading: "不用解压，像文件夹一样翻压缩包",
        description:
          "zip、tar.gz 等常见压缩包直接在 Sonar 中横向多栏展开，逐层查看目录结构并预览内部文件，需要时再解压。",
        bullets: [
          "多栏展开目录层级，选中文件直接预览",
          "本地与远程压缩包统一体验",
          "只解压需要的内容，不占满磁盘",
        ],
        status: "多栏浏览 · 按需解压",
      },
      {
        id: "image",
        label: "独立图片编辑",
        short: "裁剪 · 旋转翻转 · 缩放压缩转换",
        heading: "预览图片时，顺手完成裁剪和压缩",
        description:
          "缩放、旋转、裁剪、调色与格式转换都在预览面板里完成，完整保留 EXIF / ICC 信息。",
        bullets: [
          "裁剪、旋转翻转与尺寸调整",
          "格式转换与体积压缩",
          "保留 EXIF / ICC 元数据",
        ],
        status: "保留 EXIF / ICC · 原图不覆盖",
      },
    ],
    formatsLabel: "原生预览与编辑还覆盖",
    formats: ["PDF", "Word", "Excel / CSV", "音视频", "JSON / 配置", "图片"],
  },
  split: {
    title: "多标签、自由分屏、预览也能分屏，告别窗口打架。",
    subtitle:
      "整理素材、对照文档或跨目录搬运文件时，不必再开三四个窗口叠来叠去。点击切换下方布局，体验垂直分屏、水平分屏、拖拽贴边分屏与预览分屏。",
    tabs: [
      { id: "vertical", label: "垂直分屏", description: "左右双目录并排，跨目录整理、核对与拖拽移动一步到位。" },
      { id: "horizontal", label: "水平分屏", description: "上下双目录布局，适合宽屏或纵向对照长列表。" },
      { id: "quad", label: "拖拽分屏（最多 4 窗格）", description: "拖拽文件到窗格边缘即可分屏，最多四个目录同时工作。" },
      { id: "preview", label: "预览分屏", description: "预览区也能分屏，代码、Markdown 与 PDF 并排对照。" },
    ],
    hint: "点击切换布局，查看同一套窗口里的不同分屏方式",
  },
  connect: {
    title: "不用数据线、不用建 FTP，扫码或粘贴链接即连。",
    subtitle:
      "手机、平板或另一台电脑装上 Sonar，扫码或粘贴一条链接就能加入同一工作区；局域网优先直连，跨网自动走中转。",
    methods: [
      { id: "scan", label: "扫码连接", description: "手机端扫描桌面端二维码，立即建立加密连接。" },
      { id: "link", label: "粘贴链接", description: "复制共享链接发给对方，打开即连，无需配置端口或 FTP。" },
    ],
    bullets: [
      "局域网优先直连，跨网自动中转接力",
      "Android 13+ 与 iOS 17+ 可作为只读共享端",
      "共享范围随时可收回，凭据留在本机",
    ],
    devices: [
      { name: "MacBook Pro", tag: "本机", status: "正在共享 · 3 个文件夹" },
      { name: "Studio PC", tag: "Sonar Connect", status: "局域网直连 · 12 ms" },
      { name: "Pixel 9 Pro", tag: "Sonar Connect", status: "只读共享端 · 已连接" },
    ],
    qrTitle: "扫码加入工作区",
    qrHint: "用手机 Sonar 扫描二维码，无需数据线和 FTP",
    linkTitle: "粘贴共享链接",
    linkValue: "sonar://connect/studio-pc/8f3a-2c91",
    linkHint: "打开 Sonar 粘贴链接，或直接点击链接加入",
    copyLabel: "复制链接",
    openLabel: "打开链接",
    directLabel: "同一局域网（优先直连）",
    relayLabel: "跨网远程（中转接力）",
  },
  native: {
    title: "原生 GPU 渲染，跨平台多端一致，流畅轻量。",
    subtitle:
      "Go 与 MyGo 直接绘制桌面界面，没有 Electron 或 Chromium。macOS、Windows 与 Linux 共用同一套交互和快捷键，启动快、占用低。",
    bullets: [
      "Go + MyGo 直接绘制，界面响应更快",
      "无 Electron / Chromium 运行时",
      "默认以 CGO_ENABLED=0 编译为单个可执行文件",
      "macOS、Windows 与 Linux 共用同一套交互和快捷键",
    ],
    noElectron: "无 Electron · 无 Chromium",
    platforms: [
      { name: "macOS", req: "macOS 13+" },
      { name: "Windows", req: "Windows 10 / 11" },
      { name: "Linux", req: "GTK 3 · WebKitGTK 4.1" },
    ],
  },
  more: {
    title: "还有更多能力",
    subtitle: "每一处细节，都为跨设备工作而打磨。",
    cta: "查看全部功能",
  },
};

const en: HomeCopy = {
  deviceHub: {
    title: "One entry point for every machine you work on.",
    subtitle:
      "Your files live on a MacBook, a work Windows PC, Linux servers and an Android phone — and you keep switching between tools. Add them all to Sonar, switch in one click and remote folders feel just like local ones.",
    rows: [
      {
        id: "devices",
        tag: "Local · SSH / SFTP · SMB / WebDAV · Sonar Connect",
        title: "Every device and cloud, one entry point.",
        description:
          "Local drives, remote hosts, LAN shares, object storage and phone share endpoints all live in the sidebar. Switch in one click — remote folders feel just like local ones.",
        bullets: [
          "Zero-agent SSH / SFTP with existing keys and ~/.ssh/config",
          "Pure-Go SMB and WebDAV, no OS share setup needed",
          "Sonar Connect prefers LAN direct and falls back to relay",
        ],
      },
      {
        id: "storage",
        tag: "AWS S3 · Cloudflare R2 · Alibaba Cloud OSS · Tencent COS · Qiniu Kodo · Volcengine TOS",
        title: "AWS, R2 and major clouds in one window.",
        description:
          "No more logging in and out of every cloud console. Native presets work out of the box, and preview, upload, overwrite protection and share links happen in one window.",
        bullets: [
          "Native presets for major object storage, plus custom S3 and MinIO",
          "Conditional writes (If-Match) protect against overwriting others",
          "Copy public links or create temporary links without a browser",
        ],
      },
      {
        id: "mount",
        tag: "Mount · macOS FSKit · Windows WinFsp · Linux FUSE3",
        title: "Cloud storage that is also a native disk.",
        description:
          "Mount S3 and Sonar Connect as system disks. Finder, Explorer and your terminal can reach them just like local drives.",
        bullets: [
          "Master switch off by default, with dependency checks and one-step ready state",
          "Local staging writes; conflicts fail loudly and never silently overwrite",
          "Leftovers from abnormal exits are detected and cleaned up",
        ],
      },
    ],
  },
  mcp: {
    title: "Secure AI access to every file.",
    subtitle:
      "Claude Code, Codex CLI, Cursor and Claude Desktop reach local drives, SSH, SMB, WebDAV, object storage, Sonar Connect and phone share endpoints through Sonar MCP — just like local files, with permissions controlled by Sonar.",
    clientsLabel: "AI clients",
    clients: ["Claude Code", "Codex CLI", "Cursor", "Claude Desktop"],
    gatewayLabel: "Sonar MCP gateway",
    gatewayTitle: "Permissions controlled by Sonar",
    gatewayNote: "Every request is checked by the local gateway before it reaches storage.",
    gatewayPoints: [
      "Per-device and per-folder grants",
      "Off by default · read-only by default",
      "Local IPC only",
      "Every allow and deny audited",
    ],
    sourcesLabel: "Data sources",
    sources: ["Local", "SSH", "SMB", "WebDAV", "Object storage", "Sonar Connect", "Phone endpoints"],
    flowIn: "Local IPC",
    flowOut: "Permission-checked access",
    permissionsTitle: "Authorized devices & folders",
    permissionsSubtitle: "Only listed folders are exposed; sensitive paths stay unreachable.",
    permissions: [
      { device: "This Mac", detail: "2 folders authorized", paths: ["~/Documents", "~/Projects"] },
      { device: "Ubuntu Server", detail: "1 folder authorized", paths: ["/home/ops/Projects"] },
      { device: "Photos", detail: "1 folder authorized", paths: ["/photography/2026"] },
    ],
    security: [
      {
        title: "Permissions controlled by Sonar",
        description: "Grant by device, folder and scope. Sensitive paths are never accessible.",
      },
      {
        title: "Read-only by default",
        description: "The gateway starts off and every folder is granted individually; writes are opt-in.",
      },
      {
        title: "Local IPC only",
        description: "AI clients connect through local IPC — no public ports are exposed.",
      },
      {
        title: "Every call is logged",
        description: "Both allowed and denied requests are written to the audit log.",
      },
    ],
    cta: "Explore the AI gateway",
  },
  preview: {
    title: "More than viewing — edit everyday files in place.",
    subtitle:
      "Just need to tweak a couple of Markdown lines, edit a config, look inside an archive or crop and compress an image? Skip the heavy IDE or editor launch — everything opens and saves right in Sonar.",
    tabs: [
      {
        id: "markdown",
        label: "WYSIWYG Markdown",
        short: "Write WYSIWYG / switch to source in one click",
        heading: "Write Markdown like a dedicated notes app",
        description:
          "Markdown opens in a WYSIWYG editor by default: headings, tasks, quotes, callouts, tables, code blocks, formulas and images render live — switch back to source at any time.",
        bullets: [
          "Slash commands, selection toolbar and table controls",
          "One-click source editing that preserves encoding and line endings",
          "External change detection prevents overwriting someone else's edits",
        ],
        status: "Encoding & line endings preserved · mtime conflict guard",
      },
      {
        id: "code",
        label: "Code & config editing",
        short: "Syntax highlighting · edit remote files directly",
        heading: "Open a remote config and save right there",
        description:
          "Syntax highlighting for dozens of languages and config formats, editing files directly on local disks, SSH, SMB, WebDAV and object storage without downloading first.",
        bullets: [
          "Syntax highlighting, line numbers, bracket matching and search",
          "Remote saves go through the existing connection — no local temp copy",
          "Detects file changes before saving and warns on conflicts",
        ],
        status: "Direct SSH save · no temp download",
      },
      {
        id: "archive",
        label: "Multi-column archives",
        short: "Browse archive contents without extracting",
        heading: "Browse archives like folders — no extraction",
        description:
          "Zip and tar.gz archives expand in columns inside Sonar. Walk through the tree and preview files inside, extracting only what you need.",
        bullets: [
          "Multi-column folder levels with direct file preview",
          "The same experience for local and remote archives",
          "Extract only what you need instead of filling the disk",
        ],
        status: "Column browsing · extract on demand",
      },
      {
        id: "image",
        label: "Built-in image editor",
        short: "Crop · rotate & flip · resize, compress, convert",
        heading: "Crop and compress while previewing",
        description:
          "Resize, rotate, crop, adjust color and convert formats right in the preview pane while keeping EXIF / ICC metadata intact.",
        bullets: ["Crop, rotate, flip and resize", "Format conversion and size compression", "EXIF / ICC metadata preserved"],
        status: "EXIF / ICC kept · original untouched",
      },
    ],
    formatsLabel: "Native preview and editing also covers",
    formats: ["PDF", "Word", "Excel / CSV", "Audio & video", "JSON / config", "Images"],
  },
  split: {
    title: "Tabs, free splits and split previews — stop fighting windows.",
    subtitle:
      "Move assets, compare documents or drag files between folders without stacking three or four windows. Switch layouts below to try vertical, horizontal, drag-to-split and split previews.",
    tabs: [
      {
        id: "vertical",
        label: "Vertical split",
        description: "Two directory panes side by side — compare and drag between folders in one step.",
      },
      {
        id: "horizontal",
        label: "Horizontal split",
        description: "Stacked directory panes for ultrawide screens or long lists.",
      },
      {
        id: "quad",
        label: "Drag split (up to 4 panes)",
        description: "Drag a file to a pane edge to split; work across up to four directories at once.",
      },
      {
        id: "preview",
        label: "Split preview",
        description: "Split the preview pane too — compare code, Markdown and PDF side by side.",
      },
    ],
    hint: "Click a layout to see the same window in different split modes",
  },
  connect: {
    title: "No cable, no FTP — scan a code or paste a link.",
    subtitle:
      "Install Sonar on a phone, tablet or another computer, then scan a code or paste a link to join the same workspace. LAN connections go direct; remote networks fall back to relay.",
    methods: [
      { id: "scan", label: "Scan to connect", description: "Scan the desktop QR code on your phone to open an encrypted connection." },
      { id: "link", label: "Paste a link", description: "Send a share link — open it and connect without configuring ports or FTP." },
    ],
    bullets: [
      "LAN direct by default, automatic relay across networks",
      "Android 13+ and iOS 17+ join as read-only share endpoints",
      "Revoke shared scope at any time; credentials stay local",
    ],
    devices: [
      { name: "MacBook Pro", tag: "Local", status: "Sharing · 3 folders" },
      { name: "Studio PC", tag: "Sonar Connect", status: "LAN direct · 12 ms" },
      { name: "Pixel 9 Pro", tag: "Sonar Connect", status: "Read-only endpoint · connected" },
    ],
    qrTitle: "Scan to join the workspace",
    qrHint: "Scan with Sonar on your phone — no cable or FTP needed",
    linkTitle: "Paste a share link",
    linkValue: "sonar://connect/studio-pc/8f3a-2c91",
    linkHint: "Paste the link in Sonar, or open it directly to join",
    copyLabel: "Copy link",
    openLabel: "Open link",
    directLabel: "Same LAN (direct first)",
    relayLabel: "Remote network (relay fallback)",
  },
  native: {
    title: "Native GPU rendering, consistent and light on every desktop.",
    subtitle:
      "Go and MyGo draw the desktop UI directly — no Electron, no Chromium. macOS, Windows and Linux share one interaction model and shortcuts, with fast startup and low memory use.",
    bullets: [
      "Drawn directly with Go + MyGo for responsive UI",
      "No Electron or Chromium runtime",
      "Builds with CGO_ENABLED=0 into a single executable",
      "One interaction model and shortcut set across macOS, Windows and Linux",
    ],
    noElectron: "No Electron · No Chromium",
    platforms: [
      { name: "macOS", req: "macOS 13+" },
      { name: "Windows", req: "Windows 10 / 11" },
      { name: "Linux", req: "GTK 3 · WebKitGTK 4.1" },
    ],
  },
  more: {
    title: "And a lot more",
    subtitle: "Every detail tuned for work across devices.",
    cta: "See all features",
  },
};

export const homeCopyByLang: Record<Lang, HomeCopy> = { zh, en };
