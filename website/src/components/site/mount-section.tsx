"use client";

import { useState } from "react";
import { ArrowRight } from "lucide-react";
import { homeCopyByLang } from "@/lib/home";
import { MOUNT_DOCS_URL } from "@/lib/site";
import { cn } from "@/lib/utils";
import { SectionFrame, SectionHeader } from "./architectural";
import { CopyButton } from "./copy-command";
import { EngineeringFrame } from "./engineering-frame";
import { useSite } from "./site-provider";

export function MountSection() {
  const { lang, t } = useSite();
  const copy = homeCopyByLang[lang].mount;
  const [activeCli, setActiveCli] = useState(copy.cliItems[1].id);
  const currentCli =
    copy.cliItems.find((item) => item.id === activeCli) ?? copy.cliItems[0];

  return (
    <SectionFrame id="mount">
      <div className="grid gap-12 lg:grid-cols-[minmax(0,0.92fr)_minmax(0,1.08fr)] lg:items-center lg:gap-14">
        <div className="min-w-0">
          <SectionHeader
            align="left"
            eyebrow={copy.eyebrow}
            title={copy.title}
            description={copy.description}
          />

          <div className="mt-8 divide-y divide-border/60 border-y border-border/60">
            {copy.platforms.map((platform) => (
              <div
                key={platform.name}
                className="grid gap-1 py-3.5 sm:grid-cols-[120px_112px_minmax(0,1fr)] sm:items-baseline sm:gap-3"
              >
                <span className="font-mono text-xs font-medium text-foreground">
                  {platform.name}
                </span>
                <span className="font-mono text-[11px] text-foreground/75">{platform.req}</span>
                <span className="text-xs leading-5 text-muted-foreground">{platform.note}</span>
              </div>
            ))}
          </div>

          <div className="mt-7 space-y-4">
            {copy.highlights.map((item) => (
              <div key={item.title}>
                <h3 className="text-sm font-semibold text-foreground">{item.title}</h3>
                <p className="mt-1 text-sm leading-6 text-muted-foreground">{item.description}</p>
              </div>
            ))}
          </div>

          <div className="mt-7 flex flex-wrap items-center justify-between gap-4 border-t border-border/50 pt-5">
            <p className="max-w-md text-xs leading-5 text-muted-foreground">{copy.limits}</p>
            <a
              href={MOUNT_DOCS_URL}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex shrink-0 items-center gap-1.5 text-sm font-medium text-foreground transition-opacity hover:opacity-80"
            >
              <span>{copy.cta}</span>
              <ArrowRight className="h-3.5 w-3.5" />
            </a>
          </div>
        </div>

        <div className="min-w-0">
          <EngineeringFrame
            slot="mount-cli"
            title={copy.cliTitle}
            headerRight={
              <CopyButton
                text={currentCli.command}
                label={t.common.copy}
                copiedLabel={t.common.copied}
                failedLabel={t.common.copyFailed}
                compact
                className="h-6 border-white/15 bg-black/70 text-zinc-400 hover:border-white/35 hover:text-white"
              />
            }
          >
            <div className="flex flex-wrap items-center gap-1.5 border-b border-white/[0.08] px-4 py-3" role="tablist">
              {copy.cliItems.map((item) => {
                const selected = item.id === currentCli.id;
                return (
                  <button
                    key={item.id}
                    type="button"
                    role="tab"
                    aria-selected={selected}
                    onClick={() => setActiveCli(item.id)}
                    className={cn(
                      "rounded-full border px-3 py-1 font-mono text-[10px] transition-colors",
                      selected
                        ? "border-white bg-white text-black"
                        : "border-white/12 text-zinc-400 hover:border-white/30 hover:text-zinc-100",
                    )}
                  >
                    {item.label}
                  </button>
                );
              })}
            </div>

            <div className="min-h-[260px] p-5 font-mono text-xs leading-6">
              <div className="flex items-start gap-2.5 text-zinc-100">
                <span className="select-none text-zinc-500">$</span>
                <code className="min-w-0 flex-1 break-all">{currentCli.command}</code>
              </div>

              <div className="mt-4 space-y-2 border-t border-white/[0.08] pt-4 text-[11px] leading-5">
                {currentCli.output.map((entry) => (
                  <div
                    key={entry.line}
                    className={cn(
                      entry.tone === "ok" && "text-emerald-300",
                      entry.tone === "accent" && "text-zinc-200",
                      entry.tone === "muted" && "text-zinc-500",
                    )}
                  >
                    {entry.line}
                  </div>
                ))}
              </div>
            </div>
          </EngineeringFrame>
        </div>
      </div>
    </SectionFrame>
  );
}
