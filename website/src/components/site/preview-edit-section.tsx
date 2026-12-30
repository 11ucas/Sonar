"use client";

import { useState } from "react";
import Link from "next/link";
import { ArrowRight } from "lucide-react";
import { homeCopyByLang, type PreviewTabCopy } from "@/lib/home";
import { assetPath, cn } from "@/lib/utils";
import { CrossTick, MonoTag, SectionFrame, SectionHeader } from "./architectural";
import {
  EngineeringFrame,
  FrameStatus,
  FrameWindowBar,
} from "./engineering-frame";
import { useSite } from "./site-provider";

type MarkdownMode = "preview" | "wysiwyg" | "source";

const FILE_NAMES: Record<PreviewTabCopy["id"], string> = {
  markdown: "README.md",
  pdf: "release-plan.pdf",
  office: "metrics.xlsx",
  image: "hero.png",
  media: "field-recording.wav",
  code: "config.toml",
  archive: "release-1.0.tar.gz",
};

function Skeleton({ widths }: { widths: string[] }) {
  return (
    <div className="space-y-2">
      {widths.map((width, index) => (
        <div
          key={`${width}-${index}`}
          className="h-1.5 rounded-full bg-white/10"
          style={{ width }}
        />
      ))}
    </div>
  );
}

function MarkdownStage({ mode }: { mode: MarkdownMode }) {
  if (mode === "source") {
    const lines: Array<[string, string, "default" | "bright" | "muted"]> = [
      ["01", "---", "muted"],
      ["02", "title: Sonar 1.0", "default"],
      ["03", "---", "muted"],
      ["04", "# Native GPU workspace", "bright"],
      ["05", "$$ E = mc^2 $$", "default"],
      ["06", "```mermaid", "default"],
      ["07", "graph LR; A --> B", "default"],
      ["08", "```", "default"],
      ["09", "> Raw HTML stays an editable block", "muted"],
    ];
    return (
      <div className="space-y-1.5 p-4 font-mono text-[10px] leading-5 text-zinc-400">
        {lines.map(([line, text, tone]) => (
          <div key={line} className="flex gap-3">
            <span className="w-4 shrink-0 text-right text-zinc-700">{line}</span>
            <span className={cn(tone === "bright" && "text-zinc-100", tone === "muted" && "text-zinc-600")}>
              {text}
            </span>
          </div>
        ))}
        <div className="mt-3 border-t border-white/10 pt-2 text-[8px] uppercase tracking-[0.14em] text-zinc-600">
          MDX / REFERENCE LINKS / &gt;256 KB → WHOLE-DOCUMENT SOURCE FALLBACK
        </div>
      </div>
    );
  }

  return (
    <div className="p-4">
      {mode === "wysiwyg" ? (
        <div className="mb-4 flex flex-wrap items-center gap-1 border border-white/10 bg-white/[0.03] p-1 font-mono text-[9px] text-zinc-500">
          <span className="bg-white/10 px-2 py-1 text-zinc-200">H1</span>
          <span className="px-2 py-1 font-semibold">B</span>
          <span className="px-2 py-1 italic">I</span>
          <span className="px-2 py-1">link</span>
          <span className="px-2 py-1">table</span>
          <span className="ml-auto px-2 py-1 text-zinc-600">NATIVE WYSIWYG</span>
        </div>
      ) : null}
      <div className="space-y-4">
        <div>
          <div className="font-mono text-[8px] uppercase tracking-[0.14em] text-zinc-600">
            README.md / NATIVE MARKDOWN
          </div>
          <div className="mt-2 text-2xl font-semibold tracking-[-0.04em] text-zinc-100">
            Sonar 1.0
          </div>
        </div>
        <Skeleton widths={["100%", "88%", "72%"]} />
        <div className="grid gap-2 sm:grid-cols-2">
          <div className="border border-white/10 bg-white/[0.03] p-3">
            <div className="font-mono text-[8px] uppercase tracking-[0.14em] text-zinc-600">
              MATH → TEX
            </div>
            <div className="mt-2 font-mono text-[10px] text-zinc-300">E = mc^2</div>
          </div>
          <div className="border border-white/10 bg-white/[0.03] p-3">
            <div className="font-mono text-[8px] uppercase tracking-[0.14em] text-zinc-600">
              MERMAID → CODE BLOCK
            </div>
            <div className="mt-2 font-mono text-[10px] text-zinc-400">graph LR; A → B</div>
          </div>
        </div>
        {mode === "wysiwyg" ? (
          <div className="flex items-center gap-2 border-t border-white/10 pt-2 font-mono text-[9px] text-zinc-500">
            <span className="h-3 w-px bg-zinc-200" />
            frontmatter · footnotes · raw HTML · math · Mermaid stay editable source blocks
          </div>
        ) : null}
      </div>
    </div>
  );
}

