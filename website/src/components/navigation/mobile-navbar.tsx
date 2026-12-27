"use client";

import { useState } from "react";
import {
  BookOpen,
  Cloud,
  Columns2,
  Download,
  Eye,
  Github,
  Layers,
  Menu,
  Moon,
  Network,
  Palette,
  Rocket,
  Search,
  Server,
  Settings,
  Sun,
  type LucideIcon,
} from "lucide-react";
import {
  Accordion,
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
} from "@/components/ui/accordion";
import { Button, buttonVariants } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet";
import { SonarLogo } from "@/components/site/logo";
import { useSite } from "@/components/site/site-provider";
import { getDownloadUrl } from "@/lib/releases";
import { ALPHA_URL, GITHUB_URL, RELEASES_URL } from "@/lib/site";
import { cn } from "@/lib/utils";

const FEATURE_MENU_ICONS: LucideIcon[] = [Server, Cloud, Columns2, Eye, Search];
const DOCS_MENU_ICONS: LucideIcon[] = [BookOpen, Layers, Network, Settings, Palette, Rocket];

export default function MobileNavbar() {
  const {
    t,
    extra,
    theme,
    toggleTheme,
    toggleLang,
    openPalette,
    platform,
    release,
  } = useSite();
  const [isOpen, setIsOpen] = useState(false);
  const close = () => setIsOpen(false);

  const detectedAsset = getDownloadUrl(release, platform.os, platform.arch);
  const downloadHref = platform.os === "unknown" ? "#install" : detectedAsset ?? release.htmlUrl;
  const downloadExternal = platform.os !== "unknown" && !detectedAsset;
  const docsMenu = [
    ...extra.nav.docsMenu,
    {
      label: t.nav.alpha,
      description: "mysonar.app/alpha",
      href: ALPHA_URL,
    },
  ];

  return (
    <div className="flex items-center justify-end lg:hidden">
      <Sheet open={isOpen} onOpenChange={setIsOpen}>
        <SheetTrigger asChild>
          <Button size="icon" variant="ghost" aria-label="Toggle Menu">
            <Menu className="h-5 w-5" />
          </Button>
        </SheetTrigger>
        <SheetContent
          side="right"
          className="w-full max-w-sm overflow-y-auto p-6"
          aria-describedby={undefined}
        >
          <SheetTitle className="sr-only">SONAR</SheetTitle>
          <div className="mt-6 flex flex-col gap-4">
            <a href="#top" onClick={close} aria-label="SONAR" className="self-start">
              <SonarLogo idPrefix="mobile-nav" className="h-7 w-auto text-foreground" />
            </a>

            <div className="flex items-center gap-2">
              <Button asChild className="flex-1">
                <a
                  href={downloadHref}
                  target={downloadExternal ? "_blank" : undefined}
                  rel={downloadExternal ? "noopener noreferrer" : undefined}
                  onClick={close}
                >
                  <Download className="mr-2 h-4 w-4" />
                  {extra.nav.downloadCta}
                </a>
              </Button>
              <Button
                type="button"
                variant="outline"
                size="icon"
                aria-label={t.nav.quickJumpLabel}
                onClick={() => {
                  close();
                  openPalette();
                }}
              >
                <Search className="h-4 w-4" />
              </Button>
            </div>

            <div className="grid grid-cols-2 gap-2">
              <button
                type="button"
                onClick={toggleLang}
                className={cn(buttonVariants({ variant: "outline", size: "sm" }), "w-full")}
              >
                {t.nav.langToggle}
              </button>
              <button
                type="button"
                onClick={toggleTheme}
                className={cn(buttonVariants({ variant: "outline", size: "sm" }), "w-full")}
              >
                {theme === "dark" ? (
                  <Sun className="mr-2 h-4 w-4" />
                ) : (
                  <Moon className="mr-2 h-4 w-4" />
                )}
                {theme === "dark" ? extra.nav.themeLight : extra.nav.themeDark}
              </button>
            </div>

            <Accordion type="single" collapsible className="w-full">
              <AccordionItem value="features" className="last:border-none">
                <AccordionTrigger>{t.nav.features}</AccordionTrigger>
                <AccordionContent>
                  <ul className="flex flex-col gap-1">
                    {extra.nav.featuresMenu.map((item, index) => {
                      const Icon = FEATURE_MENU_ICONS[index] ?? Search;
                      return (
                        <li key={item.href}>
                          <a
                            href={item.href}
                            onClick={close}
                            className="block rounded-lg p-3 transition-colors hover:bg-accent"
                          >
                            <span className="flex items-center gap-2 text-sm font-medium text-foreground">
                              <Icon className="h-4 w-4 text-violet-500 dark:text-violet-300" />
                              {item.label}
                            </span>
                            <span className="mt-1 block text-xs text-muted-foreground">
                              {item.description}
                            </span>
                          </a>
                        </li>
                      );
                    })}
                  </ul>
                </AccordionContent>
              </AccordionItem>

              <AccordionItem value="docs" className="last:border-none">
                <AccordionTrigger>{t.nav.docs}</AccordionTrigger>
                <AccordionContent>
                  <ul className="flex flex-col gap-1">
                    {docsMenu.map((item, index) => {
                      const Icon = DOCS_MENU_ICONS[index] ?? BookOpen;
                      const external = item.href.startsWith("http");
                      return (
                        <li key={item.href}>
                          <a
                            href={item.href}
                            {...(external
                              ? { target: "_blank", rel: "noopener noreferrer" }
                              : {})}
                            onClick={close}
                            className="block rounded-lg p-3 transition-colors hover:bg-accent"
                          >
                            <span className="flex items-center gap-2 text-sm font-medium text-foreground">
                              <Icon className="h-4 w-4 text-violet-500 dark:text-violet-300" />
                              {item.label}
                            </span>
                            <span className="mt-1 block text-xs text-muted-foreground">
                              {item.description}
                            </span>
                          </a>
                        </li>
                      );
                    })}
                  </ul>
                </AccordionContent>
              </AccordionItem>
            </Accordion>

            <div className="flex flex-col">
              <a
                href="#performance"
                onClick={close}
                className="border-b border-border py-3.5 text-sm font-medium text-muted-foreground transition-colors hover:text-foreground"
              >
                {t.nav.performance}
              </a>
              <a
                href="#install"
                onClick={close}
                className="border-b border-border py-3.5 text-sm font-medium text-muted-foreground transition-colors hover:text-foreground"
              >
                {t.nav.install}
              </a>
              <a
                href={RELEASES_URL}
                target="_blank"
                rel="noopener noreferrer"
                onClick={close}
                className="border-b border-border py-3.5 text-sm font-medium text-muted-foreground transition-colors hover:text-foreground"
              >
                {t.nav.releases}
              </a>
              <a
                href={ALPHA_URL}
                target="_blank"
                rel="noopener noreferrer"
                onClick={close}
                className="border-b border-border py-3.5 text-sm font-medium text-muted-foreground transition-colors hover:text-foreground"
              >
                {t.nav.alpha}
              </a>
            </div>

            <div className="flex items-center justify-between border-t border-border pt-4 text-sm text-muted-foreground">
              <a
                href={GITHUB_URL}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-2 transition-colors hover:text-foreground"
              >
                <Github className="h-4 w-4" />
                GitHub
              </a>
              <span className="font-mono text-[11px]">Apache-2.0 · Go + MyGo</span>
            </div>
          </div>
        </SheetContent>
      </Sheet>
    </div>
  );
}
