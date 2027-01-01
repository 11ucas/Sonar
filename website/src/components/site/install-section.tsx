"use client";

import { Check, Download } from "lucide-react";
import AnimationContainer from "@/components/global/animation-container";
import MaxWidthWrapper from "@/components/global/max-width-wrapper";
import { BorderBeam } from "@/components/ui/border-beam";
import { Button } from "@/components/ui/button";
import MagicBadge from "@/components/ui/magic-badge";
import MagicCard from "@/components/ui/magic-card";
import { getDownloadUrl, type PlatformArch, type PlatformOS } from "@/lib/releases";
import { RELEASES_URL } from "@/lib/site";
import { cn } from "@/lib/utils";
import { PlatformIcon } from "./platform-icon";
import { useSite } from "./site-provider";

const VERSION_CARDS: Array<{
  os: Extract<PlatformOS, "macos" | "windows" | "linux">;
  name: string;
  archs: Array<{ arch: PlatformArch; label: string }>;
}> = [
  {
    os: "macos",
    name: "macOS",
    archs: [
      { arch: "arm64", label: "Apple Silicon" },
      { arch: "x64", label: "Intel" },
    ],
  },
  {
    os: "windows",
    name: "Windows",
    archs: [
      { arch: "x64", label: "x64" },
      { arch: "arm64", label: "ARM64" },
    ],
  },
  {
    os: "linux",
    name: "Linux",
    archs: [
      { arch: "x64", label: "x86-64" },
      { arch: "arm64", label: "ARM64" },
    ],
  },
];

