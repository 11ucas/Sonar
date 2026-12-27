"use client";

import {
  ArrowLeft,
  Bot,
  CheckCircle2,
  Download,
  Eye,
  Gauge,
  HardDrive,
  Layers,
  Network,
  ShieldCheck,
  type LucideIcon,
} from "lucide-react";
import Footer from "@/components/navigation/footer";
import { Navbar } from "@/components/navigation/navbar";
import { Button } from "@/components/ui/button";
import { featureGroupsByLang, featuresPageCopyByLang } from "@/lib/features";
import { assetPath } from "@/lib/utils";
import { QuickJump } from "./quick-jump";
import { useSite } from "./site-provider";

const GROUP_ICONS: Record<string, LucideIcon> = {
  connect: Network,
  preview: Eye,
  workflow: Layers,
  trust: ShieldCheck,
  ai: Bot,
  mount: HardDrive,
  native: Gauge,
};

export function FeaturesPageContent() {
  const { lang, platform, release } = useSite();
  const copy = featuresPageCopyByLang[lang];
  const groups = featureGroupsByLang[lang];
  const home = assetPath("/");

  return (
    <div className="flex min-h-screen flex-col bg-background">
      <Navbar />
      <main id="top" className="flex-1">
        <section className="mx-auto max-w-7xl px-4 pb-10 pt-12 text-center sm:px-6 md:pb-14 md:pt-16">
          <div className="mx-auto max-w-3xl">
            <div className="text-sm font-semibold text-primary">{copy.badge}</div>
            <h1 className="mt-3 text-balance text-4xl font-bold tracking-tighter text-heading sm:text-5xl md:text-6xl">
              {copy.title}
            </h1>
            <p className="mx-auto mt-5 max-w-2xl text-balance text-lg text-muted-foreground md:text-xl">
              {copy.subtitle}
            </p>
            <div className="mt-7 flex flex-col justify-center gap-3 sm:flex-row">
              <Button asChild size="lg">
                <a href={`${home}#install`}>
                  <Download className="mr-2 h-4 w-4" />
                  {copy.download}
                </a>
              </Button>
              <Button asChild variant="secondary" size="lg">
                <a href={home}>
                  <ArrowLeft className="mr-2 h-4 w-4" />
                  {copy.backHome}
                </a>
              </Button>
            </div>
          </div>
        </section>

        <div className="mx-auto max-w-5xl px-4 sm:px-6">
          {groups.map((group) => {
            const Icon = GROUP_ICONS[group.id] ?? CheckCircle2;
            return (
              <section key={group.id} id={group.id} className="scroll-mt-20 border-t border-border py-10 md:py-14">
                <div className="flex items-start gap-4">
                  <span className="mt-0.5 flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-primary/10 text-primary">
                    <Icon className="h-5 w-5" />
                  </span>
                  <div>
                    <h2 className="text-2xl font-bold tracking-tight text-heading md:text-3xl">
                      {group.title}
                    </h2>
                    <p className="mt-2 text-lg text-muted-foreground">{group.description}</p>
                  </div>
                </div>
                <div className="mt-8 grid gap-x-10 gap-y-7 md:grid-cols-2">
                  {group.items.map((item) => (
                    <div key={item.id} className="flex gap-3">
                      <CheckCircle2 className="mt-1 h-5 w-5 shrink-0 text-primary" />
                      <div>
                        <h3 className="text-[17px] font-semibold text-heading">{item.title}</h3>
                        <p className="mt-1.5 text-[15px] leading-relaxed text-muted-foreground">
                          {item.description}
                        </p>
                      </div>
                    </div>
                  ))}
                </div>
              </section>
            );
          })}
          <div className="border-t border-border py-8 text-sm text-muted-foreground">
            {copy.footnote}
          </div>
        </div>
      </main>
      <Footer />
      <QuickJump />
    </div>
  );
}
