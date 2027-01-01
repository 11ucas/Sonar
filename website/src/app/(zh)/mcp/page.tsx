import { McpPage } from "@/components/mcp/mcp-page";
import { pageMetadata } from "@/lib/metadata";

export const metadata = pageMetadata("zh", "mcp");

export default function ZhMcpPage() {
  return <McpPage lang="zh" />;
}
