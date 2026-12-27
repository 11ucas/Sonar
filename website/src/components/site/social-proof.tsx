"use client";

import { Cpu, Gauge, Package, Search } from "lucide-react";
import { useSite } from "./site-provider";

const ICONS = [Gauge, Cpu, Search, Package];

export function SocialProof() {
  const { t } = useSite();
  return (
    <section id="stats" className="scroll-mt-16">
      <div className="mx-auto max-w-7xl px-4 sm:px-6">
        <div className="grid grid-cols-2 gap-x-6 gap-y-4 border-y border-border/70 py-6 md:grid-cols-4">
          {t.stats.items.map((item, index) => {
            const Icon = ICONS[index] ?? Gauge;
            return (
              <div key={item.label} className="flex items-center justify-center gap-3 text-center md:justify-start">
                <Icon className="h-5 w-5 shrink-0 text-primary" />
                <div className="text-left">
                  <div className="text-xl font-bold tracking-tight text-heading md:text-2xl">
                    {item.value}
                  </div>
                  <div className="text-xs text-muted-foreground md:text-sm">{item.label}</div>
                </div>
              </div>
            );
          })}
        </div>
      </div>
    </section>
  );
}
