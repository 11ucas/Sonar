"use client";

import { Download } from "lucide-react";
import { Button } from "@/components/ui/button";
import { getDownloadUrl, type PlatformArch, type PlatformOS } from "@/lib/releases";
import { RELEASES_URL } from "@/lib/site";
import { cn } from "@/lib/utils";
import { PlatformIcon } from "./platform-icon";
import { useSite } from "./site-provider";

const PLATFORMS: Array<{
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
  const { t, platform, releases, release, selectedRelease, setSelectedRelease } = useSite();
  const androidUrl = getDownloadUrl(release, "android", "arm64");

  return (
    <section id="install" className="scroll-mt-16 border-t border-border py-16 md:py-24">
      <div className="mx-auto max-w-7xl px-4 sm:px-6">
        <div className="mx-auto max-w-2xl text-center">
          <h2 className="text-3xl font-bold tracking-tighter text-heading md:text-4xl">
            {t.install.title}
          </h2>
          <p className="mt-3 text-lg text-muted-foreground">{t.install.subtitle}</p>
          <div className="mt-5 inline-flex rounded-full border border-border bg-muted/40 p-1 text-sm">
            {(["stable", "latest"] as const).map((channel) => (
              <button
                key={channel}
                type="button"
                onClick={() => setSelectedRelease(channel)}
                className={cn(
                  "rounded-full px-3.5 py-1 font-medium transition-colors",
                  selectedRelease === channel
                    ? "bg-background text-foreground shadow-sm"
                    : "text-muted-foreground hover:text-foreground",
                )}
              >
                {channel === "stable" ? t.install.stableLabel : t.install.latestLabel}
                <span className="ml-1.5 font-mono text-[11px] opacity-70">{releases[channel].version}</span>
              </button>
            ))}
          </div>
        </div>

        <div className="mt-10 grid gap-4 md:grid-cols-3">
          {PLATFORMS.map((card) => {
            const current = platform.os === card.os;
            return (
              <div
                key={card.os}
                className={cn(
                  "rounded-xl border border-border bg-card p-5",
                  current && "border-primary/60 ring-1 ring-primary/20",
                )}
              >
                <div className="flex items-center gap-3">
                  <span className="flex h-10 w-10 items-center justify-center rounded-lg border border-border bg-background">
                    <PlatformIcon os={card.os} className="h-5 w-5" />
                  </span>
                  <div>
                    <h3 className="font-semibold text-heading">{card.name}</h3>
                    <p className="text-xs text-muted-foreground">{t.install.requirements[card.os]}</p>
                  </div>
                </div>
                <div className="mt-4 space-y-2">
                  {card.archs.map((item) => {
                    const url = getDownloadUrl(release, card.os, item.arch);
                    if (!url) {
                      return (
                        <div
                          key={item.arch}
                          className="flex items-center justify-between rounded-lg border border-border/60 px-3 py-2 text-sm text-muted-foreground/60"
                        >
                          <span>{item.label}</span>
                          <span className="text-xs">{t.install.unavailable}</span>
                        </div>
                      );
                    }
                    return (
                      <a
                        key={item.arch}
                        href={url}
                        className="flex items-center justify-between rounded-lg border border-border px-3 py-2 text-sm transition-colors hover:border-primary/50 hover:bg-accent"
                      >
                        <span>{item.label}</span>
                        <Download className="h-4 w-4 text-muted-foreground" />
                      </a>
                    );
                  })}
                </div>
              </div>
            );
          })}
        </div>

        <div className="mx-auto mt-6 flex max-w-4xl flex-col items-center justify-between gap-4 rounded-xl border border-dashed border-border px-5 py-4 text-sm text-muted-foreground md:flex-row">
          <div className="flex items-center gap-3">
            <PlatformIcon os="android" className="h-4 w-4 shrink-0" />
            <span>
              {t.install.androidNote}
              <span className="ml-1 opacity-75">({t.install.requirements.android})</span>
            </span>
          </div>
          {androidUrl && (
            <Button asChild variant="secondary" size="sm">
              <a href={androidUrl}>
                <Download className="mr-2 h-4 w-4" />
                {t.install.androidCta}
              </a>
            </Button>
          )}
        </div>

        <div className="mx-auto mt-8 grid max-w-4xl gap-4 border-t border-border pt-6 text-xs leading-relaxed text-muted-foreground md:grid-cols-2">
          <p>
            {t.install.releasesNote}{" "}
            <a
              href={RELEASES_URL}
              target="_blank"
              rel="noopener noreferrer"
              className="text-primary underline-offset-4 hover:underline"
            >
              {t.install.releasesLinkText}
            </a>
            .
          </p>
          <p>{t.install.mountNote}</p>
        </div>
      </div>
    </section>
  );
}
