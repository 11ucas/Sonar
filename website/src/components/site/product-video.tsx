"use client";

import { useEffect, useRef, useState } from "react";
import { PauseIcon, PlayIcon } from "./icons";
import { cx } from "@/lib/utils";

interface ProductVideoProps {
  src: string;
  poster: string;
  width: number;
  height: number;
  alt: string;
  caption?: string;
  className?: string;
  priority?: boolean;
  labels: {
    play: string;
    pause: string;
  };
}

export function ProductVideo({
  src,
  poster,
  width,
  height,
  alt,
  caption,
  className,
  priority = false,
  labels,
}: ProductVideoProps) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const userPausedRef = useRef(false);
  const [reduced, setReduced] = useState<boolean | null>(null);
  const [playing, setPlaying] = useState(false);

  useEffect(() => {
    const query = window.matchMedia("(prefers-reduced-motion: reduce)");
    const update = () => setReduced(query.matches);
    update();
    if (typeof query.addEventListener === "function") {
      query.addEventListener("change", update);
      return () => query.removeEventListener("change", update);
    }
    query.addListener(update);
    return () => query.removeListener(update);
  }, []);

  useEffect(() => {
    if (reduced !== false) return;
    const video = videoRef.current;
    if (!video) return;

    video.muted = true;
    let inView = false;

    const playIfAllowed = () => {
      if (!inView || userPausedRef.current || document.hidden) return;
      const result = video.play();
      if (result) result.catch(() => setPlaying(false));
    };

    const syncPlayback = () => {
      if (inView && !userPausedRef.current && !document.hidden) playIfAllowed();
      else video.pause();
    };

    const observer =
      typeof IntersectionObserver === "undefined"
        ? null
        : new IntersectionObserver(
            (entries) => {
              inView = entries[0]?.isIntersecting ?? false;
              syncPlayback();
            },
            { threshold: 0.35 },
          );

    if (observer) observer.observe(video);
    else {
      inView = true;
      syncPlayback();
    }

    const onVisibility = () => {
      if (document.hidden) video.pause();
      else syncPlayback();
    };
    document.addEventListener("visibilitychange", onVisibility);

    return () => {
      observer?.disconnect();
      document.removeEventListener("visibilitychange", onVisibility);
      video.pause();
    };
  }, [reduced]);

  function togglePlayback() {
    const video = videoRef.current;
    if (!video) return;
    if (video.paused) {
      userPausedRef.current = false;
      video.muted = true;
      const result = video.play();
      if (result) result.catch(() => setPlaying(false));
    } else {
      userPausedRef.current = true;
      video.pause();
    }
  }

  const showVideo = reduced === false;

  return (
    <figure className={cx("product-window product-video", className)}>
      <div className="product-window-frame product-video-frame">
        <img
          className="product-video-poster"
          src={poster}
          alt={alt}
          width={width}
          height={height}
          loading={priority ? "eager" : "lazy"}
          decoding="async"
        />
        {showVideo ? (
          <video
            ref={videoRef}
            className="product-video-el"
            width={width}
            height={height}
            muted
            loop
            playsInline
            preload="metadata"
            poster={poster}
            aria-hidden="true"
            onPlay={() => setPlaying(true)}
            onPause={() => setPlaying(false)}
          >
            <source src={src} type="video/mp4" />
          </video>
        ) : null}
        {showVideo ? (
          <button
            type="button"
            className="video-toggle"
            onClick={togglePlayback}
            aria-label={playing ? labels.pause : labels.play}
            title={playing ? labels.pause : labels.play}
            data-video-state={playing ? "playing" : "paused"}
          >
            {playing ? (
              <PauseIcon width={18} height={18} />
            ) : (
              <PlayIcon width={18} height={18} />
            )}
          </button>
        ) : null}
      </div>
      {caption ? <figcaption>{caption}</figcaption> : null}
    </figure>
  );
}
