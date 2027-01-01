"use client";

import { BookOpen, Code2, Github, Layers, ShieldCheck, Sparkles, Zap } from "lucide-react";
import AnimationContainer from "@/components/global/animation-container";
import MaxWidthWrapper from "@/components/global/max-width-wrapper";
import { Button } from "@/components/ui/button";
import MagicBadge from "@/components/ui/magic-badge";
import MagicCard from "@/components/ui/magic-card";
import { GITHUB_URL, ISSUES_URL } from "@/lib/site";
import { useSite } from "./site-provider";

const CARD_ICONS = [Code2, ShieldCheck, Sparkles, Zap, Layers, BookOpen];

export function OpenSourceSection() {
  const { t, extra } = useSite();
  const section = extra.openSourceSection;

  return (
    <MaxWidthWrapper>
      <section id="open-source" className="scroll-mt-24 py-10 md:py-16">
        <AnimationContainer>
          <div className="mx-auto flex w-full max-w-xl flex-col items-center justify-center py-8 text-center">
            <MagicBadge title={section.badge} />
            <h2 className="mt-6 text-balance text-center font-heading text-3xl font-medium !leading-[1.1] text-foreground md:text-5xl">
              {t.openSourceSection.title}
            </h2>
            <p className="mt-4 text-center text-lg text-muted-foreground">
              {t.openSourceSection.subtitle}
            </p>
          </div>
        </AnimationContainer>

        <AnimationContainer delay={0.1}>
          <div className="grid grid-cols-1 gap-4 py-8 md:grid-cols-2 md:gap-6 lg:grid-cols-3">
            {section.cards.map((card, index) => {
              const Icon = CARD_ICONS[index] ?? Code2;
              return (
                <MagicCard key={card.title} className="h-full w-full max-w-none">
                  <div className="flex h-full flex-col items-start gap-3">
                    <div className="flex h-10 w-10 items-center justify-center rounded-lg border border-border/60 bg-background/60 text-violet-500 dark:text-violet-300">
                      <Icon className="h-5 w-5" />
                    </div>
                    <div>
                      <h3 className="font-heading text-lg font-medium text-foreground">
                        {card.title}
                      </h3>
                      <p className="mt-0.5 font-mono text-[11px] uppercase tracking-wide text-muted-foreground">
                        {card.meta}
                      </p>
                    </div>
                    <p className="text-sm leading-relaxed text-muted-foreground">
                      {card.description}
                    </p>
                  </div>
                </MagicCard>
              );
            })}
          </div>
        </AnimationContainer>

        <AnimationContainer delay={0.15}>
          <div className="flex flex-wrap items-center justify-center gap-3 pt-2">
            <Button asChild>
              <a href={GITHUB_URL} target="_blank" rel="noopener noreferrer">
                <Github className="mr-2 h-4 w-4" />
                {t.openSourceSection.primaryCta}
              </a>
            </Button>
            <Button asChild variant="outline">
              <a href={ISSUES_URL} target="_blank" rel="noopener noreferrer">
                {t.openSourceSection.secondaryCta}
              </a>
            </Button>
          </div>
        </AnimationContainer>
      </section>
    </MaxWidthWrapper>
  );
}
