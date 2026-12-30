"use client";

import Link from "next/link";
import { ArrowRight, ArrowUpRight } from "lucide-react";
import { homeCopyByLang } from "@/lib/home";
import { PERF_DOCS_URL } from "@/lib/site";
import { assetPath } from "@/lib/utils";
import { SectionFrame, SectionHeader } from "./architectural";
import { useSite } from "./site-provider";

export function WorkbenchSection() {
  const { lang } = useSite();
  const copy = homeCopyByLang[lang].workbench;

  return (
    <SectionFrame id="workbench">
      <SectionHeader
        eyebrow={copy.eyebrow}
        title={copy.title}
        description={copy.description}
      />

      <div className="mt-12 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {copy.cards.map((card) => (
          <Link
            key={card.title}
            href={assetPath(card.href)}
            className="group flex flex-col rounded-xl border border-border/60 bg-card/40 p-6 transition-colors hover:border-foreground/30 hover:bg-card/80"
          >
            <div className="flex items-center justify-between gap-3">
              <span className="font-mono text-[10px] uppercase tracking-[0.12em] text-muted-foreground">
                {card.tag}
              </span>
              <ArrowUpRight className="h-4 w-4 text-muted-foreground/70 transition-transform group-hover:-translate-y-0.5 group-hover:translate-x-0.5 group-hover:text-foreground" />
            </div>
            <h3 className="mt-4 text-lg font-semibold tracking-[-0.025em] text-foreground">
              {card.title}
            </h3>
            <p className="mt-2 text-sm leading-6 text-muted-foreground">{card.description}</p>
          </Link>
        ))}
      </div>

      <div id="native" className="mt-20 scroll-mt-24 border-t border-border/50 pt-16">
        <div className="flex flex-col gap-4 md:flex-row md:items-end md:justify-between">
          <div>
            <div className="mono-label text-muted-foreground">{copy.perfEyebrow}</div>
            <h3 className="mt-3 text-2xl font-semibold tracking-[-0.035em] text-foreground sm:text-3xl">
              {copy.perfTitle}
            </h3>
            <p className="mt-2 max-w-2xl text-sm leading-6 text-muted-foreground">
              {copy.perfSubtitle}
            </p>
          </div>
          <a
            href={PERF_DOCS_URL}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex shrink-0 items-center gap-1.5 text-sm font-medium text-foreground transition-opacity hover:opacity-80"
          >
            <span>{copy.perfCta}</span>
            <ArrowRight className="h-3.5 w-3.5" />
          </a>
        </div>

        <div className="mt-8 overflow-hidden rounded-xl border border-border/60 bg-card/40">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[600px] border-collapse text-left">
              <thead>
                <tr className="border-b border-border/60 bg-muted/20">
                  <th
                    scope="col"
                    className="px-5 py-3.5 font-mono text-[10px] font-normal uppercase tracking-[0.12em] text-muted-foreground"
                  >
                    Metric
                  </th>
                  {copy.perfColumns.map((column) => (
                    <th
                      key={column}
                      scope="col"
                      className="px-5 py-3.5 text-right font-mono text-[10px] font-normal uppercase tracking-[0.1em] text-muted-foreground"
                    >
                      {column}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody className="divide-y divide-border/50">
                {copy.perfRows.map((row) => (
                  <tr key={row.metric}>
                    <th scope="row" className="px-5 py-3.5 text-sm font-normal text-foreground">
                      {row.metric}
                    </th>
                    <td className="px-5 py-3.5 text-right font-mono text-xs text-foreground/90">
                      {row.macos}
                    </td>
                    <td className="px-5 py-3.5 text-right font-mono text-xs text-foreground/90">
                      {row.linux}
                    </td>
                    <td className="px-5 py-3.5 text-right font-mono text-xs text-foreground/90">
                      {row.windows}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border/60 bg-muted/15 px-5 py-3 font-mono text-[10px] text-muted-foreground">
            <span>{copy.perfEnvironment}</span>
            <Link
              href={assetPath("/features/")}
              className="inline-flex items-center gap-1.5 text-foreground transition-opacity hover:opacity-80"
            >
              <span>{copy.manualCta}</span>
              <ArrowRight className="h-3 w-3" />
            </Link>
          </div>
        </div>
      </div>
    </SectionFrame>
  );
}
