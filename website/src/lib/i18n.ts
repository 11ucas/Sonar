import type { Lang } from "./assets";

export interface InstallTab {
  id: "macos" | "windows" | "linux";
  label: string;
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
  common: {
    copy: string;
    copied: string;
    copyFailed: string;
  };
  nav: {
    product: string;
    workbench: string;
    access: string;
    mount: string;
    mcp: string;
    mcpManual: string;
    preview: string;
    native: string;
    features: string;
    allFeatures: string;
    docs: string;
    releases: string;
    quickJumpLabel: string;
    langToggle: string;
    themeToLight: string;
    themeToDark: string;
    downloadCta: string;
  };
  hero: {
    installTabs: InstallTab[];
  };
  install: {
    eyebrow: string;
    title: string;
    subtitle: string;
    channelLabel: string;
    stableLabel: string;
    latestLabel: string;
    detectedLabel: string;
    detectedHint: string;
    recommendedLabel: string;
    requirements: {
      macos: string;
      windows: string;
      linux: string;
      android: string;
      ios: string;
    };
    archLabels: {
      arm64: string;
      x64: string;
    };
    downloadFor: {
      macos: string;
      windows: string;
      linux: string;
      android: string;
      unknown: string;
    };
    unavailable: string;
    androidTitle: string;
    androidNote: string;
    androidCta: string;
    iosTitle: string;
    iosNote: string;
    releasesNote: string;
    releasesLinkText: string;
    mountNote: string;
    signingNote: string;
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
    searchLabel: string;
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
const MAC_INSTALL =
  "curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash";

export const contentByLang: Record<Lang, SiteContent> = {
  zh: {
    metaTitle: "Sonar 1.0 | 所有文件，一个窗口",
    common: {
      copy: "复制",
      copied: "已复制",
      copyFailed: "复制失败",
    },
    nav: {
      product: "产品",
      workbench: "工作台",
      access: "统一接入",
      mount: "挂载",
      mcp: "MCP 网关",
      mcpManual: "MCP 手册",
      preview: "原生预览",
      native: "原生性能",
      features: "全部功能",
      allFeatures: "功能手册",
      docs: "文档",
      releases: "Releases",
      quickJumpLabel: "快速跳转",
      langToggle: "EN",
      themeToLight: "切换到浅色模式",
      themeToDark: "切换到深色模式",
      downloadCta: "下载",
    },
    hero: {
      installTabs: [
        {
          id: "macos",
          label: "macOS",
          command: MAC_INSTALL,
          note: "自动识别 Apple Silicon 与 Intel，安装最新正式版。",
        },
        {
          id: "windows",
          label: "Windows",
          command: "Sonar-<version>-windows-<arch>-setup.exe",
          note: "安装版按用户安装，无需管理员权限；也可使用便携版 .zip。",
        },
        {
          id: "linux",
          label: "Linux",
          command: "./packaging/linux/install.sh --with-daemon",
          note: "解压 tar.gz 并进入目录后运行；--with-daemon 会启用 systemd --user 守护进程。",
        },
      ],
    },
    install: {
      eyebrow: "DOWNLOAD / SONAR 1.0",
      title: "装进你的系统，而不是浏览器。",
      subtitle: "正式版与预发通道并行；当前设备会被自动识别并优先排列。",
      channelLabel: "更新通道",
      stableLabel: "稳定版",
      latestLabel: "最新版",
      detectedLabel: "已检测到当前设备",
      detectedHint: "已为你优先展示匹配平台与架构。",
      recommendedLabel: "推荐",
      requirements: {
        macos: "macOS 13+ · Mount 需 26+",
        windows: "Windows 10 / 11 · Mount 需官方 WinFsp",
        linux: "GTK 3 · Mount 需 fuse3",
        android: "Android 13+ · 只读共享端",
        ios: "iOS 17+ · 只读共享端",
      },
      archLabels: {
        arm64: "ARM64",
        x64: "x86-64",
      },
      downloadFor: {
        macos: "下载 macOS 版",
        windows: "下载 Windows 版",
        linux: "下载 Linux 版",
        android: "下载 Android APK",
        unknown: "前往 Releases",
      },
      unavailable: "暂不可用",
      androidTitle: "Android",
      androidNote: "作为 Sonar Connect 只读共享端，不提供系统原生挂载。",
      androidCta: "下载 APK",
      iosTitle: "iOS",
      iosNote: "作为 Sonar Connect 只读共享端通过 TestFlight 分发；不提供公开邀请链接，也不提供 Mount。",
      releasesNote: "需要全部历史版本、校验和或其他架构？前往",
      releasesLinkText: "GitHub Releases",
      mountNote:
        "Mount 仅支持 S3 与 Sonar Connect / Daemon；macOS 26+ 使用 FSKit，Windows 使用官方 WinFsp，Linux 使用 fuse3。",
      signingNote:
        "macOS 使用 Developer ID 签名并经 Apple 公证；Windows 通过 SignPath Foundation 签名。",
    },
    footer: {
      tagline: "跨设备、跨云、跨 AI 的轻量原生文件工作台。",
      columns: [
        {
          title: "产品",
          links: [
            { label: "统一接入", href: "/#access" },
            { label: "系统原生挂载", href: "/#mount" },
            { label: "MCP 网关", href: "/#mcp" },
            { label: "原生预览与编辑", href: "/#preview" },
            { label: "功能手册", href: "/features/" },
          ],
        },
        {
          title: "资源",
          links: [
            { label: "MCP 手册", href: "/mcp/" },
            { label: "文档", href: `${REPO}/README.zh-CN.md`, external: true },
            { label: "更新日志", href: `${REPO}/CHANGELOG.md`, external: true },
            { label: "Releases", href: "https://github.com/11ucas/Sonar/releases", external: true },
            { label: "Alpha 构建", href: "https://mysonar.app/alpha/", external: true },
          ],
        },
        {
          title: "社区",
          links: [
            { label: "GitHub", href: "https://github.com/11ucas/Sonar", external: true },
            { label: "Issues", href: "https://github.com/11ucas/Sonar/issues", external: true },
            { label: "Apache-2.0", href: `${REPO}/LICENSE`, external: true },
            { label: "MyGo UI 引擎", href: "https://mygo.run/zh", external: true },
          ],
        },
      ],
      copyright: "Sonar · Go + MyGo · Apache-2.0 License",
    },
    palette: {
      searchLabel: "搜索页面与操作",
      sectionJump: "页面跳转",
      sectionAction: "快捷操作",
      footerHint: "↑↓ 选择 · ↵ 执行 · Esc 关闭",
      noResults: "没有匹配的页面或操作",
      actions: {
        copyMac: "复制 macOS 一键安装命令",
        copyWindows: "复制 Windows 安装命令",
        copyLinux: "复制 Linux 安装命令",
        toggleLang: "切换界面语言为 English",
        toggleTheme: "切换深色 / 浅色外观",
        openGithub: "打开 GitHub 仓库 (11ucas/Sonar)",
        openReleases: "打开 GitHub Releases",
      },
    },
  },
  en: {
    metaTitle: "Sonar 1.0 | Every file, one window",
    common: {
      copy: "Copy",
      copied: "Copied",
      copyFailed: "Copy failed",
    },
    nav: {
      product: "Product",
      workbench: "Workbench",
      access: "Access",
      mount: "Mount",
      mcp: "MCP Gateway",
      mcpManual: "MCP manual",
      preview: "Native preview",
      native: "Native speed",
      features: "All features",
      allFeatures: "Feature manual",
      docs: "Docs",
      releases: "Releases",
      quickJumpLabel: "Quick Jump",
      langToggle: "中文",
      themeToLight: "Switch to light mode",
      themeToDark: "Switch to dark mode",
      downloadCta: "Download",
    },
    hero: {
      installTabs: [
        {
          id: "macos",
          label: "macOS",
          command: MAC_INSTALL,
          note: "Auto-detects Apple Silicon and Intel, then installs the latest stable release.",
        },
        {
          id: "windows",
          label: "Windows",
          command: "Sonar-<version>-windows-<arch>-setup.exe",
          note: "Per-user installer with no admin rights required; a portable .zip is also available.",
        },
        {
          id: "linux",
          label: "Linux",
          command: "./packaging/linux/install.sh --with-daemon",
          note: "Extract the tar.gz, enter the folder and run it; --with-daemon enables a systemd --user service.",
        },
      ],
    },
    install: {
      eyebrow: "DOWNLOAD / SONAR 1.0",
      title: "Installed on your system, not trapped in a browser.",
      subtitle: "Stable and pre-release channels side by side; your current device is detected and ranked first.",
      channelLabel: "Channel",
      stableLabel: "Stable",
      latestLabel: "Latest",
      detectedLabel: "Current device detected",
      detectedHint: "Matching platform and architecture are shown first.",
      recommendedLabel: "Recommended",
      requirements: {
        macos: "macOS 13+ · Mount requires 26+",
        windows: "Windows 10 / 11 · Mount requires official WinFsp",
        linux: "GTK 3 · Mount requires fuse3",
        android: "Android 13+ · read-only endpoint",
        ios: "iOS 17+ · read-only endpoint",
      },
      archLabels: {
        arm64: "ARM64",
        x64: "x86-64",
      },
      downloadFor: {
        macos: "Download for macOS",
        windows: "Download for Windows",
        linux: "Download for Linux",
        android: "Download Android APK",
        unknown: "Browse Releases",
      },
      unavailable: "Unavailable",
      androidTitle: "Android",
      androidNote: "Works as a read-only Sonar Connect endpoint. Native Mount is not available.",
      androidCta: "Download APK",
      iosTitle: "iOS",
      iosNote: "Read-only Sonar Connect endpoint distributed through TestFlight. No public invite link and no Mount.",
      releasesNote: "Need every build, checksums or another architecture? Visit",
      releasesLinkText: "GitHub Releases",
      mountNote:
        "Mount supports S3 and Sonar Connect / Daemon only: FSKit on macOS 26+, official WinFsp on Windows and fuse3 on Linux.",
      signingNote:
        "macOS builds are Developer ID signed and Apple notarized; Windows builds are signed through the SignPath Foundation.",
    },
    footer: {
      tagline: "A fast native workspace spanning every device, cloud and AI client.",
      columns: [
        {
          title: "Product",
          links: [
            { label: "Unified access", href: "/#access" },
            { label: "Native OS Mount", href: "/#mount" },
            { label: "MCP Gateway", href: "/#mcp" },
            { label: "Native preview & editing", href: "/#preview" },
            { label: "Feature manual", href: "/features/" },
          ],
        },
        {
          title: "Resources",
          links: [
            { label: "MCP manual", href: "/mcp/" },
            { label: "Docs", href: `${REPO}/README.md`, external: true },
            { label: "Changelog", href: `${REPO}/CHANGELOG.en.md`, external: true },
            { label: "Releases", href: "https://github.com/11ucas/Sonar/releases", external: true },
            { label: "Alpha builds", href: "https://mysonar.app/alpha/", external: true },
          ],
        },
        {
          title: "Community",
          links: [
            { label: "GitHub", href: "https://github.com/11ucas/Sonar", external: true },
            { label: "Issues", href: "https://github.com/11ucas/Sonar/issues", external: true },
            { label: "Apache-2.0", href: `${REPO}/LICENSE`, external: true },
            { label: "MyGo UI engine", href: "https://mygo.run/zh", external: true },
          ],
        },
      ],
      copyright: "Sonar · Go + MyGo · Apache-2.0 License",
    },
    palette: {
      searchLabel: "Search pages and actions",
      sectionJump: "Jump to section",
      sectionAction: "Quick actions",
      footerHint: "↑↓ Navigate · ↵ Execute · Esc Close",
      noResults: "No matching page or action",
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
