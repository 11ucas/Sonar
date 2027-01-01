import type { Lang } from "./assets";

export interface InstallTab {
  id: string;
  label: string;
  langBadge: string;
  command: string;
  note: string;
}

export interface FooterLink {
  label: string;
  href: string;
  external?: boolean;
}

export interface SiteContent {
  metaTitle: string;
  nav: {
    features: string;
    allFeatures: string;
    mcp: string;
    docs: string;
    releases: string;
    quickJumpLabel: string;
    langToggle: string;
    themeToLight: string;
    themeToDark: string;
    downloadCta: string;
  };
  hero: {
    titleLead: string;
    titleAccent: string;
    subtitle: string;
    downloadCta: string;
    learnMore: string;
    meta: string;
    otherVersionsLabel: string;
    installTabs: InstallTab[];
  };
  stats: {
    items: Array<{ value: string; label: string }>;
  };
  allFeaturesCta: string;
  demoHint: string;
  install: {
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
    mountNote: string;
  };
  footer: {
    tagline: string;
    columns: Array<{
      title: string;
      links: FooterLink[];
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

const REPO = "https://github.com/11ucas/Sonar/blob/main";

export const contentByLang: Record<Lang, SiteContent> = {
  zh: {
    metaTitle: "Sonar 1.0 | 所有文件，一个窗口",
    nav: {
      features: "核心特色",
      allFeatures: "全部功能",
      mcp: "AI 网关",
      docs: "文档",
      releases: "Releases",
      quickJumpLabel: "快速跳转",
      langToggle: "EN",
      themeToLight: "切换到浅色模式",
      themeToDark: "切换到深色模式",
      downloadCta: "下载",
    },
    hero: {
      titleLead: "不止 Finder，",
      titleAccent: "所有文件，一个窗口。",
      subtitle:
        "Sonar 把本机、远程主机、云存储、\nAI 助手和系统磁盘装进同一个轻量原生窗口。",
      downloadCta: "下载 Sonar",
      learnMore: "了解更多",
      meta: "免费 · Apache-2.0 开源 · macOS · Windows · Linux",
      otherVersionsLabel: "其他版本",
      installTabs: [
        {
          id: "macos",
          label: "macOS",
          langBadge: "bash",
          command:
            "curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash",
          note: "自动识别 Apple Silicon / Intel 并安装最新正式版。",
        },
        {
          id: "windows",
          label: "Windows",
          langBadge: "installer",
          command: "Sonar-Setup.exe",
          note: "运行安装包或使用便携版 .zip。",
        },
        {
          id: "linux",
          label: "Linux",
          langBadge: "bash",
          command: "./install.sh --with-daemon",
          note: "解压 tar.gz 后执行安装脚本。",
        },
      ],
    },
    stats: {
      items: [
        { value: "~180 ms", label: "冷启动到首帧" },
        { value: "~137 MiB", label: "空闲内存" },
        { value: "9.6 ms", label: "20 万路径搜索" },
        { value: "47.9 MiB", label: "单文件体积" },
      ],
    },
    allFeaturesCta: "查看全部功能",
    demoHint: "点击界面即可操作 · 自动演示中",
    install: {
      title: "选择你的平台",
      subtitle: "选择一个平台，或前往 Releases 下载其他版本。",
      latestLabel: "最新版",
      stableLabel: "稳定版",
      requirements: {
        macos: "macOS 13+",
        windows: "Windows 10 / 11",
        linux: "GTK 3 · WebKitGTK 4.1",
        android: "Android 13+",
      },
      downloadFor: {
        macos: "下载 Mac 版",
        windows: "下载 Windows 版",
        linux: "下载 Linux 版",
        android: "下载 Android APK",
        unknown: "选择版本下载",
      },
      unavailable: "暂无",
      androidNote: "Android 仅作为 Sonar Connect 共享端。",
      androidCta: "下载 APK",
      releasesNote: "需要全部产物与历史版本？前往",
      releasesLinkText: "GitHub Releases",
      mountNote:
        "Mount 系统原生挂载需 macOS 26+、Windows 官方 WinFsp 或 Linux fuse3。",
    },
    footer: {
      tagline: "不止 Finder，你的全设备原生文件工作台。",
      columns: [
        {
          title: "产品",
          links: [
            { label: "核心特色", href: "/#features" },
            { label: "全部功能", href: "/features/" },
            { label: "AI 网关（MCP）", href: "/mcp/" },
            { label: "下载", href: "/#install" },
          ],
        },
        {
          title: "资源",
          links: [
            { label: "文档", href: `${REPO}/README.zh-CN.md`, external: true },
            { label: "更新日志", href: `${REPO}/CHANGELOG.md`, external: true },
            { label: "English Changelog", href: `${REPO}/CHANGELOG.en.md`, external: true },
            { label: "GitHub Releases", href: "https://github.com/11ucas/Sonar/releases", external: true },
            { label: "Alpha 构建", href: "https://mysonar.app/alpha/", external: true },
          ],
        },
        {
          title: "社区",
          links: [
            { label: "GitHub", href: "https://github.com/11ucas/Sonar", external: true },
            { label: "Issues", href: "https://github.com/11ucas/Sonar/issues", external: true },
            { label: "MyGo UI 引擎", href: "https://mygo.run/zh", external: true },
          ],
        },
      ],
      copyright: "Sonar · Go + MyGo · Apache-2.0 License",
    },
    palette: {
      placeholder: "输入命令或跳转区块（features、install、theme、en）...",
      sectionJump: "页面跳转",
      sectionAction: "快捷操作",
      footerHint: "↑↓ 选择 · ↵ 执行 · Esc 关闭",
      noResults: "没有匹配的命令或区块",
      actions: {
        copyMac: "复制 macOS 一键安装命令",
        copyWindows: "复制 Windows 安装命令",
        copyLinux: "复制 Linux 安装命令",
        toggleLang: "切换界面语言为 English",
        toggleTheme: "切换深色 / 浅色外观",
        openGithub: "打开 GitHub 仓库 (11ucas/Sonar)",
        openReleases: "打开 GitHub Releases 下载页",
      },
    },
  },
  en: {
    metaTitle: "Sonar 1.0 | Every file, one window",
    nav: {
      features: "Features",
      allFeatures: "All features",
      mcp: "AI Gateway",
      docs: "Docs",
      releases: "Releases",
      quickJumpLabel: "Quick Jump",
      langToggle: "中文",
      themeToLight: "Switch to light mode",
      themeToDark: "Switch to dark mode",
      downloadCta: "Download",
    },
    hero: {
      titleLead: "Beyond Finder.",
      titleAccent: "Every file, one window.",
      subtitle:
        "Sonar brings local drives, remote hosts, cloud storage,\nAI assistants and native disks together in one fast, lightweight native window.",
      downloadCta: "Download Sonar",
      learnMore: "Learn more",
      meta: "Free · Apache-2.0 open source · macOS · Windows · Linux",
      otherVersionsLabel: "Other versions",
      installTabs: [
        {
          id: "macos",
          label: "macOS",
          langBadge: "bash",
          command:
            "curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash",
          note: "Auto-detects Apple Silicon / Intel and installs the latest stable release.",
        },
        {
          id: "windows",
          label: "Windows",
          langBadge: "installer",
          command: "Sonar-Setup.exe",
          note: "Run the installer or use the portable .zip.",
        },
        {
          id: "linux",
          label: "Linux",
          langBadge: "bash",
          command: "./install.sh --with-daemon",
          note: "Extract the tar.gz and run the install script.",
        },
      ],
    },
    stats: {
      items: [
        { value: "~180 ms", label: "Cold start" },
        { value: "~137 MiB", label: "Idle memory" },
        { value: "9.6 ms", label: "200k-path search" },
        { value: "47.9 MiB", label: "Single binary" },
      ],
    },
    allFeaturesCta: "See all features",
    demoHint: "Click inside to interact · Auto-playing",
    install: {
      title: "Pick your platform",
      subtitle: "Choose a platform, or visit Releases for every build.",
      latestLabel: "Latest",
      stableLabel: "Stable",
      requirements: {
        macos: "macOS 13+",
        windows: "Windows 10 / 11",
        linux: "GTK 3 · WebKitGTK 4.1",
        android: "Android 13+",
      },
      downloadFor: {
        macos: "Download for Mac",
        windows: "Download for Windows",
        linux: "Download for Linux",
        android: "Download Android APK",
        unknown: "Choose a version",
      },
      unavailable: "Unavailable",
      androidNote: "Android is a Sonar Connect share endpoint only.",
      androidCta: "Download APK",
      releasesNote: "Looking for every build and older versions? Visit",
      releasesLinkText: "GitHub Releases",
      mountNote:
        "Mount requires macOS 26+, official WinFsp on Windows or fuse3 on Linux.",
    },
    footer: {
      tagline: "Beyond Finder — your native workspace for every device.",
      columns: [
        {
          title: "Product",
          links: [
            { label: "Features", href: "/#features" },
            { label: "All features", href: "/features/" },
            { label: "AI Gateway (MCP)", href: "/mcp/" },
            { label: "Download", href: "/#install" },
          ],
        },
        {
          title: "Resources",
          links: [
            { label: "Docs", href: `${REPO}/README.md`, external: true },
            { label: "Changelog", href: `${REPO}/CHANGELOG.en.md`, external: true },
            { label: "简体中文更新日志", href: `${REPO}/CHANGELOG.md`, external: true },
            { label: "GitHub Releases", href: "https://github.com/11ucas/Sonar/releases", external: true },
            { label: "Alpha builds", href: "https://mysonar.app/alpha/", external: true },
          ],
        },
        {
          title: "Community",
          links: [
            { label: "GitHub", href: "https://github.com/11ucas/Sonar", external: true },
            { label: "Issues", href: "https://github.com/11ucas/Sonar/issues", external: true },
            { label: "MyGo UI engine", href: "https://mygo.run/zh", external: true },
          ],
        },
      ],
      copyright: "Sonar · Go + MyGo · Apache-2.0 License",
    },
    palette: {
      placeholder: "Jump to a section or run a command (features, install, theme, zh)...",
      sectionJump: "Jump to section",
      sectionAction: "Quick actions",
      footerHint: "↑↓ Navigate · ↵ Execute · Esc Close",
      noResults: "No matching section or action",
      actions: {
        copyMac: "Copy macOS one-line install command",
        copyWindows: "Copy Windows install command",
        copyLinux: "Copy Linux install command",
        toggleLang: "Switch interface language to 简体中文",
        toggleTheme: "Toggle dark / light appearance",
        openGithub: "Open GitHub repository (11ucas/Sonar)",
        openReleases: "Open GitHub Releases",
      },
    },
  },
};
