"use client";

import { useState } from "react";
import Link from "next/link";
import { ArrowRight } from "lucide-react";
import { homeCopyByLang, type PreviewTabCopy } from "@/lib/home";
import { assetPath, cn } from "@/lib/utils";
import { SectionFrame, SectionHeader } from "./architectural";
import { EngineeringFrame, FrameStatus } from "./engineering-frame";
import { useSite } from "./site-provider";

type MarkdownMode = "preview" | "wysiwyg" | "source";

function MarkdownCanvas({ mode }: { mode: MarkdownMode }) {
  if (mode === "source") {
    const lines = [
      ["01", "---"],
      ["02", "title: Sonar 1.0"],
      ["03", "---"],
      ["04", "# All-native Markdown"],
      ["05", "$$ E = mc^2 $$"],
      ["06", "```mermaid"],
      ["07", "graph LR; Local --> S3 --> MCP"],
      ["08", "```"],
    ];
    return (
      <div className="min-h-[290px] space-y-1.5 p-5 font-mono text-[11px] leading-6 text-zinc-300">
        {lines.map(([n, text]) => (
          <div key={n} className="flex gap-4">
            <span className="w-5 shrink-0 text-right text-zinc-600">{n}</span>
            <span className={n === "04" ? "text-zinc-100" : "text-zinc-400"}>{text}</span>
          </div>
        ))}
        <div className="mt-4 border-t border-white/[0.08] pt-3 text-[10px] text-zinc-500">
          UTF-8 · LF · MDX / reference links / &gt;256 KB fall back cleanly to source editor
        </div>
      </div>
    );
  }

  return (
    <div className="min-h-[290px] p-5 sm:p-6">
      {mode === "wysiwyg" ? (
        <div className="mb-4 flex flex-wrap items-center gap-1.5 border-b border-white/[0.08] pb-3 font-mono text-[10px] text-zinc-400">
          {["H1", "B", "I", "Code", "Link", "Table"].map((btn, idx) => (
            <span
              key={btn}
              className={cn(
                "rounded px-2 py-1",
                idx === 0 ? "bg-white/12 text-zinc-100" : "bg-white/[0.03]",
              )}
            >
              {btn}
            </span>
          ))}
          <span className="ml-auto text-zinc-500">NATIVE WYSIWYG</span>
        </div>
      ) : null}

      <div className="text-2xl font-semibold tracking-[-0.03em] text-zinc-100">
        Sonar 1.0
      </div>
      <p className="mt-2.5 text-sm leading-6 text-zinc-400">
        Native MyGo rendering for GFM tables, task lists, callouts, footnotes and collapsible frontmatter — zero scripts executed.
      </p>
      <div className="mt-5 grid gap-3 sm:grid-cols-2">
        <div className="rounded-lg border border-white/[0.08] bg-white/[0.02] p-3.5">
          <div className="font-mono text-[9px] uppercase tracking-[0.12em] text-zinc-500">
            MATH → TEX SOURCE
          </div>
          <div className="mt-2 font-mono text-xs text-zinc-200">E = mc^2</div>
        </div>
        <div className="rounded-lg border border-white/[0.08] bg-white/[0.02] p-3.5">
          <div className="font-mono text-[9px] uppercase tracking-[0.12em] text-zinc-500">
            MERMAID → CODE BLOCK
          </div>
          <div className="mt-2 font-mono text-xs text-zinc-300">graph LR; Local → S3</div>
        </div>
      </div>
    </div>
  );
}

