"use client";

import type { ReactNode } from "react";
import { assetPath, cn } from "@/lib/utils";

export function SectionGrid({ className }: { className?: string }) {
  return (
    <div
      aria-hidden
      className={cn("section-grid pointer-events-none absolute inset-0 -z-10", className)}
    />
  );
}

export function SectionHeading({
  title,
  subtitle,
  align = "left",
  className,
}: {
  title: string;
  subtitle?: string;
  align?: "left" | "center";
  className?: string;
}) {
  return (
    <div
      className={cn(
        align === "center" ? "mx-auto max-w-3xl text-center" : "max-w-3xl",
        className,
      )}
    >
      <h2 className="text-balance text-3xl font-bold leading-[1.12] tracking-tighter text-heading sm:text-4xl md:text-[2.65rem]">
        {title}
      </h2>
      {subtitle && (
        <p className="mt-4 text-balance text-base leading-relaxed text-muted-foreground md:text-lg">
          {subtitle}
        </p>
      )}
    </div>
  );
}

export function MockChip({
  children,
  tone = "neutral",
  className,
}: {
  children: ReactNode;
  tone?: "neutral" | "primary" | "success" | "dark";
  className?: string;
}) {
  const tones = {
    neutral: "border-border bg-background text-muted-foreground",
    primary: "border-primary/25 bg-primary/10 text-primary",
    success: "border-emerald-500/25 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400",
    dark: "border-foreground bg-foreground text-background",
  };
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[10px] font-medium leading-none",
        tones[tone],
        className,
      )}
    >
      {children}
    </span>
  );
}

export function RealShot({
  lang,
  name,
  alt,
  className,
}: {
  lang: "zh" | "en";
  name: string;
  alt: string;
  className?: string;
}) {
  return (
    // eslint-disable-next-line @next/next/no-img-element
    <img
      src={assetPath(`/shots/${lang}/${name}.jpg`)}
      alt={alt}
      loading="lazy"
      decoding="async"
      draggable={false}
      className={cn(
        "block w-full select-none rounded-2xl border border-border bg-card shadow-[0_24px_70px_-32px_rgba(15,23,42,0.35)] dark:shadow-black/60",
        className,
      )}
    />
  );
}
