import './styles.css';
import {
  type Lang,
  type Theme,
  pickAiSettingsScreenshot,
  pickMainScreenshot,
  pickShortcutsScreenshot,
  screenshots,
} from './assets';
import { contentByLang } from './i18n';

interface AppState {
  lang: Lang;
  theme: Theme;
  installTabId: string;
  heroPreviewId: 'workspace' | 'quickjump' | 'gallery';
  prefixIdx: number;
  mobileMenuOpen: boolean;
  paletteOpen: boolean;
  paletteQuery: string;
  paletteIndex: number;
  lightbox: { src: string; caption: string } | null;
}

const GITHUB_URL = 'https://github.com/11ucas/Sonar';
const RELEASES_URL = 'https://github.com/11ucas/Sonar/releases';
const ISSUES_URL = 'https://github.com/11ucas/Sonar/issues';
const DOCS_URL = 'https://github.com/11ucas/Sonar/blob/main/README.md';
const ARCH_DOCS_URL = 'https://github.com/11ucas/Sonar/blob/main/docs/architecture.md';

function getInitialLang(): Lang {
  try {
    const saved = localStorage.getItem('sonar-site-lang');
    if (saved === 'zh' || saved === 'en') return saved;
  } catch {
    // ignore storage errors
  }
  return 'zh';
}

function getInitialTheme(): Theme {
  const attr = document.documentElement.dataset.theme;
  return attr === 'light' ? 'light' : 'dark';
}

const state: AppState = {
  lang: getInitialLang(),
  theme: getInitialTheme(),
  installTabId: 'macos',
  heroPreviewId: 'workspace',
  prefixIdx: 0,
  mobileMenuOpen: false,
  paletteOpen: false,
  paletteQuery: '',
  paletteIndex: 0,
  lightbox: null,
};

function esc(value: string): string {
  return value
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#39;');
}