function PdfCanvas() {
  return (
    <div className="grid min-h-[290px] grid-cols-1 sm:grid-cols-[minmax(0,1fr)_170px]">
      <div className="flex items-center justify-center p-5">
        <div className="w-full max-w-[340px] rounded-lg border border-white/[0.12] bg-white/[0.03] p-5">
          <div className="flex items-center justify-between font-mono text-[9px] text-zinc-500">
            <span>PAGE 1 / 12</span>
            <FrameStatus>PDFIUM WASM</FrameStatus>
          </div>
          <div className="mt-4 h-2.5 w-3/5 rounded bg-white/20" />
          <div className="mt-4 space-y-2">
            {["100%", "92%", "96%", "78%"].map((w) => (
              <div key={w} className="h-1.5 rounded-full bg-white/10" style={{ width: w }} />
            ))}
          </div>
          <div className="mt-5 font-mono text-[10px] text-zinc-500">
            HTTP Range 206 · CJK fonts · Dark invert
          </div>
        </div>
      </div>
      <div className="hidden border-l border-white/[0.08] bg-white/[0.015] p-4 sm:block">
        <div className="font-mono text-[9px] uppercase tracking-[0.12em] text-zinc-500">Outline</div>
        <div className="mt-3 space-y-2 font-mono text-[11px] text-zinc-500">
          {["Overview", "Unified Access", "Native Mount", "MCP Gateway", "Benchmarks"].map(
            (item, idx) => (
              <div key={item} className={idx === 2 ? "text-zinc-100" : ""}>
                {item}
              </div>
            ),
          )}
        </div>
      </div>
    </div>
  );
}

function OfficeCanvas() {
  const rows = [
    ["", "A", "B", "C", "D"],
    ["1", "Region", "Q1", "Q2", "Status"],
    ["2", "APAC", "1,240", "1,580", "READY"],
    ["3", "EU", "980", "1,310", "READY"],
    ["4", "US", "1,420", "1,690", "REVIEW"],
  ];
  return (
    <div className="min-h-[290px] p-5">
      <div className="overflow-x-auto rounded-lg border border-white/[0.08]">
        {rows.map((row, rIdx) => (
          <div
            key={rIdx}
            className={cn(
              "grid min-w-[380px] grid-cols-[36px_1.1fr_0.8fr_0.8fr_0.9fr] border-b border-white/[0.06] font-mono text-[11px] last:border-b-0",
              rIdx === 0
                ? "bg-white/[0.05] text-zinc-500"
                : rIdx === 4
                  ? "bg-white/[0.07] text-zinc-100"
                  : "text-zinc-400",
            )}
          >
            {row.map((cell, cIdx) => (
              <div
                key={cIdx}
                className={cn(
                  "truncate border-r border-white/[0.06] px-2.5 py-2.5 last:border-r-0",
                  cIdx === 0 && "text-center text-zinc-600",
                )}
              >
                {cell}
              </div>
            ))}
          </div>
        ))}
      </div>
      <div className="mt-4 flex flex-wrap gap-2 font-mono text-[10px] text-zinc-500">
        <span>Excel virtual grid · Lazy sheet load</span>
        <span>·</span>
        <span>Word native layout (outline collapsed)</span>
      </div>
    </div>
  );
}

function ImageCanvas() {
  return (
    <div className="min-h-[290px]">
      <div className="flex flex-wrap items-center gap-1.5 border-b border-white/[0.08] px-4 py-2.5 font-mono text-[9px] text-zinc-400">
        {["ROTATE", "FLIP", "CROP", "RESIZE", "CONVERT", "COMPRESS"].map((tool) => (
          <span key={tool} className="rounded border border-white/10 px-2 py-0.5">
            {tool}
          </span>
        ))}
        <span className="ml-auto text-zinc-500">EXIF / ICC KEPT</span>
      </div>
      <div className="flex min-h-[245px] items-center justify-center p-5">
        <div className="canvas-dots relative flex aspect-[16/9] w-full max-w-[380px] items-center justify-center rounded-lg border border-white/[0.12] bg-black/50">
          <div className="relative h-[70%] w-[70%] border border-dashed border-white/55">
            <span className="absolute -left-1 -top-1 h-2 w-2 border border-white bg-black" />
            <span className="absolute -right-1 -top-1 h-2 w-2 border border-white bg-black" />
            <span className="absolute -bottom-1 -left-1 h-2 w-2 border border-white bg-black" />
            <span className="absolute -bottom-1 -right-1 h-2 w-2 border border-white bg-black" />
            <div className="absolute inset-0 bg-gradient-to-br from-white/12 via-white/[0.03] to-transparent" />
          </div>
          <span className="absolute bottom-3 right-3 rounded bg-black/80 px-2 py-0.5 font-mono text-[9px] text-zinc-400">
            3200 × 2000 · UNDO / REDO
          </span>
        </div>
      </div>
    </div>
  );
}

