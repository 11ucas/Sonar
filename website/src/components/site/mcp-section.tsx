"use client";

import { useState } from "react";
import Link from "next/link";
import { ArrowRight } from "lucide-react";
import { homeCopyByLang } from "@/lib/home";
import { assetPath, cn } from "@/lib/utils";
import { MonoTag, SectionHeader, SiteContainer } from "./architectural";
import { CopyButton } from "./copy-command";
import { MediaStage } from "./engineering-frame";
import { useSite } from "./site-provider";

type AuditFilter = "all" | "allow" | "deny";

export function McpSection() {
  const { lang, t } = useSite();
  const copy = homeCopyByLang[lang].mcp;
  const [filter, setFilter] = useState<AuditFilter>("all");
  const events =
    filter === "all" ? copy.auditEvents : copy.auditEvents.filter((event) => event.kind === filter);

  return (
    <section id="mcp" className="scroll-mt-20 border-t border-border/70 py-20 sm:py-28 lg:py-32">
      <SiteContainer>
        <SectionHeader
          eyebrow={copy.eyebrow}
          title={copy.title}
          description={copy.description}
          meta={
            <div className="flex flex-wrap gap-2">
              <MonoTag tone="inverse">MCP · 2025-11-25</MonoTag>
              <MonoTag tone="muted">OFF · READ-ONLY</MonoTag>
              <MonoTag tone="muted">LOCAL IPC</MonoTag>
              <MonoTag tone="muted">6 TOOLS · 4 RESOURCES</MonoTag>
            </div>
          }
        />

        <MediaStage slot="home-mcp-flow" className="mt-10 p-5 sm:p-7 lg:p-8">
          <div className="flex items-center justify-between gap-3">
            <span className="mono-label text-muted-foreground">{copy.flowLabel}</span>
            <span className="font-mono text-[10px] text-muted-foreground">
              CLIENT → GUARD → SOURCE
            </span>
          </div>
          <div className="relative mt-7 grid gap-0 md:grid-cols-3">
            <div
              aria-hidden="true"
              className="pointer-events-none absolute left-[16%] right-[16%] top-2 hidden h-px bg-border md:block"
            />
            {copy.flow.map((item, index) => (
              <div
                key={item.step}
                className={cn(
                  "relative pt-7",
                  index > 0 && "mt-5 border-t border-border/70 pt-6 md:mt-0 md:border-l md:border-t-0 md:pl-6 md:pt-7",
                )}
              >
                <span
                  className={cn(
                    "absolute left-0 top-0 flex h-4 w-4 items-center justify-center rounded-full border md:left-auto",
                    index === 0 ? "md:left-0" : "md:left-6",
                    index === 1 && "border-foreground bg-foreground text-background",
                    index !== 1 && "border-border bg-background",
                  )}
                  aria-hidden="true"
                >
                  <span
                    className={cn(
                      "h-1.5 w-1.5 rounded-full",
                      index === 1 ? "bg-background" : "bg-foreground/55",
                    )}
                  />
                </span>
                <div className="flex items-center justify-between gap-3">
                  <span className="font-mono text-[10px] text-muted-foreground">{item.step}</span>
                  <span className="font-mono text-[9px] uppercase tracking-[0.1em] text-muted-foreground/75">
                    {item.meta}
                  </span>
                </div>
                <h3 className="mt-2 text-lg font-semibold tracking-[-0.02em]">{item.title}</h3>
                <p className="mt-2 text-sm leading-6 text-muted-foreground">{item.description}</p>
              </div>
            ))}
          </div>
        </MediaStage>

        <div className="mt-5 grid gap-5 lg:grid-cols-[1.15fr_0.85fr]">
          <MediaStage slot="home-mcp-audit" className="min-w-0">
            <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border/70 px-4 py-4 sm:px-5">
              <div>
                <div className="mono-label text-muted-foreground">{copy.auditLabel}</div>
                <p className="mt-1 text-xs text-muted-foreground">{copy.auditNote}</p>
              </div>
              <div
                className="inline-flex rounded-full border border-border/80 bg-background/70 p-1"
                role="tablist"
                aria-label={copy.auditLabel}
              >
                {copy.auditFilters.map((item) => {
                  const selected = filter === item.id;
                  const count =
                    item.id === "all"
                      ? copy.auditEvents.length
                      : copy.auditEvents.filter((event) => event.kind === item.id).length;
                  return (
                    <button
                      key={item.id}
                      type="button"
                      role="tab"
                      aria-selected={selected}
                      onClick={() => setFilter(item.id)}
                      className={cn(
                        "h-7 rounded-full px-2.5 font-mono text-[9px] tracking-[0.08em] transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                        selected
                          ? "bg-foreground text-background"
                          : "text-muted-foreground hover:text-foreground",
                      )}
                    >
                      {item.label}
                      <span className="ml-1 opacity-60">{count}</span>
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="divide-y divide-border/60">
              {events.map((event) => (
                <div
                  key={event.id}
                  className="grid gap-1.5 px-4 py-3.5 font-mono text-[10px] leading-5 sm:grid-cols-[58px_54px_minmax(0,0.9fr)_minmax(0,1fr)_auto] sm:items-center sm:gap-3 sm:px-5"
                >
                  <span className="text-muted-foreground/70">{event.time}</span>
                  <span
                    className={cn(
                      "w-fit rounded-full px-2 py-0.5 text-[9px] uppercase tracking-[0.08em]",
                      event.kind === "allow"
                        ? "bg-[hsl(var(--positive)/0.12)] text-[hsl(var(--positive))]"
                        : "bg-[hsl(var(--destructive)/0.12)] text-[hsl(var(--destructive))]",
                    )}
                  >
                    {event.kind}
                  </span>
                  <span className="truncate text-foreground/90">{event.tool}</span>
                  <span className="truncate text-muted-foreground">{event.path}</span>
                  <span className="truncate text-[9px] text-muted-foreground/65">
                    {event.detail}
                  </span>
                </div>
              ))}
            </div>
          </MediaStage>

          <MediaStage slot="home-mcp-quickstart" className="flex min-w-0 flex-col">
            <div className="border-b border-border/70 px-4 py-4">
              <div className="mono-label text-muted-foreground">{copy.quickLabel}</div>
            </div>
            <div className="flex-1 divide-y divide-border/60">
              {copy.quickCommands.map((item) => (
                <div key={item.label} className="px-4 py-4">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-xs font-medium">{item.label}</span>
                    <CopyButton
                      text={item.command}
                      copyLabel={t.common.copy}
                      copiedLabel={t.common.copied}
                      failedLabel={t.common.copyFailed}
                      compact
                    />
                  </div>
                  <code className="mt-2 block overflow-x-auto whitespace-pre font-mono text-[10px] leading-5 text-muted-foreground no-scrollbar">
                    {item.command}
                  </code>
                </div>
              ))}
            </div>
            <div className="border-t border-border/70 p-4">
              <Link
                href={assetPath("/mcp/")}
                className="inline-flex items-center gap-1.5 text-sm font-medium underline decoration-border underline-offset-4 transition-colors hover:decoration-foreground"
              >
                {copy.cta}
                <ArrowRight className="h-3.5 w-3.5" />
              </Link>
              <p className="mt-3 text-xs leading-5 text-muted-foreground">{copy.docsNote}</p>
            </div>
          </MediaStage>
        </div>
      </SiteContainer>
    </section>
  );
}
