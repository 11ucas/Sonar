import type { Lang } from "./assets";

export interface PerformanceData {
  eyebrow: string;
  title: string;
  subtitle: string;
  metrics: Array<{ value: string; label: string; detail: string }>;
  comparison: {
    title: string;
    subtitle: string;
    sonarLabel: string;
    sonarSub: string;
    sonarMemory: string;
    sonarSize: string;
    electronLabel: string;
    electronSub: string;
    electronMemory: string;
    electronSize: string;
    memoryCaption: string;
    sizeCaption: string;
    note: string;
  };
  platformsCard: {
    title: string;
    subtitle: string;
    viewShot: string;
    tabs: Array<{
      id: "macos" | "windows" | "linux";
      name: string;
      badge: string;
      highlights: string[];
    }>;
  };
  footnote: string;
}

export interface DeviceNode {
  id: "mac" | "windows" | "linux" | "android";
  name: string;
  osLabel: string;
  role: string;
  transportLan: { label: string; latency: string; detail: string; kind: "lan" | "ssh" };
  transportWan: { label: string; latency: string; detail: string; kind: "relay" | "ssh" };
  path: string;
  files: Array<{ name: string; meta: string; kind: "folder" | "code" | "image" | "doc" }>;
}

export interface DevicesTopologyData {
  eyebrow: string;
  title: string;
  subtitle: string;
  networkModeLabel: string;
  lanLabel: string;
  wanLabel: string;
  leftColumnTitle: string;
  centerTitle: string;
  centerSub: string;
  rightColumnTitle: string;
  openLocalFeel: string;
  devices: DeviceNode[];
}

export interface ScenarioItem {
  id: "mac-win" | "desktop-android" | "desktop-linux";
  tabLabel: string;
  badge: string;
  title: string;
  pain: string;
  steps: Array<{ step: string; title: string; desc: string }>;
  highlights: string[];
  visualHint: string;
  watchVideoLabel: string;
}

export interface ScenariosData {
  eyebrow: string;
  title: string;
  subtitle: string;
  androidPairUi: {
    desktopTitle: string;
    desktopDesc: string;
    qrStatus: string;
    phoneTitle: string;
    phoneFolder: string;
    phoneStatus: string;
    connectedBadge: string;
    sampleFiles: Array<{ name: string; size: string }>;
  };
  items: ScenarioItem[];
}

export interface StorageProviderDemo {
  id: "aws" | "r2" | "oss" | "cos" | "kodo" | "tos" | "custom";
  name: string;
  badge: string;
  region: string;
  bucket: string;
  endpoint: string;
  conditionalWrite: boolean;
  publicBase: string;
  files: Array<{
    name: string;
    size: string;
    updated: string;
    kind: "folder" | "image" | "archive" | "code";
  }>;
}

export interface ObjectStorageData {
  eyebrow: string;
  title: string;
  subtitle: string;
  providerLabel: string;
  endpointLabel: string;
  conditionalOn: string;
  conditionalPrecheck: string;
  copyUrl: string;
  copyTempUrl: string;
  copied: string;
  viewRealShots: string;
  presetsShotLabel: string;
  browseShotLabel: string;
  providers: StorageProviderDemo[];
}

export interface SplitLayoutData {
  eyebrow: string;
  title: string;
  subtitle: string;
  dragHint: string;
  dropZoneLabel: string;
  watchVideoLabel: string;
  modes: Array<{
    id: "vertical" | "horizontal" | "drag-tri" | "preview-split";
    label: string;
    desc: string;
  }>;
  highlights: Array<{ title: string; desc: string }>;
}

export interface PreviewEditData {
  eyebrow: string;
  title: string;
  subtitle: string;
  tabs: Array<{
    id: "markdown" | "code" | "archive" | "image";
    label: string;
    shortDesc: string;
  }>;
  markdown: {
    title: string;
    desc: string;
    wysiwygLabel: string;
    sourceLabel: string;
    savedBadge: string;
    calloutTitle: string;
    calloutBody: string;
    checklistHint: string;
    bullets: string[];
  };
  code: {
    title: string;
    desc: string;
    saveBtn: string;
    savedBtn: string;
    encodingBadge: string;
    bullets: string[];
  };
  archive: {
    title: string;
    desc: string;
    col1Title: string;
    col2Title: string;
    col3Title: string;
    noExtractBadge: string;
    bullets: string[];
  };
  image: {
    title: string;
    desc: string;
    rotateLabel: string;
    flipLabel: string;
    cropLabel: string;
    formatLabel: string;
    qualityLabel: string;
    exifBadge: string;
    originalSize: string;
    watchPreviewVideo: string;
    bullets: string[];
  };
  moreFormatsLabel: string;
  moreFormats: string[];
}

export interface QuickJumpSample {
  id: string;
  name: string;
  path: string;
  host: string;
  hostBadge: string;
  kind: "folder" | "file";
  tag?: { label: string; color: string };
  snippet?: string;
  size: string;
  updated: string;
}

export interface QuickJumpDemoData {
  eyebrow: string;
  title: string;
  subtitle: string;
  placeholder: string;
  tryPromptsLabel: string;
  prefixes: Array<{ token: string; label: string; sampleQuery: string }>;
  emptyState: string;
  matchedIn: string;
  watchVideoLabel: string;
  samples: QuickJumpSample[];
}

export interface CraftDetailsData {
  eyebrow: string;
  title: string;
  subtitle: string;
  items: Array<{
    id: string;
    title: string;
    tag: string;
    description: string;
  }>;
}

export interface ShowcaseContent {
  sectionNav: Array<{ id: string; label: string }>;
  performance: PerformanceData;
  topology: DevicesTopologyData;
  scenarios: ScenariosData;
  storage: ObjectStorageData;
  splitLayout: SplitLayoutData;
  previewEdit: PreviewEditData;
  quickJump: QuickJumpDemoData;
  craftDetails: CraftDetailsData;
}

