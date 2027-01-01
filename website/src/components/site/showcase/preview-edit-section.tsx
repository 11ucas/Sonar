"use client";

import { useState } from "react";
import { AnimatePresence, motion } from "framer-motion";
import {
  Archive,
  Check,
  CheckSquare,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Code2,
  Crop,
  Download,
  ExternalLink,
  Eye,
  FlipHorizontal2,
  FlipVertical2,
  FolderArchive,
  Image as ImageIcon,
  Info,
  Maximize2,
  Pencil,
  Redo2,
  RotateCcw,
  RotateCw,
  Save,
  Scaling,
  ShieldCheck,
  Square,
  Undo2,
} from "lucide-react";
import { showcaseByLang } from "@/lib/showcase";
import { cn } from "@/lib/utils";
import { useSite } from "../site-provider";
import { SectionFrame } from "./section-frame";
import {
  SONAR,
  SonarFileGlyph,
  SonarPreviewFAB,
  SonarTrafficLights,
} from "./sonar-ui";

type PreviewTabId = "markdown" | "code" | "archive" | "image";

const TAB_ICONS: Record<PreviewTabId, typeof Eye> = {
  markdown: Eye,
  code: Code2,
  archive: FolderArchive,
  image: ImageIcon,
};

const CODE_FILES = [
  {
    name: "config.toml",
    lang: "TOML",
    host: "Studio Mac",
    lines: [
      "[connect]",
      'relay_url = "https://connect.mysonar.app"',
      "prefer_lan_direct = true",
      "",
      "[shortcuts]",
      'quick_jump = ["CmdOrCtrl+K"]',
      'split_right = ["CmdOrCtrl+D"]',
    ],
  },
  {
    name: "archive.go",
    lang: "Go",
    host: "Studio Mac · Dev Mode",
    lines: [
      "package preview",
      "",
      "// ArchiveEntry describes a single entry inside an archive.",
      "type ArchiveEntry struct {",
      '    Path           string `json:"path"`',
      '    IsDir          bool   `json:"isDir"`',
      '    Size           int64  `json:"size"`',
      "}",
    ],
  },
  {
    name: "nginx.conf",
    lang: "Nginx",
    host: "Studio VPS · SSH",
    lines: [
      "server {",
      "  listen 443 ssl http2;",
      "  server_name static.mysonar.app;",
      '  add_header Cache-Control "public, max-age=31536000";',
      "  location /media/ { root /srv/r2-mirror; }",
      "}",
    ],
  },
];

const ARCHIVE_TREE = [
  {
    archive: "Brand Assets.zip",
    size: "13.2 MB",
    entries: [
      {
        name: "README.md",
        size: "1.4 KB",
        preview:
          "# Aurora Brand Assets\n\n- Cold start: 154 ms\n- Idle RSS: ~137 MiB\n- Native GPU UI (Go + MyGo)",
      },
      {
        name: "palette.json",
        size: "820 B",
        preview:
          '{\n  "bgCanvas": "#0D0E10",\n  "bgSidebar": "#141517",\n  "bgActive": "#26282D",\n  "accentInfo": "#4C7BF0"\n}',
      },
      {
        name: "install.sh",
        size: "2.1 KB",
        preview:
          "#!/usr/bin/env bash\nset -euo pipefail\ncp ./sonar ~/.local/bin/sonar",
      },
    ],
  },
  {
    archive: "sonar-v0.5-linux.tar.gz",
    size: "35.7 MB",
    entries: [
      {
        name: "config.example.toml",
        size: "1.1 KB",
        preview:
          "[connect]\nprefer_lan_direct = true\nrelay_url = \"https://connect.mysonar.app\"",
      },
      {
        name: "LICENSE",
        size: "11 KB",
        preview: "Apache License\nVersion 2.0, January 2004\nhttp://www.apache.org/licenses/",
      },
    ],
  },
];

