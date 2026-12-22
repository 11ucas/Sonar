"use client";

import { useState } from "react";
import { Check, Cpu, Maximize2, ShieldCheck, Zap } from "lucide-react";
import { showcaseByLang } from "@/lib/showcase";
import { cn } from "@/lib/utils";
import { AutoMedia } from "../media";
import { PlatformIcon } from "../platform-icon";
import { useSite } from "../site-provider";
import { SectionFrame } from "./section-frame";

export function PerformanceSection() {
  const { lang, assets, openLightbox } = useSite();
  const data = showcaseByLang[lang].performance;
  const [activeOs, setActiveOs] = useState<"macos" | "windows" | "linux">("macos");
  const activePlatform =
    data.platformsCard.tabs.find((tab) => tab.id === activeOs) ?? data.platformsCard.tabs[0];

  return (
    <SectionFrame
      id="performance"
      eyebrow={data.eyebrow}
      title={data.title}
      subtitle={data.subtitle}
    >
      {/* 4 High-Contrast Benchmark Cards (Vite+-inspired hairline grid) */}
      <div className="grid grid-cols-1 overflow-hidden rounded-2xl border border-border/80 bg-border/60 sm:grid-cols-2 lg:grid-cols-4 lg:gap-px sm:gap-px">
        {data.metrics.map((metric, idx) => (
          <div
            key={metric.label}
            className="relative flex flex-col justify-between bg-card p-6 transition-colors hover:bg-muted/30"
          >
            <div className="flex items-center justify-between">
              <span className="font-mono text-[11px] uppercase tracking-[0.14em] text-muted-foreground">
                0{idx + 1}
              </span>
              {idx === 0 ? (
                <Zap className="h-4 w-4 text-violet-500 dark:text-violet-400" />
              ) : idx === 1 ? (
                <Cpu className="h-4 w-4 text-emerald-500 dark:text-emerald-400" />
              ) : null}
            </div>
            <div className="mt-5 font-mono text-3xl font-semibold tracking-tight text-foreground xl:text-4xl">
              {metric.value}
            </div>
            <div className="mt-2 text-sm font-medium text-foreground">{metric.label}</div>
            <div className="mt-1 text-xs leading-relaxed text-muted-foreground">
              {metric.detail}
            </div>
          </div>
        ))}
      </div>

      {/* Bottom 2-Column Visual Stage: Architecture Comparison + 3-Platform Native Showcase */}
      <div className="mt-6 grid grid-cols-1 gap-6 lg:grid-cols-12">
        {/* Left: Lean GPU vs Electron Comparison */}
        <div className="flex flex-col justify-between rounded-2xl border border-border/80 bg-card p-6 lg:col-span-5">
          <div>
            <h3 className="font-heading text-lg font-semibold text-foreground">
              {data.comparison.title}
            </h3>
            <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
              {data.comparison.subtitle}
            </p>

            {/* Memory visual bar */}
            <div className="mt-6 space-y-5">
              <div>
                <div className="mb-2 text-xs font-medium text-muted-foreground">
                  {data.comparison.memoryCaption}
                </div>
                <div className="space-y-3">
                  <div className="rounded-xl border border-violet-500/30 bg-violet-500/[0.06] p-3">
                    <div className="flex items-center justify-between gap-2 text-xs">
                      <span className="font-medium text-foreground">
                        {data.comparison.sonarLabel}
                      </span>
                      <span className="shrink-0 font-mono font-semibold text-violet-600 dark:text-violet-300">
                        {data.comparison.sonarMemory}
                      </span>
                    </div>
                    <div className="mt-2 h-2 w-full overflow-hidden rounded-full bg-muted">
                      <div className="h-full w-[22%] rounded-full bg-gradient-to-r from-violet-500 to-blue-500" />
                    </div>
                  </div>

                  <div className="rounded-xl border border-border/70 bg-muted/20 p-3">
                    <div className="flex items-center justify-between gap-2 text-xs">
                      <span className="text-muted-foreground">
                        {data.comparison.electronLabel}
                      </span>
                      <span className="shrink-0 font-mono text-muted-foreground">
                        {data.comparison.electronMemory}
                      </span>
                    </div>
                    <div className="mt-2 h-2 w-full overflow-hidden rounded-full bg-muted">
                      <div className="h-full w-[88%] rounded-full bg-muted-foreground/35" />
                    </div>
                  </div>
                </div>
              </div>

              {/* Binary Size visual bar */}
              <div>
                <div className="mb-2 text-xs font-medium text-muted-foreground">
                  {data.comparison.sizeCaption}
                </div>
                <div className="grid grid-cols-2 gap-3">
                  <div className="rounded-xl border border-emerald-500/30 bg-emerald-500/[0.06] p-3">
                    <div className="font-mono text-lg font-semibold text-emerald-600 dark:text-emerald-400">
                      {data.comparison.sonarSize}
                    </div>
                    <div className="mt-0.5 text-[11px] text-muted-foreground">
                      {data.comparison.sonarSub}
                    </div>
                  </div>
                  <div className="rounded-xl border border-border/70 bg-muted/20 p-3">
                    <div className="font-mono text-lg font-semibold text-muted-foreground">
                      {data.comparison.electronSize}
                    </div>
                    <div className="mt-0.5 text-[11px] text-muted-foreground">
                      {data.comparison.electronSub}
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>

          <p className="mt-6 border-t border-border/60 pt-4 text-[11px] leading-relaxed text-muted-foreground">
            {data.comparison.note}
          </p>
        </div>

        {/* Right: Multi-Platform Native Card + Real Multi-Platform Capture */}
        <div className="flex flex-col justify-between rounded-2xl border border-border/80 bg-card p-6 lg:col-span-7">
          <div>
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div>
                <h3 className="font-heading text-lg font-semibold text-foreground">
                  {data.platformsCard.title}
                </h3>
                <p className="mt-1 text-sm text-muted-foreground">
                  {data.platformsCard.subtitle}
                </p>
              </div>
              <div
                className="inline-flex rounded-lg border border-border/80 bg-muted/40 p-1"
                role="tablist"
                aria-label={data.platformsCard.title}
              >
                {data.platformsCard.tabs.map((tab) => {
                  const active = tab.id === activePlatform.id;
                  return (
                    <button
                      key={tab.id}
                      type="button"
                      role="tab"
                      aria-selected={active}
                      onClick={() => setActiveOs(tab.id)}
                      className={cn(
                        "inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-medium transition-colors",
                        active
                          ? "bg-background text-foreground shadow-sm"
                          : "text-muted-foreground hover:text-foreground",
                      )}
                    >
                      <PlatformIcon os={tab.id} className="h-3.5 w-3.5" />
                      <span>{tab.name}</span>
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="mt-4 inline-flex items-center gap-1.5 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-3 py-1 text-xs font-medium text-emerald-700 dark:text-emerald-300">
              <ShieldCheck className="h-3.5 w-3.5" />
              <span>{activePlatform.badge}</span>
            </div>

            <ul className="mt-4 grid grid-cols-1 gap-2 sm:grid-cols-1">
              {activePlatform.highlights.map((line) => (
                <li
                  key={line}
                  className="flex items-start gap-2.5 text-sm leading-relaxed text-muted-foreground"
                >
                  <Check className="mt-0.5 h-4 w-4 shrink-0 text-violet-500 dark:text-violet-400" />
                  <span>{line}</span>
                </li>
              ))}
            </ul>
          </div>

          <button
            type="button"
            onClick={() => openLightbox(assets.platforms, data.platformsCard.title)}
            className="group relative mt-6 overflow-hidden rounded-xl border border-border/80 bg-muted/30 text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-violet-500"
          >
            <AutoMedia
              media={assets.platforms}
              alt={data.platformsCard.title}
              lazy
              className="aspect-[16/8.6] w-full object-cover object-top transition-transform duration-500 group-hover:scale-[1.015]"
            />
            <span className="pointer-events-none absolute inset-x-0 bottom-0 flex items-center justify-between bg-gradient-to-t from-black/75 via-black/35 to-transparent px-4 pb-3 pt-8 text-xs font-medium text-white">
              <span>macOS · Windows · Linux</span>
              <span className="inline-flex items-center gap-1 rounded-full bg-white/15 px-2.5 py-1 backdrop-blur-sm">
                <Maximize2 className="h-3 w-3" />
                <span>{data.platformsCard.viewShot}</span>
              </span>
            </span>
          </button>
        </div>
      </div>

      <p className="mt-5 text-xs leading-relaxed text-muted-foreground">{data.footnote}</p>
    </SectionFrame>
  );
}
