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
    terminalCta: string;
    terminalClose: string;
    freeLabel: string;
    openSourceLabel: string;
    otherVersionsLabel: string;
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
    latestLabel: string;
    stableLabel: string;
    requirements: {
      macos: string;
      windows: string;
      linux: string;
      android: string;
    };
    downloadFor: {
      macos: string;
      windows: string;
      linux: string;
      android: string;
      unknown: string;
    };
    unavailable: string;
    androidNote: string;
    androidCta: string;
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
    metaTitle: 'Sonar | 不止 Finder，你的全设备原生文件工作台',
    nav: {
      features: '核心卖点',
      performance: '原生性能',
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
      eyebrowPrefix: '原生 GPU 驱动',
      eyebrowText: 'Go + MyGo · 无 Electron · 约 137 MiB 内存',
      title: '不止 Finder，你的全设备原生文件工作台',
      subtitle:
        '把本机、远程电脑、Android 手机与主流云对象存储收进同一个原生窗口。轻量流畅、自由分屏、原地预览编辑，按下 ⌘K 毫秒直达。',
      terminalCta: '用终端安装',
      terminalClose: '收起终端安装',
      freeLabel: '免费',
      openSourceLabel: '开源',
      otherVersionsLabel: '其他版本',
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
          langBadge: 'installer',
          command: 'Sonar-Setup.exe',
          note: '下载安装包按向导安装（需要 WebView2 Runtime）；也可从 Releases 下载便携版 .zip，解压后运行 sonar.exe。',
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
      title: 'macOS · Windows · Linux 原生桌面统一体验 · Android 扫码接入共享 · 签名公证开箱即用',
      items: [
        { label: 'Windows', sub: '10 / 11 · SignPath 签名' },
        { label: 'macOS', sub: 'arm64 / amd64 · Apple 公证' },
        { label: 'Linux', sub: 'GTK 3 + WebKitGTK 4.1' },
        { label: 'MyGo GPU', sub: '154 ms 启动 · ~137 MiB' },
        { label: 'Pure Go', sub: 'CGO=0 · 35.7 MiB 单文件' },
        { label: 'SSH / SFTP', sub: '零部署远程直连' },
        { label: 'Sonar Connect', sub: '局域网直连 · 跨网中转' },
        { label: 'Object Storage', sub: 'S3 · R2 · OSS · COS · Kodo · TOS' },
      ],
    },
    featuresSection: {
      title: '七大核心卖点，一个原生窗口',
      subtitle:
        '原生 GPU 性能、多设备互联、跨端场景、多云对象存储、多 Tab 自由分屏、全格式预览编辑与毫秒级全局搜索。',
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
          description: '把本机、远程终端和对象存储都放进侧边栏「位置」里，像浏览本地文件夹一样打开和预览。',
          bullets: [
            '远程终端：SSH/SFTP 零部署，或通过 Sonar Connect 的持续有效链接/二维码中转连接其他 Windows、macOS、Linux 设备；Android 仅作为共享端。',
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
          eyebrow: '05 · DEV MODE',
          title: 'Dev Mode',
          description:
            '打开包含 `.git` 的目录会自动进入 Dev Mode：树形视图、隐藏文件、预览区与右侧固定 Dev 侧栏自动就绪，可管理分支 / worktree、审阅 Changes diff、查看 Pull Request，并默认编辑 Code / JSON / Markdown。',
          media: [{ asset: 'git', alt: 'Dev Mode 与分支、工作树弹层' }],
        },
        {
          id: 'space',
          eyebrow: '06 · STAGING AREA',
          title: '暂存区',
          description:
            '临时中转托盘：把本机、远程主机和对象存储中的文件拖入文件目录底部的暂存区，在小网格里多选或框选，再拖到另一个文件夹即完成移动；归位取消暂存、文件留在原位；拖拽时顶部右侧按钮区切换为虚线放置目标，全平台通用，暂存区为空时不显示面板。',
          media: [{ asset: 'space', alt: '底部暂存区小网格与跨文件夹整理' }],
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
            { value: '154 ms', label: '冷启动到首帧（3 次中位数）' },
            { value: '~137 MiB', label: '启动后空闲 RSS（5 秒）' },
            { value: '9.6 / 11.4 ms', label: '20 万路径搜索 p50 / p95' },
            { value: '35.7 MiB', label: '发布单文件体积（CGO=0）' },
          ],
          footnote:
            '实测环境：Apple M1 Pro / 32 GB / macOS 26.5.1（2026-12-20 本机重测）；搜索为 20 万条合成路径核心引擎 5 类查询各 40 次。实际表现会随机器、文件库规模与运行状态变化。',
        },
      ],
    },
    installSection: {
      title: '其他版本',
      subtitle: '当前系统的最新版下载按钮已在上方自动适配；需要其他平台或架构时在下方选择最新版或稳定版。',
      latestLabel: '最新版',
      stableLabel: '稳定版',
      requirements: {
        macos: 'macOS 13+',
        windows: 'Windows 10 / 11',
        linux: 'GTK 3 + WebKitGTK 4.1',
        android: 'Android 13+',
      },
      downloadFor: {
        macos: '下载 Mac 版',
        windows: '下载 Windows 版',
        linux: '下载 Linux 版',
        android: '下载 Android APK',
        unknown: '选择版本下载',
      },
      unavailable: '该版本暂无',
      androidNote: 'Android 13+ 仅作为 Sonar Connect 共享端（不能浏览手机本地文件）：',
      androidCta: '下载 APK',
      releasesNote: '需要查看全部产物、校验和与历史版本？前往',
      releasesLinkText: 'GitHub Releases',
      macosNote:
        'macOS 版本使用 Developer ID 签名并经 Apple 公证，首次打开无需额外处理；从旧 ad-hoc 版本升级时，需要最后重新授权一次完全磁盘访问等系统权限。',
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
      tagline: '不止 Finder，你的全设备原生文件工作台 · Go + MyGo',
      columns: [
        {
          title: '产品',
          links: [
            { label: '原生性能', href: '#performance' },
            { label: '多设备互联', href: '#devices' },
            { label: '多云对象存储', href: '#storage' },
            { label: '多 Tab 与分屏', href: '#split' },
            { label: '预览与编辑', href: '#preview-edit' },
            { label: '全局搜索', href: '#search' },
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
        copyWindows: '复制 Windows 安装命令',
        copyLinux: '复制 Linux 安装命令',
        toggleLang: '切换界面语言为 English',
        toggleTheme: '切换深色 / 浅色外观',
        openGithub: '打开 GitHub 仓库 (11ucas/Sonar)',
        openReleases: '打开 GitHub Releases 下载页',
      },
    },
  },
  en: {
    metaTitle: 'Sonar | Beyond Finder — Your Native Workspace for Every Device',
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
      eyebrowPrefix: 'Native GPU UI',
      eyebrowText: 'Go + MyGo · No Electron · ~137 MiB RSS',
      title: 'Beyond Finder, your native workspace for every device',
      subtitle:
        'Bring local drives, remote computers, Android and major cloud object storage into one native GPU window — with free split panes, in-place editing and millisecond global search.',
      terminalCta: 'Install via terminal',
      terminalClose: 'Hide terminal install',
      freeLabel: 'Free',
      openSourceLabel: 'Open source',
      otherVersionsLabel: 'Other versions',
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
          langBadge: 'installer',
          command: 'Sonar-Setup.exe',
          note: 'Download the installer and follow the wizard (requires WebView2 Runtime); or get the portable .zip from Releases and run sonar.exe.',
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
      title: 'Native on macOS, Windows & Linux · Android QR share endpoint · Code-signed & notarized',
      items: [
        { label: 'Windows', sub: '10 / 11 · SignPath Signed' },
        { label: 'macOS', sub: 'arm64 / amd64 · Notarized' },
        { label: 'Linux', sub: 'GTK 3 + WebKitGTK 4.1' },
        { label: 'MyGo GPU', sub: '154 ms start · ~137 MiB' },
        { label: 'Pure Go', sub: 'CGO=0 · 35.7 MiB binary' },
        { label: 'SSH / SFTP', sub: 'Zero-deploy remote' },
        { label: 'Sonar Connect', sub: 'LAN direct · Relay fallback' },
        { label: 'Object Storage', sub: 'S3 · R2 · OSS · COS · Kodo · TOS' },
      ],
    },
    featuresSection: {
      title: 'Seven core pillars, one native window',
      subtitle:
        'Native GPU speed, multi-device access, real-world flows, multi-cloud object storage, free split layouts, in-place preview & editing, and millisecond global search.',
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
          description: 'Your local machine, remote computers and object storage all live under Locations in the sidebar — open and preview files as naturally as a local folder.',
          bullets: [
            'Remote computers: zero-install SSH/SFTP, or Sonar Connect persistent link/QR relay to other Windows, macOS and Linux machines; Android joins as a share-only endpoint.',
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
          eyebrow: '05 · DEV MODE',
          title: 'Dev Mode',
          description:
            'Opening a folder that contains `.git` automatically enters Dev Mode: tree view, hidden files, preview and the fixed right-hand Dev sidebar turn on. Manage branches and worktrees, review Changes diffs, check pull requests, and edit Code / JSON / Markdown by default.',
          media: [{ asset: 'git', alt: 'Dev Mode with branch and worktree popovers' }],
        },
        {
          id: 'space',
          eyebrow: '06 · STAGING AREA',
          title: 'Staging Area',
          description:
            'A temporary tray at the bottom of the file pane: drag in files from local, remote and cloud folders, select them in a compact grid or with a marquee, then drag them out to move them into place. Put back clears the staged reference without touching files. While dragging, the top-right toolbar buttons become a dashed drop target on every platform, and nothing shows while the staging area is empty.',
          media: [{ asset: 'space', alt: 'Bottom Staging Area grid for organizing files across folders' }],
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
            { value: '154 ms', label: 'Cold start to first frame (median of 3)' },
            { value: '~137 MiB', label: 'Idle RSS 5 s after launch' },
            { value: '9.6 / 11.4 ms', label: 'Search over 200k paths (p50 / p95)' },
            { value: '35.7 MiB', label: 'Release binary size (CGO=0)' },
          ],
          footnote:
            'Measured on an Apple M1 Pro / 32 GB / macOS 26.5.1 on 2026-12-20; search uses the core engine over 200k synthetic paths (5 query types × 40 runs). Actual numbers depend on machine, library size and runtime state.',
        },
      ],
    },
    installSection: {
      title: 'Other versions',
      subtitle: 'The download button above is already matched to your system; pick latest or stable for another platform or architecture below.',
      latestLabel: 'Latest',
      stableLabel: 'Stable',
      requirements: {
        macos: 'macOS 13+',
        windows: 'Windows 10 / 11',
        linux: 'GTK 3 + WebKitGTK 4.1',
        android: 'Android 13+',
      },
      downloadFor: {
        macos: 'Download for Mac',
        windows: 'Download for Windows',
        linux: 'Download for Linux',
        android: 'Download Android APK',
        unknown: 'Choose a version',
      },
      unavailable: 'Unavailable',
      androidNote: 'Android 13+ is a Sonar Connect share endpoint only (it cannot browse local phone files):',
      androidCta: 'Download APK',
      releasesNote: 'Looking for all builds, checksums and older versions? Visit',
      releasesLinkText: 'GitHub Releases',
      macosNote:
        'macOS builds are signed with Developer ID and notarized by Apple, so they open normally. When upgrading from an older ad-hoc build, grant system permissions such as Full Disk Access once more.',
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
      tagline: 'Beyond Finder, your native workspace for every device · Go + MyGo',
      columns: [
        {
          title: 'Product',
          links: [
            { label: 'Native Performance', href: '#performance' },
            { label: 'Multi-Device Access', href: '#devices' },
            { label: 'Object Storage', href: '#storage' },
            { label: 'Tabs & Split Panes', href: '#split' },
            { label: 'Preview & Edit', href: '#preview-edit' },
            { label: 'Global Search', href: '#search' },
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
        copyWindows: 'Copy Windows install command',
        copyLinux: 'Copy Linux install command',
        toggleLang: 'Switch interface language to 简体中文',
        toggleTheme: 'Toggle Dark / Light appearance',
        openGithub: 'Open GitHub repository (11ucas/Sonar)',
        openReleases: 'Open GitHub Releases',
      },
    },
  },
};