function renderSonarLogoSvg(prefix: string): string {
  return `
<svg class="brand-icon" viewBox="0 0 512 512" fill="none" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
  <defs>
    <clipPath id="${prefix}-sq">
      <path d="M 148 24 L 364 24 C 424 24 452 24 470 42 C 488 60 488 88 488 148 L 488 364 C 488 424 488 452 470 470 C 452 488 424 488 364 488 L 148 488 C 88 488 60 488 42 470 C 24 452 24 424 24 364 L 24 148 C 24 88 24 60 42 42 C 60 24 88 24 148 24 Z"/>
    </clipPath>
    <linearGradient id="${prefix}-bg" x1="0.1" y1="0" x2="0.85" y2="1">
      <stop offset="0%" stop-color="#36B6FF"/>
      <stop offset="50%" stop-color="#1774F4"/>
      <stop offset="100%" stop-color="#1A3DB8"/>
    </linearGradient>
    <linearGradient id="${prefix}-card-v" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0%" stop-color="#C4B5FD"/>
      <stop offset="100%" stop-color="#7C3AED"/>
    </linearGradient>
    <linearGradient id="${prefix}-card-t" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0%" stop-color="#6EE7B7"/>
      <stop offset="100%" stop-color="#0D9488"/>
    </linearGradient>
    <linearGradient id="${prefix}-card-w" x1="0.5" y1="0" x2="0.5" y2="1">
      <stop offset="0%" stop-color="#FFFFFF"/>
      <stop offset="100%" stop-color="#D8E8FF"/>
    </linearGradient>
    <linearGradient id="${prefix}-fur" x1="0.2" y1="0" x2="0.8" y2="1">
      <stop offset="0%" stop-color="#FFA94D"/>
      <stop offset="50%" stop-color="#F9692C"/>
      <stop offset="100%" stop-color="#DA3F1C"/>
    </linearGradient>
    <linearGradient id="${prefix}-cheek" x1="0.5" y1="0" x2="0.5" y2="1">
      <stop offset="0%" stop-color="#FFFFFF"/>
      <stop offset="100%" stop-color="#FFEDE0"/>
    </linearGradient>
    <linearGradient id="${prefix}-rim" x1="0.5" y1="0" x2="0.5" y2="1">
      <stop offset="0%" stop-color="#FFFFFF" stop-opacity="0.75"/>
      <stop offset="40%" stop-color="#FFFFFF" stop-opacity="0.14"/>
      <stop offset="100%" stop-color="#0F172A" stop-opacity="0.26"/>
    </linearGradient>
  </defs>
  <g clip-path="url(#${prefix}-sq)">
    <rect x="24" y="24" width="464" height="464" fill="url(#${prefix}-bg)"/>
    <g transform="rotate(-11 256 320)">
      <rect x="86" y="106" width="286" height="230" rx="28" fill="url(#${prefix}-card-t)"/>
      <circle cx="128" cy="144" r="9.5" fill="#FFFFFF" fill-opacity="0.78"/>
      <rect x="150" y="137" width="84" height="14" rx="7" fill="#FFFFFF" fill-opacity="0.55"/>
    </g>
    <g transform="rotate(11 256 320)">
      <rect x="140" y="106" width="286" height="230" rx="28" fill="url(#${prefix}-card-v)"/>
      <circle cx="384" cy="144" r="9.5" fill="#FFFFFF" fill-opacity="0.78"/>
      <rect x="278" y="137" width="84" height="14" rx="7" fill="#FFFFFF" fill-opacity="0.55"/>
    </g>
    <g transform="translate(256 246) scale(0.92) translate(-256 -260)">
      <path d="M 146 226 L 122 102 C 119 88 134 78 147 87 L 222 148 Z" fill="url(#${prefix}-fur)"/>
      <path d="M 154 202 L 139 115 C 138 108 145 104 151 108 L 200 152 Z" fill="#FFECD8"/>
      <path d="M 122 102 C 119 88 134 78 147 87 L 163 99 C 148 107 136 115 126 125 Z" fill="#231D30"/>
      <path d="M 366 226 L 392 98 C 396 84 381 74 368 84 L 290 148 Z" fill="url(#${prefix}-fur)"/>
      <path d="M 358 202 L 375 113 C 377 106 369 101 363 106 L 312 152 Z" fill="#FFECD8"/>
      <path d="M 392 98 C 396 84 381 74 368 84 L 352 96 C 367 104 379 113 388 123 Z" fill="#231D30"/>
      <path d="M 256 138 C 314 138 362 174 378 232 C 394 252 414 274 416 286 C 418 296 404 302 392 304 C 402 314 404 322 394 328 C 378 338 358 358 328 386 C 302 410 278 424 256 424 C 234 424 210 410 184 386 C 154 358 134 338 118 328 C 108 322 110 314 120 304 C 108 302 94 296 96 286 C 98 274 118 252 134 232 C 150 174 198 138 256 138 Z" fill="url(#${prefix}-fur)"/>
      <path d="M 96 286 C 122 274 164 278 202 302 C 228 318 244 332 256 332 C 268 332 284 318 310 302 C 348 278 390 274 416 286 C 418 296 404 302 392 304 C 402 314 404 322 394 328 C 378 338 358 358 328 386 C 302 410 278 424 256 424 C 234 424 210 410 184 386 C 154 358 134 338 118 328 C 108 322 110 314 120 304 C 108 302 94 296 96 286 Z" fill="url(#${prefix}-cheek)"/>
      <path d="M 244 140 C 250 120 262 118 268 138 C 276 126 284 132 278 146 C 266 142 250 142 238 146 Z" fill="#FFA94D"/>
      <ellipse cx="164" cy="316" rx="18" ry="10" fill="#FF6B4A" fill-opacity="0.28"/>
      <ellipse cx="348" cy="316" rx="18" ry="10" fill="#FF6B4A" fill-opacity="0.28"/>
      <ellipse cx="196" cy="252" rx="22" ry="25" fill="#1E1B2E"/>
      <circle cx="189" cy="242" r="8.5" fill="#FFFFFF"/>
      <circle cx="204" cy="260" r="3.8" fill="#FFFFFF" fill-opacity="0.85"/>
      <path d="M 294 254 C 306 236 328 236 340 254" fill="none" stroke="#1E1B2E" stroke-width="11" stroke-linecap="round"/>
      <path d="M 237 306 C 237 298 245 294 256 294 C 267 294 275 298 275 306 C 275 316 264 328 256 328 C 248 328 237 316 237 306 Z" fill="#231D30"/>
      <ellipse cx="250" cy="302" rx="7" ry="3.5" fill="#FFFFFF" fill-opacity="0.58"/>
      <path d="M 256 328 L 256 342" fill="none" stroke="#231D30" stroke-width="7.5" stroke-linecap="round"/>
      <path d="M 224 344 C 236 358 248 356 256 344 C 266 358 286 358 298 338" fill="none" stroke="#231D30" stroke-width="8" stroke-linecap="round" stroke-linejoin="round"/>
    </g>
    <path d="M 60 378 C 60 356 78 338 100 338 L 412 338 C 434 338 452 356 452 378 L 452 488 L 60 488 Z" fill="url(#${prefix}-card-w)"/>
    <path d="M 100 341 L 412 341" fill="none" stroke="#FFFFFF" stroke-width="3" stroke-linecap="round"/>
    <ellipse cx="256" cy="368" rx="92" ry="18" fill="#1E3A8A" fill-opacity="0.10"/>
    <ellipse cx="148" cy="360" rx="34" ry="16" fill="#1E3A8A" fill-opacity="0.14"/>
    <ellipse cx="364" cy="360" rx="34" ry="16" fill="#1E3A8A" fill-opacity="0.14"/>
    <g>
      <rect x="116" y="324" width="64" height="44" rx="22" fill="url(#${prefix}-fur)"/>
      <line x1="138" y1="348" x2="138" y2="364" stroke="#B83214" stroke-width="4" stroke-linecap="round"/>
      <line x1="158" y1="348" x2="158" y2="364" stroke="#B83214" stroke-width="4" stroke-linecap="round"/>
    </g>
    <g>
      <rect x="332" y="324" width="64" height="44" rx="22" fill="url(#${prefix}-fur)"/>
      <line x1="354" y1="348" x2="354" y2="364" stroke="#B83214" stroke-width="4" stroke-linecap="round"/>
      <line x1="374" y1="348" x2="374" y2="364" stroke="#B83214" stroke-width="4" stroke-linecap="round"/>
    </g>
    <line x1="196" y1="426" x2="316" y2="426" stroke="#1E74F4" stroke-opacity="0.28" stroke-width="7" stroke-linecap="round"/>
    <circle cx="196" cy="426" r="11" fill="#34D399" stroke="#FFFFFF" stroke-width="3.5"/>
    <circle cx="256" cy="426" r="11" fill="#1774F4" stroke="#FFFFFF" stroke-width="3.5"/>
    <circle cx="316" cy="426" r="11" fill="#8B5CF6" stroke="#FFFFFF" stroke-width="3.5"/>
  </g>
  <path d="M 148 24 L 364 24 C 424 24 452 24 470 42 C 488 60 488 88 488 148 L 488 364 C 488 424 488 452 470 470 C 452 488 424 488 364 488 L 148 488 C 88 488 60 488 42 470 C 24 452 24 424 24 364 L 24 148 C 24 88 24 60 42 42 C 60 24 88 24 148 24 Z" fill="none" stroke="url(#${prefix}-rim)" stroke-width="4.5"/>
</svg>`;
}

const sonarHeaderLogoSvg = renderSonarLogoSvg('sonar-hdr');
const sonarFooterLogoSvg = renderSonarLogoSvg('sonar-ftr');

