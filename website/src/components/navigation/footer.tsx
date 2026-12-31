"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { Github } from "lucide-react";
import { SiteContainer } from "@/components/site/architectural";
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
    <footer className="border-t border-border/50 bg-background">
      <SiteContainer>
        <div className="grid grid-cols-12 gap-8 py-14 md:py-16">
          <div className="col-span-12 lg:col-span-5">
            <a href={assetPath("/")} aria-label="SONAR" className="inline-flex">
              <SonarLogo className="h-6 w-auto text-foreground" />
            </a>
            <p className="mt-4 max-w-sm text-sm leading-6 text-muted-foreground">
              {t.footer.tagline}
            </p>
            <div className="mt-5 flex items-center gap-4">
              <a
                href={GITHUB_URL}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-2 font-mono text-xs text-muted-foreground transition-colors hover:text-foreground"
              >
                <Github className="h-4 w-4" />
                11ucas/Sonar
              </a>
              <span className="font-mono text-[10px] text-muted-foreground/70">
                {t.footer.systemLabel}
              </span>
            </div>
          </div>

          {t.footer.columns.map((column) => (
            <div key={column.title} className="col-span-6 md:col-span-4 lg:col-span-2">
              <div className="mono-label mb-4 text-muted-foreground">{column.title}</div>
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

        <div className="flex flex-col gap-2 border-t border-border/50 py-6 font-mono text-[11px] text-muted-foreground md:flex-row md:items-center md:justify-between">
          <span>
            &copy; {year ?? 2026} {t.footer.copyright}
          </span>
          <span>⌘K Quick Jump · mysonar.app</span>
        </div>
      </SiteContainer>
    </footer>
  );
}

export default Footer;
