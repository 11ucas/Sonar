"use client";

import { useState } from "react";
import { homeCopyByLang, type HeroCopy } from "@/lib/home";
import { cn } from "@/lib/utils";
import { useSite } from "./site-provider";
import {
  EngineeringFrame,
  FrameFileTable,
  FrameSidebar,
  FrameStatus,
  FrameWindowBar,
} from "./engineering-frame";

type StageId = HeroCopy["stageTabs"][number]["id"];
type PreviewMode = HeroCopy["previewModes"][number]["id"];

const FILES = [
  { name: "README.md", type: "Markdown", size: "4.2 KB" },
  { name: "release-plan.pdf", type: "PDF", size: "1.8 MB" },
  { name: "metrics.xlsx", type: "Excel", size: "96 KB" },
  { name: "hero.png", type: "Image", size: "2.1 MB" },
];

function MarkdownPreview({ copy, mode }: { copy: HeroCopy; mode: PreviewMode }) {
  if (mode === "source") {
    return (
      <div className="space-y-2 p-4 font-mono text-[10px] leading-5 text-zinc-400">
        <div className="flex gap-3 text-zinc-600">
          <span className="w-4 text-right">01</span>
          <span># Sonar 1.0</span>
        </div>
        <div className="flex gap-3 rounded-[2px] bg-white/[0.06] px-1 text-zinc-100">
          <span className="w-4 text-right text-zinc-600">02</span>
          <span>
            Native GPU workspace <span className="animate-pulse">_</span>
          </span>
        </div>
        <div className="flex gap-3 text-zinc-600">
          <span className="w-4 text-right">03</span>
          <span>{"{"}{"{"}</span>
        </div>
        <div className="flex gap-3 text-zinc-500">
          <span className="w-4 text-right text-zinc-600">04</span>
          <span>  Mermaid diagram → highlighted code block</span>
        </div>
        <div className="flex gap-3 text-zinc-600">
          <span className="w-4 text-right">05</span>
          <span>{"}"}{"}"}</span>
        </div>
        <div className="mt-4 border-t border-white/10 pt-3 text-[9px] uppercase tracking-[0.12em] text-zinc-600">
          SOURCE MODE / UTF-8 / LF
        </div>
      </div>
    );
  }

  const wysiwyg = mode === "wysiwyg";
  return (
    <div className="p-4">
      {wysiwyg ? (
        <div className="mb-4 flex items-center gap-1 border border-white/10 bg-white/[0.03] p-1 font-mono text-[9px] text-zinc-500">
          <span className="bg-white/10 px-2 py-1 text-zinc-200">H1</span>
          <span className="px-2 py-1">B</span>
          <span className="px-2 py-1 italic">I</span>
          <span className="px-2 py-1">link</span>
          <span className="px-2 py-1">table</span>
          <span className="ml-auto hidden px-2 py-1 sm:inline">WYSIWYG</span>
        </div>
      ) : null}
      <div className="space-y-4">
        <div>
          <div className="font-mono text-[8px] uppercase tracking-[0.14em] text-zinc-600">
            01 / MARKDOWN
          </div>
          <h3 className="mt-2 text-2xl font-semibold tracking-[-0.04em] text-zinc-100">
            {copy.titleAccent}
          </h3>
        </div>
        <div className="space-y-2">
          <div className="h-2 w-full bg-white/12" />
          <div className="h-2 w-[88%] bg-white/10" />
          <div className="h-2 w-[72%] bg-white/[0.07]" />
        </div>
        <div className="grid gap-2 sm:grid-cols-2">
          <div className="border border-white/10 bg-white/[0.03] p-3">
            <div className="font-mono text-[8px] uppercase tracking-[0.14em] text-zinc-600">
              NATIVE PREVIEW
            </div>
            <div className="mt-2 h-1.5 w-4/5 bg-white/15" />
            <div className="mt-1.5 h-1.5 w-2/3 bg-white/10" />
          </div>
          <div className="border border-white/10 bg-white/[0.03] p-3">
            <div className="font-mono text-[8px] uppercase tracking-[0.14em] text-zinc-600">
              CODE BLOCK
            </div>
            <div className="mt-2 font-mono text-[9px] text-zinc-400">
              go build ./...
            </div>
            <div className="mt-1 font-mono text-[9px] text-zinc-600">
              ok · 47.9 MiB
            </div>
          </div>
        </div>
        {wysiwyg ? (
          <div className="flex items-center gap-2 border-t border-white/10 pt-2 font-mono text-[9px] text-zinc-500">
            <span className="h-3 w-px bg-zinc-200" />
            editing source blocks losslessly
          </div>
        ) : null}
      </div>
    </div>
  );
}

