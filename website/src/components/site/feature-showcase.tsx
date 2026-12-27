"use client";

import {
  Archive,
  ArrowUpDown,
  BadgeCheck,
  GitCompare,
  KeyRound,
  Layers,
  PlayCircle,
  RefreshCw,
  Smartphone,
  Sparkles,
  Tags,
  Terminal,
  type LucideIcon,
} from "lucide-react";
import { capabilitiesByLang } from "@/lib/capabilities";
import type { StoryId } from "@/lib/i18n";
import { assetPath, cn } from "@/lib/utils";
import type { DemoName } from "./real-app-demo";
import { RealAppDemo } from "./real-app-demo";
import { useSite } from "./site-provider";

interface BentoTile {
  id: StoryId;
  demo: DemoName;
  order: string[];
  span: string;
}

const TILES: BentoTile[] = [
  { id: "preview", demo: "preview", order: ["md", "code", "pdf", "excel", "image"], span: "md:col-span-7" },
  { id: "quickjump", demo: "quickjump", order: ["files", "content", "dirs"], span: "md:col-span-5" },
  { id: "connect", demo: "connect", order: ["local", "ssh", "s3", "nas"], span: "md:col-span-5" },
  { id: "mcp", demo: "mcp", order: ["permissions", "clients", "gateway", "audit"], span: "md:col-span-7" },
  { id: "split", demo: "split", order: ["tabs", "split"], span: "md:col-span-4" },
  { id: "staging", demo: "staging", order: ["items", "selected"], span: "md:col-span-4" },
  { id: "devmode", demo: "devmode", order: ["sidebar", "changes"], span: "md:col-span-4" },
  { id: "history", demo: "history", order: ["list", "drawer"], span: "md:col-span-6" },
  { id: "mount", demo: "mount", order: ["off", "on"], span: "md:col-span-6" },
];

const CAPABILITY_ICONS: Record<string, LucideIcon> = {
  layers: Layers,
  terminal: Terminal,
  refresh: RefreshCw,
  tags: Tags,
  compare: GitCompare,
  arrows: ArrowUpDown,
  key: KeyRound,
  sparkles: Sparkles,
  archive: Archive,
  play: PlayCircle,
  badge: BadgeCheck,
  phone: Smartphone,
};

export function FeatureShowcase() {
  const { lang, t } = useSite();
  const capabilities = capabilitiesByLang[lang];

  return (
    <section id="features" className="scroll-mt-16 py-6 md:py-10">
      <div className="mx-auto max-w-7xl px-4 sm:px-6">
        <div className="mx-auto mb-8 max-w-2xl text-center md:mb-10">
          <h2 className="text-balance text-3xl font-bold tracking-tighter text-heading md:text-4xl">
            {t.bento.title}
          </h2>
          <p className="mt-3 text-balance text-base text-muted-foreground md:text-lg">
            {t.bento.subtitle}
          </p>
        </div>

        <div className="grid gap-4 md:grid-cols-12">
          {TILES.map((tile) => {
            const story = t.stories[tile.id];
            return (
              <article
                key={tile.id}
                className={cn(
                  "flex h-full flex-col rounded-2xl border border-border bg-card p-4 sm:p-5",
                  tile.span,
                )}
              >
                <div className="mb-4 px-1">
                  <h3 className="text-balance text-xl font-bold tracking-tight text-heading sm:text-[1.4rem]">
                    {story.title}
                  </h3>
                  <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
                    {story.description}
                  </p>
                </div>
                <div className="mt-auto">
                  <RealAppDemo demo={tile.demo} order={tile.order} alt={story.title} showHint={false} />
                </div>
              </article>
            );
          })}
        </div>

        <div className="mt-14 md:mt-16">
          <div className="mx-auto mb-6 max-w-2xl text-center">
            <h2 className="text-2xl font-bold tracking-tighter text-heading md:text-3xl">
              {t.more.title}
            </h2>
            <p className="mt-2 text-sm text-muted-foreground md:text-base">
              {t.more.subtitle}
            </p>
          </div>
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            {capabilities.map((item) => {
              const Icon = CAPABILITY_ICONS[item.icon] ?? Sparkles;
              return (
                <a
                  key={item.id}
                  href={assetPath(item.href)}
                  className="group flex items-start gap-3 rounded-xl border border-border/80 bg-card p-4 transition-colors hover:border-primary/40 hover:bg-accent/60"
                >
                  <span className="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary transition-colors group-hover:bg-primary group-hover:text-primary-foreground">
                    <Icon className="h-4 w-4" />
                  </span>
                  <span className="min-w-0">
                    <span className="block text-sm font-semibold text-heading">{item.title}</span>
                    <span className="mt-1 block text-xs leading-relaxed text-muted-foreground">
                      {item.description}
                    </span>
                  </span>
                </a>
              );
            })}
          </div>
        </div>
      </div>
    </section>
  );
}
