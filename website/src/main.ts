import './styles.css';
import {
  type Lang,
  type Theme,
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
const ALPHA_URL = 'https://11ucas.github.io/Sonar/alpha/';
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
<svg class="brand-logo" viewBox="0 0 460 112" fill="none" xmlns="http://www.w3.org/2000/svg" role="img" aria-label="SONAR">
  <defs>
    <linearGradient id="${prefix}-fox-l" x1="0.1" y1="0" x2="0.9" y2="1">
      <stop offset="0%" stop-color="#FFB454"/>
      <stop offset="55%" stop-color="#F9692C"/>
      <stop offset="100%" stop-color="#DC3E1B"/>
    </linearGradient>
    <linearGradient id="${prefix}-fox-r" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0%" stop-color="#FF8833"/>
      <stop offset="100%" stop-color="#CE3516"/>
    </linearGradient>
    <linearGradient id="${prefix}-blue" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0%" stop-color="#38BDF8"/>
      <stop offset="100%" stop-color="#1774F4"/>
    </linearGradient>
    <linearGradient id="${prefix}-teal" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0%" stop-color="#6EE7B7"/>
      <stop offset="100%" stop-color="#10B981"/>
    </linearGradient>
  </defs>
  <g transform="translate(2, 0)">
    <path d="M 10 47 L 26 23 L 44 35 L 20 67 C 14 63 8 54 10 47 Z" fill="url(#${prefix}-teal)" fill-opacity="0.94"/>
    <path d="M 106 47 L 90 23 L 72 35 L 96 67 C 102 63 108 54 106 47 Z" fill="url(#${prefix}-blue)" fill-opacity="0.96"/>
    <path d="M 22 14 C 21.5 10.2 26 7.8 29.2 10.2 L 50.5 26.5 C 55.2 25.5 60.8 25.5 65.5 26.5 L 86.8 10.2 C 90 7.8 94.5 10.2 94 14 L 90 48 L 103 63 C 105.8 66.2 105.2 71.2 101.6 73.6 L 62.6 100.8 C 59.8 102.7 56.2 102.7 53.4 100.8 L 14.4 73.6 C 10.8 71.2 10.2 66.2 13 63 L 26 48 Z" fill="url(#${prefix}-fox-l)"/>
    <path d="M 58 25.8 C 60.6 25.8 63.2 26 65.5 26.5 L 86.8 10.2 C 90 7.8 94.5 10.2 94 14 L 90 48 L 103 63 C 105.8 66.2 105.2 71.2 101.6 73.6 L 62.6 100.8 C 61.1 101.8 59.6 102.2 58 102.2 Z" fill="url(#${prefix}-fox-r)" fill-opacity="0.50"/>
    <path d="M 14.4 73.6 C 24 68.2 38 71.5 53.4 84.5 L 58 88.2 L 62.6 84.5 C 78 71.5 92 68.2 101.6 73.6 L 62.6 100.8 C 59.8 102.7 56.2 102.7 53.4 100.8 Z" fill="#FFFFFF" fill-opacity="0.22"/>
    <circle cx="41.5" cy="56.5" r="5.6" fill="var(--bg-canvas)"/>
    <path d="M 66.5 58 C 70 51.5 78 51.5 81.5 58" fill="none" stroke="var(--bg-canvas)" stroke-width="5.2" stroke-linecap="round"/>
    <path d="M 51.5 89.2 L 58 95.8 L 64.5 89.2 C 62 87.2 54 87.2 51.5 89.2 Z" fill="#1E1B2E"/>
  </g>
  <g transform="translate(144, 2)" fill="currentColor">
    <path d="M 34.4 40.6 C 32.8 35.4 27.9 32.8 21.6 32.8 C 14.9 32.8 10.6 35.9 10.6 40.5 C 10.6 44.5 13.7 46.7 21.8 48.5 L 27.0 49.7 C 37.6 52.1 43.2 57.0 43.2 65.8 C 43.2 76.2 34.4 83.2 21.6 83.2 C 9.4 83.2 1.4 77.2 0.0 67.2 L 10.0 65.6 C 11.1 71.4 15.2 74.6 21.8 74.6 C 28.8 74.6 33.1 71.4 33.1 66.4 C 33.1 62.0 30.0 59.6 22.0 57.8 L 16.8 56.6 C 6.4 54.2 0.6 49.4 0.6 40.8 C 0.6 30.8 9.2 24.4 21.6 24.4 C 32.8 24.4 40.2 29.8 42.2 38.8 Z" transform="translate(0, 0.2)"/>
    <path fill-rule="evenodd" d="M 85.0 24.4 C 102.2 24.4 114.6 36.8 114.6 53.8 C 114.6 70.8 102.2 83.2 85.0 83.2 C 67.8 83.2 55.4 70.8 55.4 53.8 C 55.4 36.8 67.8 24.4 85.0 24.4 Z M 85.0 33.4 C 73.6 33.4 65.6 41.9 65.6 53.8 C 65.6 65.7 73.6 74.2 85.0 74.2 C 96.4 74.2 104.4 65.7 104.4 53.8 C 104.4 41.9 96.4 33.4 85.0 33.4 Z"/>
    <path d="M 129.0 25.6 L 138.8 25.6 L 167.2 65.4 L 167.2 25.6 L 176.8 25.6 L 176.8 82.0 L 167.2 82.0 L 138.6 42.0 L 138.6 82.0 L 129.0 82.0 Z"/>
    <path fill-rule="evenodd" d="M 212.2 25.6 L 222.8 25.6 L 245.2 82.0 L 234.6 82.0 L 229.6 68.8 L 205.2 68.8 L 200.2 82.0 L 189.8 82.0 Z M 226.4 60.2 L 217.5 36.6 L 208.4 60.2 Z"/>
    <path fill-rule="evenodd" d="M 258.0 25.6 L 281.4 25.6 C 294.4 25.6 302.4 32.6 302.4 43.6 C 302.4 52.0 297.4 58.2 288.6 60.4 L 304.2 82.0 L 292.6 82.0 L 278.4 61.6 L 267.8 61.6 L 267.8 82.0 L 258.0 82.0 Z M 267.8 34.2 L 267.8 53.2 L 280.8 53.2 C 288.2 53.2 292.4 49.6 292.4 43.7 C 292.4 37.8 288.2 34.2 280.8 34.2 Z"/>
  </g>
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
      keywords: 'features gpu search tags preview 核心特性 标签',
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
  const shortcutsShot = pickShortcutsScreenshot(state.lang);

  const foundationShotMap = {
    addHost: screenshots.addHostModalDark,
    shortcuts: shortcutsShot,
    grid: screenshots.gridViewDark,
  } as const;

  const appEl = document.getElementById('app');
  if (!appEl) return;

  appEl.innerHTML = `
    <div class="site-header-wrap">
      <header class="wrapper site-header">
        <div class="header-left">
          <a href="#top" class="brand-link" aria-label="SONAR">
            ${sonarHeaderLogoSvg}
            <span class="version-pill mono">v0.3.0</span>
          </a>
          <nav class="nav-links" aria-label="Primary Navigation">
            <a class="nav-link" href="#features">${esc(t.nav.features)}</a>
            <a class="nav-link" href="#foundation">${esc(t.nav.foundation)}</a>
            <a class="nav-link" href="#plugins">${esc(t.nav.plugins)}</a>
            <a class="nav-link" href="#install">${esc(t.nav.install)}</a>
            <a class="nav-link" href="${DOCS_URL}" target="_blank" rel="noopener noreferrer">${esc(t.nav.docs)}</a>
            <a class="nav-link" href="${ALPHA_URL}" target="_blank" rel="noopener noreferrer">${esc(t.nav.alpha)}</a>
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
        <a class="nav-link" href="${ALPHA_URL}" target="_blank" rel="noopener noreferrer">${esc(t.nav.alpha)}</a>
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
            <h1 class="hero-title">${state.lang === 'zh' ? '极简黑白灰<br />跨平台文件管理器' : esc(t.hero.title)}</h1>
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

        <div class="grid-3">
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

          <!-- Card 3: VSCode-style Pluginized Preview -->
          <article class="feature-cell">
            <div class="feature-head">
              <span class="cell-eyebrow mono">${esc(t.coreSection.cards[2].eyebrow)}</span>
              <h3 class="cell-title">${esc(t.coreSection.cards[2].title)}</h3>
              <p class="cell-desc">${esc(t.coreSection.cards[2].description)}</p>
              <div class="format-chips">
                ${t.coreSection.cards[2].formats.map((f) => `<span class="format-chip mono">${esc(f)}</span>`).join('')}
              </div>
            </div>
            <div class="shot-frame">
              <button
                type="button"
                data-lightbox-src="${esc(screenshots.imageGalleryDark)}"
                data-lightbox-caption="${esc(t.coreSection.cards[2].title)}"
              >
                <img src="${esc(screenshots.imageGalleryDark)}" alt="${esc(t.coreSection.cards[2].title)}" />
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
          <a href="#top" class="brand-link" aria-label="SONAR">
            ${sonarFooterLogoSvg}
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
