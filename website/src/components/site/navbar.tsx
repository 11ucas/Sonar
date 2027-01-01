"use client";

import Link from "next/link";
import { useEffect, useState, type MouseEvent } from "react";
import { CloseIcon, DownloadIcon, GitHubIcon, MenuIcon } from "./icons";
import { SonarLogo } from "./logo";
import type { SiteContent } from "@/lib/content";
import { GITHUB_URL } from "@/lib/site";
import { assetPath, cx } from "@/lib/utils";

type CurrentPage = "home" | "mcp" | null;

interface NavbarProps {
  nav: SiteContent["nav"];
  homePath: string;
  mcpPath: string;
  alternateHref: string;
  alternateLang: "zh" | "en";
  currentPage: CurrentPage;
}

export function Navbar({
  nav,
  homePath,
  mcpPath,
  alternateHref,
  alternateLang,
  currentPage,
}: NavbarProps) {
  const [scrolled, setScrolled] = useState(false);
  const [menuOpen, setMenuOpen] = useState(false);

  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 8);
    onScroll();
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, []);

  useEffect(() => {
    const sync = () => setMenuOpen(window.location.hash === "#mobile-menu");
    sync();
    window.addEventListener("hashchange", sync);
    window.addEventListener("popstate", sync);
    return () => {
      window.removeEventListener("hashchange", sync);
      window.removeEventListener("popstate", sync);
    };
  }, []);

  function closeMenu() {
    if (typeof window === "undefined") return;
    if (window.location.hash === "#mobile-menu") {
      window.history.replaceState(
        null,
        "",
        `${window.location.pathname}${window.location.search}`,
      );
    }
    setMenuOpen(false);
  }

  function openMenu(event: MouseEvent<HTMLAnchorElement>) {
    event.preventDefault();
    window.history.pushState(null, "", "#mobile-menu");
    setMenuOpen(true);
  }

  useEffect(() => {
    if (!menuOpen) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") closeMenu();
    };
    const onResize = () => {
      if (window.innerWidth >= 1020) closeMenu();
    };
    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    window.addEventListener("keydown", onKey);
    window.addEventListener("resize", onResize);
    return () => {
      document.body.style.overflow = previousOverflow;
      window.removeEventListener("keydown", onKey);
      window.removeEventListener("resize", onResize);
    };
  }, [menuOpen]);

  const onHome = currentPage === "home";
  const onMcp = currentPage === "mcp";
  const sectionLinks = [
    { id: "features", label: nav.features },
    { id: "performance", label: nav.performance },
  ];

  return (
    <>
      <header className={cx("site-header", (scrolled || menuOpen) && "is-solid")}>
        <div className="container nav-inner">
          <Link href={homePath} className="brand" aria-label={nav.homeLabel}>
            <SonarLogo idPrefix="nav" />
          </Link>

          <nav className="nav-links" aria-label={nav.primaryNavLabel}>
            {sectionLinks.map((item) =>
              onHome ? (
                <a key={item.id} href={`#${item.id}`} className="nav-link">
                  {item.label}
                </a>
              ) : (
                <Link key={item.id} href={`${homePath}#${item.id}`} className="nav-link">
                  {item.label}
                </Link>
              ),
            )}
            {onMcp ? (
              <a href="#top" className="nav-link is-current" aria-current="page">
                {nav.mcp}
              </a>
            ) : (
              <Link href={mcpPath} className="nav-link">
                {nav.mcp}
              </Link>
            )}
          </nav>

          <div className="nav-actions">
            <a
              href={assetPath(alternateHref)}
              lang={alternateLang === "zh" ? "zh-CN" : "en"}
              hrefLang={alternateLang === "zh" ? "zh-CN" : "en"}
              className="nav-quiet nav-lang"
              aria-label={nav.switchLanguage}
            >
              {nav.switchLanguageShort}
            </a>
            <a
              href={GITHUB_URL}
              target="_blank"
              rel="noopener noreferrer"
              className="nav-quiet nav-github"
              aria-label={nav.github}
            >
              <GitHubIcon width={17} height={17} />
              <span>{nav.github}</span>
            </a>
            {onHome ? (
              <a href="#download" className="button button-primary nav-download">
                <DownloadIcon width={15} height={15} />
                <span>{nav.download}</span>
              </a>
            ) : (
              <Link href={`${homePath}#download`} className="button button-primary nav-download">
                <DownloadIcon width={15} height={15} />
                <span>{nav.download}</span>
              </Link>
            )}
            <a
              href="#mobile-menu"
              className="nav-menu-button"
              aria-label={nav.openMenu}
              aria-controls="mobile-menu"
              aria-expanded={menuOpen}
              onClick={openMenu}
            >
              <MenuIcon width={20} height={20} />
            </a>
          </div>
        </div>
      </header>

      <div id="mobile-menu" className={cx("mobile-menu", menuOpen && "is-open")}>
        <div className="mobile-menu-bar">
          <Link href={homePath} className="brand" aria-label={nav.homeLabel}>
            <SonarLogo idPrefix="mobile-nav" />
          </Link>
          <a
            className="nav-menu-close"
            href="#top"
            aria-label={nav.closeMenu}
            onClick={(event) => {
              event.preventDefault();
              closeMenu();
            }}
          >
            <CloseIcon width={20} height={20} />
          </a>
        </div>
        <nav className="mobile-menu-links" aria-label={nav.primaryNavLabel}>
          {sectionLinks.map((item) =>
            onHome ? (
              <a key={item.id} href={`#${item.id}`} className="mobile-link">
                {item.label}
              </a>
            ) : (
              <Link key={item.id} href={`${homePath}#${item.id}`} className="mobile-link">
                {item.label}
              </Link>
            ),
          )}
          {onMcp ? (
            <a href="#top" className="mobile-link is-current" aria-current="page">
              {nav.mcp}
            </a>
          ) : (
            <Link href={mcpPath} className="mobile-link">
              {nav.mcp}
            </Link>
          )}
          <a
            href={GITHUB_URL}
            target="_blank"
            rel="noopener noreferrer"
            className="mobile-link"
          >
            {nav.github}
          </a>
        </nav>
        <div className="mobile-menu-actions">
          {onHome ? (
            <a href="#download" className="button button-primary mobile-download">
              <DownloadIcon width={17} height={17} />
              {nav.download}
            </a>
          ) : (
            <Link href={`${homePath}#download`} className="button button-primary mobile-download">
              <DownloadIcon width={17} height={17} />
              {nav.download}
            </Link>
          )}
          <a
            href={assetPath(alternateHref)}
            lang={alternateLang === "zh" ? "zh-CN" : "en"}
            hrefLang={alternateLang === "zh" ? "zh-CN" : "en"}
            className="mobile-lang"
          >
            {nav.switchLanguage}
          </a>
        </div>
      </div>
    </>
  );
}
