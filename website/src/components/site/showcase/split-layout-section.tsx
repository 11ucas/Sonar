"use client";

import { useState } from "react";
import { motion } from "framer-motion";
import {
  ArrowRight,
  ChevronDown,
  Columns2,
  ExternalLink,
  Eye,
  Info,
  LayoutGrid,
  Maximize2,
  PanelRight,
  Pencil,
  Plus,
  Rows2,
  X,
} from "lucide-react";
import { showcaseByLang } from "@/lib/showcase";
import { cn } from "@/lib/utils";
import { useSite } from "../site-provider";
import { SectionFrame } from "./section-frame";
import {
  SONAR,
  SonarFileGlyph,
  SonarSidebar,
  SonarTopbar,
} from "./sonar-ui";

type SplitMode = "vertical" | "horizontal" | "drag-tri" | "preview-split";

const MODE_ICONS: Record<SplitMode, typeof Columns2> = {
  vertical: Columns2,
  horizontal: Rows2,
  "drag-tri": LayoutGrid,
  "preview-split": PanelRight,
};

function RealSonarDirPane({
  id,
  tabs,
  files,
  activeRow = 0,
  showDropOverlay = false,
  dropLabel = "→ 向右分屏",
  draggedFileName = "manager.go",
}: {
  id: string;
  tabs: string[];
  files: Array<{ name: string; size: string; time: string; kind: "folder" | "code" | "doc" | "image" | "archive" }>;
  activeRow?: number;
  showDropOverlay?: boolean;
  dropLabel?: string;
  draggedFileName?: string;
}) {
  const [selectedTab, setSelectedTab] = useState(0);
  const [selectedRow, setSelectedRow] = useState(activeRow);

  return (
    <motion.div
      layout
      layoutId={id}
      transition={{ type: "spring", stiffness: 320, damping: 30 }}
      className={cn(
        "relative flex min-h-[210px] flex-col overflow-hidden",
        SONAR.canvas,
      )}
    >
      {/* Authentic Sonar Pane Tab Row */}
      <div className={cn("flex h-[38px] items-center gap-1.5 border-b px-2.5", SONAR.borderSubtle)}>
        {tabs.map((tab, idx) => (
          <button
            key={tab}
            type="button"
            onClick={() => setSelectedTab(idx)}
            className={cn(
              "inline-flex h-[26px] shrink-0 items-center gap-1.5 rounded-full border px-2.5 text-[11px] font-medium transition-colors",
              selectedTab === idx
                ? "border-black/10 bg-black/[0.06] text-[#141518] dark:border-white/[0.14] dark:bg-white/[0.08] dark:text-[#ECEEF1]"
                : "border-transparent text-[#8C919C] hover:bg-black/[0.04] dark:text-[#9A9EA8] dark:hover:bg-white/[0.05]",
            )}
          >
            <SonarFileGlyph kind="folder" className="h-3 w-3" />
            <span>{tab}</span>
          </button>
        ))}
        <span className={cn("inline-flex h-[24px] w-[24px] items-center justify-center", SONAR.glassPill, SONAR.textMuted)}>
          <Plus className="h-3 w-3" />
        </span>
      </div>

      {/* Authentic Sonar File Rows (#26282D charcoal active capsule) */}
      <div className="flex-1 space-y-0.5 p-2">
        {files.map((file, idx) => (
          <button
            key={file.name}
            type="button"
            onClick={() => setSelectedRow(idx)}
            className={cn(
              "grid h-[30px] w-full grid-cols-[1fr_auto_auto] items-center gap-3 rounded-md px-2 text-left text-[12px] transition-colors",
              selectedRow === idx ? SONAR.rowActive : SONAR.rowHover,
            )}
          >
            <span className="flex min-w-0 items-center gap-2">
              <SonarFileGlyph kind={file.kind} className="h-3.5 w-3.5" />
              <span className="truncate font-medium">{file.name}</span>
            </span>
            <span className={cn("font-mono text-[10px]", SONAR.textMuted)}>{file.size}</span>
            <span className={cn("hidden font-mono text-[10px] sm:inline", SONAR.textMuted)}>
              {file.time}
            </span>
          </button>
        ))}
      </div>

      {/* 1:1 Replica of docs/screenshots/preview-split/01-drag-split-right-overlay.png */}
      {showDropOverlay ? (
        <div className="pointer-events-none absolute inset-y-2 right-2 flex w-[46%] flex-col items-center justify-center rounded-xl border border-[#60A5FA] bg-[#1E3A5F]/35 backdrop-blur-[1px]">
          <div className="flex items-center gap-1.5 rounded-md border border-white/15 bg-[#1A1C21]/90 px-2.5 py-1 text-[11px] font-medium text-[#ECEEF1] shadow-lg">
            <SonarFileGlyph kind="code" className="h-3 w-3" />
            <span>{draggedFileName}</span>
          </div>
          <div className="mt-2 inline-flex items-center gap-1 rounded-full border border-[#60A5FA]/60 bg-[#0D1624]/90 px-3 py-1 text-[11px] font-medium text-[#ECEEF1] shadow">
            <ArrowRight className="h-3 w-3 text-[#60A5FA]" />
            <span>{dropLabel}</span>
          </div>
        </div>
      ) : null}
    </motion.div>
  );
}