const githubIconSvg = `
<svg width="17" height="17" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
  <path d="M12 0C5.37 0 0 5.37 0 12c0 5.31 3.435 9.795 8.205 11.385.6.105.825-.255.825-.57 0-.285-.015-1.23-.015-2.235-3.015.555-3.795-.735-4.035-1.41-.135-.345-.72-1.41-1.23-1.695-.42-.225-1.02-.78-.015-.795.945-.015 1.62.87 1.845 1.23 1.08 1.815 2.805 1.305 3.495.99.105-.78.42-1.305.765-1.605-2.67-.3-5.46-1.335-5.46-5.925 0-1.305.465-2.385 1.23-3.225-.12-.3-.54-1.53.12-3.18 0 0 1.005-.315 3.3 1.23.96-.27 1.98-.405 3-.405s2.04.135 3 .405c2.295-1.56 3.3-1.23 3.3-1.23.66 1.65.24 2.88.12 3.18.765.84 1.23 1.905 1.23 3.225 0 4.605-2.805 5.625-5.475 5.925.435.375.81 1.095.81 2.22 0 1.605-.015 2.895-.015 3.3 0 .315.225.69.825.57A12.02 12.02 0 0 0 24 12c0-6.63-5.37-12-12-12z"/>
</svg>`;

const sunIconSvg = `
<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
  <circle cx="12" cy="12" r="4"/>
  <path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/>
</svg>`;

const moonIconSvg = `
<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
  <path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/>
</svg>`;

const searchIconSvg = `
<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
  <circle cx="11" cy="11" r="8"/>
  <path d="m21 21-4.3-4.3"/>
</svg>`;

const copyIconSvg = `
<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
  <rect width="14" height="14" x="8" y="8" rx="2" ry="2"/>
  <path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>
</svg>`;

function applyTheme(theme: Theme): void {
  state.theme = theme;
  document.documentElement.dataset.theme = theme;
  document.documentElement.classList.toggle('dark', theme === 'dark');
  try {
    localStorage.setItem('sonar-site-theme', theme);
  } catch {
    // ignore
  }
}

function applyLang(lang: Lang): void {
  state.lang = lang;
  document.documentElement.lang = lang === 'zh' ? 'zh-CN' : 'en';
  document.title = contentByLang[lang].metaTitle;
  try {
    localStorage.setItem('sonar-site-lang', lang);
  } catch {
    // ignore
  }
}

async function copyText(text: string, button?: HTMLElement | null): Promise<void> {
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    const textarea = document.createElement('textarea');
    textarea.value = text;
    textarea.style.position = 'fixed';
    textarea.style.opacity = '0';
    document.body.appendChild(textarea);
    textarea.select();
    document.execCommand('copy');
    document.body.removeChild(textarea);
  }

  if (button) {
    const t = contentByLang[state.lang].hero;
    const labelEl = button.querySelector('[data-copy-label]');
    button.classList.add('copied');
    if (labelEl) labelEl.textContent = t.copiedLabel;
    window.setTimeout(() => {
      button.classList.remove('copied');
      if (labelEl) labelEl.textContent = t.copyLabel;
    }, 1500);
  }
}

function getHeroShot(): { src: string; caption: string } {
  const t = contentByLang[state.lang].hero;
  const activeTab = t.previewTabs.find((tab) => tab.id === state.heroPreviewId) ?? t.previewTabs[0];
  if (activeTab.id === 'quickjump') {
    return { src: screenshots.quickJumpDark, caption: activeTab.caption };
  }
  if (activeTab.id === 'gallery') {
    return { src: screenshots.imageGalleryDark, caption: activeTab.caption };
  }
  return { src: pickMainScreenshot(state.lang, state.theme), caption: activeTab.caption };
}

interface PaletteItem {
  id: string;
  group: 'jump' | 'action';
  label: string;
  hint: string;
  keywords: string;
  run: () => void;
}

function getPaletteItems(): PaletteItem[] {
  const t = contentByLang[state.lang];
  return [
    {
      id: 'jump-features',
      group: 'jump',
      label: t.nav.features,
      hint: '#features',
      keywords: 'features gpu search ai preview 核心特性',
      run: () => scrollToSection('#features'),
    },
    {
      id: 'jump-foundation',
      group: 'jump',
      label: t.nav.foundation,
      hint: '#foundation',
      keywords: 'connect mtls ssh s3 r2 go cgo 远程架构',
      run: () => scrollToSection('#foundation'),
    },
    {
      id: 'jump-plugins',
      group: 'jump',
      label: t.nav.plugins,
      hint: '#plugins',
      keywords: 'plugins code markdown pdf media table archive 插件矩阵',
      run: () => scrollToSection('#plugins'),
    },
    {
      id: 'jump-install',
      group: 'jump',
      label: t.nav.install,
      hint: '#install',
      keywords: 'install macos linux build download 安装下载',
      run: () => scrollToSection('#install'),
    },
    {
      id: 'act-copy-mac',
      group: 'action',
      label: t.palette.actions.copyMac,
      hint: 'curl | bash',
      keywords: 'copy macos install curl command 复制安装',
      run: () => {
        void copyText(t.hero.installTabs[0].command);
      },
    },
    {
      id: 'act-copy-linux',
      group: 'action',
      label: t.palette.actions.copyLinux,
      hint: 'install.sh',
      keywords: 'copy linux daemon install command 复制',
      run: () => {
        void copyText(t.hero.installTabs[1].command);
      },
    },
    {
      id: 'act-lang',
      group: 'action',
      label: t.palette.actions.toggleLang,
      hint: state.lang === 'zh' ? 'EN' : '中文',
      keywords: 'language english chinese 中文 英文 切换语言',
      run: () => {
        applyLang(state.lang === 'zh' ? 'en' : 'zh');
      },
    },
    {
      id: 'act-theme',
      group: 'action',
      label: t.palette.actions.toggleTheme,
      hint: state.theme === 'dark' ? 'Light' : 'Dark',
      keywords: 'theme dark light appearance 主题 深色 浅色',
      run: () => {
        applyTheme(state.theme === 'dark' ? 'light' : 'dark');
      },
    },
    {
      id: 'act-github',
      group: 'action',
      label: t.palette.actions.openGithub,
      hint: 'github.com',
      keywords: 'github repo source code 仓库',
      run: () => {
        window.open(GITHUB_URL, '_blank', 'noopener,noreferrer');
      },
    },
    {
      id: 'act-releases',
      group: 'action',
      label: t.palette.actions.openReleases,
      hint: 'v0.3.0',
      keywords: 'releases dmg zip tarball download 下载',
      run: () => {
        window.open(RELEASES_URL, '_blank', 'noopener,noreferrer');
      },
    },
  ];
}

