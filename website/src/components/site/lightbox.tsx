"use client";

import { useEffect } from "react";
import { X } from "lucide-react";
import { useSite } from "./site-provider";

export function Lightbox() {
  const { lightbox, closeLightbox, reducedMotion } = useSite();

  useEffect(() => {
    if (!lightbox) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        event.preventDefault();
        closeLightbox();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [lightbox, closeLightbox]);

  if (!lightbox) return null;

  return (
    <div
      className="fixed inset-0 z-[160] flex items-center justify-center bg-black/85 p-4 backdrop-blur-sm"
      onClick={(event) => {
        if (event.target === event.currentTarget) closeLightbox();
      }}
      role="dialog"
      aria-modal="true"
      aria-label={lightbox.caption}
    >
      <div className="relative w-full max-w-6xl">
        <button
          type="button"
          onClick={closeLightbox}
          aria-label="Close"
          className="absolute -top-10 right-0 inline-flex items-center gap-1.5 rounded-md border border-white/20 bg-white/10 px-2.5 py-1 text-xs font-medium text-white transition-colors hover:bg-white/20"
        >
          <X className="h-3.5 w-3.5" />
          Esc
        </button>
        <div className="overflow-hidden rounded-xl border border-white/10 bg-black shadow-2xl">
          {lightbox.kind === "video" ? (
            <video
              key={lightbox.src}
              src={lightbox.src}
              poster={lightbox.poster}
              controls
              autoPlay={!reducedMotion}
              muted
              loop
              playsInline
              className="max-h-[78vh] w-full object-contain"
            />
          ) : (
            // eslint-disable-next-line @next/next/no-img-element
            <img
              src={lightbox.src}
              alt={lightbox.caption}
              className="max-h-[78vh] w-full object-contain"
            />
          )}
        </div>
        <div className="mt-3 flex items-center justify-between gap-4 text-sm text-neutral-300">
          <span>{lightbox.caption}</span>
          <span className="font-mono text-xs text-neutral-500">SONAR</span>
        </div>
      </div>
    </div>
  );
}
