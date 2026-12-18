import type { AssetKey, Lang } from './assets';

export interface InstallTab {
  id: string;
  label: string;
  langBadge: string;
  command: string;
  note: string;
}

export interface FeatureMedia {
  asset: AssetKey;
  alt: string;
}

export interface FeatureMetric {
  value: string;
  label: string;
}

export interface FeatureItem {
  id: string;
  eyebrow: string;
  title: string;
  description: string;
  bullets?: string[];
  chips?: string[];
  media?: FeatureMedia[];
  metrics?: FeatureMetric[];
  footnote?: string;
}

export interface SiteContent {
  metaTitle: string;
  nav: {
    features: string;
    performance: string;
    install: string;
    docs: string;
    releases: string;
    alpha: string;
    quickJumpLabel: string;
    langToggle: string;
    themeToLight: string;
    themeToDark: string;
  };
  hero: {
    eyebrowPrefix: string;
    eyebrowText: string;
    title: string;
    subtitle: string;
    primaryCta: string;
    secondaryCta: string;
    releaseHint: string;
    installTabs: InstallTab[];
    copyLabel: string;
    copiedLabel: string;
    previewTabs: Array<{
      id: 'workspace' | 'platforms' | 'search';
      label: string;
      caption: string;
      asset: AssetKey;
    }>;
    zoomHint: string;
    captureBadge: string;
  };
  trustStrip: {
    title: string;
    items: Array<{
      label: string;
      sub: string;
    }>;
  };
  featuresSection: {
    title: string;
    subtitle: string;
    items: FeatureItem[];
  };
  installSection: {
    title: string;
    subtitle: string;
    cards: Array<{
      title: string;
      badge: string;
      command?: string;
      description: string;
    }>;
    releasesNote: string;
    releasesLinkText: string;
    macosNote: string;
  };
  openSourceSection: {
    title: string;
    subtitle: string;
    primaryCta: string;
    secondaryCta: string;
  };
  bottomCta: {
    title: string;
    subtitle: string;
    primaryCta: string;
    secondaryCta: string;
  };
  footer: {
    tagline: string;
    columns: Array<{
      title: string;
      links: Array<{
        label: string;
        href: string;
        external?: boolean;
      }>;
    }>;
    copyright: string;
  };
  palette: {
    placeholder: string;
    sectionJump: string;
    sectionAction: string;
    footerHint: string;
    noResults: string;
    actions: {
      copyMac: string;
      copyWindows: string;
      copyLinux: string;
      toggleLang: string;
      toggleTheme: string;
      openGithub: string;
      openReleases: string;
    };
  };
}

