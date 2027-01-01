"use client";

import { useEffect, useState } from "react";
import { ArrowDownIcon } from "./icons";
import {
  detectPlatformSync,
  getDownloadUrl,
  refinePlatform,
  type DetectedPlatform,
  type ReleaseSet,
} from "@/lib/releases";
import type { DownloadOS } from "@/lib/content";

interface HeroDownloadProps {
  releaseSet: ReleaseSet;
  fallbackLabel: string;
  labels: Record<DownloadOS, string>;
}

export function HeroDownload({ releaseSet, fallbackLabel, labels }: HeroDownloadProps) {
  const [platform, setPlatform] = useState<DetectedPlatform | null>(null);

  useEffect(() => {
    let active = true;
    const detected = detectPlatformSync();
    setPlatform(detected);
    void refinePlatform(detected).then((refined) => {
      if (active) setPlatform(refined);
    });
    return () => {
      active = false;
    };
  }, []);

  const href = platform ? getDownloadUrl(releaseSet.stable, platform.os, platform.arch) : null;
  const label =
    platform && platform.os !== "unknown" ? labels[platform.os] : fallbackLabel;

  return (
    <a className="button button-primary hero-primary" href={href ?? "#download"}>
      {label}
      <ArrowDownIcon width={18} height={18} />
    </a>
  );
}
