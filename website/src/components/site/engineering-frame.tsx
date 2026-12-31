import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

/**
 * Single-layer minimalist dark product canvas.
 * Keeps `data-media-slot` so interactive component views can be swapped
 * cleanly with dark screen recordings or captures in the future without
 * rendering any construction / placeholder chrome to visitors.
 */
export function EngineeringFrame({
  slot,
  title,
  meta,
  headerRight,
  children,
  className,
  bodyClassName,
}: {
  slot: string;
  title: string;
  meta?: string;
  headerRight?: ReactNode;
  children: ReactNode;
  className?: string;
  bodyClassName?: string;
}) {
  return (
    <figure
      className={cn(
        "relative overflow-hidden rounded-xl border border-white/[0.11] bg-[#09090b] text-zinc-100 shadow-[0_32px_90px_-42px_rgba(0,0,0,0.9)]",
        className,
      )}
      data-media-slot={slot}
    >
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-x-0 top-0 h-px bg-gradient-to-r from-transparent via-white/25 to-transparent"
      />
      <div className="flex min-h-11 flex-wrap items-center justify-between gap-3 border-b border-white/[0.08] bg-white/[0.02] px-4 py-2">
        <div className="flex min-w-0 items-center gap-2.5">
          <span className="flex gap-1.5" aria-hidden="true">
            <span className="h-2 w-2 rounded-full bg-white/20" />
            <span className="h-2 w-2 rounded-full bg-white/14" />
            <span className="h-2 w-2 rounded-full bg-white/10" />
          </span>
          <span className="truncate font-mono text-[11px] tracking-[0.02em] text-zinc-300">
            {title}
          </span>
        </div>
        {headerRight ? (
          <div className="flex shrink-0 items-center gap-2">{headerRight}</div>
        ) : meta ? (
          <span className="shrink-0 font-mono text-[10px] uppercase tracking-[0.12em] text-zinc-500">
            {meta}
          </span>
        ) : null}
      </div>
      <div className={cn("relative overflow-hidden bg-[#070709]", bodyClassName)}>
        {children}
      </div>
    </figure>
  );
}

export function FrameSidebar({
  title,
  items,
  active = 0,
  onSelect,
  className,
}: {
  title: string;
  items: string[];
  active?: number;
  onSelect?: (index: number) => void;
  className?: string;
}) {
  return (
    <div className={cn("border-r border-white/[0.08] bg-white/[0.015] p-3.5", className)}>
      <div className="px-2 font-mono text-[10px] uppercase tracking-[0.12em] text-zinc-500">
        {title}
      </div>
      <div className="mt-2.5 space-y-0.5">
        {items.map((item, index) => {
          const isCurrent = index === active;
          const base = cn(
            "flex h-8 w-full items-center gap-2.5 rounded-md px-2 text-left font-mono text-[11px] transition-colors",
            isCurrent
              ? "bg-white/[0.09] text-zinc-100"
              : "text-zinc-500 hover:bg-white/[0.04] hover:text-zinc-300",
          );
          const content = (
            <>
              <span
                className={cn(
                  "h-1.5 w-1.5 shrink-0 rounded-full",
                  isCurrent ? "bg-zinc-100" : "bg-zinc-700",
                )}
              />
              <span className="truncate">{item}</span>
            </>
          );
          return onSelect ? (
            <button
              key={item}
              type="button"
              onClick={() => onSelect(index)}
              className={base}
            >
              {content}
            </button>
          ) : (
            <div key={item} className={base}>
              {content}
            </div>
          );
        })}
      </div>
    </div>
  );
}

export function FrameStatus({
  children,
  tone = "neutral",
  className,
}: {
  children: ReactNode;
  tone?: "neutral" | "bright" | "muted" | "deny";
  className?: string;
}) {
  const tones = {
    neutral: "border-white/15 bg-white/[0.05] text-zinc-300",
    bright: "border-white/30 bg-white text-black",
    muted: "border-white/10 bg-transparent text-zinc-500",
    deny: "border-red-400/35 bg-red-500/10 text-red-200",
  };
  return (
    <span
      className={cn(
        "inline-flex h-5 items-center rounded-full border px-2 font-mono text-[9px] uppercase tracking-[0.1em]",
        tones[tone],
        className,
      )}
    >
      {children}
    </span>
  );
}

export function FrameFileTable({
  files,
  active = 0,
  onSelect,
}: {
  files: Array<{ name: string; type: string; size: string }>;
  active?: number;
  onSelect?: (index: number) => void;
}) {
  return (
    <div className="min-w-0">
      <div className="grid grid-cols-[minmax(0,1fr)_72px_58px] border-b border-white/[0.07] px-3.5 py-2 font-mono text-[9px] uppercase tracking-[0.12em] text-zinc-500">
        <span>Name</span>
        <span>Kind</span>
        <span className="text-right">Size</span>
      </div>
      <div className="divide-y divide-white/[0.05]">
        {files.map((file, index) => {
          const isCurrent = index === active;
          const rowClass = cn(
            "grid h-9 w-full grid-cols-[minmax(0,1fr)_72px_58px] items-center px-3.5 text-left font-mono text-[11px] transition-colors",
            isCurrent
              ? "bg-white/[0.08] text-zinc-100"
              : "text-zinc-400 hover:bg-white/[0.03] hover:text-zinc-200",
          );
          const content = (
            <>
              <span className="flex min-w-0 items-center gap-2.5">
                <span
                  className={cn(
                    "h-2 w-2 shrink-0 rounded-[2px] border",
                    isCurrent
                      ? "border-zinc-100 bg-zinc-100"
                      : "border-zinc-700 bg-transparent",
                  )}
                />
                <span className="truncate">{file.name}</span>
              </span>
              <span className="truncate text-zinc-500">{file.type}</span>
              <span className="text-right text-zinc-500">{file.size}</span>
            </>
          );
          return onSelect ? (
            <button
              key={file.name}
              type="button"
              onClick={() => onSelect(index)}
              className={rowClass}
            >
              {content}
            </button>
          ) : (
            <div key={file.name} className={rowClass}>
              {content}
            </div>
          );
        })}
      </div>
    </div>
  );
}
