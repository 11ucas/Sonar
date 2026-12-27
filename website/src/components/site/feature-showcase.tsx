"use client";

import type { DemoName } from "./real-app-demo";
import type { StoryId } from "@/lib/i18n";
import { cn } from "@/lib/utils";
import { RealAppDemo } from "./real-app-demo";
import { useSite } from "./site-provider";

const CONFIG: Record<StoryId, { demo: DemoName; order: string[] }> = {
  connect: { demo: "connect", order: ["local", "ssh", "s3", "nas"] },
  preview: { demo: "preview", order: ["md", "code", "pdf", "excel", "image"] },
  quickjump: { demo: "quickjump", order: ["files", "content", "dirs"] },
  history: { demo: "history", order: ["list", "drawer"] },
  mcp: { demo: "mcp", order: ["permissions", "clients", "gateway", "audit"] },
  mount: { demo: "mount", order: ["off", "on"] },
};

const ORDER: StoryId[] = ["connect", "preview", "quickjump", "history", "mcp", "mount"];

export function FeatureShowcase() {
  const { t } = useSite();

  return (
    <section id="features" className="scroll-mt-16">
      {ORDER.map((id, index) => {
        const story = t.stories[id];
        const cfg = CONFIG[id];
        return (
          <div
            key={id}
            className={cn(
              "py-14 md:py-20",
              index % 2 === 1 && "bg-slate-50/80 dark:bg-slate-900/20",
            )}
          >
            <div className="mx-auto max-w-7xl px-4 sm:px-6">
              <div className="mx-auto mb-10 max-w-3xl text-center md:mb-12">
                <h2 className="text-balance text-3xl font-bold tracking-tighter text-heading md:text-4xl lg:text-[2.75rem]">
                  {story.title}
                </h2>
                <p className="mx-auto mt-4 max-w-2xl text-balance text-lg text-muted-foreground md:text-xl">
                  {story.description}
                </p>
              </div>
              <div className="mx-auto max-w-5xl">
                <RealAppDemo demo={cfg.demo} order={cfg.order} alt={story.title} />
              </div>
            </div>
          </div>
        );
      })}
    </section>
  );
}