export const showcaseByLang: Record<Lang, ShowcaseContent> = {
  zh: {
    sectionNav: [
      { id: "performance", label: "原生性能" },
      { id: "devices", label: "多设备互联" },
      { id: "scenarios", label: "互联场景" },
      { id: "storage", label: "对象存储" },
      { id: "split", label: "多 Tab 分屏" },
      { id: "preview-edit", label: "预览与编辑" },
      { id: "search", label: "全局搜索" },
    ],
    performance: {
      eyebrow: "01 · 原生 GPU 渲染",
      title: "原生 GPU 渲染，快得不像跨平台应用。",
      subtitle:
        "告别 Electron 动辄数百 MB 的内存开销与启动卡顿。Sonar 用 Go 与 MyGo 直接驱动原生 GPU 绘制，在 macOS、Windows 与 Linux 上提供一致的极速体验。",
      metrics: [
        {
          value: "154 ms",
          label: "冷启动到首帧",
          detail: "全新数据目录 · 3 次中位数",
        },
        {
          value: "~137 MiB",
          label: "启动后空闲内存",
          detail: "无 Electron · 无捆绑 Chromium",
        },
        {
          value: "9.6 ms",
          label: "20 万路径模糊搜索",
          detail: "核心引擎 p50（p95 仅 11.4 ms）",
        },
        {
          value: "35.7 MiB",
          label: "单文件体积",
          detail: "纯 Go CGO_ENABLED=0 构建",
        },
      ],
      comparison: {
        title: "轻量架构，按需加载",
        subtitle:
          "主界面全部原生 GPU 绘制，仅在预览富媒体或编辑文档时按需复用单个系统 WebView，后台静默不吃资源。",
        sonarLabel: "Sonar（Go + MyGo 原生 GPU）",
        sonarSub: "单可执行文件 · 复用系统 WebView",
        sonarMemory: "~137 MiB RSS",
        sonarSize: "35.7 MiB",
        electronLabel: "典型 Electron 桌面客户端",
        electronSub: "内置独立 Chromium + Node 运行时",
        electronMemory: "常驻 400–800+ MiB",
        electronSize: "150–300+ MiB",
        memoryCaption: "典型空闲内存占用对比（越低越轻）",
        sizeCaption: "发行包体量对比（越小越省空间）",
        note: "Electron 区间为常见桌面工具公开量级参考，Sonar 为实测数据。",
      },
      platformsCard: {
        title: "一套交互，三端桌面原生运行",
        subtitle: "换一台系统，不需要重新适应快捷键、分栏逻辑或视觉习惯。",
        viewShot: "放大查看三端实拍对比",
        tabs: [
          {
            id: "macos",
            name: "macOS",
            badge: "Developer ID 签名与 Apple 公证",
            highlights: [
              "复用 Spotlight 全局检索与 Finder 原生彩色标签",
              "支持 Apple Silicon 与 Intel，首次打开零拦截",
              "系统剪贴板、废纸篓、iCloud 与打开方式深度融入",
            ],
          },
          {
            id: "windows",
            name: "Windows",
            badge: "SignPath 代码签名安装包",
            highlights: [
              "复用 Windows Search，展示本地磁盘、网络驱动器与 OneDrive",
              "支持资源管理器右键集成、打开方式与 Jump List",
              "提供标准安装向导（免管理员）与便携版 .zip",
            ],
          },
          {
            id: "linux",
            name: "Linux",
            badge: "GTK 3 + WebKitGTK 4.1",
            highlights: [
              "与 macOS / Windows 保持同一套原生三栏与快捷键",
              "内置挂载卷管理、XDG 废纸篓与目录快速检索",
              "支持 --with-daemon 一键启用 systemd --user 服务",
            ],
          },
        ],
      },
      footnote:
        "实测环境：Apple M1 Pro / 32 GB / macOS 26.5.1（2026-12-20 重测）；搜索基于 20 万合成路径核心引擎 5 类查询各 40 次。实际表现因设备与文件规模而异。",
    },
    topology: {
      eyebrow: "02 · 多设备互联",
      title: "一个入口，管理你所有的终端文件。",
      subtitle:
        "文件散落在 MacBook、公司 Windows、Linux 服务器和 Android 手机里，却要在好几个工具间来回切？把它们全部添加进 Sonar 的侧边栏「位置」，远程就像本地一样顺手。",
      networkModeLabel: "当前网络环境模拟",
      lanLabel: "同一局域网（优先直连）",
      wanLabel: "跨网远程（中转接力）",
      leftColumnTitle: "你的所有设备",
      centerTitle: "Sonar 连接引擎",
      centerSub: "自动探测最优链路 · 端到端加密",
      rightColumnTitle: "侧边栏位置 · 像本地一样浏览",
      openLocalFeel: "支持跨设备预览、搜索、拖拽复制与同步",
      devices: [
        {
          id: "mac",
          name: "MacBook Pro",
          osLabel: "macOS · 本机 / 远程",
          role: "日常主力开发与创作",
          transportLan: {
            label: "局域网 mTLS 直连",
            latency: "0.4 ms · 跑满内网带宽",
            detail: "同一 Wi-Fi / 局域网自动切换直连，大文件不绕公网",
            kind: "lan",
          },
          transportWan: {
            label: "Sonar Connect 加密中转",
            latency: "自动回落 · 无需公网 IP",
            detail: "离开公司或回家后自动经 connect.mysonar.app 接力",
            kind: "relay",
          },
          path: "~/Workspace/sonar-release",
          files: [
            { name: "design-system", meta: "文件夹 · 18 项", kind: "folder" },
            { name: "release-notes.md", meta: "Markdown · 12 KB", kind: "doc" },
            { name: "hero-preview.png", meta: "PNG · 2.4 MB", kind: "image" },
            { name: "main.go", meta: "Go · 6.8 KB", kind: "code" },
          ],
        },
        {
          id: "windows",
          name: "Studio PC",
          osLabel: "Windows 11 · 台式机",
          role: "渲染素材库与大硬盘归档",
          transportLan: {
            label: "局域网 mTLS 直连",
            latency: "0.6 ms · 千兆直传",
            detail: "同网自动直连，跨 Mac / Win 直接拖拽素材无需 U 盘",
            kind: "lan",
          },
          transportWan: {
            label: "Sonar Connect 加密中转",
            latency: "持久配对 · 随时直达",
            detail: "一次粘贴链接或扫码配对，跨网出差也能随时取文件",
            kind: "relay",
          },
          path: "D:\\Assets\\2026-Launch",
          files: [
            { name: "4K-Renders", meta: "文件夹 · 24 项", kind: "folder" },
            { name: "product-keynote.mp4", meta: "MP4 · 148 MB", kind: "image" },
            { name: "cut-list.md", meta: "Markdown · 8.1 KB", kind: "doc" },
            { name: "export.json", meta: "JSON · 3.2 KB", kind: "code" },
          ],
        },
        {
          id: "linux",
          name: "Prod-NAS-01",
          osLabel: "Linux · SSH / SFTP",
          role: "云服务器与家庭 NAS",
          transportLan: {
            label: "SSH / SFTP 零部署",
            latency: "1.2 ms · 免装客户端",
            detail: "复用现有 SSH 密钥或密码，零侵入直接管理远端目录",
            kind: "ssh",
          },
          transportWan: {
            label: "SSH / SFTP 零部署",
            latency: "支持跳板与自定义端口",
            detail: "无需在服务器额外装任何 agent，也可按需开 daemon --connect",
            kind: "ssh",
          },
          path: "/srv/docker/nginx",
          files: [
            { name: "conf.d", meta: "文件夹 · 9 项", kind: "folder" },
            { name: "nginx.conf", meta: "Config · 4.1 KB", kind: "code" },
            { name: "access.log", meta: "Log · 18.6 MB", kind: "doc" },
            { name: "backup-2026.tar.gz", meta: "压缩包 · 92 MB", kind: "folder" },
          ],
        },
        {
          id: "android",
          name: "Pixel 9 Pro",
          osLabel: "Android 15 · 扫码共享端",
          role: "随手拍原图与手机文档",
          transportLan: {
            label: "局域网 mTLS 直连",
            latency: "1.1 ms · 原图无损导出",
            detail: "桌面出码、手机扫码授权目录，同一局域网直连免数据线",
            kind: "lan",
          },
          transportWan: {
            label: "Sonar Connect 加密中转",
            latency: "按需授权 · 随时断开",
            detail: "只开放你主动勾选的手机目录，随时一键关闭共享",
            kind: "relay",
          },
          path: "/DCIM/Camera",
          files: [
            { name: "IMG_20261222_1420.jpg", meta: "JPEG · 6.2 MB", kind: "image" },
            { name: "IMG_20261222_1418.jpg", meta: "JPEG · 5.8 MB", kind: "image" },
            { name: "field-notes.md", meta: "Markdown · 4.5 KB", kind: "doc" },
            { name: "ScreenRecord_04.mp4", meta: "MP4 · 28.4 MB", kind: "image" },
          ],
        },
      ],
    },
    scenarios: {
      eyebrow: "03 · 跨端互联场景",
      title: "不用数据线、不用建 FTP，扫码或粘贴链接即连。",
      subtitle:
        "无论是 Mac 与 Windows 桌面对传，还是电脑直管 Android 手机相册，配对一次即可在 Sonar 里像本地目录一样操作。",
      androidPairUi: {
        desktopTitle: "桌面端 · 添加 Android 设备",
        desktopDesc: "使用手机端 Sonar 扫描下方二维码",
        qrStatus: "等待扫码 · 局域网直连就绪",
        phoneTitle: "Android · 已授权共享目录",
        phoneFolder: "/DCIM/Camera · /Download",
        phoneStatus: "已通过局域网 mTLS 直连至 MacBook Pro",
        connectedBadge: "已连接 · 原图直出",
        sampleFiles: [
          { name: "IMG_8421.jpg", size: "6.4 MB" },
          { name: "IMG_8422.jpg", size: "5.9 MB" },
          { name: "Receipt_1222.pdf", size: "420 KB" },
          { name: "Demo_Clip.mp4", size: "34.2 MB" },
        ],
      },
      items: [
        {
          id: "mac-win",
          tabLabel: "Mac ⇄ Windows",
          badge: "桌面双机无缝互访",
          title: "Mac 与 Windows 互传与同步，不用再开共享文件夹",
          pain: "告别 SMB 权限报错、微信传图被压缩、U 盘来回拔插。",
          steps: [
            {
              step: "01",
              title: "开启 Sonar Connect",
              desc: "在任意一台电脑的「设置 → Sonar Connect」开启服务，自动生成持久邀请链接与二维码。",
            },
            {
              step: "02",
              title: "一次粘贴即配对",
              desc: "在另一台电脑粘贴链接完成配对；同局域网自动优先 mTLS 直连，跨网自动走中转。",
            },
            {
              step: "03",
              title: "跨机拖拽与自动同步",
              desc: "直接预览远端大文件、拖到本机拷贝，或用 Sonar Sync 把工作目录单向自动同步过去。",
            },
          ],
          highlights: ["局域网优先直连", "支持自建中转服务", "搭配 Sonar Sync 自动同步"],
          visualHint: "演示：切换到远程主机并像本地目录一样浏览、预览与拷贝文件",
          watchVideoLabel: "全屏观看实拍",
        },
        {
          id: "desktop-android",
          tabLabel: "Mac / Win ⇄ Android",
          badge: "手机扫码直连电脑",
          title: "电脑扫码连上 Android，无线导出原图与文档",
          pain: "Android 接 Mac 要装 MTP 工具，接网盘又要上传再下载，导几张原图太折腾。",
          steps: [
            {
              step: "01",
              title: "桌面端弹出配对二维码",
              desc: "在 macOS / Windows / Linux 端点击「添加设备 → 移动设备」，生成一次性配对码。",
            },
            {
              step: "02",
              title: "Android 扫码并勾选目录",
              desc: "打开 Android 端 Sonar 扫码确认，仅授权你想共享的相册或下载目录，安全可控。",
            },
            {
              step: "03",
              title: "电脑直接高速预览与导出",
              desc: "手机立即出现在桌面端侧边栏「位置」，直接大图预览、批量导出原图，不经过任何云端压缩。",
            },
          ],
          highlights: ["免数据线免 MTP", "按目录最小权限授权", "同网直连零压缩"],
          visualHint: "互动示意：桌面出码 → Android 扫码授权 → 电脑直管手机文件",
          watchVideoLabel: "查看互联实拍",
        },
        {
          id: "desktop-linux",
          tabLabel: "本机 ⇄ Linux / NAS",
          badge: "SSH / SFTP 零部署",
          title: "服务器与 NAS 免装服务端，直接浏览并原地改配置",
          pain: "查个线上日志、改两行 nginx 配置、拷一个备份包，不必同时开终端和 SFTP 客户端。",
          steps: [
            {
              step: "01",
              title: "直接复用 SSH 配置",
              desc: "填写主机地址、密钥或密码即可接入，无需在远端服务器部署额外程序。",
            },
            {
              step: "02",
              title: "收藏高频远端目录",
              desc: "把常用日志、配置与部署目录固定到左侧常用位置，下次打开一秒直达。",
            },
            {
              step: "03",
              title: "原地搜索、预览与编辑",
              desc: "直接在右侧看日志、改 YAML/TOML/Conf 并保存，或一键拉取备份包到本地。",
            },
          ],
          highlights: ["零部署开箱即用", "支持常用位置收藏", "远端文件原地高亮编辑"],
          visualHint: "演示：通过 SSH/SFTP 直连远端 Linux 主机浏览并预览文件",
          watchVideoLabel: "全屏观看实拍",
        },
      ],
    },
    storage: {
      eyebrow: "04 · 多云对象存储",
      title: "AWS、R2 与主流云存储，一窗直管。",
      subtitle:
        "手头同时管理多个云厂商的存储桶？无需在各家网页控制台间反复登录切换，原生预设开箱即用，预览、上传、防覆盖与复制外链一窗搞定。",
      providerLabel: "点击切换内置服务商预设",
      endpointLabel: "自动推导 S3 兼容端点",
      conditionalOn: "原子条件写入保护（If-Match）",
      conditionalPrecheck: "预检冲突保护（防误覆盖）",
      copyUrl: "复制外链",
      copyTempUrl: "临时链接",
      copied: "已复制链接",
      viewRealShots: "查看真实截图",
      presetsShotLabel: "服务商预设实拍",
      browseShotLabel: "云桶浏览实拍",
      providers: [
        {
          id: "r2",
          name: "Cloudflare R2",
          badge: "R2",
          region: "auto",
          bucket: "sonar-static-cdn",
          endpoint: "https://<account-id>.r2.cloudflarestorage.com",
          conditionalWrite: true,
          publicBase: "https://static.mysonar.app",
          files: [
            { name: "releases/", size: "目录", updated: "10 分钟前", kind: "folder" },
            { name: "hero.a8f31c.mp4", size: "1.9 MB", updated: "今天 16:40", kind: "image" },
            { name: "media-manifest.json", size: "4.2 KB", updated: "今天 16:40", kind: "code" },
            { name: "brand-kit.zip", size: "14.6 MB", updated: "昨天", kind: "archive" },
          ],
        },
        {
          id: "oss",
          name: "阿里云 OSS",
          badge: "OSS",
          region: "cn-hangzhou",
          bucket: "prod-assets-hz",
          endpoint: "https://s3.oss-cn-hangzhou.aliyuncs.com",
          conditionalWrite: false,
          publicBase: "https://cdn.example.cn",
          files: [
            { name: "marketing/", size: "目录", updated: "2 小时前", kind: "folder" },
            { name: "banner-2x.webp", size: "412 KB", updated: "今天 14:15", kind: "image" },
            { name: "deploy-meta.yaml", size: "1.8 KB", updated: "今天 11:02", kind: "code" },
            { name: "sdk-bundle.tar.gz", size: "28.3 MB", updated: "3 天前", kind: "archive" },
          ],
        },
        {
          id: "cos",
          name: "腾讯云 COS",
          badge: "COS",
          region: "ap-shanghai",
          bucket: "media-1300884210",
          endpoint: "https://cos.ap-shanghai.myqcloud.com",
          conditionalWrite: false,
          publicBase: "https://cos-cdn.example.cn",
          files: [
            { name: "videos/", size: "目录", updated: "1 小时前", kind: "folder" },
            { name: "launch-teaser.mp4", size: "24.8 MB", updated: "今天 15:20", kind: "image" },
            { name: "subtitle-zh.srt", size: "19 KB", updated: "今天 15:18", kind: "code" },
            { name: "press-photos.zip", size: "62.1 MB", updated: "上周", kind: "archive" },
          ],
        },
        {
          id: "aws",
          name: "AWS S3",
          badge: "AWS S3",
          region: "us-east-1",
          bucket: "global-artifacts-prod",
          endpoint: "https://s3.us-east-1.amazonaws.com",
          conditionalWrite: true,
          publicBase: "https://d111111abcdef8.cloudfront.net",
          files: [
            { name: "builds/", size: "目录", updated: "35 分钟前", kind: "folder" },
            { name: "checksums.sha256", size: "2.1 KB", updated: "今天 17:05", kind: "code" },
            { name: "sonar-linux-amd64.tar.gz", size: "35.7 MB", updated: "今天 17:04", kind: "archive" },
            { name: "architecture-diagram.png", size: "1.3 MB", updated: "2 天前", kind: "image" },
          ],
        },
        {
          id: "kodo",
          name: "七牛云 Kodo",
          badge: "Kodo",
          region: "cn-east-1",
          bucket: "img-hosting-east",
          endpoint: "https://s3.cn-east-1.qiniucs.com",
          conditionalWrite: false,
          publicBase: "https://img.example.cn",
          files: [
            { name: "blog/", size: "目录", updated: "今天", kind: "folder" },
            { name: "cover-dark.png", size: "680 KB", updated: "今天 13:10", kind: "image" },
            { name: "style-tokens.json", size: "5.4 KB", updated: "昨天", kind: "code" },
            { name: "fonts-subset.zip", size: "3.9 MB", updated: "5 天前", kind: "archive" },
          ],
        },
        {
          id: "tos",
          name: "火山引擎 TOS",
          badge: "TOS",
          region: "cn-beijing",
          bucket: "ai-dataset-bj",
          endpoint: "https://tos-s3-cn-beijing.volces.com",
          conditionalWrite: false,
          publicBase: "https://tos.example.cn",
          files: [
            { name: "checkpoints/", size: "目录", updated: "4 小时前", kind: "folder" },
            { name: "eval-report.md", size: "26 KB", updated: "今天 12:30", kind: "code" },
            { name: "sample-grid.webp", size: "940 KB", updated: "昨天", kind: "image" },
            { name: "corpus-v2.tar.zst", size: "112 MB", updated: "2 天前", kind: "archive" },
          ],
        },
        {
          id: "custom",
          name: "MinIO / 自定义",
          badge: "S3",
          region: "us-east-1",
          bucket: "homelab-backups",
          endpoint: "https://minio.local.lan:9000",
          conditionalWrite: true,
          publicBase: "https://minio.local.lan:9000/homelab-backups",
          files: [
            { name: "postgres/", size: "目录", updated: "今天 04:00", kind: "folder" },
            { name: "nightly-20261222.tar.zst", size: "486 MB", updated: "今天 04:02", kind: "archive" },
            { name: "retention-policy.toml", size: "1.1 KB", updated: "上周", kind: "code" },
            { name: "cluster-health.png", size: "310 KB", updated: "昨天", kind: "image" },
          ],
        },
      ],
    },
    splitLayout: {
      eyebrow: "05 · 多 Tab 与自由分屏",
      title: "多标签、自由分屏、预览也能分屏，告别窗口打架。",
      subtitle:
        "整理素材、对照文档或跨目录搬运文件时，不必再开三四个窗口叠来叠去。点击切换下方布局，体验垂直分屏、水平分屏、拖拽贴边分屏与预览分屏。",
      dragHint: "拖住任意标签或文件夹贴近窗格边缘（22% 感应区），松手即刻拆分出新窗格",
      dropZoneLabel: "松手向右垂直分屏",
      watchVideoLabel: "观看主界面实拍",
      modes: [
        {
          id: "vertical",
          label: "垂直分屏",
          desc: "左右双目录并排，跨目录整理、核对与拖拽移动一步到位。",
        },
        {
          id: "horizontal",
          label: "水平分屏",
          desc: "上下双窗格排布，宽列表字段完整显示，对照日志或下载目录更舒展。",
        },
        {
          id: "drag-tri",
          label: "拖拽分屏（最多 4 窗格）",
          desc: "拖拽顶部 Tab 或文件夹贴边直接触发分屏，支持垂直与水平自由嵌套组合。",
        },
        {
          id: "preview-split",
          label: "预览分屏",
          desc: "右侧预览区同样支持多预览 Tab 与向右 / 向下分屏，一边翻目录、一边对照看两份文件。",
        },
      ],
      highlights: [
        { title: "Tab 自由拖拽重排", desc: "支持同窗格弹簧占位重排、跨窗格移动，拖文件夹到顶栏即开新 Tab。" },
        { title: "垂直 & 水平任意组合", desc: "单窗口最多拆出 4 个独立目录窗格，每个窗格拥有独立 Tab 栏与历史。" },
        { title: "边缘拖拽即刻分屏", desc: "拖住 Tab 或文件夹悬停至上下左右边缘，高亮预览落位，松手完成拆分。" },
        { title: "预览区也能多 Tab 分屏", desc: "右键「向右/向下分屏预览」，同时对照两份代码、Markdown 或图片。" },
      ],
    },
    previewEdit: {
      eyebrow: "06 · 全格式预览与原地编辑",
      title: "不止能看，常用文件直接原地编辑。",
      subtitle:
        "只是想改两行 Markdown、调一个配置、翻一下压缩包内部文件，或顺手把图片裁剪压缩？不必等重型 IDE 或修图软件启动，一切在 Sonar 里即开即改。",
      tabs: [
        { id: "markdown", label: "Markdown 所见即所得", shortDesc: "所见即所得写作 / 一键切源码" },
        { id: "code", label: "代码与配置编辑", shortDesc: "语法高亮 · 远端主机也能直接改" },
        { id: "archive", label: "压缩包多栏直览", shortDesc: "免解压横向多栏展开浏览" },
        { id: "image", label: "独立图片编辑", shortDesc: "裁剪 · 旋转翻转 · 缩放压缩转换" },
      ],
      markdown: {
        title: "像专业笔记软件一样直接写 Markdown",
        desc: "编辑 Markdown 默认进入所见即所得界面：标题、任务清单、引用、Callout 提示框、表格、代码块、公式与图片实时渲染，随时一键切回源码。",
        wysiwygLabel: "所见即所得",
        sourceLabel: "源码模式",
        savedBadge: "已自动保留编码与换行 · mtime 冲突保护",
        calloutTitle: "发布提示",
        calloutBody: "点击下方任务清单或右上角切换按钮，可直接体验所见即所得与源码切换。",
        checklistHint: "点击可勾选任务项",
        bullets: [
          "斜杠命令菜单、选中文字气泡格式条与表格工具条",
          "一键切换 CodeMirror 源码编辑，保留原始编码与换行符",
          "自动检测外部文件修改冲突，避免误覆盖他人改动",
        ],
      },
      code: {
        title: "几十种代码与配置文件，原地高亮修改即存",
        desc: "右侧预览框升级为文件内容框，支持 Go、TypeScript、Python、YAML、TOML、JSON、Dockerfile 等几十种语言，连上 SSH 服务器也能直接改配置。",
        saveBtn: "模拟保存 ⌘S",
        savedBtn: "已安全写入",
        encodingBadge: "UTF-8 · LF · 无冲突",
        bullets: [
          "原生支持代码高亮、不可误选的行号列与快捷键保存",
          "连上远端 SSH / SFTP 主机后同样可直接原地编辑保存",
          "进入含 .git 的项目目录自动启用 Dev Mode，代码文件默认可编辑",
        ],
      },
      archive: {
        title: "压缩包免解压，横向多栏直接浏览内部文件",
        desc: "在列表视图单击 .zip、.tar.gz、.7z、.rar 等压缩包，直接在主目录区多栏展开内部层级；点中内部任意文件，右侧立刻预览正文，不必先把目录解压得乱七八糟。",
        col1Title: "当前目录",
        col2Title: "压缩包内部（点击探索）",
        col3Title: "右侧即时预览",
        noExtractBadge: "免解压只读浏览 · 支持右键密码解压",
        bullets: [
          "支持 ZIP / TAR / TAR.GZ / TAR.XZ / TAR.ZST / 7Z / RAR",
          "各栏默认平分可用宽度，支持无限层级横向滚动与拖拽调宽",
          "右键支持快速提取单个文件或直接打包为常见压缩格式",
        ],
      },
      image: {
        title: "独立液态玻璃图片编辑窗口，轻量修图一步搞定",
        desc: "预览图片时点击「编辑」即可打开独立编辑窗：旋转、翻转、裁剪比例、缩放尺寸、格式转换与体积压缩全内置，支持撤销重做、覆盖原图或另存为。",
        rotateLabel: "旋转 90°",
        flipLabel: "水平翻转",
        cropLabel: "裁剪比例",
        formatLabel: "导出格式",
        qualityLabel: "压缩质量",
        exifBadge: "完整保留 EXIF / ICC 元数据",
        originalSize: "原图 PNG · 2.42 MB",
        watchPreviewVideo: "查看多格式预览实拍",
        bullets: [
          "常用旋转、水平/垂直翻转、自由与定比裁剪、按像素缩放",
          "一键在 PNG / JPEG / WebP 等格式间转换并实时调节压缩率",
          "支持多步撤销重做，安全另存为新图并保留 EXIF/ICC 信息",
        ],
      },
      moreFormatsLabel: "同样原生支持预览",
      moreFormats: [
        "PDF 文档",
        "Word (.docx)",
        "Excel / CSV / TSV",
        "JSON 结构树",
        "音频与视频",
        "~/.config/sonar/plugins/ 插件扩展",
      ],
    },
    quickJump: {
      eyebrow: "07 · 毫秒级全局搜索",
      title: "按下 ⌘K，20 万文件 10 毫秒内直达。",
      subtitle:
        "在下方直接试打字或点击前缀胶囊体验：macOS 复用 Spotlight，Windows 复用 Windows Search，搭配 / # ? @ 四个语义前缀，跨目录、跨标签、跨设备一搜即达。",
      placeholder: "试试输入 /docs、#重要、?relay、@studio 或 @all ...",
      tryPromptsLabel: "点击体验语义前缀：",
      prefixes: [
        { token: "/", label: "只搜目录", sampleQuery: "/design" },
        { token: "#", label: "Finder 标签", sampleQuery: "#重要" },
        { token: "?", label: "搜文件正文", sampleQuery: "?relay" },
        { token: "@host", label: "指定设备", sampleQuery: "@studio" },
        { token: "@all", label: "全设备联邦搜", sampleQuery: "@all release" },
      ],
      emptyState: "没有匹配项，试试清空关键词或点击上方前缀示例",
      matchedIn: "核心引擎匹配耗时",
      watchVideoLabel: "查看全局搜索实拍",
      samples: [
        {
          id: "1",
          name: "design-system",
          path: "~/Workspace/Sonar/design-system",
          host: "local",
          hostBadge: "本机 Mac",
          kind: "folder",
          tag: { label: "重要", color: "#ef4444" },
          size: "18 项",
          updated: "12 分钟前",
        },
        {
          id: "2",
          name: "design-tokens.json",
          path: "~/Workspace/Sonar/design-system/design-tokens.json",
          host: "local",
          hostBadge: "本机 Mac",
          kind: "file",
          tag: { label: "重要", color: "#ef4444" },
          snippet: "...\"surfaceGlass\": \"rgba(24, 24, 27, 0.72)\"...",
          size: "6.4 KB",
          updated: "25 分钟前",
        },
        {
          id: "3",
          name: "connect-relay.toml",
          path: "/etc/sonar/connect-relay.toml",
          host: "prod-nas",
          hostBadge: "@prod-nas · Linux",
          kind: "file",
          snippet: "...relay_url = \"https://connect.mysonar.app\" # fallback when LAN direct unavailable...",
          size: "1.9 KB",
          updated: "2 小时前",
        },
        {
          id: "4",
          name: "release-v0.5-checklist.md",
          path: "D:\\Projects\\Sonar\\release-v0.5-checklist.md",
          host: "studio",
          hostBadge: "@studio · Windows",
          kind: "file",
          tag: { label: "发布", color: "#3b82f6" },
          snippet: "...verify LAN direct mTLS & relay fallback across macOS and Windows...",
          size: "11.2 KB",
          updated: "1 小时前",
        },
        {
          id: "5",
          name: "4K-Renders",
          path: "D:\\Assets\\2026-Launch\\4K-Renders",
          host: "studio",
          hostBadge: "@studio · Windows",
          kind: "folder",
          size: "24 项",
          updated: "昨天",
        },
        {
          id: "6",
          name: "release-notes-zh.md",
          path: "~/Workspace/Sonar/docs/release-notes-zh.md",
          host: "local",
          hostBadge: "本机 Mac",
          kind: "file",
          tag: { label: "重要", color: "#ef4444" },
          snippet: "...新增 Markdown 所见即所得编辑与图片独立编辑窗口...",
          size: "9.8 KB",
          updated: "刚刚",
        },
        {
          id: "7",
          name: "IMG_20261222_release.jpg",
          path: "/DCIM/Camera/IMG_20261222_release.jpg",
          host: "pixel",
          hostBadge: "@pixel · Android",
          kind: "file",
          size: "6.1 MB",
          updated: "今天 15:10",
        },
      ],
    },
    craftDetails: {
      eyebrow: "更多顺手细节",
      title: "小巧、细致，照顾每一个真实工作流。",
      subtitle: "除了七大核心能力，这些日常高频细节也一并内置在同一个 35 MB 原生应用里。",
      items: [
        {
          id: "dev-mode",
          title: "Dev Mode 开发模式",
          tag: "Git 仓库自动识别",
          description:
            "打开含 .git 的目录自动切入树形视图与右侧 Dev 侧栏，直接管理分支、Worktree、审阅 Changes diff 与查看 PR。",
        },
        {
          id: "sonar-space",
          title: "Sonar Space 暂存空间",
          tag: "跨主机文件收集",
          description:
            "把本机、远端主机与云桶文件先收集到一处，批量复制、移动或原地打包压缩（ZIP / TAR.GZ / TAR.ZST），macOS 带顶部胶囊提醒。",
        },
        {
          id: "sonar-sync",
          title: "Sonar Sync 目录同步",
          tag: "离线重连续传",
          description:
            "把本机文件夹单向自动同步到另一台已配对设备，目标设备暂时离线也没关系，恢复在线后自动重连继续同步。",
        },
        {
          id: "finder-wechat",
          title: "Finder 原生标签 & 微信资源",
          tag: "macOS 深度适配",
          description:
            "原生读写 macOS 彩色 Finder 标签并支持批量编辑；内置「微信」应用资源只读浏览与解密导出，找回聊天图片更轻松。",
        },
        {
          id: "os-integration",
          title: "深度融入操作系统",
          tag: "剪贴板 · 废纸篓 · 打开方式",
          description:
            "与 Finder / Windows 资源管理器剪贴板直接互通，支持系统「打开方式」路由、应用内废纸篓放回原处与跨卷安全校验移动。",
        },
        {
          id: "cli-plugins",
          title: "CLI 与插件生态",
          tag: "极客可扩展",
          description:
            "附带 sonar search / sonar daemon --connect 命令行工具，并可在 ~/.config/sonar/plugins/ 挂载自定义格式预览插件。",
        },
      ],
    },
  },
  en: {
    sectionNav: [
      { id: "performance", label: "Native GPU" },
      { id: "devices", label: "Multi-Device" },
      { id: "scenarios", label: "Scenarios" },
      { id: "storage", label: "Object Storage" },
      { id: "split", label: "Tabs & Splits" },
      { id: "preview-edit", label: "Preview & Edit" },
      { id: "search", label: "Global Search" },
    ],
    performance: {
      eyebrow: "01 · NATIVE GPU RENDERING",
      title: "Native GPU speed that never feels cross-platform.",
      subtitle:
        "No Electron bloat, no bundled Chromium, and no sluggish scrolling. Sonar renders natively on the GPU with Go and MyGo — giving you one fast, cohesive workspace across macOS, Windows and Linux.",
      metrics: [
        {
          value: "154 ms",
          label: "Cold start to first frame",
          detail: "Fresh data dir · median of 3",
        },
        {
          value: "~137 MiB",
          label: "Idle memory (RSS)",
          detail: "No Electron · no bundled Chromium",
        },
        {
          value: "9.6 ms",
          label: "200k-path fuzzy search",
          detail: "Core engine p50 (p95: 11.4 ms)",
        },
        {
          value: "35.7 MiB",
          label: "Single executable",
          detail: "Pure Go · CGO_ENABLED=0",
        },
      ],
      comparison: {
        title: "Lean architecture, on-demand previews",
        subtitle:
          "The entire workspace is drawn natively on the GPU. Rich previews mount a single reused system WebView only when needed.",
        sonarLabel: "Sonar (Go + MyGo Native GPU)",
        sonarSub: "Single binary · reused system WebView",
        sonarMemory: "~137 MiB RSS",
        sonarSize: "35.7 MiB",
        electronLabel: "Typical Electron desktop app",
        electronSub: "Bundled Chromium + Node runtime",
        electronMemory: "400–800+ MiB typical",
        electronSize: "150–300+ MiB",
        memoryCaption: "Typical idle memory footprint (lower is leaner)",
        sizeCaption: "Binary / package footprint (smaller is lighter)",
        note: "Electron ranges reflect typical public benchmarks; Sonar numbers are measured locally.",
      },
      platformsCard: {
        title: "One muscle memory across three desktops",
        subtitle: "Switch machines without relearning shortcuts, split layouts or navigation habits.",
        viewShot: "Zoom 3-platform real capture",
        tabs: [
          {
            id: "macos",
            name: "macOS",
            badge: "Apple Developer ID & Notarized",
            highlights: [
              "Reuses Spotlight search and reads/writes native Finder color tags",
              "Apple Silicon & Intel builds, notarized so first launch opens cleanly",
              "System clipboard, Trash restore, iCloud and Open With integration",
            ],
          },
          {
            id: "windows",
            name: "Windows",
            badge: "SignPath Code-Signed Installer",
            highlights: [
              "Reuses Windows Search with local drives, network shares and OneDrive",
              "Explorer context menu, Open With routing and Taskbar Jump List",
              "Per-user setup wizard (no admin needed) plus portable .zip",
            ],
          },
          {
            id: "linux",
            name: "Linux",
            badge: "GTK 3 + WebKitGTK 4.1",
            highlights: [
              "Same native three-pane UI and shortcuts as macOS and Windows",
              "Mounted volumes, XDG Trash management and instant folder filtering",
              "Optional --with-daemon flag sets up a systemd --user service",
            ],
          },
        ],
      },
      footnote:
        "Measured on Apple M1 Pro / 32 GB / macOS 26.5.1 (2026-12-20); search benchmark runs 5 query classes × 40 runs over 200k synthetic paths. Results vary by hardware and library size.",
    },
    topology: {
      eyebrow: "02 · MULTI-DEVICE ACCESS",
      title: "One entry point for every device you own.",
      subtitle:
        "Stop bouncing between Finder, SSH terminals, FTP clients and messaging apps. Add your Windows, macOS, Linux machines and Android phone into one sidebar — connect over zero-install SSH/SFTP or Sonar Connect.",
      networkModeLabel: "Simulate network path",
      lanLabel: "Same LAN (Direct first)",
      wanLabel: "Remote network (Relay)",
      leftColumnTitle: "Your devices",
      centerTitle: "Sonar Connect Engine",
      centerSub: "Auto path selection · End-to-end encrypted",
      rightColumnTitle: "One picker · Local-grade browsing",
      openLocalFeel: "Preview, search, drag-copy and sync across hosts",
      devices: [
        {
          id: "mac",
          name: "MacBook Pro",
          osLabel: "macOS · Local / Remote",
          role: "Daily coding & design workstation",
          transportLan: {
            label: "LAN mTLS Direct",
            latency: "0.4 ms · Full local bandwidth",
            detail: "Detects same LAN automatically so large transfers never leave your network",
            kind: "lan",
          },
          transportWan: {
            label: "Sonar Connect Relay",
            latency: "Auto fallback · No port forwarding",
            detail: "Routes seamlessly via connect.mysonar.app (or self-hosted relay) when away",
            kind: "relay",
          },
          path: "~/Workspace/sonar-release",
          files: [
            { name: "design-system", meta: "Folder · 18 items", kind: "folder" },
            { name: "release-notes.md", meta: "Markdown · 12 KB", kind: "doc" },
            { name: "hero-preview.png", meta: "PNG · 2.4 MB", kind: "image" },
            { name: "main.go", meta: "Go · 6.8 KB", kind: "code" },
          ],
        },
        {
          id: "windows",
          name: "Studio PC",
          osLabel: "Windows 11 · Desktop",
          role: "Render assets & large archive drives",
          transportLan: {
            label: "LAN mTLS Direct",
            latency: "0.6 ms · Gigabit direct",
            detail: "Drag renders between Mac and Windows at full LAN speed — no USB drives",
            kind: "lan",
          },
          transportWan: {
            label: "Sonar Connect Relay",
            latency: "Persistent pair · Always ready",
            detail: "Pair once with a link or QR code and reach your desktop from anywhere",
            kind: "relay",
          },
          path: "D:\\Assets\\2026-Launch",
          files: [
            { name: "4K-Renders", meta: "Folder · 24 items", kind: "folder" },
            { name: "product-keynote.mp4", meta: "MP4 · 148 MB", kind: "image" },
            { name: "cut-list.md", meta: "Markdown · 8.1 KB", kind: "doc" },
            { name: "export.json", meta: "JSON · 3.2 KB", kind: "code" },
          ],
        },
        {
          id: "linux",
          name: "Prod-NAS-01",
          osLabel: "Linux · SSH / SFTP",
          role: "Cloud servers & home NAS",
          transportLan: {
            label: "Zero-deploy SSH / SFTP",
            latency: "1.2 ms · No server agent",
            detail: "Reuses your existing SSH keys or password with zero remote installation",
            kind: "ssh",
          },
          transportWan: {
            label: "Zero-deploy SSH / SFTP",
            latency: "Custom ports & key auth",
            detail: "Browse, search and edit configs directly — or run sonar daemon --connect",
            kind: "ssh",
          },
          path: "/srv/docker/nginx",
          files: [
            { name: "conf.d", meta: "Folder · 9 items", kind: "folder" },
            { name: "nginx.conf", meta: "Config · 4.1 KB", kind: "code" },
            { name: "access.log", meta: "Log · 18.6 MB", kind: "doc" },
            { name: "backup-2026.tar.gz", meta: "Archive · 92 MB", kind: "folder" },
          ],
        },
        {
          id: "android",
          name: "Pixel 9 Pro",
          osLabel: "Android 15 · QR Share Endpoint",
          role: "Original camera photos & downloads",
          transportLan: {
            label: "LAN mTLS Direct",
            latency: "1.1 ms · Lossless export",
            detail: "Scan the desktop QR code, authorize a folder, and pull originals wirelessly",
            kind: "lan",
          },
          transportWan: {
            label: "Sonar Connect Relay",
            latency: "Scoped access · Instant revoke",
            detail: "Only folders you explicitly approve are exposed, and you can disconnect anytime",
            kind: "relay",
          },
          path: "/DCIM/Camera",
          files: [
            { name: "IMG_20261222_1420.jpg", meta: "JPEG · 6.2 MB", kind: "image" },
            { name: "IMG_20261222_1418.jpg", meta: "JPEG · 5.8 MB", kind: "image" },
            { name: "field-notes.md", meta: "Markdown · 4.5 KB", kind: "doc" },
            { name: "ScreenRecord_04.mp4", meta: "MP4 · 28.4 MB", kind: "image" },
          ],
        },
      ],
    },
    scenarios: {
      eyebrow: "03 · REAL-WORLD FLOWS",
      title: "No cables, no SMB headaches — scan or paste a link.",
      subtitle:
        "Whether moving builds between Mac and Windows or pulling full-res photos from Android, pair once and manage remote folders like they sit on your SSD.",
      androidPairUi: {
        desktopTitle: "Desktop · Add Android Device",
        desktopDesc: "Scan this QR code with the Sonar Android app",
        qrStatus: "Waiting for scan · LAN direct ready",
        phoneTitle: "Android · Shared Folders",
        phoneFolder: "/DCIM/Camera · /Download",
        phoneStatus: "Connected via LAN mTLS Direct to MacBook Pro",
        connectedBadge: "Connected · Lossless",
        sampleFiles: [
          { name: "IMG_8421.jpg", size: "6.4 MB" },
          { name: "IMG_8422.jpg", size: "5.9 MB" },
          { name: "Receipt_1222.pdf", size: "420 KB" },
          { name: "Demo_Clip.mp4", size: "34.2 MB" },
        ],
      },
      items: [
        {
          id: "mac-win",
          tabLabel: "Mac ⇄ Windows",
          badge: "Desktop-to-desktop",
          title: "Bridge Mac and Windows without flaky file sharing",
          pain: "Skip SMB permission errors, compressed chat transfers and USB sticks.",
          steps: [
            {
              step: "01",
              title: "Enable Sonar Connect",
              desc: "Turn on Sonar Connect in Settings to generate a persistent pairing link and QR code.",
            },
            {
              step: "02",
              title: "Paste once to pair",
              desc: "Paste the link on the other machine — LAN traffic upgrades automatically to mTLS direct, with relay fallback away from home.",
            },
            {
              step: "03",
              title: "Drag, preview & auto-sync",
              desc: "Preview remote media in place, drag files across systems, or set up one-way folder sync with Sonar Sync.",
            },
          ],
          highlights: ["LAN mTLS direct first", "Self-hostable relay", "Pairs with Sonar Sync"],
          visualHint: "Real capture: switching to a remote machine and browsing files seamlessly",
          watchVideoLabel: "Watch fullscreen",
        },
        {
          id: "desktop-android",
          tabLabel: "Mac / Win ⇄ Android",
          badge: "QR pairing to phone",
          title: "Scan from Android and manage phone files on desktop",
          pain: "No quirky macOS MTP tools, no cables, and no waiting for cloud photo compression.",
          steps: [
            {
              step: "01",
              title: "Show QR on desktop",
              desc: "Open Add Device → Mobile on macOS, Windows or Linux to display a pairing QR code.",
            },
            {
              step: "02",
              title: "Scan & approve folders on Android",
              desc: "Scan with the Sonar Android app and pick only the folders you want to share.",
            },
            {
              step: "03",
              title: "Browse & export originals fast",
              desc: "Your phone appears under Locations in the desktop sidebar for instant previews and lossless export.",
            },
          ],
          highlights: ["No cables or MTP", "Folder-scoped consent", "Lossless LAN transfers"],
          visualHint: "Interactive flow: Desktop QR → Android scan & approve → Instant desktop access",
          watchVideoLabel: "Watch device capture",
        },
        {
          id: "desktop-linux",
          tabLabel: "Local ⇄ Linux / NAS",
          badge: "Zero-deploy SSH / SFTP",
          title: "Manage servers and NAS without installing anything remotely",
          pain: "Check logs, tweak nginx configs or pull backups without juggling terminal and SFTP windows.",
          steps: [
            {
              step: "01",
              title: "Reuse existing SSH credentials",
              desc: "Connect over standard SSH/SFTP with keys or passwords — zero daemon required on the server.",
            },
            {
              step: "02",
              title: "Pin frequent remote directories",
              desc: "Add remote deployment or log directories to sidebar favorites for one-click access.",
            },
            {
              step: "03",
              title: "Search, preview & edit in place",
              desc: "Inspect logs and edit YAML/TOML/config files with syntax highlighting right in the preview pane.",
            },
          ],
          highlights: ["Zero remote deploy", "Remote favorites", "In-place config editing"],
          visualHint: "Real capture: zero-install SSH/SFTP remote browsing and preview",
          watchVideoLabel: "Watch fullscreen",
        },
      ],
    },
    storage: {
      eyebrow: "04 · MULTI-CLOUD OBJECT STORAGE",
      title: "AWS S3, Cloudflare R2 and major cloud buckets in one window.",
      subtitle:
        "Built-in presets for international and domestic cloud storage providers. Auto-derived endpoints, in-place preview, conflict-safe uploads and one-click external link copying.",
      providerLabel: "Try switching built-in provider presets",
      endpointLabel: "Auto-derived S3-compatible endpoint",
      conditionalOn: "Atomic conditional writes (If-Match)",
      conditionalPrecheck: "Pre-check conflict guard",
      copyUrl: "Copy URL",
      copyTempUrl: "Temp link",
      copied: "Link copied",
      viewRealShots: "View real screenshots",
      presetsShotLabel: "Provider presets",
      browseShotLabel: "Bucket browsing",
      providers: [
        {
          id: "r2",
          name: "Cloudflare R2",
          badge: "R2",
          region: "auto",
          bucket: "sonar-static-cdn",
          endpoint: "https://<account-id>.r2.cloudflarestorage.com",
          conditionalWrite: true,
          publicBase: "https://static.mysonar.app",
          files: [
            { name: "releases/", size: "Prefix", updated: "10m ago", kind: "folder" },
            { name: "hero.a8f31c.mp4", size: "1.9 MB", updated: "Today 16:40", kind: "image" },
            { name: "media-manifest.json", size: "4.2 KB", updated: "Today 16:40", kind: "code" },
            { name: "brand-kit.zip", size: "14.6 MB", updated: "Yesterday", kind: "archive" },
          ],
        },
        {
          id: "aws",
          name: "AWS S3",
          badge: "AWS S3",
          region: "us-east-1",
          bucket: "global-artifacts-prod",
          endpoint: "https://s3.us-east-1.amazonaws.com",
          conditionalWrite: true,
          publicBase: "https://d111111abcdef8.cloudfront.net",
          files: [
            { name: "builds/", size: "Prefix", updated: "35m ago", kind: "folder" },
            { name: "checksums.sha256", size: "2.1 KB", updated: "Today 17:05", kind: "code" },
            { name: "sonar-linux-amd64.tar.gz", size: "35.7 MB", updated: "Today 17:04", kind: "archive" },
            { name: "architecture-diagram.png", size: "1.3 MB", updated: "2d ago", kind: "image" },
          ],
        },
        {
          id: "oss",
          name: "Alibaba OSS",
          badge: "OSS",
          region: "cn-hangzhou",
          bucket: "prod-assets-hz",
          endpoint: "https://s3.oss-cn-hangzhou.aliyuncs.com",
          conditionalWrite: false,
          publicBase: "https://cdn.example.cn",
          files: [
            { name: "marketing/", size: "Prefix", updated: "2h ago", kind: "folder" },
            { name: "banner-2x.webp", size: "412 KB", updated: "Today 14:15", kind: "image" },
            { name: "deploy-meta.yaml", size: "1.8 KB", updated: "Today 11:02", kind: "code" },
            { name: "sdk-bundle.tar.gz", size: "28.3 MB", updated: "3d ago", kind: "archive" },
          ],
        },
        {
          id: "cos",
          name: "Tencent COS",
          badge: "COS",
          region: "ap-shanghai",
          bucket: "media-1300884210",
          endpoint: "https://cos.ap-shanghai.myqcloud.com",
          conditionalWrite: false,
          publicBase: "https://cos-cdn.example.cn",
          files: [
            { name: "videos/", size: "Prefix", updated: "1h ago", kind: "folder" },
            { name: "launch-teaser.mp4", size: "24.8 MB", updated: "Today 15:20", kind: "image" },
            { name: "subtitle-en.srt", size: "19 KB", updated: "Today 15:18", kind: "code" },
            { name: "press-photos.zip", size: "62.1 MB", updated: "Last week", kind: "archive" },
          ],
        },
        {
          id: "kodo",
          name: "Qiniu Kodo",
          badge: "Kodo",
          region: "cn-east-1",
          bucket: "img-hosting-east",
          endpoint: "https://s3.cn-east-1.qiniucs.com",
          conditionalWrite: false,
          publicBase: "https://img.example.cn",
          files: [
            { name: "blog/", size: "Prefix", updated: "Today", kind: "folder" },
            { name: "cover-dark.png", size: "680 KB", updated: "Today 13:10", kind: "image" },
            { name: "style-tokens.json", size: "5.4 KB", updated: "Yesterday", kind: "code" },
            { name: "fonts-subset.zip", size: "3.9 MB", updated: "5d ago", kind: "archive" },
          ],
        },
        {
          id: "tos",
          name: "Volcengine TOS",
          badge: "TOS",
          region: "cn-beijing",
          bucket: "ai-dataset-bj",
          endpoint: "https://tos-s3-cn-beijing.volces.com",
          conditionalWrite: false,
          publicBase: "https://tos.example.cn",
          files: [
            { name: "checkpoints/", size: "Prefix", updated: "4h ago", kind: "folder" },
            { name: "eval-report.md", size: "26 KB", updated: "Today 12:30", kind: "code" },
            { name: "sample-grid.webp", size: "940 KB", updated: "Yesterday", kind: "image" },
            { name: "corpus-v2.tar.zst", size: "112 MB", updated: "2d ago", kind: "archive" },
          ],
        },
        {
          id: "custom",
          name: "MinIO / Custom",
          badge: "S3",
          region: "us-east-1",
          bucket: "homelab-backups",
          endpoint: "https://minio.local.lan:9000",
          conditionalWrite: true,
          publicBase: "https://minio.local.lan:9000/homelab-backups",
          files: [
            { name: "postgres/", size: "Prefix", updated: "Today 04:00", kind: "folder" },
            { name: "nightly-20261222.tar.zst", size: "486 MB", updated: "Today 04:02", kind: "archive" },
            { name: "retention-policy.toml", size: "1.1 KB", updated: "Last week", kind: "code" },
            { name: "cluster-health.png", size: "310 KB", updated: "Yesterday", kind: "image" },
          ],
        },
      ],
    },
    splitLayout: {
      eyebrow: "05 · MULTI-TAB & FREE SPLITS",
      title: "Tabs, directory splits and split previews — stop juggling windows.",
      subtitle:
        "Organize folders, compare two documents or move assets across drives inside one calm window. Switch layouts below to explore vertical splits, horizontal splits, drag-to-split and preview splits.",
      dragHint: "Drag any tab or folder to a pane edge (22% drop zone) to split on the fly",
      dropZoneLabel: "Drop right to split vertically",
      watchVideoLabel: "Watch workspace capture",
      modes: [
        {
          id: "vertical",
          label: "Vertical split",
          desc: "Side-by-side folders so source and destination stay visible for direct drag-and-drop.",
        },
        {
          id: "horizontal",
          label: "Horizontal split",
          desc: "Stacked panes keep wide metadata columns readable when comparing long lists or logs.",
        },
        {
          id: "drag-tri",
          label: "Drag-to-split (up to 4)",
          desc: "Drag a tab or folder to any edge to mix vertical and horizontal panes effortlessly.",
        },
        {
          id: "preview-split",
          label: "Preview split",
          desc: "Split the preview pane right or down with its own tabs to compare two files side by side.",
        },
      ],
      highlights: [
        { title: "Spring-animated tabs", desc: "Reorder tabs, drag across panes, or drop a folder onto the tab bar to open a new tab." },
        { title: "Vertical & horizontal combos", desc: "Split up to 4 independent directory panes, each with its own tabs and history." },
        { title: "Edge drag-to-split", desc: "Hover a dragged tab or folder near any edge to preview the drop zone and split instantly." },
        { title: "Multi-tab split previews", desc: "Open files in new preview tabs or split previews right/down to compare docs and code." },
      ],
    },
    previewEdit: {
      eyebrow: "06 · PREVIEW & IN-PLACE EDIT",
      title: "More than previews — edit everyday files right in place.",
      subtitle:
        "Need to tweak a Markdown doc, edit a config file, peek inside an archive or crop and compress an image? Skip launching heavy apps — handle it right inside Sonar.",
      tabs: [
        { id: "markdown", label: "WYSIWYG Markdown", shortDesc: "Rich editing / 1-click source" },
        { id: "code", label: "Code & Config Edit", shortDesc: "Syntax highlight · save locally or over SSH" },
        { id: "archive", label: "Archive Columns", shortDesc: "Expand archives without extracting" },
        { id: "image", label: "Image Editor", shortDesc: "Crop · rotate · resize & compress" },
      ],
      markdown: {
        title: "Write Markdown directly in rendered WYSIWYG",
        desc: "Editing Markdown opens a clean WYSIWYG canvas with headings, checklists, callouts, tables, code blocks, math and images — plus a one-click switch back to CodeMirror source.",
        wysiwygLabel: "WYSIWYG",
        sourceLabel: "Source",
        savedBadge: "Encoding & EOL preserved · mtime conflict check",
        calloutTitle: "Interactive demo",
        calloutBody: "Toggle WYSIWYG / Source above or check off tasks below to try it live.",
        checklistHint: "Click tasks to toggle",
        bullets: [
          "Slash command menu, selection bubble toolbar and table controls",
          "One-click toggle to CodeMirror source while preserving BOM and line endings",
          "mtime conflict detection prevents overwriting external changes",
        ],
      },
      code: {
        title: "Highlight and edit code & configs right in the pane",
        desc: "Supports dozens of languages and config formats (Go, TS, Python, YAML, TOML, JSON, Dockerfile). Edit files on your laptop or directly on a remote SSH host without opening vim.",
        saveBtn: "Simulate Save ⌘S",
        savedBtn: "Saved safely",
        encodingBadge: "UTF-8 · LF · No conflict",
        bullets: [
          "Syntax highlighting, non-selectable line numbers and instant ⌘S / Ctrl+S save",
          "Works seamlessly on remote SSH / SFTP hosts as well as local drives",
          "Auto-enters editable Dev Mode inside any .git repository",
        ],
      },
      archive: {
        title: "Browse archives in multi-column view without extracting",
        desc: "Click any .zip, .tar.gz, .7z or .rar in List view to expand its contents inline across columns. Select a file inside to preview it immediately — no cluttered temp folders.",
        col1Title: "Folder",
        col2Title: "Archive contents (click to explore)",
        col3Title: "Instant preview",
        noExtractBadge: "No extraction needed · password extract ready",
        bullets: [
          "Supports ZIP, TAR, TAR.GZ, TAR.XZ, TAR.ZST, 7Z and RAR",
          "Columns auto-balance available width with smooth horizontal scrolling",
          "Right-click to extract or compress files into ZIP / TAR / TAR.ZST in place",
        ],
      },
      image: {
        title: "Dedicated image editor for quick crops, rotations and compression",
        desc: "Click Edit from any image preview to open a clean Liquid Glass editing window: rotate, flip, crop, resize, convert formats and compress — with undo/redo and EXIF/ICC preservation.",
        rotateLabel: "Rotate 90°",
        flipLabel: "Flip H",
        cropLabel: "Aspect crop",
        formatLabel: "Format",
        qualityLabel: "Quality",
        exifBadge: "Preserves EXIF / ICC metadata",
        originalSize: "Original PNG · 2.42 MB",
        watchPreviewVideo: "Watch preview showcase",
        bullets: [
          "Rotate, flip, free/aspect crop and pixel resize in one lightweight window",
          "Convert between PNG, JPEG and WebP with live compression control",
          "Multi-step undo/redo, overwrite or Save As while keeping EXIF/ICC intact",
        ],
      },
      moreFormatsLabel: "Also built-in for instant preview",
      moreFormats: [
        "PDF",
        "Word (.docx)",
        "Excel / CSV / TSV",
        "JSON Tree",
        "Audio & Video",
        "~/.config/sonar/plugins/ Extensions",
      ],
    },
    quickJump: {
      eyebrow: "07 · MILLISECOND GLOBAL SEARCH",
      title: "Press ⌘K. Reach any file in under 10 ms.",
      subtitle:
        "Type below or click a prefix pill to try it live: macOS reuses Spotlight, Windows reuses Windows Search, and / # ? @ prefixes let you filter folders, tags, file contents and paired devices.",
      placeholder: "Try /design, #important, ?relay, @studio or @all ...",
      tryPromptsLabel: "Try semantic prefixes:",
      prefixes: [
        { token: "/", label: "Folders", sampleQuery: "/design" },
        { token: "#", label: "Finder tags", sampleQuery: "#important" },
        { token: "?", label: "File content", sampleQuery: "?relay" },
        { token: "@host", label: "Paired host", sampleQuery: "@studio" },
        { token: "@all", label: "All devices", sampleQuery: "@all release" },
      ],
      emptyState: "No matching items — clear the query or click a prefix pill above",
      matchedIn: "Core engine match time",
      watchVideoLabel: "Watch search capture",
      samples: [
        {
          id: "1",
          name: "design-system",
          path: "~/Workspace/Sonar/design-system",
          host: "local",
          hostBadge: "Local Mac",
          kind: "folder",
          tag: { label: "important", color: "#ef4444" },
          size: "18 items",
          updated: "12m ago",
        },
        {
          id: "2",
          name: "design-tokens.json",
          path: "~/Workspace/Sonar/design-system/design-tokens.json",
          host: "local",
          hostBadge: "Local Mac",
          kind: "file",
          tag: { label: "important", color: "#ef4444" },
          snippet: "...\"surfaceGlass\": \"rgba(24, 24, 27, 0.72)\"...",
          size: "6.4 KB",
          updated: "25m ago",
        },
        {
          id: "3",
          name: "connect-relay.toml",
          path: "/etc/sonar/connect-relay.toml",
          host: "prod-nas",
          hostBadge: "@prod-nas · Linux",
          kind: "file",
          snippet: "...relay_url = \"https://connect.mysonar.app\" # fallback when LAN direct unavailable...",
          size: "1.9 KB",
          updated: "2h ago",
        },
        {
          id: "4",
          name: "release-v0.5-checklist.md",
          path: "D:\\Projects\\Sonar\\release-v0.5-checklist.md",
          host: "studio",
          hostBadge: "@studio · Windows",
          kind: "file",
          tag: { label: "release", color: "#3b82f6" },
          snippet: "...verify LAN direct mTLS & relay fallback across macOS and Windows...",
          size: "11.2 KB",
          updated: "1h ago",
        },
        {
          id: "5",
          name: "4K-Renders",
          path: "D:\\Assets\\2026-Launch\\4K-Renders",
          host: "studio",
          hostBadge: "@studio · Windows",
          kind: "folder",
          size: "24 items",
          updated: "Yesterday",
        },
        {
          id: "6",
          name: "release-notes-en.md",
          path: "~/Workspace/Sonar/docs/release-notes-en.md",
          host: "local",
          hostBadge: "Local Mac",
          kind: "file",
          tag: { label: "important", color: "#ef4444" },
          snippet: "...Added WYSIWYG Markdown editor and dedicated image editing window...",
          size: "9.8 KB",
          updated: "Just now",
        },
        {
          id: "7",
          name: "IMG_20261222_release.jpg",
          path: "/DCIM/Camera/IMG_20261222_release.jpg",
          host: "pixel",
          hostBadge: "@pixel · Android",
          kind: "file",
          size: "6.1 MB",
          updated: "Today 15:10",
        },
      ],
    },
    craftDetails: {
      eyebrow: "MORE CRAFT & DETAILS",
      title: "Small, thoughtful touches that stay out of your way.",
      subtitle: "Built into the same ~35 MB native executable to cover every edge of daily file work.",
      items: [
        {
          id: "dev-mode",
          title: "Dev Mode",
          tag: "Auto Git workspace",
          description:
            "Open any .git repository to auto-enable tree view, hidden files and a right-hand Dev sidebar for branches, worktrees, Changes diffs and pull requests.",
        },
        {
          id: "sonar-space",
          title: "Sonar Space",
          tag: "Cross-host staging",
          description:
            "Collect files from local, remote and cloud hosts into a staging shelf to batch copy, move or compress (ZIP / TAR.GZ / TAR.ZST), with a macOS top capsule.",
        },
        {
          id: "sonar-sync",
          title: "Sonar Sync",
          tag: "Auto-reconnect sync",
          description:
            "Keep a local folder synced one-way to another paired device — automatically reconnects and resumes whenever the target comes back online.",
        },
        {
          id: "finder-wechat",
          title: "Finder Tags & WeChat Media",
          tag: "Deep macOS support",
          description:
            "Read and batch-edit native macOS Finder color tags, plus optional read-only browsing and export of WeChat app image assets.",
        },
        {
          id: "os-integration",
          title: "Deep OS Integration",
          tag: "Clipboard · Trash · Open With",
          description:
            "Shared file clipboard with Finder & Explorer, system Open With routing, in-app Trash/Recycle Bin restore, and checksum-verified cross-volume moves.",
        },
        {
          id: "cli-plugins",
          title: "CLI & Plugin Ecosystem",
          tag: "Extensible",
          description:
            "Includes sonar search and sonar daemon --connect CLI commands, plus third-party preview plugins in ~/.config/sonar/plugins/.",
        },
      ],
    },
  },
};
