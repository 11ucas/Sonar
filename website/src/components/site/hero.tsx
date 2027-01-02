"use client";

import { useState } from "react";
import Link from "next/link";
import { ArrowRight, Download } from "lucide-react";
import { Button } from "@/components/ui/button";
import { homeCopyByLang } from "@/lib/home";
import type { InstallTab } from "@/lib/i18n";
import { getDownloadUrl } from "@/lib/releases";
import { assetPath, cn } from "@/lib/utils";
import { CopyButton } from "./copy-command";
import { HeroStage } from "./hero-stage";
import { useSite } from "./site-provider";

export function Hero() {
  const { t, lang, platform, release } = useSite();
  const copy = homeCopyByLang[lang].hero;
  const home = assetPath("/");
  const [installPlatform, setInstallPlatform] = useState<InstallTab["id"] | null>(null);
  const detectedInstallPlatform: InstallTab["id"] =
    platform.os === "windows" || platform.os === "linux" ? platform.os : "macos";
  const activeInstallId = installPlatform ?? detectedInstallPlatform;
  const activeInstall =
    t.hero.installTabs.find((item) => item.id === activeInstallId) ?? t.hero.installTabs[0];

  const detectedAsset = getDownloadUrl(release, platform.os, platform.arch);
  const downloadHref =
    platform.os === "unknown" ? `${home}#install` : detectedAsset ?? release.htmlUrl;
  const downloadExternal = platform.os !== "unknown" && !detectedAsset;

  return (
    <section className="relative isolate overflow-hidden pb-16 pt-14 sm:pt-20 lg:pb-24 lg:pt-28">
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-x-0 top-0 -z-10 h-[720px] bg-[radial-gradient(58%_46%_at_50%_0%,hsl(var(--foreground)/0.085),transparent_74%)]"
      />
      <div className="site-container">
        <div className="mx-auto max-w-5xl text-center">
          <div className="mono-label text-muted-foreground">{copy.eyebrow}</div>
          <h1 className="mt-7 whitespace-pre-line text-balance text-[clamp(2.95rem,9vw,7rem)] font-semibold leading-[0.88] tracking-[-0.07em] text-foreground">
            {copy.title}
          </h1>
          <p className="mx-auto mt-7 max-w-2xl text-balance text-base leading-7 text-muted-foreground sm:text-lg sm:leading-8">
            {copy.subtitle}
          </p>

          <div className="mt-8 flex flex-col justify-center gap-3 sm:flex-row sm:items-center">
            <Button asChild size="lg" className="w-full sm:w-auto">
              <a
                href={downloadHref}
                target={downloadExternal ? "_blank" : undefined}
                rel={downloadExternal ? "noopener noreferrer" : undefined}
              >
                <Download className="mr-2 h-4 w-4" />
                {copy.primaryCta}
              </a>
            </Button>
            <Button asChild variant="secondary" size="lg" className="w-full sm:w-auto">
              <Link href={`${home}#access`}>
                {copy.secondaryCta}
                <ArrowRight className="ml-2 h-4 w-4" />
              </Link>
            </Button>
          </div>
          <p className="mt-4 font-mono text-[11px] text-muted-foreground">{copy.meta}</p>
        </div>

        <div className="mx-auto mt-11 max-w-3xl">
          <div className="overflow-hidden rounded-2xl border border-border/80 bg-card/60 sm:rounded-full">
            <div className="flex flex-col sm:flex-row sm:items-center">
              <div
                className="flex shrink-0 items-center gap-1 border-b border-border/70 p-2 sm:border-b-0 sm:border-r"
                role="tablist"
                aria-label={copy.installLabel}
              >
                <span className="mono-label hidden pl-2 pr-1 text-muted-foreground xl:inline">
                  {copy.installLabel}
                </span>
                {t.hero.installTabs.map((item) => {
                  const selected = item.id === activeInstall.id;
                  return (
                    <button
                      key={item.id}
                      type="button"
                      role="tab"
                      aria-selected={selected}
                      onClick={() => setInstallPlatform(item.id)}
                      className={cn(
                        "h-8 rounded-full px-3 text-xs font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                        selected
                          ? "bg-foreground text-background"
                          : "text-muted-foreground hover:text-foreground",
                      )}
                    >
                      {item.label}
                    </button>
                  );
                })}
              </div>
              <div className="flex min-w-0 flex-1 items-center gap-2 px-4 py-2.5 sm:pl-3">
                <code className="min-w-0 flex-1 overflow-x-auto whitespace-pre font-mono text-[11px] leading-5 text-foreground no-scrollbar">
                  {activeInstall.command}
                </code>
                <CopyButton
                  text={activeInstall.command}
                  copyLabel={t.common.copy}
                  copiedLabel={t.common.copied}
                  failedLabel={t.common.copyFailed}
                  compact
                />
              </div>
            </div>
            <p className="border-t border-border/70 px-4 py-2 text-center text-[11px] text-muted-foreground sm:text-left">
              {activeInstall.note}
            </p>
          </div>
        </div>

        <div className="mt-14 sm:mt-16">
          <div className="mb-4 flex flex-col items-start justify-between gap-1 sm:flex-row sm:items-end">
            <span className="mono-label text-muted-foreground">{copy.stageLabel}</span>
            <span className="text-xs text-muted-foreground">{copy.stageNote}</span>
          </div>
          <HeroStage copy={copy} />
        </div>

        <div className="mt-9">
          <div className="flex flex-wrap items-center justify-center border-y border-border/70 py-4">
            {copy.telemetry.map((item, index) => (
              <div
                key={item.label}
                className={cn(
                  "flex items-baseline gap-2 px-4 py-2 sm:px-7",
                  index > 0 && "border-l border-border/70",
                  index >= 2 && "max-sm:border-l-0",
                )}
              >
                <span className="font-mono text-lg tracking-[-0.04em] text-foreground sm:text-xl">
                  {item.value}
                </span>
                <span className="text-[11px] text-muted-foreground">{item.label}</span>
              </div>
            ))}
          </div>
          <div className="mt-3 flex flex-wrap items-center justify-center gap-x-3 gap-y-1.5 font-mono text-[9px] uppercase tracking-[0.1em] text-muted-foreground">
            <span>{copy.telemetryLabel}</span>
            <span className="opacity-35">/</span>
            <span>{copy.telemetryContext}</span>
          </div>
        </div>

        <div className="mt-9 flex flex-wrap items-center justify-center gap-x-2.5 gap-y-2 border-t border-border/60 pt-6">
          <span className="mono-label mr-1 text-muted-foreground">
            {copy.protocolsLabel}
          </span>
          {copy.protocols.map((protocol, index) => (
            <span key={protocol} className="flex items-center gap-2.5 font-mono text-[10px] text-foreground/75">
              {protocol}
              {index < copy.protocols.length - 1 ? (
                <span aria-hidden="true" className="text-border">
                  ·
                </span>
              ) : null}
            </span>
          ))}
        </div>
      </div>
      <div aria-hidden="true" className="hidden h-14 sm:block" />
    </section>
  );
}
