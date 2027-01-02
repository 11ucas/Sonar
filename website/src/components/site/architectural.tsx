import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

export function CrossTick({ className }: { className?: string }) {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 13 13"
      className={cn("h-[13px] w-[13px] text-muted-foreground/70", className)}
      fill="none"
      stroke="currentColor"
      strokeWidth="1"
    >
      <path d="M6.5 0v13M0 6.5h13" />
    </svg>
  );
}

export function SiteContainer({
  children,
  className,
}: {
  children: ReactNode;
  className?: string;
}) {
  return (
    <div className={cn("relative mx-auto w-full max-w-[1240px] px-5 sm:px-8 lg:px-12", className)}>
      {children}
    </div>
  );
}

export function SectionFrame({
  id,
  children,
  className,
  innerClassName,
}: {
  id?: string;
  children: ReactNode;
  className?: string;
  innerClassName?: string;
}) {
  return (
    <section
      id={id}
      className={cn(
        "relative isolate scroll-mt-20 overflow-clip border-b border-border/70",
        className,
      )}
    >
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-y-0 left-1/2 hidden w-full max-w-[1240px] -translate-x-1/2 border-x border-border/50 xl:block"
      >
        <CrossTick className="absolute -left-[6px] -top-[6px]" />
        <CrossTick className="absolute -right-[6px] -top-[6px]" />
        <CrossTick className="absolute -bottom-[6px] -left-[6px]" />
        <CrossTick className="absolute -bottom-[6px] -right-[6px]" />
      </div>
      <SiteContainer className={innerClassName}>{children}</SiteContainer>
    </section>
  );
}

export function SectionHeader({
  eyebrow,
  title,
  description,
  meta,
}: {
  eyebrow: string;
  title: string;
  description: string;
  meta?: ReactNode;
}) {
  return (
    <header className="grid gap-5 border-b border-border/60 py-10 md:grid-cols-[168px_minmax(0,1fr)] md:gap-x-8 md:py-14 lg:grid-cols-[190px_minmax(0,1fr)_minmax(0,0.72fr)]">
      <div className="flex items-center gap-3 md:items-start">
        <span className="mt-[5px] hidden h-1 w-1 bg-foreground md:block" />
        <span className="mono-label text-muted-foreground">{eyebrow}</span>
      </div>
      <div>
        <h2 className="max-w-2xl text-balance text-3xl font-semibold leading-[1.08] tracking-[-0.04em] text-foreground sm:text-4xl lg:text-[2.8rem]">
          {title}
        </h2>
      </div>
      <div className="max-w-xl md:col-start-2 lg:col-start-3 lg:pt-1">
        <p className="text-balance text-[15px] leading-7 text-muted-foreground md:text-base">
          {description}
        </p>
        {meta ? <div className="mt-4">{meta}</div> : null}
      </div>
    </header>
  );
}

export function MonoTag({
  children,
  className,
  tone = "default",
}: {
  children: ReactNode;
  className?: string;
  tone?: "default" | "inverse" | "muted";
}) {
  const tones = {
    default: "border-border bg-background text-foreground",
    inverse: "border-foreground bg-foreground text-background",
    muted: "border-border bg-muted/40 text-muted-foreground",
  };
  return (
    <span
      className={cn(
        "inline-flex h-6 items-center rounded-sm border px-2 font-mono text-[10px] uppercase leading-none tracking-[0.14em]",
        tones[tone],
        className,
      )}
    >
      {children}
    </span>
  );
}

export function HairlineDivider({ className }: { className?: string }) {
  return <div aria-hidden="true" className={cn("h-px w-full bg-border/70", className)} />;
}