export function InstallSection() {
  const {
    t,
    extra,
    platform,
    releases,
    release,
    selectedRelease,
    setSelectedRelease,
  } = useSite();

  const androidUrl = getDownloadUrl(release, "android", "arm64");

  return (
    <MaxWidthWrapper>
      <section id="install" className="scroll-mt-24 py-10 md:py-16">
        <AnimationContainer>
          <div className="mx-auto flex w-full max-w-xl flex-col items-center justify-center py-8 text-center">
            <MagicBadge title={extra.installSection.badge} />
            <h2 className="mt-6 text-balance text-center font-heading text-3xl font-medium !leading-[1.1] text-foreground md:text-5xl">
              {extra.installSection.heading}
            </h2>
            <p className="mt-4 text-center text-lg text-muted-foreground">
              {t.installSection.subtitle}
            </p>
          </div>
        </AnimationContainer>

        <AnimationContainer delay={0.05}>
          <div className="flex justify-center">
            <div
              className="inline-flex rounded-full border border-border bg-muted/40 p-1"
              role="tablist"
              aria-label={extra.installSection.heading}
            >
              {(["stable", "latest"] as const).map((channel) => {
                const rel = releases[channel];
                const active = selectedRelease === channel;
                return (
                  <button
                    key={channel}
                    type="button"
                    role="tab"
                    aria-selected={active}
                    onClick={() => setSelectedRelease(channel)}
                    className={cn(
                      "flex items-center gap-2 rounded-full px-3.5 py-1.5 text-sm font-medium transition-all sm:px-4",
                      active
                        ? "bg-foreground text-background shadow"
                        : "text-muted-foreground hover:text-foreground",
                    )}
                  >
                    <span>
                      {channel === "latest"
                        ? t.installSection.latestLabel
                        : t.installSection.stableLabel}
                    </span>
                    <span className="font-mono text-[11px] opacity-80">{rel.version}</span>
                  </button>
                );
              })}
            </div>
          </div>
        </AnimationContainer>

        <AnimationContainer delay={0.1}>
          <div className="grid grid-cols-1 gap-4 py-8 lg:grid-cols-3">
            {VERSION_CARDS.map((card) => {
              const isCurrent = platform.os === card.os;
              return (
                <MagicCard
                  key={card.os}
                  className={cn(
                    "flex h-full w-full max-w-none flex-col",
                    isCurrent && "border-violet-500/50",
                  )}
                >
                  {isCurrent && <BorderBeam size={180} duration={12} delay={2} />}
                  <div className="flex items-start justify-between gap-3">
                    <div className="flex items-center gap-3">
                      <span className="flex h-10 w-10 items-center justify-center rounded-lg border border-border/60 bg-background text-foreground">
                        <PlatformIcon os={card.os} className="h-5 w-5" />
                      </span>
                      <div>
                        <h3 className="font-heading text-xl font-semibold text-foreground">
                          {card.name}
                        </h3>
                        <p className="font-mono text-[11px] text-muted-foreground">
                          {t.installSection.requirements[card.os]}
                        </p>
                      </div>
                    </div>
                    {isCurrent && (
                      <span className="shrink-0 rounded-full border border-violet-500/40 bg-violet-500/10 px-2 py-0.5 text-[10px] font-medium uppercase tracking-wide text-violet-600 dark:text-violet-300">
                        {extra.installSection.currentBadge}
                      </span>
                    )}
                  </div>

                  <div className="my-5 h-px w-full bg-border/60" />

                  <div className="flex flex-col gap-2">
                    {card.archs.map((item) => {
                      const url = getDownloadUrl(release, card.os, item.arch);
                      if (!url) {
                        return (
                          <span
                            key={item.arch}
                            className="flex items-center justify-between rounded-lg border border-border/50 px-3 py-2.5 text-sm text-muted-foreground/60"
                          >
                            <span>{item.label}</span>
                            <span className="font-mono text-[11px]">
                              {t.installSection.unavailable}
                            </span>
                          </span>
                        );
                      }
                      return (
                        <a
                          key={item.arch}
                          href={url}
                          className="group/arch flex items-center justify-between rounded-lg border border-border/60 bg-background/40 px-3 py-2.5 text-sm text-foreground transition-colors hover:border-violet-500/50 hover:bg-violet-500/5"
                        >
                          <span>{item.label}</span>
                          <Download className="h-4 w-4 text-muted-foreground transition-colors group-hover/arch:text-violet-500 dark:group-hover/arch:text-violet-300" />
                        </a>
                      );
                    })}
                  </div>
                </MagicCard>
              );
            })}
          </div>
        </AnimationContainer>

        <AnimationContainer delay={0.15}>
          <div className="mx-auto flex max-w-4xl flex-wrap items-center justify-center gap-x-6 gap-y-3 py-2 text-sm text-muted-foreground">
            {extra.installSection.highlights.map((item) => (
              <div key={item} className="flex items-center gap-2">
                <Check className="h-4 w-4 text-emerald-500" />
                <span>{item}</span>
              </div>
            ))}
          </div>
        </AnimationContainer>

        <div className="mt-6 flex flex-col gap-4 rounded-xl border border-dashed border-border bg-muted/20 p-4 md:flex-row md:items-center md:justify-between md:p-5">
          <div className="flex items-start gap-3">
            <PlatformIcon os="android" className="mt-0.5 h-5 w-5 shrink-0 text-muted-foreground" />
            <p className="text-sm leading-relaxed text-muted-foreground">
              {t.installSection.androidNote}
            </p>
          </div>
          {androidUrl ? (
            <Button asChild variant="outline" size="sm" className="shrink-0">
              <a href={androidUrl}>
                <Download className="mr-2 h-4 w-4" />
                {t.installSection.androidCta}
              </a>
            </Button>
          ) : (
            <span className="shrink-0 font-mono text-xs text-muted-foreground">
              {t.installSection.unavailable}
            </span>
          )}
        </div>

        <div className="mt-6 grid gap-4 border-t border-border/60 pt-6 text-xs leading-relaxed text-muted-foreground md:grid-cols-2">
          <p>
            {t.installSection.releasesNote}{" "}
            <a
              className="text-violet-600 underline-offset-4 hover:underline dark:text-violet-300"
              href={RELEASES_URL}
              target="_blank"
              rel="noopener noreferrer"
            >
              {t.installSection.releasesLinkText}
            </a>
            .
          </p>
          <p>{t.installSection.macosNote}</p>
        </div>
      </section>
    </MaxWidthWrapper>
  );
}
