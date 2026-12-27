import type { Lang } from "./assets";

export interface CapabilityItem {
  id: string;
  icon: string;
  title: string;
  description: string;
  href: string;
}

const zh: CapabilityItem[] = [
  {
    id: "workspaces",
    icon: "layers",
    title: "工作区",
    description: "把任意主机上的文件汇聚到同一个虚拟目录。",
    href: "/features/#workflow",
  },
  {
    id: "command-panel",
    icon: "terminal",
    title: "$ 命令面板",
    description: "在当前目录执行命令，流式输出到只读标签页。",
    href: "/features/#workflow",
  },
  {
    id: "sync",
    icon: "refresh",
    title: "Sonar Sync",
    description: "单向同步到另一台设备，离线自动重连续传。",
    href: "/features/#workflow",
  },
  {
    id: "system",
    icon: "tags",
    title: "Finder 标签与系统集成",
    description: "原生彩色标签、剪贴板互通与应用内废纸篓。",
    href: "/features/#workflow",
  },
  {
    id: "compare",
    icon: "compare",
    title: "对比与安全执行",
    description: "任意两个位置递归对比，按计划执行并保留回滚。",
    href: "/features/#trust",
  },
  {
    id: "transfer",
    icon: "arrows",
    title: "传输加固",
    description: "带宽限制、完成后校验和与队列历史。",
    href: "/features/#trust",
  },
  {
    id: "credentials",
    icon: "key",
    title: "凭据与隐私",
    description: "密钥存入系统钥匙串，云端文件不会被静默下载。",
    href: "/features/#trust",
  },
  {
    id: "semantic",
    icon: "sparkles",
    title: "语义搜索",
    description: "接入 Ollama 或 OpenAI 兼容服务，混入全局搜索。",
    href: "/features/#ai",
  },
  {
    id: "archives",
    icon: "archive",
    title: "压缩包与插件",
    description: "多栏浏览压缩包无需解压，插件扩展更多格式。",
    href: "/features/#preview",
  },
  {
    id: "media",
    icon: "play",
    title: "音频与视频",
    description: "本地与远程原生播放，支持倍速、音量和全屏。",
    href: "/features/#preview",
  },
  {
    id: "signing",
    icon: "badge",
    title: "签名与公证",
    description: "macOS 使用 Developer ID 签名并公证，Windows 通过 SignPath 签名。",
    href: "/features/#native",
  },
  {
    id: "mobile",
    icon: "phone",
    title: "移动共享端",
    description: "Android 13+ 与 iOS 17+ 作为 Sonar Connect 只读共享端。",
    href: "/features/#native",
  },
];

const en: CapabilityItem[] = [
  {
    id: "workspaces",
    icon: "layers",
    title: "Workspaces",
    description: "Gather files from any host into one virtual directory.",
    href: "/features/#workflow",
  },
  {
    id: "command-panel",
    icon: "terminal",
    title: "$ Command panel",
    description: "Run commands in the current folder with streamed output.",
    href: "/features/#workflow",
  },
  {
    id: "sync",
    icon: "refresh",
    title: "Sonar Sync",
    description: "One-way sync to another device with resume after reconnect.",
    href: "/features/#workflow",
  },
  {
    id: "system",
    icon: "tags",
    title: "Finder tags & system integration",
    description: "Native color tags, clipboard bridge and in-app trash.",
    href: "/features/#workflow",
  },
  {
    id: "compare",
    icon: "compare",
    title: "Compare & safe apply",
    description: "Recursive compare across two locations with rollback records.",
    href: "/features/#trust",
  },
  {
    id: "transfer",
    icon: "arrows",
    title: "Hardened transfers",
    description: "Bandwidth limits, post-transfer checksums and queue history.",
    href: "/features/#trust",
  },
  {
    id: "credentials",
    icon: "key",
    title: "Credentials & privacy",
    description: "Keys live in the system keychain; cloud files stay in the cloud.",
    href: "/features/#trust",
  },
  {
    id: "semantic",
    icon: "sparkles",
    title: "Semantic search",
    description: "Bring in Ollama or any OpenAI-compatible endpoint.",
    href: "/features/#ai",
  },
  {
    id: "archives",
    icon: "archive",
    title: "Archives & plugins",
    description: "Browse archives in columns without extracting; extend formats.",
    href: "/features/#preview",
  },
  {
    id: "media",
    icon: "play",
    title: "Audio & video",
    description: "Native local and remote playback with speed and fullscreen.",
    href: "/features/#preview",
  },
  {
    id: "signing",
    icon: "badge",
    title: "Signing & notarization",
    description: "Developer ID signing and notarization on macOS; SignPath on Windows.",
    href: "/features/#native",
  },
  {
    id: "mobile",
    icon: "phone",
    title: "Mobile share endpoints",
    description: "Android 13+ and iOS 17+ join as read-only Sonar Connect endpoints.",
    href: "/features/#native",
  },
];

export const capabilitiesByLang: Record<Lang, CapabilityItem[]> = { zh, en };