function MediaCanvas() {
  const bars = [26, 48, 70, 38, 86, 56, 32, 76, 92, 54, 42, 66, 88, 50, 30, 62, 78, 44, 56, 34];
  return (
    <div className="flex min-h-[290px] flex-col justify-between p-6">
      <div className="flex items-center justify-between font-mono text-[10px] text-zinc-500">
        <span>NATIVE STREAMING PLAYER</span>
        <FrameStatus>RANGE 512 KiB</FrameStatus>
      </div>
      <div className="flex h-28 items-end justify-center gap-2 py-4">
        {bars.map((height, index) => (
          <span
            key={index}
            className={cn(
              "w-1.5 rounded-full",
              index < 12 ? "bg-zinc-200" : "bg-white/15",
            )}
            style={{ height: `${height}%` }}
          />
        ))}
      </div>
      <div>
        <div className="h-1 w-full rounded-full bg-white/10">
          <div className="h-1 w-[58%] rounded-full bg-zinc-100" />
        </div>
        <div className="mt-3 flex items-center justify-between font-mono text-[10px] text-zinc-400">
          <span>01:42 / 02:56</span>
          <span>1.25× · FULLSCREEN · SHORTCUTS</span>
        </div>
      </div>
    </div>
  );
}

function CodeCanvas() {
  const lines = [
    ["01", "[mcp]"],
    ["02", "enabled = false"],
    ["03", 'mode = "read_only"'],
    ["04", ""],
    ["05", "[mount]"],
    ["06", "enabled = false"],
    ["07", 'staging_quota = "1GiB"'],
  ];
  return (
    <div className="min-h-[290px] p-5 font-mono text-[11px] leading-6">
      {lines.map(([num, text]) => (
        <div key={num} className="flex gap-4">
          <span className="w-5 shrink-0 text-right text-zinc-600">{num}</span>
          <span className={text.startsWith("[") ? "text-zinc-100" : "text-zinc-400"}>{text}</span>
        </div>
      ))}
      <div className="mt-5 border-t border-white/[0.08] pt-3 text-[10px] text-zinc-500">
        No 4 MiB limit · BOM / CRLF preserved · External edit conflict check
      </div>
    </div>
  );
}

function ArchiveCanvas() {
  const columns = [
    ["release-1.0/", "assets/", "docs/", "README.md"],
    ["hero.png", "icon.svg", "screens/"],
    ["macos.png", "windows.png", "linux.png"],
  ];
  return (
    <div className="grid min-h-[290px] grid-cols-3 divide-x divide-white/[0.08]">
      {columns.map((col, colIdx) => (
        <div key={colIdx} className="p-4">
          <div className="mb-2.5 font-mono text-[9px] uppercase tracking-[0.12em] text-zinc-500">
            {colIdx === 0 ? "ARCHIVE" : `COL ${colIdx + 1}`}
          </div>
          <div className="space-y-1">
            {col.map((entry, idx) => (
              <div
                key={entry}
                className={cn(
                  "rounded-md px-2 py-1.5 font-mono text-[11px]",
                  colIdx === 1 && idx === 0
                    ? "bg-white/[0.09] text-zinc-100"
                    : "text-zinc-500",
                )}
              >
                {entry}
              </div>
            ))}
          </div>
        </div>
      ))}
    </div>
  );
}