function getFilteredPaletteItems(): PaletteItem[] {
  const q = state.paletteQuery.trim().toLowerCase();
  const items = getPaletteItems();
  if (!q) return items;
  return items.filter(
    (item) =>
      item.label.toLowerCase().includes(q) ||
      item.hint.toLowerCase().includes(q) ||
      item.keywords.toLowerCase().includes(q),
  );
}

function scrollToSection(selector: string): void {
  const el = document.querySelector(selector);
  if (el) {
    el.scrollIntoView({ behavior: 'smooth' });
  }
}

function render(): void {
  const t = contentByLang[state.lang];
  const activeInstall =
    t.hero.installTabs.find((tab) => tab.id === state.installTabId) ?? t.hero.installTabs[0];
  const heroShot = getHeroShot();
  const activePrefix = t.coreSection.cards[1].prefixes[state.prefixIdx] ?? t.coreSection.cards[1].prefixes[0];
  const mainCardShot = pickMainScreenshot(state.lang, state.theme);
  const aiSettingsShot = pickAiSettingsScreenshot(state.lang);
  const shortcutsShot = pickShortcutsScreenshot(state.lang);

  const foundationShotMap = {
    addHost: screenshots.addHostModalDark,
    aiSettings: aiSettingsShot,
    shortcuts: shortcutsShot,
    grid: screenshots.gridViewDark,
  } as const;

  const appEl = document.getElementById('app');
  if (!appEl) return;

  appEl.innerHTML = `
    <div class="site-header-wrap">
      <header class="wrapper site-header">
        <div class="header-left">
          <a href="#top" class="brand-link">
            ${sonarHeaderLogoSvg}
            <span>Sonar</span>
            <span class="version-pill mono">v0.3.0</span>
          </a>
          <nav class="nav-links" aria-label="Primary Navigation">
            <a class="nav-link" href="#features">${esc(t.nav.features)}</a>
            <a class="nav-link" href="#foundation">${esc(t.nav.foundation)}</a>
            <a class="nav-link" href="#plugins">${esc(t.nav.plugins)}</a>
            <a class="nav-link" href="#install">${esc(t.nav.install)}</a>
            <a class="nav-link" href="${DOCS_URL}" target="_blank" rel="noopener noreferrer">${esc(t.nav.docs)}</a>
            <a class="nav-link" href="${RELEASES_URL}" target="_blank" rel="noopener noreferrer">${esc(t.nav.releases)}</a>
          </nav>
        </div>

        <div class="header-actions">
          <button type="button" class="quick-jump-btn" data-open-palette>
            ${searchIconSvg}
            <span>${esc(t.nav.quickJumpLabel)}</span>
            <span class="kbd mono">⌘K</span>
          </button>
          <button type="button" class="icon-btn mono" data-toggle-lang aria-label="Switch Language">
            ${esc(t.nav.langToggle)}
          </button>
          <button
            type="button"
            class="icon-btn"
            data-toggle-theme
            aria-label="${esc(state.theme === 'dark' ? t.nav.themeToLight : t.nav.themeToDark)}"
            title="${esc(state.theme === 'dark' ? t.nav.themeToLight : t.nav.themeToDark)}"
          >
            ${state.theme === 'dark' ? sunIconSvg : moonIconSvg}
          </button>
          <a
            class="icon-btn"
            href="${GITHUB_URL}"
            target="_blank"
            rel="noopener noreferrer"
            aria-label="GitHub"
          >
            ${githubIconSvg}
          </a>
          <button
            type="button"
            class="icon-btn mobile-menu-btn"
            data-toggle-mobile-menu
            aria-expanded="${state.mobileMenuOpen ? 'true' : 'false'}"
            aria-label="Toggle Menu"
          >
            <svg width="18" height="14" viewBox="0 0 18 14" fill="none" stroke="currentColor" stroke-width="1.6">
              <path d="M0 2h18M0 7h18M0 12h18"/>
            </svg>
          </button>
        </div>
      </header>
      <div class="wrapper tick-anchor tick-left tick-right"></div>
      <div class="wrapper mobile-drawer ${state.mobileMenuOpen ? 'open' : ''}">
        <a class="nav-link" href="#features" data-close-mobile>${esc(t.nav.features)}</a>
        <a class="nav-link" href="#foundation" data-close-mobile>${esc(t.nav.foundation)}</a>
        <a class="nav-link" href="#plugins" data-close-mobile>${esc(t.nav.plugins)}</a>
        <a class="nav-link" href="#install" data-close-mobile>${esc(t.nav.install)}</a>
        <a class="nav-link" href="${DOCS_URL}" target="_blank" rel="noopener noreferrer">${esc(t.nav.docs)}</a>
        <a class="nav-link" href="${RELEASES_URL}" target="_blank" rel="noopener noreferrer">${esc(t.nav.releases)}</a>
      </div>
    </div>

    <main id="top">
      <!-- HERO SECTION -->
      <section class="wrapper wrapper--ticks hero-grid">
        <div class="hero-left">
          <div class="hero-copy">
            <div class="eyebrow-row mono">
              <span class="eyebrow-dot"></span>
              <span>${esc(t.hero.eyebrowPrefix)}</span>
              <strong>${esc(t.hero.eyebrowText)}</strong>
            </div>
            <h1 class="hero-title">${state.lang === 'zh' ? '极简黑白灰<br />跨平台智能文件管理器' : esc(t.hero.title)}</h1>
            <p class="hero-subtitle">${esc(t.hero.subtitle)}</p>
            <div class="btn-row">
              <a class="btn btn-primary" href="#install">${esc(t.hero.primaryCta)}</a>
              <a class="btn btn-secondary" href="${GITHUB_URL}" target="_blank" rel="noopener noreferrer">
                ${githubIconSvg}
                <span>${esc(t.hero.secondaryCta)}</span>
              </a>
            </div>
          </div>

          <div>
            <div class="install-widget">
              <div class="install-tabs">
                <div class="install-tab-list" role="tablist">
                  ${t.hero.installTabs
                    .map(
                      (tab) => `
                    <button
                      type="button"
                      role="tab"
                      aria-selected="${tab.id === activeInstall.id ? 'true' : 'false'}"
                      class="install-tab ${tab.id === activeInstall.id ? 'active' : ''}"
                      data-install-tab="${esc(tab.id)}"
                    >
                      ${esc(tab.label)}
                    </button>
                  `,
                    )
                    .join('')}
                </div>
                <button
                  type="button"
                  class="copy-cmd-btn mono"
                  data-copy-text="${esc(activeInstall.command)}"
                >
                  ${copyIconSvg}
                  <span data-copy-label>${esc(t.hero.copyLabel)}</span>
                </button>
              </div>
              <div class="install-code-body">
                <div class="install-code-line mono">
                  <span class="prompt-sign">$</span>
                  <code>${esc(activeInstall.command)}</code>
                </div>
              </div>
              <div class="install-note">${esc(activeInstall.note)}</div>
            </div>
            <p class="release-hint">${esc(t.hero.releaseHint)}</p>
          </div>
        </div>

        <div class="hero-right">
          <div class="hero-visual-top">
            <div class="preview-switcher" role="tablist">
              ${t.hero.previewTabs
                .map(
                  (tab) => `
                <button
                  type="button"
                  role="tab"
                  aria-selected="${tab.id === state.heroPreviewId ? 'true' : 'false'}"
                  class="preview-switch-btn ${tab.id === state.heroPreviewId ? 'active' : ''}"
                  data-hero-preview="${esc(tab.id)}"
                >
                  ${esc(tab.label)}
                </button>
              `,
                )
                .join('')}
            </div>
            <span class="zoom-hint mono">${esc(t.hero.zoomHint)}</span>
          </div>

          <div class="hero-stage">
            <button
              type="button"
              class="hero-stage-btn"
              data-lightbox-src="${esc(heroShot.src)}"
              data-lightbox-caption="${esc(heroShot.caption)}"
            >
              <img src="${esc(heroShot.src)}" alt="${esc(heroShot.caption)}" />
            </button>
          </div>

          <div class="hero-stage-caption">
            <span class="status-inline">
              <span class="status-green"></span>
              <span>${esc(heroShot.caption)}</span>
            </span>
            <span class="mono">2640 × 1680</span>
          </div>
        </div>
      </section>

      <!-- TRUST / PROTOCOL STRIP -->
      <section class="wrapper wrapper--ticks border-t trust-strip">
        <p class="trust-title">${esc(t.trustStrip.title)}</p>
        <div class="trust-grid">
          ${t.trustStrip.items
            .map(
              (item) => `
            <div class="trust-cell">
              <span class="trust-cell-label">${esc(item.label)}</span>
              <span class="trust-cell-sub mono">${esc(item.sub)}</span>
            </div>
          `,
            )
            .join('')}
        </div>
      </section>

      <!-- CORE FEATURES SECTION -->
      <section id="features" class="wrapper wrapper--ticks border-t">
        <div class="section-header">
          <h2 class="section-title">${esc(t.coreSection.title)}</h2>
          <p class="section-subtitle">${esc(t.coreSection.subtitle)}</p>
        </div>

        <div class="grid-2x2">
          <!-- Card 1: Native GPU UI -->
          <article class="feature-cell">
            <div class="feature-head">
              <span class="cell-eyebrow mono">${esc(t.coreSection.cards[0].eyebrow)}</span>
              <h3 class="cell-title">${esc(t.coreSection.cards[0].title)}</h3>
              <p class="cell-desc">${esc(t.coreSection.cards[0].description)}</p>
              <ul class="bullet-list">
                ${t.coreSection.cards[0].bullets.map((b) => `<li>${esc(b)}</li>`).join('')}
              </ul>
            </div>
            <div class="shot-frame">
              <button
                type="button"
                data-lightbox-src="${esc(mainCardShot)}"
                data-lightbox-caption="${esc(t.coreSection.cards[0].title)}"
              >
                <img src="${esc(mainCardShot)}" alt="${esc(t.coreSection.cards[0].title)}" />
              </button>
            </div>
          </article>

          <!-- Card 2: Layered Index & Prefix Search -->
          <article class="feature-cell">
            <div class="feature-head">
              <span class="cell-eyebrow mono">${esc(t.coreSection.cards[1].eyebrow)}</span>
              <h3 class="cell-title">${esc(t.coreSection.cards[1].title)}</h3>
              <p class="cell-desc">${esc(t.coreSection.cards[1].description)}</p>
            </div>

            <div class="prefix-demo">
              <div class="prefix-bar">
                <div class="prefix-query-preview mono">
                  ${searchIconSvg}
                  <span>${esc(activePrefix.query)}</span>
                </div>
                <div class="prefix-chips">
                  ${t.coreSection.cards[1].prefixes
                    .map(
                      (p, idx) => `
                    <button
                      type="button"
                      class="prefix-chip mono ${idx === state.prefixIdx ? 'active' : ''}"
                      data-prefix-idx="${idx}"
                    >
                      <strong>${esc(p.prefix)}</strong>
                      <span>${esc(p.label)}</span>
                    </button>
                  `,
                    )
                    .join('')}
                </div>
              </div>
              <div class="prefix-body">
                <p class="prefix-summary">${esc(activePrefix.summary)}</p>
                <div class="prefix-results">
                  ${activePrefix.results
                    .map(
                      (r) => `
                    <div class="prefix-result-row mono">
                      <span class="prefix-result-name">${esc(r.name)}</span>
                      <span class="prefix-result-meta">${esc(r.meta)}</span>
                    </div>
                  `,
                    )
                    .join('')}
                </div>
              </div>
            </div>

            <div class="shot-frame">
              <button
                type="button"
                data-lightbox-src="${esc(screenshots.quickJumpDark)}"
                data-lightbox-caption="${esc(t.coreSection.cards[1].title)}"
              >
                <img src="${esc(screenshots.quickJumpDark)}" alt="${esc(t.coreSection.cards[1].title)}" />
              </button>
            </div>
          </article>

          <!-- Card 3: AI Organize & Diff Preview -->
          <article class="feature-cell">
            <div class="feature-head">
              <span class="cell-eyebrow mono">${esc(t.coreSection.cards[2].eyebrow)}</span>
              <h3 class="cell-title">${esc(t.coreSection.cards[2].title)}</h3>
              <p class="cell-desc">${esc(t.coreSection.cards[2].description)}</p>
              <ul class="bullet-list">
                ${t.coreSection.cards[2].bullets.map((b) => `<li>${esc(b)}</li>`).join('')}
              </ul>
            </div>
            <div class="shot-frame">
              <button
                type="button"
                data-lightbox-src="${esc(screenshots.organizeModalDark)}"
                data-lightbox-caption="${esc(t.coreSection.cards[2].title)}"
              >
                <img src="${esc(screenshots.organizeModalDark)}" alt="${esc(t.coreSection.cards[2].title)}" />
              </button>
            </div>
          </article>

          <!-- Card 4: VSCode-style Pluginized Preview -->
          <article class="feature-cell">
            <div class="feature-head">
              <span class="cell-eyebrow mono">${esc(t.coreSection.cards[3].eyebrow)}</span>
              <h3 class="cell-title">${esc(t.coreSection.cards[3].title)}</h3>
              <p class="cell-desc">${esc(t.coreSection.cards[3].description)}</p>
              <div class="format-chips">
                ${t.coreSection.cards[3].formats.map((f) => `<span class="format-chip mono">${esc(f)}</span>`).join('')}
              </div>
            </div>
            <div class="shot-frame">
              <button
                type="button"
                data-lightbox-src="${esc(screenshots.imageGalleryDark)}"
                data-lightbox-caption="${esc(t.coreSection.cards[3].title)}"
              >
                <img src="${esc(screenshots.imageGalleryDark)}" alt="${esc(t.coreSection.cards[3].title)}" />
              </button>
            </div>
          </article>
        </div>
      </section>

      <!-- FOUNDATION SECTION -->
      <section id="foundation" class="wrapper wrapper--ticks border-t">
        <div class="section-header">
          <h2 class="section-title">${esc(t.foundationSection.title)}</h2>
          <p class="section-subtitle">${esc(t.foundationSection.subtitle)}</p>
        </div>

        <div class="grid-2x2">
          ${t.foundationSection.cards
            .map(
              (card) => `
            <article class="feature-cell">
              <div class="feature-head">
                <span class="cell-eyebrow mono">${esc(card.eyebrow)}</span>
                <h3 class="cell-title">${esc(card.title)}</h3>
                <p class="cell-desc">${esc(card.description)}</p>
                <span class="tag-pill mono">${esc(card.tag)}</span>
              </div>
              ${
                card.screenshotKey
                  ? `
                <div class="shot-frame">
                  <button
                    type="button"
                    data-lightbox-src="${esc(foundationShotMap[card.screenshotKey])}"
                    data-lightbox-caption="${esc(card.title)}"
                  >
                    <img src="${esc(foundationShotMap[card.screenshotKey])}" alt="${esc(card.title)}" />
                  </button>
                </div>
              `
                  : card.codeSnippet
                    ? `<pre class="code-block-mini mono"><code>${esc(card.codeSnippet)}</code></pre>`
                    : ''
              }
            </article>
          `,
            )
            .join('')}
        </div>
      </section>

      <!-- PLUGINS & PROVIDERS MATRIX -->
      <section id="plugins" class="wrapper wrapper--ticks border-t">
        <div class="section-header">
          <h2 class="section-title">${esc(t.ecosystemSection.title)}</h2>
          <p class="section-subtitle">${esc(t.ecosystemSection.subtitle)}</p>
        </div>

        <div class="ecosystem-wrap">
          ${t.ecosystemSection.groups
            .map(
              (group) => `
            <div>
              <h3 class="eco-group-title">${esc(group.title)}</h3>
              <div class="eco-grid">
                ${group.items
                  .map(
                    (item) => `
                  <div class="eco-tile">
                    <div class="eco-tile-top">
                      <span class="eco-tile-name">${esc(item.name)}</span>
                      <span class="eco-tile-badge mono">${esc(item.badge)}</span>
                    </div>
                    <p class="eco-tile-detail">${esc(item.detail)}</p>
                  </div>
                `,
                  )
                  .join('')}
              </div>
            </div>
          `,
            )
            .join('')}
        </div>
      </section>

      <!-- ENGINEERING METRICS & HIGHLIGHTS -->
      <section class="wrapper wrapper--ticks border-t metrics-band">
        <div class="metrics-top">
          <div>
            <h2 class="metrics-heading">${esc(t.metricsSection.title)}</h2>
            <p class="metrics-sub">${esc(t.metricsSection.subtitle)}</p>
          </div>
          <div class="metrics-stat-grid">
            ${t.metricsSection.metrics
              .map(
                (m) => `
              <div class="metric-stat-cell">
                <div class="metric-value mono">${esc(m.value)}</div>
                <div class="metric-label">${esc(m.label)}</div>
              </div>
            `,
              )
              .join('')}
          </div>
        </div>

        <div class="highlights-grid">
          ${t.metricsSection.highlights
            .map(
              (h) => `
            <div class="highlight-card">
              <div>
                <h4>${esc(h.title)}</h4>
                <p>${esc(h.detail)}</p>
              </div>
              <span class="tag-pill mono">${esc(h.tag)}</span>
            </div>
          `,
            )
            .join('')}
        </div>
      </section>

      <!-- INSTALL SECTION -->
      <section id="install" class="wrapper wrapper--ticks border-t">
        <div class="section-header">
          <h2 class="section-title">${esc(t.installSection.title)}</h2>
          <p class="section-subtitle">${esc(t.installSection.subtitle)}</p>
        </div>

        <div class="install-section-grid">
          ${t.installSection.cards
            .map(
              (card) => `
            <div class="install-card">
              <div class="feature-head">
                <div class="install-card-head">
                  <h3>${esc(card.title)}</h3>
                  <span class="tag-pill mono">${esc(card.badge)}</span>
                </div>
                <p class="install-card-desc">${esc(card.description)}</p>
              </div>
              <div class="install-card-cmd mono">
                <code>${esc(card.command)}</code>
                <button
                  type="button"
                  class="copy-cmd-btn mono"
                  data-copy-text="${esc(card.command)}"
                >
                  ${copyIconSvg}
                  <span data-copy-label>${esc(t.hero.copyLabel)}</span>
                </button>
              </div>
            </div>
          `,
            )
            .join('')}
        </div>

        <div class="install-footer-notes border-t">
          <div>
            ${esc(t.installSection.releasesNote)}
            <a class="inline-link" href="${RELEASES_URL}" target="_blank" rel="noopener noreferrer">
              ${esc(t.installSection.releasesLinkText)}
            </a>.
          </div>
          <div>${esc(t.installSection.macosNote)}</div>
        </div>
      </section>

      <!-- OPEN SOURCE BAND -->
      <section class="wrapper wrapper--ticks border-t oss-band">
        <div class="oss-copy">
          <h3>${esc(t.openSourceSection.title)}</h3>
          <p>${esc(t.openSourceSection.subtitle)}</p>
        </div>
        <div class="btn-row">
          <a class="btn btn-primary" href="${GITHUB_URL}" target="_blank" rel="noopener noreferrer">
            ${githubIconSvg}
            <span>${esc(t.openSourceSection.primaryCta)}</span>
          </a>
          <a class="btn btn-secondary" href="${ISSUES_URL}" target="_blank" rel="noopener noreferrer">
            ${esc(t.openSourceSection.secondaryCta)}
          </a>
        </div>
      </section>

      <!-- BOTTOM CTA -->
      <section class="wrapper wrapper--ticks border-t bottom-cta">
        <h2>${esc(t.bottomCta.title)}</h2>
        <p>${esc(t.bottomCta.subtitle)}</p>
        <div class="btn-row">
          <a class="btn btn-primary" href="#install">${esc(t.bottomCta.primaryCta)}</a>
          <a class="btn btn-secondary" href="${ARCH_DOCS_URL}" target="_blank" rel="noopener noreferrer">
            ${esc(t.bottomCta.secondaryCta)}
          </a>
        </div>
      </section>
    </main>

    <!-- FOOTER -->
    <footer class="wrapper wrapper--ticks border-t site-footer">
      <div class="footer-grid">
        <div class="footer-brand">
          <a href="#top" class="brand-link">
            ${sonarFooterLogoSvg}
            <span>Sonar</span>
          </a>
          <p>${esc(t.footer.tagline)}</p>
        </div>
        ${t.footer.columns
          .map(
            (col) => `
          <div class="footer-col">
            <h4>${esc(col.title)}</h4>
            <ul>
              ${col.links
                .map(
                  (link) => `
                <li>
                  <a
                    href="${esc(link.href)}"
                    ${link.external ? 'target="_blank" rel="noopener noreferrer"' : ''}
                  >
                    ${esc(link.label)}
                  </a>
                </li>
              `,
                )
                .join('')}
            </ul>
          </div>
        `,
          )
          .join('')}
      </div>
      <div class="footer-bottom">
        <span>${esc(t.footer.copyright)}</span>
        <span class="mono">⌘K Quick Jump · Monochrome Dark / Light</span>
      </div>
    </footer>

    <!-- QUICK JUMP COMMAND PALETTE -->
    <div class="modal-backdrop ${state.paletteOpen ? 'open' : ''}" data-palette-backdrop role="dialog" aria-modal="true">
      <div class="palette-card">
        <div class="palette-input-row">
          ${searchIconSvg}
          <input
            type="text"
            class="palette-input"
            data-palette-input
            value="${esc(state.paletteQuery)}"
            placeholder="${esc(t.palette.placeholder)}"
            aria-label="Quick Jump"
          />
          <span class="kbd mono">Esc</span>
        </div>
        <div class="palette-list" data-palette-list>
          ${renderPaletteListHtml()}
        </div>
        <div class="palette-footer">
          <span>${esc(t.palette.footerHint)}</span>
          <span class="mono">Sonar Quick Jump</span>
        </div>
      </div>
    </div>

    <!-- LIGHTBOX ZOOM MODAL -->
    <div class="lightbox-backdrop ${state.lightbox ? 'open' : ''}" data-lightbox-backdrop role="dialog" aria-modal="true">
      ${
        state.lightbox
          ? `
        <div class="lightbox-dialog">
          <img src="${esc(state.lightbox.src)}" alt="${esc(state.lightbox.caption)}" />
          <div class="lightbox-bar">
            <span>${esc(state.lightbox.caption)}</span>
            <button type="button" class="kbd mono" data-close-lightbox>Esc</button>
          </div>
        </div>
      `
          : ''
      }
    </div>
  `;

  bindEvents();
  if (state.paletteOpen) {
    const input = document.querySelector<HTMLInputElement>('[data-palette-input]');
    if (input) {
      input.focus();
      const len = input.value.length;
      input.setSelectionRange(len, len);
    }
  }
}

