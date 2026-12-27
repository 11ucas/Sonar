import type { Lang } from "./assets";

export interface FeatureItem {
  id: string;
  title: string;
  description: string;
}

export interface FeatureGroup {
  id: string;
  title: string;
  description: string;
  items: FeatureItem[];
}

export interface FeaturesPageCopy {
  badge: string;
  title: string;
  subtitle: string;
  backHome: string;
  download: string;
  footnote: string;
}

export const featuresPageCopyByLang: Record<Lang, FeaturesPageCopy> = {
  zh: {
    badge: "全部功能",
    title: "Sonar 能做的一切。",
    subtitle: "从连接设备到安全挂载，所有能力都在这里。",
    backHome: "返回首页",
    download: "下载 Sonar",
    footnote:
      "Mount 需要 macOS 26+、Windows 官方 WinFsp 或 Linux fuse3；Android 与 iOS 作为 Sonar Connect 共享端。",
  },
  en: {
    badge: "All features",
    title: "Everything Sonar can do.",
    subtitle: "From connecting every device to native OS mounting — all in one place.",
    backHome: "Back to home",
    download: "Download Sonar",
    footnote:
      "Mount requires macOS 26+, official WinFsp on Windows or fuse3 on Linux. Android and iOS work as Sonar Connect share endpoints.",
  },
};

