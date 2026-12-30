"use client";

import { useState } from "react";
import {
  Archive,
  Check,
  Code2,
  FileImage,
  FileText,
  Play,
  Sheet,
} from "lucide-react";
import {
  homeCopyByLang,
  type MarkdownStateId,
  type PreviewFormatId,
} from "@/lib/home";
import { cn } from "@/lib/utils";
import { MonoTag, SectionHeader, SiteContainer } from "./architectural";
import { MediaStage } from "./engineering-frame";
import { useSite } from "./site-provider";

const FORMAT_ICONS = {
  markdown: FileText,
  code: Code2,
  pdf: FileText,
  office: Sheet,
  images: FileImage,
  media: Play,
  archives: Archive,
} as const;

function CodeVisual() {
  const lines = [
    "export const runtime = {",
    '  renderer: "native",',
    "  webView: false,",
    "  maxBytes: Infinity,",
    '  encoding: "UTF-8",',
    "  lineEnding: \"CRLF\",",
    "};",
  ];
  return (
    <div className="p-5 font-mono text-[11px] leading-6 sm:p-7">
      <div className="flex items-center justify-between border-b border-white/10 pb-3 text-[10px] text-zinc-500">
        <span>~/Projects/sonar.config.ts</span>
        <span>JSON READY</span>
      </div>
      <div className="mt-4 space-y-1 overflow-x-auto">
        {lines.map((line, index) => (
          <div key={line} className="flex gap-4 whitespace-pre">
            <span className="w-5 shrink-0 select-none text-right text-zinc-700">
              {index + 1}
            </span>
            <span
              className={cn(
                index === 2 && "text-emerald-400",
                index === 3 && "text-zinc-100",
                index !== 2 && index !== 3 && "text-zinc-400",
              )}
            >
              {line}
            </span>
          </div>
        ))}
      </div>
      <div className="mt-6 flex flex-wrap gap-2 border-t border-white/10 pt-4 font-mono text-[9px] uppercase tracking-[0.1em] text-zinc-500">
        <span>No 4 MiB limit</span>
        <span>·</span>
        <span>BOM / CRLF preserved</span>
        <span>·</span>
        <span>conflict check</span>
      </div>
    </div>
  );
}

function PdfVisual() {
  return (
    <div className="p-5 sm:p-7">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-white/10 pb-3 font-mono text-[10px]">
        <span className="text-zinc-300">report.pdf</span>
        <span className="text-zinc-500">PDFIUM WASM · RANGE</span>
      </div>
      <div className="mt-5 grid gap-5 sm:grid-cols-[110px_minmax(0,1fr)]">
        <div className="hidden space-y-2 sm:block">
          {[1, 2, 3, 4].map((page) => (
            <div
              key={page}
              className={cn(
                "flex aspect-[4/3] items-center justify-center rounded border font-mono text-[9px]",
                page === 1
                  ? "border-white/35 bg-white/10 text-zinc-200"
                  : "border-white/10 bg-white/[0.03] text-zinc-600",
              )}
            >
              {page}
            </div>
          ))}
        </div>
        <div className="rounded-sm bg-zinc-100 p-5 text-zinc-900">
          <div className="font-mono text-[9px] uppercase tracking-[0.14em] text-zinc-500">
            SONAR 1.0 / FIELD REPORT
          </div>
          <div className="mt-4 h-3 w-3/4 rounded-sm bg-zinc-800" />
          <div className="mt-2 h-2 w-full rounded-sm bg-zinc-300" />
          <div className="mt-1.5 h-2 w-11/12 rounded-sm bg-zinc-300" />
          <div className="mt-1.5 h-2 w-4/5 rounded-sm bg-zinc-300" />
          <div className="mt-6 grid grid-cols-2 gap-2">
            <div className="h-20 rounded-sm border border-zinc-300 bg-zinc-200" />
            <div className="space-y-2 pt-1">
              <div className="h-2 w-full rounded-sm bg-zinc-300" />
              <div className="h-2 w-10/12 rounded-sm bg-zinc-300" />
              <div className="h-2 w-8/12 rounded-sm bg-zinc-300" />
              <div className="mt-4 h-8 w-20 rounded-sm bg-zinc-800" />
            </div>
          </div>
        </div>
      </div>
      <div className="mt-5 flex flex-wrap gap-x-4 gap-y-1 font-mono text-[9px] uppercase tracking-[0.1em] text-zinc-500">
        <span>Search</span>
        <span>Outline</span>
        <span>Copy text</span>
        <span>Dark invert</span>
        <span>Encrypted PDF</span>
      </div>
    </div>
  );
}

