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

function mediaBase(lang: Lang): string {
  return assetPath(`/media/${lang}`);
}

const readmeAssets: Record<Lang, Record<AssetKey, MediaAsset>> = {
  zh: {
    hero: { kind: 'video', src: `${mediaBase('zh')}/hero.mp4`, poster: `${mediaBase('zh')}/hero-poster.jpg` },
    platforms: { kind: 'image', src: `${mediaBase('zh')}/01-platforms.png` },
    search: { kind: 'video', src: `${mediaBase('zh')}/02-search.mp4`, poster: `${mediaBase('zh')}/02-search-poster.jpg` },
    preview: { kind: 'video', src: `${mediaBase('zh')}/03-preview.mp4`, poster: `${mediaBase('zh')}/03-preview-poster.jpg` },
    devices: { kind: 'video', src: `${mediaBase('zh')}/04-devices.mp4`, poster: `${mediaBase('zh')}/04-devices-poster.jpg` },
    storagePresets: { kind: 'image', src: `${mediaBase('zh')}/04-storage-presets.png` },
    storageBrowse: { kind: 'image', src: `${mediaBase('zh')}/04-storage-browse.png` },
    git: { kind: 'video', src: `${mediaBase('zh')}/05-git.mp4`, poster: `${mediaBase('zh')}/05-git-poster.jpg` },
    space: { kind: 'video', src: `${mediaBase('zh')}/06-space.mp4`, poster: `${mediaBase('zh')}/06-space-poster.jpg` },
    tags: { kind: 'image', src: `${mediaBase('zh')}/07-tags.png` },
  },
  en: {
    hero: { kind: 'video', src: `${mediaBase('en')}/hero.mp4`, poster: `${mediaBase('en')}/hero-poster.jpg` },
    platforms: { kind: 'image', src: `${mediaBase('en')}/01-platforms.png` },
    search: { kind: 'video', src: `${mediaBase('en')}/02-search.mp4`, poster: `${mediaBase('en')}/02-search-poster.jpg` },
    preview: { kind: 'video', src: `${mediaBase('en')}/03-preview.mp4`, poster: `${mediaBase('en')}/03-preview-poster.jpg` },
    devices: { kind: 'video', src: `${mediaBase('en')}/04-devices.mp4`, poster: `${mediaBase('en')}/04-devices-poster.jpg` },
    storagePresets: { kind: 'image', src: `${mediaBase('en')}/04-storage-presets.png` },
    storageBrowse: { kind: 'image', src: `${mediaBase('en')}/04-storage-browse.png` },
    git: { kind: 'video', src: `${mediaBase('en')}/05-git.mp4`, poster: `${mediaBase('en')}/05-git-poster.jpg` },
    space: { kind: 'video', src: `${mediaBase('en')}/06-space.mp4`, poster: `${mediaBase('en')}/06-space-poster.jpg` },
    tags: { kind: 'image', src: `${mediaBase('en')}/07-tags.png` },
  },
};

export function getAssets(lang: Lang): Record<AssetKey, MediaAsset> {
  return readmeAssets[lang];
}
