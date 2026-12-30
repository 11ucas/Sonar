import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

export function CrossTick({ className }: { className?: string }) {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 13 13"
      className={cn("h-[11px] w-[11px] text-muted-foreground/60", className)}
      fill="none"
      stroke="currentColor"
      strokeWidth="1.2"
    >
      <path d="M6.5 1.5v10M1.5 6.5h10" />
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
    <div className={cn("relative mx-auto w-full max-w-[1160px] px-5 sm:px-8 lg:px-10", className)}>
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
        "relative isolate scroll-mt-20 border-b border-border/50 py-20 sm:py-28 lg:py-32",
        className,
      )}
    >
      <SiteContainer className={innerClassName}>{children}</SiteContainer>
    </section>
  );
}

export function SectionHeader({
  eyebrow,
  title,
  description,
  meta,
  align = "center",
}: {
  eyebrow?: string;
  title: string;
  description: string;
  meta?: ReactNode;
  align?: "center" | "left";
}) {
  const centered = align === "center";
  return (
    <header
      className={cn(
        centered ? "mx-auto max-w-3xl text-center" : "max-w-2xl text-left",
      )}
    >
      {eyebrow ? (
        <div
          className={cn(
            "mono-label mb-3 text-muted-foreground",
            centered && "justify-center",
          )}
        >
          {eyebrow}
        </div>
      ) : null}
      <h2 className="text-balance text-3xl font-semibold leading-[1.22] tracking-[-0.03em] text-foreground sm:text-4xl sm:leading-[1.2] lg:text-5xl lg:leading-[1.18]">
        {title}
      </h2>
      <p
        className={cn(
          "mt-4 text-balance text-[15px] leading-7 text-muted-foreground sm:text-[17px] sm:leading-8",
          centered ? "mx-auto max-w-2xl" : "max-w-xl",
        )}
      >
        {description}
      </p>
      {meta ? (
        <div className={cn("mt-7", centered && "flex justify-center")}>{meta}</div>
      ) : null}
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
    default: "border-border/80 bg-background text-foreground",
    inverse: "border-foreground bg-foreground text-background",
    muted: "border-border/70 bg-muted/40 text-muted-foreground",
  };
  return (
    <span
      className={cn(
        "inline-flex h-6 items-center rounded-full border px-2.5 font-mono text-[10px] uppercase leading-none tracking-[0.12em]",
        tones[tone],
        className,
      )}
    >
      {children}
    </span>
  );
}

export function HairlineDivider({ className }: { className?: string }) {
  return <div aria-hidden="true" className={cn("h-px w-full bg-border/50", className)} />;
}
