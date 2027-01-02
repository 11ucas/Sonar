"use client";

import { useState } from "react";
import {
  Bot,
  Check,
  Cloud,
  FileCode2,
  FileText,
  HardDrive,
  LockKeyhole,
  ShieldCheck,
  Terminal,
} from "lucide-react";
import type { HomeCopy, StageTabId } from "@/lib/home";
import { cn } from "@/lib/utils";
import { MediaStage } from "./engineering-frame";

const STAGE_FILES = {
  workspace: [
    ["Projects", "folder", "—"],
    ["release-notes.md", "markdown", "14 KB"],
    ["metrics.xlsx", "spreadsheet", "2.1 MB"],
    ["design-system.pdf", "pdf", "8.4 MB"],
  ],
  preview: [
    ["Markdown", "3 states", "native"],
    ["PDF", "PDFium WASM", "native"],
    ["Excel", "virtual grid", "native"],
    ["Image", "standalone editor", "native"],
  ],
  gateway: [
    ["sonar_list_hosts", "allow", "12 ms"],
    ["sonar_read_file", "deny", "sensitive path"],
    ["sonar_space_stage", "allow", "reference"],
    ["operation_logs", "audit", "local"],
  ],
  mount: [
    ["/Volumes/Studio-S3", "s3", "read-only"],
    ["/Volumes/Team-Daemon", "connect", "read-write"],
    ["stage/", "copy-on-write", "1 GiB"],
    ["sonar mount doctor", "ready", "3 platforms"],
  ],
} as const;

