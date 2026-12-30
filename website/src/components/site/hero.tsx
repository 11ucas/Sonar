"use client";

import { useState } from "react";
import Link from "next/link";
import { ArrowRight, Download, Github } from "lucide-react";
import { Button } from "@/components/ui/button";
import { homeCopyByLang } from "@/lib/home";
import { getDownloadUrl } from "@/lib/releases";
import { GITHUB_URL } from "@/lib/site";
import { assetPath, cn } from "@/lib/utils";
import { CrossTick, SiteContainer } from "./architectural";
import { CopyButton } from "./copy-command";
import { HeroStage } from "./hero-stage";
import { useSite } from "./site-provider";

export function Hero() {
  const { t, lang, platform, release } = useSite();
  const copy = homeCopyByLang[lang].hero;
  const home = assetPath("/");
  const [installPlatform, setInstallPlatform] = useState(copy.installTabs[0].id);
  const activeInstall =
    copy.installTabs.find((item) => item.id === installPlatform) ?? copy.installTabs[0];
  const detectedAsset = getDownloadUrl(release, platform.os, platform.arch);
  const downloadHref =
    platform.os === "unknown" ? `${home}#install` : detectedAsset ?? release.htmlUrl;
  const downloadExternal = platform.os !== "unknown" && !detectedAsset;

  return (
    <section className="relative isolate overflow-hidden border-b border-border/70">
      <div
        aria-hidden="true"
        className="blueprint-grid pointer-events-none absolute inset-0 -z-10 opacity-30"
      />
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-y-0 left-1/2 hidden w-full max-w-[1240px] -translate-x-1/2 border-x border-border/40 xl:block"
      >
        <CrossTick className="absolute -left-[6px] -top-[6px]" />
        <CrossTick className="absolute -right-[6px] -top-[6px]" />
      </div>
      <SiteContainer className="pt-10 sm:pt-14 lg:pt-16">
        <div className="grid gap-10 xl:grid-cols-[minmax(0,0.88fr)_minmax(0,1.12fr)] xl:items-center xl:gap-12">
          <div className="min-w-0">
            <div className="flex items-center gap-3">
              <CrossTick />
              <span className="mono-label text-muted-foreground">{copy.eyebrow}</span>
            </div>
            <h1 className="mt-5 text-balance text-[2.65rem] font-semibold leading-[0.98] tracking-[-0.055em] text-foreground sm:text-5xl xl:text-[3.65rem]">
              <span className="block">{copy.titleLead}</span>
              <span className="mt-1 block text-muted-foreground">{copy.titleAccent}</span>
            </h1>
            <p className="mt-5 max-w-xl text-balance text-[15px] leading-7 text-muted-foreground sm:text-base">
              {copy.subtitle}
            </p>

            <div className="mt-7 flex flex-col gap-2.5 sm:flex-row sm:items-center">
              <Button asChild size="lg" className="w-full sm:w-auto">
                <a
                  href={downloadHref}
                  target={downloadExternal ? "_blank" : undefined}
                  rel={downloadExternal ? "noopener noreferrer" : undefined}
                >
                  <Download className="mr-2 h-4 w-4" />
                  {copy.downloadCta}
                </a>
              </Button>
              <Button asChild variant="secondary" size="lg" className="w-full sm:w-auto">
                <Link href={`${home}#access`}>
                  {copy.featuresCta}
                  <ArrowRight className="ml-2 h-4 w-4" />
                </Link>
              </Button>
            </div>

            <div className="mt-4 flex flex-wrap items-center gap-x-4 gap-y-2 font-mono text-[10px] text-muted-foreground">
              <span>{copy.meta}</span>
              <a
                href={`${GITHUB_URL}/blob/main/${lang === "zh" ? "README.zh-CN.md" : "README.md"}`}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-1 text-foreground/80 underline decoration-border underline-offset-4 hover:text-foreground"
              >
                <Github className="h-3 w-3" />
                {copy.docsCta}
              </a>
            </div>

            <div className="mt-7 overflow-hidden rounded-sm border border-border bg-card">
              <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-3 py-2">
                <span className="mono-label text-muted-foreground">{copy.installLabel}</span>
                <div className="flex items-center gap-1" role="tablist" aria-label={copy.installLabel}>
                  {copy.installTabs.map((item) => {
                    const selected = item.id === activeInstall.id;
                    return (
                      <button
                        key={item.id}
                        type="button"
                        role="tab"
                        aria-selected={selected}
                        onClick={() => setInstallPlatform(item.id)}
                        className={cn(
                          "rounded-[3px] px-2 py-1 font-mono text-[10px] uppercase tracking-[0.08em] transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                          selected
                            ? "bg-foreground text-background"
                            : "text-muted-foreground hover:bg-muted hover:text-foreground",
                        )}
                      >
                        {item.label}
                      </button>
                    );
                  })}
                </div>
              </div>
              <div className="flex items-start gap-3 px-3 py-3">
                <span className="select-none font-mono text-sm text-muted-foreground/50">$</span>
                <code className="min-w-0 flex-1 overflow-x-auto whitespace-pre font-mono text-[11px] leading-5 text-foreground sm:text-[12px]">
                  {activeInstall.command}
                </code>
                <CopyButton
                  text={activeInstall.command}
                  label={t.common.copy}
                  copiedLabel={t.common.copied}
                  failedLabel={t.common.copyFailed}
                  compact
                />
              </div>
              <p className="border-t border-border px-3 py-2 font-mono text-[10px] leading-4 text-muted-foreground">
                {activeInstall.note}
              </p>
            </div>
          </div>

          <div className="min-w-0">
            <HeroStage />
          </div>
        </div>

        <div className="mt-12 border-t border-border/70">
          <div className="flex flex-wrap items-center justify-between gap-2 py-3">
            <span className="mono-label text-foreground/80">{copy.telemetryLabel}</span>
            <span className="font-mono text-[10px] text-muted-foreground">{copy.telemetryContext}</span>
          </div>
          <div className="grid grid-cols-2 border-t border-border/70 lg:grid-cols-4">
            {copy.telemetry.map((item, index) => (
              <div
                key={item.label}
                className={cn(
                  "p-4 sm:p-5",
                  index % 2 === 1 && "border-l border-border/70",
                  index >= 2 && "border-t border-border/70 lg:border-t-0",
                  index === 2 && "lg:border-l lg:border-border/70",
                )}
              >
                <div className="font-mono text-2xl tracking-[-0.05em] text-foreground sm:text-[1.7rem]">
                  {item.value}
                </div>
                <div className="mt-1 text-xs text-muted-foreground">{item.label}</div>
              </div>
            ))}
          </div>
        </div>
      </SiteContainer>
      <div aria-hidden="true" className="h-10 sm:h-14" />
    </section>
  );
}