function OfficeVisual() {
  return (
    <div className="p-5 sm:p-7">
      <div className="flex items-center justify-between border-b border-white/10 pb-3 font-mono text-[10px]">
        <span className="text-zinc-300">metrics.xlsx</span>
        <span className="text-zinc-500">VIRTUAL GRID · SHEETS 3</span>
      </div>
      <div className="mt-5 overflow-hidden rounded border border-white/10">
        <div className="grid grid-cols-[72px_repeat(4,minmax(64px,1fr))] bg-white/[0.04] font-mono text-[9px] text-zinc-500">
          {["", "Q1", "Q2", "Q3", "Q4"].map((item, index) => (
            <div key={`${item}-${index}`} className="border-r border-white/10 px-3 py-2 last:border-r-0">
              {item || "A1"}
            </div>
          ))}
        </div>
        {[
          ["macOS", "180", "181", "173", "185"],
          ["Linux", "144", "149", "141", "151"],
          ["Windows", "140", "162", "155", "238"],
          ["Mount", "0.51", "0.59", "0.85", "0.31"],
        ].map((row, rowIndex) => (
          <div
            key={row[0]}
            className={cn(
              "grid grid-cols-[72px_repeat(4,minmax(64px,1fr))] border-t border-white/[0.07] font-mono text-[10px]",
              rowIndex === 1 ? "bg-white/[0.08] text-zinc-100" : "text-zinc-500",
            )}
          >
            {row.map((cell, cellIndex) => (
              <div
                key={`${cell}-${cellIndex}`}
                className="border-r border-white/[0.06] px-3 py-2.5 last:border-r-0"
              >
                {cell}
              </div>
            ))}
          </div>
        ))}
      </div>
      <div className="mt-4 font-mono text-[9px] uppercase tracking-[0.1em] text-zinc-500">
        Sort · Filter · Freeze header · Merge · TSV copy
      </div>
    </div>
  );
}

function ImagesVisual() {
  return (
    <div className="p-5 sm:p-7">
      <div className="flex items-center justify-between border-b border-white/10 pb-3 font-mono text-[10px]">
        <span className="text-zinc-300">cover.png</span>
        <span className="text-zinc-500">EDITOR · EXIF / ICC</span>
      </div>
      <div className="mt-5 grid gap-4 sm:grid-cols-[minmax(0,1fr)_120px]">
        <div className="relative flex min-h-[190px] items-center justify-center overflow-hidden rounded border border-white/10 bg-[radial-gradient(circle_at_30%_20%,#3f3f46,transparent_45%),radial-gradient(circle_at_75%_75%,#71717a,transparent_50%),#18181b]">
          <div className="flex h-24 w-24 items-center justify-center rounded-full border border-white/30 bg-white/10 font-mono text-[9px] text-white">
            preview
          </div>
        </div>
        <div className="grid content-start gap-2 font-mono text-[9px] uppercase tracking-[0.08em] text-zinc-500">
          {["Rotate", "Flip", "Crop", "Resize", "Convert", "Compress", "Undo / Redo", "Save As"].map(
            (tool, index) => (
              <span
                key={tool}
                className={cn(
                  "rounded border px-2.5 py-2",
                  index === 2
                    ? "border-white/30 bg-white/10 text-zinc-100"
                    : "border-white/10 text-zinc-500",
                )}
              >
                {tool}
              </span>
            ),
          )}
        </div>
      </div>
    </div>
  );
}

