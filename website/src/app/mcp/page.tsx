"use client";

import {
  BookOpen,
  CheckCircle2,
  FileSearch,
  FolderLock,
  KeyRound,
  Plug,
  ShieldCheck,
  Terminal,
} from "lucide-react";
import Footer from "@/components/navigation/footer";
import { Navbar } from "@/components/navigation/navbar";
import MaxWidthWrapper from "@/components/global/max-width-wrapper";
import { useSite } from "@/components/site/site-provider";

const copy = {
  zh: {
    badge: "AI Agent 文件网关",
    title: "让 Claude Code、Codex CLI、Cursor 安全读取你的文件",
    desc: "Sonar MCP 把本机、SSH、SMB、WebDAV、对象存储和 Sonar Connect 设备变成受控的文件工具面。默认关闭，开启后默认只读，敏感路径永远拦截，所有调用写入本地审计记录。",
    cta: "查看 README 配置说明",
    clients: "支持一键接入",
    stepsTitle: "三步接入",
    steps: [
      ["打开设置 → AI 网关（MCP）", "启用网关，按设备选择允许访问的文件夹；默认不开放整个用户目录。"],
      ["一键配置你的 AI 客户端", "内置 Claude Code、Codex CLI、Cursor、Claude Desktop 的配置写入与命令复制。"],
      ["在客户端中开始提问", "AI 可通过标准 MCP 搜索、列出并读取已授权文件；结果可暂存到 Sonar Space。"],
    ],
    featuresTitle: "安全模型",
    features: [
      ["默认最小权限", "默认关闭、开启后只读；按设备/目录白名单授权。"],
      ["硬编码敏感路径拦截", "~/.ssh、云凭据、钥匙串、浏览器密码库、.env 与私钥永远不可豁免。"],
      ["仅本机通信", "Unix Socket / Windows Named Pipe；可选 Streamable HTTP 仅绑定 127.0.0.1 并校验 Host、Origin、Bearer Token。"],
      ["完整审计", "每次允许与拒绝调用写入本地 operation_logs，可在设置页筛选查看拒绝原因。"],
      ["预算与防泄漏", "文本/表格/PDF/图片按预算截断；iCloud 仅云端文件不会被静默下载。"],
      ["多格式只读", "文本、代码、Word、Excel、CSV、PDF、图片、压缩包与微信 .dat 资源。"],
    ],
    toolsTitle: "MCP 工具面",
    tools: [
      ["sonar_list_hosts", "列出已授权设备"],
      ["sonar_search", "搜索授权目录"],
      ["sonar_list_dir", "浏览目录"],
      ["sonar_stat", "查看文件元数据"],
      ["sonar_read_file", "按预算只读文件内容"],
      ["sonar_space_stage", "暂存引用到 Sonar Space"],
    ],
    commandTitle: "手动启动",
    command: "sonar mcp --when-closed=launch",
  },
  en: {
    badge: "AI Agent File Gateway",
    title: "Let Claude Code, Codex CLI and Cursor read your files safely",
    desc: "Sonar MCP exposes local files, SSH servers, SMB/WebDAV shares, object storage and Sonar Connect devices through a guarded file tool surface. Off by default, read-only when enabled, sensitive paths are never exempt, and every call is audited locally.",
    cta: "Read setup guide",
    clients: "One-click setup for",
    stepsTitle: "Connect in three steps",
    steps: [
      ["Open Settings → AI Gateway (MCP)", "Enable the gateway and allow only the devices and folders you choose. Your home folder is never exposed by default."],
      ["Configure your AI client", "Built-in setup for Claude Code, Codex CLI, Cursor and Claude Desktop, with config writing and copyable commands."],
      ["Start asking in your client", "AI clients search, list and read authorized files over standard MCP; results can be staged in Sonar Space."],
    ],
    featuresTitle: "Security model",
    features: [
      ["Least privilege by default", "Off by default and read-only when enabled, with per-device and per-folder allowlists."],
      ["Hardcoded sensitive-path denylist", "~/.ssh, cloud credentials, keychains, browser secrets, .env and private keys can never be exempted."],
      ["Local-only transport", "Unix socket / Windows Named Pipe. Optional Streamable HTTP binds 127.0.0.1 and validates Host, Origin and Bearer Token."],
      ["Full local audit", "Every allowed and denied call is written to operation_logs and can be filtered in Settings with denial reasons."],
      ["Budgets and leak guards", "Text, tables, PDF and images are bounded; CloudOnly iCloud items are never silently downloaded."],
      ["Multi-format read-only", "Text, code, Word, Excel, CSV, PDF, images, archive members and WeChat .dat resources."],
    ],
    toolsTitle: "MCP tool surface",
    tools: [
      ["sonar_list_hosts", "List authorized devices"],
      ["sonar_search", "Search authorized folders"],
      ["sonar_list_dir", "List a directory"],
      ["sonar_stat", "Inspect file metadata"],
      ["sonar_read_file", "Read file content with budgets"],
      ["sonar_space_stage", "Stage references in Sonar Space"],
    ],
    commandTitle: "Run manually",
    command: "sonar mcp --when-closed=launch",
  },
} as const;

