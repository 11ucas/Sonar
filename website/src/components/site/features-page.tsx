"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { ArrowLeft, ArrowRight, Download } from "lucide-react";
import Footer from "@/components/navigation/footer";
import { Navbar } from "@/components/navigation/navbar";
import { Button } from "@/components/ui/button";
import {
  featureGroupsByLang,
  featuresPageCopyByLang,
  type FeatureBadge,
} from "@/lib/features";
import { assetPath, cn } from "@/lib/utils";
import { MonoTag, SiteContainer } from "./architectural";
import { QuickJump } from "./quick-jump";
import { useSite } from "./site-provider";

type FeatureFilter = "all" | "v1";

function badgeTone(badge: FeatureBadge): "inverse" | "default" | "muted" {
  if (badge === "1.0 NEW") return "inverse";
  if (badge === "1.0 REBUILT") return "default";
  return "muted";
}

export function FeaturesPageContent() {
  const { lang } = useSite();
  const copy = featuresPageCopyByLang[lang];
  const groups = featureGroupsByLang[lang];
  const home = assetPath("/");
  const [filter, setFilter] = useState<FeatureFilter>("all");
  const [activeId, setActiveId] = useState(groups[0]?.id ?? "");

  const visibleGroups = useMemo(
    () =>
      groups
        .map((group) => ({
          ...group,
          items:
            filter === "all"
              ? group.items
              : group.items.filter((item) => item.badge !== "CORE"),
        }))
        .filter((group) => group.items.length > 0),
    [filter, groups],
  );

  const totalItems = groups.reduce((total, group) => total + group.items.length, 0);
  const v1Items = groups.reduce(
    (total, group) =>
      total + group.items.filter((item) => item.badge !== "CORE").length,
    0,
  );

  useEffect(() => {
    setActiveId(visibleGroups[0]?.id ?? "");
  }, [filter, visibleGroups]);

  useEffect(() => {
    const sections = visibleGroups
      .map((group) => document.getElementById(group.id))
      .filter((section): section is HTMLElement => Boolean(section));
    if (!sections.length || typeof IntersectionObserver === "undefined") return;

    const observer = new IntersectionObserver(
      (entries) => {
        const visible = entries
          .filter((entry) => entry.isIntersecting)
          .sort((left, right) => left.boundingClientRect.top - right.boundingClientRect.top);
        if (visible[0]) setActiveId(visible[0].target.id);
      },
      { rootMargin: "-18% 0px -68% 0px", threshold: [0, 1] },
    );
    sections.forEach((section) => observer.observe(section));
    return () => observer.disconnect();
  }, [visibleGroups]);

  return (
    <div className="flex min-h-screen flex-col bg-background">
      <Navbar />
      <main id="top" className="flex-1">
        <section className="border-b border-border/70">
          <SiteContainer className="py-10 sm:py-14 lg:py-16">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <Link
                href={home}
                className="inline-flex items-center gap-1.5 font-mono text-[10px] uppercase tracking-[0.12em] text-muted-foreground transition-colors hover:text-foreground"
              >
                <ArrowLeft className="h-3.5 w-3.5" />
                {copy.backHome}
              </Link>
              <span className="font-mono text-[10px] uppercase tracking-[0.14em] text-muted-foreground">
                {copy.versionLabel}
              </span>
            </div>

            <div className="mt-10 grid gap-8 lg:grid-cols-[minmax(0,1fr)_minmax(0,0.62fr)] lg:items-end">
              <div>
                <div className="mono-label text-muted-foreground">{copy.eyebrow}</div>
                <h1 className="mt-5 max-w-4xl text-balance text-4xl font-semibold leading-[0.98] tracking-[-0.055em] sm:text-5xl lg:text-[3.8rem]">
                  {copy.title}
                </h1>
              </div>
              <div>
                <p className="text-balance text-[15px] leading-7 text-muted-foreground sm:text-base">
                  {copy.subtitle}
                </p>
                <div className="mt-5 flex flex-wrap gap-2">
                  <MonoTag>{groups.length} MODULES</MonoTag>
                  <MonoTag tone="muted">{totalItems} ITEMS</MonoTag>
                  <MonoTag tone="inverse">{v1Items} × 1.0</MonoTag>
                </div>
              </div>
            </div>

            <div className="mt-8 flex flex-wrap items-center gap-2.5 border-t border-border/70 pt-5">
              <Button asChild size="sm">
                <Link href={`${home}#install`}>
                  <Download className="mr-1.5 h-3.5 w-3.5" />
                  {copy.download}
                </Link>
              </Button>
              <Button asChild variant="secondary" size="sm">
                <Link href={assetPath("/mcp/")}>
                  {copy.mcpCta}
                  <ArrowRight className="ml-1.5 h-3.5 w-3.5" />
                </Link>
              </Button>
            </div>
          </SiteContainer>
        </section>

        <SiteContainer className="py-10 sm:py-14">
          <div className="grid gap-10 lg:grid-cols-[220px_minmax(0,1fr)] lg:gap-14">
            <aside className="lg:sticky lg:top-24 lg:self-start">
              <div className="mono-label text-muted-foreground">{copy.filterLabel}</div>
              <div
                className="mt-3 grid gap-1 rounded-xl border border-border/80 bg-card/40 p-1.5"
                role="group"
                aria-label={copy.filterLabel}
              >
                {(
                  [
                    ["all", copy.allLabel, totalItems],
                    ["v1", copy.v1FilterLabel, v1Items],
                  ] as const
                ).map(([id, label, count]) => {
                  const selected = filter === id;
                  return (
                    <button
                      key={id}
                      type="button"
                      aria-pressed={selected}
                      onClick={() => setFilter(id)}
                      className={cn(
                        "flex items-center justify-between gap-3 rounded-lg px-3 py-2 text-left text-xs transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                        selected
                          ? "bg-foreground text-background"
                          : "text-muted-foreground hover:bg-muted hover:text-foreground",
                      )}
                    >
                      <span>{label}</span>
                      <span className="font-mono text-[9px] opacity-65">{count}</span>
                    </button>
                  );
                })}
              </div>

              <div className="mono-label mt-7 text-muted-foreground">{copy.tocLabel}</div>
              <nav aria-label={copy.tocLabel} className="mt-3 border-t border-border/70">
                {visibleGroups.map((group) => {
                  const active = group.id === activeId;
                  return (
                    <a
                      key={group.id}
                      href={`#${group.id}`}
                      className={cn(
                        "-ml-px flex items-baseline gap-3 border-b border-border/60 border-l-2 py-3 pl-3 text-sm transition-colors",
                        active
                          ? "border-l-foreground text-foreground"
                          : "border-l-transparent text-muted-foreground hover:text-foreground",
                      )}
                    >
                      <span className="font-mono text-[10px] opacity-55">{group.code}</span>
                      <span>{group.title}</span>
                    </a>
                  );
                })}
              </nav>

              <p className="mt-6 hidden text-[11px] leading-5 text-muted-foreground lg:block">
                {copy.footnote}
              </p>
            </aside>

            <div className="min-w-0">
              {visibleGroups.map((group, groupIndex) => (
                <section
                  key={group.id}
                  id={group.id}
                  className={cn(
                    "scroll-mt-24 border-t border-border/70 pb-14 last:pb-0",
                    groupIndex === 0 ? "border-t-0 pt-0" : "pt-10",
                  )}
                >
                  <div className="grid gap-4 md:grid-cols-[56px_minmax(0,1fr)] md:gap-5">
                    <div className="font-mono text-2xl tracking-[-0.05em] text-muted-foreground/55">
                      {group.code}
                    </div>
                    <div>
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <h2 className="text-2xl font-semibold tracking-[-0.035em] sm:text-[1.9rem]">
                          {group.title}
                        </h2>
                        <span className="font-mono text-[10px] uppercase tracking-[0.1em] text-muted-foreground/70">
                          {group.items.length} items
                        </span>
                      </div>
                      <p className="mt-2 max-w-3xl text-sm leading-6 text-muted-foreground">
                        {group.description}
                      </p>
                    </div>
                  </div>

                  <div className="mt-7 grid border-l border-t border-border/70 md:grid-cols-2">
                    {group.items.map((item, itemIndex) => (
                      <article
                        key={item.id}
                        className="flex flex-col border-b border-r border-border/70 bg-card/15 p-5"
                      >
                        <div className="flex items-center justify-between gap-3">
                          <span className="font-mono text-[9px] uppercase tracking-[0.12em] text-muted-foreground/65">
                            {group.code}.{String(itemIndex + 1).padStart(2, "0")}
                          </span>
                          <MonoTag tone={badgeTone(item.badge)}>{item.badge}</MonoTag>
                        </div>
                        <h3 className="mt-4 text-base font-semibold leading-snug tracking-[-0.015em]">
                          {item.title}
                        </h3>
                        <p className="mt-2 text-xs leading-6 text-muted-foreground">
                          {item.description}
                        </p>
                      </article>
                    ))}
                  </div>
                </section>
              ))}

              <p className="mt-4 text-xs leading-6 text-muted-foreground lg:hidden">
                {copy.footnote}
              </p>

              <div className="mt-4 flex flex-wrap items-center justify-between gap-4 border-t border-border/70 pt-6">
                <div className="flex flex-wrap gap-2">
                  <Button asChild size="sm">
                    <Link href={`${home}#install`}>
                      <Download className="mr-1.5 h-3.5 w-3.5" />
                      {copy.download}
                    </Link>
                  </Button>
                  <Button asChild variant="secondary" size="sm">
                    <Link href={assetPath("/mcp/")}>
                      {copy.mcpCta}
                      <ArrowRight className="ml-1.5 h-3.5 w-3.5" />
                    </Link>
                  </Button>
                </div>
                <Link
                  href={home}
                  className="inline-flex items-center gap-1.5 font-mono text-[10px] uppercase tracking-[0.1em] text-muted-foreground transition-colors hover:text-foreground"
                >
                  <ArrowLeft className="h-3.5 w-3.5" />
                  {copy.backHome}
                </Link>
              </div>
            </div>
          </div>
        </SiteContainer>
      </main>
      <Footer />
      <QuickJump />
    </div>
  );
}
