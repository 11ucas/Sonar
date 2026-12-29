"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { Github } from "lucide-react";
import { SonarLogo } from "@/components/site/logo";
import { useSite } from "@/components/site/site-provider";
import { GITHUB_URL } from "@/lib/site";
import { assetPath } from "@/lib/utils";

export function Footer() {
  const { t } = useSite();
  const [year, setYear] = useState<number | null>(null);
  useEffect(() => setYear(new Date().getFullYear()), []);

  const normalize = (href: string) => (href.startsWith("/") ? assetPath(href) : href);

  return (
    <footer className="border-t border-border bg-background">
      <div className="mx-auto max-w-7xl px-4 sm:px-6">
        <div className="grid grid-cols-12 gap-8 py-10 md:py-12">
          <div className="col-span-12 lg:col-span-4">
            <a href={assetPath("/")} aria-label="SONAR" className="inline-flex">
              <SonarLogo idPrefix="footer" className="h-7 w-auto text-foreground" />
            </a>
            <p className="mt-3 max-w-xs text-sm text-muted-foreground">{t.footer.tagline}</p>
            <a
              href={GITHUB_URL}
              target="_blank"
              rel="noopener noreferrer"
              className="mt-4 inline-flex items-center gap-2 text-sm text-muted-foreground transition-colors hover:text-foreground"
            >
              <Github className="h-4 w-4" />
              11ucas/Sonar
            </a>
          </div>
          {t.footer.columns.map((column) => (
            <div key={column.title} className="col-span-6 md:col-span-3 lg:col-span-2">
              <div className="mb-3 text-sm font-medium text-foreground">{column.title}</div>
              <ul className="space-y-2.5 text-sm">
                {column.links.map((link) => {
                  const href = normalize(link.href);
                  return (
                    <li key={link.label}>
                      {link.external ? (
                        <a
                          href={href}
                          target="_blank"
                          rel="noopener noreferrer"
                          className="text-muted-foreground transition-colors hover:text-foreground"
                        >
                          {link.label}
                        </a>
                      ) : (
                        <Link
                          href={href}
                          className="text-muted-foreground transition-colors hover:text-foreground"
                        >
                          {link.label}
                        </Link>
                      )}
                    </li>
                  );
                })}
              </ul>
            </div>
          ))}
        </div>
        <div className="flex flex-col gap-2 border-t border-border py-6 text-sm text-muted-foreground md:flex-row md:items-center md:justify-between">
          <span>
            &copy; {year ?? 2026} {t.footer.copyright}
          </span>
          <span className="font-mono text-xs">⌘K Quick Jump</span>
        </div>
      </div>
    </footer>
  );
}

export default Footer;
