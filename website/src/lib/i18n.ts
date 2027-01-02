import type { Lang } from "./assets";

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
  common: {
    copy: string;
    copied: string;
    copyFailed: string;
    newTab: string;
    placeholder: string;
  };
  install: {
    index: string;
    title: string;
    subtitle: string;
    latestLabel: string;
    stableLabel: string;
    platformLabel: string;
    architectureLabel: string;
    requirements: {
      macos: string;
      windows: string;
      linux: string;
      android: string;
      ios: string;
    };
    downloadFor: {
      macos: string;
      windows: string;
      linux: string;
      android: string;
      unknown: string;
    };
    unavailable: string;
    releaseNote: string;
    androidNote: string;
    androidCta: string;
    iosLabel: string;
    iosNote: string;
    releasesNote: string;
    releasesLinkText: string;
    mountNote: string;
    pluginNote: string;
    signingNote: string;
  };
  footer: {
    tagline: string;
    systemLabel: string;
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
      openMcp: string;
    };
  };
}

const REPO = "https://github.com/11ucas/Sonar/blob/main";

export const contentByLang: Record<Lang, SiteContent> = {
  zh: {
    metaTitle: "Sonar 1.0 | 所有设备，一个原生文件窗口",
    nav: {
      features: "核心能力",
      allFeatures: "功能手册",
      mcp: "AI 网关",
      docs: "文档",
      releases: "Releases",
      quickJumpLabel: "快速跳转",
      langToggle: "EN",
      themeToLight: "切换到浅色模式",
      themeToDark: "切换到深色模式",
      downloadCta: "下载 Sonar",
    },
    common: {
      copy: "复制",
      copied: "已复制",
      copyFailed: "复制失败",
      newTab: "在新窗口打开",
      placeholder: "工程风占位帧",
    },
    install: {
      index: "07",
      title: "选择平台，开始使用 Sonar 1.0。",
      subtitle: "正式版与预发版使用同一套发布门禁；选择通道后获取对应系统安装包。",
      latestLabel: "最新构建",
      stableLabel: "稳定版",
      platformLabel: "桌面端",
      architectureLabel: "架构",
      requirements: {
        macos: "macOS 13+ · Mount 需 macOS 26+",
        windows: "Windows 10 / 11 · Mount 需官方 WinFsp",
        linux: "GTK 3 · Mount 需 fuse3",
        android: "Android 13+ · Sonar Connect 只读共享端",
        ios: "iOS 17+ · Sonar Connect 只读共享端",
      },
      downloadFor: {
        macos: "下载 macOS 版",
        windows: "下载 Windows 版",
        linux: "下载 Linux 版",
        android: "下载 Android APK",
        unknown: "选择版本下载",
      },
      unavailable: "暂无产物",
      releaseNote: "下载链接由 GitHub Releases 实时解析；无产物时自动回退到发布页。",
      androidNote: "Android APK 仅作为 Sonar Connect 只读共享端，不提供 Mount。",
      androidCta: "下载 APK",
      iosLabel: "iOS / iPadOS",
      iosNote:
        "iOS 17+ 通过 TestFlight 分发，仅作为 Sonar Connect 只读共享端。此处不提供公开邀请链接，测试资格随官方发布节奏公布。",
      releasesNote: "需要校验和、历史版本或 Pre-version？前往",
      releasesLinkText: "GitHub Releases",
      mountNote:
        "Mount 仅支持 S3 与 Sonar Connect / Daemon，且默认关闭；Android / iOS 不提供 Mount。",
      pluginNote:
        "Windows WebView2 Runtime 与 Linux WebKitGTK 4.1 仅用于可选第三方 HTML 预览插件；内置预览与编辑不依赖它们。",
      signingNote:
        "macOS 使用 Developer ID 签名并公证；Windows 安装包通过 SignPath Foundation 签名。",
    },
    footer: {
      tagline: "不止 Finder。连接本机、远端、云端、系统磁盘与 AI 的原生文件工作台。",
      systemLabel: "SYSTEM / GO + MYGO / NATIVE GPU",
      columns: [
        {
          title: "产品",
          links: [
            { label: "核心能力", href: "/#access" },
            { label: "功能手册", href: "/features/" },
            { label: "AI 网关（MCP）", href: "/mcp/" },
            { label: "下载安装", href: "/#install" },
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
          title: "工程",
          links: [
            { label: "GitHub", href: "https://github.com/11ucas/Sonar", external: true },
            { label: "Issues", href: "https://github.com/11ucas/Sonar/issues", external: true },
            { label: "性能门禁", href: `${REPO}/docs/perf-gate.md`, external: true },
            { label: "MyGo UI 引擎", href: "https://mygo.run/zh", external: true },
          ],
        },
      ],
      copyright: "Sonar 1.0 · Go + MyGo · Apache-2.0",
    },
    palette: {
      placeholder: "跳转区块或执行操作（access、mount、mcp、theme、en）...",
      sectionJump: "页面跳转",
      sectionAction: "快捷操作",
      footerHint: "↑↓ 选择 · ↵ 执行 · Esc 关闭",
      noResults: "没有匹配的区块或操作",
      actions: {
        copyMac: "复制 macOS 一键安装命令",
        copyWindows: "复制 Windows 安装命令",
        copyLinux: "复制 Linux 安装命令",
        toggleLang: "切换界面语言为 English",
        toggleTheme: "切换深色 / 浅色外观",
        openGithub: "打开 GitHub 仓库 (11ucas/Sonar)",
        openReleases: "打开 GitHub Releases",
        openMcp: "打开 AI 网关（MCP）专题页",
      },
    },
  },
  en: {
    metaTitle: "Sonar 1.0 | Every device, one native file window",
    nav: {
      features: "Capabilities",
      allFeatures: "Feature manual",
      mcp: "AI Gateway",
      docs: "Docs",
      releases: "Releases",
      quickJumpLabel: "Quick Jump",
      langToggle: "中文",
      themeToLight: "Switch to light mode",
      themeToDark: "Switch to dark mode",
      downloadCta: "Download Sonar",
    },
    common: {
      copy: "Copy",
      copied: "Copied",
      copyFailed: "Copy failed",
      newTab: "Open in new tab",
      placeholder: "Engineering placeholder",
    },
    install: {
      index: "07",
      title: "Pick your platform. Start with Sonar 1.0.",
      subtitle:
        "Stable and pre-release channels share the same release gate. Pick a channel, then download the build for your system.",
      latestLabel: "Latest build",
      stableLabel: "Stable",
      platformLabel: "Desktop",
      architectureLabel: "Architecture",
      requirements: {
        macos: "macOS 13+ · Mount requires macOS 26+",
        windows: "Windows 10 / 11 · Mount requires official WinFsp",
        linux: "GTK 3 · Mount requires fuse3",
        android: "Android 13+ · Sonar Connect read-only endpoint",
        ios: "iOS 17+ · Sonar Connect read-only endpoint",
      },
      downloadFor: {
        macos: "Download for macOS",
        windows: "Download for Windows",
        linux: "Download for Linux",
        android: "Download Android APK",
        unknown: "Choose a build",
      },
      unavailable: "Unavailable",
      releaseNote:
        "Download links resolve from GitHub Releases at runtime and fall back to the release page when an asset is missing.",
      androidNote:
        "The Android APK is a read-only Sonar Connect endpoint only; Mount is not available.",
      androidCta: "Download APK",
      iosLabel: "iOS / iPadOS",
      iosNote:
        "iOS 17+ is distributed through TestFlight as a read-only Sonar Connect endpoint. No public invite link is published here; test availability is announced with official releases.",
      releasesNote: "Need checksums, older builds or a pre-version? Visit",
      releasesLinkText: "GitHub Releases",
      mountNote:
        "Mount supports S3 and Sonar Connect / Daemon only, starts off by default, and is not available on Android or iOS.",
      pluginNote:
        "Windows WebView2 Runtime and Linux WebKitGTK 4.1 are used only for optional third-party HTML preview plugins; built-in previews and editors do not depend on them.",
      signingNote:
        "macOS builds are signed with a Developer ID and notarized by Apple; Windows installers are signed through the SignPath Foundation.",
    },
    footer: {
      tagline:
        "Beyond Finder. A native file workspace for local drives, remote hosts, cloud storage, OS mounts and AI.",
      systemLabel: "SYSTEM / GO + MYGO / NATIVE GPU",
      columns: [
        {
          title: "Product",
          links: [
            { label: "Capabilities", href: "/#access" },
            { label: "Feature manual", href: "/features/" },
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
          title: "Engineering",
          links: [
            { label: "GitHub", href: "https://github.com/11ucas/Sonar", external: true },
            { label: "Issues", href: "https://github.com/11ucas/Sonar/issues", external: true },
            { label: "Performance gate", href: `${REPO}/docs/perf-gate.md`, external: true },
            { label: "MyGo UI engine", href: "https://mygo.run/zh", external: true },
          ],
        },
      ],
      copyright: "Sonar 1.0 · Go + MyGo · Apache-2.0",
    },
    palette: {
      placeholder: "Jump to a section or run an action (access, mount, mcp, theme, zh)...",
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
        openMcp: "Open AI Gateway (MCP)",
      },
    },
  },
};
