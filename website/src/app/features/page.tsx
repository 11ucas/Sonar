import type { Metadata } from "next";
import { FeaturesPageContent } from "@/components/site/features-page";

export const metadata: Metadata = {
  title: "功能手册 | Sonar 1.0",
  description:
    "Sonar 1.0 功能手册：统一接入层、100% 原生预览与编辑、跨机器工作台、可托付操作闭环、AI 安全文件网关 MCP、系统原生挂载 Mount 与跨平台实测性能。",
  alternates: { canonical: "https://mysonar.app/features/" },
  openGraph: {
    type: "website",
    title: "Feature manual — Sonar 1.0",
    description:
      "The Sonar 1.0 engineering manual: unified access, all-native preview and editing, cross-machine workbench, trustworthy operations, MCP gateway, native OS Mount and measured performance.",
  },
};

export default function FeaturesPage() {
  return <FeaturesPageContent />;
}
