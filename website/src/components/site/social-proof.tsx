"use client";

import { Cpu, Gauge, Package, Search } from "lucide-react";
import { useSite } from "./site-provider";

const ICONS = [Gauge, Cpu, Search, Package];

export function SocialProof() {
  const { t } = useSite();
  return (
    <section id="stats" className="scroll-mt-16">
      <div className="mx-auto max-w-5xl px-4 pb-12 sm:px-6 md:pb-16">
        <div className="grid grid-cols-2 gap-6 md:grid-cols-4">
          {t.stats.items.map((item, index) => {
            const Icon = ICONS[index] ?? Gauge;
            return (
              <div key={item.label} className="text-center">
                <div className="inline-flex items-baseline gap-1.5 text-2xl font-bold tracking-tight text-heading md:text-3xl">
                  <Icon className="inline h-4 w-4 translate-y-[-2px] text-primary md:h-5 md:w-5" />
                  {item.value}
                </div>
                <div className="mt-1 text-sm text-muted-foreground">{item.label}</div>
              </div>
            );
          })}
        </div>
      </div>
    </section>
  );
}
