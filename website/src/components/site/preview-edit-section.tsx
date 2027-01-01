"use client";

import { useState } from "react";
import { Archive, CheckCircle2, Code2, Eye, Image as ImageIcon, PenLine } from "lucide-react";
import { homeCopyByLang, type PreviewTabCopy } from "@/lib/home";
import { cn } from "@/lib/utils";
import { useSite } from "./site-provider";
import { RealShot, SectionGrid, SectionHeading } from "./ui-mock";

const TAB_ICONS = {
  markdown: PenLine,
  code: Code2,
  archive: Archive,
  image: ImageIcon,
} as const;

const SHOT_BY_TAB: Record<PreviewTabCopy["id"], string> = {
  markdown: "preview-markdown",
  code: "preview-code",
  archive: "preview-archive",
  image: "preview-image",
};

export function PreviewEditSection() {
  const { lang } = useSite();
  const zh = lang === "zh";
  const copy = homeCopyByLang[lang].preview;
  const [activeId, setActiveId] = useState<PreviewTabCopy["id"]>("markdown");
  const [markdownSource, setMarkdownSource] = useState(false);
  const active = copy.tabs.find((tab) => tab.id === activeId) ?? copy.tabs[0];

  const shotName =
    active.id === "markdown" && markdownSource ? "preview-source" : SHOT_BY_TAB[active.id];

  return (
    <section className="relative isolate scroll-mt-16 overflow-hidden border-t border-border/60 py-16 md:py-24">
      <SectionGrid />
      <div className="mx-auto max-w-7xl px-4 sm:px-6">
        <SectionHeading title={copy.title} subtitle={copy.subtitle} />

        <div className="mt-10 overflow-hidden rounded-3xl border border-border bg-card shadow-[0_30px_80px_-48px_rgba(15,23,42,0.35)] dark:shadow-black/60">
          <div className="grid border-b border-border sm:grid-cols-2 lg:grid-cols-4" role="tablist">
            {copy.tabs.map((tab) => {
              const Icon = TAB_ICONS[tab.id];
              const isActive = tab.id === active.id;
              return (
                <button
                  key={tab.id}
                  type="button"
                  role="tab"
                  aria-selected={isActive}
                  onClick={() => setActiveId(tab.id)}
                  className={cn(
                    "relative border-b border-border px-4 py-4 text-left transition-colors sm:border-r sm:last:border-r-0 lg:border-b-0",
                    isActive ? "bg-background" : "bg-muted/25 hover:bg-muted/50",
                  )}
                >
                  <div className="flex items-center gap-2 text-sm font-semibold text-heading">
                    <Icon className={cn("h-4 w-4", isActive ? "text-primary" : "text-muted-foreground")} />
                    {tab.label}
                  </div>
                  <div className="mt-1 text-xs text-muted-foreground">{tab.short}</div>
                  <span
                    className={cn(
                      "absolute inset-x-0 bottom-0 h-0.5 bg-primary transition-opacity",
                      isActive ? "opacity-100" : "opacity-0",
                    )}
                  />
                </button>
              );
            })}
          </div>

          <div className="grid gap-8 p-5 sm:p-8 lg:grid-cols-[0.8fr_1.2fr] lg:items-center lg:gap-10">
            <div>
              <h3 className="text-balance text-2xl font-bold tracking-tight text-heading md:text-[1.75rem]">
                {active.heading}
              </h3>
              <p className="mt-3 text-base leading-relaxed text-muted-foreground">{active.description}</p>
              <ul className="mt-5 space-y-2.5">
                {active.bullets.map((bullet) => (
                  <li key={bullet} className="flex items-start gap-2.5 text-sm text-foreground/90 md:text-[15px]">
                    <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0 text-primary" />
                    <span>{bullet}</span>
                  </li>
                ))}
              </ul>
              <div className="mt-6 inline-flex items-center gap-2 rounded-full border border-emerald-500/25 bg-emerald-500/10 px-3 py-1.5 text-xs font-medium text-emerald-700 dark:text-emerald-400">
                <CheckCircle2 className="h-3.5 w-3.5" />
                {active.status}
              </div>
            </div>
            <div className="flex min-w-0 flex-col items-center">
              <RealShot
                lang={lang}
                name={shotName}
                alt={zh ? `Sonar 真实界面：${active.label}` : `Sonar real UI: ${active.label}`}
                className={cn(
                  "mx-auto",
                  active.id === "archive" ? "max-w-[760px]" : active.id === "image" ? "max-w-[680px]" : "max-w-[520px]",
                )}
              />
              {active.id === "markdown" && (
                <div className="mt-3 flex items-center gap-2 rounded-full border border-border bg-background p-1 text-xs shadow-sm">
                  <button
                    type="button"
                    onClick={() => setMarkdownSource(false)}
                    className={cn(
                      "rounded-full px-3 py-1.5 font-medium transition-colors",
                      !markdownSource ? "bg-foreground text-background" : "text-muted-foreground hover:text-foreground",
                    )}
                  >
                    {zh ? "所见即所得" : "WYSIWYG"}
                  </button>
                  <button
                    type="button"
                    onClick={() => setMarkdownSource(true)}
                    className={cn(
                      "rounded-full px-3 py-1.5 font-medium transition-colors",
                      markdownSource ? "bg-foreground text-background" : "text-muted-foreground hover:text-foreground",
                    )}
                  >
                    {zh ? "源码模式" : "Source mode"}
                  </button>
                </div>
              )}
            </div>
          </div>
        </div>

        <div className="mt-6 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
          <span className="mr-1">{copy.formatsLabel}</span>
          {copy.formats.map((format) => (
            <span
              key={format}
              className="inline-flex items-center gap-1 rounded-full border border-border bg-card px-2.5 py-1 font-medium text-foreground"
            >
              <Eye className="h-3 w-3 text-primary" />
              {format}
            </span>
          ))}
        </div>
      </div>
    </section>
  );
}
