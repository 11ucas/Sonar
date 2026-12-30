"use client";

import { useState } from "react";
import Link from "next/link";
import { ArrowRight } from "lucide-react";
import { homeCopyByLang, type AccessTabCopy } from "@/lib/home";
import { assetPath, cn } from "@/lib/utils";
import { SectionFrame, SectionHeader } from "./architectural";
import { EngineeringFrame, FrameStatus } from "./engineering-frame";
import { useSite } from "./site-provider";

export function AccessSection() {
  const { lang } = useSite();
  const copy = homeCopyByLang[lang].access;
  const [activeId, setActiveId] = useState<AccessTabCopy["id"]>(copy.tabs[0].id);
  const [rowIndex, setRowIndex] = useState(1);

  const active = copy.tabs.find((tab) => tab.id === activeId) ?? copy.tabs[0];
  const selectedRow = active.rows[rowIndex] ?? active.rows[0];

  function selectTab(id: AccessTabCopy["id"]) {
    setActiveId(id);
    setRowIndex(id === "remote" ? 1 : 0);
  }

  return (
    <SectionFrame id="access">
      <SectionHeader
        eyebrow={copy.eyebrow}
        title={copy.title}
        description={copy.description}
        meta={
          <div
            className="inline-flex flex-wrap items-center gap-1.5 rounded-full border border-border/70 bg-card/60 p-1"
            role="tablist"
            aria-label={copy.title}
          >
            {copy.tabs.map((tab) => {
              const selected = tab.id === active.id;
              return (
                <button
                  key={tab.id}
                  type="button"
                  role="tab"
                  aria-selected={selected}
                  onClick={() => selectTab(tab.id)}
                  className={cn(
                    "rounded-full px-4 py-1.5 text-xs font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                    selected
                      ? "bg-foreground text-background"
                      : "text-muted-foreground hover:text-foreground",
                  )}
                >
                  {tab.label}
                </button>
              );
            })}
          </div>
        }
      />

      <div className="mx-auto mt-12 max-w-4xl">
        <EngineeringFrame
          slot={`access-${active.id}`}
          title={active.canvasTitle}
          meta={active.canvasMeta}
        >
          <div className="divide-y divide-white/[0.07]">
            {active.rows.map((row, index) => {
              const current = row.name === selectedRow.name;
              return (
                <button
                  key={`${active.id}-${row.name}`}
                  type="button"
                  onClick={() => setRowIndex(index)}
                  className={cn(
                    "grid w-full grid-cols-[minmax(0,1fr)_auto_auto] items-center gap-4 px-5 py-4 text-left font-mono text-xs transition-colors",
                    current
                      ? "bg-white/[0.07] text-zinc-100"
                      : "text-zinc-400 hover:bg-white/[0.03] hover:text-zinc-200",
                  )}
                >
                  <span className="flex min-w-0 items-center gap-3">
                    <span
                      className={cn(
                        "h-2 w-2 shrink-0 rounded-full",
                        current ? "bg-zinc-100" : "bg-zinc-700",
                      )}
                    />
                    <span className="truncate font-medium">{row.name}</span>
                  </span>
                  <span className="hidden text-[11px] text-zinc-500 sm:inline">{row.kind}</span>
                  <FrameStatus tone={row.readonly ? "muted" : current ? "bright" : "neutral"}>
                    {row.state}
                  </FrameStatus>
                </button>
              );
            })}
          </div>
          <div className="flex flex-wrap items-center justify-between gap-3 border-t border-white/[0.08] bg-white/[0.02] px-5 py-3 font-mono text-[11px] text-zinc-400">
            <span className="truncate">{selectedRow.detail}</span>
            <span className="shrink-0 text-[10px] text-zinc-500">{selectedRow.kind}</span>
          </div>
        </EngineeringFrame>
      </div>

      <div className="mx-auto mt-10 grid max-w-4xl gap-8 sm:grid-cols-3">
        {active.points.map((point) => (
          <div key={point.title}>
            <h3 className="text-[15px] font-semibold tracking-[-0.02em] text-foreground">
              {point.title}
            </h3>
            <p className="mt-2 text-sm leading-6 text-muted-foreground">{point.description}</p>
          </div>
        ))}
      </div>

      <div className="mt-10 text-center">
        <Link
          href={assetPath("/features/#connect")}
          className="inline-flex items-center gap-1.5 text-sm text-muted-foreground transition-colors hover:text-foreground"
        >
          <span>{copy.cta}</span>
          <ArrowRight className="h-3.5 w-3.5" />
        </Link>
      </div>
    </SectionFrame>
  );
}
