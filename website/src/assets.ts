import mainZhDark from '../../docs/screenshots/main-zh-dark.png';
import mainDark from '../../docs/screenshots/main-dark.png';
import mainLightSplit from '../../docs/screenshots/main-light-split.png';
import quickJumpDark from '../../docs/screenshots/quick-jump-dark.png';
import imageGalleryDark from '../../docs/screenshots/image-gallery-dark.png';
import addHostModalDark from '../../docs/screenshots/add-host-modal-dark.png';
import shortcutsZhDark from '../../docs/screenshots/shortcuts-zh-dark.png';
import shortcutsModalDark from '../../docs/screenshots/shortcuts-modal-dark.png';
import gridViewDark from '../../docs/screenshots/grid-view-dark.png';

export type Lang = 'zh' | 'en';
export type Theme = 'dark' | 'light';

export const screenshots = {
  mainZhDark,
  mainDark,
  mainLightSplit,
  quickJumpDark,
  imageGalleryDark,
  addHostModalDark,
  shortcutsZhDark,
  shortcutsModalDark,
  gridViewDark,
} as const;

export function pickMainScreenshot(lang: Lang, theme: Theme): string {
  if (theme === 'light') {
    return screenshots.mainLightSplit;
  }
  return lang === 'zh' ? screenshots.mainZhDark : screenshots.mainDark;
}

export function pickShortcutsScreenshot(lang: Lang): string {
  return lang === 'zh' ? screenshots.shortcutsZhDark : screenshots.shortcutsModalDark;
}