function WorkspaceStage({ copy }: { copy: HeroCopy }) {
  return (
    <div className="min-h-[390px] sm:min-h-[440px]">
      <FrameWindowBar title="SONAR / WORKSPACE" meta="NATIVE GPU / 3-PANE" />
      <div className="grid min-h-[350px] grid-cols-1 sm:grid-cols-[150px_minmax(0,1fr)_minmax(0,0.92fr)] sm:min-h-[400px]">
        <FrameSidebar
          title={copy.stageUi.locations}
          items={["~/Projects", "prod-eu-1", "media-2026", "studio-nas"]}
          active={1}
          className="hidden border-b border-white/10 sm:block sm:border-b-0"
        />
        <div className="min-w-0 border-b border-white/10 sm:border-b-0 sm:border-r">
          <div className="flex h-8 items-center justify-between border-b border-white/10 px-3 font-mono text-[9px] uppercase tracking-[0.12em] text-zinc-600">
            <span>{copy.stageUi.files} / prod-eu-1</span>
            <FrameStatus tone="muted">SSH · DIRECT</FrameStatus>
          </div>
          <FrameFileTable files={FILES} active={0} />
          <div className="grid grid-cols-3 gap-2 p-3">
            {[66, 86, 54].map((width, index) => (
              <div key={index} className="border border-white/[0.07] bg-white/[0.02] p-2">
                <div className="h-12 bg-gradient-to-b from-white/[0.09] to-transparent" />
                <div className="mt-2 h-1.5 bg-white/10" style={{ width: `${width}%` }} />
              </div>
            ))}
          </div>
        </div>
        <div className="min-w-0">
          <div className="flex h-8 items-center justify-between border-b border-white/10 px-3 font-mono text-[9px] uppercase tracking-[0.12em] text-zinc-600">
            <span>{copy.stageUi.preview}</span>
            <FrameStatus>NATIVE</FrameStatus>
          </div>
          <div className="p-4">
            <div className="font-mono text-[8px] uppercase tracking-[0.16em] text-zinc-600">
              README.md
            </div>
            <div className="mt-3 text-xl font-semibold tracking-[-0.03em] text-zinc-100">
              {copy.titleAccent}
            </div>
            <div className="mt-4 space-y-2">
              <div className="h-2 w-full bg-white/12" />
              <div className="h-2 w-[84%] bg-white/10" />
              <div className="h-2 w-[70%] bg-white/[0.07]" />
            </div>
            <div className="mt-5 grid grid-cols-2 gap-2">
              <div className="border border-white/10 p-2">
                <div className="font-mono text-[8px] text-zinc-600">GPU</div>
                <div className="mt-1 font-mono text-[11px] text-zinc-200">MyGo</div>
              </div>
              <div className="border border-white/10 p-2">
                <div className="font-mono text-[8px] text-zinc-600">WEBVIEW</div>
                <div className="mt-1 font-mono text-[11px] text-zinc-200">0</div>
              </div>
            </div>
          </div>
        </div>
      </div>
      <div className="flex items-center justify-between border-t border-white/10 px-3 py-2 font-mono text-[9px] text-zinc-600">
        <span>{copy.stageUi.workspaceNote}</span>
        <span className="hidden sm:inline">CMD+K / QUICK JUMP</span>
      </div>
    </div>
  );
}

