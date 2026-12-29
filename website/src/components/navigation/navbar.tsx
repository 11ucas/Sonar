"use client";

import { useEffect, useState } from "react";
import {
  BookOpen,
  Cloud,
  Columns2,
  Download,
  Eye,
  Layers,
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
import MaxWidthWrapper from "@/components/global/max-width-wrapper";
import { Button, buttonVariants } from "@/components/ui/button";
import {
  NavigationMenu,
  NavigationMenuContent,
  NavigationMenuItem,
  NavigationMenuLink,
  NavigationMenuList,
  NavigationMenuTrigger,
  navigationMenuTriggerStyle,
} from "@/components/ui/navigation-menu";
import { getDownloadUrl } from "@/lib/releases";
import { ALPHA_URL, RELEASES_URL } from "@/lib/site";
import { cn } from "@/lib/utils";
import { SonarLogo } from "@/components/site/logo";
import MobileNavbar from "./mobile-navbar";
import { useSite } from "@/components/site/site-provider";

const FEATURE_MENU_ICONS: LucideIcon[] = [Server, Cloud, Columns2, Eye, Search];
const DOCS_MENU_ICONS: LucideIcon[] = [BookOpen, Layers, Network, Settings, Palette, Rocket];

const NavMenuListItem = ({
  title,
  description,
  href,
  icon: Icon,
}: {
  title: string;
  description: string;
  href: string;
  icon: LucideIcon;
}) => {
  const external = href.startsWith("http");
  return (
    <li>
      <NavigationMenuLink asChild>
        <a
          href={href}
          {...(external ? { target: "_blank", rel: "noopener noreferrer" } : {})}
          className="block select-none space-y-1 rounded-lg p-3 leading-none no-underline outline-none transition-colors hover:bg-accent hover:text-accent-foreground focus:bg-accent focus:text-accent-foreground"
        >
          <div className="flex items-center space-x-2 text-foreground">
            <Icon className="h-4 w-4 text-violet-500 dark:text-violet-300" />
            <span className="text-sm font-medium leading-none">{title}</span>
          </div>
          <p className="mt-1.5 line-clamp-1 text-xs leading-snug text-muted-foreground">
            {description}
          </p>
        </a>
      </NavigationMenuLink>
    </li>
  );
};

export function Navbar() {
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
  const [scroll, setScroll] = useState(false);

  useEffect(() => {
    const handleScroll = () => setScroll(window.scrollY > 8);
    handleScroll();
    window.addEventListener("scroll", handleScroll, { passive: true });
    return () => window.removeEventListener("scroll", handleScroll);
  }, []);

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
    <header
      className={cn(
        "sticky inset-x-0 top-0 z-[60] h-14 w-full select-none border-b border-transparent transition-colors duration-200",
        scroll && "border-border/70 bg-background/70 backdrop-blur-md",
      )}
    >
      <MaxWidthWrapper className="flex h-full items-center justify-between">
        <div className="flex items-center gap-5 xl:gap-8">
          <a href="#top" aria-label="SONAR" className="flex items-center gap-2">
            <SonarLogo idPrefix="nav" className="h-7 w-auto text-foreground" />
            <span className="hidden rounded-full border border-border px-2 py-0.5 font-mono text-[10px] text-muted-foreground sm:inline-block">
              Apache-2.0
            </span>
          </a>

          <NavigationMenu className="hidden lg:flex">
            <NavigationMenuList>
              <NavigationMenuItem>
                <NavigationMenuTrigger>{t.nav.features}</NavigationMenuTrigger>
                <NavigationMenuContent>
                  <ul className="grid gap-1 rounded-xl p-4 md:w-[460px] lg:w-[540px] lg:grid-cols-[.75fr_1fr]">
                    <li className="relative row-span-5 overflow-hidden rounded-lg pr-2">
                      <div className="absolute inset-0 z-10 h-full w-[calc(100%-10px)] bg-[linear-gradient(to_right,rgba(120,120,120,0.22)_1px,transparent_1px),linear-gradient(to_bottom,rgba(120,120,120,0.22)_1px,transparent_1px)] bg-[size:1rem_1rem]" />
                      <NavigationMenuLink asChild className="relative z-20">
                        <a
                          href="#features"
                          className="flex h-full w-full select-none flex-col justify-end rounded-lg bg-gradient-to-b from-muted/50 to-muted p-4 no-underline outline-none transition-colors focus:shadow-md"
                        >
                          <span className="mb-2 mt-4 font-heading text-lg font-medium text-foreground">
                            {extra.featuresSection.badge}
                          </span>
                          <span className="text-sm leading-tight text-muted-foreground">
                            {t.featuresSection.title}
                          </span>
                        </a>
                      </NavigationMenuLink>
                    </li>
                    {extra.nav.featuresMenu.map((item, index) => (
                      <NavMenuListItem
                        key={item.href}
                        title={item.label}
                        description={item.description}
                        href={item.href}
                        icon={FEATURE_MENU_ICONS[index] ?? Search}
                      />
                    ))}
                  </ul>
                </NavigationMenuContent>
              </NavigationMenuItem>

              <NavigationMenuItem>
                <a href="#performance" className={navigationMenuTriggerStyle()}>
                  {t.nav.performance}
                </a>
              </NavigationMenuItem>

              <NavigationMenuItem>
                <a href="#install" className={navigationMenuTriggerStyle()}>
                  {t.nav.install}
                </a>
              </NavigationMenuItem>

              <NavigationMenuItem>
                <NavigationMenuTrigger>{t.nav.docs}</NavigationMenuTrigger>
                <NavigationMenuContent>
                  <ul className="grid gap-1 rounded-xl p-4 md:w-[460px] lg:w-[560px] lg:grid-cols-2">
                    {docsMenu.map((item, index) => (
                      <NavMenuListItem
                        key={item.href}
                        title={item.label}
                        description={item.description}
                        href={item.href}
                        icon={DOCS_MENU_ICONS[index] ?? BookOpen}
                      />
                    ))}
                  </ul>
                </NavigationMenuContent>
              </NavigationMenuItem>

              <NavigationMenuItem>
                <a
                  href={RELEASES_URL}
                  target="_blank"
                  rel="noopener noreferrer"
                  className={navigationMenuTriggerStyle()}
                >
                  {t.nav.releases}
                </a>
              </NavigationMenuItem>
            </NavigationMenuList>
          </NavigationMenu>
        </div>

        <div className="hidden items-center gap-1 lg:flex">
          <button
            type="button"
            onClick={openPalette}
            aria-label={t.nav.quickJumpLabel}
            className={cn(buttonVariants({ variant: "ghost", size: "sm" }), "gap-1.5 px-2.5")}
          >
            <Search className="h-4 w-4" />
            <span className="hidden xl:inline">{t.nav.quickJumpLabel}</span>
            <kbd className="hidden rounded border border-border bg-muted px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground sm:inline-block">
              ⌘K
            </kbd>
          </button>
          <button
            type="button"
            onClick={toggleLang}
            aria-label="Switch language"
            className={cn(buttonVariants({ variant: "ghost", size: "sm" }), "px-2.5 font-mono text-xs")}
          >
            {t.nav.langToggle}
          </button>
          <button
            type="button"
            onClick={toggleTheme}
            aria-label={theme === "dark" ? t.nav.themeToLight : t.nav.themeToDark}
            title={theme === "dark" ? t.nav.themeToLight : t.nav.themeToDark}
            className={buttonVariants({ variant: "ghost", size: "icon" })}
          >
            {theme === "dark" ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
          </button>
          <Button asChild size="sm" className="ml-1">
            <a
              href={downloadHref}
              target={downloadExternal ? "_blank" : undefined}
              rel={downloadExternal ? "noopener noreferrer" : undefined}
            >
              <Download className="mr-1.5 h-3.5 w-3.5" />
              {extra.nav.downloadCta}
            </a>
          </Button>
        </div>

        <MobileNavbar />
      </MaxWidthWrapper>
    </header>
  );
}
