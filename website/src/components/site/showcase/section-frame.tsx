"use client";

import type { ReactNode } from "react";
import AnimationContainer from "@/components/global/animation-container";
import MaxWidthWrapper from "@/components/global/max-width-wrapper";
import { cn } from "@/lib/utils";

interface SectionFrameProps {
  id: string;
  eyebrow: string;
  title: string;
  subtitle: string;
  children: ReactNode;
  className?: string;
  align?: "left" | "center";
  tinted?: boolean;
}

export function SectionFrame({
  id,
  eyebrow,
  title,
  subtitle,
  children,
  className,
  align = "left",
  tinted = false,
}: SectionFrameProps) {
  return (
    <section
      id={id}
      className={cn(
        "scroll-mt-20 border-t border-border/60 py-20 md:py-28",
        tinted && "bg-muted/[0.16] dark:bg-muted/[0.12]",
        className,
      )}
    >
      <MaxWidthWrapper>
        <AnimationContainer>
          <div
            className={cn(
              "max-w-4xl",
              align === "center" && "mx-auto text-center",
            )}
          >
            <div
              className={cn(
                "inline-flex items-center gap-2 rounded-full border border-border/80 bg-background/80 px-3 py-1 font-mono text-[11px] font-medium uppercase tracking-[0.14em] text-muted-foreground",
                align === "center" && "mx-auto",
              )}
            >
              <span className="h-1.5 w-1.5 rounded-full bg-violet-500 dark:bg-violet-400" />
              <span>{eyebrow}</span>
            </div>
            <h2 className="mt-5 text-balance font-heading text-3xl font-semibold tracking-tight text-foreground sm:text-4xl md:text-[2.65rem] md:leading-[1.12]">
              {title}
            </h2>
            <p className="mt-4 text-pretty text-base leading-relaxed text-muted-foreground md:text-lg">
              {subtitle}
            </p>
          </div>
        </AnimationContainer>

        <AnimationContainer delay={0.08} className="mt-10 md:mt-12">
          {children}
        </AnimationContainer>
      </MaxWidthWrapper>
    </section>
  );
}

interface DemoWindowProps {
  title: string;
  rightSlot?: ReactNode;
  children: ReactNode;
  className?: string;
}

export function DemoWindow({ title, rightSlot, children, className }: DemoWindowProps) {
  return (
    <div
      className={cn(
        "overflow-hidden rounded-2xl border border-border/80 bg-card shadow-[0_24px_60px_-24px_rgba(0,0,0,0.22)] dark:shadow-[0_24px_70px_-20px_rgba(0,0,0,0.7)]",
        className,
      )}
    >
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border/70 bg-muted/40 px-4 py-2.5">
        <div className="flex min-w-0 items-center gap-3">
          <div className="flex items-center gap-1.5" aria-hidden>
            <span className="h-2.5 w-2.5 rounded-full bg-red-400/80 dark:bg-red-500/70" />
            <span className="h-2.5 w-2.5 rounded-full bg-amber-400/80 dark:bg-amber-500/70" />
            <span className="h-2.5 w-2.5 rounded-full bg-emerald-400/80 dark:bg-emerald-500/70" />
          </div>
          <span className="truncate font-mono text-xs text-muted-foreground">{title}</span>
        </div>
        {rightSlot ? <div className="flex items-center gap-2">{rightSlot}</div> : null}
      </div>
      <div>{children}</div>
    </div>
  );
}
