"use client";

import { useState } from "react";
import Link from "next/link";
import { ArrowRight, Download } from "lucide-react";
import { Button } from "@/components/ui/button";
import { homeCopyByLang } from "@/lib/home";
import { getDownloadUrl } from "@/lib/releases";
import { assetPath, cn } from "@/lib/utils";
import { SiteContainer } from "./architectural";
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
  const protocols = [...copy.protocols, ...copy.protocols];

  return (
    <section className="relative isolate overflow-hidden border-b border-border/50">
      <div
        aria-hidden="true"
        className="hero-spotlight pointer-events-none absolute inset-x-0 top-0 -z-10 h-[560px]"
      />

      <SiteContainer className="pb-16 pt-16 sm:pb-20 sm:pt-24 lg:pt-28">
        <div className="mx-auto max-w-4xl text-center">
          <div className="inline-flex items-center gap-2 rounded-full border border-border/80 bg-card/60 px-3.5 py-1.5 font-mono text-[11px] tracking-[0.04em] text-muted-foreground">
            <span className="h-1.5 w-1.5 rounded-full bg-foreground" />
            <span>{copy.badge}</span>
          </div>

          <h1 className="mt-7 text-balance text-3xl font-semibold leading-[1.24] tracking-[-0.03em] text-foreground sm:text-4xl sm:leading-[1.2] lg:whitespace-nowrap lg:text-[3.25rem] lg:leading-[1.18]">
            <span>{copy.titleLead}</span>
            {lang === "en" ? " " : ""}
            <span className="text-muted-foreground">{copy.titleAccent}</span>
          </h1>

          <p className="mx-auto mt-6 max-w-2xl text-balance text-base leading-7 text-muted-foreground sm:text-lg sm:leading-8">
            {copy.subtitle}
          </p>

          <div className="mt-8 flex flex-wrap items-center justify-center gap-3">
            <Button asChild size="lg" className="rounded-full px-6">
              <a
                href={downloadHref}
                target={downloadExternal ? "_blank" : undefined}
                rel={downloadExternal ? "noopener noreferrer" : undefined}
              >
                <Download className="mr-2 h-4 w-4" />
                {copy.downloadCta}
              </a>
            </Button>
            <Button asChild variant="secondary" size="lg" className="rounded-full px-6">
              <Link href={assetPath("/features/")}>
                {copy.featuresCta}
                <ArrowRight className="ml-2 h-4 w-4" />
              </Link>
            </Button>
            <Link
              href={assetPath("/mcp/")}
              className="inline-flex h-11 items-center gap-1.5 px-3 text-sm text-muted-foreground transition-colors hover:text-foreground"
            >
              <span>{copy.mcpLink}</span>
              <ArrowRight className="h-3.5 w-3.5" />
            </Link>
          </div>

          <div className="mx-auto mt-9 max-w-2xl overflow-hidden rounded-xl border border-border/70 bg-card/70 text-left backdrop-blur-sm">
            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border/60 px-3.5 py-2">
              <div className="flex items-center gap-1" role="tablist" aria-label="Install platform">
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
                        "rounded-full px-2.5 py-1 font-mono text-[10px] tracking-[0.04em] transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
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
              <span className="font-mono text-[10px] text-muted-foreground">{activeInstall.note}</span>
            </div>

            {activeInstall.isShell ? (
              <div className="flex items-center gap-3 px-4 py-3">
                <span className="select-none font-mono text-xs text-muted-foreground/60">$</span>
                <code className="min-w-0 flex-1 overflow-x-auto whitespace-pre font-mono text-xs leading-5 text-foreground">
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
            ) : (
              <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
                <code className="min-w-0 flex-1 truncate font-mono text-xs leading-5 text-foreground">
                  {activeInstall.command}
                </code>
                <Link
                  href={`${home}#install`}
                  className="inline-flex shrink-0 items-center gap-1.5 rounded-full border border-border bg-background px-3 py-1 font-mono text-[10px] text-foreground transition-colors hover:border-foreground/50"
                >
                  {copy.windowsDownloadLink}
                  <ArrowRight className="h-3 w-3" />
                </Link>
              </div>
            )}
          </div>
        </div>

        <div className="mx-auto mt-12 max-w-[1040px] sm:mt-14">
          <HeroStage />
        </div>

        <div className="mx-auto mt-12 max-w-[1040px] border-t border-border/50 pt-8">
          <div className="grid grid-cols-2 gap-6 sm:grid-cols-3 lg:grid-cols-5">
            {copy.telemetry.map((item) => (
              <div key={item.label} className="text-center lg:text-left">
                <div className="font-mono text-2xl font-medium tracking-[-0.04em] text-foreground sm:text-[1.75rem]">
                  {item.value}
                </div>
                <div className="mt-1 text-xs text-muted-foreground">{item.label}</div>
              </div>
            ))}
          </div>
          <p className="mt-6 text-center font-mono text-[11px] text-muted-foreground/80 lg:text-left">
            {copy.telemetryNote}
          </p>
        </div>
      </SiteContainer>

      <div className="border-t border-border/40 bg-background/60 py-3.5">
        <div className="mask-fade-x relative flex overflow-hidden">
          <div className="flex w-max shrink-0 animate-marquee items-center gap-8 px-4">
            {protocols.map((protocol, index) => (
              <span
                key={`${protocol}-${index}`}
                className="whitespace-nowrap font-mono text-[11px] tracking-[0.04em] text-muted-foreground/80"
              >
                {protocol}
              </span>
            ))}
          </div>
        </div>
      </div>
    </section>
  );
}
