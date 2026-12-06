import type { Lang } from './assets';

export interface InstallTab {
  id: string;
  label: string;
  langBadge: string;
  command: string;
  note: string;
}

export interface SearchPrefixExample {
  prefix: string;
  label: string;
  query: string;
  summary: string;
  results: Array<{
    name: string;
    meta: string;
    tag: string;
  }>;
}

export interface SiteContent {
  metaTitle: string;
  nav: {
    features: string;
    foundation: string;
    plugins: string;
    install: string;
    docs: string;
    releases: string;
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
      id: 'workspace' | 'quickjump' | 'gallery';
      label: string;
      caption: string;
    }>;
    zoomHint: string;
  };
  trustStrip: {
    title: string;
    items: Array<{
      label: string;
      sub: string;
    }>;
  };
  coreSection: {
    title: string;
    subtitle: string;
    cards: [
      {
        eyebrow: string;
        title: string;
        description: string;
        bullets: string[];
      },
      {
        eyebrow: string;
        title: string;
        description: string;
        prefixes: SearchPrefixExample[];
      },
      {
        eyebrow: string;
        title: string;
        description: string;
        bullets: string[];
      },
      {
        eyebrow: string;
        title: string;
        description: string;
        formats: string[];
      }
    ];
  };
  foundationSection: {
    title: string;
    subtitle: string;
    cards: Array<{
      eyebrow: string;
      title: string;
      description: string;
      tag: string;
      screenshotKey?: 'addHost' | 'shortcuts' | 'aiSettings' | 'grid';
      codeSnippet?: string;
    }>;
  };
  ecosystemSection: {
    title: string;
    subtitle: string;
    groups: Array<{
      title: string;
      items: Array<{
        name: string;
        detail: string;
        badge: string;
      }>;
    }>;
  };
  metricsSection: {
    title: string;
    subtitle: string;
    metrics: Array<{
      value: string;
      label: string;
    }>;
    highlights: Array<{
      title: string;
      detail: string;
      tag: string;
    }>;
  };
  installSection: {
    title: string;
    subtitle: string;
    cards: Array<{
      title: string;
      badge: string;
      command: string;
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
    metaTitle: 'Sonar | 极简黑白灰跨平台智能文件管理器',
    nav: {
      features: '核心特性',
      foundation: '远程与架构',
      plugins: '预览矩阵',
      install: '安装下载',
      docs: '文档',
      releases: 'Releases',
      quickJumpLabel: 'Quick Jump',
      langToggle: 'EN',
      themeToLight: '切换到浅色模式',
      themeToDark: '切换到暗色模式',
    },
    hero: {
      eyebrowPrefix: 'Build with',
      eyebrowText: 'Go + MyGo GPU · v0.3.0',
      title: '极简黑白灰跨平台智能文件管理器',
      subtitle:
        '基于全栈 Go 与 MyGo GPU 原生渲染构建。集成本地 FTS5 全文检索、Ollama/OpenAI 智能整理、VSCode 式插件化预览与去中心化 mTLS 跨机互联。',
      primaryCta: '立即安装',
      secondaryCta: 'View on GitHub',
      releaseHint: 'macOS (.dmg/.zip) 与 Linux (.tar.gz) 预编译包同步发布于 GitHub Releases。',
      copyLabel: '复制',
      copiedLabel: '已复制',
      installTabs: [
        {
          id: 'macos',
          label: 'macOS',
          langBadge: 'bash',
          command: 'curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash',
          note: '自动识别 Apple Silicon / Intel，跳过浏览器 Gatekeeper 隔离。',
        },
        {
          id: 'linux',
          label: 'Linux',
          langBadge: 'bash',
          command: './install.sh --with-daemon',
          note: '从 Releases 下载 tar.gz 解压执行，可选启用 systemd 用户级守护进程。',
        },
        {
          id: 'go',
          label: 'Go 编译',
          langBadge: 'bash',
          command: 'CGO_ENABLED=0 go build -o bin/sonar ./cmd/sonar',
          note: '纯 Go 零 CGO 编译，单二进制约 18–20 MB，无重型前端运行时。',
        },
        {
          id: 'daemon',
          label: 'Daemon',
          langBadge: 'bash',
          command: './bin/sonar daemon --connect',
          note: '启动无头远程节点，生成 10 分钟一次性 Sonar Connect 邀请 URL 与二维码。',
        },
      ],
      previewTabs: [
        {
          id: 'workspace',
          label: '三栏工作区',
          caption: 'MyGo GPU 原生三栏 + 无缝内嵌代码预览',
        },
        {
          id: 'quickjump',
          label: '⌘K Quick Jump',
          caption: '毫秒级路径模糊匹配与 / # ? @ 前缀检索',
        },
        {
          id: 'gallery',
          label: 'GPU 缩略图画廊',
          caption: '真实 GPU 缩略图网格 + 原生 Inspector / 权限矩阵',
        },
      ],
      zoomHint: '点击截图放大查看',
    },
    trustStrip: {
      title: '面向原生桌面、本地 AI 与多设备互联的统一文件工作台',
      items: [
        { label: 'macOS', sub: 'arm64 / amd64' },
        { label: 'Linux', sub: 'GTK 3 + WebKitGTK' },
        { label: 'Pure Go', sub: 'CGO_ENABLED=0' },
        { label: 'SQLite FTS5', sub: '全文增量索引' },
        { label: 'Ollama / AI', sub: 'Local Only 围栏' },
        { label: 'Sonar Connect', sub: 'Cloudflare 中转' },
        { label: 'mTLS Daemon', sub: 'Ed25519 钉扎' },
        { label: 'SSH / S3 / R2', sub: '零部署挂载' },
      ],
    },
    coreSection: {
      title: '重新定义本地与跨机文件体验',
      subtitle: '克制的黑白灰界面之下，是从本地秒开检索到 AI 整理、多格式预览的完整链路。',
      cards: [
        {
          eyebrow: '01 · NATIVE GPU UI',
          title: '原生 GPU 三栏界面 + 按需 WebView',
          description:
            '侧边栏、多标签/双栏文件列表、真实 GPU 缩略图画廊与可点击编辑面包屑地址栏（⌘L）全部由 MyGo GPU 直接绘制；右侧预览区按需挂载 ui.WebView 并共享主题 Token，零白闪切换。',
          bullets: ['95% 黑白灰中性层级 + 5% 低饱和语义点缀', '支持原生图片检视器与交互式 chmod 权限矩阵', '默认 Dark 主题，同步提供对称 Light 浅色模式'],
        },
        {
          eyebrow: '02 · LAYERED INDEX & SEARCH',
          title: '本地分层索引 & ⌘K 模糊路径直达',
          description:
            '纯 Go SQLite（modernc.org/sqlite + FTS5）配合内存路径模糊匹配与 Frecency 热度排序。支持单手前缀语法直达目录、AI 标签、正文内容与远程主机。',
          prefixes: [
            {
              prefix: '/',
              label: '仅目录',
              query: '/int/pv',
              summary: '路径段模糊匹配目录，结合 Frecency 优先命中高频工作区',
              results: [
                { name: '~/projects/sonar/internal/preview', meta: '@local · 目录', tag: 'dir' },
                { name: '~/projects/sonar/internal/provider', meta: '@local · 目录', tag: 'dir' },
              ],
            },
            {
              prefix: '#',
              label: '分类 / 标签',
              query: '#code bridge',
              summary: '按 AI 分类或用户手动锁定标签筛选工作文档、票据与代码项目',
              results: [
                { name: 'internal/preview/manager.go', meta: '25.3 KB · #code', tag: '#code' },
                { name: 'internal/preview/archive.go', meta: '4.4 KB · #code', tag: '#code' },
              ],
            },
            {
              prefix: '?',
              label: '全文内容',
              query: '?modernc sqlite fts5',
              summary: '增量提取文本、Markdown、HTML、DOCX 与 PDF 正文写入 FTS5',
              results: [
                { name: 'internal/store/store.go', meta: '命中 FTS5 索引正文', tag: 'content' },
                { name: 'docs/architecture.md', meta: '命中第 42 行', tag: 'content' },
              ],
            },
            {
              prefix: '@',
              label: '远程联邦',
              query: '@linux-nas invoice',
              summary: '向在线 Daemon / Sonar Connect 主机实时联邦检索并支持离线快照',
              results: [
                { name: 'nas:/srv/archive/invoice_q4.pdf', meta: '@linux-nas · 在线', tag: '@host' },
                { name: 'nas:/srv/docs/ledger-2026.csv', meta: '@linux-nas · 快照', tag: '@host' },
              ],
            },
          ],
        },
        {
          eyebrow: '03 · PRIVACY-FIRST AI',
          title: 'AI 自动分类 & Diff 整理预览',
          description:
            '规则引擎预分类结合可插拔 OpenAI 兼容模型（默认本地 Ollama），支持 Local Only 模式与 never_upload_paths 隐私围栏。整理杂乱目录时先生成两列 Diff 预览，确认执行并支持 ⌘Z 整批撤销。',
          bullets: ['右键可手动修正并锁定文件分类', '默认本地 Ollama（127.0.0.1:11434），敏感目录永不上传', '支持目录树整理 Diff 预览 → 批量移动 → ⌘Z 回滚'],
        },
        {
          eyebrow: '04 · VSCODE-STYLE PREVIEW',
          title: '类 VSCode 插件化多格式预览',
          description:
            '内置 6 大核心预览插件覆盖日常研发与办公格式，同时支持 ~/.config/sonar/plugins/ 第三方扩展与 config.toml CLI 适配器，并支持代码轻量编辑与 mtime 冲突保护。',
          formats: ['Code (轻量编辑 + mtime 保护)', 'Markdown + KaTeX', 'Image / Audio / Video (HTTP Range)', 'PDF (pdf.js)', 'CSV / JSON / Excel 表格', 'Zip / Tar / 7z / RAR 压缩树'],
        },
      ],
    },
    foundationSection: {
      title: '面向多设备与远程存储的底层基座',
      subtitle: '从单机工具走向跨设备互联，依然维持单二进制的简洁与可控。',
      cards: [
        {
          eyebrow: 'CONNECTIVITY · v0.3',
          title: '去中心化 Sonar Connect & 无头 mTLS Daemon',
          description:
            '支持无头 mTLS sonar daemon（6 位一次性配对码 + Ed25519 证书指纹钉扎），以及基于 Cloudflare 中转的 10 分钟一次性邀请 URL 与二维码接入，实现跨主机流式传输与实时 @host 联邦搜索。',
          tag: 'mTLS 1.3 · Ed25519',
          screenshotKey: 'addHost',
        },
        {
          eyebrow: 'STORAGE PROVIDERS',
          title: '零部署 SSH / SFTP & S3 / R2 对象存储',
          description:
            '无需在远端安装任何服务端即可浏览 SSH/SFTP 目录；原生支持 AWS S3、Cloudflare R2 与自定义 S3 端点，支持起始前缀限定、只读模式、条件安全替换及系统钥匙串凭据存储。',
          tag: 'SSH · SFTP · S3 · R2',
          screenshotKey: 'aiSettings',
        },
        {
          eyebrow: 'ZERO-CGO BINARY',
          title: '纯 Go 零 CGO 单二进制跨平台构建',
          description:
            '默认 CGO_ENABLED=0 编译，产出 18–20 MB 单体可执行文件，不捆绑 Electron 或重型浏览器运行时；GitHub Actions 自动在原生 macOS 与 Linux runner 上产出双架构安装包。',
          tag: '18–20 MB · CGO=0',
          codeSnippet: `CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build ./cmd/sonar
CGO_ENABLED=0 GOOS=linux  GOARCH=amd64 go build ./cmd/sonar`,
        },
        {
          eyebrow: 'CUSTOMIZATION & MOBILE',
          title: '全快捷键自定义 & Android 核心导出层',
          description:
            '在「设置 → 快捷键」实时搜索、录制或清空热键，自动写入 config.toml 的 [shortcuts] 表；Cmd/Ctrl+/ 速查面板随时可见，同时在 cmd/mobile 提供 gomobile Android 核心导出。',
          tag: '[shortcuts] · gomobile',
          screenshotKey: 'shortcuts',
        },
      ],
    },
    ecosystemSection: {
      title: '内置预览引擎与存储后端矩阵',
      subtitle: '开箱即用的多格式预览与跨协议访问能力，全部集成在同一极简工作台中。',
      groups: [
        {
          title: '内置预览插件（6）',
          items: [
            { name: 'Code', detail: '语法高亮 · 显式开关轻编辑 · mtime 冲突检测', badge: 'built-in' },
            { name: 'Markdown', detail: 'GFM 渲染 · KaTeX 公式 · 代码块高亮', badge: 'built-in' },
            { name: 'Media', detail: '缩放/平移/旋转 · 棋盘格 · HTTP Range 流式音视频', badge: 'built-in' },
            { name: 'PDF', detail: '内置 pdf.js 渲染 · 页码与缩放控制', badge: 'built-in' },
            { name: 'Table & JSON', detail: 'CSV / Excel / 结构化 JSON 表格视图', badge: 'built-in' },
            { name: 'Archive', detail: 'Zip / Tar / 7z / RAR 压缩包目录树直览', badge: 'built-in' },
          ],
        },
        {
          title: '存储后端与 AI 引擎',
          items: [
            { name: 'Local FS', detail: 'fsnotify 目录监听 · macOS 原生标签 · iCloud 状态识别', badge: 'provider' },
            { name: 'mTLS Daemon', detail: 'Ed25519 指纹钉扎 · 离线快照 · 跨机流式拷贝', badge: 'provider' },
            { name: 'Sonar Connect', detail: 'Cloudflare Worker 中转 · 10 分钟一次性 URL/二维码', badge: 'relay' },
            { name: 'SSH / SFTP', detail: '零部署远端接入 · 系统钥匙串保存凭据', badge: 'provider' },
            { name: 'AWS S3 / R2', detail: '前缀分页浏览 · 只读模式 · 条件写入保护', badge: 'provider' },
            { name: 'Local Ollama / OpenAI', detail: '规则预分类 + LLM 增强 · never_upload_paths 围栏', badge: 'ai' },
          ],
        },
      ],
    },
    metricsSection: {
      title: '为速度、隐私与长期可维护性而设计',
      subtitle: '不依靠夸大宣传，以下每一项数字和机制都可以直接在仓库源码中验证。',
      metrics: [
        { value: '0 CGO', label: '纯 Go 静态编译依赖' },
        { value: '18–20 MB', label: '跨平台单二进制体积' },
        { value: '6', label: '内置 VSCode 式预览插件' },
        { value: '4', label: 'Quick Jump 检索前缀 (/ # ? @)' },
      ],
      highlights: [
        {
          title: '60/120fps 虚拟滚动列表',
          detail: 'MyGo GPU 仅渲染可视区窗口切片（N + 4 行），面对十万级文件目录依然保持 32px 紧凑行高的流畅滑动。',
          tag: 'internal/ui',
        },
        {
          title: 'WebView 零白闪主题注入',
          detail: '创建 ui.WebView 时即同步 --bg-canvas，并通过 Loopback Bridge 实时注入 Design Tokens，切主题零闪烁。',
          tag: 'internal/preview',
        },
        {
          title: '敏感路径隐私围栏',
          detail: '支持 Local Only 模式与 never_upload_paths（如 ~/.ssh、~/.gnupg、~/.aws），确保隐私文件绝不离开本机。',
          tag: 'internal/ai',
        },
        {
          title: '非破坏性整批整理回滚',
          detail: 'AI 目录整理必须先经过两列 Diff 预览确认；执行后的整批移动操作支持 ⌘Z 一键撤销恢复原路径。',
          tag: 'internal/fileops',
        },
        {
          title: 'CLI 与无头守护同源',
          detail: '同一份二进制既可打开桌面 GUI，也能跑 sonar index / search / classify / organize / daemon。',
          tag: 'cmd/sonar',
        },
        {
          title: '开放插件与脚本适配器',
          detail: '除内置 6 大插件外，可将自定义 HTML/WebView 插件放入 ~/.config/sonar/plugins/ 或通过 config.toml 扩展。',
          tag: 'plugins/',
        },
      ],
    },
    installSection: {
      title: '快速安装与运行',
      subtitle: '支持 macOS 与 Linux 一键安装或直接下载预编译包，也可以一行命令从源码零 CGO 构建。',
      cards: [
        {
          title: 'macOS 一键安装（推荐）',
          badge: 'Apple Silicon / Intel',
          command: 'curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash',
          description: '自动识别架构、拉取最新发布包并安装到 Applications，避免浏览器下载触发 Gatekeeper 隔离。',
        },
        {
          title: 'Linux 安装包与守护进程',
          badge: 'amd64 / arm64',
          command: 'tar -xzf sonar-0.3.0-linux-amd64.tar.gz && ./install.sh --with-daemon',
          description: '运行时仅需 GTK 3 与 WebKitGTK 4.1；加 --with-daemon 可同步启用 systemd --user 后台服务。',
        },
        {
          title: '从源码编译与运行 CLI',
          badge: 'Go 1.27+',
          command: 'CGO_ENABLED=0 go build -o bin/sonar ./cmd/sonar && ./bin/sonar',
          description: '本地编译产出单一可执行文件，也可直接执行 ./bin/sonar daemon --connect 暴露远程节点。',
        },
      ],
      releasesNote: '需要直接下载 .dmg、.zip 或 .tar.gz？前往',
      releasesLinkText: 'GitHub Releases 查看全部产物与校验和',
      macosNote: '若通过浏览器手动下载 macOS ad-hoc 签名版被拦截，可执行一次 xattr -cr /Applications/Sonar.app；需要长期固定完全磁盘访问权限可使用仓库内的本机固定签名构建脚本。',
    },
    openSourceSection: {
      title: '开放源码，持续演进',
      subtitle: 'Sonar 在 GitHub 公开开发，所有测试、跨平台打包、Alpha 预览版与更新日志均通过自动化流水线公开构建。欢迎提交 Issue、体验 Alpha 构建或参与贡献。',
      primaryCta: '查看 GitHub 仓库',
      secondaryCta: '提交 Issue / 反馈',
    },
    bottomCta: {
      title: '准备好以极简方式掌控本地与远程文件了吗？',
      subtitle: '一个 18 MB 的纯 Go 原生应用，让搜索、预览、整理与跨机访问回到应有的速度。',
      primaryCta: '立即安装 Sonar',
      secondaryCta: '阅读架构文档',
    },
    footer: {
      tagline: '极简黑白灰跨平台智能文件管理器 · Go + MyGo GPU',
      columns: [
        {
          title: '产品模块',
          links: [
            { label: '核心特性', href: '#features' },
            { label: '远程互联', href: '#foundation' },
            { label: '预览矩阵', href: '#plugins' },
            { label: '快速安装', href: '#install' },
          ],
        },
        {
          title: '文档与规范',
          links: [
            { label: 'README 说明', href: 'https://github.com/11ucas/Sonar/blob/main/README.md', external: true },
            { label: '系统架构设计', href: 'https://github.com/11ucas/Sonar/blob/main/docs/architecture.md', external: true },
            { label: 'UI 设计规范', href: 'https://github.com/11ucas/Sonar/blob/main/docs/ui-design.md', external: true },
            { label: '中转服务说明', href: 'https://github.com/11ucas/Sonar/blob/main/connectivity/README.md', external: true },
          ],
        },
        {
          title: '版本与社区',
          links: [
            { label: 'GitHub 仓库', href: 'https://github.com/11ucas/Sonar', external: true },
            { label: 'GitHub Releases', href: 'https://github.com/11ucas/Sonar/releases', external: true },
            { label: 'Issues 反馈', href: 'https://github.com/11ucas/Sonar/issues', external: true },
            { label: 'MyGo UI 引擎', href: 'https://mygo.run/zh', external: true },
          ],
        },
      ],
      copyright: 'Sonar v0.3.0 · Built with Go & MyGo · Open Source on GitHub (11ucas/Sonar)',
    },
    palette: {
      placeholder: '输入命令或跳转区块（如 install、connect、theme、en）...',
      sectionJump: '页面跳转',
      sectionAction: '快捷操作',
      footerHint: '↑↓ 选择 · ↵ 执行 · Esc 关闭',
      noResults: '没有匹配的命令或区块',
      actions: {
        copyMac: '复制 macOS 一键安装命令',
        copyLinux: '复制 Linux 安装命令',
        toggleLang: '切换界面语言为 English',
        toggleTheme: '切换深色 / 浅色外观',
        openGithub: '打开 GitHub 仓库 (11ucas/Sonar)',
        openReleases: '打开 GitHub Releases 下载页',
      },
    },
  },
  en: {
    metaTitle: 'Sonar | Minimalist Monochrome AI File Manager',
    nav: {
      features: 'Features',
      foundation: 'Remote & Core',
      plugins: 'Plugins',
      install: 'Install',
      docs: 'Docs',
      releases: 'Releases',
      quickJumpLabel: 'Quick Jump',
      langToggle: '中文',
      themeToLight: 'Switch to Light theme',
      themeToDark: 'Switch to Dark theme',
    },
    hero: {
      eyebrowPrefix: 'Built with',
      eyebrowText: 'Go + MyGo GPU · v0.3.0',
      title: 'Minimalist Monochrome File Manager',
      subtitle:
        'A cross-platform desktop file manager for macOS and Linux powered by full-stack Go and MyGo GPU. Local SQLite FTS5 search, privacy-first AI organization, VSCode-style preview plugins, and decentralized mTLS connectivity.',
      primaryCta: 'Get Started',
      secondaryCta: 'View on GitHub',
      releaseHint: 'Prebuilt macOS (.dmg/.zip) and Linux (.tar.gz) binaries are published on GitHub Releases.',
      copyLabel: 'Copy',
      copiedLabel: 'Copied',
      installTabs: [
        {
          id: 'macos',
          label: 'macOS',
          langBadge: 'bash',
          command: 'curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash',
          note: 'Auto-detects Apple Silicon / Intel and avoids browser Gatekeeper quarantine.',
        },
        {
          id: 'linux',
          label: 'Linux',
          langBadge: 'bash',
          command: './install.sh --with-daemon',
          note: 'Extract the release tarball and run install.sh; optionally enables systemd --user daemon.',
        },
        {
          id: 'go',
          label: 'Go Build',
          langBadge: 'bash',
          command: 'CGO_ENABLED=0 go build -o bin/sonar ./cmd/sonar',
          note: 'Pure-Go zero-CGO compilation producing a single 18–20 MB binary.',
        },
        {
          id: 'daemon',
          label: 'Daemon',
          langBadge: 'bash',
          command: './bin/sonar daemon --connect',
          note: 'Starts a headless remote node and generates a 10-min one-time Sonar Connect URL & QR code.',
        },
      ],
      previewTabs: [
        {
          id: 'workspace',
          label: '3-Pane Workspace',
          caption: 'Native MyGo GPU 3-pane workspace with seamless inline code preview',
        },
        {
          id: 'quickjump',
          label: '⌘K Quick Jump',
          caption: 'Instant fuzzy path matching with / # ? @ prefix filters',
        },
        {
          id: 'gallery',
          label: 'GPU Grid Gallery',
          caption: 'Hardware-accelerated thumbnail grid with Inspector & chmod matrix',
        },
      ],
      zoomHint: 'Click screenshot to zoom',
    },
    trustStrip: {
      title: 'Unified native file workspace for desktop speed, local AI, and remote nodes',
      items: [
        { label: 'macOS', sub: 'arm64 / amd64' },
        { label: 'Linux', sub: 'GTK 3 + WebKitGTK' },
        { label: 'Pure Go', sub: 'CGO_ENABLED=0' },
        { label: 'SQLite FTS5', sub: 'Incremental index' },
        { label: 'Ollama / AI', sub: 'Local Only fence' },
        { label: 'Sonar Connect', sub: 'Cloudflare Relay' },
        { label: 'mTLS Daemon', sub: 'Ed25519 pinning' },
        { label: 'SSH / S3 / R2', sub: 'Zero-deploy mount' },
      ],
    },
    coreSection: {
      title: 'Redefining local & remote file navigation',
      subtitle: 'Beneath a disciplined monochrome surface lies a complete pipeline from instant search to AI cleanup and rich preview.',
      cards: [
        {
          eyebrow: '01 · NATIVE GPU UI',
          title: 'Native GPU 3-Pane Shell + On-Demand WebView',
          description:
            'Sidebar, multi-tab & split file panes, GPU thumbnail gallery, and editable breadcrumbs (⌘L) are rendered natively by MyGo GPU. Rich media mounts an embedded ui.WebView synced to host theme tokens with zero white flash.',
          bullets: ['95% neutral grayscale hierarchy + 5% restrained micro-accents', 'Native image inspector with interactive chmod permission matrix', 'Monochrome Dark default with symmetric Light theme support'],
        },
        {
          eyebrow: '02 · LAYERED INDEX & SEARCH',
          title: 'Layered Local Index & ⌘K Fuzzy Quick Jump',
          description:
            'Pure-Go SQLite (modernc.org/sqlite + FTS5) combined with in-memory fuzzy path matching and Frecency ranking. Filter directories, AI tags, file contents, and remote hosts with single-character prefixes.',
          prefixes: [
            {
              prefix: '/',
              label: 'Dirs Only',
              query: '/int/pv',
              summary: 'Fuzzy-matches directory segments ranked by Frecency access history',
              results: [
                { name: '~/projects/sonar/internal/preview', meta: '@local · Folder', tag: 'dir' },
                { name: '~/projects/sonar/internal/provider', meta: '@local · Folder', tag: 'dir' },
              ],
            },
            {
              prefix: '#',
              label: 'AI / Tags',
              query: '#code bridge',
              summary: 'Filters by AI category or user-locked tags across workspaces',
              results: [
                { name: 'internal/preview/manager.go', meta: '25.3 KB · #code', tag: '#code' },
                { name: 'internal/preview/archive.go', meta: '4.4 KB · #code', tag: '#code' },
              ],
            },
            {
              prefix: '?',
              label: 'Full-Text',
              query: '?modernc sqlite fts5',
              summary: 'Queries incrementally extracted text from Code, Markdown, HTML, DOCX, and PDF',
              results: [
                { name: 'internal/store/store.go', meta: 'Matched in FTS5 body', tag: 'content' },
                { name: 'docs/architecture.md', meta: 'Matched line 42', tag: 'content' },
              ],
            },
            {
              prefix: '@',
              label: 'Remote Host',
              query: '@linux-nas invoice',
              summary: 'Live federated search across connected daemons with offline metadata snapshots',
              results: [
                { name: 'nas:/srv/archive/invoice_q4.pdf', meta: '@linux-nas · Online', tag: '@host' },
                { name: 'nas:/srv/docs/ledger-2026.csv', meta: '@linux-nas · Snapshot', tag: '@host' },
              ],
            },
          ],
        },
        {
          eyebrow: '03 · PRIVACY-FIRST AI',
          title: 'AI Auto-Classification & Diff Organize Preview',
          description:
            'Rule-based pre-classification paired with pluggable OpenAI-compatible models (defaulting to local Ollama). Supports Local Only mode, never_upload_paths privacy fencing, two-column Diff preview, and full batch undo with ⌘Z.',
          bullets: ['Right-click to override and lock categories manually', 'Defaults to local Ollama (127.0.0.1:11434) with strict path fencing', 'Non-destructive Diff preview → batch move → ⌘Z full rollback'],
        },
        {
          eyebrow: '04 · VSCODE-STYLE PREVIEW',
          title: 'Pluginized Multi-Format Preview',
          description:
            'Ships with 6 built-in preview plugins covering daily engineering and media workflows, plus third-party plugin loading from ~/.config/sonar/plugins/ and lightweight code editing with mtime conflict detection.',
          formats: ['Code (light edit + mtime guard)', 'Markdown + KaTeX', 'Media (zoom/pan + HTTP Range)', 'PDF (pdf.js)', 'CSV / JSON / Excel Table', 'Zip / Tar / 7z / RAR Tree'],
        },
      ],
    },
    foundationSection: {
      title: 'A shared foundation across devices & storage',
      subtitle: 'Built to bridge local drives, headless home servers, SSH boxes, and S3 buckets in one 18–20 MB binary.',
      cards: [
        {
          eyebrow: 'CONNECTIVITY · v0.3',
          title: 'Decentralized Sonar Connect & mTLS Daemon',
          description:
            'Pair headless nodes via mTLS sonar daemon (6-digit one-time pairing code + Ed25519 certificate pinning) or Cloudflare-backed 10-minute single-use invite URLs & QR codes, enabling cross-host streaming transfers and @all federated search.',
          tag: 'mTLS 1.3 · Ed25519',
          screenshotKey: 'addHost',
        },
        {
          eyebrow: 'STORAGE PROVIDERS',
          title: 'Zero-Deploy SSH / SFTP & S3 / R2 Buckets',
          description:
            'Browse SSH/SFTP hosts with zero server installation. Connect AWS S3, Cloudflare R2, or custom S3 endpoints with prefix scoping, read-only mode, conditional safe overwrites, and OS keyring credential storage.',
          tag: 'SSH · SFTP · S3 · R2',
          screenshotKey: 'aiSettings',
        },
        {
          eyebrow: 'ZERO-CGO BINARY',
          title: 'Pure-Go Zero-CGO Single Binary',
          description:
            'Compiles with CGO_ENABLED=0 into an 18–20 MB executable without Electron or bundled Chromium. GitHub Actions continuously builds native macOS and Linux release packages for both amd64 and arm64.',
          tag: '18–20 MB · CGO=0',
          codeSnippet: `CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build ./cmd/sonar
CGO_ENABLED=0 GOOS=linux  GOARCH=amd64 go build ./cmd/sonar`,
        },
        {
          eyebrow: 'CUSTOMIZATION & MOBILE',
          title: 'Custom Shortcuts & Android Core Export',
          description:
            'Search, record, clear, or reset every action binding live in Settings → Shortcuts, persisted under [shortcuts] in config.toml. Includes a gomobile Android core export layer in cmd/mobile.',
          tag: '[shortcuts] · gomobile',
          screenshotKey: 'shortcuts',
        },
      ],
    },
    ecosystemSection: {
      title: 'Built-in preview plugins & storage backends',
      subtitle: 'Everything needed to inspect files and traverse local or remote systems out of the box.',
      groups: [
        {
          title: 'Built-in Preview Plugins (6)',
          items: [
            { name: 'Code', detail: 'Syntax highlight · explicit Edit toggle · mtime guard', badge: 'built-in' },
            { name: 'Markdown', detail: 'GFM rendering · KaTeX math · fenced code blocks', badge: 'built-in' },
            { name: 'Media', detail: 'Wheel zoom / pan / rotate · checkerboard · HTTP Range', badge: 'built-in' },
            { name: 'PDF', detail: 'Bundled pdf.js viewer · page & zoom controls', badge: 'built-in' },
            { name: 'Table & JSON', detail: 'CSV / Excel spreadsheets & structured JSON', badge: 'built-in' },
            { name: 'Archive', detail: 'Inspect Zip / Tar / 7z / RAR trees without extracting', badge: 'built-in' },
          ],
        },
        {
          title: 'Storage Backends & AI Engines',
          items: [
            { name: 'Local FS', detail: 'fsnotify watcher · macOS native tags · iCloud dataless state', badge: 'provider' },
            { name: 'mTLS Daemon', detail: 'Ed25519 pinning · offline snapshot cache · stream copy', badge: 'provider' },
            { name: 'Sonar Connect', detail: 'Cloudflare Worker relay · 10-min single-use URL / QR', badge: 'relay' },
            { name: 'SSH / SFTP', detail: 'Zero-deploy remote access · OS keyring secrets', badge: 'provider' },
            { name: 'AWS S3 / R2', detail: 'Prefix pagination · read-only toggle · conditional writes', badge: 'provider' },
            { name: 'Local Ollama / OpenAI', detail: 'Rule pre-filter + LLM · never_upload_paths fence', badge: 'ai' },
          ],
        },
      ],
    },
    metricsSection: {
      title: 'Engineered for speed, privacy, and clarity',
      subtitle: 'No inflated vanity metrics — every figure below reflects verifiable properties in the repository.',
      metrics: [
        { value: '0 CGO', label: 'Pure-Go static build dependencies' },
        { value: '18–20 MB', label: 'Cross-platform single binary size' },
        { value: '6', label: 'Built-in VSCode-style preview plugins' },
        { value: '4', label: 'Quick Jump query prefixes (/ # ? @)' },
      ],
      highlights: [
        {
          title: '60/120fps Virtualized File List',
          detail: 'MyGo GPU renders only visible viewport slices (N + 4 rows), keeping compact 32px rows fluid across 100k+ entry directories.',
          tag: 'internal/ui',
        },
        {
          title: 'Zero-Flash WebView Token Sync',
          detail: 'Initializes ui.WebView with --bg-canvas and injects theme CSS tokens via the Loopback Bridge with instant live theme switching.',
          tag: 'internal/preview',
        },
        {
          title: 'never_upload_paths Privacy Fence',
          detail: 'Run completely offline with Local Only mode and block paths like ~/.ssh, ~/.gnupg, or ~/.aws from ever leaving your machine.',
          tag: 'internal/ai',
        },
        {
          title: 'Diff Preview & ⌘Z Batch Rollback',
          detail: 'Every AI organization pass requires explicit two-column Diff review before moving files, and remains undoable as a single batch.',
          tag: 'internal/fileops',
        },
        {
          title: 'Desktop & Headless CLI in One Binary',
          detail: 'Use the exact same binary for GUI browsing or CLI workflows: sonar index, search, classify, organize, and daemon.',
          tag: 'cmd/sonar',
        },
        {
          title: 'Extensible Plugin & Adapter Hooks',
          detail: 'Drop custom WebView plugins into ~/.config/sonar/plugins/ or configure external CLI preview adapters in config.toml.',
          tag: 'plugins/',
        },
      ],
    },
    installSection: {
      title: 'Start using Sonar in seconds',
      subtitle: 'Install via one-line shell script, download prebuilt release archives, or compile from source with zero CGO.',
      cards: [
        {
          title: 'macOS One-Line Installer',
          badge: 'Apple Silicon / Intel',
          command: 'curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash',
          description: 'Detects arm64/amd64 automatically, fetches the latest release, and installs Sonar.app without browser quarantine.',
        },
        {
          title: 'Linux Tarball & Systemd Daemon',
          badge: 'amd64 / arm64',
          command: 'tar -xzf sonar-0.3.0-linux-amd64.tar.gz && ./install.sh --with-daemon',
          description: 'Requires GTK 3 & WebKitGTK 4.1. Add --with-daemon to enable the user-level sonar-daemon systemd service.',
        },
        {
          title: 'Build from Source & Run Daemon',
          badge: 'Go 1.27+',
          command: 'CGO_ENABLED=0 go build -o bin/sonar ./cmd/sonar && ./bin/sonar',
          description: 'Produces a self-contained single binary; run ./bin/sonar daemon --connect to expose a headless remote node.',
        },
      ],
      releasesNote: 'Looking for direct .dmg, .zip, or .tar.gz downloads?',
      releasesLinkText: 'Browse all builds & SHA256SUMS on GitHub Releases',
      macosNote: 'If macOS Gatekeeper blocks a manually downloaded ad-hoc build, run xattr -cr /Applications/Sonar.app once, or use the repo local fixed-signing build script for persistent Full Disk Access permissions.',
    },
    openSourceSection: {
      title: 'Open source on GitHub',
      subtitle: 'Sonar is developed openly on GitHub with automated multi-platform CI, Alpha prereleases per feature branch, and batched release changelogs.',
      primaryCta: 'Explore on GitHub',
      secondaryCta: 'Open an Issue',
    },
    bottomCta: {
      title: 'Start navigating files at the speed of thought',
      subtitle: 'One 18 MB pure-Go application uniting local speed, AI organization, and decentralized remote access.',
      primaryCta: 'Install Sonar',
      secondaryCta: 'Read Architecture Docs',
    },
    footer: {
      tagline: 'Minimalist Monochrome Cross-Platform AI File Manager · Go + MyGo GPU',
      columns: [
        {
          title: 'Product',
          links: [
            { label: 'Core Features', href: '#features' },
            { label: 'Remote & Architecture', href: '#foundation' },
            { label: 'Preview Matrix', href: '#plugins' },
            { label: 'Install', href: '#install' },
          ],
        },
        {
          title: 'Documentation',
          links: [
            { label: 'README', href: 'https://github.com/11ucas/Sonar/blob/main/README.md', external: true },
            { label: 'Architecture', href: 'https://github.com/11ucas/Sonar/blob/main/docs/architecture.md', external: true },
            { label: 'UI Design Spec', href: 'https://github.com/11ucas/Sonar/blob/main/docs/ui-design.md', external: true },
            { label: 'Sonar Connect Relay', href: 'https://github.com/11ucas/Sonar/blob/main/connectivity/README.md', external: true },
          ],
        },
        {
          title: 'Community',
          links: [
            { label: 'GitHub Repo', href: 'https://github.com/11ucas/Sonar', external: true },
            { label: 'Releases', href: 'https://github.com/11ucas/Sonar/releases', external: true },
            { label: 'Issues', href: 'https://github.com/11ucas/Sonar/issues', external: true },
            { label: 'MyGo GPU UI', href: 'https://mygo.run/zh', external: true },
          ],
        },
      ],
      copyright: 'Sonar v0.3.0 · Built with Go & MyGo · Open Source on GitHub (11ucas/Sonar)',
    },
    palette: {
      placeholder: 'Jump to section or run command (install, connect, theme, zh)...',
      sectionJump: 'Jump to Section',
      sectionAction: 'Quick Actions',
      footerHint: '↑↓ Navigate · ↵ Execute · Esc Close',
      noResults: 'No matching section or action',
      actions: {
        copyMac: 'Copy macOS one-line install command',
        copyLinux: 'Copy Linux install command',
        toggleLang: 'Switch interface language to 简体中文',
        toggleTheme: 'Toggle Dark / Light appearance',
        openGithub: 'Open GitHub repository (11ucas/Sonar)',
        openReleases: 'Open GitHub Releases',
      },
    },
  },
};
