"use client";

import { useMemo, useState } from "react";
import { Image as ImageIcon, Maximize2, Search, X } from "lucide-react";
import { showcaseByLang, type QuickJumpSample } from "@/lib/showcase";
import { cn } from "@/lib/utils";
import { useSite } from "../site-provider";
import { SectionFrame } from "./section-frame";
import {
  SONAR,
  SonarFileGlyph,
  SonarSidebar,
  SonarTopbar,
} from "./sonar-ui";

function filterSamples(samples: QuickJumpSample[], raw: string): QuickJumpSample[] {
  const q = raw.trim();
  if (!q) return samples;
  const lower = q.toLowerCase();

  if (lower.startsWith("/")) {
    const term = lower.slice(1).trim();
    return samples.filter(
      (s) =>
        s.kind === "folder" &&
        (!term ||
          s.name.toLowerCase().includes(term) ||
          s.path.toLowerCase().includes(term)),
    );
  }

  if (lower.startsWith("#")) {
    const term = lower.slice(1).trim();
    return samples.filter(
      (s) =>
        Boolean(s.tag) &&
        (!term || s.tag!.label.toLowerCase().includes(term)),
    );
  }

  if (lower.startsWith("?")) {
    const term = lower.slice(1).trim();
    return samples.filter(
      (s) =>
        Boolean(s.snippet) &&
        (!term || s.snippet!.toLowerCase().includes(term)),
    );
  }

  if (lower.startsWith("@")) {
    const rest = lower.slice(1).trim();
    const [hostToken, ...terms] = rest.split(/\s+/);
    const term = terms.join(" ");
    const isAll = !hostToken || hostToken === "all";
    return samples.filter((s) => {
      const hostMatch =
        isAll ||
        s.host.toLowerCase().includes(hostToken) ||
        s.hostBadge.toLowerCase().includes(hostToken);
      if (!hostMatch) return false;
      if (!term) return true;
      return (
        s.name.toLowerCase().includes(term) ||
        s.path.toLowerCase().includes(term) ||
        (s.snippet?.toLowerCase().includes(term) ?? false)
      );
    });
  }

  return samples.filter(
    (s) =>
      s.name.toLowerCase().includes(lower) ||
      s.path.toLowerCase().includes(lower) ||
      s.hostBadge.toLowerCase().includes(lower) ||
      (s.tag?.label.toLowerCase().includes(lower) ?? false) ||
      (s.snippet?.toLowerCase().includes(lower) ?? false),
  );
}

const IMAGE_CARDS = [
  {
    name: "Dashboard.png",
    bg: "linear-gradient(135deg, #0f172a 0%, #1e3a5f 100%)",
    accent: "#38BDF8",
  },
  {
    name: "Brand Board.png",
    bg: "linear-gradient(135deg, #18181b 0%, #27272a 100%)",
    accent: "#4C7BF0",
  },
  {
    name: "Aurora Cover.png",
    bg: "linear-gradient(135deg, #2e1065 0%, #0f766e 100%)",
    accent: "#2DD4BF",
  },
  {
    name: "Wave Texture.png",
    bg: "linear-gradient(135deg, #171724 0%, #312e81 100%)",
    accent: "#818CF8",
  },
];

