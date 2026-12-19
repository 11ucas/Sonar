import heroZh from '../../docs/readme/zh/hero.mp4';
import heroPosterZh from '../../docs/readme/zh/hero-poster.jpg';
import platformsZh from '../../docs/readme/zh/01-platforms.png';
import searchZh from '../../docs/readme/zh/02-search.mp4';
import searchPosterZh from '../../docs/readme/zh/02-search-poster.jpg';
import previewZh from '../../docs/readme/zh/03-preview.mp4';
import previewPosterZh from '../../docs/readme/zh/03-preview-poster.jpg';
import devicesZh from '../../docs/readme/zh/04-devices.mp4';
import devicesPosterZh from '../../docs/readme/zh/04-devices-poster.jpg';
import storagePresetsZh from '../../docs/readme/zh/04-storage-presets.png';
import storageBrowseZh from '../../docs/readme/zh/04-storage-browse.png';
import gitZh from '../../docs/readme/zh/05-git.mp4';
import gitPosterZh from '../../docs/readme/zh/05-git-poster.jpg';
import spaceZh from '../../docs/readme/zh/06-space.mp4';
import spacePosterZh from '../../docs/readme/zh/06-space-poster.jpg';
import tagsZh from '../../docs/readme/zh/07-tags.png';

import heroEn from '../../docs/readme/en/hero.mp4';
import heroPosterEn from '../../docs/readme/en/hero-poster.jpg';
import platformsEn from '../../docs/readme/en/01-platforms.png';
import searchEn from '../../docs/readme/en/02-search.mp4';
import searchPosterEn from '../../docs/readme/en/02-search-poster.jpg';
import previewEn from '../../docs/readme/en/03-preview.mp4';
import previewPosterEn from '../../docs/readme/en/03-preview-poster.jpg';
import devicesEn from '../../docs/readme/en/04-devices.mp4';
import devicesPosterEn from '../../docs/readme/en/04-devices-poster.jpg';
import storagePresetsEn from '../../docs/readme/en/04-storage-presets.png';
import storageBrowseEn from '../../docs/readme/en/04-storage-browse.png';
import gitEn from '../../docs/readme/en/05-git.mp4';
import gitPosterEn from '../../docs/readme/en/05-git-poster.jpg';
import spaceEn from '../../docs/readme/en/06-space.mp4';
import spacePosterEn from '../../docs/readme/en/06-space-poster.jpg';
import tagsEn from '../../docs/readme/en/07-tags.png';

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

const readmeAssets: Record<Lang, Record<AssetKey, MediaAsset>> = {
  zh: {
    hero: { kind: 'video', src: heroZh, poster: heroPosterZh },
    platforms: { kind: 'image', src: platformsZh },
    search: { kind: 'video', src: searchZh, poster: searchPosterZh },
    preview: { kind: 'video', src: previewZh, poster: previewPosterZh },
    devices: { kind: 'video', src: devicesZh, poster: devicesPosterZh },
    storagePresets: { kind: 'image', src: storagePresetsZh },
    storageBrowse: { kind: 'image', src: storageBrowseZh },
    git: { kind: 'video', src: gitZh, poster: gitPosterZh },
    space: { kind: 'video', src: spaceZh, poster: spacePosterZh },
    tags: { kind: 'image', src: tagsZh },
  },
  en: {
    hero: { kind: 'video', src: heroEn, poster: heroPosterEn },
    platforms: { kind: 'image', src: platformsEn },
    search: { kind: 'video', src: searchEn, poster: searchPosterEn },
    preview: { kind: 'video', src: previewEn, poster: previewPosterEn },
    devices: { kind: 'video', src: devicesEn, poster: devicesPosterEn },
    storagePresets: { kind: 'image', src: storagePresetsEn },
    storageBrowse: { kind: 'image', src: storageBrowseEn },
    git: { kind: 'video', src: gitEn, poster: gitPosterEn },
    space: { kind: 'video', src: spaceEn, poster: spacePosterEn },
    tags: { kind: 'image', src: tagsEn },
  },
};

export function getAssets(lang: Lang): Record<AssetKey, MediaAsset> {
  return readmeAssets[lang];
}
