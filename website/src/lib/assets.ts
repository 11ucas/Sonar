import { MEDIA_MANIFEST } from "@/generated/media-manifest";
import { assetPath } from "./utils";
import type { Lang } from "./site";

export type AssetKey =
  | "hero"
  | "connect"
  | "preview"
  | "quickjump"
  | "history"
  | "mcp"
  | "mount";

const ASSET_FILES: Record<AssetKey, string> = {
  hero: "v1-hero.jpg",
  connect: "v1-connect.jpg",
  preview: "v1-preview.jpg",
  quickjump: "v1-quickjump.jpg",
  history: "v1-history.jpg",
  mcp: "v1-mcp.jpg",
  mount: "v1-mount.jpg",
};

export const CAPTURE_WIDTH = 1600;
export const CAPTURE_HEIGHT = 1018;

const STATIC_BASE = (process.env.NEXT_PUBLIC_STATIC_BASE ?? "").replace(/\/+$/, "");
const manifest = MEDIA_MANIFEST as Record<Lang, Record<string, string>>;

export function assetUrl(lang: Lang, key: AssetKey): string {
  const file = ASSET_FILES[key];
  const hashed = manifest[lang]?.[file] ?? file;
  const path = `/media/${lang}/${hashed}`;
  if (!STATIC_BASE) return assetPath(path);
  return `${STATIC_BASE}${path}`;
}