function WorkspaceVisual({ items }: { items: string[] }) {
  return (
    <div className="grid gap-0 overflow-hidden rounded-xl border border-white/10 bg-[#0b0b0b] text-zinc-100 sm:grid-cols-[0.72fr_1.28fr]">
      <div className="border-b border-white/10 p-4 sm:border-b-0 sm:border-r">
        <div className="flex items-center justify-between">
          <span className="font-mono text-[10px] uppercase tracking-[0.14em] text-zinc-500">
            Locations
          </span>
          <span className="h-1.5 w-1.5 rounded-full bg-zinc-200" />
        </div>
        <div className="mt-3 space-y-1">
          {items.map((item, index) => (
            <div
              key={item}
              className={cn(
                "flex items-center gap-2 rounded-lg px-2.5 py-2 text-xs",
                index === 1 ? "bg-white/10 text-white" : "text-zinc-500",
              )}
            >
              <HardDrive className="h-3.5 w-3.5 shrink-0" />
              <span className="truncate">{item}</span>
            </div>
          ))}
        </div>
      </div>
      <div className="min-w-0">
        <div className="flex items-center gap-2 border-b border-white/10 px-4 py-3">
          <span className="flex h-6 items-center rounded-full border border-white/15 px-2.5 font-mono text-[9px] uppercase tracking-[0.12em] text-zinc-400">
            Quick Jump
          </span>
          <span className="font-mono text-[10px] text-zinc-600">/  #  ?  @host  $</span>
        </div>
        <div className="divide-y divide-white/[0.07]">
          {STAGE_FILES.workspace.map(([name, kind, size], index) => (
            <div
              key={name}
              className={cn(
                "grid grid-cols-[minmax(0,1fr)_70px_54px] items-center gap-3 px-4 py-3 text-xs",
                index === 1 ? "bg-white/[0.06] text-zinc-100" : "text-zinc-500",
              )}
            >
              <span className="flex min-w-0 items-center gap-2">
                <FileText className="h-3.5 w-3.5 shrink-0" />
                <span className="truncate">{name}</span>
              </span>
              <span className="font-mono text-[10px] text-zinc-600">{kind}</span>
              <span className="text-right font-mono text-[10px] text-zinc-600">{size}</span>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

function PreviewVisual({ items }: { items: string[] }) {
  return (
    <div className="overflow-hidden rounded-xl border border-white/10 bg-[#0b0b0b] text-zinc-100">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-white/10 px-4 py-3">
        <div className="flex items-center gap-2">
          <FileText className="h-3.5 w-3.5 text-zinc-400" />
          <span className="font-mono text-[10px] text-zinc-400">release-notes.md</span>
        </div>
        <span className="rounded-full bg-white px-2.5 py-1 font-mono text-[9px] font-semibold uppercase tracking-[0.1em] text-black">
          Native
        </span>
      </div>
      <div className="grid gap-0 sm:grid-cols-[1.15fr_0.85fr]">
        <div className="border-b border-white/10 p-4 sm:border-b-0 sm:border-r">
          <div className="text-sm font-semibold tracking-[-0.02em]">Sonar 1.0 Release checklist</div>
          <p className="mt-2 text-[11px] leading-5 text-zinc-500">
            Preview, WYSIWYG and source share one document. Formulas stay TeX; Mermaid stays a
            highlighted code block.
          </p>
          <div className="mt-4 space-y-2 font-mono text-[10px] text-zinc-400">
            <div className="flex items-center gap-2">
              <Check className="h-3 w-3 text-zinc-200" />
              6 MCP tools connected
            </div>
            <div className="flex items-center gap-2">
              <Check className="h-3 w-3 text-zinc-200" />
              Mount verified on 3 platforms
            </div>
          </div>
        </div>
        <div className="grid content-center gap-2 p-4">
          {items.map((item, index) => (
            <div
              key={item}
              className={cn(
                "flex items-center gap-2 rounded-lg px-3 py-2 font-mono text-[10px]",
                index === 0 ? "bg-white/10 text-zinc-100" : "text-zinc-500",
              )}
            >
              <FileCode2 className="h-3.5 w-3.5 shrink-0" />
              {item}
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

function GatewayVisual({ items }: { items: string[] }) {
  return (
    <div className="grid overflow-hidden rounded-xl border border-white/10 bg-[#0b0b0b] text-zinc-100 sm:grid-cols-[0.88fr_1.12fr]">
      <div className="border-b border-white/10 p-4 sm:border-b-0 sm:border-r">
        <div className="flex items-center gap-2 text-[10px] font-medium uppercase tracking-[0.14em] text-zinc-500">
          <Bot className="h-3.5 w-3.5" />
          AI clients
        </div>
        <div className="mt-3 grid gap-1.5 sm:grid-cols-2">
          {items.map((item, index) => (
            <div
              key={item}
              className={cn(
                "flex items-center gap-2 rounded-lg border px-2.5 py-2 text-[11px]",
                index === 0
                  ? "border-white/25 bg-white/10 text-white"
                  : "border-white/[0.07] text-zinc-500",
              )}
            >
              <span className="h-1.5 w-1.5 rounded-full bg-current opacity-70" />
              <span className="truncate">{item}</span>
            </div>
          ))}
        </div>
        <div className="mt-5 flex items-center gap-2 text-[10px] text-zinc-500">
          <LockKeyhole className="h-3.5 w-3.5" />
          Local IPC · off by default · read-only
        </div>
      </div>
      <div className="divide-y divide-white/[0.07]">
        {STAGE_FILES.gateway.map(([tool, result, detail]) => (
          <div key={tool} className="flex items-center gap-3 px-4 py-3 font-mono text-[10px]">
            <span
              className={cn(
                "w-11 shrink-0 uppercase",
                result === "allow"
                  ? "text-emerald-400"
                  : result === "deny"
                    ? "text-rose-400"
                    : "text-zinc-500",
              )}
            >
              {result}
            </span>
            <span className="min-w-0 flex-1 truncate text-zinc-300">{tool}</span>
            <span className="shrink-0 text-zinc-600">{detail}</span>
          </div>
        ))}
      </div>
    </div>
  );
}

function MountVisual({ items }: { items: string[] }) {
  return (
    <div className="overflow-hidden rounded-xl border border-white/10 bg-[#0b0b0b] text-zinc-100">
      <div className="flex items-center justify-between border-b border-white/10 px-4 py-3">
        <div className="flex items-center gap-2">
          <Cloud className="h-3.5 w-3.5 text-zinc-400" />
          <span className="font-mono text-[10px] text-zinc-300">/Volumes/Studio-S3</span>
        </div>
        <span className="font-mono text-[9px] uppercase tracking-[0.12em] text-zinc-500">
          FSKit · WinFsp · FUSE3
        </span>
      </div>
      <div className="grid gap-0 sm:grid-cols-[1.05fr_0.95fr]">
        <div className="divide-y divide-white/[0.07] border-b border-white/10 sm:border-b-0 sm:border-r">
          {items.map((item, index) => (
            <div
              key={item}
              className={cn(
                "flex items-center justify-between gap-3 px-4 py-3 text-xs",
                index < 2 ? "text-zinc-300" : "text-zinc-500",
              )}
            >
              <span className="truncate">{item}</span>
              <span className="font-mono text-[9px] uppercase text-zinc-600">
                {index < 2 ? "mounted" : "protected"}
              </span>
            </div>
          ))}
        </div>
        <div className="p-4 font-mono text-[10px] leading-5 text-zinc-500">
          <div className="text-zinc-300">$ sonar mount list</div>
          <div className="mt-2">studio-s3 → read-only</div>
          <div>team-daemon → read-write</div>
          <div className="mt-3 text-zinc-400">stage/ copy-on-write · 1 GiB</div>
          <div>conflict → explicit error</div>
          <div>sync → flush / close / unmount</div>
        </div>
      </div>
    </div>
  );
}

export function HeroStage({ copy }: { copy: HomeCopy["hero"] }) {
  const [active, setActive] = useState<StageTabId>("workspace");
  const tab = copy.stageTabs.find((item) => item.id === active) ?? copy.stageTabs[0];

  return (
    <MediaStage slot="home-hero-stage" className="bg-card/50">
      <div className="flex overflow-x-auto border-b border-border/70 no-scrollbar" role="tablist">
        {copy.stageTabs.map((item) => {
          const selected = item.id === tab.id;
          return (
            <button
              key={item.id}
              type="button"
              role="tab"
              aria-selected={selected}
              onClick={() => setActive(item.id)}
              className={cn(
                "group min-w-[150px] flex-1 border-r border-border/70 px-4 py-3.5 text-left transition-colors last:border-r-0 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring sm:px-5",
                selected ? "bg-foreground text-background" : "text-muted-foreground hover:bg-muted/50",
              )}
            >
              <span className="block text-sm font-medium">{item.label}</span>
              <span className="mt-1 block font-mono text-[9px] uppercase tracking-[0.1em] opacity-65">
                {item.meta}
              </span>
            </button>
          );
        })}
      </div>

      <div className="grid gap-8 p-5 sm:p-7 lg:grid-cols-[0.78fr_1.22fr] lg:items-center lg:gap-10 lg:p-9">
        <div>
          <span className="mono-label text-muted-foreground">{tab.meta}</span>
          <h3 className="mt-4 text-balance text-2xl font-semibold leading-[1.08] tracking-[-0.04em] sm:text-[1.75rem]">
            {tab.title}
          </h3>
          <p className="mt-4 text-sm leading-6 text-muted-foreground">{tab.description}</p>
          <div className="mt-6 flex flex-wrap gap-2">
            {tab.items.map((item) => (
              <span
                key={item}
                className="rounded-full border border-border/80 px-2.5 py-1 font-mono text-[10px] text-muted-foreground"
              >
                {item}
              </span>
            ))}
          </div>
        </div>

        <div className="min-w-0">
          {tab.id === "workspace" ? <WorkspaceVisual items={tab.items} /> : null}
          {tab.id === "preview" ? <PreviewVisual items={tab.items} /> : null}
          {tab.id === "gateway" ? <GatewayVisual items={tab.items} /> : null}
          {tab.id === "mount" ? <MountVisual items={tab.items} /> : null}
        </div>
      </div>
    </MediaStage>
  );
}
