import type { ReactNode } from "react";
import { cn } from "@/lib/utils";
import { CrossTick } from "./architectural";

export function EngineeringFrame({
  slot,
  title,
  status = "ENGINEERING PLACEHOLDER",
  mediaNote = "16:10 / DARK",
  children,
  className,
  bodyClassName,
}: {
  slot: string;
  title: string;
  status?: string;
  mediaNote?: string;
  children: ReactNode;
  className?: string;
  bodyClassName?: string;
}) {
  return (
    <figure
      className={cn(
        "relative overflow-hidden rounded-sm border border-white/12 bg-[#070707] text-zinc-100 shadow-[0_28px_90px_-48px_rgba(0,0,0,0.85)]",
        className,
      )}
      data-media-slot={slot}
    >
      <div className="flex h-9 items-center justify-between gap-3 border-b border-white/10 bg-[#0a0a0a] px-3">
        <span className="truncate font-mono text-[10px] uppercase tracking-[0.16em] text-zinc-500">
          {slot}
        </span>
        <span className="flex shrink-0 items-center gap-2 font-mono text-[9px] uppercase tracking-[0.14em] text-zinc-400">
          <span className="h-1.5 w-1.5 bg-zinc-200" />
          {status}
        </span>
      </div>
      <div
        className={cn(
          "relative overflow-hidden bg-[#060606] frame-grid frame-scan",
          bodyClassName,
        )}
      >
        <div aria-hidden="true" className="pointer-events-none absolute inset-0">
          <CrossTick className="absolute -left-1.5 -top-1.5 text-white/40" />
          <CrossTick className="absolute -right-1.5 -top-1.5 text-white/40" />
          <CrossTick className="absolute -bottom-1.5 -left-1.5 text-white/40" />
          <CrossTick className="absolute -bottom-1.5 -right-1.5 text-white/40" />
        </div>
        {children}
      </div>
      <figcaption className="flex items-center justify-between gap-4 border-t border-white/10 bg-[#0a0a0a] px-3 py-2 font-mono text-[9px] uppercase tracking-[0.14em] text-zinc-500">
        <span className="truncate">{title}</span>
        <span className="shrink-0 text-zinc-600">{mediaNote}</span>
      </figcaption>
    </figure>
  );
}

export function FrameWindowBar({
  title,
  meta,
  className,
}: {
  title: string;
  meta?: string;
  className?: string;
}) {
  return (
    <div
      className={cn(
        "flex h-9 items-center justify-between gap-3 border-b border-white/10 bg-black/60 px-3",
        className,
      )}
    >
      <div className="flex min-w-0 items-center gap-2">
        <span className="flex gap-1" aria-hidden="true">
          <span className="h-1.5 w-1.5 rounded-full bg-white/20" />
          <span className="h-1.5 w-1.5 rounded-full bg-white/15" />
          <span className="h-1.5 w-1.5 rounded-full bg-white/10" />
        </span>
        <span className="truncate font-mono text-[10px] uppercase tracking-[0.12em] text-zinc-400">
          {title}
        </span>
      </div>
      {meta ? (
        <span className="shrink-0 font-mono text-[9px] uppercase tracking-[0.14em] text-zinc-600">
          {meta}
        </span>
      ) : null}
    </div>
  );
}

export function FrameSidebar({
  title,
  items,
  active = 0,
  className,
}: {
  title: string;
  items: string[];
  active?: number;
  className?: string;
}) {
  return (
    <div className={cn("border-r border-white/10 bg-black/35 p-3", className)}>
      <div className="font-mono text-[9px] uppercase tracking-[0.16em] text-zinc-600">{title}</div>
      <div className="mt-3 space-y-1">
        {items.map((item, index) => (
          <div
            key={item}
            className={cn(
              "flex h-7 items-center gap-2 rounded-[3px] px-2 font-mono text-[10px]",
              index === active
                ? "bg-white/10 text-zinc-100"
                : "text-zinc-500",
            )}
          >
            <span
              className={cn(
                "h-1.5 w-1.5 shrink-0",
                index === active ? "bg-zinc-100" : "bg-zinc-700",
              )}
            />
            <span className="truncate">{item}</span>
          </div>
        ))}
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
  tone?: "neutral" | "bright" | "muted";
  className?: string;
}) {
  const tones = {
    neutral: "border-white/15 bg-white/[0.04] text-zinc-300",
    bright: "border-white/35 bg-white text-black",
    muted: "border-white/10 bg-transparent text-zinc-500",
  };
  return (
    <span
      className={cn(
        "inline-flex h-5 items-center rounded-[2px] border px-1.5 font-mono text-[8px] uppercase tracking-[0.12em]",
        tones[tone],
        className,
      )}
    >
      {children}
    </span>
  );
}

export function FrameSkeletonLine({ width = "100%" }: { width?: string }) {
  return <div className="h-1.5 rounded-full bg-white/10" style={{ width }} />;
}

export function FrameFileTable({
  files,
  active = 0,
  compact = false,
}: {
  files: Array<{ name: string; type: string; size: string }>;
  active?: number;
  compact?: boolean;
}) {
  return (
    <div className="min-w-0">
      <div className="grid grid-cols-[minmax(0,1fr)_62px_54px] border-b border-white/10 px-3 py-2 font-mono text-[8px] uppercase tracking-[0.12em] text-zinc-600">
        <span>Name</span>
        <span>Kind</span>
        <span className="text-right">Size</span>
      </div>
      <div>
        {files.map((file, index) => (
          <div
            key={file.name}
            className={cn(
              "grid grid-cols-[minmax(0,1fr)_62px_54px] items-center border-b border-white/[0.06] px-3 font-mono text-[10px]",
              compact ? "h-7" : "h-8",
              index === active ? "bg-white/[0.08] text-zinc-100" : "text-zinc-500",
            )}
          >
            <span className="flex min-w-0 items-center gap-2">
              <span
                className={cn(
                  "h-2 w-2 shrink-0 border",
                  index === active
                    ? "border-zinc-200 bg-zinc-200"
                    : "border-zinc-700 bg-transparent",
                )}
              />
              <span className="truncate">{file.name}</span>
            </span>
            <span className="truncate text-zinc-600">{file.type}</span>
            <span className="text-right text-zinc-600">{file.size}</span>
          </div>
        ))}
      </div>
    </div>
  );
}

export function FrameMonospaceLines({
  lines,
  className,
}: {
  lines: Array<{ text: string; tone?: "default" | "muted" | "bright" | "deny" }>;
  className?: string;
}) {
  const tones = {
    default: "text-zinc-400",
    muted: "text-zinc-600",
    bright: "text-zinc-100",
    deny: "text-zinc-200",
  };
  return (
    <div className={cn("space-y-1.5 font-mono text-[10px] leading-4", className)}>
      {lines.map((line, index) => (
        <div key={`${line.text}-${index}`} className={cn("flex gap-2", tones[line.tone ?? "default"])}>
          <span className="w-4 shrink-0 text-right text-zinc-700">{String(index + 1).padStart(2, "0")}</span>
          <span className="min-w-0 whitespace-pre-wrap break-words">{line.text}</span>
        </div>
      ))}
    </div>
  );
}