/**
 * 1:1 Replica of docs/screenshots/preview-split/02-nested-3pane-tabs-dark.png
 */
function RealSonarPreviewPane({
  tabs,
  activeTab = 0,
  codeLines,
}: {
  tabs: string[];
  activeTab?: number;
  codeLines: string[];
}) {
  const [selected, setSelected] = useState(activeTab);

  return (
    <div className={cn("flex min-h-[190px] flex-col", SONAR.canvas)}>
      {/* Preview Tab Bar */}
      <div className={cn("flex h-[34px] items-center gap-1 border-b px-2", SONAR.borderSubtle)}>
        {tabs.map((tab, idx) => (
          <button
            key={tab}
            type="button"
            onClick={() => setSelected(idx)}
            className={cn(
              "inline-flex items-center gap-1.5 rounded-md px-2 py-1 text-[11px] transition-colors",
              selected === idx
                ? "bg-black/[0.06] font-medium text-[#141518] dark:bg-[#1E2025] dark:text-[#ECEEF1]"
                : "text-[#8C919C] hover:text-[#141518] dark:text-[#666A73] dark:hover:text-[#ECEEF1]",
            )}
          >
            <SonarFileGlyph kind="code" className="h-3 w-3" />
            <span>{tab}</span>
            <X className="h-2.5 w-2.5 opacity-50" />
          </button>
        ))}
      </div>

      {/* Real Sonar Preview Native Toolbar ([Eye | Pencil] ... [Info | External | Expand]) */}
      <div className={cn("flex h-[32px] items-center justify-between border-b px-2.5", SONAR.borderSubtle)}>
        <div className="inline-flex items-center rounded-md border border-[#DCDFE4] bg-[#F6F7F8] p-0.5 dark:border-[#26282D] dark:bg-[#141517]">
          <span className="inline-flex h-[20px] w-[24px] items-center justify-center rounded bg-white text-[#141518] shadow-sm dark:bg-[#26282D] dark:text-[#ECEEF1]">
            <Eye className="h-3 w-3" />
          </span>
          <span className={cn("inline-flex h-[20px] w-[24px] items-center justify-center", SONAR.textMuted)}>
            <Pencil className="h-3 w-3" />
          </span>
        </div>
        <div className={cn("flex items-center gap-2", SONAR.textMuted)}>
          <Info className="h-3 w-3" />
          <ExternalLink className="h-3 w-3" />
          <ChevronDown className="h-3 w-3" />
        </div>
      </div>

      {/* Real Sonar Monochrome Code View (docs/ui-design.md 5.3) */}
      <div className="flex-1 overflow-x-auto p-3 font-mono text-[11px] leading-5">
        {codeLines.map((line, i) => (
          <div key={i} className="flex gap-3">
            <span className={cn("w-4 shrink-0 select-none text-right", SONAR.textMuted)}>
              {i + 1}
            </span>
            <span className="whitespace-pre">{line}</span>
          </div>
        ))}
      </div>
    </div>
  );
}

