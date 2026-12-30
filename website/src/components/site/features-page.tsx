"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { ArrowLeft, ArrowRight, Download } from "lucide-react";
import Footer from "@/components/navigation/footer";
import { Navbar } from "@/components/navigation/navbar";
import { Button } from "@/components/ui/button";
import { featureGroupsByLang, featuresPageCopyByLang } from "@/lib/features";
import { assetPath, cn } from "@/lib/utils";
import { MonoTag, SiteContainer } from "./architectural";
import { QuickJump } from "./quick-jump";
import { useSite } from "./site-provider";

export function FeaturesPageContent() {
  const { lang } = useSite();
  const copy = featuresPageCopyByLang[lang];
  const allGroups = featureGroupsByLang[lang];
  const home = assetPath("/");
  const [filterMode, setFilterMode] = useState<"all" | "v1">("all");

  const groups = useMemo(() => {
    if (filterMode === "all") return allGroups;
    return allGroups
      .map((group) => ({
        ...group,
        items: group.items.filter((item) => item.stage !== "core"),
      }))
      .filter((group) => group.items.length > 0);
  }, [allGroups, filterMode]);

  const [activeId, setActiveId] = useState(groups[0]?.id ?? "");

  useEffect(() => {
    const sections = groups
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
      { rootMargin: "-16% 0px -68% 0px", threshold: [0, 1] },
    );
    sections.forEach((section) => observer.observe(section));
    return () => observer.disconnect();
  }, [groups]);

  const totalItems = groups.reduce((total, group) => total + group.items.length, 0);

  return (
    <div className="flex min-h-screen flex-col bg-background">
      <Navbar />
      <main id="top" className="flex-1">
        <section className="relative isolate overflow-hidden border-b border-border/50">
          <div
            aria-hidden="true"
            className="hero-spotlight pointer-events-none absolute inset-x-0 top-0 -z-10 h-[420px]"
          />
          <SiteContainer className="py-12 sm:py-16">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <Link
                href={home}
                className="inline-flex items-center gap-1.5 font-mono text-[11px] text-muted-foreground transition-colors hover:text-foreground"
              >
                <ArrowLeft className="h-3.5 w-3.5" />
                {copy.backHome}
              </Link>
              <span className="font-mono text-[11px] text-muted-foreground">
                {copy.versionLabel} · {totalItems} ITEMS
              </span>
            </div>

            <div className="mt-10 max-w-3xl">
              <div className="mono-label text-muted-foreground">{copy.eyebrow}</div>
              <h1 className="mt-4 text-balance text-4xl font-semibold leading-[1.04] tracking-[-0.045em] text-foreground sm:text-5xl">
                {copy.title}
              </h1>
              <p className="mt-4 max-w-2xl text-balance text-base leading-7 text-muted-foreground sm:text-lg">
                {copy.subtitle}
              </p>
            </div>

            <div className="mt-8 flex flex-wrap items-center justify-between gap-4 border-t border-border/50 pt-6">
              <div
                className="inline-flex rounded-full border border-border/80 bg-card/60 p-1"
                role="tablist"
                aria-label="Filter capabilities"
              >
                {(
                  [
                    ["all", copy.filterAll],
                    ["v1", copy.filterV1],
                  ] as const
                ).map(([mode, label]) => {
                  const selected = filterMode === mode;
                  return (
                    <button
                      key={mode}
                      type="button"
                      role="tab"
                      aria-selected={selected}
                      onClick={() => setFilterMode(mode)}
                      className={cn(
                        "rounded-full px-4 py-1.5 text-xs font-medium transition-colors",
                        selected
                          ? "bg-foreground text-background"
                          : "text-muted-foreground hover:text-foreground",
                      )}
                    >
                      {label}
                    </button>
                  );
                })}
              </div>

              <div className="flex flex-wrap items-center gap-2.5">
                <Button asChild size="sm" className="rounded-full px-4">
                  <Link href={`${home}#install`}>
                    <Download className="mr-1.5 h-3.5 w-3.5" />
                    {copy.download}
                  </Link>
                </Button>
                <Button asChild variant="secondary" size="sm" className="rounded-full px-4">
                  <Link href={assetPath("/mcp/")}>
                    {copy.mcpCta}
                    <ArrowRight className="ml-1.5 h-3.5 w-3.5" />
                  </Link>
                </Button>
              </div>
            </div>
          </SiteContainer>
        </section>

        <SiteContainer className="py-12 sm:py-16">
          <div className="grid gap-12 lg:grid-cols-[220px_minmax(0,1fr)]">
            <aside className="lg:sticky lg:top-24 lg:self-start">
              <div className="mono-label text-muted-foreground">{copy.tocLabel}</div>
              <nav aria-label={copy.tocLabel} className="mt-4 space-y-0.5">
                {groups.map((group) => {
                  const active = group.id === activeId;
                  return (
                    <a
                      key={group.id}
                      href={`#${group.id}`}
                      className={cn(
                        "flex items-baseline gap-3 rounded-lg px-3 py-2 text-sm transition-colors",
                        active
                          ? "bg-muted text-foreground font-medium"
                          : "text-muted-foreground hover:text-foreground",
                      )}
                    >
                      <span className="font-mono text-[10px] opacity-60">{group.code}</span>
                      <span>{group.title}</span>
                    </a>
                  );
                })}
              </nav>
              <p className="mt-6 hidden rounded-xl border border-border/60 bg-card/40 p-4 text-[11px] leading-5 text-muted-foreground lg:block">
                {copy.footnote}
              </p>
            </aside>

            <div className="min-w-0 space-y-16">
              {groups.map((group) => (
                <section key={group.id} id={group.id} className="scroll-mt-24">
                  <div className="border-b border-border/50 pb-5">
                    <div className="font-mono text-xs text-muted-foreground">{group.code}</div>
                    <h2 className="mt-2 text-2xl font-semibold tracking-[-0.03em] text-foreground sm:text-3xl">
                      {group.title}
                    </h2>
                    <p className="mt-2 max-w-3xl text-sm leading-6 text-muted-foreground">
                      {group.description}
                    </p>
                  </div>

                  <div className="mt-6 grid gap-4 md:grid-cols-2">
                    {group.items.map((item) => (
                      <article
                        key={item.id}
                        className="rounded-xl border border-border/60 bg-card/35 p-5"
                      >
                        <div className="flex items-start justify-between gap-3">
                          <h3 className="text-[15px] font-semibold leading-snug text-foreground">
                            {item.title}
                          </h3>
                          <MonoTag
                            tone={
                              item.stage === "new"
                                ? "inverse"
                                : item.stage === "rebuilt"
                                  ? "default"
                                  : "muted"
                            }
                            className="shrink-0"
                          >
                            {copy.stageLabels[item.stage]}
                          </MonoTag>
                        </div>
                        <p className="mt-2.5 text-xs leading-6 text-muted-foreground">
                          {item.description}
                        </p>
                      </article>
                    ))}
                  </div>
                </section>
              ))}

              <div className="flex flex-wrap items-center justify-between gap-4 border-t border-border/50 pt-8">
                <div className="flex flex-wrap gap-2.5">
                  <Button asChild size="sm" className="rounded-full px-4">
                    <Link href={`${home}#install`}>
                      <Download className="mr-1.5 h-3.5 w-3.5" />
                      {copy.download}
                    </Link>
                  </Button>
                  <Button asChild variant="secondary" size="sm" className="rounded-full px-4">
                    <Link href={assetPath("/mcp/")}>
                      {copy.mcpCta}
                      <ArrowRight className="ml-1.5 h-3.5 w-3.5" />
                    </Link>
                  </Button>
                </div>
                <Link
                  href={home}
                  className="inline-flex items-center gap-1.5 font-mono text-xs text-muted-foreground hover:text-foreground"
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