function PreviewStage({ copy }: { copy: HeroCopy }) {
  const [mode, setMode] = useState<PreviewMode>("preview");
  return (
    <div className="min-h-[390px] sm:min-h-[440px]">
      <FrameWindowBar title="README.md" meta="NATIVE MARKDOWN / 3-STATE" />
      <div className="grid min-h-[350px] grid-cols-1 sm:grid-cols-[150px_minmax(0,1fr)] sm:min-h-[400px]">
        <FrameSidebar
          title={copy.stageUi.files}
          items={["README.md", "release-plan.pdf", "metrics.xlsx", "hero.png"]}
          active={0}
          className="hidden border-b border-white/10 sm:block sm:border-b-0"
        />
        <div className="min-w-0">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-white/10 px-3 py-2">
            <div className="flex items-center gap-1">
              {copy.previewModes.map((item) => (
                <button
                  key={item.id}
                  type="button"
                  aria-pressed={mode === item.id}
                  onClick={() => setMode(item.id)}
                  className={cn(
                    "rounded-[2px] border px-2 py-1 font-mono text-[9px] uppercase tracking-[0.1em] transition-colors",
                    mode === item.id
                      ? "border-white/50 bg-white text-black"
                      : "border-white/10 text-zinc-500 hover:border-white/25 hover:text-zinc-200",
                  )}
                >
                  {item.label}
                </button>
              ))}
            </div>
            <FrameStatus tone="muted">NO BUILT-IN WEBVIEW</FrameStatus>
          </div>
          <MarkdownPreview copy={copy} mode={mode} />
        </div>
      </div>
      <div className="flex items-center justify-between border-t border-white/10 px-3 py-2 font-mono text-[9px] text-zinc-600">
        <span>{copy.stageUi.previewNote}</span>
        <span className="hidden sm:inline">PREVIEW · WYSIWYG · SOURCE</span>
      </div>
    </div>
  );
}

function McpStage({ copy }: { copy: HeroCopy }) {
  return (
    <div className="min-h-[390px] sm:min-h-[440px]">
      <FrameWindowBar title="AI GATEWAY / POLICY GUARD" meta="LOCAL IPC / AUDITED" />
      <div className="grid min-h-[350px] grid-cols-1 md:grid-cols-[minmax(0,0.8fr)_minmax(0,1.2fr)] sm:min-h-[400px]">
        <div className="border-b border-white/10 p-4 md:border-b-0 md:border-r">
          <div className="font-mono text-[9px] uppercase tracking-[0.16em] text-zinc-600">
            {copy.stageUi.policy}
          </div>
          <div className="mt-3 space-y-2">
            {[
              ["HOST", "local · allow", "read"],
              ["ROOT", "~/Documents", "read"],
              ["ROOT", "~/Projects", "read"],
              ["DENY", "~/.ssh", "hardcoded"],
              ["DENY", "~/.aws · .env", "hardcoded"],
              ["AUDIT", "operation_logs", "on"],
            ].map(([kind, value, state]) => (
              <div
                key={`${kind}-${value}`}
                className="flex items-center justify-between gap-2 border border-white/[0.07] bg-white/[0.02] px-2.5 py-2 font-mono text-[9px]"
              >
                <span className="text-zinc-600">{kind}</span>
                <span className="min-w-0 flex-1 truncate text-zinc-300">{value}</span>
                <span className="text-zinc-600">{state}</span>
              </div>
            ))}
          </div>
          <div className="mt-4 border-t border-white/10 pt-3 font-mono text-[9px] leading-5 text-zinc-500">
            clients
            <div className="mt-1 flex flex-wrap gap-1.5">
              {["Claude Code", "Codex CLI", "Cursor", "Claude Desktop"].map((client) => (
                <span key={client} className="border border-white/10 px-1.5 py-0.5 text-zinc-400">
                  {client}
                </span>
              ))}
            </div>
          </div>
        </div>
        <div className="min-w-0 p-4">
          <div className="flex items-center justify-between gap-3">
            <span className="font-mono text-[9px] uppercase tracking-[0.16em] text-zinc-600">
              {copy.stageUi.audit}
            </span>
            <FrameStatus>LIVE SIMULATION</FrameStatus>
          </div>
          <div className="mt-3 divide-y divide-white/[0.07] border border-white/10 bg-black/40">
            {[
              { result: "ALLOW", tool: "sonar_list_hosts", target: "7 authorized", detail: "local · s3 · ssh" },
              { result: "ALLOW", tool: "sonar_read_file", target: "~/Documents/plan.md", detail: "8 KiB · 14 ms" },
              { result: "DENY", tool: "sonar_read_file", target: "~/.ssh/id_ed25519", detail: "sensitive_path_blocked" },
              { result: "ALLOW", tool: "sonar_space_stage", target: "s3-media:/drafts/spec.pdf", detail: "reference only" },
            ].map((row) => (
              <div key={`${row.result}-${row.tool}-${row.target}`} className="grid grid-cols-[48px_minmax(0,0.8fr)_minmax(0,1.1fr)] gap-2 px-2.5 py-2.5 font-mono text-[9px]">
                <span
                  className={cn(
                    "self-start px-1 py-0.5 text-center",
                    row.result === "DENY"
                      ? "border border-white/40 text-white"
                      : "border border-white/10 text-zinc-400",
                  )}
                >
                  {row.result}
                </span>
                <div className="min-w-0">
                  <div className="truncate text-zinc-300">{row.tool}</div>
                  <div className="mt-0.5 truncate text-zinc-600">{row.target}</div>
                </div>
                <div className="min-w-0 truncate text-zinc-600">{row.detail}</div>
              </div>
            ))}
          </div>
          <div className="mt-4 grid grid-cols-3 gap-2">
            {[
              ["TRANSPORT", "LOCAL IPC"],
              ["DEFAULT", "READ-ONLY"],
              ["AUDIT", "ON"],
            ].map(([label, value]) => (
              <div key={label} className="border border-white/[0.07] p-2 font-mono">
                <div className="text-[8px] text-zinc-600">{label}</div>
                <div className="mt-1 text-[10px] text-zinc-300">{value}</div>
              </div>
            ))}
          </div>
        </div>
      </div>
      <div className="flex items-center justify-between border-t border-white/10 px-3 py-2 font-mono text-[9px] text-zinc-600">
        <span>{copy.stageUi.mcpNote}</span>
        <span className="hidden sm:inline">sonar mcp</span>
      </div>
    </div>
  );
}

