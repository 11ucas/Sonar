import type { AssetKey } from "./assets";
import {
  ALPHA_URL,
  CODE_SIGNING_URL,
  GITHUB_URL,
  ISSUES_URL,
  MCP_DOCS_URL,
  MOUNT_DOCS_URL,
  PRIVACY_URL,
  RELEASES_URL,
  changelogUrl,
  readmeUrl,
  routes,
  type Lang,
} from "./site";

export type { Lang };
export type DownloadOS = "macos" | "windows" | "linux" | "android" | "ios";
export type DesktopOS = "macos" | "windows" | "linux";

export interface FooterLink {
  label: string;
  href: string;
  external?: boolean;
}

export interface FooterColumn {
  title: string;
  links: FooterLink[];
}

export interface FeatureStory {
  index: string;
  kicker: string;
  title: string;
  body: string;
  tags: string[];
  image: AssetKey;
  alt: string;
  caption: string;
}

export interface ExtraItem {
  title: string;
  body: string;
  linkLabel: string;
  href: string;
  image: AssetKey;
  alt: string;
}

export interface DownloadCopy {
  eyebrow: string;
  title: string;
  body: string;
  currentLabel: string;
  tabs: Record<DownloadOS, string>;
  requirements: Record<DownloadOS, string>;
  archLabel: string;
  archs: Record<DesktopOS, Array<{ id: "arm64" | "x64"; label: string }>>;
  primary: Record<DownloadOS, string>;
  fileHints: Record<DesktopOS | "android", string>;
  androidNote: string;
  iosNote: string;
  channelStable: string;
  channelLatest: string;
  channelLabel: string;
  links: {
    all: string;
    alpha: string;
  };
  install: {
    title: string;
    copy: string;
    copied: string;
    macCommand: string;
    notes: Record<DownloadOS, string>;
  };
  unavailable: string;
}

export interface McpCopy {
  metaTitle: string;
  metaDescription: string;
  eyebrow: string;
  title: string;
  body: string;
  docsCta: string;
  clientsLabel: string;
  clients: string[];
  imageAlt: string;
  stepsTitle: string;
  stepsIntro: string;
  steps: Array<{ title: string; body: string }>;
  securityTitle: string;
  securityIntro: string;
  security: Array<{ title: string; body: string }>;
  toolsTitle: string;
  toolsIntro: string;
  tools: Array<{ name: string; description: string }>;
  commandTitle: string;
  commandNote: string;
  command: string;
  copy: string;
  copied: string;
}

export interface SiteContent {
  meta: {
    title: string;
    description: string;
    ogImage: string;
  };
  skipToContent: string;
  nav: {
    features: string;
    performance: string;
    mcp: string;
    github: string;
    download: string;
    openMenu: string;
    closeMenu: string;
    switchLanguage: string;
    switchLanguageShort: string;
    homeLabel: string;
    primaryNavLabel: string;
  };
  hero: {
    eyebrow: string;
    titleLines: [string, string];
    body: string;
    download: string;
    downloadFor: Record<DownloadOS, string>;
    secondary: string;
    meta: string[];
    imageAlt: string;
  };
  features: {
    title: string;
    intro: string;
    items: FeatureStory[];
  };
  whatsNew: {
    eyebrow: string;
    title: string;
    items: ExtraItem[];
  };
  performance: {
    title: string;
    body: string;
    stats: Array<{ value: string; unit: string; label: string }>;
    footnote: string;
  };
  download: DownloadCopy;
  footer: {
    tagline: string;
    columns: FooterColumn[];
    license: string;
  };
  mcp: McpCopy;
}

const SITE = {
  github: GITHUB_URL,
  releases: RELEASES_URL,
  alpha: ALPHA_URL,
  issues: ISSUES_URL,
  privacy: PRIVACY_URL,
  signing: CODE_SIGNING_URL,
};

