"use client";

import { useEffect, useRef } from "react";
import { type MediaAsset, VIDEO_HEIGHT, VIDEO_WIDTH } from "@/lib/assets";
import { cn } from "@/lib/utils";
import { useSite } from "./site-provider";

interface AutoMediaProps {
  media: MediaAsset;
  alt: string;
  className?: string;
  lazy?: boolean;
}

export function AutoMedia({ media, alt, className, lazy = false }: AutoMediaProps) {
  const { reducedMotion } = useSite();
  const videoRef = useRef<HTMLVideoElement>(null);

  useEffect(() => {
    const video = videoRef.current;
    if (!video) return;
    video.muted = true;
    video.defaultMuted = true;
    video.playsInline = true;

    if (reducedMotion) {
      video.pause();
      return;
    }

    if (typeof IntersectionObserver === "undefined") {
      void video.play().catch(() => {});
      return;
    }

    const observer = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (entry.isIntersecting) {
            void video.play().catch(() => {});
          } else if (!video.paused) {
            video.pause();
          }
        }
      },
      { threshold: 0.15, rootMargin: "120px 0px" },
    );
    observer.observe(video);
    return () => observer.disconnect();
  }, [media, reducedMotion]);

  if (media.kind === "image" || reducedMotion) {
    const src = media.kind === "image" ? media.src : media.poster;
    return (
      // eslint-disable-next-line @next/next/no-img-element
      <img
        src={src}
        alt={alt}
        loading={lazy ? "lazy" : "eager"}
        draggable={false}
        className={cn("block object-cover", className)}
      />
    );
  }

  return (
    <video
      key={media.src}
      ref={videoRef}
      src={media.src}
      poster={media.poster}
      width={VIDEO_WIDTH}
      height={VIDEO_HEIGHT}
      muted
      loop
      playsInline
      preload="metadata"
      aria-label={alt}
      className={cn("block object-cover", className)}
    />
  );
}
