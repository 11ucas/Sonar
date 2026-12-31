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
} from "./engineering-frame";

type StageId = HeroCopy["stageTabs"][number]["id"];
type QuickPrefix = "/" | "#" | "?" | "@all" | "$";

const WORKSPACE_FILES = [
  {
    name: "README.md",
    type: "Markdown",
    size: "4.2 KB",
    tag: "3-STATE NATIVE",
    heading: "Sonar 1.0",
    lines: [
      "Go + MyGo native GPU workspace — zero Electron.",
      "Unified access across local, SSH, SMB, WebDAV & S3.",
      "Native OS Mount + audited MCP gateway for AI tools.",
    ],
    badges: ["PREVIEW", "WYSIWYG", "SOURCE"],
  },
  {
    name: "release-plan.pdf",
    type: "PDF",
    size: "1.8 MB",
    tag: "PDFIUM WASM",
    heading: "v1.0 Release Architecture",
    lines: [
      "Streamed HTTP Range 206 · page 1 / 12 rendered directly.",
      "Unembedded CJK fonts, outline, full-text search & copy.",
      "Warm cache open ~0.4 s · dark invert · encrypted PDF.",
    ],
    badges: ["RANGE STREAM", "CJK FONTS", "SEARCH"],
  },
  {
    name: "metrics.xlsx",
    type: "Excel",
    size: "96 KB",
    tag: "VIRTUAL GRID",
    heading: "Cross-Platform Hotpath Baseline",
    lines: [
      "macOS arm64   · 10k dir 20 ms · 200k search 9.6 ms",
      "Ubuntu arm64  · 10k dir 18 ms · 200k search 9.6 ms",
      "Windows arm64 · 10k dir 17 ms · 200k search 9.6 ms",
    ],
    badges: ["MULTI-SHEET", "SORT / FILTER", "TSV COPY"],
  },
  {
    name: "hero.png",
    type: "Image",
    size: "2.1 MB",
    tag: "NATIVE EDITOR",
    heading: "3200 × 2000 · sRGB · ICC Preserved",
    lines: [
      "Two-stage clarity preview with zoom, pan and 1:1 fit.",
      "Standalone native editor: rotate, flip, crop, resize.",
      "Format convert, compress, undo / redo & Save As.",
    ],
    badges: ["EXIF / ICC", "CROP / RESIZE", "ZERO WEBVIEW"],
  },
];

const QUICK_PREFIXES: Array<{
  prefix: QuickPrefix;
  labelZh: string;
  labelEn: string;
  items: Array<{ title: string; path: string; badge: string }>;
}> = [
  {
    prefix: "/",
    labelZh: "/ 目录",
    labelEn: "/ Folders",
    items: [
      { title: "release-v1.0", path: "~/Projects/Sonar", badge: "LOCAL" },
      { title: "deployments", path: "prod-eu-1:/srv/app", badge: "SSH" },
      { title: "brand-assets", path: "media-2026:/2026", badge: "S3" },
    ],
  },
  {
    prefix: "#",
    labelZh: "# 标签",
    labelEn: "# Tags",
    items: [
      { title: "Q4-Spec.pdf", path: "~/Documents · Release", badge: "RED TAG" },
      { title: "design-kit.fig", path: "~/Design · Ready", badge: "BLUE TAG" },
      { title: "invoice-12.xlsx", path: "~/Finance · Reviewed", badge: "GREEN TAG" },
    ],
  },
  {
    prefix: "?",
    labelZh: "? 正文 / 语义",
    labelEn: "? Content",
    items: [
      { title: "mount.md", path: "copy-on-write staging commits before unmount", badge: "SEMANTIC" },
      { title: "policy.go", path: "denylist blocks sensitive paths before allowlist", badge: "KEYWORD" },
      { title: "perf-gate.md", path: "cold start ~180 ms · idle RSS ~137 MiB", badge: "KEYWORD" },
    ],
  },
  {
    prefix: "@all",
    labelZh: "@all 跨设备",
    labelEn: "@all Hosts",
    items: [
      { title: "nginx.conf", path: "prod-eu-1:/etc/nginx", badge: "SSH" },
      { title: "backup-2026.tar.gz", path: "studio-nas:/backups", badge: "SMB 3" },
      { title: "DCIM/IMG_4821.jpg", path: "Pixel 9:/Photos", badge: "CONNECT" },
    ],
  },
  {
    prefix: "$",
    labelZh: "$ 命令",
    labelEn: "$ Command",
    items: [
      { title: "git status -sb", path: "local:~/Projects/Sonar", badge: "POLICY OK" },
      { title: "systemctl status app", path: "prod-eu-1:/srv/app", badge: "SSH EXEC" },
      { title: "make test", path: "local:~/Projects/Sonar", badge: "SAVED TOOL" },
    ],
  },
];