export function PreviewEditSection() {
  const { lang } = useSite();
  const copy = homeCopyByLang[lang].preview;
  const [activeId, setActiveId] = useState<PreviewTabCopy["id"]>("markdown");
  const [markdownMode, setMarkdownMode] = useState<MarkdownMode>("preview");
  const active = copy.tabs.find((tab) => tab.id === activeId) ?? copy.tabs[0];

  const markdownHeaderToggle =
    active.id === "markdown" ? (
      <div className="flex items-center gap-1" role="group" aria-label="Markdown mode">
        {copy.markdownModes.map((mode) => (
          <button
            key={mode.id}
            type="button"
            aria-pressed={markdownMode === mode.id}
            onClick={() => setMarkdownMode(mode.id)}
            className={cn(
              "rounded-full px-2.5 py-0.5 font-mono text-[10px] transition-colors",
              markdownMode === mode.id
                ? "bg-white text-black"
                : "text-zinc-400 hover:bg-white/10 hover:text-zinc-100",
            )}
          >
            {mode.label}
          </button>
        ))}
      </div>
    ) : undefined;

  return (
    <SectionFrame id="preview">
      <SectionHeader
        eyebrow={copy.eyebrow}
        title={copy.title}
        description={copy.description}
        meta={
          <div
            className="inline-flex flex-wrap items-center justify-center gap-1.5 rounded-full border border-border/70 bg-card/60 p-1"
            role="tablist"
            aria-label={copy.title}
          >
            {copy.tabs.map((tab) => {
              const selected = tab.id === active.id;
              return (
                <button
                  key={tab.id}
                  type="button"
                  role="tab"
                  aria-selected={selected}
                  onClick={() => setActiveId(tab.id)}
                  className={cn(
                    "rounded-full px-3.5 py-1.5 text-xs font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                    selected
                      ? "bg-foreground text-background"
                      : "text-muted-foreground hover:text-foreground",
                  )}
                >
                  {tab.label}
                </button>
              );
            })}
          </div>
        }
      />

      <div className="mt-12 grid gap-10 lg:grid-cols-[minmax(0,0.82fr)_minmax(0,1.18fr)] lg:items-center">
        <div className="min-w-0">
          <div className="mono-label text-muted-foreground">{active.engine}</div>
          <h3 className="mt-3 text-balance text-2xl font-semibold leading-[1.15] tracking-[-0.03em] text-foreground sm:text-3xl">
            {active.headline}
          </h3>
          <p className="mt-3 text-[15px] leading-7 text-muted-foreground">{active.summary}</p>
          <ul className="mt-6 space-y-2.5">
            {active.facts.map((fact) => (
              <li
                key={fact}
                className="flex items-start gap-2.5 text-sm leading-6 text-foreground/85"
              >
                <span className="mt-2.5 h-1 w-1 shrink-0 rounded-full bg-foreground/70" />
                <span>{fact}</span>
              </li>
            ))}
          </ul>
        </div>

        <div className="min-w-0">
          <EngineeringFrame
            slot={`preview-${active.id}`}
            title={active.fileName}
            meta={active.engine}
            headerRight={markdownHeaderToggle}
          >
            {active.id === "markdown" && <MarkdownCanvas mode={markdownMode} />}
            {active.id === "pdf" && <PdfCanvas />}
            {active.id === "office" && <OfficeCanvas />}
            {active.id === "image" && <ImageCanvas />}
            {active.id === "media" && <MediaCanvas />}
            {active.id === "code" && <CodeCanvas />}
            {active.id === "archive" && <ArchiveCanvas />}
          </EngineeringFrame>
        </div>
      </div>

      <div className="mt-10 flex flex-col gap-3 border-t border-border/50 pt-6 md:flex-row md:items-center md:justify-between">
        <p className="max-w-3xl text-xs leading-6 text-muted-foreground">{copy.webviewNote}</p>
        <Link
          href={assetPath("/features/#preview")}
          className="inline-flex shrink-0 items-center gap-1.5 text-sm font-medium text-foreground transition-opacity hover:opacity-80"
        >
          <span>{copy.cta}</span>
          <ArrowRight className="h-3.5 w-3.5" />
        </Link>
      </div>
    </SectionFrame>
  );
}