export function HeroStage() {
  const { lang } = useSite();
  const copy = homeCopyByLang[lang].hero;
  const [active, setActive] = useState<StageId>("workspace");

  return (
    <div>
      <div className="grid border-x border-t border-white/10 bg-[#0a0a0a] text-zinc-300 sm:grid-cols-3" role="tablist">
        {copy.stageTabs.map((tab) => {
          const selected = tab.id === active;
          return (
            <button
              key={tab.id}
              type="button"
              role="tab"
              aria-selected={selected}
              onClick={() => setActive(tab.id)}
              className={cn(
                "flex min-h-12 items-center justify-between gap-3 border-b border-white/10 px-3 text-left transition-colors last:border-b-0 sm:border-b-0 sm:border-r sm:last:border-r-0",
                selected ? "bg-white/[0.08] text-zinc-100" : "text-zinc-500 hover:text-zinc-200",
              )}
            >
              <span className="font-mono text-[10px] tracking-[0.12em]">{tab.label}</span>
              <span className="font-mono text-[8px] tracking-[0.1em] text-zinc-600">{tab.meta}</span>
            </button>
          );
        })}
      </div>
      <EngineeringFrame
        slot={copy.stageLabel}
        title={copy.stageHint}
        status="INTERACTIVE / PLACEHOLDER"
        mediaNote="SWAP WITH SCREEN CAPTURE / VIDEO"
        className="rounded-t-none border-t-0"
        bodyClassName="min-h-[390px]"
      >
        <div role="tabpanel">
          {active === "workspace" && <WorkspaceStage copy={copy} />}
          {active === "preview" && <PreviewStage copy={copy} />}
          {active === "mcp" && <McpStage copy={copy} />}
        </div>
      </EngineeringFrame>
    </div>
  );
}
