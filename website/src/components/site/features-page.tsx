"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { ArrowLeft, ArrowRight, Download } from "lucide-react";
import Footer from "@/components/navigation/footer";
import { Navbar } from "@/components/navigation/navbar";
import { Button } from "@/components/ui/button";
import { featureGroupsByLang, featuresPageCopyByLang } from "@/lib/features";
import { assetPath, cn } from "@/lib/utils";
import { CrossTick, MonoTag, SiteContainer } from "./architectural";
import { QuickJump } from "./quick-jump";
import { useSite } from "./site-provider";

export function FeaturesPageContent() {
  const { lang } = useSite();
  const copy = featuresPageCopyByLang[lang];
  const groups = featureGroupsByLang[lang];
  const home = assetPath("/");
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

  return (
    <div className="flex min-h-screen flex-col bg-background">
      <Navbar />
      <main id="top" className="flex-1">
        <section className="relative isolate overflow-hidden border-b border-border/70">
          <div
            aria-hidden="true"
            className="blueprint-grid pointer-events-none absolute inset-0 -z-10 opacity-30"
          />
          <SiteContainer className="py-10 sm:py-14">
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
                <div className="flex items-center gap-3">
                  <CrossTick />
                  <span className="mono-label text-muted-foreground">{copy.eyebrow}</span>
                </div>
                <h1 className="mt-5 max-w-3xl text-balance text-4xl font-semibold leading-[1.02] tracking-[-0.05em] text-foreground sm:text-5xl lg:text-[3.5rem]">
                  {copy.title}
                </h1>
              </div>
              <div>
                <p className="text-balance text-[15px] leading-7 text-muted-foreground sm:text-base">
                  {copy.subtitle}
                </p>
                <div className="mt-5 flex flex-wrap items-center gap-2">
                  <MonoTag>{groups.length} MODULES</MonoTag>
                  <MonoTag tone="muted">
                    {groups.reduce((total, group) => total + group.items.length, 0)} ITEMS
                  </MonoTag>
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
          <div className="grid gap-10 lg:grid-cols-[228px_minmax(0,1fr)] lg:gap-12">
            <aside className="lg:sticky lg:top-20 lg:self-start">
              <div className="mono-label text-muted-foreground">{copy.tocLabel}</div>
              <nav aria-label={copy.tocLabel} className="mt-4 border-t border-border/70">
                {groups.map((group) => {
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
                      <span className="font-mono text-[10px] opacity-65">{group.code}</span>
                      <span>{group.title}</span>
                    </a>
                  );
                })}
              </nav>
              <div className="mt-6 hidden border border-border/70 bg-card/30 p-3 lg:block">
                <div className="font-mono text-[9px] uppercase tracking-[0.14em] text-muted-foreground">
                  {copy.versionLabel}
                </div>
                <p className="mt-2 text-[11px] leading-5 text-muted-foreground">{copy.footnote}</p>
              </div>
            </aside>

            <div className="min-w-0">
              {groups.map((group, groupIndex) => (
                <section
                  key={group.id}
                  id={group.id}
                  className={cn(
                    "scroll-mt-24 border-t border-border/70 pb-14 last:pb-0",
                    groupIndex === 0 ? "border-t-0 pt-0" : "pt-10",
                  )}
                >
                  <div className="grid gap-4 md:grid-cols-[72px_minmax(0,1fr)] md:gap-6">
                    <div className="font-mono text-2xl tracking-[-0.05em] text-muted-foreground/55">
                      {group.code}
                    </div>
                    <div>
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <h2 className="text-2xl font-semibold tracking-[-0.035em] text-foreground sm:text-[1.9rem]">
                          {group.title}
                        </h2>
                        <span className="font-mono text-[10px] uppercase tracking-[0.12em] text-muted-foreground/70">
                          {group.items.length} ITEMS
                        </span>
                      </div>
                      <p className="mt-2 max-w-3xl text-sm leading-6 text-muted-foreground">
                        {group.description}
                      </p>
                    </div>
                  </div>

                  <div className="mt-7 grid border-l border-t border-border/70 md:grid-cols-2 md:pl-0">
                    {group.items.map((item, itemIndex) => (
                      <article
                        key={item.id}
                        className="border-b border-r border-border/70 bg-card/20 p-4 sm:p-5"
                      >
                        <div className="flex items-center justify-between gap-3">
                          <span className="font-mono text-[9px] uppercase tracking-[0.14em] text-muted-foreground/65">
                            {group.code}.{String(itemIndex + 1).padStart(2, "0")}
                          </span>
                          <CrossTick className="text-muted-foreground/60" />
                        </div>
                        <h3 className="mt-3 text-[15px] font-semibold leading-snug text-foreground">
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

              <div className="mt-2 flex flex-wrap items-center justify-between gap-4 border-t border-border/70 pt-6">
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
                  className="inline-flex items-center gap-1.5 font-mono text-[10px] uppercase tracking-[0.12em] text-muted-foreground hover:text-foreground"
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
