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
        className="pointer-events-none absolute inset-x-0 top-0 -z-10 h-[480px] bg-[radial-gradient(60%_60%_at_50%_0%,rgba(1,97,239,0.10),transparent_72%)] dark:bg-[radial-gradient(60%_60%_at_50%_0%,rgba(1,97,239,0.18),transparent_72%)]"
      />
      <div className="mx-auto max-w-7xl px-4 sm:px-6">
        <div className="mx-auto max-w-4xl pb-10 pt-14 text-center md:pb-14 md:pt-20">
          <h1 className="text-balance text-4xl font-bold leading-[1.08] tracking-tighter text-heading sm:text-5xl md:text-6xl lg:text-[4.25rem]">
            <span>{t.hero.titleLead}</span>
            <br />
            <span className="text-primary">{t.hero.titleAccent}</span>
          </h1>
          <p className="mx-auto mt-6 max-w-2xl text-balance text-lg leading-relaxed text-muted-foreground md:text-xl">
            {t.hero.subtitle}
          </p>
          <div className="mx-auto mt-8 flex max-w-md flex-col justify-center gap-3 sm:max-w-none sm:flex-row">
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
        <div className="mx-auto max-w-5xl pb-14 md:pb-20">
          <RealAppDemo demo="hero" order={["preview", "edit", "source"]} alt={t.hero.titleAccent} />
        </div>
      </div>
    </section>
  );
}
