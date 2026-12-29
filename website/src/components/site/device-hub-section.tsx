"use client";

import { CheckCircle2 } from "lucide-react";
import { homeCopyByLang } from "@/lib/home";
import { cn } from "@/lib/utils";
import { useSite } from "./site-provider";
import { RealShot, SectionGrid, SectionHeading } from "./ui-mock";

function StorageComposition({ lang }: { lang: "zh" | "en" }) {
  const zh = lang === "zh";
  return (
    <div className="relative mx-auto w-full sm:h-[470px]">
      <RealShot
        lang={lang}
        name="storage-browse"
        alt={zh ? "Sonar 对象存储文件浏览界面" : "Sonar object storage browser"}
        className="mx-auto sm:absolute sm:left-0 sm:top-10 sm:w-[76%]"
      />
      <RealShot
        lang={lang}
        name="storage-dialog"
        alt={zh ? "Sonar 添加对象存储设备界面" : "Sonar add object storage device dialog"}
        className="mx-auto mt-4 w-full max-w-[420px] sm:absolute sm:right-0 sm:top-0 sm:mt-0 sm:w-[56%] sm:max-w-none"
      />
    </div>
  );
}

export function DeviceHubSection() {
  const { lang } = useSite();
  const zh = lang === "zh";
  const copy = homeCopyByLang[lang].deviceHub;

  const visuals: Record<string, React.ReactNode> = {
    devices: (
      <RealShot
        lang={lang}
        name="devices"
        alt={zh ? "Sonar 主窗口：侧边栏设备与文件列表、原生 Markdown 预览" : "Sonar main window with sidebar devices, file list and native Markdown preview"}
      />
    ),
    storage: <StorageComposition lang={lang} />,
    mount: (
      <RealShot
        lang={lang}
        name="mount"
        alt={zh ? "Sonar 设置中的系统磁盘挂载页面" : "Sonar settings page for system disk mounting"}
      />
    ),
  };

  return (
    <section id="features" className="relative isolate scroll-mt-16 overflow-hidden py-16 md:py-24">
      <SectionGrid />
      <div className="mx-auto max-w-7xl px-4 sm:px-6">
        <SectionHeading title={copy.title} subtitle={copy.subtitle} />
        <div className="mt-14 space-y-16 md:mt-20 md:space-y-24">
          {copy.rows.map((row, index) => {
            const reversed = index % 2 === 1;
            return (
              <div
                key={row.id}
                className="grid items-center gap-8 lg:grid-cols-[minmax(0,0.78fr)_minmax(0,1.22fr)] lg:gap-12"
              >
                <div className={cn(reversed && "lg:order-2")}>
                  <div className="inline-flex max-w-full rounded-full border border-primary/20 bg-primary/10 px-3 py-1 text-xs font-medium leading-relaxed text-primary">
                    {row.tag}
                  </div>
                  <h3 className="mt-4 text-balance text-2xl font-bold tracking-tight text-heading md:text-[2rem]">
                    {row.title}
                  </h3>
                  <p className="mt-3 text-base leading-relaxed text-muted-foreground md:text-lg">
                    {row.description}
                  </p>
                  <ul className="mt-5 space-y-2.5">
                    {row.bullets.map((bullet) => (
                      <li key={bullet} className="flex items-start gap-2.5 text-sm text-foreground/90 md:text-[15px]">
                        <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0 text-primary" />
                        <span>{bullet}</span>
                      </li>
                    ))}
                  </ul>
                </div>
                <div className={cn("min-w-0", reversed && "lg:order-1")}>{visuals[row.id]}</div>
              </div>
            );
          })}
        </div>
      </div>
    </section>
  );
}
