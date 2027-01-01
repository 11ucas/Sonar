import type { Lang } from "./assets";

export interface ExtraContent {
  metaDescription: string;
}

export const extraByLang: Record<Lang, ExtraContent> = {
  zh: {
    metaDescription:
      "Sonar 1.0：轻量原生文件工作台。一个窗口连接本机、远程主机、云存储、AI 助手与系统磁盘，支持全格式原生预览编辑、MCP 网关与系统原生挂载。",
  },
  en: {
    metaDescription:
      "Sonar 1.0 — a fast, lightweight native file workspace. One window for local drives, remote hosts, cloud storage, AI assistants and native disks, with all-native previews, an MCP gateway and OS Mount.",
  },
};