function PdfStage() {
  return (
    <div className="grid min-h-[300px] grid-cols-[minmax(0,1fr)_112px]">
      <div className="p-4">
        <div className="mx-auto h-full min-h-[260px] max-w-[300px] border border-white/15 bg-white/[0.04] p-4">
          <div className="flex items-center justify-between font-mono text-[8px] uppercase tracking-[0.14em] text-zinc-600">
            <span>PAGE 1 / 12</span>
            <FrameStatus>PDFIUM WASM</FrameStatus>
          </div>
          <div className="mt-4 h-2 w-3/5 bg-white/25" />
          <div className="mt-4">
            <Skeleton widths={["100%", "94%", "100%", "82%", "90%", "68%"]} />
          </div>
          <div className="mt-5 grid grid-cols-2 gap-2">
            <div className="h-16 border border-white/10 bg-white/[0.03]" />
            <div className="h-16 border border-white/10 bg-white/[0.03]" />
          </div>
          <div className="mt-4 font-mono text-[8px] text-zinc-600">RANGE 206 · 4.1–4.6 MB</div>
        </div>
      </div>
      <div className="border-l border-white/10 p-3">
        <div className="font-mono text-[8px] uppercase tracking-[0.14em] text-zinc-600">OUTLINE</div>
        <div className="mt-3 space-y-2 font-mono text-[9px] text-zinc-500">
          {["Overview", "Architecture", "Mount", "MCP Gateway", "Release"].map((item, index) => (
            <div key={item} className={index === 2 ? "text-zinc-100" : ""}>
              {index > 0 ? "  " : ""}
              {item}
            </div>
          ))}
        </div>
        <div className="mt-5 border-t border-white/10 pt-3 font-mono text-[8px] uppercase tracking-[0.12em] text-zinc-600">
          SEARCH · COPY · ZOOM · DARK INVERT
        </div>
      </div>
    </div>
  );
}

function OfficeStage() {
  const rows = [
    ["", "A", "B", "C", "D"],
    ["1", "Region", "Q1", "Q2", "Status"],
    ["2", "APAC", "1,240", "1,580", "READY"],
    ["3", "EU", "980", "1,310", "READY"],
    ["4", "US", "1,420", "1,690", "REVIEW"],
    ["5", "Total", "3,640", "4,580", "—"],
  ];
  return (
    <div className="min-h-[300px]">
      <div className="flex items-center gap-2 border-b border-white/10 px-3 py-2 font-mono text-[9px] text-zinc-500">
        <FrameStatus>NATIVE VIRTUAL GRID</FrameStatus>
        <span>metrics.xlsx / Sheet1</span>
        <span className="ml-auto text-zinc-600">10,000 ROWS LAZY</span>
      </div>
      <div className="overflow-x-auto p-3">
        <div className="min-w-[420px] border border-white/10">
          {rows.map((row, rowIndex) => (
            <div
              key={rowIndex}
              className={cn(
                "grid grid-cols-[34px_1.1fr_0.8fr_0.8fr_0.9fr] border-b border-white/[0.07] font-mono text-[9px] last:border-b-0",
                rowIndex === 0
                  ? "bg-white/[0.06] text-zinc-500"
                  : rowIndex === 4
                    ? "bg-white/[0.08] text-zinc-100"
                    : "text-zinc-400",
              )}
            >
              {row.map((cell, cellIndex) => (
                <div
                  key={cellIndex}
                  className={cn(
                    "truncate border-r border-white/[0.07] px-2 py-2 last:border-r-0",
                    cellIndex === 0 && "text-center text-zinc-600",
                  )}
                >
                  {cell}
                </div>
              ))}
            </div>
          ))}
        </div>
        <div className="mt-3 flex flex-wrap items-center gap-2 font-mono text-[8px] uppercase tracking-[0.12em] text-zinc-600">
          <span>WORD OUTLINE COLLAPSED</span>
          <span>·</span>
          <span>EXCEL MULTI-SHEET</span>
          <span>·</span>
          <span>TSV COPY</span>
        </div>
      </div>
    </div>
  );
}

