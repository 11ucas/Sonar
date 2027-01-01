"use client";

import { CheckCircle2, Cpu, Gauge, Package, Search } from "lucide-react";
import { homeCopyByLang } from "@/lib/home";
import { useSite } from "./site-provider";
import { PlatformIcon } from "./platform-icon";
import { RealShot, SectionGrid, SectionHeading } from "./ui-mock";

const STAT_ICONS = [Gauge, Cpu, Search, Package];

export function NativeSection() {
  const { lang, t } = useSite();
  const zh = lang === "zh";
  const copy = homeCopyByLang[lang].native;

  return (
    <section className="relative isolate scroll-mt-16 overflow-hidden border-t border-border/60 bg-muted/15 py-16 md:py-24">
      <SectionGrid />
      <div className="mx-auto max-w-7xl px-4 sm:px-6">
        <SectionHeading title={copy.title} subtitle={copy.subtitle} />

        <div className="mt-10 grid gap-10 lg:grid-cols-[0.92fr_1.08fr] lg:items-center lg:gap-14">
          <div>
            <ul className="space-y-3">
              {copy.bullets.map((bullet) => (
                <li key={bullet} className="flex items-start gap-2.5 text-sm text-foreground/90 md:text-[15px]">
                  <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0 text-primary" />
                  <span>{bullet}</span>
                </li>
              ))}
            </ul>

            <div className="mt-6 flex flex-wrap items-center gap-2">
              <span className="inline-flex items-center gap-1.5 rounded-full border border-border bg-card px-3 py-1.5 text-xs font-semibold text-heading">
                <span className="h-1.5 w-1.5 rounded-full bg-primary" />
                Go + MyGo
              </span>
              <span className="inline-flex items-center gap-1.5 rounded-full border border-emerald-500/25 bg-emerald-500/10 px-3 py-1.5 text-xs font-semibold text-emerald-700 dark:text-emerald-400">
                <CheckCircle2 className="h-3.5 w-3.5" />
                {copy.noElectron}
              </span>
            </div>

            <div className="mt-7 grid grid-cols-2 gap-3">
              {t.stats.items.map((item, index) => {
                const Icon = STAT_ICONS[index] ?? Gauge;
                return (
                  <div key={item.label} className="rounded-2xl border border-border bg-card p-4">
                    <div className="flex items-center gap-2 text-xl font-bold tracking-tight text-heading md:text-2xl">
                      <Icon className="h-4 w-4 text-primary" />
                      {item.value}
                    </div>
                    <div className="mt-1 text-xs text-muted-foreground md:text-sm">{item.label}</div>
                  </div>
                );
              })}
            </div>

            <div className="mt-5 grid gap-2 sm:grid-cols-3">
              {copy.platforms.map((platform, index) => {
                const os = (["macos", "windows", "linux"] as const)[index];
                return (
                  <div
                    key={platform.name}
                    className="flex items-center gap-2 rounded-xl border border-border bg-card px-3 py-2.5"
                  >
                    <PlatformIcon os={os} className="h-4 w-4 shrink-0" />
                    <div className="min-w-0">
                      <div className="text-xs font-semibold text-heading">{platform.name}</div>
                      <div className="truncate text-[10px] text-muted-foreground">{platform.req}</div>
                    </div>
                  </div>
                );
              })}
            </div>
          </div>

          <div className="relative min-h-[430px] sm:min-h-[520px]">
            <div
              aria-hidden
              className="pointer-events-none absolute inset-6 rounded-full bg-primary/15 blur-3xl"
            />
            <RealShot
              lang={lang}
              name="native-macos"
              alt={zh ? "macOS 上的 Sonar 真实界面" : "Sonar real UI on macOS"}
              className="absolute left-0 top-0 z-10 w-[82%]"
            />
            <RealShot
              lang={lang}
              name="native-windows"
              alt={zh ? "Windows 上的 Sonar 真实界面" : "Sonar real UI on Windows"}
              className="absolute right-0 top-[110px] z-20 w-[78%] sm:top-[140px]"
            />
            <RealShot
              lang={lang}
              name="native-linux"
              alt={zh ? "Linux 上的 Sonar 真实界面" : "Sonar real UI on Linux"}
              className="absolute left-[7%] top-[220px] z-30 w-[80%] sm:top-[275px]"
            />
          </div>
        </div>
      </div>
    </section>
  );
}