function renderPaletteListHtml(): string {
  const t = contentByLang[state.lang].palette;
  const filtered = getFilteredPaletteItems();
  if (filtered.length === 0) {
    return `<div class="palette-group-label">${esc(t.noResults)}</div>`;
  }
  if (state.paletteIndex >= filtered.length) {
    state.paletteIndex = 0;
  }

  const jumps = filtered.filter((item) => item.group === 'jump');
  const actions = filtered.filter((item) => item.group === 'action');
  let cursor = 0;

  const renderGroup = (title: string, groupItems: PaletteItem[]): string => {
    if (groupItems.length === 0) return '';
    return `
      <div class="palette-group-label">${esc(title)}</div>
      ${groupItems
        .map((item) => {
          const idx = cursor++;
          return `
            <button
              type="button"
              class="palette-item ${idx === state.paletteIndex ? 'selected' : ''}"
              data-palette-exec="${esc(item.id)}"
            >
              <span>${esc(item.label)}</span>
              <span class="palette-item-hint mono">${esc(item.hint)}</span>
            </button>
          `;
        })
        .join('')}
    `;
  };

  return renderGroup(t.sectionJump, jumps) + renderGroup(t.sectionAction, actions);
}

function bindEvents(): void {
  document.querySelector('[data-toggle-lang]')?.addEventListener('click', () => {
    applyLang(state.lang === 'zh' ? 'en' : 'zh');
    render();
  });

  document.querySelector('[data-toggle-theme]')?.addEventListener('click', () => {
    applyTheme(state.theme === 'dark' ? 'light' : 'dark');
    render();
  });

  document.querySelector('[data-toggle-mobile-menu]')?.addEventListener('click', () => {
    state.mobileMenuOpen = !state.mobileMenuOpen;
    render();
  });

  document.querySelectorAll('[data-close-mobile]').forEach((el) => {
    el.addEventListener('click', () => {
      state.mobileMenuOpen = false;
      render();
    });
  });

  document.querySelectorAll<HTMLElement>('[data-install-tab]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const id = btn.dataset.installTab;
      if (id) {
        state.installTabId = id;
        render();
      }
    });
  });

  document.querySelectorAll<HTMLElement>('[data-hero-preview]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const id = btn.dataset.heroPreview as AppState['heroPreviewId'] | undefined;
      if (id) {
        state.heroPreviewId = id;
        render();
      }
    });
  });

  document.querySelectorAll<HTMLElement>('[data-prefix-idx]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const idx = Number(btn.dataset.prefixIdx);
      if (!Number.isNaN(idx)) {
        state.prefixIdx = idx;
        render();
      }
    });
  });

  document.querySelectorAll<HTMLElement>('[data-copy-text]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const text = btn.dataset.copyText;
      if (text) {
        void copyText(text, btn);
      }
    });
  });

  document.querySelector('[data-open-palette]')?.addEventListener('click', () => {
    state.paletteOpen = true;
    state.paletteQuery = '';
    state.paletteIndex = 0;
    render();
  });

  document.querySelector('[data-palette-backdrop]')?.addEventListener('click', (e) => {
    if (e.target === e.currentTarget) {
      state.paletteOpen = false;
      render();
    }
  });

  const paletteInput = document.querySelector<HTMLInputElement>('[data-palette-input]');
  paletteInput?.addEventListener('input', (e) => {
    state.paletteQuery = (e.target as HTMLInputElement).value;
    state.paletteIndex = 0;
    const listEl = document.querySelector('[data-palette-list]');
    if (listEl) {
      listEl.innerHTML = renderPaletteListHtml();
      bindPaletteItemClicks();
    }
  });

  bindPaletteItemClicks();

  document.querySelectorAll<HTMLElement>('[data-lightbox-src]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const src = btn.dataset.lightboxSrc;
      const caption = btn.dataset.lightboxCaption ?? '';
      if (src) {
        state.lightbox = { src, caption };
        render();
      }
    });
  });

  document.querySelector('[data-lightbox-backdrop]')?.addEventListener('click', (e) => {
    if (e.target === e.currentTarget) {
      state.lightbox = null;
      render();
    }
  });

  document.querySelector('[data-close-lightbox]')?.addEventListener('click', () => {
    state.lightbox = null;
    render();
  });
}

