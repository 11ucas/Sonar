"use client";

import MaxWidthWrapper from "@/components/global/max-width-wrapper";
import { showcaseByLang } from "@/lib/showcase";
import { useSite } from "../site-provider";
import { DevicesTopologySection } from "./devices-topology-section";
import { MoreDetailsSection } from "./more-details-section";
import { ObjectStorageSection } from "./object-storage-section";
import { PerformanceSection } from "./performance-section";
import { PreviewEditSection } from "./preview-edit-section";
import { QuickJumpSection } from "./quick-jump-section";
import { ScenariosSection } from "./scenarios-section";
import { SplitLayoutSection } from "./split-layout-section";

export function VerticalShowcase() {
  const { lang } = useSite();
  const nav = showcaseByLang[lang].sectionNav;

  return (
    <div id="features" className="scroll-mt-16">
      {/* Compact Anchor Pill Bar for Jumping Across the 7 Core Selling Points */}
      <div className="border-b border-border/50 bg-background/80 backdrop-blur-sm">
        <MaxWidthWrapper className="py-3.5">
          <nav
            aria-label="Core Features"
            className="flex items-center gap-2 overflow-x-auto scrollbar-hide md:justify-center"
          >
            {nav.map((item, idx) => (
              <a
                key={item.id}
                href={`#${item.id}`}
                className="inline-flex shrink-0 items-center gap-1.5 rounded-full border border-border/70 bg-card px-3 py-1.5 text-xs font-medium text-muted-foreground transition-colors hover:border-foreground/30 hover:text-foreground"
              >
                <span className="font-mono text-[10px] text-violet-500 dark:text-violet-400">
                  0{idx + 1}
                </span>
                <span>{item.label}</span>
              </a>
            ))}
          </nav>
        </MaxWidthWrapper>
      </div>

      <PerformanceSection />
      <DevicesTopologySection />
      <ScenariosSection />
      <ObjectStorageSection />
      <SplitLayoutSection />
      <PreviewEditSection />
      <QuickJumpSection />
      <MoreDetailsSection />
    </div>
  );
}
