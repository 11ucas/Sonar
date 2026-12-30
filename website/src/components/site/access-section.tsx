"use client";

import { useState } from "react";
import Link from "next/link";
import { ArrowRight } from "lucide-react";
import { homeCopyByLang, type AccessTabCopy } from "@/lib/home";
import { assetPath, cn } from "@/lib/utils";
import { CrossTick, MonoTag, SectionFrame, SectionHeader } from "./architectural";
import {
  EngineeringFrame,
  FrameStatus,
  FrameWindowBar,
} from "./engineering-frame";
import { useSite } from "./site-provider";

export function AccessSection() {
  const { lang } = useSite();
  const copy = homeCopyByLang[lang].access;
  const [activeId, setActiveId] = useState<AccessTabCopy["id"]>(copy.tabs[0].id);
  const active = copy.tabs.find((tab) => tab.id === activeId) ?? copy.tabs[0];

  return (
    <SectionFrame id="access">
      <SectionHeader
        eyebrow={copy.eyebrow}
        title={copy.title}
        description={copy.description}
      />

      <div className="pt-8">
        <div
          className="grid border border-border/70 bg-card sm:grid-cols-3"
          role="tablist"
          aria-label={copy.title}
        >
          {copy.tabs.map((tab, index) => {
            const selected = tab.id === active.id;
            return (
              <button
                key={tab.id}
                type="button"
                role="tab"
                aria-selected={selected}
                onClick={() => setActiveId(tab.id)}
                className={cn(
                  "relative flex flex-col gap-2 border-b border-border/70 px-4 py-4 text-left transition-colors last:border-b-0 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring sm:border-b-0 sm:border-r sm:last:border-r-0",
                  selected
                    ? "bg-foreground text-background"
                    : "bg-card text-muted-foreground hover:bg-muted hover:text-foreground",
                )}
              >
                <span className="flex items-center justify-between gap-2 font-mono text-[9px] uppercase tracking-[0.16em] opacity-70">
                  <span>0{index + 1}</span>
                  <span className="truncate">{tab.protocol}</span>
                </span>
                <span className="text-sm font-medium">{tab.label}</span>
              </button>
            );
          })}
        </div>

        <div className="grid border-x border-b border-border/70 lg:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
          <div className="min-w-0 p-5 sm:p-8">
            <div className="mono-label text-muted-foreground">{active.protocol}</div>
            <h3 className="mt-4 max-w-lg text-balance text-2xl font-semibold leading-[1.15] tracking-[-0.035em] text-foreground sm:text-[1.85rem]">
              {active.title}
            </h3>
            <p className="mt-4 max-w-xl text-[15px] leading-7 text-muted-foreground">
              {active.description}
            </p>

            <ul className="mt-6 space-y-3">
              {active.bullets.map((bullet) => (
                <li key={bullet} className="flex items-start gap-3 text-sm leading-6 text-foreground/90">
                  <CrossTick className="mt-[5px] shrink-0 text-foreground/70" />
                  <span>{bullet}</span>
                </li>
              ))}
            </ul>

            <dl className="mt-7 grid border-t border-border/70 sm:grid-cols-3">
              {active.specs.map((spec, index) => (
                <div
                  key={spec.label}
                  className={cn(
                    "pt-3",
                    index > 0 && "border-t border-border/70 sm:border-l sm:border-t-0 sm:pl-4",
                  )}
                >
                  <dt className="font-mono text-[9px] uppercase tracking-[0.16em] text-muted-foreground">
                    {spec.label}
                  </dt>
                  <dd className="mt-1.5 font-mono text-[11px] leading-5 text-foreground">{spec.value}</dd>
                </div>
              ))}
            </dl>
          </div>

          <div className="min-w-0 border-t border-border/70 p-5 sm:p-8 lg:border-l lg:border-t-0">
            <EngineeringFrame
              slot={`ACCESS / ${active.id.toUpperCase()}`}
              title={active.visual.title}
              mediaNote="SCHEMATIC / REPLACEABLE"
            >
              <FrameWindowBar title={active.visual.title} meta={active.protocol.split(" · ")[0]} />
              <div className="divide-y divide-white/[0.07]">
                {active.visual.rows.map((row) => (
                  <div
                    key={`${active.id}-${row.name}`}
                    className="grid grid-cols-[minmax(0,1fr)_96px_82px] items-center gap-2 px-3 py-3 font-mono text-[10px]"
                  >
                    <span className="flex min-w-0 items-center gap-2 text-zinc-200">
                      <span className="h-2 w-2 shrink-0 border border-zinc-500" />
                      <span className="truncate">{row.name}</span>
                    </span>
                    <span className="truncate text-zinc-500">{row.kind}</span>
                    <FrameStatus
                      tone={row.state === "READ ONLY" ? "muted" : "neutral"}
                      className="justify-self-end"
                    >
                      {row.state}
                    </FrameStatus>
                  </div>
                ))}
              </div>
              <div className="flex flex-wrap items-center justify-between gap-2 border-t border-white/10 px-3 py-2.5 font-mono text-[9px] uppercase tracking-[0.1em] text-zinc-500">
                <span>{active.visual.footer}</span>
                <span className="text-zinc-600">SONAR 1.0</span>
              </div>
            </EngineeringFrame>
          </div>
        </div>

        <div className="mt-6 flex flex-col gap-3 border-t border-border/70 pt-5 md:flex-row md:items-start md:justify-between">
          <p className="max-w-3xl text-xs leading-6 text-muted-foreground">{copy.note}</p>
          <Link
            href={assetPath("/features/#connect")}
            className="inline-flex shrink-0 items-center gap-1.5 text-xs font-medium text-foreground underline decoration-border underline-offset-4 hover:decoration-foreground"
          >
            {copy.cta}
            <ArrowRight className="h-3.5 w-3.5" />
          </Link>
        </div>
      </div>
    </SectionFrame>
  );
}