export function PreviewEditSection() {
  const { lang, assets, openLightbox } = useSite();
  const zh = lang === "zh";
  const data = showcaseByLang[lang].previewEdit;
  const [activeTab, setActiveTab] = useState<PreviewTabId>("markdown");

  // Markdown WYSIWYG state
  const [mdMode, setMdMode] = useState<"wysiwyg" | "source">("wysiwyg");
  const [mdTasks, setMdTasks] = useState([
    {
      id: "t1",
      done: true,
      zh: "标题、任务清单、引用、表格、公式与图片所见即所得",
      en: "Headings, checklists, callouts, tables, math & images rendered live",
    },
    {
      id: "t2",
      done: true,
      zh: "一键切回 CodeMirror 源码，保留编码与换行符",
      en: "One-click toggle to CodeMirror source preserving BOM & EOL",
    },
    {
      id: "t3",
      done: false,
      zh: "点我勾选任务项，体验文档原地编辑",
      en: "Click to check off this task live in the preview pane",
    },
  ]);

  // Code state
  const [codeIndex, setCodeIndex] = useState(0);
  const [codeSaved, setCodeSaved] = useState(false);

  // Archive multi-column state
  const [archiveIdx, setArchiveIdx] = useState(0);
  const [entryIdx, setEntryIdx] = useState(0);

  // Image editor state (matching internal/ui/mainwin/image_editor.go)
  const [rotation, setRotation] = useState(0);
  const [flipH, setFlipH] = useState(false);
  const [flipV, setFlipV] = useState(false);
  const [cropRatio, setCropRatio] = useState<"free" | "16:9" | "1:1">("16:9");
  const [exportOpen, setExportOpen] = useState(true);
  const [exportFormat, setExportFormat] = useState<"WebP" | "JPEG" | "PNG">("WebP");
  const [quality, setQuality] = useState(85);

  const activeArchive = ARCHIVE_TREE[archiveIdx] ?? ARCHIVE_TREE[0];
  const activeEntry = activeArchive.entries[entryIdx] ?? activeArchive.entries[0];
  const activeCode = CODE_FILES[codeIndex] ?? CODE_FILES[0];

  const estimatedKb =
    exportFormat === "PNG"
      ? 1860
      : exportFormat === "JPEG"
        ? Math.round(280 + quality * 6.5)
        : Math.round(140 + quality * 2.4);
  const savedPercent = Math.max(8, Math.round((1 - estimatedKb / 2480) * 100));

  const mdSourceText = `# Aurora — Product Brief\n\n> ${data.markdown.calloutBody}\n\n${mdTasks
    .map((item) => `- [${item.done ? "x" : " "}] ${zh ? item.zh : item.en}`)
    .join("\n")}\n\n| Goal | Target |\n| --- | --- |\n| Fast navigation | < 50 ms |\n| Cold start | 154 ms |`;

  return (
    <SectionFrame
      id="preview-edit"
      eyebrow={data.eyebrow}
      title={data.title}
      subtitle={data.subtitle}
      tinted
    >
      {/* Vite+-Style Unified 4-Tab Bar + Real Sonar UI Stage */}
      <div className="overflow-hidden rounded-2xl border border-border/80 bg-card shadow-[0_24px_60px_-24px_rgba(0,0,0,0.2)] dark:shadow-[0_24px_70px_-24px_rgba(0,0,0,0.7)]">
        <div
          className="grid grid-cols-2 border-b border-border/80 bg-muted/25 lg:grid-cols-4"
          role="tablist"
          aria-label={data.title}
        >
          {data.tabs.map((tab) => {
            const Icon = TAB_ICONS[tab.id];
            const selected = tab.id === activeTab;
            return (
              <button
                key={tab.id}
                type="button"
                role="tab"
                aria-selected={selected}
                onClick={() => setActiveTab(tab.id)}
                className={cn(
                  "relative flex flex-col items-start gap-1 border-b border-r border-border/60 px-4 py-4 text-left transition-colors last:border-r-0 lg:border-b-0",
                  selected
                    ? "bg-card text-foreground"
                    : "text-muted-foreground hover:bg-muted/40 hover:text-foreground",
                )}
              >
                {selected ? (
                  <motion.span
                    layoutId="preview-edit-tab-indicator"
                    className="absolute inset-x-0 bottom-0 h-0.5 bg-foreground"
                  />
                ) : null}
                <div className="flex items-center gap-2 text-sm font-semibold">
                  <Icon className="h-4 w-4" />
                  <span>{tab.label}</span>
                </div>
                <span className="line-clamp-1 text-xs text-muted-foreground">
                  {tab.shortDesc}
                </span>
              </button>
            );
          })}
        </div>

        <AnimatePresence mode="wait">
          <motion.div
            key={activeTab}
            initial={{ opacity: 0, y: 8 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -6 }}
            transition={{ duration: 0.18 }}
            className="grid grid-cols-1 gap-6 p-6 lg:grid-cols-12 lg:p-8"
          >
            {/* === TAB 1: REAL SONAR MARKDOWN WYSIWYG PANE (matches 02-search-poster.jpg right pane) === */}
            {activeTab === "markdown" && (
              <>
                <div className="flex flex-col justify-between lg:col-span-5">
                  <div>
                    <h3 className="font-heading text-2xl font-semibold text-foreground">
                      {data.markdown.title}
                    </h3>
                    <p className="mt-3 text-sm leading-relaxed text-muted-foreground">
                      {data.markdown.desc}
                    </p>
                    <ul className="mt-5 space-y-2.5">
                      {data.markdown.bullets.map((b) => (
                        <li key={b} className="flex items-start gap-2.5 text-sm text-muted-foreground">
                          <Check className="mt-0.5 h-4 w-4 shrink-0 text-foreground" />
                          <span>{b}</span>
                        </li>
                      ))}
                    </ul>
                  </div>
                  <div className="mt-6 inline-flex w-fit items-center gap-1.5 rounded-full border border-[#3FB978]/30 bg-[#3FB978]/10 px-3 py-1 font-mono text-[11px] text-[#2E9E63] dark:text-[#3FB978]">
                    <ShieldCheck className="h-3.5 w-3.5" />
                    <span>{data.markdown.savedBadge}</span>
                  </div>
                </div>

                <div className="lg:col-span-7">
                  <div className={cn(SONAR.window, "relative flex min-h-[380px] flex-col justify-between")}>
                    {/* Real Sonar Preview Top Tab Bar (italic pill like 02-search-poster.jpg) */}
                    <div className={cn("flex h-[38px] items-center justify-between border-b px-3", SONAR.borderSubtle)}>
                      <span className="inline-flex items-center gap-1.5 rounded-md bg-black/[0.05] px-2.5 py-0.5 text-[12px] font-medium italic dark:bg-white/[0.06]">
                        <SonarFileGlyph kind="doc" className="h-3.5 w-3.5" />
                        <span>Product Brief.md</span>
                      </span>
                      <span className={cn("font-mono text-[10px]", SONAR.textMuted)}>
                        {mdMode === "wysiwyg" ? data.markdown.wysiwygLabel : data.markdown.sourceLabel}
                      </span>
                    </div>

                    {/* Real Sonar Markdown Canvas */}
                    <div className="flex-1 p-5 pb-16">
                      {mdMode === "wysiwyg" ? (
                        <div className="space-y-4">
                          <div className="font-heading text-xl font-semibold tracking-tight">
                            Aurora — Product Brief
                          </div>
                          {/* Real Sonar left-accent monochrome blockquote from 02-search-poster.jpg */}
                          <div className="border-l-2 border-[#4C7BF0] bg-black/[0.03] px-3.5 py-2.5 text-xs leading-relaxed text-[#5A5E68] dark:bg-white/[0.03] dark:text-[#9A9EA8]">
                            {data.markdown.calloutBody}
                          </div>

                          <div className="space-y-1.5">
                            {mdTasks.map((task) => (
                              <button
                                key={task.id}
                                type="button"
                                onClick={() =>
                                  setMdTasks((prev) =>
                                    prev.map((item) =>
                                      item.id === task.id
                                        ? { ...item, done: !item.done }
                                        : item,
                                    ),
                                  )
                                }
                                className={cn(
                                  "flex w-full items-center gap-2.5 rounded-md px-2 py-1.5 text-left text-[13px] transition-colors",
                                  SONAR.rowHover,
                                )}
                              >
                                {task.done ? (
                                  <CheckSquare className="h-4 w-4 shrink-0 text-[#4C7BF0]" />
                                ) : (
                                  <Square className={cn("h-4 w-4 shrink-0", SONAR.textMuted)} />
                                )}
                                <span
                                  className={cn(
                                    task.done && "line-through opacity-55",
                                  )}
                                >
                                  {zh ? task.zh : task.en}
                                </span>
                              </button>
                            ))}
                          </div>

                          {/* Real Sonar monochrome table from 02-search-poster.jpg */}
                          <div className={cn("overflow-hidden rounded-lg border text-xs", SONAR.borderSubtle)}>
                            <div className={cn("grid grid-cols-2 border-b px-3 py-1.5 font-medium", SONAR.borderSubtle, SONAR.textSecondary)}>
                              <span>Goal</span>
                              <span>Target</span>
                            </div>
                            <div className={cn("grid grid-cols-2 border-b px-3 py-1.5", SONAR.borderSubtle)}>
                              <span className={SONAR.textSecondary}>Fast navigation</span>
                              <span className="font-mono font-medium">&lt; 50 ms</span>
                            </div>
                            <div className="grid grid-cols-2 px-3 py-1.5">
                              <span className={SONAR.textSecondary}>Cold start</span>
                              <span className="font-mono font-medium">154 ms</span>
                            </div>
                          </div>
                        </div>
                      ) : (
                        <pre className="overflow-x-auto font-mono text-xs leading-6">
                          {mdSourceText}
                        </pre>
                      )}
                    </div>

                    {/* Real Sonar Bottom Floating Liquid Glass Action Capsule */}
                    <div className="pointer-events-auto absolute inset-x-0 bottom-3 flex justify-center">
                      <SonarPreviewFAB
                        activeId={mdMode}
                        onSelect={(id) => {
                          if (id === "wysiwyg" || id === "source") setMdMode(id);
                        }}
                        items={[
                          { id: "wysiwyg", label: data.markdown.wysiwygLabel, icon: "eye" },
                          {
                            id: "source",
                            label: data.markdown.sourceLabel,
                            icon: "custom",
                            customIcon: <Code2 className="h-3 w-3" />,
                          },
                          { id: "meta", label: zh ? "元信息" : "Info", icon: "info" },
                        ]}
                      />
                    </div>
                  </div>
                </div>
              </>
            )}

            {/* === TAB 2: REAL SONAR CODE PREVIEW/EDIT PANE (matches device-dropdown-zh-dark.png) === */}
            {activeTab === "code" && (
              <>
                <div className="flex flex-col justify-between lg:col-span-5">
                  <div>
                    <h3 className="font-heading text-2xl font-semibold text-foreground">
                      {data.code.title}
                    </h3>
                    <p className="mt-3 text-sm leading-relaxed text-muted-foreground">
                      {data.code.desc}
                    </p>
                    <ul className="mt-5 space-y-2.5">
                      {data.code.bullets.map((b) => (
                        <li key={b} className="flex items-start gap-2.5 text-sm text-muted-foreground">
                          <Check className="mt-0.5 h-4 w-4 shrink-0 text-foreground" />
                          <span>{b}</span>
                        </li>
                      ))}
                    </ul>
                  </div>
                  <div className="mt-6 flex flex-wrap items-center gap-2">
                    {CODE_FILES.map((file, idx) => (
                      <button
                        key={file.name}
                        type="button"
                        onClick={() => {
                          setCodeIndex(idx);
                          setCodeSaved(false);
                        }}
                        className={cn(
                          "inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 font-mono text-xs transition-colors",
                          idx === codeIndex
                            ? "border-foreground bg-foreground text-background"
                            : "border-border bg-background text-muted-foreground hover:text-foreground",
                        )}
                      >
                        <SonarFileGlyph kind="code" className="h-3.5 w-3.5" />
                        <span>{file.name}</span>
                      </button>
                    ))}
                  </div>
                </div>

                <div className="lg:col-span-7">
                  <div className={cn(SONAR.window, "flex min-h-[360px] flex-col")}>
                    {/* Real Preview Tab */}
                    <div className={cn("flex h-[36px] items-center justify-between border-b px-3", SONAR.borderSubtle)}>
                      <span className="inline-flex items-center gap-1.5 rounded-md bg-black/[0.05] px-2.5 py-0.5 text-[12px] font-medium dark:bg-white/[0.06]">
                        <SonarFileGlyph kind="code" className="h-3.5 w-3.5" />
                        <span>{activeCode.name}</span>
                      </span>
                      <span className={cn("font-mono text-[11px]", SONAR.textMuted)}>
                        {activeCode.host}
                      </span>
                    </div>

                    {/* Real Sonar Preview Native Toolbar ([Eye | Pencil] ... [Save | Info | Open]) */}
                    <div className={cn("flex h-[36px] items-center justify-between border-b px-3", SONAR.borderSubtle)}>
                      <div className="inline-flex items-center rounded-md border border-[#DCDFE4] bg-[#F6F7F8] p-0.5 dark:border-[#26282D] dark:bg-[#141517]">
                        <span className={cn("inline-flex h-[22px] w-[26px] items-center justify-center", SONAR.textMuted)}>
                          <Eye className="h-3.5 w-3.5" />
                        </span>
                        <span className="inline-flex h-[22px] w-[26px] items-center justify-center rounded bg-white text-[#141518] shadow-sm dark:bg-[#26282D] dark:text-[#ECEEF1]">
                          <Pencil className="h-3.5 w-3.5" />
                        </span>
                      </div>

                      <div className="flex items-center gap-2">
                        <button
                          type="button"
                          onClick={() => {
                            setCodeSaved(true);
                            window.setTimeout(() => setCodeSaved(false), 1800);
                          }}
                          className={cn(
                            "inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[11px] font-medium transition-colors",
                            codeSaved
                              ? "border-[#3FB978]/40 bg-[#3FB978]/15 text-[#3FB978]"
                              : "border-[#DCDFE4] bg-[#F6F7F8] text-[#141518] hover:bg-[#E6E8EC] dark:border-[#2A2C32] dark:bg-[#1A1B1E] dark:text-[#ECEEF1] dark:hover:bg-[#26282D]",
                          )}
                        >
                          {codeSaved ? <Check className="h-3 w-3" /> : <Save className="h-3 w-3" />}
                          <span>{codeSaved ? data.code.savedBtn : data.code.saveBtn}</span>
                        </button>
                        <Info className={cn("h-3.5 w-3.5", SONAR.textMuted)} />
                        <ExternalLink className={cn("h-3.5 w-3.5", SONAR.textMuted)} />
                      </div>
                    </div>

                    {/* Monochrome Code Lines */}
                    <div className="flex-1 p-4 font-mono text-xs leading-7">
                      {activeCode.lines.map((line, i) => (
                        <div key={`${activeCode.name}-${i}`} className="flex gap-4">
                          <span className={cn("w-5 shrink-0 select-none text-right", SONAR.textMuted)}>
                            {i + 1}
                          </span>
                          <span className="break-all">{line || " "}</span>
                        </div>
                      ))}
                    </div>

                    <div className={cn("flex items-center justify-between border-t px-4 py-2 font-mono text-[11px]", SONAR.borderSubtle, SONAR.textMuted)}>
                      <span>{activeCode.lang}</span>
                      <span>{data.code.encodingBadge}</span>
                    </div>
                  </div>
                </div>
              </>
            )}

            {/* === TAB 3: REAL SONAR MULTI-COLUMN ARCHIVE EXPANSION === */}
            {activeTab === "archive" && (
              <>
                <div className="flex flex-col justify-between lg:col-span-4">
                  <div>
                    <h3 className="font-heading text-2xl font-semibold text-foreground">
                      {data.archive.title}
                    </h3>
                    <p className="mt-3 text-sm leading-relaxed text-muted-foreground">
                      {data.archive.desc}
                    </p>
                    <ul className="mt-5 space-y-2.5">
                      {data.archive.bullets.map((b) => (
                        <li key={b} className="flex items-start gap-2.5 text-sm text-muted-foreground">
                          <Check className="mt-0.5 h-4 w-4 shrink-0 text-foreground" />
                          <span>{b}</span>
                        </li>
                      ))}
                    </ul>
                  </div>
                  <div className="mt-6 inline-flex w-fit items-center gap-1.5 rounded-full border border-border bg-muted/40 px-3 py-1 font-mono text-[11px] text-foreground">
                    <Archive className="h-3.5 w-3.5 text-muted-foreground" />
                    <span>{data.archive.noExtractBadge}</span>
                  </div>
                </div>

                <div className="lg:col-span-8">
                  <div className={cn(SONAR.window, "flex min-h-[360px] flex-col")}>
                    {/* Real Topbar showing archive path */}
                    <div className={cn("flex h-[40px] items-center justify-between border-b px-3.5", SONAR.borderSubtle)}>
                      <div className="flex items-center gap-3">
                        <SonarTrafficLights />
                        <span className="inline-flex items-center gap-1.5 rounded-full border border-black/10 bg-black/[0.05] px-3 py-0.5 text-[12px] font-medium dark:border-white/[0.12] dark:bg-white/[0.07]">
                          <FolderArchive className="h-3 w-3 opacity-75" />
                          <span>{activeArchive.archive}</span>
                        </span>
                      </div>
                      <span className={cn("font-mono text-[11px]", SONAR.textMuted)}>
                        {activeArchive.size}
                      </span>
                    </div>

                    {/* 3-Column Equal-Width Miller Expansion (matches #211 & #241) */}
                    <div className={cn("grid flex-1 grid-cols-1 divide-y md:grid-cols-3 md:divide-x md:divide-y-0", "divide-[#EBECEF] dark:divide-[#1F2125]")}>
                      {/* Column 1 */}
                      <div className="p-2">
                        <div className={cn("px-2 pb-1.5 pt-1 text-[10px] font-medium", SONAR.textMuted)}>
                          {data.archive.col1Title}
                        </div>
                        <div className="space-y-0.5">
                          {ARCHIVE_TREE.map((item, idx) => (
                            <button
                              key={item.archive}
                              type="button"
                              onClick={() => {
                                setArchiveIdx(idx);
                                setEntryIdx(0);
                              }}
                              className={cn(
                                "flex h-[32px] w-full items-center justify-between gap-2 rounded-md px-2 text-left text-[12px] transition-colors",
                                idx === archiveIdx ? SONAR.rowActive : SONAR.rowHover,
                              )}
                            >
                              <span className="flex min-w-0 items-center gap-2">
                                <SonarFileGlyph kind="archive" className="h-3.5 w-3.5" />
                                <span className="truncate font-medium">{item.archive}</span>
                              </span>
                              <ChevronRight className="h-3.5 w-3.5 shrink-0 opacity-60" />
                            </button>
                          ))}
                        </div>
                      </div>

                      {/* Column 2: Archive Entries */}
                      <div className="p-2">
                        <div className={cn("px-2 pb-1.5 pt-1 text-[10px] font-medium", SONAR.textMuted)}>
                          {data.archive.col2Title}
                        </div>
                        <div className="space-y-0.5">
                          {activeArchive.entries.map((entry, idx) => (
                            <button
                              key={entry.name}
                              type="button"
                              onClick={() => setEntryIdx(idx)}
                              className={cn(
                                "flex h-[32px] w-full items-center justify-between gap-2 rounded-md px-2 text-left text-[12px] transition-colors",
                                idx === entryIdx ? SONAR.rowActive : SONAR.rowHover,
                              )}
                            >
                              <span className="flex min-w-0 items-center gap-2">
                                <SonarFileGlyph kind="code" className="h-3.5 w-3.5" />
                                <span className="truncate font-medium">{entry.name}</span>
                              </span>
                              <span className={cn("shrink-0 font-mono text-[10px]", SONAR.textMuted)}>
                                {entry.size}
                              </span>
                            </button>
                          ))}
                        </div>
                      </div>

                      {/* Column 3: Real Sonar Preview Pane */}
                      <div className="relative flex flex-col justify-between p-3 pb-14">
                        <div>
                          <div className="mb-2 inline-flex items-center gap-1.5 rounded-md bg-black/[0.05] px-2 py-0.5 text-[11px] font-medium italic dark:bg-white/[0.06]">
                            <SonarFileGlyph kind="code" className="h-3 w-3" />
                            <span>{activeEntry.name}</span>
                          </div>
                          <pre className="whitespace-pre-wrap break-words font-mono text-[11px] leading-relaxed">
                            {activeEntry.preview}
                          </pre>
                        </div>
                        <div className="absolute inset-x-0 bottom-3 flex justify-center">
                          <SonarPreviewFAB
                            activeId="preview"
                            items={[
                              { id: "preview", label: zh ? "预览" : "Preview", icon: "eye" },
                              { id: "meta", label: zh ? "元信息" : "Info", icon: "info" },
                            ]}
                          />
                        </div>
                      </div>
                    </div>
                  </div>
                </div>
              </>
            )}

            {/* === TAB 4: REAL SONAR IMAGE EDITOR WINDOW (1:1 from internal/ui/mainwin/image_editor.go) === */}
            {activeTab === "image" && (
              <>
                <div className="flex flex-col justify-between lg:col-span-5">
                  <div>
                    <h3 className="font-heading text-2xl font-semibold text-foreground">
                      {data.image.title}
                    </h3>
                    <p className="mt-3 text-sm leading-relaxed text-muted-foreground">
                      {data.image.desc}
                    </p>
                    <ul className="mt-5 space-y-2.5">
                      {data.image.bullets.map((b) => (
                        <li key={b} className="flex items-start gap-2.5 text-sm text-muted-foreground">
                          <Check className="mt-0.5 h-4 w-4 shrink-0 text-foreground" />
                          <span>{b}</span>
                        </li>
                      ))}
                    </ul>
                  </div>

                  <div className="mt-6 flex flex-wrap items-center gap-2.5">
                    <span className="inline-flex items-center gap-1.5 rounded-full border border-[#3FB978]/30 bg-[#3FB978]/10 px-3 py-1 font-mono text-[11px] text-[#2E9E63] dark:text-[#3FB978]">
                      <ShieldCheck className="h-3.5 w-3.5" />
                      <span>{data.image.exifBadge}</span>
                    </span>
                    <button
                      type="button"
                      onClick={() => openLightbox(assets.preview, data.image.title)}
                      className="inline-flex items-center gap-1.5 rounded-lg border border-border bg-background px-3 py-1.5 text-xs font-medium text-foreground transition-colors hover:bg-muted"
                    >
                      <Maximize2 className="h-3.5 w-3.5" />
                      <span>{data.image.watchPreviewVideo}</span>
                    </button>
                  </div>
                </div>

                <div className="lg:col-span-7">
                  <div className={cn(SONAR.window, "flex min-h-[380px] flex-col")}>
                    {/* Authentic viewImageEditorTopBar from image_editor.go: single clean row */}
                    <div
                      className={cn(
                        "flex items-center justify-between gap-1.5 overflow-x-auto border-b px-2.5 py-2 scrollbar-hide",
                        SONAR.borderSubtle,
                        "bg-[#F6F7F8] dark:bg-[#141517]",
                      )}
                    >
                      <div className="flex shrink-0 items-center gap-1.5">
                        <SonarTrafficLights />
                        <ChevronLeft className={cn("ml-0.5 h-3.5 w-3.5", SONAR.textSecondary)} />
                        <span className="max-w-[112px] truncate text-[12px] font-semibold">Aurora Cover.png</span>
                        <span className="h-1.5 w-1.5 shrink-0 rounded-full bg-[#4C7BF0]" title="Unsaved" />
                      </div>

                      {/* Real Editor Monochrome Tool Icons */}
                      <div className="flex shrink-0 items-center gap-0.5">
                        <button
                          type="button"
                          onClick={() => setRotation((r) => (r + 270) % 360)}
                          title={zh ? "向左旋转" : "Rotate left"}
                          className={cn("rounded-md p-1 transition-colors", SONAR.rowHover, SONAR.textSecondary)}
                        >
                          <RotateCcw className="h-3.5 w-3.5" />
                        </button>
                        <button
                          type="button"
                          onClick={() => setRotation((r) => (r + 90) % 360)}
                          title={data.image.rotateLabel}
                          className={cn("rounded-md p-1 transition-colors", SONAR.rowHover, SONAR.textSecondary)}
                        >
                          <RotateCw className="h-3.5 w-3.5" />
                        </button>
                        <button
                          type="button"
                          onClick={() => setFlipH((v) => !v)}
                          title={data.image.flipLabel}
                          className={cn(
                            "rounded-md p-1 transition-colors",
                            flipH ? SONAR.rowActive : cn(SONAR.rowHover, SONAR.textSecondary),
                          )}
                        >
                          <FlipHorizontal2 className="h-3.5 w-3.5" />
                        </button>
                        <button
                          type="button"
                          onClick={() => setFlipV((v) => !v)}
                          title={zh ? "垂直翻转" : "Flip V"}
                          className={cn(
                            "rounded-md p-1 transition-colors",
                            flipV ? SONAR.rowActive : cn(SONAR.rowHover, SONAR.textSecondary),
                          )}
                        >
                          <FlipVertical2 className="h-3.5 w-3.5" />
                        </button>
                        <button
                          type="button"
                          onClick={() =>
                            setCropRatio((r) => (r === "16:9" ? "1:1" : r === "1:1" ? "free" : "16:9"))
                          }
                          title={data.image.cropLabel}
                          className={cn("inline-flex items-center gap-1 rounded-md px-1.5 py-1 text-[11px] font-medium", SONAR.rowActive)}
                        >
                          <Crop className="h-3 w-3" />
                          <span className="font-mono">{cropRatio}</span>
                        </button>
                        <button
                          type="button"
                          onClick={() => setExportOpen((v) => !v)}
                          className={cn(
                            "inline-flex items-center gap-1 rounded-md px-1.5 py-1 text-[11px] font-medium transition-colors",
                            exportOpen ? SONAR.rowActive : cn(SONAR.rowHover, SONAR.textSecondary),
                          )}
                        >
                          <Download className="h-3 w-3" />
                          <span>{zh ? "导出" : "Export"}</span>
                        </button>
                      </div>

                      {/* Right Liquid Glass Undo/Redo + Save Dropdown */}
                      <div className="hidden shrink-0 items-center gap-1 sm:flex">
                        <span className={cn("inline-flex items-center gap-1 px-2 py-1", SONAR.glassPill, SONAR.textMuted)}>
                          <Undo2 className="h-3 w-3" />
                          <Redo2 className="h-3 w-3 opacity-45" />
                        </span>
                        <span className={cn("inline-flex items-center gap-1 px-2 py-1 text-[11px] font-medium", SONAR.glassPill)}>
                          <span>{zh ? "保存" : "Save"}</span>
                          <ChevronDown className="h-3 w-3 opacity-70" />
                        </span>
                      </div>
                    </div>

                    {/* Dark Monochrome Image Canvas + Optional Export Settings Popover */}
                    <div className="relative flex flex-1 flex-col items-center justify-center gap-4 p-5 sm:flex-row">
                      <div className="flex flex-1 items-center justify-center">
                        <div
                          className={cn(
                            "relative flex items-center justify-center overflow-hidden rounded-lg border border-dashed border-white/50 shadow-2xl transition-all duration-300",
                            cropRatio === "1:1"
                              ? "h-44 w-44"
                              : cropRatio === "16:9"
                                ? "h-36 w-64"
                                : "h-44 w-56",
                          )}
                          style={{
                            background:
                              "radial-gradient(circle at 20% 25%, #5b3fa6, transparent 55%), radial-gradient(circle at 82% 28%, #1d8a8a, transparent 55%), linear-gradient(135deg, #131624 0%, #1c1933 100%)",
                          }}
                        >
                          <div
                            style={{
                              transform: `rotate(${rotation}deg) scaleX(${flipH ? -1 : 1}) scaleY(${flipV ? -1 : 1})`,
                            }}
                            className="flex flex-col items-center text-center text-white transition-transform duration-300"
                          >
                            <span className="font-mono text-[9px] tracking-[0.25em] opacity-70">
                              BRAND KEY VISUAL
                            </span>
                            <span className="mt-1 font-heading text-xl font-light tracking-[0.28em]">
                              AURORA
                            </span>
                          </div>
                          {/* Crop corner handles */}
                          <span className="absolute left-0 top-0 h-2.5 w-2.5 border-l-2 border-t-2 border-white" />
                          <span className="absolute right-0 top-0 h-2.5 w-2.5 border-r-2 border-t-2 border-white" />
                          <span className="absolute bottom-0 left-0 h-2.5 w-2.5 border-b-2 border-l-2 border-white" />
                          <span className="absolute bottom-0 right-0 h-2.5 w-2.5 border-b-2 border-r-2 border-white" />
                        </div>
                      </div>

                      {/* Authentic Export Settings Panel */}
                      {exportOpen ? (
                        <div
                          className={cn(
                            "w-full shrink-0 rounded-xl p-3.5 sm:w-[210px]",
                            SONAR.elevated,
                          )}
                        >
                          <div className="flex items-center justify-between text-[11px] font-semibold">
                            <span className="inline-flex items-center gap-1.5">
                              <Scaling className="h-3.5 w-3.5 opacity-70" />
                              <span>{zh ? "格式与压缩" : "Export"}</span>
                            </span>
                            <span className="font-mono text-[#3FB978]">-{savedPercent}%</span>
                          </div>

                          <div className="mt-3 grid grid-cols-3 gap-1">
                            {(["WebP", "JPEG", "PNG"] as const).map((fmt) => (
                              <button
                                key={fmt}
                                type="button"
                                onClick={() => setExportFormat(fmt)}
                                className={cn(
                                  "rounded-md border py-1 font-mono text-[10px] font-medium transition-colors",
                                  exportFormat === fmt
                                    ? "border-[#141518] bg-[#141518] text-white dark:border-[#ECEEF1] dark:bg-[#ECEEF1] dark:text-[#0D0E10]"
                                    : cn(SONAR.borderDefault, SONAR.textSecondary),
                                )}
                              >
                                {fmt}
                              </button>
                            ))}
                          </div>

                          <div className="mt-3">
                            <div className={cn("flex items-center justify-between text-[10px]", SONAR.textSecondary)}>
                              <span>{data.image.qualityLabel}</span>
                              <span className="font-mono">{quality}%</span>
                            </div>
                            <input
                              type="range"
                              min={40}
                              max={100}
                              value={quality}
                              onChange={(e) => setQuality(Number(e.target.value))}
                              aria-label={data.image.qualityLabel}
                              className="mt-1 w-full accent-[#4C7BF0]"
                            />
                          </div>

                          <div className={cn("mt-3 border-t pt-2.5 font-mono text-[10px]", SONAR.borderSubtle, SONAR.textMuted)}>
                            <div>{data.image.originalSize}</div>
                            <div className="mt-0.5 text-[#3FB978]">
                              → {exportFormat} · ~{estimatedKb} KB
                            </div>
                          </div>
                        </div>
                      ) : null}
                    </div>
                  </div>
                </div>
              </>
            )}
          </motion.div>
        </AnimatePresence>

        {/* Bottom Extra Formats Strip */}
        <div className="flex flex-wrap items-center gap-2 border-t border-border/70 bg-muted/20 px-6 py-3.5 text-xs">
          <span className="font-medium text-muted-foreground">
            {data.moreFormatsLabel}:
          </span>
          {data.moreFormats.map((fmt) => (
            <span
              key={fmt}
              className="rounded-full border border-border/80 bg-background px-2.5 py-0.5 font-mono text-[11px] text-foreground"
            >
              {fmt}
            </span>
          ))}
        </div>
      </div>
    </SectionFrame>
  );
}
