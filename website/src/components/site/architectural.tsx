import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

export function SiteContainer({
  children,
  className,
}: {
  children: ReactNode;
  className?: string;
}) {
  return <div className={cn("site-container", className)}>{children}</div>;
}

export function SectionHeader({
  eyebrow,
  title,
  description,
  meta,
  align = "left",
}: {
  eyebrow: string;
  title: string;
  description: string;
  meta?: ReactNode;
  align?: "left" | "center";
}) {
  const centered = align === "center";
  return (
    <header
      className={cn(
        "border-b border-border/70 pb-9",
        centered ? "mx-auto max-w-3xl text-center" : "max-w-4xl",
      )}
    >
      <div
        className={cn(
          "flex items-center gap-3",
          centered && "justify-center",
        )}
      >
        <span className="mono-label text-muted-foreground">{eyebrow}</span>
      </div>
      <h2 className="mt-4 text-balance text-3xl font-semibold leading-[1.02] tracking-[-0.045em] text-foreground sm:text-4xl lg:text-[3.35rem]">
        {title}
      </h2>
      <p
        className={cn(
          "mt-5 text-balance text-base leading-7 text-muted-foreground",
          centered ? "mx-auto max-w-2xl" : "max-w-2xl",
        )}
      >
        {description}
      </p>
      {meta ? <div className="mt-5">{meta}</div> : null}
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
  tone?: "default" | "inverse" | "muted" | "positive" | "danger";
}) {
  const tones = {
    default: "border-border bg-transparent text-foreground",
    inverse: "border-foreground bg-foreground text-background",
    muted: "border-border/80 bg-muted/40 text-muted-foreground",
    positive: "border-[hsl(var(--positive)/0.35)] text-[hsl(var(--positive))]",
    danger: "border-[hsl(var(--destructive)/0.35)] text-[hsl(var(--destructive))]",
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
  return <div aria-hidden="true" className={cn("h-px w-full bg-border/70", className)} />;
}
