"use client";

import { Check, Download, Smartphone } from "lucide-react";
import { Button } from "@/components/ui/button";
import { getDownloadUrl, type PlatformArch, type PlatformOS } from "@/lib/releases";
import { RELEASES_URL } from "@/lib/site";
import { cn } from "@/lib/utils";
import { MonoTag, SiteContainer } from "./architectural";
import { PlatformIcon } from "./platform-icon";
import { useSite } from "./site-provider";

type DesktopOS = Extract<PlatformOS, "macos" | "windows" | "linux">;

const PLATFORMS: Array<{
  os: DesktopOS;
  name: string;
  archs: PlatformArch[];
}> = [
  { os: "macos", name: "macOS", archs: ["arm64", "x64"] },
  { os: "windows", name: "Windows", archs: ["x64", "arm64"] },
  { os: "linux", name: "Linux", archs: ["x64", "arm64"] },
];

export function InstallSection() {
  const {
    t,
    platform,
    release,
    releases,
    selectedRelease,
    setSelectedRelease,
  } = useSite();
  const androidUrl = getDownloadUrl(release, "android", "arm64");
  const currentDesktop = PLATFORMS.find((item) => item.os === platform.os);
  const orderedPlatforms = currentDesktop
    ? [currentDesktop, ...PLATFORMS.filter((item) => item.os !== currentDesktop.os)]
    : PLATFORMS;

  return (
    <section id="install" className="scroll-mt-20 border-t border-border/70 py-20 sm:py-28 lg:py-32">
      <SiteContainer>
        <div className="mx-auto max-w-3xl text-center">
          <div className="mono-label text-muted-foreground">{t.install.eyebrow}</div>
          <h2 className="mt-4 text-balance text-3xl font-semibold leading-[1.02] tracking-[-0.045em] sm:text-4xl lg:text-[3.35rem]">
            {t.install.title}
          </h2>
          <p className="mx-auto mt-5 max-w-2xl text-balance text-base leading-7 text-muted-foreground">
            {t.install.subtitle}
          </p>

          <div className="mt-7 inline-flex flex-col items-center gap-3">
            <div
              className="inline-flex rounded-full border border-border/80 bg-card/60 p-1"
              role="tablist"
              aria-label={t.install.channelLabel}
            >
              {(["stable", "latest"] as const).map((channel) => {
                const selected = channel === selectedRelease;
                return (
                  <button
                    key={channel}
                    type="button"
                    role="tab"
                    aria-selected={selected}
                    onClick={() => setSelectedRelease(channel)}
                    className={cn(
                      "h-9 rounded-full px-4 text-xs transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                      selected
                        ? "bg-foreground text-background"
                        : "text-muted-foreground hover:text-foreground",
                    )}
                  >
                    {channel === "stable" ? t.install.stableLabel : t.install.latestLabel}
                    <span className="ml-1.5 font-mono text-[10px] opacity-65">
                      {releases[channel].version}
                    </span>
                  </button>
                );
              })}
            </div>
            {platform.os !== "unknown" ? (
              <div className="flex items-center gap-1.5 font-mono text-[10px] text-muted-foreground">
                <Check className="h-3 w-3 text-[hsl(var(--positive))]" />
                {t.install.detectedLabel} · {platform.os.toUpperCase()} /{" "}
                {platform.arch.toUpperCase()}
              </div>
            ) : null}
          </div>
        </div>

        <div className="mt-10 grid gap-4 md:grid-cols-3">
          {orderedPlatforms.map((card) => {
            const isCurrent = platform.os === card.os;
            const primaryArch =
              isCurrent && card.archs.includes(platform.arch) ? platform.arch : card.archs[0];
            const primaryUrl = getDownloadUrl(release, card.os, primaryArch);
            return (
              <article
                key={card.os}
                className={cn(
                  "flex flex-col rounded-2xl border bg-card/35 p-5 sm:p-6",
                  isCurrent ? "border-foreground/45 bg-card/70" : "border-border/80",
                )}
              >
                <div className="flex items-start justify-between gap-3">
                  <div className="flex items-center gap-3">
                    <span className="flex h-10 w-10 items-center justify-center rounded-full border border-border/80 bg-background">
                      <PlatformIcon os={card.os} className="h-[18px] w-[18px]" />
                    </span>
                    <div>
                      <h3 className="text-lg font-semibold tracking-[-0.02em]">{card.name}</h3>
                      <p className="mt-0.5 text-[11px] leading-4 text-muted-foreground">
                        {t.install.requirements[card.os]}
                      </p>
                    </div>
                  </div>
                  {isCurrent ? (
                    <MonoTag tone="inverse">{t.install.recommendedLabel}</MonoTag>
                  ) : null}
                </div>

                <div className="mt-6">
                  <Button asChild className="h-10 w-full">
                    <a
                      href={primaryUrl ?? release.htmlUrl}
                      target={primaryUrl ? undefined : "_blank"}
                      rel={primaryUrl ? undefined : "noopener noreferrer"}
                    >
                      <Download className="mr-2 h-4 w-4" />
                      {t.install.downloadFor[card.os]}
                    </a>
                  </Button>
                </div>

                <div className="mt-4 grid grid-cols-2 gap-2 border-t border-border/70 pt-4">
                  {card.archs.map((arch) => {
                    const url = getDownloadUrl(release, card.os, arch);
                    const recommended =
                      isCurrent && platform.arch === arch ? true : !isCurrent && arch === card.archs[0];
                    return url ? (
                      <a
                        key={arch}
                        href={url}
                        className={cn(
                          "rounded-full border px-3 py-2 text-center font-mono text-[10px] transition-colors hover:border-foreground/50",
                          recommended
                            ? "border-foreground/35 text-foreground"
                            : "border-border/80 text-muted-foreground",
                        )}
                      >
                        {t.install.archLabels[arch]}
                      </a>
                    ) : (
                      <span
                        key={arch}
                        className="rounded-full border border-border/60 px-3 py-2 text-center font-mono text-[10px] text-muted-foreground/55"
                      >
                        {t.install.archLabels[arch]} · {t.install.unavailable}
                      </span>
                    );
                  })}
                </div>
              </article>
            );
          })}
        </div>

        <div className="mt-5 grid gap-4 md:grid-cols-2">
          <article className="flex flex-col justify-between gap-4 rounded-2xl border border-border/80 bg-card/25 p-5 sm:flex-row sm:items-center sm:p-6">
            <div className="flex items-start gap-3">
              <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full border border-border/80">
                <PlatformIcon os="android" className="h-4 w-4" />
              </span>
              <div>
                <h3 className="text-sm font-semibold">{t.install.androidTitle}</h3>
                <p className="mt-1 text-xs leading-5 text-muted-foreground">
                  {t.install.requirements.android} · {t.install.androidNote}
                </p>
              </div>
            </div>
            <Button asChild variant="secondary" size="sm" className="shrink-0">
              <a
                href={androidUrl ?? release.htmlUrl}
                target={androidUrl ? undefined : "_blank"}
                rel={androidUrl ? undefined : "noopener noreferrer"}
              >
                <Download className="mr-1.5 h-3.5 w-3.5" />
                {t.install.androidCta}
              </a>
            </Button>
          </article>

          <article className="flex items-start gap-3 rounded-2xl border border-dashed border-border/80 p-5 sm:p-6">
            <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full border border-border/80">
              <Smartphone className="h-4 w-4" />
            </span>
            <div>
              <h3 className="text-sm font-semibold">{t.install.iosTitle}</h3>
              <p className="mt-1 text-xs leading-5 text-muted-foreground">
                {t.install.requirements.ios} · {t.install.iosNote}
              </p>
            </div>
          </article>
        </div>

        <div className="mt-8 grid gap-4 border-t border-border/70 pt-6 text-xs leading-6 text-muted-foreground md:grid-cols-2">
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
          <div className="space-y-1">
            <p>{t.install.mountNote}</p>
            <p>{t.install.signingNote}</p>
          </div>
        </div>
      </SiteContainer>
    </section>
  );
}
