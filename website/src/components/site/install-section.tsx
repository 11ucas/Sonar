"use client";

import { Download, Smartphone } from "lucide-react";
import { Button } from "@/components/ui/button";
import { getDownloadUrl, type PlatformArch, type PlatformOS } from "@/lib/releases";
import { RELEASES_URL } from "@/lib/site";
import { cn } from "@/lib/utils";
import { MonoTag, SectionFrame, SectionHeader } from "./architectural";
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

  const channelSwitch = (
    <div className="inline-flex rounded-full border border-border/80 bg-card/70 p-1 font-mono text-[11px]">
      {(["stable", "latest"] as const).map((channel) => (
        <button
          key={channel}
          type="button"
          onClick={() => setSelectedRelease(channel)}
          aria-pressed={selectedRelease === channel}
          className={cn(
            "rounded-full px-3.5 py-1.5 transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
            selectedRelease === channel
              ? "bg-foreground text-background"
              : "text-muted-foreground hover:text-foreground",
          )}
        >
          {channel === "stable" ? t.install.stableLabel : t.install.latestLabel}
          <span className="ml-1.5 opacity-70">{releases[channel].version}</span>
        </button>
      ))}
    </div>
  );

  return (
    <SectionFrame id="install" className="border-b-0">
      <SectionHeader
        eyebrow={`${t.install.index} / DOWNLOAD`}
        title={t.install.title}
        description={t.install.subtitle}
        meta={channelSwitch}
      />

      <div className="mt-12 grid gap-4 md:grid-cols-3">
        {PLATFORMS.map((card) => {
          const current = platform.os === card.os;
          return (
            <div
              key={card.os}
              className={cn(
                "relative rounded-xl border p-6 transition-colors",
                current
                  ? "border-foreground/40 bg-card"
                  : "border-border/60 bg-card/40",
              )}
            >
              {current ? (
                <span className="absolute right-4 top-4">
                  <MonoTag tone="inverse">DETECTED</MonoTag>
                </span>
              ) : null}
              <div className="flex items-center gap-3">
                <span className="flex h-10 w-10 items-center justify-center rounded-lg border border-border/80 bg-background">
                  <PlatformIcon os={card.os} className="h-4 w-4" />
                </span>
                <div>
                  <h3 className="text-base font-semibold text-foreground">{card.name}</h3>
                  <p className="mt-0.5 text-xs text-muted-foreground">
                    {t.install.requirements[card.os]}
                  </p>
                </div>
              </div>
              <div className="mt-6 space-y-2.5">
                {card.archs.map((item) => {
                  const url = getDownloadUrl(release, card.os, item.arch);
                  if (!url) {
                    return (
                      <div
                        key={item.arch}
                        className="flex items-center justify-between rounded-lg border border-border/60 px-3.5 py-2.5 text-xs text-muted-foreground/60"
                      >
                        <span className="font-mono">{item.label}</span>
                        <span className="font-mono text-[10px]">{t.install.unavailable}</span>
                      </div>
                    );
                  }
                  return (
                    <a
                      key={item.arch}
                      href={url}
                      className="flex items-center justify-between rounded-lg border border-border/80 bg-background px-3.5 py-2.5 text-xs text-foreground transition-colors hover:border-foreground/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      <span className="font-mono">{item.label}</span>
                      <Download className="h-3.5 w-3.5 text-muted-foreground" />
                    </a>
                  );
                })}
              </div>
            </div>
          );
        })}
      </div>

      <div className="mt-4 grid gap-4 md:grid-cols-2">
        <div className="flex flex-col justify-between gap-4 rounded-xl border border-border/60 bg-card/40 p-6">
          <div>
            <div className="flex items-center justify-between gap-3">
              <div className="flex items-center gap-2.5">
                <Smartphone className="h-4 w-4 text-foreground" />
                <h3 className="text-sm font-semibold text-foreground">Android</h3>
              </div>
              <MonoTag tone="muted">SONAR CONNECT</MonoTag>
            </div>
            <p className="mt-3 text-xs leading-6 text-muted-foreground">{t.install.androidNote}</p>
            <p className="mt-1 font-mono text-[10px] text-muted-foreground/80">
              {t.install.requirements.android}
            </p>
          </div>
          <Button asChild variant="secondary" size="sm" className="w-fit rounded-full px-4">
            <a href={androidUrl ?? release.htmlUrl} target="_blank" rel="noopener noreferrer">
              <Download className="mr-2 h-3.5 w-3.5" />
              {t.install.androidCta}
            </a>
          </Button>
        </div>

        <div className="rounded-xl border border-border/60 bg-card/40 p-6">
          <div className="flex items-center justify-between gap-3">
            <h3 className="text-sm font-semibold text-foreground">{t.install.iosLabel}</h3>
            <MonoTag tone="muted">TESTFLIGHT</MonoTag>
          </div>
          <p className="mt-3 text-xs leading-6 text-muted-foreground">{t.install.iosNote}</p>
          <p className="mt-2 font-mono text-[10px] text-muted-foreground/80">
            {t.install.requirements.ios}
          </p>
        </div>
      </div>

      <div className="mt-10 grid gap-4 border-t border-border/50 pt-6 text-xs leading-6 text-muted-foreground md:grid-cols-2 lg:grid-cols-4">
        <p>
          {t.install.releasesNote}{" "}
          <a
            href={RELEASES_URL}
            target="_blank"
            rel="noopener noreferrer"
            className="text-foreground underline decoration-border underline-offset-4 hover:decoration-foreground"
          >
            {t.install.releasesLinkText}
          </a>
          .
        </p>
        <p>{t.install.mountNote}</p>
        <p>{t.install.pluginNote}</p>
        <p>{t.install.signingNote}</p>
      </div>
    </SectionFrame>
  );
}
