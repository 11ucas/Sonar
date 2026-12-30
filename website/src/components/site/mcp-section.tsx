"use client";

import { useState } from "react";
import Link from "next/link";
import { ArrowDown, ArrowRight } from "lucide-react";
import { Button } from "@/components/ui/button";
import { homeCopyByLang } from "@/lib/home";
import { MCP_DOCS_URL } from "@/lib/site";
import { assetPath, cn } from "@/lib/utils";
import { SectionFrame, SectionHeader } from "./architectural";
import { CommandBar } from "./copy-command";
import { EngineeringFrame, FrameStatus } from "./engineering-frame";
import { useSite } from "./site-provider";

export function McpSection() {
  const { lang, t } = useSite();
  const copy = homeCopyByLang[lang].mcp;
  const [filter, setFilter] = useState<"all" | "ALLOW" | "DENY">("all");
  const visibleEvents =
    filter === "all"
      ? copy.auditEvents
      : copy.auditEvents.filter((event) => event.result === filter);

  return (
    <SectionFrame id="mcp">
      <SectionHeader
        eyebrow={copy.eyebrow}
        title={copy.title}
        description={copy.description}
      />

      <div className="mt-12 grid items-stretch gap-3 lg:grid-cols-[minmax(0,0.85fr)_28px_minmax(0,1.15fr)_28px_minmax(0,0.9fr)]">
        <div className="rounded-xl border border-border/70 bg-card/50 p-5">
          <div className="mono-label text-muted-foreground">{copy.flow.clientsLabel}</div>
          <div className="mt-4 flex flex-wrap gap-2">
            {copy.flow.clients.map((client) => (
              <span
                key={client}
                className="rounded-lg border border-border/70 bg-background px-3 py-1.5 text-xs font-medium text-foreground"
              >
                {client}
              </span>
            ))}
          </div>
        </div>

        <div className="flex items-center justify-center text-muted-foreground/70">
          <ArrowDown className="h-4 w-4 lg:hidden" />
          <ArrowRight className="hidden h-4 w-4 lg:block" />
        </div>

        <div className="rounded-xl border border-foreground/30 bg-card p-5 shadow-sm">
          <div className="mono-label text-foreground/80">{copy.flow.guardLabel}</div>
          <h3 className="mt-2.5 text-lg font-semibold tracking-[-0.03em] text-foreground">
            {copy.flow.guardTitle}
          </h3>
          <p className="mt-2 text-xs leading-6 text-muted-foreground">{copy.flow.guardSummary}</p>
        </div>

        <div className="flex items-center justify-center text-muted-foreground/70">
          <ArrowDown className="h-4 w-4 lg:hidden" />
          <ArrowRight className="hidden h-4 w-4 lg:block" />
        </div>

        <div className="rounded-xl border border-border/70 bg-card/50 p-5">
          <div className="mono-label text-muted-foreground">{copy.flow.sourcesLabel}</div>
          <div className="mt-4 flex flex-wrap gap-1.5">
            {copy.flow.sources.map((source) => (
              <span
                key={source}
                className="rounded-full border border-border/70 bg-background px-2.5 py-1 font-mono text-[10px] text-muted-foreground"
              >
                {source}
              </span>
            ))}
          </div>
        </div>
      </div>

      <div className="mt-10 grid gap-10 lg:grid-cols-[minmax(0,0.92fr)_minmax(0,1.08fr)] lg:items-start">
        <div className="min-w-0">
          <div className="grid gap-6 sm:grid-cols-2">
            {copy.guarantees.map((item) => (
              <div key={item.title}>
                <h3 className="text-sm font-semibold text-foreground">{item.title}</h3>
                <p className="mt-1.5 text-xs leading-6 text-muted-foreground">
                  {item.description}
                </p>
              </div>
            ))}
          </div>

          <div className="mt-7">
            <CommandBar
              label={copy.commandLabel}
              command={copy.command}
              copyLabel={t.common.copy}
              copiedLabel={t.common.copied}
              failedLabel={t.common.copyFailed}
            />
          </div>

          <div className="mt-5 flex flex-wrap items-center gap-3">
            <Button asChild size="sm" className="rounded-full px-5">
              <Link href={assetPath("/mcp/")}>
                {copy.cta}
                <ArrowRight className="ml-1.5 h-3.5 w-3.5" />
              </Link>
            </Button>
            <a
              href={MCP_DOCS_URL}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-1.5 px-2 text-xs text-muted-foreground transition-colors hover:text-foreground"
            >
              <span>{copy.docsCta}</span>
              <ArrowRight className="h-3.5 w-3.5" />
            </a>
          </div>
        </div>

        <div className="min-w-0">
          <EngineeringFrame
            slot="mcp-audit"
            title={copy.auditTitle}
            headerRight={
              <div className="flex items-center gap-1" role="tablist" aria-label="Audit filter">
                {copy.auditFilters.map((item) => {
                  const selected = filter === item.id;
                  return (
                    <button
                      key={item.id}
                      type="button"
                      role="tab"
                      aria-selected={selected}
                      onClick={() => setFilter(item.id)}
                      className={cn(
                        "rounded-full px-2.5 py-0.5 font-mono text-[10px] transition-colors",
                        selected
                          ? "bg-white text-black"
                          : "text-zinc-400 hover:bg-white/10 hover:text-zinc-100",
                      )}
                    >
                      {item.label}
                    </button>
                  );
                })}
              </div>
            }
          >
            <div className="divide-y divide-white/[0.07]">
              {visibleEvents.map((event) => (
                <div
                  key={`${event.result}-${event.tool}-${event.target}`}
                  className="grid grid-cols-[62px_minmax(0,1fr)] items-start gap-3 px-4 py-3.5 font-mono text-[11px] sm:grid-cols-[62px_minmax(0,1.25fr)_minmax(0,0.85fr)]"
                >
                  <FrameStatus
                    tone={event.result === "DENY" ? "deny" : "muted"}
                    className="justify-center"
                  >
                    {event.result}
                  </FrameStatus>
                  <div className="min-w-0">
                    <div className="truncate text-zinc-200">{event.tool}</div>
                    <div className="mt-0.5 truncate text-[10px] text-zinc-500">{event.target}</div>
                  </div>
                  <div className="col-start-2 truncate text-[10px] text-zinc-500 sm:col-start-auto sm:text-right">
                    {event.detail}
                  </div>
                </div>
              ))}
            </div>
          </EngineeringFrame>
        </div>
      </div>
    </SectionFrame>
  );
}