function WorkspaceCanvas({ copy }: { copy: HeroCopy }) {
  const [hostIdx, setHostIdx] = useState(1);
  const [fileIdx, setFileIdx] = useState(0);
  const hosts = ["~/Projects", "prod-eu-1", "media-2026", "studio-nas"];
  const selectedFile = WORKSPACE_FILES[fileIdx] ?? WORKSPACE_FILES[0];

  return (
    <div className="grid min-h-[360px] grid-cols-1 md:grid-cols-[164px_minmax(0,1fr)_minmax(0,0.95fr)]">
      <FrameSidebar
        title={copy.stageUi.locations}
        items={hosts}
        active={hostIdx}
        onSelect={setHostIdx}
        className="hidden md:block"
      />
      <div className="min-w-0 border-b border-white/[0.08] md:border-b-0 md:border-r">
        <div className="flex h-9 items-center justify-between border-b border-white/[0.07] px-3.5 font-mono text-[10px] text-zinc-400">
          <span className="truncate">{hosts[hostIdx]}</span>
          <FrameStatus tone="muted">{hostIdx === 0 ? "LOCAL" : hostIdx === 1 ? "SSH" : hostIdx === 2 ? "AWS S3" : "SMB 3"}</FrameStatus>
        </div>
        <FrameFileTable files={WORKSPACE_FILES} active={fileIdx} onSelect={setFileIdx} />
      </div>
      <div className="flex min-w-0 flex-col justify-between p-5">
        <div>
          <div className="flex items-center justify-between gap-2">
            <span className="font-mono text-[10px] text-zinc-500">{selectedFile.name}</span>
            <FrameStatus>{selectedFile.tag}</FrameStatus>
          </div>
          <div className="mt-4 text-lg font-semibold tracking-[-0.03em] text-zinc-100">
            {selectedFile.heading}
          </div>
          <div className="mt-3 space-y-2">
            {selectedFile.lines.map((line) => (
              <p key={line} className="font-mono text-[11px] leading-5 text-zinc-400">
                {line}
              </p>
            ))}
          </div>
        </div>
        <div className="mt-6 flex flex-wrap gap-1.5 border-t border-white/[0.07] pt-3.5">
          {selectedFile.badges.map((badge) => (
            <FrameStatus key={badge} tone="muted">
              {badge}
            </FrameStatus>
          ))}
        </div>
      </div>
    </div>
  );
}