export function QuickJumpSection() {
  const { lang, assets, openLightbox } = useSite();
  const zh = lang === "zh";
  const data = showcaseByLang[lang].quickJump;
  const [query, setQuery] = useState("#重要");
  const [activeIndex, setActiveIndex] = useState(0);

  // Sync default query when switching language so #important matches EN samples
  const effectiveQuery =
    lang === "en" && query === "#重要"
      ? "#important"
      : lang === "zh" && query === "#important"
        ? "#重要"
        : query;

  const results = useMemo(
    () => filterSamples(data.samples, effectiveQuery),
    [data.samples, effectiveQuery],
  );
  const safeIndex = Math.min(activeIndex, Math.max(results.length - 1, 0));

  const trimmed = effectiveQuery.trim();
  const activePrefix = trimmed.startsWith("/")
    ? "/"
    : trimmed.startsWith("#")
      ? "#"
      : trimmed.startsWith("?")
        ? "?"
        : trimmed.startsWith("@")
          ? "@host"
          : null;

  const showImageRow = activePrefix === "#" || trimmed === "";

  return (
    <SectionFrame
      id="search"
      eyebrow={data.eyebrow}
      title={data.title}
      subtitle={data.subtitle}
    >
      {/* Try Prompt Bar + Real Video Button */}
      <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-xs font-medium text-muted-foreground">
            {data.tryPromptsLabel}
          </span>
          {data.prefixes.map((item) => {
            const active = trimmed === item.sampleQuery;
            return (
              <button
                key={item.token}
                type="button"
                onClick={() => {
                  setQuery(item.sampleQuery);
                  setActiveIndex(0);
                }}
                className={cn(
                  "inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs transition-colors",
                  active
                    ? "border-foreground bg-foreground text-background"
                    : "border-border/80 bg-card text-muted-foreground hover:border-border hover:text-foreground",
                )}
              >
                <code className="font-mono font-semibold">{item.token}</code>
                <span>{item.label}</span>
              </button>
            );
          })}
        </div>

        <button
          type="button"
          onClick={() => openLightbox(assets.search, data.title)}
          className="inline-flex items-center gap-1.5 rounded-lg border border-border bg-card px-3 py-1.5 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground"
        >
          <Maximize2 className="h-3.5 w-3.5" />
          <span>{data.watchVideoLabel}</span>
        </button>
      </div>

      {/* Authentic Sonar Window with Centered Liquid Glass Quick Jump Floating Over It (1:1 from 02-search-poster.jpg) */}
      <div className={cn(SONAR.window, "relative min-h-[470px]")}>
        {/* Real Dimmed Sonar Window Backdrop */}
        <div className="pointer-events-none flex min-h-[470px] select-none opacity-45">
          <div className="hidden md:flex">
            <SonarSidebar lang={lang} deviceName="Studio Mac" activeNav="docs" />
          </div>
          <div className="flex min-w-0 flex-1 flex-col">
            <SonarTopbar tabs={["Documents"]} />
            <div className="space-y-1 px-4 pt-2 text-[12px]">
              {[
                "Brand Assets.zip",
                "Budget 2026.csv",
                "Dashboard.tsx",
                "Metrics.json",
                "Product Brief.md",
                "Quarterly Report.pdf",
                "Release Notes.md",
                "Theme.go",
              ].map((name) => (
                <div key={name} className={cn("flex h-[32px] items-center justify-between border-b border-transparent px-2", SONAR.textSecondary)}>
                  <span>{name}</span>
                  <span className="font-mono text-[11px] opacity-60">10:54</span>
                </div>
              ))}
            </div>
          </div>
        </div>

        {/* 30% Backdrop Scrim (docs/ui-design.md 4.2) + Floating 720px Liquid Glass Quick Jump Modal */}
        <div className="absolute inset-0 flex items-center justify-center bg-black/25 p-3 sm:p-6 dark:bg-black/45">
          <div
            className={cn(
              "w-full max-w-[720px] overflow-hidden rounded-[18px] border border-black/15 bg-white/95 text-[#141518] shadow-[0_28px_80px_rgba(0,0,0,0.28)] backdrop-blur-2xl dark:border-white/[0.18] dark:bg-[#17191E]/95 dark:text-[#ECEEF1] dark:shadow-[0_32px_90px_rgba(0,0,0,0.85)]",
            )}
          >
            {/* Top 54px Input Row with RIGHT-ALIGNED Prefix Pills (matches 02-search-poster.jpg 1:1!) */}
            <div className="flex flex-wrap items-center gap-2 border-b border-black/10 px-4 py-3 dark:border-white/[0.1]">
              <Search className="h-4 w-4 shrink-0 text-[#8C919C] dark:text-[#9A9EA8]" />
              <input
                type="text"
                value={effectiveQuery}
                onChange={(e) => {
                  setQuery(e.target.value);
                  setActiveIndex(0);
                }}
                onKeyDown={(e) => {
                  if (e.key === "ArrowDown" && results.length) {
                    e.preventDefault();
                    setActiveIndex((idx) => (idx + 1) % results.length);
                  } else if (e.key === "ArrowUp" && results.length) {
                    e.preventDefault();
                    setActiveIndex((idx) => (idx - 1 + results.length) % results.length);
                  }
                }}
                placeholder={data.placeholder}
                aria-label={data.title}
                className="min-w-[140px] flex-1 bg-transparent font-mono text-[14px] outline-none placeholder:text-[#8C919C] dark:placeholder:text-[#666A73]"
              />
              {effectiveQuery ? (
                <button
                  type="button"
                  onClick={() => {
                    setQuery("");
                    setActiveIndex(0);
                  }}
                  aria-label="Clear"
                  className="rounded p-1 opacity-60 hover:opacity-100"
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              ) : null}

              {/* Real Right-Side Liquid Glass Prefix Capsules ([/ 目录] [# 标签] [? 内容] [@ 主机]) */}
              <div className="flex items-center gap-1">
                {data.prefixes.slice(0, 4).map((p) => {
                  const isActive = activePrefix === p.token;
                  return (
                    <button
                      key={p.token}
                      type="button"
                      onClick={() => {
                        setQuery(p.sampleQuery);
                        setActiveIndex(0);
                      }}
                      className={cn(
                        "rounded-full border px-2 py-0.5 font-mono text-[10px] transition-colors",
                        isActive
                          ? "border-black/20 bg-black/10 font-semibold text-[#141518] dark:border-white/30 dark:bg-white/[0.16] dark:text-white"
                          : "border-black/10 bg-black/[0.03] text-[#5A5E68] hover:text-[#141518] dark:border-white/[0.1] dark:bg-white/[0.04] dark:text-[#9A9EA8] dark:hover:text-white",
                      )}
                    >
                      {p.token === "@host" ? (zh ? "@ 主机" : "@ Host") : `${p.token} ${p.label.replace("只搜", "").replace("Finder ", "").replace("搜文件", "")}`}
                    </button>
                  );
                })}
              </div>
            </div>

            {/* Results Body (Visual Image Cards Row + Compact File Rows) */}
            <div className="max-h-[320px] overflow-y-auto px-4 py-3">
              <div className="mb-2 flex items-center justify-between text-[11px] text-[#8C919C] dark:text-[#666A73]">
                <span>
                  {activePrefix === "#"
                    ? zh
                      ? "已知 Finder 标签"
                      : "Finder Tags"
                    : zh
                      ? "全局检索结果"
                      : "Search results"}
                </span>
                <span className="font-mono">
                  {results.length} {zh ? "条结果" : "hits"} · {(6.4 + (results.length % 4) * 0.8).toFixed(1)} ms
                </span>
              </div>

              {/* Authentic Horizontal Image Thumbnail Cards (matches 02-search-poster.jpg!) */}
              {showImageRow ? (
                <div className="mb-3">
                  <div className="mb-2 flex items-center gap-1.5 text-[11px] text-[#5A5E68] dark:text-[#9A9EA8]">
                    <ImageIcon className="h-3 w-3" />
                    <span>{zh ? "图片与视频" : "Images & Video"}</span>
                    <span className="rounded bg-black/[0.06] px-1.5 py-0.2 font-mono text-[10px] dark:bg-white/[0.08]">
                      4
                    </span>
                  </div>
                  <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
                    {IMAGE_CARDS.map((card, i) => (
                      <div
                        key={card.name}
                        className={cn(
                          "overflow-hidden rounded-xl border p-1.5 transition-all",
                          i === 0
                            ? "border-[#4C7BF0]/70 bg-[#4C7BF0]/15 ring-1 ring-[#4C7BF0]/40"
                            : "border-black/10 bg-black/[0.03] dark:border-white/[0.1] dark:bg-white/[0.04]",
                        )}
                      >
                        <div
                          className="flex h-16 items-end rounded-lg p-2"
                          style={{ background: card.bg }}
                        >
                          <div
                            className="h-1 w-8 rounded-full opacity-80"
                            style={{ backgroundColor: card.accent }}
                          />
                        </div>
                        <div className="mt-1.5 truncate px-0.5 text-center text-[11px] font-medium">
                          {card.name}
                        </div>
                      </div>
                    ))}
                  </div>
                </div>
              ) : null}

              {/* Authentic File & Folder Rows */}
              {results.length === 0 ? (
                <div className="py-10 text-center text-xs text-[#8C919C] dark:text-[#666A73]">
                  {data.emptyState}
                </div>
              ) : (
                <div className="space-y-0.5">
                  {results.slice(0, 5).map((item, idx) => {
                    const isActive = idx === safeIndex;
                    return (
                      <button
                        key={item.id}
                        type="button"
                        onMouseEnter={() => setActiveIndex(idx)}
                        onClick={() => setActiveIndex(idx)}
                        className={cn(
                          "flex w-full items-center justify-between gap-3 rounded-lg px-2.5 py-2 text-left transition-colors",
                          isActive
                            ? "bg-black/[0.07] ring-1 ring-inset ring-black/10 dark:bg-white/[0.09] dark:ring-white/[0.14]"
                            : "hover:bg-black/[0.04] dark:hover:bg-white/[0.05]",
                        )}
                      >
                        <div className="flex min-w-0 items-center gap-2.5">
                          <SonarFileGlyph kind={item.kind === "folder" ? "folder" : "doc"} />
                          <div className="min-w-0">
                            <div className="flex items-center gap-2">
                              <span className="truncate text-[12px] font-medium">
                                {item.name}
                              </span>
                              {item.tag ? (
                                <span className="inline-flex items-center gap-1 rounded-full border border-black/10 px-1.5 py-0.2 text-[10px] dark:border-white/[0.12]">
                                  <span
                                    className="h-1.5 w-1.5 rounded-full"
                                    style={{ backgroundColor: item.tag.color }}
                                  />
                                  <span>#{item.tag.label}</span>
                                </span>
                              ) : null}
                            </div>
                            <div className="truncate font-mono text-[10px] text-[#8C919C] dark:text-[#666A73]">
                              {item.snippet ?? item.path}
                            </div>
                          </div>
                        </div>
                        <span className="shrink-0 rounded-full border border-black/10 bg-black/[0.04] px-2 py-0.5 font-mono text-[10px] text-[#5A5E68] dark:border-white/[0.1] dark:bg-white/[0.06] dark:text-[#9A9EA8]">
                          {item.hostBadge}
                        </span>
                      </button>
                    );
                  })}
                </div>
              )}
            </div>

            {/* Authentic 36px Glass Bottom Keycap Bar (matches 02-search-poster.jpg 1:1!) */}
            <div className="flex flex-wrap items-center justify-between gap-2 border-t border-black/10 bg-black/[0.02] px-4 py-2 text-[11px] text-[#5A5E68] dark:border-white/[0.08] dark:bg-white/[0.02] dark:text-[#9A9EA8]">
              <div className="flex flex-wrap items-center gap-3">
                <span className="inline-flex items-center gap-1.5">
                  <kbd className="rounded border border-black/10 bg-black/[0.05] px-1.5 py-0.5 font-mono text-[10px] dark:border-white/[0.12] dark:bg-white/[0.06]">
                    ↑↓←→
                  </kbd>
                  <span>{zh ? "切换" : "Navigate"}</span>
                </span>
                <span className="inline-flex items-center gap-1.5">
                  <kbd className="rounded border border-black/10 bg-black/[0.05] px-1.5 py-0.5 font-mono text-[10px] dark:border-white/[0.12] dark:bg-white/[0.06]">
                    ↵
                  </kbd>
                  <span>{zh ? "定位并预览" : "Reveal & preview"}</span>
                </span>
                <span className="hidden items-center gap-1.5 sm:inline-flex">
                  <kbd className="rounded border border-black/10 bg-black/[0.05] px-1.5 py-0.5 font-mono text-[10px] dark:border-white/[0.12] dark:bg-white/[0.06]">
                    ⌘↵
                  </kbd>
                  <span>{zh ? "系统打开" : "Open"}</span>
                </span>
              </div>
              <span className="inline-flex items-center gap-1.5">
                <kbd className="rounded border border-black/10 bg-black/[0.05] px-1.5 py-0.5 font-mono text-[10px] dark:border-white/[0.12] dark:bg-white/[0.06]">
                  Esc
                </kbd>
                <span>{zh ? "关闭" : "Close"}</span>
              </span>
            </div>
          </div>
        </div>
      </div>
    </SectionFrame>
  );
}