export const contentByLang: Record<Lang, SiteContent> = {
  zh: {
    metaTitle: 'Sonar | 一个入口，管理所有设备 · 跨平台文件管理器',
    nav: {
      features: '特色功能',
      performance: '性能实测',
      install: '安装下载',
      docs: '文档',
      releases: 'Releases',
      alpha: 'Alpha 构建',
      quickJumpLabel: 'Quick Jump',
      langToggle: 'EN',
      themeToLight: '切换到浅色模式',
      themeToDark: '切换到暗色模式',
    },
    hero: {
      eyebrowPrefix: 'Build with',
      eyebrowText: 'Go + MyGo · Native GPU UI',
      title: '一个入口，管理所有设备',
      subtitle:
        '面向 macOS、Windows 与 Linux 的跨平台文件管理器。原生 GPU 界面、全局快搜、多格式预览，以及远程设备与多云对象存储，都在同一个窗口里。',
      primaryCta: '立即安装',
      secondaryCta: 'View on GitHub',
      releaseHint:
        '正式版发布于 GitHub Releases（macOS .dmg/.zip、Windows .zip、Linux .tar.gz、Android 签名 APK）；功能分支测试版见 Alpha 构建。',
      copyLabel: '复制',
      copiedLabel: '已复制',
      installTabs: [
        {
          id: 'macos',
          label: 'macOS',
          langBadge: 'bash',
          command: 'curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash',
          note: '自动识别 Apple Silicon / Intel，拉取最新正式版并安装到 Applications。',
        },
        {
          id: 'windows',
          label: 'Windows',
          langBadge: 'powershell',
          command: 'sonar.exe',
          note: '从 Releases 下载便携版 .zip，解压后运行 sonar.exe（需要 WebView2 Runtime）。',
        },
        {
          id: 'linux',
          label: 'Linux',
          langBadge: 'bash',
          command: './install.sh --with-daemon',
          note: '解压 tar.gz 后执行安装脚本；--with-daemon 可启用 systemd --user 守护进程。',
        },
        {
          id: 'go',
          label: 'Go 编译',
          langBadge: 'bash',
          command: 'CGO_ENABLED=0 go build -o bin/sonar ./cmd/sonar',
          note: '纯 Go 零 CGO，单个可执行文件约 35 MB，不携带 Electron 或 Chromium。',
        },
      ],
      previewTabs: [
        {
          id: 'workspace',
          label: '主界面',
          caption: '网格浏览与原生图片预览，简洁统一的深色界面',
          asset: 'hero',
        },
        {
          id: 'platforms',
          label: '三端界面',
          caption: 'macOS、Windows 与 Linux 上真实运行的同一套界面',
          asset: 'platforms',
        },
        {
          id: 'search',
          label: '全局快搜',
          caption: '带 / # ? @ 前缀的全局搜索与直达',
          asset: 'search',
        },
      ],
      zoomHint: '点击放大查看',
      captureBadge: '真实实拍',
    },
    trustStrip: {
      title: 'Windows、macOS、Linux 共用一个窗口；Android 作为 Sonar Connect 共享端接入',
      items: [
        { label: 'Windows', sub: '10 / 11 · WebView2' },
        { label: 'macOS', sub: 'arm64 / amd64' },
        { label: 'Linux', sub: 'GTK 3 + WebKitGTK 4.1' },
        { label: 'MyGo GPU', sub: '原生界面 · 无 Electron' },
        { label: 'Pure Go', sub: 'CGO_ENABLED=0' },
        { label: 'SSH / SFTP', sub: '零部署远程连接' },
        { label: 'Sonar Connect', sub: '一次性 URL / 二维码' },
        { label: 'Object Storage', sub: 'S3 · R2 · OSS · COS · Kodo · TOS' },
      ],
    },
    featuresSection: {
      title: '八个亮点，一个窗口',
      subtitle:
        '简洁的多端界面、全局搜索、多格式预览、多设备与对象存储、Git Project 模式、暂存空间、Finder 原生标签，以及基于 MyGo 的性能与内存。',
      items: [
        {
          id: 'platforms',
          eyebrow: '01 · UI',
          title: '简洁美观，多端交互统一',
          description:
            'macOS、Windows 与 Linux 共用同一套 MyGo 原生界面：侧边栏、列表 / 网格 / 树形视图、多标签与分栏、可编辑面包屑地址栏和右侧预览区保持一致的交互与快捷键。',
          media: [
            { asset: 'platforms', alt: 'Sonar 在 macOS、Windows 与 Linux 上的界面' },
          ],
        },
        {
          id: 'search',
          eyebrow: '02 · SEARCH',
          title: '全局搜索，一个快捷键直达',
          description:
            '`Cmd/Ctrl+K` 打开全局快搜：macOS 复用 Spotlight，Windows 复用 Windows Search，Linux、SSH 与 S3 支持当前目录及子目录搜索。输入 `/` 只搜目录，`#` 按 Finder 标签筛选，`?` 搜文件正文，`@主机` 搜已配对设备（`@all` 联邦搜索）。',
          chips: ['/ Dirs', '# Tags', '? Content', '@ Host'],
          media: [{ asset: 'search', alt: '带 / # ? @ 前缀的全局快搜演示' }],
        },
        {
          id: 'preview',
          eyebrow: '03 · PREVIEW',
          title: '丰富的多格式预览',
          description:
            '右侧预览区内置代码、Markdown、图片 / 音视频、PDF、表格（CSV/TSV/Excel）、JSON 与压缩包预览；列表视图支持多栏展开浏览文件夹与压缩包内容，并可通过 `~/.config/sonar/plugins/` 第三方插件或 `config.toml` 中的 CLI 适配器扩展。',
          chips: ['Code', 'Markdown', 'Image / Audio / Video', 'PDF', 'CSV / TSV / Excel', 'JSON', 'Archive'],
          media: [{ asset: 'preview', alt: '在 Markdown、代码、表格、PDF、压缩包与视频预览间切换' }],
        },
        {
          id: 'devices',
          eyebrow: '04 · DEVICES',
          title: '一个入口，管理多种设备',
          description: '把本机、远程终端和对象存储都放进左上角的设备选择器里，像浏览本地文件夹一样切换和预览。',
          bullets: [
            '远程终端：SSH/SFTP 零部署，或通过 Sonar Connect 一次性 URL/二维码中转连接其他 Windows、macOS、Linux 设备；Android 仅作为共享端。',
            '对象存储：AWS S3、Cloudflare R2、阿里云 OSS、腾讯云 COS、七牛云 Kodo、火山引擎 TOS，以及 MinIO/Ceph 等 S3 兼容端点。',
          ],
          media: [
            { asset: 'devices', alt: '切换到远程 SSH 设备并浏览文件' },
            { asset: 'storagePresets', alt: '对象存储服务商预设' },
            { asset: 'storageBrowse', alt: '浏览并预览 S3 桶中的文件' },
          ],
        },
        {
          id: 'git',
          eyebrow: '05 · GIT PROJECT',
          title: 'Git Project 模式',
          description:
            '打开包含 `.git` 的目录会自动进入 Git Project 模式：树形视图、隐藏文件与预览区自动就绪，工具栏显示分支和工作树胶囊，可切换或新建分支 / worktree，并一眼看出仓库状态。',
          media: [{ asset: 'git', alt: 'Git Project 模式与分支、工作树弹层' }],
        },
        {
          id: 'space',
          eyebrow: '06 · SONAR SPACE',
          title: '暂存空间',
          description:
            '跨主机暂存区：把本机、远程主机和对象存储中的文件先收集到一起，按 5 分钟时间窗分组，单条 7 天后自动过期；支持批量复制、剪切、移动、发送、压缩到暂存空间（ZIP / TAR / TAR.GZ / TAR.XZ / TAR.ZST）和移出。macOS 刘海或顶部胶囊会显示待处理提醒。',
          media: [{ asset: 'space', alt: '将文件加入暂存空间并原地压缩' }],
        },
        {
          id: 'tags',
          eyebrow: '07 · FINDER TAGS',
          title: 'Finder 原生标签',
          description:
            '在 macOS 上直接读写文件已有的 Finder 原生标签。侧边栏按标签聚合浏览，支持分页、排序、过滤与拖拽编辑；在「更多 → 设置 Finder 标签」中可多选批量勾选、新建标签并选择颜色。目标主机不支持标签时界面会隐藏标签列，并提示标签不会随跨主机操作复制。',
          media: [{ asset: 'tags', alt: '带原生标签颜色的 Finder 标签编辑器' }],
        },
        {
          id: 'performance',
          eyebrow: '08 · MYGO',
          title: '基于 MyGo 的性能与内存',
          description:
            '桌面界面由 Go 与 MyGo 直接进行原生 GPU 绘制，不携带 Electron，也不打包 Chromium；仅富媒体预览按需挂载并复用同一个 WebView。应用默认以 `CGO_ENABLED=0` 构建为单个可执行文件。',
          metrics: [
            { value: '148 ms', label: '冷启动到首帧（3 次中位数）' },
            { value: '~274 MiB', label: '启动后空闲 RSS（5 秒）' },
            { value: '9.1 / 9.5 ms', label: '20 万路径搜索 p50 / p95' },
            { value: '34.7 MiB', label: '发布单文件体积（CGO=0）' },
          ],
          footnote:
            '实测环境：Apple M1 Pro / 32 GB / macOS 26.5.1；数据基于演示素材库实测，实际表现会随机器、文件库规模与运行状态变化。',
        },
      ],
    },
    installSection: {
      title: '快速安装与运行',
      subtitle:
        '支持 macOS、Windows、Linux 与 Android（共享端），也可以从源码纯 Go 零 CGO 构建。',
      cards: [
        {
          title: 'macOS 一键安装（推荐）',
          badge: 'Apple Silicon / Intel',
          command: 'curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash',
          description:
            '自动识别架构、拉取最新正式版并安装到 Applications，避免浏览器下载触发 Gatekeeper 隔离。',
        },
        {
          title: 'Windows 便携版',
          badge: 'Windows 10 / 11 · WebView2',
          command: 'sonar.exe',
          description:
            '从 Releases 下载便携版 .zip，解压后运行 sonar.exe；如系统缺少 WebView2 Runtime，请先安装 Microsoft Edge WebView2 Runtime。',
        },
        {
          title: 'Linux 安装包与守护进程',
          badge: 'amd64 / arm64 · GTK 3 + WebKitGTK 4.1',
          command: './install.sh --with-daemon',
          description:
            '从 Releases 下载 tar.gz 解压后执行安装脚本；加 --with-daemon 可同时启用 systemd --user 后台服务。',
        },
        {
          title: 'Android 共享端',
          badge: 'Android 13+ · Share-only',
          description:
            '从 Releases / Alpha 下载页获取签名 APK。Android 仅作为 Sonar Connect 共享端：授权手机目录供电脑访问，不能浏览手机本地文件或连接其他设备。',
        },
      ],
      releasesNote: '需要直接下载 .dmg、.zip、.tar.gz 或 .apk？前往',
      releasesLinkText: 'GitHub Releases 查看全部正式版产物',
      macosNote:
        '若通过浏览器手动下载 macOS ad-hoc 签名版被拦截，可执行一次 xattr -cr /Applications/Sonar.app；需要长期固定完全磁盘访问权限可使用仓库内的本机固定签名构建脚本。',
    },
    openSourceSection: {
      title: '开放源码，持续演进',
      subtitle:
        'Sonar 在 GitHub 公开开发，所有测试、跨平台打包、Alpha 构建与更新日志均由自动化流水线公开构建。欢迎提交 Issue、体验 Alpha 构建或参与贡献。',
      primaryCta: '查看 GitHub 仓库',
      secondaryCta: '提交 Issue / 反馈',
    },
    bottomCta: {
      title: '准备好在同一个窗口里管理所有设备了吗？',
      subtitle: '一个约 35 MB 的纯 Go 原生应用，让搜索、预览、远程连接与多设备文件管理回到应有的速度。',
      primaryCta: '立即安装 Sonar',
      secondaryCta: '阅读架构文档',
    },
    footer: {
      tagline: '一个入口，管理所有设备的跨平台文件管理器 · Go + MyGo',
      columns: [
        {
          title: '产品',
          links: [
            { label: '特色功能', href: '#features' },
            { label: '性能实测', href: '#performance' },
            { label: '安装下载', href: '#install' },
          ],
        },
        {
          title: '文档',
          links: [
            { label: 'README 说明', href: 'https://github.com/11ucas/Sonar/blob/main/README.md', external: true },
            { label: '远程设备与对象存储', href: 'https://github.com/11ucas/Sonar/blob/main/docs/remote-hosts.md', external: true },
            { label: '配置说明', href: 'https://github.com/11ucas/Sonar/blob/main/docs/configuration.md', external: true },
            { label: '系统架构设计', href: 'https://github.com/11ucas/Sonar/blob/main/docs/architecture.md', external: true },
            { label: 'UI 设计规范', href: 'https://github.com/11ucas/Sonar/blob/main/docs/ui-design.md', external: true },
          ],
        },
        {
          title: '版本与社区',
          links: [
            { label: 'GitHub 仓库', href: 'https://github.com/11ucas/Sonar', external: true },
            { label: 'GitHub Releases', href: 'https://github.com/11ucas/Sonar/releases', external: true },
            { label: 'Alpha 构建', href: 'https://mysonar.app/alpha/', external: true },
            { label: 'Issues 反馈', href: 'https://github.com/11ucas/Sonar/issues', external: true },
            { label: 'MyGo UI 引擎', href: 'https://mygo.run/zh', external: true },
          ],
        },
      ],
      copyright: 'Sonar · Built with Go & MyGo · Open Source on GitHub (11ucas/Sonar)',
    },
    palette: {
      placeholder: '输入命令或跳转区块（如 features、performance、install、theme、en）...',
      sectionJump: '页面跳转',
      sectionAction: '快捷操作',
      footerHint: '↑↓ 选择 · ↵ 执行 · Esc 关闭',
      noResults: '没有匹配的命令或区块',
      actions: {
        copyMac: '复制 macOS 一键安装命令',
        copyWindows: '复制 Windows 启动命令',
        copyLinux: '复制 Linux 安装命令',
        toggleLang: '切换界面语言为 English',
        toggleTheme: '切换深色 / 浅色外观',
        openGithub: '打开 GitHub 仓库 (11ucas/Sonar)',
        openReleases: '打开 GitHub Releases 下载页',
      },
    },
  },
  en: {
    metaTitle: 'Sonar | One Entry Point for Every Device · Cross-Platform File Manager',
    nav: {
      features: 'Features',
      performance: 'Performance',
      install: 'Install',
      docs: 'Docs',
      releases: 'Releases',
      alpha: 'Alpha builds',
      quickJumpLabel: 'Quick Jump',
      langToggle: '中文',
      themeToLight: 'Switch to Light theme',
      themeToDark: 'Switch to Dark theme',
    },
    hero: {
      eyebrowPrefix: 'Built with',
      eyebrowText: 'Go + MyGo · Native GPU UI',
      title: 'One entry point for every device',
      subtitle:
        'A cross-platform file manager for macOS, Windows and Linux. Native GPU interface, global search, rich previews, remote devices and multi-cloud object storage — all in one window.',
      primaryCta: 'Get Started',
      secondaryCta: 'View on GitHub',
      releaseHint:
        'Stable builds are on GitHub Releases (macOS .dmg/.zip, Windows .zip, Linux .tar.gz, signed Android APK); feature-branch builds are on the Alpha page.',
      copyLabel: 'Copy',
      copiedLabel: 'Copied',
      installTabs: [
        {
          id: 'macos',
          label: 'macOS',
          langBadge: 'bash',
          command: 'curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash',
          note: 'Auto-detects Apple Silicon / Intel, fetches the latest stable release and installs it to Applications.',
        },
        {
          id: 'windows',
          label: 'Windows',
          langBadge: 'powershell',
          command: 'sonar.exe',
          note: 'Download the portable .zip from Releases, extract and run sonar.exe (requires WebView2 Runtime).',
        },
        {
          id: 'linux',
          label: 'Linux',
          langBadge: 'bash',
          command: './install.sh --with-daemon',
          note: 'Extract the tar.gz and run the install script; --with-daemon also enables a systemd --user service.',
        },
        {
          id: 'go',
          label: 'Go Build',
          langBadge: 'bash',
          command: 'CGO_ENABLED=0 go build -o bin/sonar ./cmd/sonar',
          note: 'Pure-Go zero-CGO build producing a single ~35 MB binary with no Electron or Chromium.',
        },
      ],
      previewTabs: [
        {
          id: 'workspace',
          label: 'Workspace',
          caption: 'Grid browsing with native image preview in a calm, unified dark interface',
          asset: 'hero',
        },
        {
          id: 'platforms',
          label: '3 Platforms',
          caption: 'The same interface running on macOS, Windows and Linux',
          asset: 'platforms',
        },
        {
          id: 'search',
          label: 'Quick Jump',
          caption: 'Global search with / # ? @ prefixes',
          asset: 'search',
        },
      ],
      zoomHint: 'Click to zoom',
      captureBadge: 'Real capture',
    },
    trustStrip: {
      title: 'One window for Windows, macOS and Linux; Android joins as a Sonar Connect share endpoint',
      items: [
        { label: 'Windows', sub: '10 / 11 · WebView2' },
        { label: 'macOS', sub: 'arm64 / amd64' },
        { label: 'Linux', sub: 'GTK 3 + WebKitGTK 4.1' },
        { label: 'MyGo GPU', sub: 'Native UI · No Electron' },
        { label: 'Pure Go', sub: 'CGO_ENABLED=0' },
        { label: 'SSH / SFTP', sub: 'Zero-deploy remote' },
        { label: 'Sonar Connect', sub: 'One-time URL / QR' },
        { label: 'Object Storage', sub: 'S3 · R2 · OSS · COS · Kodo · TOS' },
      ],
    },
    featuresSection: {
      title: 'Eight highlights, one window',
      subtitle:
        'One consistent cross-platform interface, global search, rich previews, remote devices and object storage, Git Project mode, Sonar Space, native Finder tags, and MyGo-powered speed and memory.',
      items: [
        {
          id: 'platforms',
          eyebrow: '01 · UI',
          title: 'Calm, consistent, cross-platform',
          description:
            'macOS, Windows and Linux share one MyGo-native interface: sidebar, list / grid / tree views, tabs and split panes, editable breadcrumbs and the preview pane behave the same way everywhere.',
          media: [
            { asset: 'platforms', alt: 'Sonar running on macOS, Windows and Linux' },
          ],
        },
        {
          id: 'search',
          eyebrow: '02 · SEARCH',
          title: 'Global search that understands prefixes',
          description:
            'Open Quick Jump with `Cmd/Ctrl+K`. macOS uses Spotlight and Windows uses Windows Search; Linux, SSH and S3 search the current folder and its subfolders. Use `/` for folders, `#` for Finder tags, `?` for file contents and `@host` for paired devices (`@all` for federated search).',
          chips: ['/ Dirs', '# Tags', '? Content', '@ Host'],
          media: [{ asset: 'search', alt: 'Global Quick Jump search with / # ? @ prefixes' }],
        },
        {
          id: 'preview',
          eyebrow: '03 · PREVIEW',
          title: 'Rich previews for many formats',
          description:
            'Preview code, Markdown, images, audio and video, PDF, tables (CSV/TSV/Excel), JSON and archives in the right pane. List view also expands folders and archives in place in multiple columns, and formats can be extended with plugins in `~/.config/sonar/plugins/` or CLI adapters in `config.toml`.',
          chips: ['Code', 'Markdown', 'Image / Audio / Video', 'PDF', 'CSV / TSV / Excel', 'JSON', 'Archive'],
          media: [{ asset: 'preview', alt: 'Switching between Markdown, code, table, PDF, archive and video previews' }],
        },
        {
          id: 'devices',
          eyebrow: '04 · DEVICES',
          title: 'One entry point for every device',
          description: 'Your local machine, remote computers and object storage all live in the top-left device picker — switch and preview files as naturally as a local folder.',
          bullets: [
            'Remote computers: zero-install SSH/SFTP, or Sonar Connect one-time URL/QR relay to other Windows, macOS and Linux machines; Android joins as a share-only endpoint.',
            'Object storage: AWS S3, Cloudflare R2, Alibaba Cloud OSS, Tencent Cloud COS, Qiniu Kodo, Volcengine TOS, plus S3-compatible endpoints such as MinIO and Ceph.',
          ],
          media: [
            { asset: 'devices', alt: 'Switching to a remote SSH device and browsing its files' },
            { asset: 'storagePresets', alt: 'Object storage provider presets' },
            { asset: 'storageBrowse', alt: 'Browsing and previewing files in an S3 bucket' },
          ],
        },
        {
          id: 'git',
          eyebrow: '05 · GIT PROJECT',
          title: 'Git Project mode',
          description:
            'Opening a folder that contains `.git` automatically enters Git Project mode: tree view, hidden files and preview turn on, branch and worktree pills appear in the toolbar, and you can switch or create branches and worktrees while spotting dirty state at a glance.',
          media: [{ asset: 'git', alt: 'Git Project mode with branch and worktree popovers' }],
        },
        {
          id: 'space',
          eyebrow: '06 · SONAR SPACE',
          title: 'Sonar Space',
          description:
            'A cross-host staging area: collect files from local, remote and cloud devices first, grouped by 5-minute windows and expiring after 7 days. Batch copy, cut, move, send, compress (ZIP / TAR / TAR.GZ / TAR.XZ / TAR.ZST) or remove items; on macOS a notch/top capsule shows pending items.',
          media: [{ asset: 'space', alt: 'Adding files to Sonar Space and compressing them in place' }],
        },
        {
          id: 'tags',
          eyebrow: '07 · FINDER TAGS',
          title: 'Native Finder tags',
          description:
            'Read and edit existing macOS Finder tags in place. Browse by tag in the sidebar with sorting, filtering, pagination and drag-and-drop editing, and manage tags in bulk from More → Set Finder Tags, including new tags and colors. Hosts without tag support hide the tag column and explain that tags will not copy across hosts.',
          media: [{ asset: 'tags', alt: 'Finder Tags editor with native tag colors' }],
        },
        {
          id: 'performance',
          eyebrow: '08 · MYGO',
          title: 'Built on MyGo: speed and memory',
          description:
            'The desktop UI is drawn natively on the GPU with Go and MyGo — no Electron and no bundled Chromium. Rich previews mount a single reused WebView only when needed, and the app builds with `CGO_ENABLED=0` into one self-contained executable.',
          metrics: [
            { value: '148 ms', label: 'Cold start to first frame (median of 3)' },
            { value: '~274 MiB', label: 'Idle RSS 5 s after launch' },
            { value: '9.1 / 9.5 ms', label: 'Search over 200k paths (p50 / p95)' },
            { value: '34.7 MiB', label: 'Release binary size (CGO=0)' },
          ],
          footnote:
            'Measured on an Apple M1 Pro / 32 GB / macOS 26.5.1 against a demo library; actual numbers depend on machine, library size and runtime state.',
        },
      ],
    },
    installSection: {
      title: 'Install and run in seconds',
      subtitle:
        'Available for macOS, Windows, Linux and Android (share-only), or build from source with pure Go and zero CGO.',
      cards: [
        {
          title: 'macOS One-Line Installer',
          badge: 'Apple Silicon / Intel',
          command: 'curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash',
          description:
            'Detects arm64/amd64 automatically, fetches the latest stable release and installs to Applications without browser quarantine.',
        },
        {
          title: 'Windows Portable Build',
          badge: 'Windows 10 / 11 · WebView2',
          command: 'sonar.exe',
          description:
            'Download the portable .zip from Releases, extract and run sonar.exe. If WebView2 Runtime is missing, install Microsoft Edge WebView2 Runtime first.',
        },
        {
          title: 'Linux Tarball & Daemon',
          badge: 'amd64 / arm64 · GTK 3 + WebKitGTK 4.1',
          command: './install.sh --with-daemon',
          description:
            'Extract the tar.gz from Releases and run the install script; add --with-daemon to enable the user-level systemd service.',
        },
        {
          title: 'Android Share Endpoint',
          badge: 'Android 13+ · Share-only',
          description:
            'Get the signed APK from Releases / the Alpha page. Android is a Sonar Connect share endpoint only: it shares authorized phone folders with computers and cannot browse local phone files or connect to other devices.',
        },
      ],
      releasesNote: 'Looking for direct .dmg, .zip, .tar.gz or .apk downloads?',
      releasesLinkText: 'Browse all stable builds on GitHub Releases',
      macosNote:
        'If macOS Gatekeeper blocks a manually downloaded ad-hoc build, run xattr -cr /Applications/Sonar.app once, or use the repo local fixed-signing build script for persistent Full Disk Access permissions.',
    },
    openSourceSection: {
      title: 'Open source on GitHub',
      subtitle:
        'Sonar is developed openly on GitHub with automated multi-platform CI, Alpha builds per feature branch, and batched release changelogs. Issues and contributions are welcome.',
      primaryCta: 'Explore on GitHub',
      secondaryCta: 'Open an Issue',
    },
    bottomCta: {
      title: 'Ready to manage every device from one window?',
      subtitle: 'One ~35 MB pure-Go native app bringing search, previews, remote access and multi-device files back up to speed.',
      primaryCta: 'Install Sonar',
      secondaryCta: 'Read Architecture Docs',
    },
    footer: {
      tagline: 'A file manager that reaches all your devices · Go + MyGo',
      columns: [
        {
          title: 'Product',
          links: [
            { label: 'Features', href: '#features' },
            { label: 'Performance', href: '#performance' },
            { label: 'Install', href: '#install' },
          ],
        },
        {
          title: 'Documentation',
          links: [
            { label: 'README', href: 'https://github.com/11ucas/Sonar/blob/main/README.md', external: true },
            { label: 'Remote devices & object storage', href: 'https://github.com/11ucas/Sonar/blob/main/docs/remote-hosts.md', external: true },
            { label: 'Configuration', href: 'https://github.com/11ucas/Sonar/blob/main/docs/configuration.md', external: true },
            { label: 'Architecture', href: 'https://github.com/11ucas/Sonar/blob/main/docs/architecture.md', external: true },
            { label: 'UI Design Spec', href: 'https://github.com/11ucas/Sonar/blob/main/docs/ui-design.md', external: true },
          ],
        },
        {
          title: 'Community',
          links: [
            { label: 'GitHub Repo', href: 'https://github.com/11ucas/Sonar', external: true },
            { label: 'Releases', href: 'https://github.com/11ucas/Sonar/releases', external: true },
            { label: 'Alpha builds', href: 'https://mysonar.app/alpha/', external: true },
            { label: 'Issues', href: 'https://github.com/11ucas/Sonar/issues', external: true },
            { label: 'MyGo GPU UI', href: 'https://mygo.run/zh', external: true },
          ],
        },
      ],
      copyright: 'Sonar · Built with Go & MyGo · Open Source on GitHub (11ucas/Sonar)',
    },
    palette: {
      placeholder: 'Jump to a section or run a command (features, performance, install, theme, zh)...',
      sectionJump: 'Jump to Section',
      sectionAction: 'Quick Actions',
      footerHint: '↑↓ Navigate · ↵ Execute · Esc Close',
      noResults: 'No matching section or action',
      actions: {
        copyMac: 'Copy macOS one-line install command',
        copyWindows: 'Copy Windows launch command',
        copyLinux: 'Copy Linux install command',
        toggleLang: 'Switch interface language to 简体中文',
        toggleTheme: 'Toggle Dark / Light appearance',
        openGithub: 'Open GitHub repository (11ucas/Sonar)',
        openReleases: 'Open GitHub Releases',
      },
    },
  },
};
