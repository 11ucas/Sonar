"use client";

import {
  ArrowDown,
  ArrowRight,
  Bot,
  CheckCircle2,
  Cloud,
  Code2,
  Database,
  HardDrive,
  Lock,
  MessageSquare,
  Monitor,
  MousePointer2,
  Radio,
  ScrollText,
  Server,
  ShieldCheck,
  Smartphone,
  Terminal,
  Wifi,
} from "lucide-react";
import { homeCopyByLang } from "@/lib/home";
import { assetPath } from "@/lib/utils";
import { useSite } from "./site-provider";
import { MockChip, RealShot, SectionGrid, SectionHeading } from "./ui-mock";

const CLIENT_ICONS = [Code2, Terminal, MousePointer2, MessageSquare];
const SOURCE_ICONS = [Monitor, Server, Wifi, Cloud, Database, Radio, Smartphone];
const SECURITY_ICONS = [ShieldCheck, Lock, Radio, ScrollText];

function FlowArrow({ label }: { label: string }) {
  return (
    <div className="flex flex-col items-center justify-center gap-1.5 py-1 md:py-0">
      <span className="whitespace-nowrap rounded-full border border-primary/20 bg-primary/5 px-2 py-0.5 text-[10px] font-medium text-primary">
        {label}
      </span>
      <ArrowRight className="hidden h-5 w-5 text-primary/70 md:block" />
      <ArrowDown className="h-5 w-5 text-primary/70 md:hidden" />
    </div>
  );
}

export function McpSection() {
  const { lang } = useSite();
  const zh = lang === "zh";
  const copy = homeCopyByLang[lang].mcp;

  return (
    <section id="mcp" className="relative isolate scroll-mt-16 overflow-hidden border-t border-border/60 py-16 md:py-24">
      <SectionGrid />
      <div className="mx-auto max-w-7xl px-4 sm:px-6">
        <SectionHeading title={copy.title} subtitle={copy.subtitle} align="center" />

        <div className="relative mt-12 overflow-hidden rounded-3xl border border-border bg-card/80 p-4 shadow-[0_30px_80px_-48px_rgba(15,23,42,0.4)] backdrop-blur sm:p-6 md:p-8 dark:shadow-black/60">
          <div
            aria-hidden
            className="pointer-events-none absolute inset-x-16 top-1/2 -z-10 h-40 -translate-y-1/2 rounded-full bg-primary/10 blur-3xl"
          />
          <div className="grid items-stretch gap-4 md:grid-cols-[1fr_auto_1.15fr_auto_1fr] md:gap-2">
            <div className="rounded-2xl border border-border bg-background p-4">
              <div className="flex items-center gap-2 text-xs font-semibold text-muted-foreground">
                <Bot className="h-3.5 w-3.5 text-primary" />
                {copy.clientsLabel}
              </div>
              <div className="mt-3 space-y-2">
                {copy.clients.map((client, index) => {
                  const Icon = CLIENT_ICONS[index] ?? Bot;
                  return (
                    <div
                      key={client}
                      className="flex items-center gap-2.5 rounded-xl border border-border bg-muted/25 px-3 py-2.5 text-sm font-medium"
                    >
                      <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary">
                        <Icon className="h-3.5 w-3.5" />
                      </span>
                      {client}
                    </div>
                  );
                })}
              </div>
              <div className="mt-3 flex items-center gap-1.5 text-[11px] text-muted-foreground">
                <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                {zh ? "4 个客户端已接入" : "4 clients connected"}
              </div>
            </div>

            <FlowArrow label={copy.flowIn} />

            <div className="relative rounded-2xl border border-primary/40 bg-gradient-to-b from-primary/10 via-background to-background p-4 shadow-[0_18px_50px_-30px_rgba(1,97,239,0.55)]">
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-2 text-xs font-semibold text-primary">
                  <ShieldCheck className="h-4 w-4" />
                  {copy.gatewayLabel}
                </div>
                <MockChip tone="primary">{zh ? "本机 IPC" : "Local IPC"}</MockChip>
              </div>
              <div className="mt-3 text-lg font-bold tracking-tight text-heading">{copy.gatewayTitle}</div>
              <p className="mt-1.5 text-sm leading-relaxed text-muted-foreground">{copy.gatewayNote}</p>
              <div className="mt-4 grid grid-cols-2 gap-2">
                {copy.gatewayPoints.map((point) => (
                  <div
                    key={point}
                    className="flex items-start gap-1.5 rounded-lg border border-border/80 bg-background/80 px-2.5 py-2 text-[11px] font-medium leading-snug"
                  >
                    <CheckCircle2 className="mt-0.5 h-3 w-3 shrink-0 text-primary" />
                    {point}
                  </div>
                ))}
              </div>
            </div>

            <FlowArrow label={copy.flowOut} />

            <div className="rounded-2xl border border-border bg-background p-4">
              <div className="flex items-center gap-2 text-xs font-semibold text-muted-foreground">
                <HardDrive className="h-3.5 w-3.5 text-primary" />
                {copy.sourcesLabel}
              </div>
              <div className="mt-3 flex flex-wrap gap-1.5">
                {copy.sources.map((source, index) => {
                  const Icon = SOURCE_ICONS[index] ?? HardDrive;
                  return (
                    <span
                      key={source}
                      className="inline-flex items-center gap-1.5 rounded-lg border border-border bg-muted/25 px-2.5 py-2 text-[11px] font-medium"
                    >
                      <Icon className="h-3 w-3 text-primary" />
                      {source}
                    </span>
                  );
                })}
              </div>
              <p className="mt-3 text-[11px] leading-relaxed text-muted-foreground">
                {zh
                  ? "像访问本地文件一样访问所有存储与设备，权限由 Sonar 管控。"
                  : "Access every storage and device like local files — with permissions controlled by Sonar."}
              </p>
            </div>
          </div>
        </div>

        <div className="mt-8 grid gap-6 lg:grid-cols-[1.08fr_0.92fr] lg:items-center lg:gap-10">
          <RealShot
            lang={lang}
            name="mcp"
            alt={zh ? "Sonar AI 网关（MCP）权限设置界面，展示授权设备与目录" : "Sonar AI Gateway (MCP) permissions page with authorized devices and folders"}
          />
          <div>
            <div className="grid gap-4 sm:grid-cols-2">
              {copy.security.map((item, index) => {
                const Icon = SECURITY_ICONS[index] ?? ShieldCheck;
                return (
                  <div key={item.title} className="rounded-2xl border border-border bg-card p-4">
                    <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-primary/10 text-primary">
                      <Icon className="h-4 w-4" />
                    </span>
                    <h3 className="mt-3 text-[15px] font-semibold text-heading">{item.title}</h3>
                    <p className="mt-1.5 text-sm leading-relaxed text-muted-foreground">{item.description}</p>
                  </div>
                );
              })}
            </div>
            <div className="mt-5">
              <a
                href={assetPath("/mcp/")}
                className="inline-flex items-center gap-1.5 text-sm font-semibold text-primary underline-offset-4 hover:underline"
              >
                {copy.cta}
                <ArrowRight className="h-4 w-4" />
              </a>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
