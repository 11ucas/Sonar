"use client";

import { CheckCircle2, Link2, QrCode } from "lucide-react";
import { homeCopyByLang } from "@/lib/home";
import { useSite } from "./site-provider";
import { RealShot, SectionGrid, SectionHeading } from "./ui-mock";

export function ConnectSection() {
  const { lang } = useSite();
  const zh = lang === "zh";
  const copy = homeCopyByLang[lang].connect;

  return (
    <section className="relative isolate scroll-mt-16 overflow-hidden border-t border-border/60 py-16 md:py-24">
      <SectionGrid />
      <div className="mx-auto max-w-7xl px-4 sm:px-6">
        <div className="grid gap-10 lg:grid-cols-[0.95fr_1.05fr] lg:items-center lg:gap-14">
          <div>
            <SectionHeading title={copy.title} subtitle={copy.subtitle} />
            <div className="mt-6 grid gap-2.5 sm:grid-cols-2">
              {copy.methods.map((item) => {
                const Icon = item.id === "scan" ? QrCode : Link2;
                return (
                  <div key={item.id} className="rounded-2xl border border-border bg-card p-3.5">
                    <div className="flex items-center gap-2 text-sm font-semibold text-heading">
                      <Icon className="h-4 w-4 text-primary" />
                      {item.label}
                    </div>
                    <p className="mt-1.5 text-xs leading-relaxed text-muted-foreground">{item.description}</p>
                  </div>
                );
              })}
            </div>
            <ul className="mt-6 space-y-2.5">
              {copy.bullets.map((bullet) => (
                <li key={bullet} className="flex items-start gap-2.5 text-sm text-foreground/90 md:text-[15px]">
                  <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0 text-primary" />
                  <span>{bullet}</span>
                </li>
              ))}
            </ul>
          </div>
          <div className="min-w-0">
            <RealShot
              lang={lang}
              name="connect"
              alt={zh ? "Sonar Connect 设置界面：真实二维码、邀请链接与复制链接操作" : "Sonar Connect settings with real QR code, invite link and copy action"}
            />
          </div>
        </div>
      </div>
    </section>
  );
}
