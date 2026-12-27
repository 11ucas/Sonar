"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { Download, Github, Moon, Search, Sun } from "lucide-react";
import { Button } from "@/components/ui/button";
import { SonarLogo } from "@/components/site/logo";
import { useSite } from "@/components/site/site-provider";
import { getDownloadUrl } from "@/lib/releases";
import { GITHUB_URL, RELEASES_URL } from "@/lib/site";
import { assetPath, cn } from "@/lib/utils";
import MobileNavbar from "./mobile-navbar";

const REPO = "https://github.com/11ucas/Sonar/blob/main";

export function Navbar() {
  const { t, lang, theme, toggleTheme, toggleLang, openPalette, platform, release } = useSite();
  const pathname = usePathname();
  const [scroll, setScroll] = useState(false);

  useEffect(() => {
    const onScroll = () => setScroll(window.scrollY > 8);
    onScroll();
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, []);

  const home = assetPath("/");
  const featuresHref = assetPath("/features/");
  const mcpHref = assetPath("/mcp/");
  const installHref = `${home}#install`;
  const detected = getDownloadUrl(release, platform.os, platform.arch);
  const downloadHref = platform.os === "unknown" ? installHref : detected ?? release.htmlUrl;
  const downloadExternal = platform.os !== "unknown" && !detected;
  const docsHref = `${REPO}/${lang === "zh" ? "README.zh-CN.md" : "README.md"}`;

  const links = [
    { label: t.nav.features, href: `${home}#features`, external: false },
    { label: t.nav.allFeatures, href: featuresHref, external: false },
    { label: t.nav.mcp, href: mcpHref, external: false },
    { label: t.nav.docs, href: docsHref, external: true },
    { label: t.nav.releases, href: RELEASES_URL, external: true },
  ];

  const isActive = (href: string) => {
    if (href === featuresHref) return pathname?.replace(/\/+$/, "").endsWith("/features");
    if (href === mcpHref) return pathname?.replace(/\/+$/, "").endsWith("/mcp");
    return false;
  };

  return (
    <header
      className={cn(
        "sticky top-0 z-40 w-full border-b border-transparent transition-colors",
        scroll && "border-border bg-background/90 backdrop-blur-md",
      )}
    >
      <div className="mx-auto flex h-auto w-full max-w-7xl items-center justify-between px-4 py-3 sm:px-6">
        <a href={home} aria-label="SONAR" className="flex items-center">
          <SonarLogo idPrefix="nav" className="h-7 w-auto text-foreground" />
        </a>

        <nav className="hidden items-center gap-1 lg:flex" aria-label="Main navigation">
          {links.map((link) =>
            link.external ? (
              <a
                key={link.label}
                href={link.href}
                target="_blank"
                rel="noopener noreferrer"
                className="rounded-md px-3.5 py-2 text-[15px] font-medium text-muted-foreground transition-colors hover:text-foreground"
              >
                {link.label}
              </a>
            ) : (
              <Link
                key={link.label}
                href={link.href}
                className={cn(
                  "rounded-md px-3.5 py-2 text-[15px] font-medium transition-colors hover:text-foreground",
                  isActive(link.href) ? "text-primary" : "text-muted-foreground",
                )}
              >
                {link.label}
              </Link>
            ),
          )}
        </nav>

        <div className="hidden items-center gap-1 lg:flex">
          <a
            href={GITHUB_URL}
            target="_blank"
            rel="noopener noreferrer"
            aria-label="GitHub"
            title="GitHub"
            className="inline-flex h-9 items-center gap-1.5 rounded-full px-3 text-sm font-medium text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
          >
            <Github className="h-4 w-4" />
            <span className="hidden xl:inline">GitHub</span>
          </a>
          <button
            type="button"
            onClick={openPalette}
            aria-label={t.nav.quickJumpLabel}
            className="inline-flex h-9 w-9 items-center justify-center rounded-full text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
          >
            <Search className="h-4 w-4" />
          </button>
          <button
            type="button"
            onClick={toggleLang}
            aria-label="Switch language"
            className="inline-flex h-9 min-w-9 items-center justify-center rounded-full px-2.5 font-mono text-xs text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
          >
            {t.nav.langToggle}
          </button>
          <button
            type="button"
            onClick={toggleTheme}
            aria-label={theme === "dark" ? t.nav.themeToLight : t.nav.themeToDark}
            className="inline-flex h-9 w-9 items-center justify-center rounded-full text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
          >
            {theme === "dark" ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
          </button>
          <Button asChild size="sm" className="ml-2 h-9 px-5">
            <a
              href={downloadHref}
              target={downloadExternal ? "_blank" : undefined}
              rel={downloadExternal ? "noopener noreferrer" : undefined}
            >
              <Download className="mr-1.5 h-3.5 w-3.5" />
              {t.nav.downloadCta}
            </a>
          </Button>
        </div>

        <MobileNavbar links={links} />
      </div>
    </header>
  );
}