function MediaVisual() {
  return (
    <div className="p-5 sm:p-7">
      <div className="flex items-center justify-between border-b border-white/10 pb-3 font-mono text-[10px]">
        <span className="text-zinc-300">field-notes.mov</span>
        <span className="text-zinc-500">NATIVE PLAYER · REMOTE RANGE</span>
      </div>
      <div className="mt-5 flex min-h-[180px] flex-col justify-end rounded border border-white/10 bg-[linear-gradient(145deg,#18181b,#09090b)] p-4">
        <div className="mb-auto flex h-20 items-end gap-1.5">
          {[18, 42, 28, 64, 46, 80, 55, 34, 72, 48, 61, 30, 76, 52, 38, 68, 44, 58, 26, 70].map(
            (height, index) => (
              <span
                key={`${height}-${index}`}
                className={cn(
                  "flex-1 rounded-full",
                  index < 8 ? "bg-zinc-200" : "bg-zinc-700",
                )}
                style={{ height: `${height}%` }}
              />
            ),
          )}
        </div>
        <div className="mt-5 flex items-center gap-3 font-mono text-[10px] text-zinc-500">
          <span className="flex h-8 w-8 items-center justify-center rounded-full bg-white text-black">
            <Play className="h-3.5 w-3.5 fill-current" />
          </span>
          <span>01:24</span>
          <span className="h-1 flex-1 rounded-full bg-zinc-800">
            <span className="block h-full w-1/3 rounded-full bg-zinc-200" />
          </span>
          <span>03:48</span>
          <span>1.5×</span>
          <span>Fullscreen</span>
        </div>
      </div>
    </div>
  );
}

function ArchivesVisual() {
  return (
    <div className="p-5 sm:p-7">
      <div className="flex items-center justify-between border-b border-white/10 pb-3 font-mono text-[10px]">
        <span className="text-zinc-300">release-assets.tar.gz</span>
        <span className="text-zinc-500">NO-EXTRACT · MULTI-COLUMN</span>
      </div>
      <div className="mt-5 grid overflow-hidden rounded border border-white/10 text-[11px] sm:grid-cols-3">
        {[
          ["release/", "assets/", "icons/"],
          ["macos/", "windows/", "linux/"],
          ["Sonar.dmg", "Sonar.zip", "sonar.tar.gz"],
        ].map((column, columnIndex) => (
          <div key={column[0]} className="border-b border-white/10 last:border-b-0 sm:border-b-0 sm:border-r sm:last:border-r-0">
            {column.map((item, index) => (
              <div
                key={item}
                className={cn(
                  "border-b border-white/[0.07] px-3 py-3 font-mono text-[10px] last:border-b-0",
                  columnIndex === 1 && index === 0
                    ? "bg-white/10 text-zinc-100"
                    : "text-zinc-500",
                )}
              >
                {item}
              </div>
            ))}
          </div>
        ))}
      </div>
      <div className="mt-4 font-mono text-[9px] uppercase tracking-[0.1em] text-zinc-500">
        .zip · .tar.gz · .7z · .rar · WeChat .dat read-only
      </div>
    </div>
  );
}

function FormatVisual({ format }: { format: PreviewFormatId }) {
  if (format === "code") return <CodeVisual />;
  if (format === "pdf") return <PdfVisual />;
  if (format === "office") return <OfficeVisual />;
  if (format === "images") return <ImagesVisual />;
  if (format === "media") return <MediaVisual />;
  if (format === "archives") return <ArchivesVisual />;
  return null;
}

