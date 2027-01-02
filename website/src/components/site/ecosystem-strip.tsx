"use client";

import { homeCopyByLang } from "@/lib/home";
import { SiteContainer } from "./architectural";
import { useSite } from "./site-provider";

export function EcosystemStrip() {
  const { lang } = useSite();
  const copy = homeCopyByLang[lang].ecosystem;
  const items = [...copy.items, ...copy.items];

  return (
    <section
      aria-label={copy.label}
      className="relative overflow-hidden border-b border-border/70 bg-background"
    >
      <div className="border-b border-border/60">
        <SiteContainer className="flex flex-col gap-2 py-4 md:flex-row md:items-center md:justify-between md:gap-8">
          <span className="mono-label shrink-0 text-foreground/90">{copy.label}</span>
          <p className="max-w-4xl text-[11px] leading-5 text-muted-foreground">{copy.note}</p>
        </SiteContainer>
      </div>
      <div className="mask-fade-x relative flex overflow-hidden py-3">
        <div className="flex w-max shrink-0 animate-marquee items-center">
          {items.map((item, index) => (
            <div
              key={`${item.code}-${index}`}
              className="flex items-center border-r border-border/60 px-5 py-1"
            >
              <span className="font-mono text-[10px] uppercase tracking-[0.16em] text-muted-foreground/70">
                {item.code}
              </span>
              <span className="ml-3 whitespace-nowrap text-xs text-foreground/90">{item.label}</span>
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}
