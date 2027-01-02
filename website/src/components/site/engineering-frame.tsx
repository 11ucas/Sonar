import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

export function MediaStage({
  slot,
  children,
  className,
}: {
  slot: string;
  children: ReactNode;
  className?: string;
}) {
  return (
    <div
      data-media-slot={slot}
      className={cn(
        "relative overflow-hidden rounded-2xl border border-border/80 bg-card/70 soft-focus",
        className,
      )}
    >
      {children}
    </div>
  );
}
