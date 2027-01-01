import { MEDIA_MANIFEST } from "@/generated/media-manifest";
import { assetPath } from "./utils";
import type { Lang } from "./site";

export type VideoKey = "hero" | "devices" | "preview" | "search";
export type AssetKey = "mcp";

export interface VideoAsset {
  src: string;
  poster: string;
  width: number;
  height: number;
}

const VIDEO_FILES: Record<VideoKey, { video: string; poster: string }> = {
  hero: { video: "hero.mp4", poster: "hero-poster.jpg" },
  devices: { video: "04-devices.mp4", poster: "04-devices-poster.jpg" },
  preview: { video: "03-preview.mp4", poster: "03-preview-poster.jpg" },
  search: { video: "02-search.mp4", poster: "02-search-poster.jpg" },
};

const ASSET_FILES: Record<AssetKey, string> = {
  mcp: "v1-mcp.jpg",
};

export const CAPTURE_WIDTH = 1600;
export const CAPTURE_HEIGHT = 1018;
export const VIDEO_WIDTH = 1200;
export const VIDEO_HEIGHT = 764;

const STATIC_BASE = (process.env.NEXT_PUBLIC_STATIC_BASE ?? "").replace(/\/+$/, "");
const manifest = MEDIA_MANIFEST as Record<Lang, Record<string, string>>;

function mediaUrl(lang: Lang, file: string): string {
  const hashed = manifest[lang]?.[file] ?? file;
  const path = `/media/${lang}/${hashed}`;
  if (!STATIC_BASE) return assetPath(path);
  return `${STATIC_BASE}${path}`;
}

export function assetUrl(lang: Lang, key: AssetKey): string {
  return mediaUrl(lang, ASSET_FILES[key]);
}

export function videoAsset(lang: Lang, key: VideoKey): VideoAsset {
  const files = VIDEO_FILES[key];
  return {
    src: mediaUrl(lang, files.video),
    poster: mediaUrl(lang, files.poster),
    width: VIDEO_WIDTH,
    height: VIDEO_HEIGHT,
  };
}
