"use client";

import { Download, Search, Server } from "lucide-react";
import AnimationContainer from "@/components/global/animation-container";
import MaxWidthWrapper from "@/components/global/max-width-wrapper";
import MagicBadge from "@/components/ui/magic-badge";
import MagicCard from "@/components/ui/magic-card";
import { useSite } from "./site-provider";

const STEP_ICONS = [Download, Server, Search];

export function ProcessSection() {
  const { extra } = useSite();
  const section = extra.processSection;

  return (
    <MaxWidthWrapper className="py-10 md:py-16">
      <AnimationContainer>
        <div className="mx-auto flex w-full max-w-2xl flex-col items-center justify-center py-8 text-center">
          <MagicBadge title={section.badge} />
          <h2 className="mt-6 text-balance text-center font-heading text-3xl font-medium !leading-[1.1] text-foreground md:text-5xl">
            {section.title}
          </h2>
          <p className="mt-4 text-center text-lg text-muted-foreground">{section.subtitle}</p>
        </div>
      </AnimationContainer>

      <div className="grid w-full grid-cols-1 gap-4 py-8 md:grid-cols-2 md:gap-8 lg:grid-cols-3">
        {section.steps.map((step, index) => {
          const Icon = STEP_ICONS[index] ?? Search;
          return (
            <AnimationContainer delay={0.1 * index} key={step.title} className="h-full">
              <MagicCard className="relative h-full w-full max-w-none md:py-8">
                <span className="absolute right-6 top-6 flex h-11 w-11 items-center justify-center rounded-full border-2 border-border font-heading text-xl font-medium text-foreground">
                  {index + 1}
                </span>
                <div className="flex h-full flex-col items-start">
                  <Icon strokeWidth={1.5} className="h-10 w-10 text-foreground" />
                  <h3 className="mt-6 font-heading text-lg font-medium text-foreground">
                    {step.title}
                  </h3>
                  <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
                    {step.description}
                  </p>
                </div>
              </MagicCard>
            </AnimationContainer>
          );
        })}
      </div>
    </MaxWidthWrapper>
  );
}
