"use client";

import {
  Eye,
  Gauge,
  GitBranch,
  Layers,
  Monitor,
  Search as SearchIcon,
  Server,
  Tags,
  type LucideIcon,
} from "lucide-react";
import AnimationContainer from "@/components/global/animation-container";
import MaxWidthWrapper from "@/components/global/max-width-wrapper";
import { BentoCard, BentoGrid } from "@/components/ui/bento-grid";
import MagicBadge from "@/components/ui/magic-badge";
import { AutoMedia } from "./media";
import { useSite } from "./site-provider";

const FEATURE_ICONS: Record<string, LucideIcon> = {
  platforms: Monitor,
  search: SearchIcon,
  preview: Eye,
  devices: Server,
  git: GitBranch,
  space: Layers,
  tags: Tags,
  performance: Gauge,
};

const FEATURE_SPANS: Record<string, string> = {
  platforms: "col-span-3 lg:col-span-1",
  search: "col-span-3 lg:col-span-2",
  preview: "col-span-3 lg:col-span-2",
  devices: "col-span-3 lg:col-span-1",
  git: "col-span-3 lg:col-span-1",
  space: "col-span-3 lg:col-span-1",
  tags: "col-span-3 lg:col-span-1",
  performance: "col-span-3",
};

export function FeatureBento() {
  const { t, extra, assets, openLightbox } = useSite();

  return (
    <MaxWidthWrapper>
      <section id="features" className="scroll-mt-24 pt-10 md:pt-16">
        <AnimationContainer>
          <div className="mx-auto flex w-full max-w-2xl flex-col items-center justify-center py-8 text-center">
            <MagicBadge title={extra.featuresSection.badge} />
            <h2 className="mt-6 text-balance text-center font-heading text-3xl font-medium !leading-[1.1] text-foreground md:text-5xl">
              {t.featuresSection.title}
            </h2>
            <p className="mt-4 text-center text-lg text-muted-foreground">
              {t.featuresSection.subtitle}
            </p>
          </div>
        </AnimationContainer>

        <AnimationContainer delay={0.1}>
          <BentoGrid className="py-8">
            {t.featuresSection.items.map((item) => {
              const Icon = FEATURE_ICONS[item.id] ?? Layers;
              const meta = extra.featuresSection.cardMeta[item.id];
              const description = meta?.summary ?? item.description;
              const chips = item.chips ?? meta?.chips;

              if (item.id === "performance") {
                return (
                  <article
                    key={item.id}
                    id={item.id}
                    className="group relative col-span-3 scroll-mt-24 overflow-hidden rounded-xl border border-border/60 bg-card p-6 shadow-[0_-20px_80px_-20px_#00000014_inset] md:p-8 dark:shadow-[0_-20px_80px_-20px_#ffffff1f_inset]"
                  >
                    <div className="pointer-events-none absolute inset-0">
                      <div className="absolute -right-24 -top-24 h-72 w-72 rounded-full bg-violet-500/20 blur-3xl" />
                      <div className="absolute inset-0 bg-[linear-gradient(to_right,rgba(120,120,120,0.14)_1px,transparent_1px),linear-gradient(to_bottom,rgba(120,120,120,0.14)_1px,transparent_1px)] bg-[size:2.5rem_2.5rem] [mask-image:radial-gradient(ellipse_at_top_right,black,transparent_70%)]" />
                    </div>
                    <div className="relative z-10 flex flex-col gap-6">
                      <div className="flex max-w-3xl flex-col gap-2">
                        <div className="flex items-center gap-2 font-mono text-[11px] uppercase tracking-[0.18em] text-muted-foreground">
                          <Icon className="h-4 w-4 text-violet-500 dark:text-violet-300" />
                          <span>{item.eyebrow}</span>
                        </div>
                        <h3 className="font-heading text-xl font-semibold text-foreground md:text-2xl">
                          {item.title}
                        </h3>
                        <p className="max-w-2xl text-sm leading-relaxed text-muted-foreground">
                          {description}
                        </p>
                      </div>
                      {item.metrics && (
                        <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
                          {item.metrics.map((metric) => (
                            <div
                              key={metric.label}
                              className="rounded-lg border border-border/60 bg-background/60 p-4 backdrop-blur-sm"
                            >
                              <div className="whitespace-nowrap font-mono text-lg font-semibold text-foreground md:text-xl xl:text-2xl">
                                {metric.value}
                              </div>
                              <div className="mt-1.5 text-xs leading-snug text-muted-foreground">
                                {metric.label}
                              </div>
                            </div>
                          ))}
                        </div>
                      )}
                      {item.footnote && (
                        <p className="text-[11px] leading-relaxed text-muted-foreground/80">
                          {item.footnote}
                        </p>
                      )}
                    </div>
                  </article>
                );
              }

              const media = item.media?.[0];
              const mediaAsset = media ? assets[media.asset] : null;

              return (
                <BentoCard
                  key={item.id}
                  id={item.id}
                  name={item.title}
                  description={description}
                  eyebrow={item.eyebrow}
                  icon={Icon}
                  chips={chips}
                  className={FEATURE_SPANS[item.id] ?? "col-span-3"}
                  clickLabel={media ? `${item.title} — ${t.hero.zoomHint}` : item.title}
                  onClick={
                    media && mediaAsset
                      ? () => openLightbox(mediaAsset, media.alt)
                      : undefined
                  }
                  background={
                    mediaAsset ? (
                      <>
                        <AutoMedia
                          media={mediaAsset}
                          alt={media?.alt ?? item.title}
                          lazy
                          className="absolute inset-0 h-full w-full object-cover object-top opacity-80 dark:opacity-70"
                        />
                        <div className="absolute inset-0 bg-gradient-to-t from-card via-card/90 to-card/5" />
                      </>
                    ) : (
                      <div className="absolute inset-0 bg-gradient-to-br from-violet-500/15 via-transparent to-fuchsia-500/10" />
                    )
                  }
                />
              );
            })}
          </BentoGrid>
        </AnimationContainer>
      </section>
    </MaxWidthWrapper>
  );
}
