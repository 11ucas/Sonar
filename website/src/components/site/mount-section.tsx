"use client";

import { useState } from "react";
import { Check, Terminal } from "lucide-react";
import { homeCopyByLang } from "@/lib/home";
import { cn } from "@/lib/utils";
import { MonoTag, SectionHeader, SiteContainer } from "./architectural";
import { CopyButton } from "./copy-command";
import { MediaStage } from "./engineering-frame";
import { useSite } from "./site-provider";

export function MountSection() {
  const { lang, t } = useSite();
  const copy = homeCopyByLang[lang].mount;
  const [commandId, setCommandId] = useState<(typeof copy.commands)[number]["id"]>("mount");
  const active = copy.commands.find((item) => item.id === commandId) ?? copy.commands[0];

  return (
    <section id="mount" className="scroll-mt-20 border-t border-border/70 py-20 sm:py-28 lg:py-32">
      <SiteContainer>
        <SectionHeader
          eyebrow={copy.eyebrow}
          title={copy.title}
          description={copy.description}
          meta={
            <div className="flex flex-wrap gap-2">
              <MonoTag tone="muted">OFF BY DEFAULT</MonoTag>
              <MonoTag tone="muted">S3 · SONAR CONNECT</MonoTag>
              <MonoTag tone="muted">NO MOBILE MOUNT</MonoTag>
            </div>
          }
        />

        <div className="mt-10 grid gap-10 lg:grid-cols-[0.78fr_1.22fr] lg:items-start lg:gap-12">
          <div>
            <div className="mono-label text-muted-foreground">{copy.platformsLabel}</div>
            <div className="mt-4 border-t border-border/70">
              {copy.platforms.map((platform, index) => (
                <div
                  key={platform.id}
                  className="grid grid-cols-[24px_minmax(0,1fr)] gap-3 border-b border-border/70 py-5"
                >
                  <span className="mt-0.5 flex h-5 w-5 items-center justify-center rounded-full bg-foreground text-background">
                    <Check className="h-3 w-3" strokeWidth={2.5} />
                  </span>
                  <div>
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <h3 className="text-base font-semibold tracking-[-0.015em]">{platform.name}</h3>
                      <span className="font-mono text-[10px] uppercase tracking-[0.1em] text-muted-foreground">
                        {platform.requirement}
                      </span>
                    </div>
                    <p className="mt-2 text-sm leading-6 text-muted-foreground">{platform.detail}</p>
                  </div>
                  <span className="sr-only">{index + 1}</span>
                </div>
              ))}
            </div>

            <div className="mt-5 grid gap-2 text-sm leading-6 text-muted-foreground">
              <p className="text-foreground/85">
                {lang === "zh"
                  ? "Copy-on-write 本地暂存：fsync、flush、关闭、重命名或卸载前提交；冲突显式报错，绝不静默覆盖。"
                  : "Local copy-on-write staging commits on fsync, flush, close, rename or unmount; conflicts return explicit errors and never overwrite silently."}
              </p>
              <p>
                {lang === "zh"
                  ? "默认每挂载 1 GiB 暂存配额；提交失败保留暂存，崩溃残留可识别并清理或恢复。"
                  : "Default staging quota is 1 GiB per mount; failed commits keep their data and crashed leftovers can be cleaned or recovered."}
              </p>
            </div>
          </div>

          <MediaStage
            slot="home-mount-terminal"
            className="border-white/10 bg-[#070707] text-zinc-100"
          >
            <div className="flex overflow-x-auto border-b border-white/10 no-scrollbar" role="tablist">
              {copy.commands.map((item) => {
                const selected = item.id === active.id;
                return (
                  <button
                    key={item.id}
                    type="button"
                    role="tab"
                    aria-selected={selected}
                    onClick={() => setCommandId(item.id)}
                    className={cn(
                      "min-w-[110px] flex-1 px-4 py-3 text-left font-mono text-[10px] uppercase tracking-[0.1em] transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-white/60",
                      selected
                        ? "bg-white text-black"
                        : "text-zinc-500 hover:bg-white/[0.05] hover:text-zinc-200",
                    )}
                  >
                    <span className="mr-2 opacity-55">0{copy.commands.indexOf(item) + 1}</span>
                    {item.label}
                  </button>
                );
              })}
            </div>

            <div className="p-5 sm:p-7">
              <div className="flex items-center justify-between gap-3">
                <div className="flex items-center gap-2 font-mono text-[10px] uppercase tracking-[0.12em] text-zinc-500">
                  <Terminal className="h-3.5 w-3.5" />
                  {copy.terminalLabel}
                </div>
                <span className="hidden font-mono text-[9px] uppercase tracking-[0.1em] text-zinc-600 sm:inline">
                  {copy.terminalHint}
                </span>
              </div>

              <div className="mt-6 flex items-start gap-3">
                <span className="select-none font-mono text-sm text-zinc-600">$</span>
                <code className="min-w-0 flex-1 whitespace-pre-wrap break-all font-mono text-[12px] leading-6 text-zinc-100 sm:text-[13px]">
                  {active.command}
                </code>
                <CopyButton
                  text={active.command}
                  copyLabel={t.common.copy}
                  copiedLabel={t.common.copied}
                  failedLabel={t.common.copyFailed}
                  compact
                  className="border-white/15 bg-white/[0.04] text-zinc-400 hover:border-white/35 hover:text-white"
                />
              </div>

              <p className="mt-3 max-w-xl text-xs leading-5 text-zinc-500">
                {active.description}
              </p>

              <div className="mt-7 border-t border-white/10 pt-6">
                <div className="space-y-2.5 font-mono text-[11px] leading-5 text-zinc-400">
                  {active.output.map((line, index) => (
                    <div key={`${active.id}-${line}`} className="flex gap-4">
                      <span className="w-5 shrink-0 select-none text-right text-zinc-700">
                        {String(index + 1).padStart(2, "0")}
                      </span>
                      <span
                        className={cn(
                          "min-w-0 whitespace-pre-wrap break-all",
                          index === active.output.length - 1 && "text-zinc-200",
                        )}
                      >
                        {line}
                      </span>
                    </div>
                  ))}
                </div>
              </div>
            </div>
          </MediaStage>
        </div>

        <p className="mt-8 border-l-2 border-border pl-4 text-xs leading-6 text-muted-foreground">
          {copy.note}
        </p>
      </SiteContainer>
    </section>
  );
}
