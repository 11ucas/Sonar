"use client";

import { ArrowRight, Download } from "lucide-react";
import { Button } from "@/components/ui/button";
import { getDownloadUrl } from "@/lib/releases";
import { RealAppDemo } from "./real-app-demo";
import { useSite } from "./site-provider";

export function Hero() {
  const { t, platform, release } = useSite();
  const detectedAsset = getDownloadUrl(release, platform.os, platform.arch);
  const href =
    platform.os === "unknown"
      ? "#install"
      : detectedAsset ?? release.htmlUrl;
  const external = platform.os !== "unknown" && !detectedAsset;

  return (
    <section className="relative overflow-hidden">
      <div
        aria-hidden
        className="pointer-events-none absolute inset-x-0 top-0 -z-10 h-[480px] bg-[radial-gradient(60%_60%_at_40%_0%,rgba(1,97,239,0.10),transparent_72%)] dark:bg-[radial-gradient(60%_60%_at_40%_0%,rgba(1,97,239,0.18),transparent_72%)]"
      />
      <div className="mx-auto max-w-7xl px-4 sm:px-6">
        <div className="grid items-center gap-9 pb-8 pt-10 lg:grid-cols-[minmax(0,0.95fr)_minmax(0,1.05fr)] lg:gap-12 lg:pb-12 lg:pt-14">
          <div className="text-center lg:text-left">
            <h1 className="text-balance text-4xl font-bold leading-[1.08] tracking-tighter text-heading sm:text-5xl lg:text-[3.1rem] xl:text-[3.4rem]">
              <span>{t.hero.titleLead}</span>
              <br />
              <span className="text-primary">{t.hero.titleAccent}</span>
            </h1>
            <p className="mx-auto mt-5 max-w-xl whitespace-pre-line text-balance text-base leading-relaxed text-muted-foreground sm:text-lg lg:mx-0">
              {t.hero.subtitle}
            </p>
            <div className="mt-7 flex flex-col justify-center gap-3 sm:flex-row lg:justify-start">
              <Button asChild size="lg" className="w-full sm:w-auto">
                <a
                  href={href}
                  target={external ? "_blank" : undefined}
                  rel={external ? "noopener noreferrer" : undefined}
                >
                  <Download className="mr-2 h-4 w-4" />
                  {t.hero.downloadCta}
                </a>
              </Button>
              <Button asChild variant="secondary" size="lg" className="w-full sm:w-auto">
                <a href="#features">
                  {t.hero.learnMore}
                  <ArrowRight className="ml-2 h-4 w-4" />
                </a>
              </Button>
            </div>
            <p className="mt-4 text-xs text-muted-foreground">
              {t.hero.meta}
              <span className="mx-1.5">·</span>
              <a href="#install" className="underline decoration-border underline-offset-4 hover:text-foreground">
                {t.hero.otherVersionsLabel}
              </a>
            </p>
          </div>

          <div className="mx-auto w-full max-w-2xl lg:max-w-none">
            <RealAppDemo demo="hero" order={["preview", "edit", "source"]} alt={t.hero.titleAccent} emphasis />
          </div>
        </div>
      </div>
    </section>
  );
}