function MountCanvas({ copy }: { copy: HeroCopy }) {
  const volumes = [
    { name: "/Volumes/s3-media", source: "AWS S3 · media-2026", mode: "READ / WRITE", quota: "18 MiB / 1 GiB", backend: "FSKit" },
    { name: "/Volumes/studio-mac", source: "Sonar Connect · LAN mTLS", mode: "READ / WRITE", quota: "0 B / 1 GiB", backend: "FSKit" },
    { name: "/mnt/r2-assets", source: "Cloudflare R2 · static-cdn", mode: "READ ONLY", quota: "cached", backend: "FUSE3" },
  ];
  return (
    <div className="min-h-[360px] p-5 sm:p-6">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-white/[0.08] pb-4">
        <div>
          <div className="text-sm font-medium text-zinc-100">{copy.stageUi.mountTitle}</div>
          <p className="mt-1 text-xs text-zinc-400">{copy.stageUi.mountHint}</p>
        </div>
        <FrameStatus tone="bright">EXPLICIT CONFLICT GUARD</FrameStatus>
      </div>
      <div className="mt-5 divide-y divide-white/[0.07] rounded-lg border border-white/[0.08] bg-white/[0.015]">
        {volumes.map((vol) => (
          <div
            key={vol.name}
            className="grid gap-3 px-4 py-3.5 font-mono text-[11px] sm:grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)_auto]"
          >
            <div className="min-w-0">
              <div className="truncate text-zinc-100">{vol.name}</div>
              <div className="mt-0.5 truncate text-[10px] text-zinc-500">{vol.source}</div>
            </div>
            <div className="flex items-center gap-2 text-[10px] text-zinc-400">
              <span>{vol.backend}</span>
              <span className="text-zinc-600">·</span>
              <span>{vol.quota}</span>
            </div>
            <div className="flex items-center sm:justify-end">
              <FrameStatus tone={vol.mode === "READ ONLY" ? "muted" : "neutral"}>
                {vol.mode}
              </FrameStatus>
            </div>
          </div>
        ))}
      </div>
      <div className="mt-5 grid gap-3 sm:grid-cols-3">
        {[
          ["WRITE PATH", "Copy-on-write staging"],
          ["CONFLICT", "ETag / mtime fail-closed"],
          ["PLATFORMS", "FSKit · WinFsp · FUSE3"],
        ].map(([label, value]) => (
          <div key={label} className="rounded-lg border border-white/[0.07] bg-white/[0.02] px-3.5 py-3">
            <div className="font-mono text-[9px] uppercase tracking-[0.12em] text-zinc-500">{label}</div>
            <div className="mt-1.5 font-mono text-xs text-zinc-200">{value}</div>
          </div>
        ))}
      </div>
    </div>
  );
}

