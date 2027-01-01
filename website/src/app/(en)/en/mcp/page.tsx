import { McpPage } from "@/components/mcp/mcp-page";
import { pageMetadata } from "@/lib/metadata";

export const metadata = pageMetadata("en", "mcp");

export default function EnMcpPage() {
  return <McpPage lang="en" />;
}
