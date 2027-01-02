"use client";

import { useState } from "react";
import { Cloud, Radio, Server } from "lucide-react";
import { homeCopyByLang } from "@/lib/home";
import { cn } from "@/lib/utils";
import { SectionHeader, SiteContainer } from "./architectural";
import { MediaStage } from "./engineering-frame";
import { useSite } from "./site-provider";

const NODE_ICONS = {
  remote: Server,
  storage: Cloud,
  connect: Radio,
} as const;

export function AccessSection() {
  const { lang } = useSite();
  const copy = homeCopyByLang[lang].access;
  const [activeId, setActiveId] = useState<(typeof copy.nodes)[number]["id"]>("remote");
  const active = copy.nodes.find((node) => node.id === activeId) ?? copy.nodes[0];

  return (
    <section id="access" className="scroll-mt-20 border-t border-border/70 py-20 sm:py-28 lg:py-32">
      <SiteContainer>
        <SectionHeader
          eyebrow={copy.eyebrow}
          title={copy.title}
          description={copy.description}
        />

        <MediaStage slot="home-access-topology" className="mt-10 p-4 sm:p-6 lg:p-8">
          <div className="flex items-center justify-between gap-3">
            <span className="mono-label text-muted-foreground">{copy.topologyLabel}</span>
            <span className="hidden font-mono text-[10px] text-muted-foreground sm:inline">
              LOCAL ↔ PROVIDER
            </span>
          </div>

          <div className="relative mt-5 grid gap-2.5 md:grid-cols-3">
            <div
              aria-hidden="true"
              className="pointer-events-none absolute left-[16%] right-[16%] top-1/2 hidden h-px bg-border md:block"
            />
            {copy.nodes.map((node) => {
              const Icon = NODE_ICONS[node.id];
              const selected = node.id === active.id;
              return (
                <button
                  key={node.id}
                  type="button"
                  aria-pressed={selected}
                  onClick={() => setActiveId(node.id)}
                  className={cn(
                    "relative z-10 rounded-xl border p-4 text-left transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                    selected
                      ? "border-foreground bg-foreground text-background"
                      : "border-border/80 bg-card/90 text-foreground hover:border-foreground/40",
                  )}
                >
                  <span className="flex items-center justify-between gap-3">
                    <span className="flex items-center gap-2 text-sm font-medium">
                      <Icon className="h-4 w-4" />
                      {node.label}
                    </span>
                    <span
                      className={cn(
                        "h-2 w-2 rounded-full",
                        selected ? "bg-background" : "bg-foreground/35",
                      )}
                    />
                  </span>
                  <span
                    className={cn(
                      "mt-2 block font-mono text-[9px] uppercase tracking-[0.1em]",
                      selected ? "text-background/65" : "text-muted-foreground",
                    )}
                  >
                    {node.meta}
                  </span>
                </button>
              );
            })}
          </div>

          <div className="flex flex-col items-center py-4" aria-hidden="true">
            <span className="h-5 w-px bg-border" />
            <span className="rounded-full border border-border/80 bg-background px-3 py-1 font-mono text-[9px] uppercase tracking-[0.12em] text-muted-foreground">
              Sonar · one host model
            </span>
            <span className="h-5 w-px bg-border" />
          </div>

          <div className="grid gap-6 rounded-xl border border-border/70 bg-background/50 p-5 sm:p-6 lg:grid-cols-[0.86fr_1.14fr] lg:gap-10">
            <div>
              <div className="flex items-baseline justify-between gap-4">
                <span className="mono-label text-muted-foreground">{active.label}</span>
                <span className="font-mono text-[10px] text-muted-foreground">
                  {active.statValue}
                </span>
              </div>
              <h3 className="mt-4 text-balance text-2xl font-semibold leading-[1.12] tracking-[-0.035em] sm:text-[1.75rem]">
                {active.title}
              </h3>
              <p className="mt-3 text-sm leading-6 text-muted-foreground">{active.description}</p>
              <div className="mt-5 font-mono text-[10px] uppercase tracking-[0.1em] text-muted-foreground">
                {active.statLabel}
              </div>
            </div>

            <div className="border-t border-border/70 pt-5 lg:border-l lg:border-t-0 lg:pl-8 lg:pt-0">
              <div className="grid gap-3">
                {active.points.map((point, index) => (
                  <div
                    key={point}
                    className="flex gap-3 border-b border-border/60 pb-3 text-sm leading-6 last:border-b-0 last:pb-0"
                  >
                    <span className="font-mono text-[10px] text-muted-foreground/70">
                      0{index + 1}
                    </span>
                    <span className="text-foreground/85">{point}</span>
                  </div>
                ))}
              </div>
            </div>
          </div>
        </MediaStage>

        <div className="mt-10 grid gap-8 border-t border-border/70 pt-8 md:grid-cols-3 md:gap-10">
          {copy.columns.map((column, index) => (
            <div key={column.title}>
              <span className="font-mono text-[10px] text-muted-foreground/70">
                0{index + 1}
              </span>
              <h3 className="mt-3 text-lg font-semibold tracking-[-0.02em]">{column.title}</h3>
              <p className="mt-2 text-sm leading-6 text-muted-foreground">{column.description}</p>
            </div>
          ))}
        </div>
      </SiteContainer>
    </section>
  );
}
