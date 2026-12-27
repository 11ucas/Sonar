import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "AI 网关（MCP）| Sonar",
  description:
    "Sonar 内置 MCP 网关，让 Claude Code、Codex CLI、Cursor 和 Claude Desktop 像访问本地文件一样访问所有存储与设备，权限由 Sonar 管控。",
};

export default function McpLayout({ children }: { children: React.ReactNode }) {
  return children;
}