function ImageStage() {
  return (
    <div className="min-h-[300px]">
      <div className="flex flex-wrap items-center gap-1 border-b border-white/10 px-3 py-2 font-mono text-[8px] uppercase tracking-[0.1em] text-zinc-500">
        {["ROTATE", "FLIP", "CROP", "RESIZE", "CONVERT", "COMPRESS"].map((tool) => (
          <span key={tool} className="border border-white/10 px-1.5 py-1">
            {tool}
          </span>
        ))}
        <span className="ml-auto text-zinc-600">EXIF / ICC KEPT</span>
      </div>
      <div className="flex min-h-[250px] items-center justify-center p-4">
        <div className="frame-dots relative flex aspect-[16/10] w-full max-w-[360px] items-center justify-center border border-white/15 bg-black/50">
          <div className="relative h-[72%] w-[72%] border border-dashed border-white/50">
            <span className="absolute -left-1 -top-1 h-2 w-2 border border-white bg-black" />
            <span className="absolute -right-1 -top-1 h-2 w-2 border border-white bg-black" />
            <span className="absolute -bottom-1 -left-1 h-2 w-2 border border-white bg-black" />
            <span className="absolute -bottom-1 -right-1 h-2 w-2 border border-white bg-black" />
            <div className="absolute inset-0 bg-gradient-to-br from-white/15 via-white/[0.04] to-transparent" />
          </div>
          <span className="absolute bottom-3 right-3 border border-white/15 bg-black/80 px-2 py-1 font-mono text-[8px] text-zinc-400">
            3200 × 2000 · 1:1
          </span>
        </div>
      </div>
    </div>
  );
}

function MediaStage() {
  const bars = [24, 46, 68, 36, 84, 58, 30, 74, 92, 52, 40, 66, 88, 48, 28, 62, 78, 42, 56, 32];
  return (
    <div className="flex min-h-[300px] flex-col justify-between p-4">
      <div className="flex items-center justify-between font-mono text-[8px] uppercase tracking-[0.14em] text-zinc-600">
        <span>NATIVE AUDIO / VIDEO PLAYER</span>
        <FrameStatus>RANGE STREAM</FrameStatus>
      </div>
      <div className="flex h-28 items-end justify-center gap-1.5 border-y border-white/10 px-2 py-4">
        {bars.map((height, index) => (
          <span
            key={index}
            className={index < 12 ? "w-1.5 bg-zinc-200" : "w-1.5 bg-white/15"}
            style={{ height: `${height}%` }}
          />
        ))}
      </div>
      <div>
        <div className="h-1 w-full bg-white/10">
          <div className="h-1 w-[58%] bg-zinc-200" />
        </div>
        <div className="mt-3 flex flex-wrap items-center justify-between gap-3 font-mono text-[9px] text-zinc-500">
          <span>01:42 / 02:56</span>
          <span className="flex gap-3 text-zinc-300">
            <span>◀◀</span>
            <span>▶</span>
            <span>▶▶</span>
          </span>
          <span>1.25× · FULLSCREEN · MUTE</span>
        </div>
      </div>
    </div>
  );
}

