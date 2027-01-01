"use client";

import { ArrowLeft, Download, FolderLock, Network, ShieldCheck, type LucideIcon } from "lucide-react";
import Footer from "@/components/navigation/footer";
import { Navbar } from "@/components/navigation/navbar";
import { Button } from "@/components/ui/button";
import { QuickJump } from "@/components/site/quick-jump";
import { RealAppDemo } from "@/components/site/real-app-demo";
import { useSite } from "@/components/site/site-provider";
import { assetPath } from "@/lib/utils";

const copy = {
  zh: {
    title: "让 AI 像访问本地文件一样，访问所有存储与设备。",
    desc: "Claude Code、Codex CLI、Cursor 和 Claude Desktop 通过 Sonar MCP 访问本机、SSH、SMB、WebDAV、对象存储、Sonar Connect 与手机共享端，所有权限由 Sonar 管控。",
    docs: "查看配置文档",
    back: "返回首页",
    features: [
      {
        title: "权限由 Sonar 管控",
        desc: "按设备、文件夹和权限范围授权；默认关闭、默认只读，敏感路径永远不可访问。",
      },
      {
        title: "覆盖所有连接",
        desc: "本机、SSH、SMB、WebDAV、对象存储、Sonar Connect 与手机共享端，一个网关统一访问。",
      },
      {
        title: "本机通信与审计",
        desc: "仅通过本机 IPC 通信，每次允许与拒绝调用都会写入本地审计。",
      },
    ],
  },
  en: {
    title: "AI access to every storage and device, just like local files.",
    desc: "Claude Code, Codex CLI, Cursor and Claude Desktop reach local files, SSH, SMB, WebDAV, object storage, Sonar Connect and phone share endpoints through Sonar MCP — with every permission controlled by Sonar.",
    docs: "Read the setup guide",
    back: "Back to home",
    features: [
      {
        title: "Permissions controlled by Sonar",
        desc: "Grant by device, folder and scope; off and read-only by default with sensitive paths always blocked.",
      },
      {
        title: "Every connection covered",
        desc: "Local files, SSH, SMB, WebDAV, object storage, Sonar Connect and phone share endpoints in one gateway.",
      },
      {
        title: "Local transport and audit",
        desc: "Communicates over local IPC and records every allowed or denied call locally.",
      },
    ],
  },
} as const;

const ICONS: LucideIcon[] = [ShieldCheck, Network, FolderLock];

export default function MCPPage() {
  const { lang } = useSite();
  const c = copy[lang];
  const home = assetPath("/");

  return (
    <div className="flex min-h-screen flex-col bg-background">
      <Navbar />
      <main id="top" className="flex-1">
        <section className="relative overflow-hidden">
          <div
            aria-hidden
            className="pointer-events-none absolute inset-x-0 top-0 -z-10 h-[420px] bg-[radial-gradient(60%_60%_at_50%_0%,rgba(1,97,239,0.10),transparent_72%)] dark:bg-[radial-gradient(60%_60%_at_50%_0%,rgba(1,97,239,0.18),transparent_72%)]"
          />
          <div className="mx-auto max-w-7xl px-4 sm:px-6">
            <div className="mx-auto max-w-4xl pb-10 pt-14 text-center md:pb-14 md:pt-20">
              <h1 className="text-balance text-4xl font-bold leading-[1.08] tracking-tighter text-heading sm:text-5xl md:text-6xl">
                {c.title}
              </h1>
              <p className="mx-auto mt-6 max-w-3xl text-balance text-lg leading-relaxed text-muted-foreground md:text-xl">
                {c.desc}
              </p>
              <div className="mt-8 flex flex-col justify-center gap-3 sm:flex-row">
                <Button asChild size="lg">
                  <a
                    href="https://github.com/11ucas/Sonar/blob/main/docs/configuration.md"
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    <Download className="mr-2 h-4 w-4" />
                    {c.docs}
                  </a>
                </Button>
                <Button asChild variant="secondary" size="lg">
                  <a href={home}>
                    <ArrowLeft className="mr-2 h-4 w-4" />
                    {c.back}
                  </a>
                </Button>
              </div>
            </div>
            <div className="mx-auto max-w-5xl pb-14 md:pb-20">
              <RealAppDemo
                demo="mcp"
                order={["permissions", "clients", "gateway", "audit"]}
                alt={c.title}
              />
            </div>
          </div>
        </section>

        <section className="border-t border-border py-14 md:py-20">
          <div className="mx-auto grid max-w-5xl gap-8 px-4 sm:px-6 md:grid-cols-3">
            {c.features.map((feature, index) => {
              const Icon = ICONS[index] ?? ShieldCheck;
              return (
                <div key={feature.title} className="text-center md:text-left">
                  <span className="inline-flex h-10 w-10 items-center justify-center rounded-full bg-primary/10 text-primary">
                    <Icon className="h-5 w-5" />
                  </span>
                  <h2 className="mt-4 text-lg font-semibold text-heading">{feature.title}</h2>
                  <p className="mt-2 text-[15px] leading-relaxed text-muted-foreground">{feature.desc}</p>
                </div>
              );
            })}
          </div>
        </section>
      </main>
      <Footer />
      <QuickJump />
    </div>
  );
}
