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
        <SheetContent
          side="right"
          className="w-full max-w-sm overflow-y-auto border-l border-border bg-background p-6"
          aria-describedby={undefined}
        >
          <SheetTitle className="sr-only">SONAR</SheetTitle>
          <div className="mt-6 flex flex-col gap-4">
            <a href={home} onClick={() => setOpen(false)} aria-label="SONAR" className="self-start">
              <SonarLogo className="h-6 w-auto text-foreground" />
            </a>

            <Button asChild className="w-full">
              <a
                href={downloadHref}
                target={downloadExternal ? "_blank" : undefined}
                rel={downloadExternal ? "noopener noreferrer" : undefined}
                onClick={() => setOpen(false)}
              >
                <Download className="mr-2 h-3.5 w-3.5" />
                {t.nav.downloadCta}
              </a>
            </Button>

            <div className="flex flex-col border-t border-border/70">
              {links.map((link, index) =>
                link.external ? (
                  <a
                    key={link.label}
                    href={link.href}
                    target="_blank"
                    rel="noopener noreferrer"
                    onClick={() => setOpen(false)}
                    className="flex items-center gap-3 border-b border-border/70 py-3.5 text-sm font-medium text-foreground"
                  >
                    <span className="font-mono text-[9px] text-muted-foreground/60">
                      0{index + 1}
                    </span>
                    {link.label}
                  </a>
                ) : (
                  <Link
                    key={link.label}
                    href={link.href}
                    onClick={() => setOpen(false)}
                    className="flex items-center gap-3 border-b border-border/70 py-3.5 text-sm font-medium text-foreground"
                  >
                    <span className="font-mono text-[9px] text-muted-foreground/60">
                      0{index + 1}
                    </span>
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
              className="mt-2 inline-flex items-center gap-2 font-mono text-[11px] text-muted-foreground hover:text-foreground"
            >
              <Github className="h-4 w-4" />
              11ucas/Sonar
            </a>
          </div>
        </SheetContent>
      </Sheet>
    </div>
  );
}
