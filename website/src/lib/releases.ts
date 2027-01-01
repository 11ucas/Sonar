import GENERATED_RELEASES from "@/generated/releases.json";

export type PlatformOS = "macos" | "windows" | "linux" | "android" | "ios" | "unknown";
export type PlatformArch = "arm64" | "x64";

export interface DetectedPlatform {
  os: PlatformOS;
  arch: PlatformArch;
}

export interface ReleaseInfo {
  tag: string;
  version: string;
  prerelease: boolean;
  htmlUrl: string;
  assets: string[];
}

export interface ReleaseSet {
  latest: ReleaseInfo;
  stable: ReleaseInfo;
}

const REPO = "11ucas/Sonar";

// Generated at build time by scripts/sync-releases.mjs. When the GitHub API is
// unavailable the script falls back to releases.baseline.json.
export const FALLBACK_RELEASES: ReleaseSet = GENERATED_RELEASES as ReleaseSet;

export function assetUrl(release: ReleaseInfo, fileName: string): string {
  return `https://github.com/${REPO}/releases/download/${encodeURIComponent(release.tag)}/${encodeURIComponent(fileName)}`;
}

function findAsset(release: ReleaseInfo, suffixes: string[]): string | null {
  for (const suffix of suffixes) {
    const match = release.assets.find((name) => name.endsWith(suffix));
    if (match) return assetUrl(release, match);
  }
  return null;
}

export function getDownloadUrl(
  release: ReleaseInfo,
  os: PlatformOS,
  arch: PlatformArch,
): string | null {
  switch (os) {
    case "macos":
      return findAsset(release, [
        `-darwin-${arch === "arm64" ? "arm64" : "amd64"}.dmg`,
        `-darwin-${arch === "arm64" ? "arm64" : "amd64"}.zip`,
      ]);
    case "windows":
      return findAsset(release, [
        `-windows-${arch === "arm64" ? "arm64" : "amd64"}-setup.exe`,
        `-windows-${arch === "arm64" ? "arm64" : "amd64"}.zip`,
      ]);
    case "linux":
      return findAsset(release, [`-linux-${arch === "arm64" ? "arm64" : "amd64"}.tar.gz`]);
    case "android":
      return findAsset(release, ["-android.apk"]);
    case "ios":
    default:
      return null;
  }
}

function detectMacArch(): PlatformArch {
  try {
    const canvas = document.createElement("canvas");
    const gl = (canvas.getContext("webgl") ??
      canvas.getContext("experimental-webgl")) as WebGLRenderingContext | null;
    if (gl) {
      const ext = gl.getExtension("WEBGL_debug_renderer_info");
      const renderer = ext ? gl.getParameter(ext.UNMASKED_RENDERER_WEBGL) : gl.getParameter(gl.RENDERER);
      const text = String(renderer ?? "");
      if (/intel|amd|radeon/i.test(text)) return "x64";
      if (/apple|metal|m[1-4]/i.test(text)) return "arm64";
    }
  } catch {
    // WebGL can be unavailable in hardened browsers.
  }
  return "arm64";
}

export function detectPlatformSync(): DetectedPlatform {
  const ua = navigator.userAgent || "";
  const platform =
    (navigator as Navigator & { userAgentData?: { platform?: string } }).userAgentData?.platform ||
    navigator.platform ||
    "";
  if (/android/i.test(ua)) return { os: "android", arch: "arm64" };
  if (/iphone|ipad|ipod/i.test(ua)) return { os: "ios", arch: "arm64" };
  if (/win/i.test(platform) || /Windows/i.test(ua)) return { os: "windows", arch: "x64" };
  if (/mac/i.test(platform) || /Mac OS X/i.test(ua)) return { os: "macos", arch: detectMacArch() };
  if (/linux/i.test(platform) || /Linux/i.test(ua)) return { os: "linux", arch: "x64" };
  return { os: "unknown", arch: "x64" };
}

export async function refinePlatform(platform: DetectedPlatform): Promise<DetectedPlatform> {
  const uaData = (
    navigator as Navigator & {
      userAgentData?: {
        platform?: string;
        getHighEntropyValues?: (
          hints: string[],
        ) => Promise<{ architecture?: string; bitness?: string; platform?: string }>;
      };
    }
  ).userAgentData;
  if (!uaData?.getHighEntropyValues) return platform;
  try {
    const hints = await uaData.getHighEntropyValues(["architecture", "bitness", "platform"]);
    const plat = (hints.platform || uaData.platform || "").toLowerCase();
    let os = platform.os;
    if (plat.includes("mac")) os = "macos";
    else if (plat.includes("win")) os = "windows";
    else if (plat.includes("android")) os = "android";
    else if (plat.includes("ios")) os = "ios";
    else if (plat.includes("linux")) os = "linux";
    let arch = platform.arch;
    if (hints.architecture === "arm") arch = "arm64";
    else if (hints.architecture === "x86") arch = "x64";
    return { os, arch };
  } catch {
    return platform;
  }
}

const BASE_PATH = (process.env.NEXT_PUBLIC_BASE_PATH ?? "").replace(/\/+$/, "");

function isReleaseInfo(value: unknown): value is ReleaseInfo {
  if (!value || typeof value !== "object") return false;
  const item = value as Record<string, unknown>;
  return (
    typeof item.tag === "string" &&
    typeof item.version === "string" &&
    typeof item.prerelease === "boolean" &&
    typeof item.htmlUrl === "string" &&
    Array.isArray(item.assets) &&
    item.assets.every((asset) => typeof asset === "string")
  );
}

function parseReleaseSet(value: unknown): ReleaseSet | null {
  if (!value || typeof value !== "object") return null;
  const data = value as Record<string, unknown>;
  if (!isReleaseInfo(data.latest) || !isReleaseInfo(data.stable)) return null;
  return { latest: data.latest, stable: data.stable };
}

// Release data is regenerated by scripts/sync-releases.mjs on every Pages
// deployment and served from the same origin, avoiding unauthenticated GitHub
// API rate limits.
export async function fetchReleaseSet(): Promise<ReleaseSet | null> {
  try {
    const response = await fetch(`${BASE_PATH}/releases.json?v=${Date.now()}`, {
      cache: "no-store",
      headers: { Accept: "application/json" },
    });
    if (!response.ok) return null;
    return parseReleaseSet(await response.json());
  } catch {
    return null;
  }
}