function bindPaletteItemClicks(): void {
  document.querySelectorAll<HTMLElement>('[data-palette-exec]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const id = btn.dataset.paletteExec;
      const item = getPaletteItems().find((entry) => entry.id === id);
      if (item) {
        state.paletteOpen = false;
        item.run();
        render();
      }
    });
  });
}

window.addEventListener('keydown', (e) => {
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
    e.preventDefault();
    state.paletteOpen = !state.paletteOpen;
    if (state.paletteOpen) {
      state.paletteQuery = '';
      state.paletteIndex = 0;
    }
    render();
    return;
  }

  if (e.key === 'Escape') {
    if (state.lightbox) {
      state.lightbox = null;
      render();
      return;
    }
    if (state.paletteOpen) {
      state.paletteOpen = false;
      render();
      return;
    }
  }

  if (state.paletteOpen) {
    const filtered = getFilteredPaletteItems();
    if (filtered.length === 0) return;

    if (e.key === 'ArrowDown') {
      e.preventDefault();
      state.paletteIndex = (state.paletteIndex + 1) % filtered.length;
      const listEl = document.querySelector('[data-palette-list]');
      if (listEl) {
        listEl.innerHTML = renderPaletteListHtml();
        bindPaletteItemClicks();
      }
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      state.paletteIndex = (state.paletteIndex - 1 + filtered.length) % filtered.length;
      const listEl = document.querySelector('[data-palette-list]');
      if (listEl) {
        listEl.innerHTML = renderPaletteListHtml();
        bindPaletteItemClicks();
      }
    } else if (e.key === 'Enter') {
      e.preventDefault();
      const target = filtered[state.paletteIndex];
      if (target) {
        state.paletteOpen = false;
        target.run();
        render();
      }
    }
  }
});

applyLang(state.lang);
render();
