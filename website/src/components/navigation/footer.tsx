"use client";

import Link from "next/link";
import AnimationContainer from "@/components/global/animation-container";
import { TextHoverEffect } from "@/components/ui/text-hover-effect";
import { SonarLogo } from "@/components/site/logo";
import { useSite } from "@/components/site/site-provider";
import { GITHUB_URL } from "@/lib/site";

export default function Footer() {
  const { t } = useSite();

  return (
    <footer className="relative mx-auto flex w-full max-w-6xl flex-col items-center justify-center border-t border-border bg-[radial-gradient(35%_128px_at_50%_0%,rgba(0,0,0,0.06),transparent)] px-6 pb-0 pt-16 md:pb-0 lg:px-8 lg:pt-28 dark:bg-[radial-gradient(35%_128px_at_50%_0%,rgba(255,255,255,0.08),transparent)]">
      <div className="absolute left-1/2 right-1/2 top-0 h-1.5 w-8 -translate-x-1/2 -translate-y-1/2 rounded-full bg-foreground" />

      <div className="grid w-full gap-8 xl:grid-cols-3 xl:gap-8">
        <AnimationContainer delay={0.1}>
          <div className="flex flex-col items-start justify-start md:max-w-[220px]">
            <a href="#top" aria-label="SONAR" className="flex items-start">
              <SonarLogo idPrefix="footer" className="h-7 w-auto text-foreground" />
            </a>
            <p className="mt-4 text-start text-sm text-muted-foreground">{t.footer.tagline}</p>
            <span className="mt-4 flex items-center text-sm text-muted-foreground">
              Apache-2.0 License ·
              <Link
                href={GITHUB_URL}
                target="_blank"
                rel="noopener noreferrer"
                className="ml-1 font-semibold text-foreground hover:underline"
              >
                11ucas/Sonar
              </Link>
            </span>
          </div>
        </AnimationContainer>

        <div className="mt-10 grid grid-cols-1 gap-8 sm:grid-cols-2 xl:col-span-2 xl:mt-0 md:grid-cols-3">
          {t.footer.columns.map((column, columnIndex) => (
            <AnimationContainer key={column.title} delay={0.2 + columnIndex * 0.1}>
              <div>
                <h3 className="font-heading text-base font-medium text-foreground">
                  {column.title}
                </h3>
                <ul className="mt-4 text-sm text-muted-foreground">
                  {column.links.map((link) => (
                    <li key={link.label} className="mt-2">
                      {link.external ? (
                        <a
                          href={link.href}
                          target="_blank"
                          rel="noopener noreferrer"
                          className="transition-colors duration-300 hover:text-foreground"
                        >
                          {link.label}
                        </a>
                      ) : (
                        <a
                          href={link.href}
                          className="transition-colors duration-300 hover:text-foreground"
                        >
                          {link.label}
                        </a>
                      )}
                    </li>
                  ))}
                </ul>
              </div>
            </AnimationContainer>
          ))}
        </div>
      </div>

      <div className="mt-8 flex w-full flex-col items-center gap-3 border-t border-border/40 pt-4 md:flex-row md:justify-between md:pb-8 md:pt-8">
        <AnimationContainer delay={0.5}>
          <p className="text-center text-sm text-muted-foreground md:text-left">
            &copy; {new Date().getFullYear()} {t.footer.copyright}
          </p>
        </AnimationContainer>
        <span className="font-mono text-xs text-muted-foreground">⌘K Quick Jump</span>
      </div>

      <div className="hidden h-[16rem] w-full items-center justify-center md:flex lg:h-[18rem]">
        <TextHoverEffect text="SONAR" />
      </div>
    </footer>
  );
}
