"use client";

import { Cloud, Code2, Cpu, Network, QrCode, Zap } from "lucide-react";
import AnimationContainer from "@/components/global/animation-container";
import MaxWidthWrapper from "@/components/global/max-width-wrapper";
import { PlatformIcon } from "./platform-icon";
import { useSite } from "./site-provider";

const TRUST_LUCIDE = [null, null, null, Zap, Code2, Network, QrCode, Cloud] as const;
const TRUST_OS = ["windows", "macos", "linux"] as const;

export function TrustStrip() {
  const { t } = useSite();

  return (
    <section className="border-y border-border/50 bg-muted/10">
      <MaxWidthWrapper>
        <AnimationContainer delay={0.3}>
          <div className="py-12 md:py-16">
            <h2 className="mx-auto max-w-4xl text-balance text-center font-heading text-xs font-medium uppercase leading-relaxed tracking-[0.12em] text-muted-foreground md:text-sm">
              {t.trustStrip.title}
            </h2>
            <ul className="mx-auto mt-8 grid max-w-5xl grid-cols-1 gap-x-6 gap-y-5 sm:grid-cols-2 md:grid-cols-4 md:gap-y-7">
              {t.trustStrip.items.map((item, index) => {
                const Icon = TRUST_LUCIDE[index] ?? Cloud;
                return (
                  <li key={item.label} className="flex items-start gap-3">
                    <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border border-border/60 bg-background text-muted-foreground">
                      {index < 3 ? (
                        <PlatformIcon
                          os={TRUST_OS[index]}
                          className="h-4 w-4"
                        />
                      ) : (
                        <Icon className="h-4 w-4" />
                      )}
                    </span>
                    <div className="min-w-0">
                      <div className="text-sm font-medium text-foreground">{item.label}</div>
                      <div className="mt-0.5 font-mono text-[11px] leading-snug text-muted-foreground">
                        {item.sub}
                      </div>
                    </div>
                  </li>
                );
              })}
            </ul>
          </div>
        </AnimationContainer>
      </MaxWidthWrapper>
    </section>
  );
}
