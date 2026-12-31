import type { Lang } from "./assets";

export interface ExtraContent {
  metaDescription: string;
}

export const extraByLang: Record<Lang, ExtraContent> = {
  zh: {
    metaDescription:
      "Sonar 1.0：Go + MyGo 原生 GPU 文件工作台。统一接入本机、SSH / SMB / WebDAV、对象存储与手机共享端，内置系统原生挂载、AI 安全文件网关 MCP 与全格式原生预览编辑。",
  },
  en: {
    metaDescription:
      "Sonar 1.0 is a native Go + MyGo GPU file workspace uniting local files, SSH, SMB, WebDAV, object storage and mobile endpoints, with OS Mount, a secure MCP file gateway and all-native preview and editing.",
  },
};
