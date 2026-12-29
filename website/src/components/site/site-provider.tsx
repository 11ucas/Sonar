"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import {
  getAssets,
  type AssetKey,
  type Lang,
  type MediaAsset,
  type Theme,
} from "@/lib/assets";
import { contentByLang, type SiteContent } from "@/lib/i18n";
import { extraByLang, type ExtraContent } from "@/lib/extra";
import { featuresPageCopyByLang } from "@/lib/features";
import {
  FALLBACK_RELEASES,
  detectPlatformSync,
  fetchReleaseSet,
  refinePlatform,
  type DetectedPlatform,
  type ReleaseInfo,
  type ReleaseSet,
} from "@/lib/releases";

export interface LightboxState {
  kind: "image" | "video";
  src: string;
  poster?: string;
  caption: string;
}

interface SiteContextValue {
  lang: Lang;
  setLang: (lang: Lang) => void;
  toggleLang: () => void;
  theme: Theme;
  toggleTheme: () => void;
  t: SiteContent;
  extra: ExtraContent;
  assets: Record<AssetKey, MediaAsset>;
  releases: ReleaseSet;
  selectedRelease: "latest" | "stable";
  setSelectedRelease: (channel: "latest" | "stable") => void;
  release: ReleaseInfo;
  platform: DetectedPlatform;
  reducedMotion: boolean;
  installTabId: string;
  setInstallTabId: (id: string) => void;
  terminalOpen: boolean;
  toggleTerminal: () => void;
  paletteOpen: boolean;
  openPalette: () => void;
  closePalette: () => void;
  setPaletteOpen: (open: boolean) => void;
  lightbox: LightboxState | null;
  openLightbox: (media: MediaAsset, caption: string) => void;
  closeLightbox: () => void;
}

const SiteContext = createContext<SiteContextValue | null>(null);

function applyThemeToDocument(theme: Theme) {
  const root = document.documentElement;
  root.dataset.theme = theme;
  root.classList.toggle("dark", theme === "dark");
  root.classList.toggle("light", theme === "light");
  root.style.colorScheme = theme;
}

export function SiteProvider({ children }: { children: ReactNode }) {
  const [lang, setLangState] = useState<Lang>("zh");
  const [theme, setThemeState] = useState<Theme>("light");
  const [releases, setReleases] = useState<ReleaseSet>(FALLBACK_RELEASES);
  const [selectedRelease, setSelectedRelease] = useState<"latest" | "stable">("stable");
  const [platform, setPlatform] = useState<DetectedPlatform>({ os: "unknown", arch: "x64" });
  const [reducedMotion, setReducedMotion] = useState(false);
  const [installTabId, setInstallTabId] = useState("macos");
  const [terminalOpen, setTerminalOpen] = useState(false);
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [lightbox, setLightbox] = useState<LightboxState | null>(null);

  const setLang = useCallback((next: Lang) => {
    setLangState(next);
    try {
      localStorage.setItem("sonar-site-lang", next);
    } catch {
      // ignore storage errors
    }
  }, []);

  const toggleLang = useCallback(() => {
    setLang(lang === "zh" ? "en" : "zh");
  }, [lang, setLang]);

  const toggleTheme = useCallback(() => {
    const next: Theme = theme === "dark" ? "light" : "dark";
    setThemeState(next);
    applyThemeToDocument(next);
    try {
      localStorage.setItem("sonar-site-theme", next);
    } catch {
      // ignore storage errors
    }
  }, [theme]);

  // Restore preferences and hydrate client-only data after mount.
  useEffect(() => {
    try {
      const savedLang = localStorage.getItem("sonar-site-lang");
      if (savedLang === "zh" || savedLang === "en") setLangState(savedLang);
      const savedTheme = localStorage.getItem("sonar-site-theme");
      if (savedTheme === "light" || savedTheme === "dark") {
        setThemeState(savedTheme);
        applyThemeToDocument(savedTheme);
      }
    } catch {
      // ignore storage errors
    }

    const detected = detectPlatformSync();
    setPlatform(detected);
    void refinePlatform(detected).then((refined) => {
      setPlatform((current) =>
        current.os === refined.os && current.arch === refined.arch ? current : refined,
      );
    });
    void fetchReleaseSet().then((remote) => {
      if (remote) setReleases(remote);
    });
  }, []);

  useEffect(() => {
    const content = contentByLang[lang];
    const extra = extraByLang[lang];
    document.documentElement.lang = lang === "zh" ? "zh-CN" : "en";
    const pathname = window.location.pathname.replace(/\/+$/, "");
    const featuresCopy = featuresPageCopyByLang[lang];
    if (pathname.endsWith("/features")) {
      document.title = lang === "zh" ? "全部功能 | Sonar" : "All features | Sonar";
      const meta = document.querySelector('meta[name="description"]');
      if (meta) meta.setAttribute("content", featuresCopy.subtitle);
    } else if (pathname.endsWith("/mcp")) {
      document.title = lang === "zh" ? "AI 网关（MCP）| Sonar" : "AI Gateway (MCP) | Sonar";
    } else {
      document.title = content.metaTitle;
      const meta = document.querySelector('meta[name="description"]');
      if (meta) meta.setAttribute("content", extra.metaDescription);
    }
  }, [lang]);

  useEffect(() => {
    if (typeof window.matchMedia !== "function") return;
    const query = window.matchMedia("(prefers-reduced-motion: reduce)");
    const update = () => setReducedMotion(query.matches);
    update();
    query.addEventListener?.("change", update);
    return () => query.removeEventListener?.("change", update);
  }, []);

  useEffect(() => {
    if (!paletteOpen && !lightbox) return;
    const previous = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.body.style.overflow = previous;
    };
  }, [paletteOpen, lightbox]);

  const openPalette = useCallback(() => {
    setPaletteOpen(true);
  }, []);

  const closePalette = useCallback(() => {
    setPaletteOpen(false);
  }, []);

  const openLightbox = useCallback((media: MediaAsset, caption: string) => {
    if (media.kind === "video") {
      setLightbox({ kind: "video", src: media.src, poster: media.poster, caption });
    } else {
      setLightbox({ kind: "image", src: media.src, caption });
    }
  }, []);

  const closeLightbox = useCallback(() => setLightbox(null), []);

  const value = useMemo<SiteContextValue>(
    () => ({
      lang,
      setLang,
      toggleLang,
      theme,
      toggleTheme,
      t: contentByLang[lang],
      extra: extraByLang[lang],
      assets: getAssets(lang),
      releases,
      selectedRelease,
      setSelectedRelease,
      release: releases[selectedRelease],
      platform,
      reducedMotion,
      installTabId,
      setInstallTabId,
      terminalOpen,
      toggleTerminal: () => setTerminalOpen((open) => !open),
      paletteOpen,
      openPalette,
      closePalette,
      setPaletteOpen,
      lightbox,
      openLightbox,
      closeLightbox,
    }),
    [
      lang,
      setLang,
      toggleLang,
      theme,
      toggleTheme,
      releases,
      selectedRelease,
      platform,
      reducedMotion,
      installTabId,
      terminalOpen,
      paletteOpen,
      openPalette,
      closePalette,
      lightbox,
      openLightbox,
      closeLightbox,
    ],
  );

  return <SiteContext.Provider value={value}>{children}</SiteContext.Provider>;
}

export function useSite(): SiteContextValue {
  const context = useContext(SiteContext);
  if (!context) throw new Error("useSite must be used inside SiteProvider");
  return context;
}
