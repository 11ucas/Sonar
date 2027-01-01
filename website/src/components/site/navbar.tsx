"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { CloseIcon, DownloadIcon, GitHubIcon, MenuIcon } from "./icons";
import { SonarLogo } from "./logo";
import type { SiteContent } from "@/lib/content";
import { GITHUB_URL } from "@/lib/site";
import { assetPath, cx } from "@/lib/utils";

interface NavbarProps {
  nav: SiteContent["nav"];
  homePath: string;
  mcpPath: string;
  alternateHref: string;
  onHome: boolean;
  alternateLang: "zh" | "en";
}

export function Navbar({ nav, homePath, mcpPath, alternateHref, onHome, alternateLang }: NavbarProps) {
  const [scrolled, setScrolled] = useState(false);
  const [open, setOpen] = useState(false);

  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 8);
    onScroll();
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, []);

  useEffect(() => {
    if (!open) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") setOpen(false);
    };
    const onResize = () => {
      if (window.innerWidth >= 1020) setOpen(false);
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
  }, [open]);

  const close = () => setOpen(false);

  const sectionLinks = [
    { id: "features", label: nav.features },
    { id: "performance", label: nav.performance },
  ];

  return (
    <>
      <header className={cx("site-header", (scrolled || open) && "is-solid")}>
      <div className="container nav-inner">
        <Link href={homePath} className="brand" aria-label={nav.homeLabel} onClick={close}>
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
          {onHome ? (
            <Link href={mcpPath} className="nav-link">
              {nav.mcp}
            </Link>
          ) : (
            <a href="#top" className="nav-link is-current" aria-current="page">
              {nav.mcp}
            </a>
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
          <button
            type="button"
            className="nav-menu-button"
            aria-label={open ? nav.closeMenu : nav.openMenu}
            aria-expanded={open}
            aria-controls="mobile-menu"
            onClick={() => setOpen((value) => !value)}
          >
            {open ? <CloseIcon width={20} height={20} /> : <MenuIcon width={20} height={20} />}
          </button>
        </div>
      </div>

      </header>

      {open ? (
        <div id="mobile-menu" className="mobile-menu">
          <nav className="mobile-menu-links" aria-label={nav.primaryNavLabel}>
            {sectionLinks.map((item) =>
              onHome ? (
                <a key={item.id} href={`#${item.id}`} className="mobile-link" onClick={close}>
                  {item.label}
                </a>
              ) : (
                <Link
                  key={item.id}
                  href={`${homePath}#${item.id}`}
                  className="mobile-link"
                  onClick={close}
                >
                  {item.label}
                </Link>
              ),
            )}
            {onHome ? (
              <Link href={mcpPath} className="mobile-link" onClick={close}>
                {nav.mcp}
              </Link>
            ) : (
              <a href="#top" className="mobile-link" onClick={close}>
                {nav.mcp}
              </a>
            )}
            <a
              href={GITHUB_URL}
              target="_blank"
              rel="noopener noreferrer"
              className="mobile-link"
              onClick={close}
            >
              {nav.github}
            </a>
          </nav>
          <div className="mobile-menu-actions">
            {onHome ? (
              <a href="#download" className="button button-primary mobile-download" onClick={close}>
                <DownloadIcon width={17} height={17} />
                {nav.download}
              </a>
            ) : (
              <Link
                href={`${homePath}#download`}
                className="button button-primary mobile-download"
                onClick={close}
              >
                <DownloadIcon width={17} height={17} />
                {nav.download}
              </Link>
            )}
            <a
              href={assetPath(alternateHref)}
              lang={alternateLang === "zh" ? "zh-CN" : "en"}
              hrefLang={alternateLang === "zh" ? "zh-CN" : "en"}
              className="mobile-lang"
              onClick={close}
            >
              {nav.switchLanguage}
            </a>
          </div>
        </div>
      ) : null}
    </>
  );
}