const zh: SiteContent = {
  meta: {
    title: "Sonar — 所有文件，一个窗口。",
    description:
      "Sonar 是原生文件工作台：把本机、远程主机、云存储、手机和 AI 接进同一个窗口。macOS、Windows、Linux 桌面三端，Android 与 iOS 共享端。",
    ogImage: "/og/zh.png",
  },
  skipToContent: "跳到正文",
  nav: {
    features: "功能",
    performance: "性能",
    mcp: "MCP",
    github: "GitHub",
    download: "下载",
    openMenu: "打开菜单",
    closeMenu: "关闭菜单",
    switchLanguage: "切换到 English",
    switchLanguageShort: "EN",
    homeLabel: "Sonar 首页",
    primaryNavLabel: "主导航",
  },
  hero: {
    eyebrow: "Sonar 1.0 · 原生文件工作台",
    titleLines: ["所有文件，", "一个窗口。"],
    body: "本机、远程主机、云存储和手机，收进同一个原生文件工作台。快、轻，也足够可靠。",
    download: "下载 Sonar",
    downloadFor: {
      macos: "下载 macOS 版",
      windows: "下载 Windows 版",
      linux: "下载 Linux 版",
      android: "下载 Android 版",
      ios: "查看 iOS 版",
    },
    secondary: "看看它有多快",
    meta: ["免费开源 · Apache-2.0", "macOS / Windows / Linux", "Android & iOS 共享端"],
    imageAlt: "Sonar 1.0 主界面：位置与设备侧边栏、文件列表与原生 Markdown 预览",
  },
  features: {
    title: "一个窗口，做完一整件事。",
    intro: "连接、预览、搜索，不必在几个应用之间来回切换。",
    items: [
      {
        index: "01",
        kicker: "连接",
        title: "所有设备与云，一个入口。",
        body: "本机、SSH/SFTP、SMB/WebDAV、Sonar Connect 和对象存储，都收在侧边栏的「位置与设备」里。打开远程文件，和打开本地文件没有区别。",
        tags: ["SSH / SFTP", "SMB / WebDAV", "S3 兼容对象存储", "Sonar Connect"],
        image: "connect",
        alt: "Sonar 的位置与设备侧边栏：远程主机、对象存储与手机共享端",
        caption: "位置与设备：本机、远程主机、云桶和手机共享端，都在同一个侧边栏。",
      },
      {
        index: "02",
        kicker: "预览与编辑",
        title: "看一眼，顺手就改了。",
        body: "Markdown、代码、PDF、Word、Excel、图片和音视频，全部原生渲染。要改两行，不用换软件；四个窗格，也够并排对照。",
        tags: ["原生预览编辑", "四窗格分屏", "压缩包免解压"],
        image: "preview",
        alt: "Sonar 原生 Excel 预览：文件列表与表格网格",
        caption: "原生 Excel 预览：不挂 WebView，也不用来回切换应用。",
      },
      {
        index: "03",
        kicker: "搜索",
        title: "找东西，不用先想在哪。",
        body: "按下 ⌘K / Ctrl+K，名字、路径、内容，甚至另一台设备上的文件，都能直接找到。20 万条路径，9.6 毫秒。",
        tags: ["/ 目录", "? 内容", "@ 主机", "$ 命令"],
        image: "quickjump",
        alt: "Sonar Quick Jump 搜索面板，带 /、#、?、@、$ 前缀",
        caption: "Quick Jump：一个输入框，搜目录、标签、正文、设备和命令。",
      },
    ],
  },
  whatsNew: {
    eyebrow: "Sonar 1.0",
    title: "还多了三件事。",
    items: [
      {
        title: "把云挂成系统磁盘。",
        body: "S3 与 Sonar Connect 设备，在 Finder、资源管理器或终端里像本地磁盘一样读写。",
        linkLabel: "Mount 说明",
        href: MOUNT_DOCS_URL,
        image: "mount",
        alt: "Sonar 磁盘挂载设置",
      },
      {
        title: "让 AI 只读你允许的文件。",
        body: "Claude Code、Codex、Cursor 通过 MCP 访问授权目录；敏感路径永远拦截，每次调用都有审计。",
        linkLabel: "了解 MCP 网关",
        href: routes("zh").mcp,
        image: "mcp",
        alt: "Sonar AI 网关（MCP）权限设置",
      },
      {
        title: "每一步，都能回头。",
        body: "移动、删除、覆盖和传输都写入操作历史，跨会话可查，也能撤销。",
        linkLabel: "查看完整功能",
        href: readmeUrl("zh"),
        image: "history",
        alt: "Sonar 操作历史与撤销抽屉",
      },
    ],
  },
  performance: {
    title: "原生，所以轻快。",
    body: "Go 与 MyGo 直接在 GPU 上绘制界面，不携带 Electron 或 Chromium。",
    stats: [
      { value: "180", unit: "ms", label: "冷启动到首帧" },
      { value: "137", unit: "MiB", label: "启动后内存" },
      { value: "9.6", unit: "ms", label: "20 万路径搜索 p50" },
      { value: "47.9", unit: "MiB", label: "发布单文件" },
    ],
    footnote:
      "测试环境：Apple M1 Pro / 32 GB / macOS 27.3.1 / Go 1.27.4（2026-12-26）。实际表现随机型、文件库规模与运行状态变化。",
  },
  download: {
    eyebrow: "下载",
    title: "下载 Sonar。",
    body: "免费、开源。选一个平台，马上开始。",
    currentLabel: "当前设备",
    tabs: {
      macos: "macOS",
      windows: "Windows",
      linux: "Linux",
      android: "Android",
      ios: "iOS",
    },
    requirements: {
      macos: "macOS 13+ · Mount 需 macOS 26+",
      windows: "Windows 10/11 · Mount 需 WinFsp",
      linux: "GTK 3 · WebKitGTK 4.1 · Mount 需 fuse3",
      android: "Android 13+ · Sonar Connect 只读共享端",
      ios: "iOS 17+ · Sonar Connect 只读共享端（TestFlight）",
    },
    archLabel: "芯片",
    archs: {
      macos: [
        { id: "arm64", label: "Apple Silicon" },
        { id: "x64", label: "Intel" },
      ],
      windows: [
        { id: "x64", label: "x64" },
        { id: "arm64", label: "ARM64" },
      ],
      linux: [
        { id: "x64", label: "x86-64" },
        { id: "arm64", label: "ARM64" },
      ],
    },
    primary: {
      macos: "下载 macOS 版",
      windows: "下载 Windows 版",
      linux: "下载 Linux 版",
      android: "下载 Android APK",
      ios: "通过 TestFlight 分发",
    },
    fileHints: {
      macos: ".dmg 安装包",
      windows: "setup.exe 安装包（推荐）",
      linux: ".tar.gz 压缩包",
      android: ".apk 安装包",
    },
    androidNote: "安装后作为只读共享端，让电脑通过 Sonar Connect 扫码取用手机文件。",
    iosNote: "iOS 版作为 Sonar Connect 只读共享端，通过 TestFlight 分发，暂无公开邀请链接。",
    channelStable: "稳定版",
    channelLatest: "最新构建",
    channelLabel: "发布通道",
    links: {
      all: "全部版本",
      alpha: "Alpha 构建",
    },
    install: {
      title: "安装说明",
      copy: "复制",
      copied: "已复制",
      macCommand:
        "curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash",
      notes: {
        macos:
          "macOS 版使用 Developer ID 签名并经 Apple 公证。首次从旧 ad-hoc 版本升级时，需要重新授权一次完全磁盘访问等系统权限。",
        windows:
          "运行 setup.exe 按向导安装，默认按用户安装、无需管理员权限；需要 WebView2 Runtime。便携版解压后直接运行 sonar.exe。",
        linux:
          "解压后运行 ./install.sh；需要 GTK 3 与 WebKitGTK 4.1（Ubuntu 24.04+ 使用 libgtk-3-0t64）。使用 Mount 还需安装 fuse3。",
        android:
          "下载 APK 安装。Android 端仅作为 Sonar Connect 只读共享端，由桌面端扫码连接。",
        ios: "通过 TestFlight 分发，作为 Sonar Connect 只读共享端；暂无公开邀请链接。",
      },
    },
    unavailable: "暂无此架构构建",
  },
  footer: {
    tagline: "不止 Finder。你的全设备、云与 AI 原生文件工作台。",
    columns: [
      {
        title: "产品",
        links: [
          { label: "功能", href: "#features" },
          { label: "性能", href: "#performance" },
          { label: "下载", href: "#download" },
          { label: "MCP 网关", href: routes("zh").mcp },
        ],
      },
      {
        title: "资源",
        links: [
          { label: "完整功能", href: readmeUrl("zh"), external: true },
          { label: "Mount 说明", href: MOUNT_DOCS_URL, external: true },
          { label: "Alpha 构建", href: SITE.alpha, external: true },
          { label: "更新日志", href: changelogUrl("zh"), external: true },
        ],
      },
      {
        title: "项目",
        links: [
          { label: "GitHub", href: SITE.github, external: true },
          { label: "问题反馈", href: SITE.issues, external: true },
          { label: "隐私政策", href: SITE.privacy, external: true },
          { label: "代码签名", href: SITE.signing, external: true },
        ],
      },
    ],
    license: "Apache-2.0 开源",
  },
  mcp: {
    metaTitle: "Sonar MCP — 只把 AI 该看的文件，给它看。",
    metaDescription:
      "Sonar MCP 把本机、SSH、SMB、WebDAV、对象存储、Sonar Connect 与手机共享端，变成 AI 客户端可控的文件工具面。默认关闭、默认只读，敏感路径永远拦截，调用写入本地审计。",
    eyebrow: "Sonar MCP · AI 文件网关",
    title: "只把 AI 该看的文件，给它看。",
    body: "Sonar MCP 把本机、SSH、SMB、WebDAV、对象存储、Sonar Connect 与手机共享端，变成 AI 客户端可控的文件工具面。默认关闭，开启后默认只读；敏感路径永远拦截，每次调用都写入本地审计。",
    docsCta: "查看配置说明",
    clientsLabel: "已支持",
    clients: ["Claude Code", "Codex CLI", "Cursor", "Claude Desktop"],
    imageAlt: "Sonar 设置中的 AI 网关（MCP）权限页：已授权目录与客户端",
    stepsTitle: "三步接入",
    stepsIntro: "从打开开关到第一次提问，只需要几分钟。",
    steps: [
      {
        title: "打开设置 → AI 网关（MCP）",
        body: "启用网关，按设备选择允许访问的文件夹。默认不开放整个用户目录。",
      },
      {
        title: "配置 AI 客户端",
        body: "内置 Claude Code、Codex CLI、Cursor 与 Claude Desktop 的配置写入与命令复制。",
      },
      {
        title: "在客户端里直接提问",
        body: "AI 通过标准 MCP 搜索、列出并读取已授权文件；结果可暂存到暂存区。",
      },
    ],
    securityTitle: "安全模型",
    securityIntro: "不是把整个硬盘交给 AI。",
    security: [
      {
        title: "默认最小权限",
        body: "默认关闭，开启后只读；按设备和目录逐项授权。",
      },
      {
        title: "敏感路径硬编码拦截",
        body: "~/.ssh、云凭据、钥匙串、浏览器密码库、.env 与私钥永远不可豁免。",
      },
      {
        title: "仅本机通信",
        body: "Unix Socket / Windows Named Pipe；可选 Streamable HTTP 只绑定回环，并校验 Host、Origin 与 Bearer Token。",
      },
      {
        title: "完整本地审计",
        body: "允许与拒绝的调用都写入 operation_logs，可在设置页筛选并查看拒绝原因。",
      },
      {
        title: "预算化读取",
        body: "文本、表格、PDF、图片按字节、行数、页数和分辨率截断；iCloud 仅云端文件不会被静默下载。",
      },
      {
        title: "多格式只读",
        body: "文本、代码、Word、Excel、CSV、PDF、图片、压缩包成员与微信 .dat 资源。",
      },
    ],
    toolsTitle: "MCP 工具面",
    toolsIntro: "只暴露六个受控工具，覆盖找、看、读与暂存。",
    tools: [
      { name: "sonar_list_hosts", description: "列出已授权设备" },
      { name: "sonar_search", description: "搜索授权目录" },
      { name: "sonar_list_dir", description: "浏览目录" },
      { name: "sonar_stat", description: "查看文件元数据" },
      { name: "sonar_read_file", description: "按预算只读文件内容" },
      { name: "sonar_space_stage", description: "暂存引用到暂存区" },
    ],
    commandTitle: "手动启动",
    commandNote: "--when-closed 可选 launch、headless 或 error。",
    command: "sonar mcp --when-closed=launch",
    copy: "复制命令",
    copied: "已复制",
  },
};

