"use client";

import { useState } from "react";
import { Columns2, Grid2X2, Rows2, SquareSplitHorizontal } from "lucide-react";
import { homeCopyByLang, type SplitTabCopy } from "@/lib/home";
import { cn } from "@/lib/utils";
import { useSite } from "./site-provider";
import { RealShot, SectionGrid, SectionHeading } from "./ui-mock";

const TAB_ICONS = {
  vertical: Columns2,
  horizontal: Rows2,
  quad: Grid2X2,
  preview: SquareSplitHorizontal,
} as const;

const SHOT_BY_LAYOUT: Record<SplitTabCopy["id"], string> = {
  vertical: "split-vertical",
  horizontal: "split-horizontal",
  quad: "split-quad",
  preview: "split-preview",
};

export function SplitSection() {
  const { lang } = useSite();
  const zh = lang === "zh";
  const copy = homeCopyByLang[lang].split;
  const [layout, setLayout] = useState<SplitTabCopy["id"]>("vertical");
  const active = copy.tabs.find((tab) => tab.id === layout) ?? copy.tabs[0];

  return (
    <section className="relative isolate scroll-mt-16 overflow-hidden border-t border-border/60 py-16 md:py-24">
      <SectionGrid />
      <div className="mx-auto max-w-7xl px-4 sm:px-6">
        <SectionHeading title={copy.title} subtitle={copy.subtitle} />

        <div className="mt-8 flex flex-wrap items-center gap-2">
          {copy.tabs.map((tab) => {
            const Icon = TAB_ICONS[tab.id];
            const isActive = tab.id === layout;
            return (
              <button
                key={tab.id}
                type="button"
                onClick={() => setLayout(tab.id)}
                className={cn(
                  "inline-flex items-center gap-2 rounded-full border px-3.5 py-2 text-sm font-medium transition-colors",
                  isActive
                    ? "border-foreground bg-foreground text-background"
                    : "border-border bg-card text-muted-foreground hover:text-foreground",
                )}
              >
                <Icon className="h-4 w-4" />
                {tab.label}
              </button>
            );
          })}
          <span className="ml-auto hidden text-xs text-muted-foreground lg:inline">{copy.hint}</span>
        </div>

        <div className="mt-5">
          <RealShot
            key={layout}
            lang={lang}
            name={SHOT_BY_LAYOUT[layout]}
            alt={zh ? `Sonar 真实界面：${active.label} — ${active.description}` : `Sonar real UI: ${active.label} — ${active.description}`}
            className="w-full"
          />
        </div>
      </div>
    </section>
  );
}
