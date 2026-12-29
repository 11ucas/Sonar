import type { Metadata } from "next";
import { FeaturesPageContent } from "@/components/site/features-page";

export const metadata: Metadata = {
  title: "全部功能 | Sonar",
  description:
    "Sonar 的全部功能：连接所有设备与云、原生预览与编辑、跨机器工作流、可撤销操作、AI 网关与系统原生挂载。",
  alternates: { canonical: "https://mysonar.app/features/" },
  openGraph: {
    type: "website",
    title: "All features — Sonar",
    description:
      "Every Sonar feature: devices and cloud storage, native previews, cross-machine workflow, undoable operations, AI Gateway and native OS Mount.",
  },
};

export default function FeaturesPage() {
  return <FeaturesPageContent />;
}