export function PreviewEditSection() {
  const { lang } = useSite();
  const copy = homeCopyByLang[lang].preview;
  const [format, setFormat] = useState<PreviewFormatId>("markdown");
  const [markdownState, setMarkdownState] = useState<MarkdownStateId>("preview");
  const detail = copy.details[format];
  const Icon = FORMAT_ICONS[format];

  return (
    <section id="preview" className="scroll-mt-20 border-t border-border/70 py-20 sm:py-28 lg:py-32">
      <SiteContainer>
        <SectionHeader
          eyebrow={copy.eyebrow}
          title={copy.title}
          description={copy.description}
          meta={
            <div className="flex flex-wrap gap-2">
              <MonoTag tone="inverse">{copy.zeroWebviewLabel}</MonoTag>
              <MonoTag tone="muted">PDFIUM WASM</MonoTag>
              <MonoTag tone="muted">MYGO NATIVE GPU</MonoTag>
            </div>
          }
        />

        <div className="mt-8">
          <div className="mono-label mb-3 text-muted-foreground">{copy.formatsLabel}</div>
          <div className="flex flex-wrap gap-2" role="tablist" aria-label={copy.formatsLabel}>
            {copy.formats.map((item) => {
              const selected = item.id === format;
              const ItemIcon = FORMAT_ICONS[item.id];
              return (
                <button
                  key={item.id}
                  type="button"
                  role="tab"
                  aria-selected={selected}
                  onClick={() => setFormat(item.id)}
                  className={cn(
                    "inline-flex h-10 items-center gap-2 rounded-full border px-3.5 text-xs transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                    selected
                      ? "border-foreground bg-foreground text-background"
                      : "border-border/80 bg-card/40 text-muted-foreground hover:border-foreground/40 hover:text-foreground",
                  )}
                >
                  <ItemIcon className="h-3.5 w-3.5" />
                  <span>{item.label}</span>
                  <span className="hidden font-mono text-[9px] opacity-55 lg:inline">
                    {item.meta}
                  </span>
                </button>
              );
            })}
          </div>
        </div>

        <MediaStage
          slot="home-preview-stage"
          className="mt-5 border-white/10 bg-[#070707] text-zinc-100"
        >
          <div className="grid lg:grid-cols-[0.78fr_1.22fr]">
            <div className="border-b border-white/10 p-6 sm:p-8 lg:border-b-0 lg:border-r">
              <div className="flex items-center justify-between gap-3">
                <span className="font-mono text-[10px] uppercase tracking-[0.12em] text-zinc-500">
                  {format === "markdown" ? copy.markdown.label : copy.formats.find((item) => item.id === format)?.meta}
                </span>
                <Icon className="h-4 w-4 text-zinc-500" />
              </div>
              <h3 className="mt-4 text-balance text-2xl font-semibold leading-[1.1] tracking-[-0.035em] text-white sm:text-[1.9rem]">
                {detail.title}
              </h3>
              <p className="mt-4 text-sm leading-6 text-zinc-500">{detail.description}</p>
              <div className="mt-6 space-y-3">
                {detail.points.map((point) => (
                  <div key={point} className="flex gap-2.5 text-xs leading-5 text-zinc-400">
                    <Check className="mt-0.5 h-3.5 w-3.5 shrink-0 text-zinc-200" />
                    <span>{point}</span>
                  </div>
                ))}
              </div>
            </div>

            <div className="min-w-0">
              {format === "markdown" ? (
                <div data-media-slot="home-markdown-three-states">
                  <div className="flex items-center justify-between gap-3 border-b border-white/10 px-5 py-3 sm:px-7">
                    <span className="truncate font-mono text-[10px] text-zinc-500">
                      {copy.markdown.previewMeta}
                    </span>
                    <div
                      className="flex rounded-full border border-white/10 bg-white/[0.03] p-0.5"
                      role="tablist"
                      aria-label={copy.markdown.label}
                    >
                      {copy.markdown.states.map((state) => {
                        const selected = state.id === markdownState;
                        return (
                          <button
                            key={state.id}
                            type="button"
                            role="tab"
                            aria-selected={selected}
                            onClick={() => setMarkdownState(state.id)}
                            className={cn(
                              "h-7 rounded-full px-3 font-mono text-[9px] uppercase tracking-[0.08em] transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/60",
                              selected
                                ? "bg-white text-black"
                                : "text-zinc-500 hover:text-zinc-200",
                            )}
                          >
                            {state.label}
                          </button>
                        );
                      })}
                    </div>
                  </div>

                  <div className="min-h-[310px] p-5 sm:p-7">
                    {markdownState === "preview" ? (
                      <div>
                        <h4 className="text-xl font-semibold tracking-[-0.025em] text-white">
                          {copy.markdown.previewTitle}
                        </h4>
                        <p className="mt-3 text-sm leading-6 text-zinc-400">
                          {copy.markdown.richLines.find((line) => line.kind === "paragraph")?.text}
                        </p>
                        <div className="mt-5 space-y-2.5">
                          {copy.markdown.richLines
                            .filter((line) => line.kind === "task")
                            .map((line) => (
                              <div
                                key={line.text}
                                className="flex items-center gap-2.5 text-xs text-zinc-300"
                              >
                                <span className="flex h-4 w-4 items-center justify-center rounded-[4px] bg-white text-black">
                                  <Check className="h-2.5 w-2.5" strokeWidth={3} />
                                </span>
                                {line.text}
                              </div>
                            ))}
                        </div>
                        <div className="mt-6 border-l-2 border-zinc-600 pl-3 text-xs leading-5 text-zinc-500">
                          Formula: <code className="text-zinc-300">$$ K = A · B $$</code>
                          <br />
                          Mermaid: highlighted code block · no page scripts
                        </div>
                      </div>
                    ) : null}

                    {markdownState === "wysiwyg" ? (
                      <div>
                        <div className="text-xl font-semibold tracking-[-0.025em] text-white">
                          {copy.markdown.previewTitle}
                        </div>
                        <p className="mt-3 text-sm leading-6 text-zinc-300">
                          {copy.markdown.richLines.find((line) => line.kind === "paragraph")?.text}
                        </p>
                        <div className="mt-5 space-y-2">
                          {copy.markdown.richLines
                            .filter((line) => line.kind === "task")
                            .map((line) => (
                              <div
                                key={line.text}
                                className="flex items-center gap-2.5 rounded-md border border-white/10 bg-white/[0.03] px-3 py-2 text-xs text-zinc-300"
                              >
                                <Check className="h-3.5 w-3.5 text-zinc-200" />
                                {line.text}
                              </div>
                            ))}
                        </div>
                        <div className="mt-5 rounded-md border border-dashed border-white/20 bg-white/[0.02] p-3 font-mono text-[10px] leading-5 text-zinc-500">
                          <div className="text-zinc-300">```mermaid (editable source box)</div>
                          <div>graph LR</div>
                          <div>A[Preview] --&gt; B[WYSIWYG] --&gt; C[Source]</div>
                        </div>
                      </div>
                    ) : null}

                    {markdownState === "source" ? (
                      <pre className="overflow-x-auto whitespace-pre-wrap font-mono text-[11px] leading-6 text-zinc-300">
                        <code>{copy.markdown.source}</code>
                      </pre>
                    ) : null}
                  </div>
                </div>
              ) : (
                <FormatVisual format={format} />
              )}
            </div>
          </div>

          {format === "markdown" ? (
            <div className="border-t border-white/10 px-5 py-3 text-[11px] leading-5 text-zinc-500 sm:px-7">
              {copy.markdown.note}
            </div>
          ) : null}
        </MediaStage>

        <p className="mt-5 text-xs leading-6 text-muted-foreground">{copy.webviewNote}</p>
      </SiteContainer>
    </section>
  );
}
