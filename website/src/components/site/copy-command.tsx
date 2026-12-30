"use client";

import { useEffect, useRef, useState } from "react";
import { Check, Copy } from "lucide-react";
import { cn, copyText } from "@/lib/utils";

export function CopyButton({
  text,
  copyLabel,
  copiedLabel,
  failedLabel,
  compact = false,
  className,
}: {
  text: string;
  copyLabel: string;
  copiedLabel: string;
  failedLabel: string;
  compact?: boolean;
  className?: string;
}) {
  const [state, setState] = useState<"idle" | "copied" | "failed">("idle");
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(
    () => () => {
      if (timer.current) clearTimeout(timer.current);
    },
    [],
  );

  const handleCopy = async () => {
    const ok = await copyText(text);
    setState(ok ? "copied" : "failed");
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(() => setState("idle"), 1800);
  };

  const label =
    state === "copied" ? copiedLabel : state === "failed" ? failedLabel : copyLabel;

  return (
    <button
      type="button"
      onClick={handleCopy}
      aria-label={label}
      title={label}
      className={cn(
        "inline-flex shrink-0 items-center justify-center gap-1.5 rounded-full border border-border bg-background/70 font-mono text-[10px] uppercase tracking-[0.08em] text-muted-foreground transition-colors hover:border-foreground/40 hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
        compact ? "h-7 px-2.5" : "h-9 px-3.5",
        className,
      )}
    >
      {state === "copied" ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
      {!compact ? <span>{label}</span> : null}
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
}: {
  label?: string;
  command: string;
  note?: string;
  copyLabel: string;
  copiedLabel: string;
  failedLabel: string;
  className?: string;
}) {
  return (
    <div
      className={cn(
        "overflow-hidden rounded-xl border border-border/80 bg-card/60",
        className,
      )}
    >
      <div className="flex items-center gap-3 px-3 py-2.5 sm:px-4">
        {label ? (
          <span className="mono-label hidden shrink-0 text-muted-foreground sm:inline">
            {label}
          </span>
        ) : null}
        <span className="select-none font-mono text-sm text-muted-foreground/50">$</span>
        <code className="min-w-0 flex-1 overflow-x-auto whitespace-pre font-mono text-[11px] leading-5 text-foreground sm:text-xs">
          {command}
        </code>
        <CopyButton
          text={command}
          copyLabel={copyLabel}
          copiedLabel={copiedLabel}
          failedLabel={failedLabel}
          compact
        />
      </div>
      {note ? (
        <p className="border-t border-border/70 px-3 py-2 text-[11px] leading-5 text-muted-foreground sm:px-4">
          {note}
        </p>
      ) : null}
    </div>
  );
}
