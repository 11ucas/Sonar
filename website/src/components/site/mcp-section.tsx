"use client";

import Link from "next/link";
import { ArrowDown, ArrowRight } from "lucide-react";
import { homeCopyByLang } from "@/lib/home";
import { MCP_DOCS_URL } from "@/lib/site";
import { assetPath, cn } from "@/lib/utils";
import { CrossTick, MonoTag, SectionFrame, SectionHeader } from "./architectural";
import { CommandBar } from "./copy-command";
import { EngineeringFrame, FrameWindowBar } from "./engineering-frame";
import { useSite } from "./site-provider";

export function McpSection() {
  const { lang, t } = useSite();
  const copy = homeCopyByLang[lang].mcp;

  return (
    <SectionFrame id="mcp">
      <SectionHeader
        eyebrow={copy.eyebrow}
        title={copy.title}
        description={copy.description}
      />

      <div className="pt-8">
        <div className="grid border border-border/70 bg-card/30 lg:grid-cols-[minmax(0,0.72fr)_34px_minmax(0,1.08fr)_34px_minmax(0,0.86fr)] lg:items-stretch">
          <div className="min-w-0 p-4 sm:p-5">
            <div className="mono-label text-muted-foreground">{copy.flow.clientsLabel}</div>
            <div className="mt-4 space-y-2">
              {copy.flow.clients.map((client, index) => (
                <div
                  key={client}
                  className="flex items-center justify-between gap-3 border border-border/70 bg-background/70 px-3 py-2.5"
                >
                  <span className="flex min-w-0 items-center gap-2.5">
                    <span className="font-mono text-[9px] text-muted-foreground/60">
                      0{index + 1}
                    </span>
                    <span className="truncate text-xs text-foreground">{client}</span>
                  </span>
                  <span className="h-1.5 w-1.5 shrink-0 bg-foreground/70" />
                </div>
              ))}
            </div>
          </div>

          <div className="flex items-center justify-center border-y border-border/70 py-2 lg:border-x lg:border-y-0">
            <ArrowDown className="h-4 w-4 text-muted-foreground lg:hidden" />
            <ArrowRight className="hidden h-4 w-4 text-muted-foreground lg:block" />
          </div>

          <div className="min-w-0 p-4 sm:p-5">
            <div className="flex h-full flex-col border border-foreground/30 bg-foreground p-4 text-background sm:p-5">
              <div className="flex items-center justify-between gap-3">
                <span className="font-mono text-[10px] uppercase tracking-[0.16em] text-background/60">
                  {copy.flow.gatewayLabel}
                </span>
                <span className="h-2 w-2 bg-background/80" />
              </div>
              <h3 className="mt-3 text-2xl font-semibold tracking-[-0.035em] text-background">
                {copy.flow.gatewayTitle}
              </h3>
              <p className="mt-2 text-xs leading-6 text-background/70">{copy.flow.gatewayNote}</p>
              <div className="mt-5 grid gap-2 sm:grid-cols-2">
                {copy.flow.gatewayPoints.map((point) => (
                  <div
                    key={point}
                    className="flex items-start gap-2 border border-background/15 px-2.5 py-2 text-[11px] leading-4 text-background/85"
                  >
                    <CrossTick className="mt-[3px] shrink-0 text-background/70" />
                    <span>{point}</span>
                  </div>
                ))}
              </div>
              <div className="mt-auto flex flex-wrap gap-2 pt-5 font-mono text-[9px] uppercase tracking-[0.14em]">
                <span className="border border-background/25 bg-background px-2 py-1 text-foreground">
                  {copy.flow.allowedLabel}
                </span>
                <span className="border border-background/30 px-2 py-1 text-background/80">
                  {copy.flow.deniedLabel}
                </span>
                <span className="ml-auto self-center text-background/55">LOCAL IPC</span>
              </div>
            </div>
          </div>

          <div className="flex items-center justify-center border-y border-border/70 py-2 lg:border-x lg:border-y-0">
            <ArrowDown className="h-4 w-4 text-muted-foreground lg:hidden" />
            <ArrowRight className="hidden h-4 w-4 text-muted-foreground lg:block" />
          </div>

          <div className="min-w-0 p-4 sm:p-5">
            <div className="mono-label text-muted-foreground">{copy.flow.sourcesLabel}</div>
            <div className="mt-4 flex flex-wrap gap-1.5">
              {copy.flow.sources.map((source) => (
                <MonoTag key={source} tone="muted" className="h-7 tracking-[0.08em]">
                  {source}
                </MonoTag>
              ))}
            </div>
            <p className="mt-5 border-t border-border/70 pt-3 text-xs leading-6 text-muted-foreground">
              {copy.flow.gatewayNote}
            </p>
          </div>
        </div>

        <div className="mt-8 grid gap-6 lg:grid-cols-[minmax(0,0.96fr)_minmax(0,1.04fr)]">
          <div className="min-w-0">
            <div className="grid border-l border-t border-border/70 sm:grid-cols-2">
              {copy.security.map((item, index) => (
                <div
                  key={item.title}
                  className="border-b border-r border-border/70 bg-card/30 p-4 sm:p-5"
                >
                  <div className="flex items-center justify-between gap-3">
                    <CrossTick className="text-foreground/70" />
                    <span className="font-mono text-[10px] text-muted-foreground/60">
                      S0{index + 1}
                    </span>
                  </div>
                  <h3 className="mt-4 text-[15px] font-semibold leading-snug text-foreground">
                    {item.title}
                  </h3>
                  <p className="mt-2 text-xs leading-6 text-muted-foreground">{item.description}</p>
                </div>
              ))}
            </div>

            <div className="mt-5">
              <CommandBar
                label={copy.commandLabel}
                command={copy.command}
                copyLabel={t.common.copy}
                copiedLabel={t.common.copied}
                failedLabel={t.common.copyFailed}
              />
            </div>

            <div className="mt-4 flex flex-wrap items-center gap-x-5 gap-y-2">
              <Link
                href={assetPath("/mcp/")}
                className="inline-flex items-center gap-1.5 text-xs font-medium text-foreground underline decoration-border underline-offset-4 hover:decoration-foreground"
              >
                {copy.cta}
                <ArrowRight className="h-3.5 w-3.5" />
              </Link>
              <a
                href={MCP_DOCS_URL}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-1.5 text-xs text-muted-foreground underline decoration-border underline-offset-4 hover:text-foreground"
              >
                {copy.manualCta}
                <ArrowRight className="h-3.5 w-3.5" />
              </a>
            </div>
          </div>

          <div className="min-w-0">
            <EngineeringFrame
              slot="MCP / POLICY AUDIT STREAM"
              title={copy.auditLabel}
              status="LIVE PLACEHOLDER"
              mediaNote="operation_logs / JSONL"
            >
              <FrameWindowBar title={copy.auditLabel} meta="operation_logs" />
              <div className="min-w-0 overflow-x-auto">
                <div className="min-w-[430px]">
                  <div className="grid grid-cols-[54px_minmax(0,0.86fr)_minmax(0,1.12fr)_minmax(0,0.95fr)] border-b border-white/10 px-3 py-2 font-mono text-[8px] uppercase tracking-[0.12em] text-zinc-600">
                    <span>{copy.auditColumns.result}</span>
                    <span>{copy.auditColumns.tool}</span>
                    <span>{copy.auditColumns.target}</span>
                    <span>{copy.auditColumns.detail}</span>
                  </div>
                  <div className="divide-y divide-white/[0.07]">
                    {copy.auditEvents.map((event) => (
                      <div
                        key={`${event.result}-${event.tool}-${event.target}`}
                        className="grid grid-cols-[54px_minmax(0,0.86fr)_minmax(0,1.12fr)_minmax(0,0.95fr)] items-start gap-2 px-3 py-2.5 font-mono text-[9px]"
                      >
                        <span
                          className={cn(
                            "inline-flex h-5 items-center justify-center border px-1 text-[8px] tracking-[0.08em]",
                            event.result === "DENY"
                              ? "border-white/45 text-zinc-100"
                              : "border-white/10 text-zinc-500",
                          )}
                        >
                          {event.result}
                        </span>
                        <span className="min-w-0 truncate text-zinc-300">{event.tool}</span>
                        <span className="min-w-0 truncate text-zinc-500">{event.target}</span>
                        <span className="min-w-0 truncate text-zinc-600">{event.detail}</span>
                      </div>
                    ))}
                  </div>
                </div>
              </div>
              <div className="border-t border-white/10 px-3 py-2.5 font-mono text-[9px] leading-4 text-zinc-600">
                {copy.auditNote}
              </div>
            </EngineeringFrame>
          </div>
        </div>
      </div>
    </SectionFrame>
  );
}
