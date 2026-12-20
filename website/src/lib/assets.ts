import { assetPath } from './utils';

export type Lang = 'zh' | 'en';
export type Theme = 'dark' | 'light';

export type AssetKey =
  | 'hero'
  | 'platforms'
  | 'search'
  | 'preview'
  | 'devices'
  | 'storagePresets'
  | 'storageBrowse'
  | 'git'
  | 'space'
  | 'tags';

export type MediaAsset =
  | { kind: 'image'; src: string }
  | { kind: 'video'; src: string; poster: string };

// All website videos share this output size (1320x840 window capture scaled to 1200 wide).
export const VIDEO_WIDTH = 1200;
export const VIDEO_HEIGHT = 764;

const STATIC_BASE = (process.env.NEXT_PUBLIC_STATIC_BASE ?? '').replace(/\/+$/, '');
const STATIC_VERSION = process.env.NEXT_PUBLIC_STATIC_VERSION ?? '';

function mediaUrl(lang: Lang, file: string): string {
  const path = `/media/${lang}/${file}`;
  if (!STATIC_BASE) return assetPath(path);
  const url = `${STATIC_BASE}${path}`;
  return STATIC_VERSION ? `${url}?v=${encodeURIComponent(STATIC_VERSION)}` : url;
}

function video(lang: Lang, name: string): MediaAsset {
  return {
    kind: 'video',
    src: mediaUrl(lang, `${name}.mp4`),
    poster: mediaUrl(lang, `${name}-poster.jpg`),
  };
}

function image(lang: Lang, file: string): MediaAsset {
  return { kind: 'image', src: mediaUrl(lang, file) };
}

const readmeAssets: Record<Lang, Record<AssetKey, MediaAsset>> = {
  zh: {
    hero: video('zh', 'hero'),
    platforms: image('zh', '01-platforms.png'),
    search: video('zh', '02-search'),
    preview: video('zh', '03-preview'),
    devices: video('zh', '04-devices'),
    storagePresets: image('zh', '04-storage-presets.png'),
    storageBrowse: image('zh', '04-storage-browse.png'),
    git: video('zh', '05-git'),
    space: video('zh', '06-space'),
    tags: image('zh', '07-tags.png'),
  },
  en: {
    hero: video('en', 'hero'),
    platforms: image('en', '01-platforms.png'),
    search: video('en', '02-search'),
    preview: video('en', '03-preview'),
    devices: video('en', '04-devices'),
    storagePresets: image('en', '04-storage-presets.png'),
    storageBrowse: image('en', '04-storage-browse.png'),
    git: video('en', '05-git'),
    space: video('en', '06-space'),
    tags: image('en', '07-tags.png'),
  },
};

export function getAssets(lang: Lang): Record<AssetKey, MediaAsset> {
  return readmeAssets[lang];
}
