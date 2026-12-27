"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { demoShots } from "@/lib/demo-shots";
import { cn } from "@/lib/utils";
import { useSite } from "./site-provider";

export type DemoName =
  | "hero"
  | "connect"
  | "preview"
  | "quickjump"
  | "history"
  | "mcp"
  | "mount"
  | "split"
  | "staging"
  | "devmode";

interface RealAppDemoProps {
  demo: DemoName;
  order: string[];
  alt: string;
  className?: string;
  showHint?: boolean;
  emphasis?: boolean;
}

function CursorIcon() {
  return (
    <svg width="18" height="24" viewBox="0 0 18 24" fill="none" aria-hidden="true">
      <path
        d="M2.2 2.2L15.4 12.1L9.1 13.2L12.3 20.4L9.1 21.8L6 14.5L2.2 18.1V2.2Z"
        fill="white"
        stroke="#111827"
        strokeWidth="1.6"
        strokeLinejoin="round"
      />
    </svg>
  );
}

export function RealAppDemo({
  demo,
  order,
  alt,
  className,
  showHint = true,
  emphasis = false,
}: RealAppDemoProps) {
  const { lang, reducedMotion, t } = useSite();
  const shots = demoShots[lang][demo];
  const [current, setCurrent] = useState(0);
  const [hovered, setHovered] = useState(false);
  const [visible, setVisible] = useState(false);
  const [pointer, setPointer] = useState<{ x: number; y: number } | null>(null);
  const frameRef = useRef<HTMLDivElement | null>(null);

  const validOrder = useMemo(() => order.filter((key) => Boolean(shots[key])), [order, shots]);
  const activeKey = validOrder[current] ?? validOrder[0];
  const activeShot = shots[activeKey];

  const goTo = (target: string) => {
    const idx = validOrder.indexOf(target);
    if (idx >= 0) {
      setPointer(null);
      setCurrent(idx);
    }
  };

  useEffect(() => {
    const el = frameRef.current;
    if (!el || typeof IntersectionObserver === "undefined") {
      setVisible(true);
      return;
    }
    const observer = new IntersectionObserver(
      (entries) => {
        setVisible(Boolean(entries[0]?.isIntersecting));
      },
      { rootMargin: "120px 0px", threshold: 0.15 },
    );
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    if (reducedMotion || validOrder.length < 2 || hovered || !visible) {
      setPointer(null);
      return;
    }
    const nextKey = validOrder[(current + 1) % validOrder.length];
    const currentShot = shots[validOrder[current]];
    const hot =
      currentShot?.hotspots?.find((h) => h.target === nextKey) ??
      currentShot?.hotspots?.find((h) => h.target !== validOrder[current]);
    const t1 = window.setTimeout(() => {
      if (hot) setPointer({ x: hot.x + hot.w / 2, y: hot.y + hot.h / 2 });
    }, 1500);
    const t2 = window.setTimeout(() => {
      setPointer(null);
      setCurrent((current + 1) % validOrder.length);
    }, 2500);
    return () => {
      window.clearTimeout(t1);
      window.clearTimeout(t2);
      setPointer(null);
    };
  }, [current, hovered, visible, reducedMotion, shots, validOrder]);

  return (
    <div className={cn("w-full", className)}>
      <div
        ref={frameRef}
        className={cn(
          "relative overflow-hidden rounded-xl border bg-[#090a0d]",
          emphasis
            ? "border-slate-800/70 shadow-2xl shadow-slate-900/20 dark:border-slate-700/70 dark:shadow-black/50"
            : "border-border/80 shadow-sm shadow-slate-900/5 dark:border-slate-700/60",
        )}
        onMouseEnter={() => setHovered(true)}
        onMouseLeave={() => setHovered(false)}
      >
        <div className="relative aspect-[16/10] w-full">
          {validOrder.map((key, index) => (
            // eslint-disable-next-line @next/next/no-img-element
            <img
              key={key}
              src={shots[key].file}
              alt={alt}
              loading={index === 0 && emphasis ? "eager" : "lazy"}
              decoding="async"
              draggable={false}
              className={cn(
                "absolute inset-0 h-full w-full select-none object-cover transition-opacity duration-500",
                index === current ? "opacity-100" : "opacity-0",
              )}
            />
          ))}

          {activeShot?.hotspots?.map((hot, index) => (
            <button
              key={`${activeKey}-${hot.target}-${index}`}
              type="button"
              onClick={() => goTo(hot.target)}
              aria-label={hot.label}
              title={hot.label}
              className="absolute z-10 cursor-pointer rounded-md transition-colors hover:bg-white/[0.08] hover:ring-1 hover:ring-white/25 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
              style={{
                left: `${hot.x}%`,
                top: `${hot.y}%`,
                width: `${hot.w}%`,
                height: `${hot.h}%`,
              }}
            />
          ))}

          {pointer && (
            <span
              className="pointer-events-none absolute z-20 -translate-x-[18%] -translate-y-[12%] drop-shadow-[0_2px_4px_rgba(0,0,0,0.65)]"
              style={{ left: `${pointer.x}%`, top: `${pointer.y}%` }}
            >
              <span className="absolute -inset-2 animate-ping rounded-full border border-white/70" />
              <CursorIcon />
            </span>
          )}
        </div>
      </div>
      {showHint && (
        <p className="mt-3 text-center text-xs text-muted-foreground">{t.demoHint}</p>
      )}
    </div>
  );
}
