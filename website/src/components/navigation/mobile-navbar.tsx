"use client";

import { useState } from "react";
import Link from "next/link";
import { Download, Github, Menu, Moon, Search, Sun } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet";
import { SonarLogo } from "@/components/site/logo";
import { useSite } from "@/components/site/site-provider";
import { getDownloadUrl } from "@/lib/releases";
import { GITHUB_URL } from "@/lib/site";
import { assetPath } from "@/lib/utils";

interface NavLink {
  label: string;
  href: string;
  external: boolean;
}

export default function MobileNavbar({ links }: { links: NavLink[] }) {
  const { t, theme, toggleTheme, toggleLang, openPalette, platform, release } = useSite();
  const [open, setOpen] = useState(false);

  const home = assetPath("/");
  const detected = getDownloadUrl(release, platform.os, platform.arch);
  const downloadHref = platform.os === "unknown" ? `${home}#install` : detected ?? release.htmlUrl;
  const downloadExternal = platform.os !== "unknown" && !detected;

  return (
    <div className="flex items-center lg:hidden">
      <Sheet open={open} onOpenChange={setOpen}>
        <SheetTrigger asChild>
          <Button size="icon" variant="ghost" aria-label="Toggle menu">
            <Menu className="h-5 w-5" />
          </Button>
        </SheetTrigger>
        <SheetContent side="right" className="w-full max-w-sm overflow-y-auto p-6" aria-describedby={undefined}>
          <SheetTitle className="sr-only">SONAR</SheetTitle>
          <div className="mt-6 flex flex-col gap-4">
            <a href={home} onClick={() => setOpen(false)} aria-label="SONAR" className="self-start">
              <SonarLogo idPrefix="mobile-nav" className="h-7 w-auto text-foreground" />
            </a>

            <Button asChild className="w-full">
              <a
                href={downloadHref}
                target={downloadExternal ? "_blank" : undefined}
                rel={downloadExternal ? "noopener noreferrer" : undefined}
                onClick={() => setOpen(false)}
              >
                <Download className="mr-2 h-4 w-4" />
                {t.nav.downloadCta}
              </a>
            </Button>

            <div className="flex flex-col">
              {links.map((link) =>
                link.external ? (
                  <a
                    key={link.label}
                    href={link.href}
                    target="_blank"
                    rel="noopener noreferrer"
                    onClick={() => setOpen(false)}
                    className="border-b border-border py-3.5 text-[15px] font-medium text-foreground"
                  >
                    {link.label}
                  </a>
                ) : (
                  <Link
                    key={link.label}
                    href={link.href}
                    onClick={() => setOpen(false)}
                    className="border-b border-border py-3.5 text-[15px] font-medium text-foreground"
                  >
                    {link.label}
                  </Link>
                ),
              )}
            </div>

            <div className="grid grid-cols-3 gap-2">
              <Button
                type="button"
                variant="secondary"
                size="sm"
                aria-label={t.nav.quickJumpLabel}
                onClick={() => {
                  setOpen(false);
                  openPalette();
                }}
              >
                <Search className="h-4 w-4" />
              </Button>
              <Button type="button" variant="secondary" size="sm" onClick={toggleLang}>
                {t.nav.langToggle}
              </Button>
              <Button type="button" variant="secondary" size="sm" onClick={toggleTheme}>
                {theme === "dark" ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
              </Button>
            </div>

            <a
              href={GITHUB_URL}
              target="_blank"
              rel="noopener noreferrer"
              className="mt-2 inline-flex items-center gap-2 text-sm text-muted-foreground hover:text-foreground"
            >
              <Github className="h-4 w-4" />
              GitHub
            </a>
          </div>
        </SheetContent>
      </Sheet>
    </div>
  );
}
