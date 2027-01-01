"use client";

import { useState } from "react";
import { motion } from "framer-motion";
import { ArrowRight, Check, Copy, Sparkles, Terminal } from "lucide-react";
import AnimationContainer from "@/components/global/animation-container";
import MaxWidthWrapper from "@/components/global/max-width-wrapper";
import { BorderBeam } from "@/components/ui/border-beam";
import { Button } from "@/components/ui/button";
import { getDownloadUrl } from "@/lib/releases";
import { cn, copyText } from "@/lib/utils";
import { AutoMedia } from "./media";
import { PlatformIcon } from "./platform-icon";
import { useSite } from "./site-provider";

export function Hero() {
  const {
    t,
    extra,
    assets,
    platform,
    release,
    terminalOpen,
    toggleTerminal,
    heroPreviewId,
    setHeroPreviewId,
    installTabId,
    setInstallTabId,
    openLightbox,
  } = useSite();
  const [copied, setCopied] = useState(false);

  const detectedAsset = getDownloadUrl(release, platform.os, platform.arch);
  const heroHref = platform.os === "unknown" ? "#install" : detectedAsset ?? release.htmlUrl;
  const heroExternal = platform.os !== "unknown" && !detectedAsset;
  const requirement =
    platform.os === "unknown"
      ? "Windows · macOS · Linux"
      : t.installSection.requirements[platform.os];

  const activePreview =
    t.hero.previewTabs.find((tab) => tab.id === heroPreviewId) ?? t.hero.previewTabs[0];
  const activeMedia = assets[activePreview.asset];
  const activeInstall =
    t.hero.installTabs.find((tab) => tab.id === installTabId) ?? t.hero.installTabs[0];

  const handleCopy = async () => {
    const ok = await copyText(activeInstall.command);
    if (!ok) return;
    setCopied(true);
    window.setTimeout(() => setCopied(false), 1500);
  };

  return (
    <section className="relative w-full">
      <MaxWidthWrapper>
        <div className="flex w-full flex-col items-center justify-center text-center">
          <AnimationContainer className="flex w-full flex-col items-center justify-center text-center">
            <a
              href="#features"
              className="group relative grid overflow-hidden rounded-full px-4 py-1 shadow-[0_1000px_0_0_hsl(0_0%_88%)_inset] transition-colors duration-200 dark:shadow-[0_1000px_0_0_hsl(0_0%_20%)_inset]"
            >
              <span>
                <span className="spark mask-gradient absolute inset-0 h-[100%] w-[100%] animate-flip overflow-hidden rounded-full before:absolute before:aspect-square before:w-[200%] before:rotate-[-90deg] before:animate-rotate before:bg-[conic-gradient(from_0deg,transparent_0_340deg,white_360deg)] before:content-[''] before:[inset:0_auto_auto_50%] before:[translate:-50%_-15%] [mask:linear-gradient(white,transparent_50%)]" />
              </span>
              <span className="backdrop absolute inset-[1px] rounded-full bg-neutral-50 transition-colors duration-200 group-hover:bg-neutral-100 dark:bg-neutral-950 dark:group-hover:bg-neutral-900" />
              <span className="absolute inset-x-0 bottom-0 h-full w-full blur-md bg-gradient-to-tr from-violet-500/20" />
              <span className="z-10 flex items-center justify-center gap-1.5 py-0.5 text-sm text-neutral-800 dark:text-neutral-100">
                <Sparkles className="h-3.5 w-3.5 text-violet-500 dark:text-violet-300" />
                <span>{t.hero.eyebrowPrefix}</span>
                <strong className="font-semibold">{t.hero.eyebrowText}</strong>
                <ArrowRight className="ml-0.5 h-3 w-3 transition-transform duration-300 ease-in-out group-hover:translate-x-0.5" />
              </span>
            </a>

            <h1 className="mx-auto max-w-5xl text-balance py-6 font-heading text-3xl font-semibold !leading-[1.15] tracking-tight text-foreground sm:text-5xl lg:text-[3.5rem]">
              <span>{extra.hero.titleLead}</span>
              <br className="hidden sm:inline" />
              <span className="bg-gradient-to-r from-violet-500 to-fuchsia-500 bg-clip-text text-transparent">
                {extra.hero.titleAccent}
              </span>
            </h1>

            <p className="mb-10 max-w-2xl text-balance text-lg tracking-tight text-muted-foreground md:text-xl">
              {t.hero.subtitle}
            </p>

            <div className="z-50 flex flex-wrap items-center justify-center gap-3 sm:gap-4">
              <Button asChild size="lg">
                <a
                  href={heroHref}
                  target={heroExternal ? "_blank" : undefined}
                  rel={heroExternal ? "noopener noreferrer" : undefined}
                  className="flex items-center"
                >
                  <PlatformIcon os={platform.os} className="mr-2 h-4 w-4" />
                  {t.installSection.downloadFor[platform.os]}
                  <ArrowRight className="ml-2 h-4 w-4" />
                </a>
              </Button>
              <Button type="button" size="lg" variant="outline" onClick={toggleTerminal}>
                <Terminal className="mr-2 h-4 w-4" />
                {terminalOpen ? t.hero.terminalClose : t.hero.terminalCta}
              </Button>
            </div>

            <p className="mt-4 flex flex-wrap items-center justify-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
              <span>{t.hero.freeLabel}</span>
              <span>·</span>
              <span>{t.hero.openSourceLabel}</span>
              <span>·</span>
              <span>{requirement}</span>
              <span>·</span>
              <a href="#install" className="underline decoration-border underline-offset-4 transition-colors hover:text-foreground">
                {t.hero.otherVersionsLabel}
              </a>
            </p>

            {terminalOpen && (
              <motion.div
                initial={{ opacity: 0, y: -8 }}
                animate={{ opacity: 1, y: 0 }}
                transition={{ duration: 0.2, ease: "easeOut" }}
                className="mt-6 w-full max-w-2xl overflow-hidden rounded-xl border border-border bg-card/80 text-left shadow-lg backdrop-blur"
              >
                <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-3 py-2">
                  <div className="flex flex-wrap gap-1" role="tablist" aria-label={t.hero.terminalCta}>
                    {t.hero.installTabs.map((tab) => (
                      <button
                        key={tab.id}
                        type="button"
                        role="tab"
                        aria-selected={tab.id === activeInstall.id}
                        onClick={() => setInstallTabId(tab.id)}
                        className={cn(
                          "rounded-md px-2.5 py-1 text-xs font-medium transition-colors",
                          tab.id === activeInstall.id
                            ? "bg-foreground text-background"
                            : "text-muted-foreground hover:bg-accent hover:text-foreground",
                        )}
                      >
                        {tab.label}
                      </button>
                    ))}
                  </div>
                  <button
                    type="button"
                    onClick={handleCopy}
                    className="inline-flex items-center gap-1.5 rounded-md border border-border bg-background px-2.5 py-1 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground"
                  >
                    {copied ? <Check className="h-3.5 w-3.5 text-emerald-500" /> : <Copy className="h-3.5 w-3.5" />}
                    <span>{copied ? t.hero.copiedLabel : t.hero.copyLabel}</span>
                  </button>
                </div>
                <div className="flex items-start gap-2 overflow-x-auto px-4 py-3 font-mono text-xs text-foreground sm:text-sm">
                  <span className="select-none text-violet-500 dark:text-violet-300">$</span>
                  <code className="whitespace-pre-wrap break-all">{activeInstall.command}</code>
                </div>
                <div className="border-t border-border px-4 py-2 text-xs leading-relaxed text-muted-foreground">
                  {activeInstall.note}
                </div>
              </motion.div>
            )}
          </AnimationContainer>

          <AnimationContainer delay={0.2} className="relative w-full px-2 pb-16 pt-14 md:pb-24 md:pt-20">
            <div className="pointer-events-none absolute inset-0 md:top-[8%] md:inset-auto md:left-1/2 md:h-1/3 md:w-3/4 md:-translate-x-1/2">
              <div className="gradient absolute inset-0 h-1/4 w-full animate-image-glow blur-[5rem] md:h-full" />
            </div>

            <div className="relative z-30 mb-6 flex items-center justify-center">
              <div
                className="inline-flex rounded-full border border-border bg-background/70 p-1 backdrop-blur"
                role="tablist"
                aria-label={t.hero.captureBadge}
              >
                {t.hero.previewTabs.map((tab) => (
                  <button
                    key={tab.id}
                    type="button"
                    role="tab"
                    aria-selected={tab.id === activePreview.id}
                    onClick={() => setHeroPreviewId(tab.id)}
                    className={cn(
                      "rounded-full px-4 py-1.5 text-xs font-medium transition-colors sm:text-sm",
                      tab.id === activePreview.id
                        ? "bg-foreground text-background shadow"
                        : "text-muted-foreground hover:text-foreground",
                    )}
                  >
                    {tab.label}
                  </button>
                ))}
              </div>
            </div>

            <div className="relative mx-auto w-full max-w-6xl rounded-xl bg-background/30 p-2 ring-1 ring-inset ring-foreground/20 backdrop-blur-3xl lg:rounded-2xl lg:p-4">
              <BorderBeam size={250} duration={12} delay={9} />
              <button
                type="button"
                onClick={() => openLightbox(activeMedia, activePreview.caption)}
                aria-label={`${activePreview.caption} — ${t.hero.zoomHint}`}
                className="group relative block w-full overflow-hidden rounded-md bg-foreground/5 ring-1 ring-border focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-violet-500 lg:rounded-xl"
              >
                <AutoMedia
                  media={activeMedia}
                  alt={activePreview.caption}
                  className="aspect-[1200/764] w-full object-cover object-top transition-transform duration-500 group-hover:scale-[1.01]"
                />
                <span className="pointer-events-none absolute inset-x-0 bottom-0 h-1/4 bg-gradient-to-t from-background/80 to-transparent" />
              </button>
            </div>

            <div className="relative z-50 mx-auto mt-5 flex max-w-6xl flex-wrap items-center justify-between gap-2 px-2 text-xs text-muted-foreground">
              <span className="inline-flex items-center gap-2">
                <span className="h-1.5 w-1.5 rounded-full bg-emerald-500 shadow-[0_0_10px_rgba(16,185,129,0.8)]" />
                <span>{activePreview.caption}</span>
              </span>
              <span className="font-mono">{t.hero.captureBadge}</span>
            </div>
          </AnimationContainer>
        </div>
      </MaxWidthWrapper>
    </section>
  );
}