const clientNames = ["Claude Code", "Codex CLI", "Cursor", "Claude Desktop"];

export default function MCPPage() {
  const { lang } = useSite();
  const c = copy[lang];
  return (
    <div className="relative min-h-screen w-full overflow-x-clip">
      <Navbar />
      <main id="top" className="relative z-0">
        <section className="border-b border-border/60 bg-gradient-to-b from-violet-500/10 via-background to-background py-20">
          <MaxWidthWrapper className="max-w-5xl">
            <div className="inline-flex items-center gap-2 rounded-full border border-violet-400/40 bg-violet-500/10 px-3 py-1 text-xs font-medium text-violet-300">
              <Plug className="h-3.5 w-3.5" />
              {c.badge}
            </div>
            <h1 className="mt-5 max-w-3xl text-balance text-4xl font-semibold tracking-tight md:text-5xl">
              {c.title}
            </h1>
            <p className="mt-5 max-w-3xl text-base leading-7 text-muted-foreground md:text-lg">
              {c.desc}
            </p>
            <div className="mt-7 flex flex-wrap items-center gap-3">
              <a
                href="https://github.com/11ucas/Sonar/blob/main/docs/configuration.md"
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-2 rounded-lg bg-foreground px-4 py-2.5 text-sm font-medium text-background transition-opacity hover:opacity-90"
              >
                <BookOpen className="h-4 w-4" />
                {c.cta}
              </a>
              <span className="text-sm text-muted-foreground">{c.clients}:</span>
              <div className="flex flex-wrap gap-2">
                {clientNames.map((name) => (
                  <span key={name} className="rounded-full border border-border px-2.5 py-1 text-xs text-muted-foreground">
                    {name}
                  </span>
                ))}
              </div>
            </div>
          </MaxWidthWrapper>
        </section>

        <section className="py-16">
          <MaxWidthWrapper className="max-w-5xl">
            <h2 className="text-2xl font-semibold tracking-tight">{c.stepsTitle}</h2>
            <div className="mt-8 grid gap-4 md:grid-cols-3">
              {c.steps.map(([title, body], i) => (
                <div key={title} className="rounded-xl border border-border bg-card p-5">
                  <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-violet-500/15 text-sm font-semibold text-violet-300">
                    {i + 1}
                  </div>
                  <h3 className="mt-4 text-base font-medium">{title}</h3>
                  <p className="mt-2 text-sm leading-6 text-muted-foreground">{body}</p>
                </div>
              ))}
            </div>
          </MaxWidthWrapper>
        </section>

        <section className="border-y border-border/60 bg-muted/20 py-16">
          <MaxWidthWrapper className="max-w-5xl">
            <h2 className="text-2xl font-semibold tracking-tight">{c.featuresTitle}</h2>
            <div className="mt-8 grid gap-4 md:grid-cols-2">
              {c.features.map(([title, body], i) => {
                const icons = [KeyRound, ShieldCheck, FolderLock, FileSearch, CheckCircle2, Terminal];
                const Icon = icons[i] ?? ShieldCheck;
                return (
                  <div key={title} className="flex gap-4 rounded-xl border border-border bg-background/70 p-5">
                    <Icon className="mt-0.5 h-5 w-5 shrink-0 text-violet-400" />
                    <div>
                      <h3 className="text-sm font-medium">{title}</h3>
                      <p className="mt-1.5 text-sm leading-6 text-muted-foreground">{body}</p>
                    </div>
                  </div>
                );
              })}
            </div>
          </MaxWidthWrapper>
        </section>

        <section className="py-16">
          <MaxWidthWrapper className="max-w-5xl">
            <div className="grid gap-6 md:grid-cols-2">
              <div className="rounded-xl border border-border bg-card p-6">
                <h2 className="text-xl font-semibold tracking-tight">{c.toolsTitle}</h2>
                <div className="mt-4 divide-y divide-border">
                  {c.tools.map(([name, desc]) => (
                    <div key={name} className="py-2.5 text-sm">
                      <code className="text-violet-300">{name}</code>
                      <span className="ml-3 text-muted-foreground">{desc}</span>
                    </div>
                  ))}
                </div>
              </div>
              <div className="flex flex-col justify-center rounded-xl border border-border bg-card p-6">
                <h2 className="text-xl font-semibold tracking-tight">{c.commandTitle}</h2>
                <pre className="mt-4 overflow-x-auto rounded-lg border border-border bg-background p-4 text-sm">
                  <code>{c.command}</code>
                </pre>
                <p className="mt-4 text-sm leading-6 text-muted-foreground">
                  {lang === "zh"
                    ? "网关默认通过本机 IPC 通信；关闭桌面端时会按 --when-closed 自动拉起托盘、进入只读无头模式或返回错误。"
                    : "The gateway communicates over local IPC. When the desktop is closed, --when-closed controls tray auto-launch, isolated read-only headless mode, or an error."}
                </p>
              </div>
            </div>
          </MaxWidthWrapper>
        </section>
      </main>
      <Footer />
    </div>
  );
}
