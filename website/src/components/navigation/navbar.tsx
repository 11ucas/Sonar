"use client";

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

  const home = assetPath("/");
  const featuresHref = assetPath("/features/");
  const mcpHref = assetPath("/mcp/");
  const installHref = `${home}#install`;
  const detected = getDownloadUrl(release, platform.os, platform.arch);
  const downloadHref = platform.os === "unknown" ? installHref : detected ?? release.htmlUrl;
  const downloadExternal = platform.os !== "unknown" && !detected;
  const docsHref = `${REPO}/${lang === "zh" ? "README.zh-CN.md" : "README.md"}`;

  const links = [
    { label: t.nav.features, href: `${home}#access`, external: false },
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
    <header className="sticky top-0 z-40 w-full border-b border-border/70 bg-background/90 backdrop-blur-md">
      <div className="mx-auto flex h-16 w-full max-w-[1240px] items-center justify-between gap-4 px-5 sm:px-8 lg:px-12">
        <a href={home} aria-label="SONAR" className="flex shrink-0 items-center">
          <SonarLogo className="h-6 w-auto text-foreground" />
        </a>

        <nav className="hidden items-center gap-0.5 lg:flex" aria-label="Main navigation">
          {links.map((link) => {
            const active = isActive(link.href);
            const className = cn(
              "inline-flex items-center gap-2 rounded-sm px-3 py-2 text-[13px] transition-colors hover:bg-muted hover:text-foreground",
              active ? "text-foreground" : "text-muted-foreground",
            );
            const content = (
              <>
                {active ? <span className="h-1 w-1 bg-foreground" /> : null}
                {link.label}
              </>
            );
            return link.external ? (
              <a
                key={link.label}
                href={link.href}
                target="_blank"
                rel="noopener noreferrer"
                className={className}
              >
                {content}
              </a>
            ) : (
              <Link key={link.label} href={link.href} className={className}>
                {content}
              </Link>
            );
          })}
        </nav>

        <div className="hidden items-center gap-1 lg:flex">
          <a
            href={GITHUB_URL}
            target="_blank"
            rel="noopener noreferrer"
            aria-label="GitHub"
            title="GitHub"
            className="inline-flex h-8 w-8 items-center justify-center rounded-sm border border-transparent text-muted-foreground transition-colors hover:border-border hover:bg-muted hover:text-foreground"
          >
            <Github className="h-4 w-4" />
          </a>
          <button
            type="button"
            onClick={openPalette}
            aria-label={t.nav.quickJumpLabel}
            title={t.nav.quickJumpLabel}
            className="inline-flex h-8 items-center gap-1.5 rounded-sm border border-transparent px-2 font-mono text-[10px] text-muted-foreground transition-colors hover:border-border hover:bg-muted hover:text-foreground"
          >
            <Search className="h-3.5 w-3.5" />
            <span className="hidden xl:inline">K</span>
          </button>
          <button
            type="button"
            onClick={toggleLang}
            aria-label="Switch language"
            className="inline-flex h-8 min-w-8 items-center justify-center rounded-sm border border-transparent px-2 font-mono text-[10px] text-muted-foreground transition-colors hover:border-border hover:bg-muted hover:text-foreground"
          >
            {t.nav.langToggle}
          </button>
          <button
            type="button"
            onClick={toggleTheme}
            aria-label={theme === "dark" ? t.nav.themeToLight : t.nav.themeToDark}
            title={theme === "dark" ? t.nav.themeToLight : t.nav.themeToDark}
            className="inline-flex h-8 w-8 items-center justify-center rounded-sm border border-transparent text-muted-foreground transition-colors hover:border-border hover:bg-muted hover:text-foreground"
          >
            {theme === "dark" ? <Sun className="h-3.5 w-3.5" /> : <Moon className="h-3.5 w-3.5" />}
          </button>
          <Button asChild size="sm" className="ml-2">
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
