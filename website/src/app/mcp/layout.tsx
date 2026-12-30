import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "AI 网关（MCP）| Sonar 1.0",
  description:
    "Sonar 1.0 AI 安全文件网关（MCP）：三步接入、--when-closed 运行模式、5 套可复制客户端配置、6 工具 / 4 资源规范与硬编码敏感路径安全模型。",
};

export default function McpLayout({ children }: { children: React.ReactNode }) {
  return children;
}
