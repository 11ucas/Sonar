"use client";

import {
  GitBranch,
  Layers,
  Laptop,
  RefreshCw,
  Tags,
  Terminal,
  type LucideIcon,
} from "lucide-react";
import { showcaseByLang } from "@/lib/showcase";
import { useSite } from "../site-provider";
import { SectionFrame } from "./section-frame";

const CRAFT_ICONS: Record<string, LucideIcon> = {
  "dev-mode": GitBranch,
  "sonar-space": Layers,
  "sonar-sync": RefreshCw,
  "finder-wechat": Tags,
  "os-integration": Laptop,
  "cli-plugins": Terminal,
};

export function MoreDetailsSection() {
  const { lang } = useSite();
  const data = showcaseByLang[lang].craftDetails;

  return (
    <SectionFrame
      id="more-details"
      eyebrow={data.eyebrow}
      title={data.title}
      subtitle={data.subtitle}
      tinted
    >
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
        {data.items.map((item) => {
          const Icon = CRAFT_ICONS[item.id] ?? Layers;
          return (
            <article
              key={item.id}
              className="group flex flex-col justify-between rounded-2xl border border-border/80 bg-card p-6 transition-colors hover:border-border hover:bg-muted/25"
            >
              <div>
                <div className="flex items-center justify-between gap-3">
                  <span className="flex h-10 w-10 items-center justify-center rounded-xl border border-border/80 bg-background text-violet-500 dark:text-violet-400">
                    <Icon className="h-5 w-5" />
                  </span>
                  <span className="rounded-full border border-border/70 bg-muted/40 px-2.5 py-0.5 font-mono text-[10px] text-muted-foreground">
                    {item.tag}
                  </span>
                </div>
                <h3 className="mt-4 font-heading text-lg font-semibold text-foreground">
                  {item.title}
                </h3>
                <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
                  {item.description}
                </p>
              </div>
            </article>
          );
        })}
      </div>
    </SectionFrame>
  );
}
