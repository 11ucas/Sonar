"use client";

import { ArrowRight } from "lucide-react";
import { homeCopyByLang } from "@/lib/home";
import { MOUNT_DOCS_URL } from "@/lib/site";
import { CrossTick, SectionFrame, SectionHeader } from "./architectural";
import { CopyButton } from "./copy-command";
import { EngineeringFrame, FrameWindowBar } from "./engineering-frame";
import { useSite } from "./site-provider";

export function MountSection() {
  const { lang, t } = useSite();
  const copy = homeCopyByLang[lang].mount;

  return (
    <SectionFrame id="mount">
      <SectionHeader
        eyebrow={copy.eyebrow}
        title={copy.title}
        description={copy.description}
      />

      <div className="pt-8">
        <div className="mono-label mb-3 text-muted-foreground">{copy.platformLabel}</div>
        <div className="grid border-l border-t border-border/70 md:grid-cols-3">
          {copy.platforms.map((platform, index) => (
            <div
              key={platform.name}
              className="border-b border-r border-border/70 bg-card/40 p-5"
            >
              <div className="flex items-start justify-between gap-3">
                <h3 className="font-mono text-sm uppercase tracking-[0.04em] text-foreground">
                  {platform.name}
                </h3>
                <span className="font-mono text-[10px] text-muted-foreground/60">
                  0{index + 1}
                </span>
              </div>
              <div className="mt-3 font-mono text-[10px] uppercase tracking-[0.12em] text-foreground/75">
                {platform.req}
              </div>
              <p className="mt-3 text-xs leading-5 text-muted-foreground">{platform.note}</p>
            </div>
          ))}
        </div>

        <div className="mt-8 grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
          <div className="min-w-0">
            <div className="mono-label mb-3 text-muted-foreground">{copy.featureLabel}</div>
            <div className="grid border-l border-t border-border/70 sm:grid-cols-2">
              {copy.features.map((feature, index) => (
                <div
                  key={feature.title}
                  className="border-b border-r border-border/70 p-5"
                >
                  <div className="flex items-center justify-between gap-3">
                    <CrossTick className="text-foreground/70" />
                    <span className="font-mono text-[10px] text-muted-foreground/60">
                      {String(index + 1).padStart(2, "0")}
                    </span>
                  </div>
                  <h3 className="mt-4 text-[15px] font-semibold leading-snug text-foreground">
                    {feature.title}
                  </h3>
                  <p className="mt-2 text-xs leading-6 text-muted-foreground">{feature.description}</p>
                </div>
              ))}
            </div>
          </div>

          <div className="min-w-0">
            <EngineeringFrame
              slot="MOUNT / CLI SESSION"
              title={copy.cliLabel}
              mediaNote="TERMINAL / INTERACTIVE PLACEHOLDER"
            >
              <FrameWindowBar title={copy.cliLabel} meta="SHELL / READY" />
              <div className="p-4">
                <p className="font-mono text-[9px] leading-5 text-zinc-500">{copy.cliNote}</p>
                <div className="mt-3 space-y-2 border-b border-white/10 pb-4">
                  {copy.cliCommands.map((command, index) => (
                    <div key={command} className="flex items-start gap-2 font-mono text-[10px] leading-5">
                      <span className="select-none text-zinc-600">$</span>
                      <code className="min-w-0 flex-1 whitespace-pre-wrap break-all text-zinc-200">
                        {command}
                      </code>
                      {index === 1 ? (
                        <CopyButton
                          text={command}
                          label={t.common.copy}
                          copiedLabel={t.common.copied}
                          failedLabel={t.common.copyFailed}
                          compact
                          className="border-white/15 bg-black text-zinc-400 hover:border-white/35 hover:text-white"
                        />
                      ) : null}
                    </div>
                  ))}
                </div>
                <div className="mt-4 space-y-1.5 font-mono text-[10px] leading-4">
                  {copy.cliOutput.map((line) => (
                    <div
                      key={line.line}
                      className={line.tone === "ok" ? "text-zinc-200" : "text-zinc-500"}
                    >
                      <span className="mr-2 text-zinc-600">{line.tone === "ok" ? "●" : "○"}</span>
                      {line.line}
                    </div>
                  ))}
                </div>
              </div>
            </EngineeringFrame>
          </div>
        </div>

        <div className="mt-6 flex flex-col gap-3 border-t border-border/70 pt-5 md:flex-row md:items-start md:justify-between">
          <p className="max-w-3xl text-xs leading-6 text-muted-foreground">{copy.limits}</p>
          <a
            href={MOUNT_DOCS_URL}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex shrink-0 items-center gap-1.5 text-xs font-medium text-foreground underline decoration-border underline-offset-4 hover:decoration-foreground"
          >
            {copy.cta}
            <ArrowRight className="h-3.5 w-3.5" />
          </a>
        </div>
      </div>
    </SectionFrame>
  );
}