function McpCanvas({ copy }: { copy: HeroCopy }) {
  const rows = [
    { result: "ALLOW" as const, tool: "sonar_list_hosts", target: "7 authorized", meta: "local · s3 · ssh" },
    { result: "ALLOW" as const, tool: "sonar_read_file", target: "~/Documents/spec.md", meta: "8 KiB · 14 ms" },
    { result: "DENY" as const, tool: "sonar_read_file", target: "~/.ssh/id_ed25519", meta: "sensitive_path_blocked" },
    { result: "ALLOW" as const, tool: "sonar_space_stage", target: "s3-media:/drafts/v1.pdf", meta: "reference only" },
  ];
  return (
    <div className="grid min-h-[360px] grid-cols-1 md:grid-cols-[240px_minmax(0,1fr)]">
      <div className="border-b border-white/[0.08] bg-white/[0.015] p-5 md:border-b-0 md:border-r">
        <div className="font-mono text-[10px] uppercase tracking-[0.12em] text-zinc-500">Policy</div>
        <div className="mt-3 space-y-2 font-mono text-[11px]">
          {[
            ["MODE", "read_only"],
            ["IPC", "0600 socket"],
            ["ALLOW", "~/Documents"],
            ["ALLOW", "s3-media:/drafts"],
            ["DENY", "~/.ssh · .env"],
          ].map(([k, v]) => (
            <div key={`${k}-${v}`} className="flex items-center justify-between gap-2 rounded-md border border-white/[0.07] px-2.5 py-2">
              <span className="text-zinc-500">{k}</span>
              <span className={k === "DENY" ? "text-red-200" : "text-zinc-200"}>{v}</span>
            </div>
          ))}
        </div>
      </div>
      <div className="min-w-0 p-5">
        <div className="flex items-center justify-between gap-2">
          <span className="font-mono text-[10px] uppercase tracking-[0.12em] text-zinc-500">
            {copy.stageUi.mcpTitle}
          </span>
          <FrameStatus>LOCAL ONLY</FrameStatus>
        </div>
        <div className="mt-4 divide-y divide-white/[0.07] rounded-lg border border-white/[0.08]">
          {rows.map((row) => (
            <div
              key={`${row.tool}-${row.target}`}
              className="grid grid-cols-[62px_minmax(0,1fr)_auto] items-center gap-3 px-3.5 py-3 font-mono text-[11px]"
            >
              <FrameStatus tone={row.result === "DENY" ? "deny" : "muted"} className="justify-center">
                {row.result}
              </FrameStatus>
              <div className="min-w-0">
                <div className="truncate text-zinc-200">{row.tool}</div>
                <div className="mt-0.5 truncate text-[10px] text-zinc-500">{row.target}</div>
              </div>
              <span className="hidden text-[10px] text-zinc-500 sm:inline">{row.meta}</span>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

function QuickJumpCanvas({ copy, lang }: { copy: HeroCopy; lang: "zh" | "en" }) {
  const [prefix, setPrefix] = useState<QuickPrefix>("/");
  const active = QUICK_PREFIXES.find((item) => item.prefix === prefix) ?? QUICK_PREFIXES[0];

  return (
    <div className="min-h-[360px] p-5 sm:p-6">
      <div className="mx-auto max-w-2xl">
        <div className="flex items-center justify-between gap-3 rounded-lg border border-white/[0.12] bg-white/[0.03] px-4 py-3 font-mono text-xs text-zinc-300">
          <span className="flex items-center gap-2">
            <span className="text-zinc-100">{prefix}</span>
            <span className="text-zinc-500">{copy.stageUi.quickJumpPlaceholder}</span>
          </span>
          <span className="shrink-0 rounded border border-white/15 px-1.5 py-0.5 text-[10px] text-zinc-400">
            ⌘K
          </span>
        </div>

        <div className="mt-3 flex flex-wrap items-center gap-1.5">
          {QUICK_PREFIXES.map((item) => (
            <button
              key={item.prefix}
              type="button"
              onClick={() => setPrefix(item.prefix)}
              aria-pressed={prefix === item.prefix}
              className={cn(
                "rounded-full border px-3 py-1 font-mono text-[10px] transition-colors",
                prefix === item.prefix
                  ? "border-white bg-white text-black"
                  : "border-white/12 text-zinc-400 hover:border-white/30 hover:text-zinc-100",
              )}
            >
              {lang === "zh" ? item.labelZh : item.labelEn}
            </button>
          ))}
          <span className="ml-auto hidden font-mono text-[10px] text-zinc-500 sm:inline">
            {copy.stageUi.quickJumpHint}
          </span>
        </div>

        <div className="mt-4 divide-y divide-white/[0.07] rounded-lg border border-white/[0.08] bg-white/[0.015]">
          {active.items.map((row, index) => (
            <div
              key={row.title}
              className={cn(
                "flex items-center justify-between gap-4 px-4 py-3.5 font-mono text-xs",
                index === 0 ? "bg-white/[0.06] text-zinc-100" : "text-zinc-400",
              )}
            >
              <div className="min-w-0">
                <div className="truncate font-medium">{row.title}</div>
                <div className="mt-0.5 truncate text-[10px] text-zinc-500">{row.path}</div>
              </div>
              <FrameStatus tone={index === 0 ? "neutral" : "muted"}>{row.badge}</FrameStatus>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

export function HeroStage() {
  const { lang } = useSite();
  const copy = homeCopyByLang[lang].hero;
  const [active, setActive] = useState<StageId>("workspace");

  const titles: Record<StageId, string> = {
    workspace: "Sonar — prod-eu-1",
    mount: "Sonar — Native OS Mount",
    mcp: "Sonar — AI Gateway (MCP)",
    quickjump: "Sonar — Quick Jump (⌘K)",
  };

  return (
    <div>
      <div className="mb-4 flex flex-wrap items-center justify-center gap-1.5" role="tablist">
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
                "rounded-full border px-4 py-1.5 text-xs font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                selected
                  ? "border-foreground bg-foreground text-background"
                  : "border-border/80 bg-card/50 text-muted-foreground hover:border-foreground/40 hover:text-foreground",
              )}
            >
              {tab.label}
            </button>
          );
        })}
      </div>

      <EngineeringFrame
        slot={`hero-${active}`}
        title={titles[active]}
        meta="GO + MYGO · NATIVE GPU"
      >
        <div role="tabpanel">
          {active === "workspace" && <WorkspaceCanvas copy={copy} />}
          {active === "mount" && <MountCanvas copy={copy} />}
          {active === "mcp" && <McpCanvas copy={copy} />}
          {active === "quickjump" && <QuickJumpCanvas copy={copy} lang={lang} />}
        </div>
      </EngineeringFrame>
    </div>
  );
}
