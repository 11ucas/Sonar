import type { Lang } from './assets';

export interface FeatureCardMeta {
  summary: string;
  chips?: string[];
}

export interface MenuLink {
  label: string;
  description: string;
  href: string;
}

export interface ExtraContent {
  metaDescription: string;
  hero: {
    titleLead: string;
    titleAccent: string;
  };
  nav: {
    featuresMenu: MenuLink[];
    docsMenu: MenuLink[];
    downloadCta: string;
    themeLight: string;
    themeDark: string;
  };
  featuresSection: {
    badge: string;
    cardMeta: Record<string, FeatureCardMeta>;
  };
  processSection: {
    badge: string;
    title: string;
    subtitle: string;
    steps: Array<{ title: string; description: string }>;
  };
  installSection: {
    badge: string;
    heading: string;
    currentBadge: string;
    highlights: string[];
  };
  openSourceSection: {
    badge: string;
    cards: Array<{ title: string; meta: string; description: string }>;
  };
}

export const extraByLang: Record<Lang, ExtraContent> = {
  zh: {
    metaDescription:
      '不止 Finder，你的全设备原生文件工作台。基于 Go 与 MyGo 原生 GPU 渲染，跨 macOS、Windows、Linux 与 Android 统一管理本机、远程主机与多云对象存储，支持多 Tab 自由分屏、全格式预览编辑与毫秒级全局搜索。',
    hero: {
      titleLead: '不止 Finder，',
      titleAccent: '你的全设备原生文件工作台',
    },
    nav: {
      featuresMenu: [
        {
          label: '多设备互联与场景',
          description: 'SSH/SFTP、局域网直连、Sonar Connect 与 Android 扫码',
          href: '#devices',
        },
        {
          label: '多云对象存储',
          description: 'AWS S3、R2、阿里云 OSS、腾讯云 COS、七牛与火山引擎',
          href: '#storage',
        },
        {
          label: '多 Tab 与自由分屏',
          description: '垂直/水平/拖拽分屏与预览区分屏对照',
          href: '#split',
        },
        {
          label: '全格式预览与原地编辑',
          description: 'Markdown 所见即所得、代码编辑、压缩包多栏与图片编辑',
          href: '#preview-edit',
        },
        {
          label: '毫秒级全局搜索',
          description: '带 / # ? @ 前缀的 Quick Jump 联邦快搜',
          href: '#search',
        },
      ],
      docsMenu: [
        {
          label: 'README 说明',
          description: '功能、构建与使用说明',
          href: 'https://github.com/11ucas/Sonar/blob/main/README.md',
        },
        {
          label: '系统架构设计',
          description: '核心模块、边界与数据流',
          href: 'https://github.com/11ucas/Sonar/blob/main/docs/architecture.md',
        },
        {
          label: '远程设备与对象存储',
          description: 'SSH/SFTP、Sonar Connect 与存储预设',
          href: 'https://github.com/11ucas/Sonar/blob/main/docs/remote-hosts.md',
        },
        {
          label: '配置说明',
          description: 'config.toml 与插件适配器',
          href: 'https://github.com/11ucas/Sonar/blob/main/docs/configuration.md',
        },
        {
          label: 'UI 设计规范',
          description: '界面语言、布局与交互约定',
          href: 'https://github.com/11ucas/Sonar/blob/main/docs/ui-design.md',
        },
      ],
      downloadCta: '下载',
      themeLight: '浅色',
      themeDark: '深色',
    },
    featuresSection: {
      badge: '特色功能',
      cardMeta: {
        platforms: {
          summary: '侧边栏、多视图、标签页、分栏与预览区在 macOS、Windows 与 Linux 上保持同一套交互。',
        },
        search: {
          summary: '⌘K / Ctrl+K 打开 Quick Jump，支持 / # ? @ 前缀与跨设备联邦搜索。',
        },
        preview: {
          summary: '代码、Markdown、图片、音视频、PDF、表格、JSON 与压缩包都在右侧直接预览。',
        },
        devices: {
          summary: '把 SSH/SFTP、Sonar Connect 与多云对象存储放进侧边栏「位置」。',
          chips: ['SSH / SFTP', 'Sonar Connect', 'S3 · R2 · OSS', 'COS · Kodo · TOS'],
        },
        git: {
          summary: '打开含 .git 的目录自动进入 Dev Mode：右侧侧栏管理分支、worktree、Changes diff 与 Pull Request，默认编辑代码文件。',
        },
        space: {
          summary: '文件目录底部的暂存区小网格，跨文件夹收集后拖出即移动，支持多选、框选与归位。',
          chips: ['网格', '多选', '框选', '归位'],
        },
        tags: {
          summary: '在 macOS 上直接读写 Finder 原生标签，按标签浏览、筛选与批量编辑。',
          chips: ['macOS Finder'],
        },
        performance: {
          summary: '桌面界面由 Go 与 MyGo 直接进行原生 GPU 绘制，不携带 Electron，也不打包 Chromium。',
        },
      },
    },
    processSection: {
      badge: '三步上手',
      title: '三步，把分散的设备收进一个窗口',
      subtitle: '从安装到连接设备与存储，再到搜索、预览和跨主机传输，Sonar 把日常文件操作收进同一个工作区。',
      steps: [
        {
          title: '下载并安装',
          description: 'macOS、Windows 或 Linux 选择对应版本，也可以复制一行终端命令安装。单个可执行文件约 35 MB，零依赖。',
        },
        {
          title: '接入设备与存储',
          description: '用 SSH/SFTP 零部署直连远程主机，通过 Sonar Connect 链接或二维码接入其他设备，再添加 S3、R2、OSS 等对象存储。',
        },
        {
          title: '搜索、预览与传输',
          description: '⌘K 全局快搜直达文件，右侧直接预览多种格式，并用底部暂存区跨文件夹收集、移动和归位文件。',
        },
      ],
    },
    installSection: {
      badge: '下载安装',
      heading: '选择你的平台',
      currentBadge: '当前系统',
      highlights: ['免费 · 开源 Apache-2.0', '无 Electron · 单个可执行文件', 'macOS · Windows · Linux · Android 共享端'],
    },
    openSourceSection: {
      badge: '开放源码',
      cards: [
        {
          title: '公开开发',
          meta: 'GitHub · Apache-2.0',
          description: '所有代码、Issue 与路线讨论都在 GitHub 公开进行，欢迎提交反馈或参与贡献。',
        },
        {
          title: '自动化质量门禁',
          meta: 'GitHub Actions',
          description: '全量单测、三端轻量 E2E、跨平台打包与 Alpha 构建由 CI 流水线公开执行。',
        },
        {
          title: 'Alpha 构建',
          meta: 'mysonar.app/alpha',
          description: '每个功能分支自动产出 macOS、Windows、Linux 与 Android 的 Alpha 包，可以直接下载试用。',
        },
        {
          title: '原生 GPU 界面',
          meta: 'Go + MyGo',
          description: '桌面界面由 Go 与 MyGo 直接绘制，不携带 Electron 或 Chromium；富媒体预览按需复用同一个 WebView。',
        },
        {
          title: '共享 Go 核心',
          meta: 'Desktop + Android',
          description: '桌面端与 Android 端共用同一套 Go 核心，平台差异统一收在边界层处理。',
        },
        {
          title: '公开文档',
          meta: 'docs/',
          description: '架构、配置、远程主机与 UI 设计规范随仓库公开，方便理解实现与二次开发。',
        },
      ],
    },
  },
  en: {
    metaDescription:
      'Beyond Finder — your native GPU-rendered file workspace across macOS, Windows, Linux and Android. Manage local drives, SSH/SFTP, Sonar Connect devices and multi-cloud object storage with split tabs, in-place editing and millisecond search.',
    hero: {
      titleLead: 'Beyond Finder, ',
      titleAccent: 'your native workspace for every device',
    },
    nav: {
      featuresMenu: [
        {
          label: 'Multi-device access',
          description: 'SSH/SFTP, LAN direct, Sonar Connect & Android QR',
          href: '#devices',
        },
        {
          label: 'Multi-cloud object storage',
          description: 'AWS S3, R2, Alibaba OSS, Tencent COS, Qiniu & Volcengine',
          href: '#storage',
        },
        {
          label: 'Multi-tab & split panes',
          description: 'Vertical, horizontal, drag-to-split & preview splits',
          href: '#split',
        },
        {
          label: 'Preview & in-place edit',
          description: 'WYSIWYG Markdown, code edit, archive columns & image editor',
          href: '#preview-edit',
        },
        {
          label: 'Millisecond global search',
          description: 'Quick Jump with / # ? @ federated search prefixes',
          href: '#search',
        },
      ],
      docsMenu: [
        {
          label: 'README',
          description: 'Features, build and usage guide',
          href: 'https://github.com/11ucas/Sonar/blob/main/README.md',
        },
        {
          label: 'Architecture',
          description: 'Core modules, boundaries and data flow',
          href: 'https://github.com/11ucas/Sonar/blob/main/docs/architecture.md',
        },
        {
          label: 'Remote hosts & object storage',
          description: 'SSH/SFTP, Sonar Connect and storage presets',
          href: 'https://github.com/11ucas/Sonar/blob/main/docs/remote-hosts.md',
        },
        {
          label: 'Configuration',
          description: 'config.toml and plugin adapters',
          href: 'https://github.com/11ucas/Sonar/blob/main/docs/configuration.md',
        },
        {
          label: 'UI design spec',
          description: 'Interface language, layout and interaction conventions',
          href: 'https://github.com/11ucas/Sonar/blob/main/docs/ui-design.md',
        },
      ],
      downloadCta: 'Download',
      themeLight: 'Light',
      themeDark: 'Dark',
    },
    featuresSection: {
      badge: 'Features',
      cardMeta: {
        platforms: {
          summary: 'Sidebar, views, tabs, split panes and preview pane behave the same on macOS, Windows and Linux.',
        },
        search: {
          summary: 'Open Quick Jump with ⌘K / Ctrl+K — / # ? @ prefixes and federated search across paired devices.',
        },
        preview: {
          summary: 'Code, Markdown, images, audio/video, PDF, tables, JSON and archives preview right in the side pane.',
        },
        devices: {
          summary: 'SSH/SFTP, Sonar Connect and multi-cloud object storage all live under Locations in the sidebar.',
          chips: ['SSH / SFTP', 'Sonar Connect', 'S3 · R2 · OSS', 'COS · Kodo · TOS'],
        },
        git: {
          summary: 'Opening a folder with .git enters Dev Mode — manage branches, worktrees, Changes diffs and pull requests in the right sidebar, with code files editable by default.',
        },
        space: {
          summary: 'A compact bottom staging grid for collecting files across folders, moving them out by drag, and putting them back.',
          chips: ['Grid', 'Multi-select', 'Marquee', 'Put Back'],
        },
        tags: {
          summary: 'Read and edit native macOS Finder tags in place, browse and filter by tag, and manage tags in bulk.',
          chips: ['macOS Finder'],
        },
        performance: {
          summary: 'The desktop UI is drawn natively on the GPU with Go and MyGo — no Electron, no bundled Chromium.',
        },
      },
    },
    processSection: {
      badge: 'How it works',
      title: 'Three steps to bring every device into one window',
      subtitle: 'Install, connect your devices and storage, then search, preview and move files across hosts without switching tools.',
      steps: [
        {
          title: 'Download & install',
          description: 'Pick the build for macOS, Windows or Linux, or paste a one-line terminal command. One ~35 MB self-contained binary with zero dependencies.',
        },
        {
          title: 'Connect devices & storage',
          description: 'Reach remote machines with zero-install SSH/SFTP or Sonar Connect link/QR relay, then add S3, R2, OSS and other object storage.',
        },
        {
          title: 'Search, preview & transfer',
          description: 'Jump straight to files with ⌘K, preview many formats on the right, and collect or move files across folders with the bottom Staging Area.',
        },
      ],
    },
    installSection: {
      badge: 'Download',
      heading: 'Choose your platform',
      currentBadge: 'This device',
      highlights: ['Free · Apache-2.0 open source', 'No Electron · single executable', 'macOS · Windows · Linux · Android share endpoint'],
    },
    openSourceSection: {
      badge: 'Open Source',
      cards: [
        {
          title: 'Built in the open',
          meta: 'GitHub · Apache-2.0',
          description: 'All code, issues and roadmap discussions live publicly on GitHub — feedback and contributions are welcome.',
        },
        {
          title: 'Automated quality gates',
          meta: 'GitHub Actions',
          description: 'Full unit tests, three-platform lightweight E2E, cross-platform packaging and Alpha builds run publicly in CI.',
        },
        {
          title: 'Alpha builds',
          meta: 'mysonar.app/alpha',
          description: 'Every feature branch produces Alpha packages for macOS, Windows, Linux and Android that you can download and try.',
        },
        {
          title: 'Native GPU interface',
          meta: 'Go + MyGo',
          description: 'The desktop UI is drawn directly with Go and MyGo — no Electron or Chromium; rich previews reuse a single on-demand WebView.',
        },
        {
          title: 'Shared Go core',
          meta: 'Desktop + Android',
          description: 'Desktop and Android share one Go core, with platform differences isolated at the boundaries.',
        },
        {
          title: 'Open documentation',
          meta: 'docs/',
          description: 'Architecture, configuration, remote hosts and UI design specs are public with the repository for learning and extending.',
        },
      ],
    },
  },
};
