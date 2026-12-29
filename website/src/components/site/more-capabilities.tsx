"use client";

import { ArrowRight } from "lucide-react";
import { Button } from "@/components/ui/button";
import { capabilitiesByLang } from "@/lib/capabilities";
import { homeCopyByLang } from "@/lib/home";
import { assetPath } from "@/lib/utils";
import { CapabilityArt } from "./capability-art";
import { useSite } from "./site-provider";
import { SectionGrid, SectionHeading } from "./ui-mock";

export function MoreCapabilities() {
  const { lang } = useSite();
  const copy = homeCopyByLang[lang].more;
  const capabilities = capabilitiesByLang[lang];

  return (
    <section className="relative isolate scroll-mt-16 overflow-hidden border-t border-border/60 py-16 md:py-24">
      <SectionGrid />
      <div className="mx-auto max-w-7xl px-4 sm:px-6">
        <SectionHeading title={copy.title} subtitle={copy.subtitle} align="center" />

        <div className="mt-10 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          {capabilities.map((item) => (
            <a
              key={item.id}
              href={assetPath(item.href)}
              className="group flex flex-col rounded-2xl border border-border bg-card p-4 transition-all hover:-translate-y-0.5 hover:border-primary/40 hover:shadow-[0_18px_40px_-28px_rgba(1,97,239,0.55)]"
            >
              <CapabilityArt id={item.id} />
              <h3 className="mt-3 flex items-center justify-between gap-2 text-[15px] font-semibold text-heading">
                {item.title}
                <ArrowRight className="h-3.5 w-3.5 shrink-0 text-muted-foreground opacity-0 transition-all group-hover:translate-x-0.5 group-hover:text-primary group-hover:opacity-100" />
              </h3>
              <p className="mt-1.5 text-sm leading-relaxed text-muted-foreground">{item.description}</p>
            </a>
          ))}
        </div>

        <div className="mt-10 text-center">
          <Button asChild variant="secondary" size="lg">
            <a href={assetPath("/features/")}>
              {copy.cta}
              <ArrowRight className="ml-2 h-4 w-4" />
            </a>
          </Button>
        </div>
      </div>
    </section>
  );
}