function CodeStage() {
  const lines: Array<[string, string, "default" | "bright" | "muted"]> = [
    ["1", "{", "muted"],
    ["2", '  "theme": "dark",', "default"],
    ["3", '  "mount": {', "default"],
    ["4", '    "enabled": false,', "bright"],
    ["5", '    "staging_quota": "1GiB"', "default"],
    ["6", "  },", "default"],
    ["7", '  "mcp": {', "default"],
    ["8", '    "enabled": false,', "bright"],
    ["9", '    "mode": "read_only"', "default"],
    ["10", "  }", "default"],
    ["11", "}", "muted"],
  ];
  return (
    <div className="min-h-[300px]">
      <div className="flex items-center gap-2 border-b border-white/10 px-3 py-2 font-mono text-[8px] uppercase tracking-[0.14em] text-zinc-600">
        <span>UTF-8 · LF · BOM PRESERVED</span>
        <span className="ml-auto flex gap-1.5">
          <span className="border border-white/15 px-1.5 py-0.5 text-zinc-400">FORMAT</span>
          <span className="border border-white/15 px-1.5 py-0.5 text-zinc-400">MINIFY</span>
        </span>
      </div>
      <div className="p-4 font-mono text-[10px] leading-6">
        {lines.map(([number, text, tone]) => (
          <div key={number} className="flex gap-3">
            <span className="w-5 shrink-0 text-right text-zinc-700">{number}</span>
            <span
              className={cn(
                tone === "bright" && "text-zinc-100",
                tone === "muted" && "text-zinc-600",
                tone === "default" && "text-zinc-400",
              )}
            >
              {text}
            </span>
          </div>
        ))}
      </div>
      <div className="border-t border-white/10 px-4 py-2 font-mono text-[8px] uppercase tracking-[0.12em] text-zinc-600">
        NO 4 MiB LIMIT · LOCAL + SSH / SMB / WEBDAV / OBJECT STORAGE · CONFLICT GUARD
      </div>
    </div>
  );
}

function ArchiveStage() {
  const columns = [
    ["release-1.0/", "assets/", "docs/", "README.md"],
    ["hero.png", "icon.svg", "screens/"],
    ["macos.png", "windows.png", "linux.png"],
  ];
  return (
    <div className="min-h-[300px]">
      <div className="flex items-center justify-between border-b border-white/10 px-3 py-2 font-mono text-[8px] uppercase tracking-[0.14em] text-zinc-600">
        <span>release-1.0.tar.gz</span>
        <span>NO EXTRACTION</span>
      </div>
      <div className="grid min-h-[250px] grid-cols-3 divide-x divide-white/10">
        {columns.map((column, columnIndex) => (
          <div key={columnIndex} className="p-3">
            <div className="mb-2 font-mono text-[8px] uppercase tracking-[0.12em] text-zinc-600">
              {columnIndex === 0 ? "ARCHIVE" : `COL ${columnIndex + 1}`}
            </div>
            <div className="space-y-1">
              {column.map((entry, entryIndex) => (
                <div
                  key={entry}
                  className={cn(
                    "flex items-center gap-1.5 border px-1.5 py-1.5 font-mono text-[9px]",
                    columnIndex === 1 && entryIndex === 0
                      ? "border-white/40 bg-white/10 text-zinc-100"
                      : "border-transparent text-zinc-500",
                  )}
                >
                  <span className="h-1.5 w-1.5 border border-current" />
                  <span className="truncate">{entry}</span>
                </div>
              ))}
            </div>
          </div>
        ))}
      </div>
      <div className="border-t border-white/10 px-3 py-2 font-mono text-[8px] uppercase tracking-[0.12em] text-zinc-600">
        ZIP / TAR.GZ / 7Z / RAR · WECHAT .DAT READ-ONLY
      </div>
    </div>
  );
}

function PreviewVisual({
  activeId,
  markdownMode,
  setMarkdownMode,
}: {
  activeId: PreviewTabCopy["id"];
  markdownMode: MarkdownMode;
  setMarkdownMode: (mode: MarkdownMode) => void;
}) {
  const { lang } = useSite();
  const modes = homeCopyByLang[lang].hero.previewModes;

  switch (activeId) {
    case "markdown":
      return (
        <>
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-white/10 px-3 py-2">
            <div className="flex items-center gap-1">
              {modes.map((mode) => (
                <button
                  key={mode.id}
                  type="button"
                  aria-pressed={markdownMode === mode.id}
                  onClick={() => setMarkdownMode(mode.id)}
                  className={cn(
                    "rounded-[2px] border px-2 py-1 font-mono text-[9px] uppercase tracking-[0.08em] transition-colors",
                    markdownMode === mode.id
                      ? "border-white/50 bg-white text-black"
                      : "border-white/10 text-zinc-500 hover:border-white/25 hover:text-zinc-200",
                  )}
                >
                  {mode.label}
                </button>
              ))}
            </div>
            <FrameStatus>ZERO WEBVIEW</FrameStatus>
          </div>
          <MarkdownStage mode={markdownMode} />
        </>
      );
    case "pdf":
      return <PdfStage />;
    case "office":
      return <OfficeStage />;
    case "image":
      return <ImageStage />;
    case "media":
      return <MediaStage />;
    case "code":
      return <CodeStage />;
    case "archive":
      return <ArchiveStage />;
  }
}

