"use client";

import Link from "next/link";
import { ArrowRight, ArrowUpRight } from "lucide-react";
import { homeCopyByLang } from "@/lib/home";
import { assetPath } from "@/lib/utils";
import { CrossTick, SectionFrame, SectionHeader } from "./architectural";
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

      <div className="pt-8">
        <div className="grid border-l border-t border-border/70 md:grid-cols-2">
          {copy.cells.map((cell) => (
            <Link
              key={cell.code}
              href={assetPath(cell.href)}
              className="group flex min-h-[300px] flex-col border-b border-r border-border/70 bg-card/20 p-5 transition-colors hover:bg-muted/35 sm:p-7"
            >
              <div className="flex items-center justify-between gap-3">
                <span className="flex h-7 w-7 items-center justify-center border border-border bg-background font-mono text-[10px] text-foreground">
                  {cell.code}
                </span>
                <span className="mono-label text-muted-foreground">{cell.label}</span>
                <ArrowUpRight className="ml-auto h-4 w-4 text-muted-foreground transition-transform group-hover:-translate-y-0.5 group-hover:translate-x-0.5 group-hover:text-foreground" />
              </div>
              <h3 className="mt-6 max-w-md text-balance text-xl font-semibold leading-[1.18] tracking-[-0.03em] text-foreground sm:text-2xl">
                {cell.title}
              </h3>
              <p className="mt-3 max-w-xl text-sm leading-6 text-muted-foreground">
                {cell.description}
              </p>
              <ul className="mt-5 space-y-2.5">
                {cell.bullets.map((bullet) => (
                  <li
                    key={bullet}
                    className="flex items-start gap-2.5 text-xs leading-5 text-foreground/80 sm:text-[13px]"
                  >
                    <CrossTick className="mt-[4px] shrink-0 text-foreground/55" />
                    <span>{bullet}</span>
                  </li>
                ))}
              </ul>
              <div className="mt-auto flex items-center gap-1.5 pt-6 font-mono text-[10px] uppercase tracking-[0.12em] text-muted-foreground group-hover:text-foreground">
                <span>{copy.openLabel}</span>
                <ArrowRight className="h-3.5 w-3.5" />
              </div>
            </Link>
          ))}
        </div>

        <div className="mt-6 flex justify-end">
          <Link
            href={assetPath("/features/")}
            className="inline-flex items-center gap-1.5 text-xs font-medium text-foreground underline decoration-border underline-offset-4 hover:decoration-foreground"
          >
            {copy.cta}
            <ArrowRight className="h-3.5 w-3.5" />
          </Link>
        </div>
      </div>
    </SectionFrame>
  );
}
