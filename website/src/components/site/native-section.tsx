"use client";

import { ArrowRight } from "lucide-react";
import { homeCopyByLang } from "@/lib/home";
import { PERF_DOCS_URL } from "@/lib/site";
import { CrossTick, SectionFrame, SectionHeader } from "./architectural";
import { useSite } from "./site-provider";

export function NativeSection() {
  const { lang } = useSite();
  const copy = homeCopyByLang[lang].native;

  return (
    <SectionFrame id="native">
      <SectionHeader
        eyebrow={copy.eyebrow}
        title={copy.title}
        description={copy.description}
      />

      <div className="pt-8">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="mono-label text-muted-foreground">{copy.baselineLabel}</span>
          <span className="font-mono text-[10px] text-muted-foreground/70">v1.0 · 2026-12-26</span>
        </div>
        <div className="mt-3 grid border-l border-t border-border/70 sm:grid-cols-3">
          {copy.baseline.map((item, index) => (
            <div
              key={item.label}
              className="border-b border-r border-border/70 bg-card/30 p-5"
            >
              <div className="flex items-center justify-between">
                <span className="font-mono text-2xl tracking-[-0.05em] text-foreground sm:text-[1.8rem]">
                  {item.value}
                </span>
                <span className="font-mono text-[10px] text-muted-foreground/50">
                  0{index + 1}
                </span>
              </div>
              <div className="mt-1 text-xs text-muted-foreground">{item.label}</div>
            </div>
          ))}
        </div>

        <div className="flex flex-wrap items-center gap-x-3 gap-y-2 border-x border-b border-border/70 px-4 py-3 font-mono text-[9px] uppercase tracking-[0.14em] text-muted-foreground">
          {copy.pipeline.map((step, index) => (
            <span key={step} className="flex items-center gap-3">
              {index > 0 ? <span className="text-muted-foreground/40">/</span> : null}
              <span className={index === copy.pipeline.length - 1 ? "text-foreground" : ""}>
                {step}
              </span>
            </span>
          ))}
        </div>

        <div className="mt-8 overflow-hidden border border-border/70">
          <div className="flex flex-col gap-2 border-b border-border/70 bg-card/40 px-4 py-3 sm:flex-row sm:items-center sm:justify-between">
            <span className="mono-label text-foreground/90">{copy.tableLabel}</span>
            <span className="text-[11px] leading-5 text-muted-foreground sm:max-w-xl sm:text-right">
              {copy.tableNote}
            </span>
          </div>
          <div className="overflow-x-auto">
            <table className="w-full min-w-[680px] border-collapse text-left">
              <thead>
                <tr className="border-b border-border/70 bg-muted/20">
                  <th scope="col" className="px-4 py-3 font-mono text-[9px] font-normal uppercase tracking-[0.14em] text-muted-foreground">
                    METRIC
                  </th>
                  {copy.columns.map((column) => (
                    <th
                      key={column}
                      scope="col"
                      className="border-l border-border/70 px-4 py-3 text-right font-mono text-[9px] font-normal uppercase tracking-[0.12em] text-muted-foreground"
                    >
                      {column}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {copy.rows.map((row) => (
                  <tr key={row.metric} className="border-b border-border/70 last:border-b-0">
                    <th
                      scope="row"
                      className="px-4 py-3 text-left text-xs font-normal text-foreground"
                    >
                      {row.metric}
                    </th>
                    <td className="border-l border-border/70 px-4 py-3 text-right font-mono text-[11px] text-foreground/90">
                      {row.macos}
                    </td>
                    <td className="border-l border-border/70 px-4 py-3 text-right font-mono text-[11px] text-foreground/90">
                      {row.linux}
                    </td>
                    <td className="border-l border-border/70 px-4 py-3 text-right font-mono text-[11px] text-foreground/90">
                      {row.windows}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="border-t border-border/70 bg-muted/15 px-4 py-2.5 font-mono text-[9px] leading-4 text-muted-foreground">
            {copy.environment}
          </div>
        </div>

        <div className="mt-6 grid gap-6 border-t border-border/70 pt-5 md:grid-cols-3">
          <div>
            <div className="flex items-center gap-2">
              <CrossTick />
              <span className="mono-label text-muted-foreground">MEASURED GATE</span>
            </div>
            <p className="mt-3 text-xs leading-6 text-muted-foreground">{copy.gateNote}</p>
          </div>
          <div>
            <div className="flex items-center gap-2">
              <CrossTick />
              <span className="mono-label text-muted-foreground">WEBVIEW BOUNDARY</span>
            </div>
            <p className="mt-3 text-xs leading-6 text-muted-foreground">{copy.webviewNote}</p>
          </div>
          <div className="md:pl-2">
            <div className="flex items-center gap-2">
              <CrossTick />
              <span className="mono-label text-muted-foreground">PERF-GATE CI</span>
            </div>
            <a
              href={PERF_DOCS_URL}
              target="_blank"
              rel="noopener noreferrer"
              className="mt-3 inline-flex items-center gap-1.5 text-xs font-medium text-foreground underline decoration-border underline-offset-4 hover:decoration-foreground"
            >
              {copy.cta}
              <ArrowRight className="h-3.5 w-3.5" />
            </a>
          </div>
        </div>
      </div>
    </SectionFrame>
  );
}
