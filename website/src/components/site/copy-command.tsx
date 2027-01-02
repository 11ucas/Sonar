"use client";

import { useEffect, useRef, useState } from "react";
import { Check, Copy } from "lucide-react";
import { cn, copyText } from "@/lib/utils";

interface CopyButtonProps {
  text: string;
  label: string;
  copiedLabel: string;
  failedLabel: string;
  className?: string;
  compact?: boolean;
}

export function CopyButton({
  text,
  label,
  copiedLabel,
  failedLabel,
  className,
  compact = false,
}: CopyButtonProps) {
  const [state, setState] = useState<"idle" | "copied" | "failed">("idle");
  const timer = useRef<number | null>(null);

  useEffect(
    () => () => {
      if (timer.current) window.clearTimeout(timer.current);
    },
    [],
  );

  async function handleCopy() {
    const ok = await copyText(text);
    setState(ok ? "copied" : "failed");
    if (timer.current) window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setState("idle"), 1800);
  }

  const Icon = state === "copied" ? Check : Copy;
  const visibleLabel =
    state === "copied" ? copiedLabel : state === "failed" ? failedLabel : label;

  return (
    <button
      type="button"
      onClick={handleCopy}
      className={cn(
        "inline-flex h-8 shrink-0 items-center justify-center gap-1.5 rounded-sm border border-border bg-background px-2.5 font-mono text-[10px] uppercase tracking-[0.12em] text-muted-foreground transition-colors hover:border-foreground/40 hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
        compact && "h-7 px-2",
        className,
      )}
      aria-live="polite"
    >
      <Icon className="h-3.5 w-3.5" />
      {!compact && <span>{visibleLabel}</span>}
      {compact && state !== "idle" && <span>{visibleLabel}</span>}
    </button>
  );
}

export function CommandBar({
  label,
  command,
  note,
  copyLabel,
  copiedLabel,
  failedLabel,
  className,
  tone = "default",
}: {
  label: string;
  command: string;
  note?: string;
  copyLabel: string;
  copiedLabel: string;
  failedLabel: string;
  className?: string;
  tone?: "default" | "dark";
}) {
  const dark = tone === "dark";
  return (
    <div
      className={cn(
        "overflow-hidden rounded-md border",
        dark ? "border-white/15 bg-[#090909] text-zinc-100" : "border-border bg-card",
        className,
      )}
    >
      <div
        className={cn(
          "flex min-h-10 items-center justify-between gap-3 border-b px-3 py-2",
          dark ? "border-white/10" : "border-border",
        )}
      >
        <span
          className={cn(
            "mono-label",
            dark ? "text-zinc-500" : "text-muted-foreground",
          )}
        >
          {label}
        </span>
        <CopyButton
          text={command}
          label={copyLabel}
          copiedLabel={copiedLabel}
          failedLabel={failedLabel}
          compact
          className={dark ? "border-white/15 bg-black text-zinc-400 hover:border-white/35 hover:text-white" : undefined}
        />
      </div>
      <div className="flex items-start gap-3 px-3 py-3">
        <span className={cn("select-none font-mono text-sm", dark ? "text-zinc-600" : "text-muted-foreground/60")}>
          $
        </span>
        <code
          className={cn(
            "min-w-0 flex-1 overflow-x-auto whitespace-pre font-mono text-[12px] leading-5 sm:text-[13px]",
            dark ? "text-zinc-200" : "text-foreground",
          )}
        >
          {command}
        </code>
      </div>
      {note ? (
        <p
          className={cn(
            "border-t px-3 py-2 font-mono text-[10px] leading-4",
            dark ? "border-white/10 text-zinc-500" : "border-border text-muted-foreground",
          )}
        >
          {note}
        </p>
      ) : null}
    </div>
  );
}