export const featureGroupsByLang: Record<Lang, FeatureGroup[]> = {
  zh: [
    {
      id: "connect",
      title: "所有设备与云，一个入口",
      description: "把本机、远程主机、手机和对象存储都放进侧边栏。",
      items: [
        {
          id: "ssh",
          title: "SSH / SFTP",
          description: "导入 ~/.ssh/config，支持 ProxyJump、主机指纹校验与钥匙串凭据。",
        },
        {
          id: "smb-webdav",
          title: "SMB 与 WebDAV",
          description: "纯 Go 连接局域网共享和 WebDAV 服务器，和本地文件夹一样使用。",
        },
        {
          id: "connect",
          title: "Sonar Connect",
          description: "局域网直连，跨网自动中转；Android 与 iOS 可作为只读共享端。",
        },
        {
          id: "storage",
          title: "对象存储",
          description:
            "支持 AWS S3、Cloudflare R2、阿里云 OSS、腾讯云 COS、七牛云 Kodo、火山引擎 TOS 与自定义 S3。",
        },
        {
          id: "rclone",
          title: "rclone 导入",
          description: "从 rclone.conf 一键导入已支持的设备配置。",
        },
        {
          id: "locations",
          title: "位置与设备",
          description: "常用位置与远程设备统一管理，支持拖拽排序和置顶。",
        },
      ],
    },
    {
      id: "preview",
      title: "原生预览与编辑",
      description: "常用格式直接在 Sonar 里看、在 Sonar 里改。",
      items: [
        {
          id: "markdown",
          title: "Markdown",
          description: "原生所见即所得与源码编辑，支持表格、公式和 Mermaid。",
        },
        {
          id: "code",
          title: "代码与 JSON",
          description: "几十种语言与配置文件的语法高亮编辑，本地和远程都能直接保存。",
        },
        {
          id: "pdf",
          title: "PDF",
          description: "流式加载远程大文件，支持搜索、大纲、缩略图和加密 PDF。",
        },
        {
          id: "office",
          title: "Word / Excel / CSV",
          description: "原生文档渲染与虚拟表格，支持查找、筛选和复制。",
        },
        {
          id: "images",
          title: "图片预览与编辑",
          description: "缩放、旋转、裁剪、调色与格式转换，完整保留 EXIF / ICC。",
        },
        {
          id: "media",
          title: "音频与视频",
          description: "本地与远程原生播放，支持进度、倍速、音量与全屏。",
        },
        {
          id: "archives",
          title: "压缩包与插件",
          description: "多栏浏览压缩包无需解压，并支持第三方插件扩展格式。",
        },
      ],
    },
    {
      id: "workflow",
      title: "跨机器工作流",
      description: "为每天在多个主机之间切换而设计。",
      items: [
        {
          id: "tabs-splits",
          title: "多标签与自由分屏",
          description: "最多四窗格分屏，预览区也能并排对照两份文件。",
        },
        {
          id: "quickjump",
          title: "Quick Jump",
          description: "⌘K 搜索目录、标签、正文和远程主机，支持跨设备联邦搜索。",
        },
        {
          id: "command-panel",
          title: "$ 命令面板",
          description: "在当前目录直接执行命令，流式输出到只读标签页，也能保存为工具动作。",
        },
        {
          id: "workspaces",
          title: "工作区",
          description: "把任意主机上的文件和文件夹汇聚到同一个虚拟目录。",
        },
        {
          id: "staging",
          title: "暂存区",
          description: "在文件目录底部暂存文件，拖出即移动，支持多选和框选。",
        },
        {
          id: "dev-mode",
          title: "Dev Mode",
          description: "打开 Git 仓库自动切换到树形视图、提交差异和开发侧栏。",
        },
        {
          id: "sync",
          title: "Sonar Sync",
          description: "把本机文件夹单向同步到另一台设备，离线自动重连续传。",
        },
        {
          id: "system",
          title: "Finder 标签与系统集成",
          description: "原生彩色标签、剪贴板互通、打开方式和应用内废纸篓。",
        },
      ],
    },
    {
      id: "trust",
      title: "操作与安全",
      description: "跨主机操作要快，也要能撤销、能追溯。",
      items: [
        {
          id: "history",
          title: "操作历史与撤销",
          description: "移动、删除、覆盖和传输都有记录，可跨会话撤回。",
        },
        {
          id: "transfer",
          title: "传输加固",
          description: "带宽限制、完成后校验和与队列历史。",
        },
        {
          id: "compare",
          title: "对比与安全执行",
          description: "任意两个位置递归对比，按计划执行并保留回滚记录。",
        },
        {
          id: "exec-policy",
          title: "命令执行策略",
          description: "命令执行经过白名单或确认，所有调用写入本地审计日志。",
        },
        {
          id: "credentials",
          title: "凭据与隐私",
          description: "密码与密钥存入系统钥匙串，iCloud 仅云端文件不会被静默下载。",
        },
      ],
    },
    {
      id: "ai",
      title: "AI Agent 文件网关",
      description: "像访问本地文件一样访问所有已连接的存储与设备，权限由 Sonar 管控。",
      items: [
        {
          id: "everywhere",
          title: "所有位置，一个入口",
          description: "覆盖本机、SSH、SMB、WebDAV、对象存储、Sonar Connect 与手机共享端。",
        },
        {
          id: "clients",
          title: "一键接入 AI 客户端",
          description: "内置 Claude Code、Codex CLI、Cursor 与 Claude Desktop 配置。",
        },
        {
          id: "permissions",
          title: "权限由 Sonar 管控",
          description: "按设备、文件夹与权限范围授权，敏感路径永远不可访问，默认关闭且默认只读。",
        },
        {
          id: "transport",
          title: "本机通信与审计",
          description: "仅通过本机 IPC 通信，每次允许与拒绝都会记录。",
        },
        {
          id: "formats",
          title: "多格式读取",
          description: "支持文本、Office、PDF、图片和压缩包，并限制读取大小。",
        },
        {
          id: "semantic",
          title: "可选语义搜索",
          description: "接入 Ollama 或 OpenAI 兼容服务，把语义结果混入全局搜索。",
        },
      ],
    },
    {
      id: "mount",
      title: "系统原生挂载 Mount",
      description: "把云存储挂载成访达、资源管理器和终端都能访问的磁盘。",
      items: [
        {
          id: "platforms",
          title: "macOS · Windows · Linux",
          description: "macOS 26+ 使用 FSKit，Windows 使用官方 WinFsp，Linux 使用 FUSE3。",
        },
        {
          id: "storage",
          title: "S3 与 Sonar Connect",
          description: "把云桶和已连接的设备挂载为系统磁盘。",
        },
        {
          id: "writable",
          title: "可写与冲突保护",
          description: "本地暂存写入，冲突时明确报错，绝不静默覆盖。",
        },
        {
          id: "recovery",
          title: "配额与崩溃恢复",
          description: "默认每挂载 1 GiB 暂存空间，异常退出后可识别并清理残留。",
        },
        {
          id: "cli",
          title: "设置页与命令行",
          description: "默认关闭的主开关、依赖检测，以及 mount / unmount / doctor 命令。",
        },
      ],
    },
    {
      id: "native",
      title: "性能与平台",
      description: "原生 GPU 绘制，轻量且跨平台一致。",
      items: [
        {
          id: "gpu",
          title: "原生 GPU",
          description: "Go + MyGo 直接绘制，没有 Electron 或 Chromium。",
        },
        {
          id: "metrics",
          title: "轻量快速",
          description: "约 180 ms 冷启动、137 MiB 空闲内存、47.9 MiB 单文件。",
        },
        {
          id: "desktop",
          title: "三端一致",
          description: "macOS、Windows 与 Linux 共用同一套界面和快捷键。",
        },
        {
          id: "signing",
          title: "签名与公证",
          description: "macOS 使用 Developer ID 签名并公证，Windows 通过 SignPath 签名。",
        },
        {
          id: "mobile",
          title: "移动共享端",
          description: "Android 13+ 与 iOS 17+ 作为 Sonar Connect 只读共享端。",
        },
      ],
    },
  ],
  en: [
    {
      id: "connect",
      title: "Every device and cloud in one place",
      description: "Local drives, remote hosts, phones and object storage — all in the sidebar.",
      items: [
        {
          id: "ssh",
          title: "SSH / SFTP",
          description: "Import ~/.ssh/config, use ProxyJump, verify host fingerprints and keep credentials in the keychain.",
        },
        {
          id: "smb-webdav",
          title: "SMB and WebDAV",
          description: "Pure-Go connections to LAN shares and WebDAV servers, just like local folders.",
        },
        {
          id: "connect",
          title: "Sonar Connect",
          description: "LAN direct with automatic relay fallback; Android and iOS join as read-only share endpoints.",
        },
        {
          id: "storage",
          title: "Object storage",
          description:
            "AWS S3, Cloudflare R2, Alibaba Cloud OSS, Tencent Cloud COS, Qiniu Kodo, Volcengine TOS and custom S3.",
        },
        {
          id: "rclone",
          title: "rclone import",
          description: "Import supported device configs from rclone.conf in one step.",
        },
        {
          id: "locations",
          title: "Locations & Devices",
          description: "Favorites and remote devices in one place, with drag reorder and pinning.",
        },
      ],
    },
    {
      id: "preview",
      title: "Native preview and editing",
      description: "Open and edit everyday files right inside Sonar.",
      items: [
        {
          id: "markdown",
          title: "Markdown",
          description: "Native WYSIWYG and source editing with tables, formulas and Mermaid.",
        },
        {
          id: "code",
          title: "Code and JSON",
          description: "Syntax-highlighted editing for dozens of languages and configs, locally or remotely.",
        },
        {
          id: "pdf",
          title: "PDF",
          description: "Streaming range loading, search, outline, thumbnails and encrypted PDFs.",
        },
        {
          id: "office",
          title: "Word / Excel / CSV",
          description: "Native document rendering and virtual grids with search, filter and copy.",
        },
        {
          id: "images",
          title: "Image preview and editor",
          description: "Zoom, rotate, crop, resize and convert formats while keeping EXIF / ICC metadata.",
        },
        {
          id: "media",
          title: "Audio and video",
          description: "Native local and remote playback with seek, speed, volume and fullscreen.",
        },
        {
          id: "archives",
          title: "Archives and plugins",
          description: "Browse archives in columns without extracting, and extend formats with plugins.",
        },
      ],
    },
    {
      id: "workflow",
      title: "Built for cross-machine work",
      description: "Designed for moving between hosts all day.",
      items: [
        {
          id: "tabs-splits",
          title: "Tabs and free splits",
          description: "Up to four directory panes, plus split previews for side-by-side comparison.",
        },
        {
          id: "quickjump",
          title: "Quick Jump",
          description: "⌘K search for folders, tags, contents and remote hosts, with federated search.",
        },
        {
          id: "command-panel",
          title: "$ command panel",
          description: "Run commands in the current folder, stream output to a read-only tab and save tool actions.",
        },
        {
          id: "workspaces",
          title: "Workspaces",
          description: "Gather files and folders from any host into one virtual directory.",
        },
        {
          id: "staging",
          title: "Staging Area",
          description: "Collect files in a bottom tray, multi-select and drag out to move.",
        },
        {
          id: "dev-mode",
          title: "Dev Mode",
          description: "Opening a Git repository switches to tree view, diffs and the developer sidebar.",
        },
        {
          id: "sync",
          title: "Sonar Sync",
          description: "One-way folder sync to another device with automatic reconnect and resume.",
        },
        {
          id: "system",
          title: "Finder tags and OS integration",
          description: "Native color tags, shared clipboard, Open With routes and in-app Trash.",
        },
      ],
    },
    {
      id: "trust",
      title: "Operations and safety",
      description: "Fast cross-host work should also be undoable and auditable.",
      items: [
        {
          id: "history",
          title: "History and undo",
          description: "Moves, deletes, overwrites and transfers are logged and reversible across sessions.",
        },
        {
          id: "transfer",
          title: "Transfer hardening",
          description: "Bandwidth limits, post-transfer checksums and persistent queue history.",
        },
        {
          id: "compare",
          title: "Compare and safe apply",
          description: "Recursive comparison of any two locations, planned execution and rollback records.",
        },
        {
          id: "exec-policy",
          title: "Command policy",
          description: "Commands pass allowlists or confirmation and are written to the local audit log.",
        },
        {
          id: "credentials",
          title: "Credentials and privacy",
          description: "Passwords and keys live in the system keychain; CloudOnly iCloud files are never silently downloaded.",
        },
      ],
    },
    {
      id: "ai",
      title: "AI Agent file gateway",
      description: "Access every connected storage and device like local files — with permissions controlled by Sonar.",
      items: [
        {
          id: "everywhere",
          title: "Every location, one entry",
          description: "Local files, SSH, SMB, WebDAV, object storage, Sonar Connect and phone share endpoints.",
        },
        {
          id: "clients",
          title: "One-click AI client setup",
          description: "Built-in setup for Claude Code, Codex CLI, Cursor and Claude Desktop.",
        },
        {
          id: "permissions",
          title: "Permissions controlled by Sonar",
          description: "Per-device, folder and scope grants with sensitive paths always blocked; off and read-only by default.",
        },
        {
          id: "transport",
          title: "Local transport and audit",
          description: "Communicates over local IPC and records every allowed or denied call.",
        },
        {
          id: "formats",
          title: "Multi-format reads",
          description: "Text, Office, PDF, images and archives with bounded read budgets.",
        },
        {
          id: "semantic",
          title: "Optional semantic search",
          description: "Connect Ollama or an OpenAI-compatible service to blend semantic results into search.",
        },
      ],
    },
    {
      id: "mount",
      title: "Native OS Mount",
      description: "Mount cloud storage as a disk for Finder, Explorer and terminals.",
      items: [
        {
          id: "platforms",
          title: "macOS · Windows · Linux",
          description: "FSKit on macOS 26+, official WinFsp on Windows and FUSE3 on Linux.",
        },
        {
          id: "storage",
          title: "S3 and Sonar Connect",
          description: "Mount buckets and connected devices as native disks.",
        },
        {
          id: "writable",
          title: "Writable with conflict guards",
          description: "Local staging writes with explicit conflicts and no silent overwrites.",
        },
        {
          id: "recovery",
          title: "Quota and crash recovery",
          description: "1 GiB staging quota per mount by default, with leftover cleanup after a crash.",
        },
        {
          id: "cli",
          title: "Settings and CLI",
          description: "Default-off master switch, dependency checks and mount / unmount / doctor commands.",
        },
      ],
    },
    {
      id: "native",
      title: "Performance and platforms",
      description: "Native GPU rendering that stays light and consistent everywhere.",
      items: [
        {
          id: "gpu",
          title: "Native GPU",
          description: "Drawn directly with Go and MyGo — no Electron or Chromium.",
        },
        {
          id: "metrics",
          title: "Fast and light",
          description: "~180 ms cold start, ~137 MiB idle memory and a 47.9 MiB binary.",
        },
        {
          id: "desktop",
          title: "Consistent on three desktops",
          description: "macOS, Windows and Linux share the same interface and shortcuts.",
        },
        {
          id: "signing",
          title: "Signed and notarized",
          description: "Developer ID signing and Apple notarization on macOS, SignPath signing on Windows.",
        },
        {
          id: "mobile",
          title: "Mobile share endpoints",
          description: "Android 13+ and iOS 17+ join as read-only Sonar Connect endpoints.",
        },
      ],
    },
  ],
};