const en: SiteContent = {
  meta: {
    title: "Sonar — Every file. One window.",
    description:
      "Sonar is a native file workspace that brings local files, remote hosts, cloud storage, your phone, and AI into one window. Desktop apps for macOS, Windows, and Linux; read-only companions for Android and iOS.",
    ogImage: "/og/en.png",
  },
  skipToContent: "Skip to content",
  nav: {
    features: "Features",
    performance: "Performance",
    mcp: "MCP",
    github: "GitHub",
    download: "Download",
    openMenu: "Open menu",
    closeMenu: "Close menu",
    switchLanguage: "切换到中文",
    switchLanguageShort: "中文",
    homeLabel: "Sonar home",
    primaryNavLabel: "Primary navigation",
  },
  hero: {
    eyebrow: "Sonar 1.0 · Native file workspace",
    titleLines: ["Every file.", "One window."],
    body: "Local files, remote hosts, cloud storage, and your phone—together in one native workspace. Fast, light, and built to be trusted.",
    download: "Download Sonar",
    downloadFor: {
      macos: "Download for macOS",
      windows: "Download for Windows",
      linux: "Download for Linux",
      android: "Download for Android",
      ios: "View iOS options",
    },
    secondary: "See how fast it is",
    meta: ["Free & open source · Apache-2.0", "macOS / Windows / Linux", "Android & iOS companions"],
    imageAlt:
      "Sonar 1.0 main window with Locations & Devices sidebar, file list, and native Markdown preview",
  },
  features: {
    title: "One window. The whole job done.",
    intro: "Connect, preview, and search without hopping between apps.",
    items: [
      {
        index: "01",
        kicker: "Connect",
        title: "Every device and cloud. One place.",
        body: "Local folders, SSH/SFTP, SMB/WebDAV, Sonar Connect, and object storage all live under Locations & Devices. Opening a remote file feels no different from opening a local one.",
        tags: ["SSH / SFTP", "SMB / WebDAV", "S3-compatible storage", "Sonar Connect"],
        image: "connect",
        alt: "Sonar's Locations & Devices sidebar with remote hosts, object storage, and phone companions",
        caption:
          "Locations & Devices: local folders, remote hosts, cloud buckets, and phones in one sidebar.",
      },
      {
        index: "02",
        kicker: "Preview & edit",
        title: "Take a look. Make the edit.",
        body: "Markdown, code, PDF, Word, Excel, images, audio, and video are all rendered natively. Change two lines without opening another app, and compare up to four panes side by side.",
        tags: ["Native preview & edit", "Four-pane split", "Open archives in place"],
        image: "preview",
        alt: "Sonar native Excel preview with file list and spreadsheet grid",
        caption: "Native Excel preview: no embedded WebView, no app switching.",
      },
      {
        index: "03",
        kicker: "Search",
        title: "Find it without remembering where it lives.",
        body: "Press ⌘K / Ctrl+K to search names, paths, contents—even files on another device. 200,000 paths, found in 9.6 milliseconds.",
        tags: ["/ Folders", "? Contents", "@ Hosts", "$ Commands"],
        image: "quickjump",
        alt: "Sonar Quick Jump search panel with /, #, ?, @, and $ prefixes",
        caption: "Quick Jump: one field for folders, tags, contents, devices, and commands.",
      },
    ],
  },
  whatsNew: {
    eyebrow: "Sonar 1.0",
    title: "And three more things.",
    items: [
      {
        title: "Mount the cloud as a real disk.",
        body: "S3 and Sonar Connect devices read and write like local disks in Finder, Explorer, or your terminal.",
        linkLabel: "Mount guide",
        href: MOUNT_DOCS_URL,
        image: "mount",
        alt: "Sonar disk mount settings",
      },
      {
        title: "Let AI read only what you allow.",
        body: "Claude Code, Codex, and Cursor reach approved folders over MCP. Sensitive paths are always blocked, and every call is audited.",
        linkLabel: "Explore the MCP gateway",
        href: routes("en").mcp,
        image: "mcp",
        alt: "Sonar AI Gateway (MCP) permission settings",
      },
      {
        title: "Every step can be undone.",
        body: "Moves, deletes, overwrites, and transfers land in operation history—searchable across sessions and reversible.",
        linkLabel: "See everything Sonar does",
        href: readmeUrl("en"),
        image: "history",
        alt: "Sonar operation history with an undo drawer",
      },
    ],
  },
  performance: {
    title: "Native. So it's fast.",
    body: "Go and MyGo draw the interface directly on the GPU—no Electron, no Chromium.",
    stats: [
      { value: "180", unit: "ms", label: "Cold start to first frame" },
      { value: "137", unit: "MiB", label: "Idle memory after launch" },
      { value: "9.6", unit: "ms", label: "200k-path search, p50" },
      { value: "47.9", unit: "MiB", label: "Single release binary" },
    ],
    footnote:
      "Tested on Apple M1 Pro / 32 GB / macOS 27.3.1 / Go 1.27.4 (2026-12-26). Actual results vary by machine, library size, and system state.",
  },
  download: {
    eyebrow: "Download",
    title: "Download Sonar.",
    body: "Free and open source. Pick a platform and go.",
    currentLabel: "This device",
    tabs: {
      macos: "macOS",
      windows: "Windows",
      linux: "Linux",
      android: "Android",
      ios: "iOS",
    },
    requirements: {
      macos: "macOS 13+ · Mount requires macOS 26+",
      windows: "Windows 10/11 · Mount requires WinFsp",
      linux: "GTK 3 · WebKitGTK 4.1 · Mount requires fuse3",
      android: "Android 13+ · read-only Sonar Connect companion",
      ios: "iOS 17+ · read-only Sonar Connect companion (TestFlight)",
    },
    archLabel: "Chip",
    archs: {
      macos: [
        { id: "arm64", label: "Apple Silicon" },
        { id: "x64", label: "Intel" },
      ],
      windows: [
        { id: "x64", label: "x64" },
        { id: "arm64", label: "ARM64" },
      ],
      linux: [
        { id: "x64", label: "x86-64" },
        { id: "arm64", label: "ARM64" },
      ],
    },
    primary: {
      macos: "Download for macOS",
      windows: "Download for Windows",
      linux: "Download for Linux",
      android: "Download Android APK",
      ios: "Distributed via TestFlight",
    },
    fileHints: {
      macos: ".dmg installer",
      windows: "setup.exe installer (recommended)",
      linux: ".tar.gz archive",
      android: ".apk package",
    },
    androidNote:
      "Installs as a read-only companion. Scan from your desktop over Sonar Connect to reach files on your phone.",
    iosNote:
      "The iOS app is a read-only Sonar Connect companion, distributed through TestFlight. There is no public invite link yet.",
    channelStable: "Stable",
    channelLatest: "Latest build",
    channelLabel: "Release channel",
    links: {
      all: "All releases",
      alpha: "Alpha builds",
    },
    install: {
      title: "Install notes",
      copy: "Copy",
      copied: "Copied",
      macCommand:
        "curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash",
      notes: {
        macos:
          "macOS builds are signed with a Developer ID and notarized by Apple. When upgrading from an older ad-hoc build, grant Full Disk Access and other permissions once more.",
        windows:
          "Run setup.exe and follow the wizard. It installs per-user without admin rights and checks for WebView2 Runtime. The portable .zip runs sonar.exe directly.",
        linux:
          "Extract and run ./install.sh. GTK 3 and WebKitGTK 4.1 are required (Ubuntu 24.04+ uses libgtk-3-0t64). Mount also needs fuse3.",
        android:
          "Install the APK. Android is a read-only Sonar Connect companion, paired by scanning a code from your desktop.",
        ios: "Distributed through TestFlight as a read-only Sonar Connect companion. There is no public invite link yet.",
      },
    },
    unavailable: "No build for this architecture yet",
  },
  footer: {
    tagline: "Beyond Finder. A native file workspace for every device, cloud, and AI.",
    columns: [
      {
        title: "Product",
        links: [
          { label: "Features", href: "#features" },
          { label: "Performance", href: "#performance" },
          { label: "Download", href: "#download" },
          { label: "MCP gateway", href: routes("en").mcp },
        ],
      },
      {
        title: "Resources",
        links: [
          { label: "Full feature list", href: readmeUrl("en"), external: true },
          { label: "Mount guide", href: MOUNT_DOCS_URL, external: true },
          { label: "Alpha builds", href: SITE.alpha, external: true },
          { label: "Changelog", href: changelogUrl("en"), external: true },
        ],
      },
      {
        title: "Project",
        links: [
          { label: "GitHub", href: SITE.github, external: true },
          { label: "Issues", href: SITE.issues, external: true },
          { label: "Privacy", href: SITE.privacy, external: true },
          { label: "Code signing", href: SITE.signing, external: true },
        ],
      },
    ],
    license: "Apache-2.0 licensed",
  },
  mcp: {
    metaTitle: "Sonar MCP — Let AI read only what you allow.",
    metaDescription:
      "Sonar MCP turns local files, SSH, SMB, WebDAV, object storage, Sonar Connect, and phone companions into a guarded file tool surface for AI clients. Off by default, read-only when enabled, sensitive paths always blocked, every call audited locally.",
    eyebrow: "Sonar MCP · AI file gateway",
    title: "Let AI read only what you allow.",
    body: "Sonar MCP turns local files, SSH, SMB, WebDAV, object storage, Sonar Connect, and phone companions into a guarded file tool surface for AI clients. Off by default and read-only when enabled, with sensitive paths always blocked and every call written to a local audit log.",
    docsCta: "Read the setup guide",
    clientsLabel: "Works with",
    clients: ["Claude Code", "Codex CLI", "Cursor", "Claude Desktop"],
    imageAlt:
      "Sonar's AI Gateway (MCP) permissions page with approved folders and connected clients",
    stepsTitle: "Connect in three steps",
    stepsIntro: "From flipping the switch to your first question takes a few minutes.",
    steps: [
      {
        title: "Open Settings → AI Gateway (MCP)",
        body: "Enable the gateway and choose the folders each device may expose. Your home folder is never shared by default.",
      },
      {
        title: "Configure your AI client",
        body: "Built-in setup for Claude Code, Codex CLI, Cursor, and Claude Desktop writes config or copies the command.",
      },
      {
        title: "Ask from your client",
        body: "AI clients search, list, and read approved files over standard MCP; results can be staged in the Staging Area.",
      },
    ],
    securityTitle: "Security model",
    securityIntro: "This is not handing your drive to an AI.",
    security: [
      {
        title: "Least privilege by default",
        body: "Off by default and read-only when enabled, with per-device and per-folder approvals.",
      },
      {
        title: "Hardcoded sensitive-path denylist",
        body: "~/.ssh, cloud credentials, keychains, browser secrets, .env, and private keys can never be exempted.",
      },
      {
        title: "Local-only transport",
        body: "Unix socket or Windows Named Pipe. Optional Streamable HTTP binds loopback only and validates Host, Origin, and Bearer Token.",
      },
      {
        title: "Full local audit",
        body: "Allowed and denied calls both land in operation_logs, filterable in Settings with denial reasons.",
      },
      {
        title: "Budgeted reads",
        body: "Text, tables, PDFs, and images are capped by bytes, lines, pages, and resolution; CloudOnly iCloud files are never silently downloaded.",
      },
      {
        title: "Read-only, many formats",
        body: "Text, code, Word, Excel, CSV, PDF, images, archive members, and WeChat .dat resources.",
      },
    ],
    toolsTitle: "MCP tool surface",
    toolsIntro: "Just six guarded tools for finding, inspecting, reading, and staging.",
    tools: [
      { name: "sonar_list_hosts", description: "List authorized devices" },
      { name: "sonar_search", description: "Search approved folders" },
      { name: "sonar_list_dir", description: "Browse a directory" },
      { name: "sonar_stat", description: "Inspect file metadata" },
      { name: "sonar_read_file", description: "Read file content within budgets" },
      { name: "sonar_space_stage", description: "Stage references in the Staging Area" },
    ],
    commandTitle: "Run manually",
    commandNote: "--when-closed accepts launch, headless, or error.",
    command: "sonar mcp --when-closed=launch",
    copy: "Copy command",
    copied: "Copied",
  },
};

const CONTENT: Record<Lang, SiteContent> = { zh, en };

export function getContent(lang: Lang): SiteContent {
  return CONTENT[lang];
}
