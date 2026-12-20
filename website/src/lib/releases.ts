export type PlatformOS = 'macos' | 'windows' | 'linux' | 'android' | 'unknown';
export type PlatformArch = 'arm64' | 'x64';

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

const REPO = '11ucas/Sonar';

function release(tag: string, version: string, prerelease: boolean, assets: string[]): ReleaseInfo {
  return {
    tag,
    version,
    prerelease,
    htmlUrl: `https://github.com/${REPO}/releases/tag/${tag}`,
    assets,
  };
}

export const FALLBACK_RELEASES: ReleaseSet = {
  latest: release('v0.4.7-rc.812f70f', '0.4.7-rc.812f70f', true, [
    'SHA256SUMS.txt',
    'Sonar-0.4.7-rc.812f70f-android.apk',
    'Sonar-0.4.7-rc.812f70f-darwin-amd64.dmg',
    'Sonar-0.4.7-rc.812f70f-darwin-amd64.zip',
    'Sonar-0.4.7-rc.812f70f-darwin-arm64.dmg',
    'Sonar-0.4.7-rc.812f70f-darwin-arm64.zip',
    'sonar-0.4.7-rc.812f70f-linux-amd64.tar.gz',
    'sonar-0.4.7-rc.812f70f-linux-arm64.tar.gz',
    'Sonar-0.4.7-rc.812f70f-windows-amd64.zip',
    'Sonar-0.4.7-rc.812f70f-windows-arm64.zip',
  ]),
  stable: release('v0.4.6', '0.4.6', false, [
    'SHA256SUMS.txt',
    'Sonar-0.4.6-darwin-amd64.dmg',
    'Sonar-0.4.6-darwin-amd64.zip',
    'Sonar-0.4.6-darwin-arm64.dmg',
    'Sonar-0.4.6-darwin-arm64.zip',
    'sonar-0.4.6-linux-amd64.tar.gz',
    'sonar-0.4.6-linux-arm64.tar.gz',
  ]),
};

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

export function getDownloadUrl(release: ReleaseInfo, os: PlatformOS, arch: PlatformArch): string | null {
  switch (os) {
    case 'macos':
      return findAsset(release, [`-darwin-${arch === 'arm64' ? 'arm64' : 'amd64'}.dmg`, `-darwin-${arch === 'arm64' ? 'arm64' : 'amd64'}.zip`]);
    case 'windows':
      return findAsset(release, [
        `-windows-${arch === 'arm64' ? 'arm64' : 'amd64'}-setup.exe`,
        `-windows-${arch === 'arm64' ? 'arm64' : 'amd64'}.zip`,
      ]);
    case 'linux':
      return findAsset(release, [`-linux-${arch === 'arm64' ? 'arm64' : 'amd64'}.tar.gz`]);
    case 'android':
      return findAsset(release, ['-android.apk']);
    default:
      return null;
  }
}

function detectMacArch(): PlatformArch {
  try {
    const canvas = document.createElement('canvas');
    const gl = (canvas.getContext('webgl') ?? canvas.getContext('experimental-webgl')) as WebGLRenderingContext | null;
    if (gl) {
      const ext = gl.getExtension('WEBGL_debug_renderer_info');
      const renderer = ext ? gl.getParameter(ext.UNMASKED_RENDERER_WEBGL) : gl.getParameter(gl.RENDERER);
      const text = String(renderer ?? '');
      if (/intel|amd|radeon/i.test(text)) return 'x64';
      if (/apple|metal|m[1-4]/i.test(text)) return 'arm64';
    }
  } catch {
    // ignore WebGL restrictions
  }
  return 'arm64';
}

export function detectPlatformSync(): DetectedPlatform {
  const ua = navigator.userAgent || '';
  const platform = (navigator as Navigator & { userAgentData?: { platform?: string } }).userAgentData?.platform || navigator.platform || '';
  if (/android/i.test(ua)) return { os: 'android', arch: 'arm64' };
  if (/win/i.test(platform) || /Windows/i.test(ua)) return { os: 'windows', arch: 'x64' };
  if (/mac/i.test(platform) || /Mac OS X/i.test(ua)) return { os: 'macos', arch: detectMacArch() };
  if (/linux/i.test(platform) || /Linux/i.test(ua)) return { os: 'linux', arch: 'x64' };
  return { os: 'unknown', arch: 'x64' };
}

export async function refinePlatform(platform: DetectedPlatform): Promise<DetectedPlatform> {
  const uaData = (navigator as Navigator & {
    userAgentData?: {
      platform?: string;
      getHighEntropyValues?: (hints: string[]) => Promise<{ architecture?: string; bitness?: string; platform?: string }>;
    };
  }).userAgentData;
  if (!uaData?.getHighEntropyValues) return platform;
  try {
    const hints = await uaData.getHighEntropyValues(['architecture', 'bitness', 'platform']);
    const plat = (hints.platform || uaData.platform || '').toLowerCase();
    let os = platform.os;
    if (plat.includes('mac')) os = 'macos';
    else if (plat.includes('win')) os = 'windows';
    else if (plat.includes('android')) os = 'android';
    else if (plat.includes('linux')) os = 'linux';
    let arch = platform.arch;
    if (hints.architecture === 'arm') arch = 'arm64';
    else if (hints.architecture === 'x86') arch = 'x64';
    return { os, arch };
  } catch {
    return platform;
  }
}

interface ApiRelease {
  tag_name: string;
  name: string;
  prerelease: boolean;
  draft: boolean;
  html_url: string;
  published_at: string | null;
  created_at: string;
  assets: Array<{ name: string }>;
}

export async function fetchReleaseSet(): Promise<ReleaseSet | null> {
  try {
    const response = await fetch(`https://api.github.com/repos/${REPO}/releases?per_page=30`, {
      headers: { Accept: 'application/vnd.github+json' },
    });
    if (!response.ok) return null;
    const data = (await response.json()) as ApiRelease[];
    if (!Array.isArray(data)) return null;
    const usable = data
      .filter((item) => !item.draft)
      .map((item) => ({
        tag: item.tag_name,
        version: item.tag_name.replace(/^v/i, ''),
        prerelease: item.prerelease,
        htmlUrl: item.html_url,
        assets: Array.isArray(item.assets) ? item.assets.map((asset) => asset.name) : [],
        time: Date.parse(item.published_at ?? item.created_at ?? '') || 0,
      }))
      .sort((a, b) => b.time - a.time);
    const latest = usable[0];
    const stable = usable.find((item) => !item.prerelease);
    if (!latest || !stable) return null;
    const strip = (item: (typeof usable)[number]): ReleaseInfo => ({
      tag: item.tag,
      version: item.version,
      prerelease: item.prerelease,
      htmlUrl: item.htmlUrl,
      assets: item.assets,
    });
    return { latest: strip(latest), stable: strip(stable) };
  } catch {
    return null;
  }
}
