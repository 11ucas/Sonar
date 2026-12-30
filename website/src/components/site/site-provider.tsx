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
import type { Lang, Theme } from "@/lib/assets";
import { contentByLang, type SiteContent } from "@/lib/i18n";
import { extraByLang, type ExtraContent } from "@/lib/extra";
import { featuresPageCopyByLang } from "@/lib/features";
import { mcpCopyByLang } from "@/lib/mcp";
import {
  FALLBACK_RELEASES,
  detectPlatformSync,
  fetchReleaseSet,
  refinePlatform,
  type DetectedPlatform,
  type ReleaseInfo,
  type ReleaseSet,
} from "@/lib/releases";

interface SiteContextValue {
  lang: Lang;
  setLang: (lang: Lang) => void;
  toggleLang: () => void;
  theme: Theme;
  toggleTheme: () => void;
  t: SiteContent;
  extra: ExtraContent;
  releases: ReleaseSet;
  selectedRelease: "latest" | "stable";
  setSelectedRelease: (channel: "latest" | "stable") => void;
  release: ReleaseInfo;
  platform: DetectedPlatform;
  reducedMotion: boolean;
  paletteOpen: boolean;
  openPalette: () => void;
  closePalette: () => void;
  setPaletteOpen: (open: boolean) => void;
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
  const [theme, setThemeState] = useState<Theme>("dark");
  const [releases, setReleases] = useState<ReleaseSet>(FALLBACK_RELEASES);
  const [selectedRelease, setSelectedRelease] = useState<"latest" | "stable">("stable");
  const [platform, setPlatform] = useState<DetectedPlatform>({ os: "unknown", arch: "x64" });
  const [reducedMotion, setReducedMotion] = useState(false);
  const [paletteOpen, setPaletteOpen] = useState(false);

  const setLang = useCallback((next: Lang) => {
    setLangState(next);
    try {
      localStorage.setItem("sonar-site-lang", next);
    } catch {
      // Ignore storage errors in private browsing.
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
      // Ignore storage errors in private browsing.
    }
  }, [theme]);

  useEffect(() => {
    try {
      const savedLang = localStorage.getItem("sonar-site-lang");
      if (savedLang === "zh" || savedLang === "en") setLangState(savedLang);
      const savedTheme = localStorage.getItem("sonar-site-theme");
      const resolvedTheme: Theme = savedTheme === "light" ? "light" : "dark";
      setThemeState(resolvedTheme);
      applyThemeToDocument(resolvedTheme);
    } catch {
      applyThemeToDocument("dark");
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
    document.documentElement.lang = lang === "zh" ? "zh-CN" : "en";
    const pathname = window.location.pathname.replace(/\/+$/, "");
    if (pathname.endsWith("/features")) {
      document.title = lang === "zh" ? "功能手册 | Sonar 1.0" : "Feature manual | Sonar 1.0";
      const meta = document.querySelector('meta[name="description"]');
      if (meta) meta.setAttribute("content", featuresPageCopyByLang[lang].subtitle);
    } else if (pathname.endsWith("/mcp")) {
      document.title = lang === "zh" ? "AI 网关（MCP）| Sonar 1.0" : "AI Gateway (MCP) | Sonar 1.0";
      const meta = document.querySelector('meta[name="description"]');
      if (meta) meta.setAttribute("content", mcpCopyByLang[lang].subtitle);
    } else {
      document.title = content.metaTitle;
      const meta = document.querySelector('meta[name="description"]');
      if (meta) meta.setAttribute("content", extraByLang[lang].metaDescription);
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
    if (!paletteOpen) return;
    const previous = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.body.style.overflow = previous;
    };
  }, [paletteOpen]);

  const openPalette = useCallback(() => setPaletteOpen(true), []);
  const closePalette = useCallback(() => setPaletteOpen(false), []);

  const value = useMemo<SiteContextValue>(
    () => ({
      lang,
      setLang,
      toggleLang,
      theme,
      toggleTheme,
      t: contentByLang[lang],
      extra: extraByLang[lang],
      releases,
      selectedRelease,
      setSelectedRelease,
      release: releases[selectedRelease],
      platform,
      reducedMotion,
      paletteOpen,
      openPalette,
      closePalette,
      setPaletteOpen,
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
      paletteOpen,
      openPalette,
      closePalette,
    ],
  );

  return <SiteContext.Provider value={value}>{children}</SiteContext.Provider>;
}

export function useSite(): SiteContextValue {
  const context = useContext(SiteContext);
  if (!context) throw new Error("useSite must be used inside SiteProvider");
  return context;
}
