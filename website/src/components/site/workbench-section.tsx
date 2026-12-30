"use client";

import Link from "next/link";
import { ArrowRight } from "lucide-react";
import { homeCopyByLang } from "@/lib/home";
import { assetPath } from "@/lib/utils";
import { SectionHeader, SiteContainer } from "./architectural";
import { MediaStage } from "./engineering-frame";
import { useSite } from "./site-provider";

export function WorkbenchSection() {
  const { lang, t } = useSite();
  const copy = homeCopyByLang[lang].workbench;

  return (
    <section id="workbench" className="scroll-mt-20 border-t border-border/70 py-20 sm:py-28 lg:py-32">
      <SiteContainer>
        <SectionHeader
          eyebrow={copy.eyebrow}
          title={copy.title}
          description={copy.description}
        />

        <div className="mt-9">
          <div className="mono-label mb-3 text-muted-foreground">{copy.gridLabel}</div>
          <div className="grid border-l border-t border-border/70 md:grid-cols-2 lg:grid-cols-3">
            {copy.items.map((item) => (
              <article
                key={item.code}
                className="flex min-h-[196px] flex-col border-b border-r border-border/70 bg-card/15 p-5 sm:p-6"
              >
                <div className="flex items-center justify-between gap-3">
                  <span className="font-mono text-[10px] text-muted-foreground/70">
                    {item.code}
                  </span>
                  <span className="font-mono text-[9px] uppercase tracking-[0.08em] text-muted-foreground/70">
                    {item.meta}
                  </span>
                </div>
                <h3 className="mt-5 text-lg font-semibold tracking-[-0.025em]">{item.title}</h3>
                <p className="mt-2 text-sm leading-6 text-muted-foreground">{item.description}</p>
              </article>
            ))}
          </div>
        </div>

        <div
          id="native"
          className="mt-16 scroll-mt-24 border-t border-border/70 pt-14 sm:mt-24 sm:pt-20"
        >
          <div className="grid gap-10 lg:grid-cols-[0.76fr_1.24fr] lg:items-start lg:gap-12">
            <div>
              <div className="mono-label text-muted-foreground">{copy.nativeEyebrow}</div>
              <h3 className="mt-4 text-balance text-3xl font-semibold leading-[1.04] tracking-[-0.045em] sm:text-[2.5rem]">
                {copy.nativeTitle}
              </h3>
              <p className="mt-4 max-w-lg text-sm leading-6 text-muted-foreground">
                {copy.nativeDescription}
              </p>

              <div className="mt-7 grid grid-cols-2 border-l border-t border-border/70">
                {copy.headline.map((item) => (
                  <div key={item.label} className="border-b border-r border-border/70 p-4">
                    <div className="font-mono text-2xl tracking-[-0.05em] text-foreground">
                      {item.value}
                    </div>
                    <div className="mt-1 text-[11px] text-muted-foreground">{item.label}</div>
                  </div>
                ))}
              </div>

              <Link
                href={assetPath("/features/")}
                className="mt-6 inline-flex items-center gap-1.5 text-sm font-medium underline decoration-border underline-offset-4 transition-colors hover:decoration-foreground"
              >
                {t.nav.allFeatures}
                <ArrowRight className="h-3.5 w-3.5" />
              </Link>
            </div>

            <MediaStage slot="home-native-benchmarks" className="min-w-0">
              <div className="flex flex-col gap-1 border-b border-border/70 px-4 py-4 sm:flex-row sm:items-center sm:justify-between sm:px-5">
                <span className="text-sm font-medium">{copy.tableLabel}</span>
                <span className="text-[11px] text-muted-foreground">{copy.tableContext}</span>
              </div>
              <div className="overflow-x-auto">
                <table className="w-full min-w-[560px] border-collapse text-left">
                  <thead>
                    <tr className="border-b border-border/70 font-mono text-[9px] uppercase tracking-[0.1em] text-muted-foreground">
                      <th className="px-4 py-3 font-medium sm:px-5">Metric</th>
                      <th className="px-3 py-3 text-right font-medium">macOS arm64</th>
                      <th className="px-3 py-3 text-right font-medium">Linux arm64</th>
                      <th className="px-4 py-3 text-right font-medium sm:px-5">
                        Windows arm64
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {copy.tableRows.map((row) => (
                      <tr key={row.metric} className="border-b border-border/60 last:border-b-0">
                        <td className="px-4 py-3 text-xs text-foreground/85 sm:px-5">
                          {row.metric}
                        </td>
                        <td className="px-3 py-3 text-right font-mono text-[11px] text-foreground">
                          {row.macos}
                        </td>
                        <td className="px-3 py-3 text-right font-mono text-[11px] text-muted-foreground">
                          {row.linux}
                        </td>
                        <td className="px-4 py-3 text-right font-mono text-[11px] text-muted-foreground sm:px-5">
                          {row.windows}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              <p className="border-t border-border/70 px-4 py-3 text-[11px] leading-5 text-muted-foreground sm:px-5">
                {copy.tableNote}
              </p>
            </MediaStage>
          </div>
        </div>
      </SiteContainer>
    </section>
  );
}