export function PreviewEditSection() {
  const { lang } = useSite();
  const copy = homeCopyByLang[lang].preview;
  const [activeId, setActiveId] = useState<PreviewTabCopy["id"]>("markdown");
  const [markdownMode, setMarkdownMode] = useState<MarkdownMode>("preview");
  const active = copy.tabs.find((tab) => tab.id === activeId) ?? copy.tabs[0];

  return (
    <SectionFrame id="preview">
      <SectionHeader
        eyebrow={copy.eyebrow}
        title={copy.title}
        description={copy.description}
      />

      <div className="pt-8">
        <div className="flex flex-wrap items-center gap-1.5">
          {copy.badges.map((badge, index) => (
            <MonoTag key={badge} tone={index === 0 ? "inverse" : "muted"}>
              {badge}
            </MonoTag>
          ))}
        </div>

        <div
          className="mt-5 grid grid-cols-2 border-l border-t border-border/70 sm:grid-cols-4 lg:grid-cols-7"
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
                  "border-b border-r border-border/70 px-3 py-3 text-left transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring",
                  selected
                    ? "bg-foreground text-background"
                    : "bg-card/30 text-muted-foreground hover:bg-muted hover:text-foreground",
                )}
              >
                <span className="block font-mono text-[8px] uppercase tracking-[0.12em] opacity-65">
                  {tab.code}
                </span>
                <span className="mt-1.5 block truncate text-xs font-medium">{tab.label}</span>
              </button>
            );
          })}
        </div>

        <div className="grid border-x border-b border-border/70 lg:grid-cols-[minmax(0,0.82fr)_minmax(0,1.18fr)]">
          <div className="min-w-0 p-5 sm:p-8">
            <MonoTag>{active.code}</MonoTag>
            <h3 className="mt-4 max-w-md text-balance text-2xl font-semibold leading-[1.15] tracking-[-0.035em] text-foreground sm:text-[1.8rem]">
              {active.title}
            </h3>
            <p className="mt-4 text-[15px] leading-7 text-muted-foreground">{active.description}</p>
            <ul className="mt-6 space-y-3">
              {active.bullets.map((bullet) => (
                <li key={bullet} className="flex items-start gap-3 text-sm leading-6 text-foreground/90">
                  <CrossTick className="mt-[5px] shrink-0 text-foreground/70" />
                  <span>{bullet}</span>
                </li>
              ))}
            </ul>
            <div className="mt-6 flex items-start gap-2 border-t border-border/70 pt-4 font-mono text-[10px] leading-5 text-muted-foreground">
              <span className="mt-[7px] h-1.5 w-1.5 shrink-0 bg-foreground" />
              <span>{active.status}</span>
            </div>
          </div>

          <div className="min-w-0 border-t border-border/70 p-5 sm:p-8 lg:border-l lg:border-t-0">
            <EngineeringFrame
              slot={`PREVIEW / ${active.id.toUpperCase()}`}
              title={active.title}
              status="NATIVE / ZERO WEBVIEW"
              mediaNote="ENGINEERING PLACEHOLDER / 16:10"
            >
              <FrameWindowBar title={FILE_NAMES[active.id]} meta={active.code} />
              <PreviewVisual
                activeId={active.id}
                markdownMode={markdownMode}
                setMarkdownMode={setMarkdownMode}
              />
            </EngineeringFrame>
          </div>
        </div>

        <div className="mt-6 flex flex-col gap-3 border-t border-border/70 pt-5 md:flex-row md:items-start md:justify-between">
          <p className="max-w-3xl text-xs leading-6 text-muted-foreground">{copy.note}</p>
          <Link
            href={assetPath("/features/#preview")}
            className="inline-flex shrink-0 items-center gap-1.5 text-xs font-medium text-foreground underline decoration-border underline-offset-4 hover:decoration-foreground"
          >
            {copy.cta}
            <ArrowRight className="h-3.5 w-3.5" />
          </Link>
        </div>
      </div>
    </SectionFrame>
  );
}