export function SplitLayoutSection() {
  const { lang, assets, openLightbox } = useSite();
  const zh = lang === "zh";
  const data = showcaseByLang[lang].splitLayout;
  const [mode, setMode] = useState<SplitMode>("vertical");

  const activeMode = data.modes.find((m) => m.id === mode) ?? data.modes[0];

  return (
    <SectionFrame
      id="split"
      eyebrow={data.eyebrow}
      title={data.title}
      subtitle={data.subtitle}
    >
      {/* Mode Switcher Bar */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap gap-2" role="tablist" aria-label={data.title}>
          {data.modes.map((item) => {
            const Icon = MODE_ICONS[item.id];
            const selected = item.id === mode;
            return (
              <button
                key={item.id}
                type="button"
                role="tab"
                aria-selected={selected}
                onClick={() => setMode(item.id)}
                className={cn(
                  "inline-flex items-center gap-2 rounded-xl border px-3.5 py-2 text-xs font-medium transition-all sm:text-sm",
                  selected
                    ? "border-foreground bg-foreground text-background shadow-sm"
                    : "border-border/80 bg-card text-muted-foreground hover:border-border hover:text-foreground",
                )}
              >
                <Icon className="h-3.5 w-3.5" />
                <span>{item.label}</span>
              </button>
            );
          })}
        </div>

        <button
          type="button"
          onClick={() => openLightbox(assets.hero, data.title)}
          className="inline-flex items-center gap-1.5 rounded-lg border border-border bg-card px-3 py-2 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground"
        >
          <Maximize2 className="h-3.5 w-3.5" />
          <span>{data.watchVideoLabel}</span>
        </button>
      </div>

      {/* Authentic Full Sonar Window Demonstrating All 4 Split Modes */}
      <div className={cn(SONAR.window, "mt-5")}>
        <div className="flex flex-col md:flex-row">
          <div className="hidden md:flex">
            <SonarSidebar lang={lang} deviceName="Studio Mac" activeNav="docs" />
          </div>

          <div className="flex min-w-0 flex-1 flex-col">
            <SonarTopbar
              tabs={["Documents", "internal"]}
              rightExtra={
                <span className={cn("hidden font-mono text-[11px] xl:inline", SONAR.textMuted)}>
                  {activeMode.desc}
                </span>
              }
            />

            {/* Main Split Workspace Container */}
            <div className={cn("flex-1 border-t", SONAR.borderSubtle)}>
              {mode === "vertical" && (
                <div className={cn("grid grid-cols-1 divide-y md:grid-cols-2 md:divide-x md:divide-y-0", "divide-[#EBECEF] dark:divide-[#1F2125]")}>
                  <RealSonarDirPane
                    id="sonar-split-1"
                    tabs={["Documents", "Downloads"]}
                    activeRow={1}
                    files={[
                      { name: "Brand Assets.zip", size: "13.2 MB", time: "10:55", kind: "archive" },
                      { name: "Product Brief.md", size: "1.0 KB", time: "10:54", kind: "doc" },
                      { name: "Quarterly Report.pdf", size: "28.3 KB", time: "10:53", kind: "doc" },
                      { name: "Theme.go", size: "559 B", time: "10:54", kind: "code" },
                    ]}
                  />
                  <RealSonarDirPane
                    id="sonar-split-2"
                    tabs={["Release-2026", "Studio PC"]}
                    activeRow={0}
                    files={[
                      { name: "4K-Renders", size: "24 项", time: "昨天", kind: "folder" },
                      { name: "hero-30fps.mp4", size: "1.9 MB", time: "16:40", kind: "image" },
                      { name: "README.zh-CN.md", size: "9.8 KB", time: "16:12", kind: "doc" },
                      { name: "manifest.json", size: "3.1 KB", time: "15:50", kind: "code" },
                    ]}
                  />
                </div>
              )}

              {mode === "horizontal" && (
                <div className={cn("grid grid-cols-1 divide-y", "divide-[#EBECEF] dark:divide-[#1F2125]")}>
                  <RealSonarDirPane
                    id="sonar-split-1"
                    tabs={["/srv/nginx/logs", "/etc/nginx"]}
                    activeRow={0}
                    files={[
                      { name: "access-2026-12-22.log", size: "18.6 MB", time: "17:04", kind: "doc" },
                      { name: "upstream.conf", size: "2.8 KB", time: "15:20", kind: "code" },
                      { name: "error.log", size: "412 KB", time: "14:10", kind: "doc" },
                    ]}
                  />
                  <RealSonarDirPane
                    id="sonar-split-2"
                    tabs={["~/Backups/Logs", "Staging Area"]}
                    activeRow={1}
                    files={[
                      { name: "december-archive.tar.zst", size: "84.0 MB", time: "昨天", kind: "archive" },
                      { name: "incident-notes.md", size: "6.2 KB", time: "11:30", kind: "doc" },
                      { name: "parse_metrics.py", size: "4.4 KB", time: "10:02", kind: "code" },
                    ]}
                  />
                </div>
              )}

              {mode === "drag-tri" && (
                <div className={cn("grid grid-cols-1 divide-y md:grid-cols-12 md:divide-x md:divide-y-0", "divide-[#EBECEF] dark:divide-[#1F2125]")}>
                  <div className="md:col-span-6">
                    <RealSonarDirPane
                      id="sonar-split-1"
                      tabs={["preview", "internal"]}
                      activeRow={2}
                      showDropOverlay
                      dropLabel={zh ? "向右分屏" : "Split right"}
                      draggedFileName="manager.go"
                      files={[
                        { name: "archive.go", size: "30.5 KB", time: "1h ago", kind: "code" },
                        { name: "csv.go", size: "4.4 KB", time: "1h ago", kind: "code" },
                        { name: "manager.go", size: "68.9 KB", time: "1h ago", kind: "code" },
                        { name: "toolbar.go", size: "7.2 KB", time: "1h ago", kind: "code" },
                      ]}
                    />
                  </div>
                  <div className={cn("grid grid-cols-1 divide-y md:col-span-6", "divide-[#EBECEF] dark:divide-[#1F2125]")}>
                    <RealSonarDirPane
                      id="sonar-split-2"
                      tabs={["4K-Renders"]}
                      activeRow={0}
                      files={[
                        { name: "intro-cut.mp4", size: "62 MB", time: "14:00", kind: "image" },
                        { name: "thumbnail.png", size: "1.4 MB", time: "13:55", kind: "image" },
                      ]}
                    />
                    <RealSonarDirPane
                      id="sonar-split-3"
                      tabs={["/brand-kit/"]}
                      activeRow={0}
                      files={[
                        { name: "Aurora Cover.png", size: "3.5 MB", time: "R2", kind: "image" },
                        { name: "logo.svg", size: "436 B", time: "R2", kind: "code" },
                      ]}
                    />
                  </div>
                </div>
              )}

              {mode === "preview-split" && (
                <div className={cn("grid grid-cols-1 divide-y lg:grid-cols-12 lg:divide-x lg:divide-y-0", "divide-[#EBECEF] dark:divide-[#1F2125]")}>
                  <div className="lg:col-span-4">
                    <RealSonarDirPane
                      id="sonar-split-1"
                      tabs={["preview"]}
                      activeRow={0}
                      files={[
                        { name: "archive.go", size: "30.5 KB", time: "1h", kind: "code" },
                        { name: "manager.go", size: "68.9 KB", time: "1h", kind: "code" },
                        { name: "README.md", size: "4.2 KB", time: "2h", kind: "doc" },
                        { name: "manager_test.go", size: "7.1 KB", time: "1h", kind: "code" },
                      ]}
                    />
                  </div>
                  <div className="lg:col-span-4">
                    <RealSonarPreviewPane
                      tabs={["archive.go"]}
                      codeLines={[
                        "package preview",
                        "",
                        "type ArchiveEntry struct {",
                        "    Path   string `json:\"path\"`",
                        "    IsDir  bool   `json:\"isDir\"`",
                        "    Size   int64  `json:\"size\"`",
                        "}",
                      ]}
                    />
                  </div>
                  <div className={cn("grid grid-cols-1 divide-y lg:col-span-4", "divide-[#EBECEF] dark:divide-[#1F2125]")}>
                    <RealSonarPreviewPane
                      tabs={["manager.go", "README.md"]}
                      activeTab={1}
                      codeLines={[
                        "# Sonar",
                        "Native GPU workspace for every device.",
                        "- LAN mTLS direct + relay",
                        "- Multi-pane split previews",
                      ]}
                    />
                    <RealSonarPreviewPane
                      tabs={["manager_test.go"]}
                      codeLines={[
                        "func TestPreviewSplit(t *testing.T) {",
                        "    pane := NewSplitRight()",
                        "    assert.Equal(t, 3, pane.Count())",
                        "}",
                      ]}
                    />
                  </div>
                </div>
              )}
            </div>
          </div>
        </div>
      </div>

      {/* 4 Crisp Capability Highlights */}
      <div className="mt-6 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {data.highlights.map((item) => (
          <div key={item.title} className="rounded-xl border border-border/70 bg-card p-4">
            <div className="text-sm font-semibold text-foreground">{item.title}</div>
            <p className="mt-1.5 text-xs leading-relaxed text-muted-foreground">
              {item.desc}
            </p>
          </div>
        ))}
      </div>
    </SectionFrame>
  );
}
