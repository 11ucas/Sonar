import heroZh from '../../docs/readme/zh/hero.gif';
import platformsZh from '../../docs/readme/zh/01-platforms.png';
import searchZh from '../../docs/readme/zh/02-search.gif';
import previewZh from '../../docs/readme/zh/03-preview.gif';
import devicesZh from '../../docs/readme/zh/04-devices.gif';
import storagePresetsZh from '../../docs/readme/zh/04-storage-presets.png';
import storageBrowseZh from '../../docs/readme/zh/04-storage-browse.png';
import gitZh from '../../docs/readme/zh/05-git.gif';
import spaceZh from '../../docs/readme/zh/06-space.gif';
import tagsZh from '../../docs/readme/zh/07-tags.png';

import heroEn from '../../docs/readme/en/hero.gif';
import platformsEn from '../../docs/readme/en/01-platforms.png';
import searchEn from '../../docs/readme/en/02-search.gif';
import previewEn from '../../docs/readme/en/03-preview.gif';
import devicesEn from '../../docs/readme/en/04-devices.gif';
import storagePresetsEn from '../../docs/readme/en/04-storage-presets.png';
import storageBrowseEn from '../../docs/readme/en/04-storage-browse.png';
import gitEn from '../../docs/readme/en/05-git.gif';
import spaceEn from '../../docs/readme/en/06-space.gif';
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

const readmeAssets: Record<Lang, Record<AssetKey, string>> = {
  zh: {
    hero: heroZh,
    platforms: platformsZh,
    search: searchZh,
    preview: previewZh,
    devices: devicesZh,
    storagePresets: storagePresetsZh,
    storageBrowse: storageBrowseZh,
    git: gitZh,
    space: spaceZh,
    tags: tagsZh,
  },
  en: {
    hero: heroEn,
    platforms: platformsEn,
    search: searchEn,
    preview: previewEn,
    devices: devicesEn,
    storagePresets: storagePresetsEn,
    storageBrowse: storageBrowseEn,
    git: gitEn,
    space: spaceEn,
    tags: tagsEn,
  },
};

export function getAssets(lang: Lang): Record<AssetKey, string> {
  return readmeAssets[lang];
}
