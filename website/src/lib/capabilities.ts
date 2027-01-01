import type { Lang } from "./assets";

export interface CapabilityItem {
  id: string;
  title: string;
  description: string;
  href: string;
}

const zh: CapabilityItem[] = [
  {
    id: "quickjump",
    title: "Quick Jump",
    description: "⌘K 搜索目录、标签、正文和远程主机，支持跨设备联邦搜索。",
    href: "/features/#workflow",
  },
  {
    id: "history",
    title: "操作时间线与撤销",
    description: "移动、删除、覆盖和传输都按时间线记录，可跨会话回滚。",
    href: "/features/#trust",
  },
  {
    id: "devmode",
    title: "Dev Mode",
    description: "打开 Git 仓库自动切换树形视图、提交差异和开发侧栏。",
    href: "/features/#workflow",
  },
  {
    id: "staging",
    title: "暂存区",
    description: "底部托盘暂存文件，支持多选与框选，拖出即移动。",
    href: "/features/#workflow",
  },
  {
    id: "workspaces",
    title: "工作区",
    description: "把任意主机上的文件和文件夹汇聚到同一个虚拟目录。",
    href: "/features/#workflow",
  },
  {
    id: "command-panel",
    title: "$ 命令面板",
    description: "在当前目录执行命令，流式输出到只读标签页，也能保存为工具动作。",
    href: "/features/#workflow",
  },
  {
    id: "sync",
    title: "Sonar Sync",
    description: "把本机文件夹单向同步到远端设备或 S3，支持校验、重连与续传。",
    href: "/features/#workflow",
  },
  {
    id: "rclone",
    title: "rclone 导入",
    description: "从 rclone.conf 一键导入 S3、SFTP、SMB 与 WebDAV 配置，凭据存入钥匙串。",
    href: "/features/#connect",
  },
  {
    id: "transfer",
    title: "传输加固",
    description: "带宽限制、完成后校验和与队列历史。",
    href: "/features/#trust",
  },
  {
    id: "credentials",
    title: "凭据与隐私",
    description: "密码与密钥存入系统钥匙串，iCloud 仅云端文件不会被静默下载。",
    href: "/features/#trust",
  },
  {
    id: "tags",
    title: "Finder 标签与系统集成",
    description: "原生彩色标签、剪贴板互通、打开方式与应用内废纸篓。",
    href: "/features/#workflow",
  },
  {
    id: "semantic",
    title: "语义搜索",
    description: "接入 Ollama 或 OpenAI 兼容服务，把语义结果混入全局搜索。",
    href: "/features/#ai",
  },
];

const en: CapabilityItem[] = [
  {
    id: "quickjump",
    title: "Quick Jump",
    description: "⌘K search across folders, tags, contents and remote hosts, with federated search.",
    href: "/features/#workflow",
  },
  {
    id: "history",
    title: "Timeline & rollback",
    description: "Moves, deletes, overwrites and transfers are logged in a timeline and reversible across sessions.",
    href: "/features/#trust",
  },
  {
    id: "devmode",
    title: "Dev Mode",
    description: "Opening a Git repo switches to tree view, commit diffs and a dev sidebar automatically.",
    href: "/features/#workflow",
  },
  {
    id: "staging",
    title: "Staging Area",
    description: "Collect files in a bottom tray with multi-select and marquee, then drag out to move.",
    href: "/features/#workflow",
  },
  {
    id: "workspaces",
    title: "Workspaces",
    description: "Gather files and folders from any host into one virtual directory.",
    href: "/features/#workflow",
  },
  {
    id: "command-panel",
    title: "$ command panel",
    description: "Run commands in the current folder, stream output to a read-only tab and save tool actions.",
    href: "/features/#workflow",
  },
  {
    id: "sync",
    title: "Sonar Sync",
    description: "One-way sync from a local folder to paired devices or S3 with checksums, reconnect and resume.",
    href: "/features/#workflow",
  },
  {
    id: "rclone",
    title: "rclone import",
    description: "Import S3, SFTP, SMB and WebDAV remotes from rclone.conf with credentials saved to the keychain.",
    href: "/features/#connect",
  },
  {
    id: "transfer",
    title: "Hardened transfers",
    description: "Bandwidth limits, post-transfer checksums and queue history.",
    href: "/features/#trust",
  },
  {
    id: "credentials",
    title: "Credentials & privacy",
    description: "Passwords and keys live in the system keychain; iCloud-only files are never downloaded silently.",
    href: "/features/#trust",
  },
  {
    id: "tags",
    title: "Finder tags & system integration",
    description: "Native color tags, clipboard bridge, open-with and in-app trash.",
    href: "/features/#workflow",
  },
  {
    id: "semantic",
    title: "Semantic search",
    description: "Plug in Ollama or any OpenAI-compatible service to blend semantic results into global search.",
    href: "/features/#ai",
  },
];

export const capabilitiesByLang: Record<Lang, CapabilityItem[]> = { zh, en };
