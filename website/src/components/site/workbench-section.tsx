"use client";

import { useState } from "react";
import Link from "next/link";
import { ArrowRight, ArrowUpRight } from "lucide-react";
import { homeCopyByLang, type WorkbenchStageId } from "@/lib/home";
import { PERF_DOCS_URL } from "@/lib/site";
import { assetPath, cn } from "@/lib/utils";
import { MonoTag, SectionFrame, SectionHeader } from "./architectural";
import { EngineeringFrame, FrameStatus } from "./engineering-frame";
import { useSite } from "./site-provider";

type SplitMode = "dual" | "quad" | "preview";

function stageTone(badge: "1.0 NEW" | "1.0 REBUILT" | "CORE") {
  if (badge === "1.0 NEW") return "inverse" as const;
  if (badge === "1.0 REBUILT") return "default" as const;
  return "muted" as const;
}

function SplitsCanvas({ mode }: { mode: SplitMode }) {
  const panes =
    mode === "quad"
      ? [
          { host: "LOCAL", path: "~/Projects/Sonar", items: ["cmd/", "internal/", "README.md"] },
          { host: "SSH", path: "prod-eu-1:/srv/app", items: ["docker-compose.yml", "nginx.conf", "logs/"] },
          { host: "AWS S3", path: "media-2026:/release", items: ["hero.png", "demo.mp4", "notes.pdf"] },
          { host: "SMB 3", path: "studio-nas:/archive", items: ["2026-Q4/", "backups/", "checksums.txt"] },
        ]
      : mode === "preview"
        ? [
            { host: "SSH", path: "prod-eu-1:/srv/app", items: ["release-plan.md", "metrics.xlsx", "config.toml"] },
          ]
        : [
            { host: "LOCAL", path: "~/Projects/Sonar", items: ["README.md", "VERSION", "docs/", "website/"] },
            { host: "AWS S3", path: "media-2026:/release", items: ["hero.png", "v1.0.dmg", "checksums.txt", "notes.pdf"] },
          ];

  if (mode === "preview") {
    return (
      <div className="grid min-h-[290px] grid-cols-1 divide-y divide-white/[0.08] sm:grid-cols-2 sm:divide-x sm:divide-y-0">
        <div className="p-4">
          <div className="flex items-center justify-between font-mono text-[10px] text-zinc-400">
            <span>{panes[0].path}</span>
            <FrameStatus tone="muted">{panes[0].host}</FrameStatus>
          </div>
          <div className="mt-3 space-y-1 font-mono text-[11px]">
            {panes[0].items.map((item, idx) => (
              <div
                key={item}
                className={cn(
                  "rounded-md px-2.5 py-2",
                  idx === 0 ? "bg-white/[0.09] text-zinc-100" : "text-zinc-500",
                )}
              >
                {item}
              </div>
            ))}
          </div>
        </div>
        <div className="flex flex-col justify-between bg-white/[0.015] p-5">
          <div>
            <div className="flex items-center justify-between font-mono text-[10px] text-zinc-500">
              <span>release-plan.md</span>
              <FrameStatus>SPLIT PREVIEW</FrameStatus>
            </div>
            <div className="mt-4 text-lg font-semibold text-zinc-100">Sonar 1.0 Release</div>
            <p className="mt-2 text-xs leading-6 text-zinc-400">
              Side-by-side preview updates live as you navigate files across local or remote panes.
            </p>
          </div>
          <div className="mt-4 border-t border-white/[0.07] pt-3 font-mono text-[10px] text-zinc-500">
            Right / Bottom split · Native GPU
          </div>
        </div>
      </div>
    );
  }

  return (
    <div
      className={cn(
        "grid min-h-[290px] divide-white/[0.08]",
        mode === "quad" ? "grid-cols-2 grid-rows-2" : "grid-cols-1 divide-y sm:grid-cols-2 sm:divide-x sm:divide-y-0",
      )}
    >
      {panes.map((pane, idx) => (
        <div
          key={pane.path}
          className={cn(
            "p-4",
            mode === "quad" && idx < 2 && "border-b border-white/[0.08]",
            mode === "quad" && idx % 2 === 0 && "border-r border-white/[0.08]",
          )}
        >
          <div className="flex items-center justify-between gap-2 font-mono text-[10px] text-zinc-400">
            <span className="truncate">{pane.path}</span>
            <FrameStatus tone="muted">{pane.host}</FrameStatus>
          </div>
          <div className="mt-2.5 space-y-1 font-mono text-[11px]">
            {pane.items.map((item, i) => (
              <div
                key={item}
                className={cn(
                  "truncate rounded px-2 py-1",
                  idx === 0 && i === 0 ? "bg-white/[0.09] text-zinc-100" : "text-zinc-500",
                )}
              >
                {item}
              </div>
            ))}
          </div>
        </div>
      ))}
    </div>
  );
}

function CommandCanvas() {
  const lines = [
    { text: "$ git status -sb && systemctl is-active sonar-api", tone: "cmd" },
    { text: "## release/v1.0...origin/release/v1.0", tone: "normal" },
    { text: "active", tone: "ok" },
    { text: "exit 0 · 118 ms · audited to operation_logs", tone: "muted" },
  ];
  return (
    <div className="min-h-[290px] p-5 font-mono text-xs">
      <div className="flex flex-wrap items-center gap-1.5 border-b border-white/[0.08] pb-3.5 text-[10px]">
        <FrameStatus tone="bright">READ-ONLY TAB</FrameStatus>
        <FrameStatus tone="muted">SSH EXEC</FrameStatus>
        <FrameStatus tone="muted">SAVED ACTION</FrameStatus>
      </div>
      <div className="mt-4 space-y-2.5 leading-6">
        {lines.map((line) => (
          <div
            key={line.text}
            className={cn(
              line.tone === "cmd" && "text-zinc-100",
              line.tone === "ok" && "text-emerald-300",
              line.tone === "normal" && "text-zinc-300",
              line.tone === "muted" && "border-t border-white/[0.07] pt-3 text-[10px] text-zinc-500",
            )}
          >
            {line.text}
          </div>
        ))}
      </div>
    </div>
  );
}

function WorkspacesCanvas() {
  const members = [
    { name: "docs/releases/v1.0.0.md", host: "LOCAL", status: "READY" },
    { name: "/srv/app/deploy.yaml", host: "prod-eu-1 · SSH", status: "CONNECTED" },
    { name: "/2026/brand-assets/", host: "media-2026 · S3", status: "READY" },
    { name: "/exports/final-cut.mov", host: "studio-nas · SMB", status: "AUTO-RECONNECT" },
  ];
  return (
    <div className="min-h-[290px] divide-y divide-white/[0.07]">
      {members.map((item, idx) => (
        <div
          key={item.name}
          className={cn(
            "flex items-center justify-between gap-3 px-5 py-4 font-mono text-[11px]",
            idx === 0 ? "bg-white/[0.05] text-zinc-100" : "text-zinc-300",
          )}
        >
          <div className="min-w-0">
            <div className="truncate">{item.name}</div>
            <div className="mt-0.5 text-[10px] text-zinc-500">{item.host}</div>
          </div>
          <FrameStatus tone={idx === 3 ? "muted" : "neutral"}>{item.status}</FrameStatus>
        </div>
      ))}
    </div>
  );
}

function StagingCanvas() {
  const staged = [
    { name: "spec-v1.pdf", from: "LOCAL" },
    { name: "nginx.conf", from: "SSH" },
    { name: "hero.png", from: "AWS S3" },
    { name: "metrics.xlsx", from: "SMB 3" },
  ];
  return (
    <div className="flex min-h-[290px] flex-col justify-between">
      <div className="space-y-1 p-4 font-mono text-[11px] text-zinc-400">
        <div className="px-2 pb-1 text-[10px] text-zinc-500">~/Delivery / 2026-12</div>
        {["01-assets/", "02-docs/", "release-notes.md"].map((entry, idx) => (
          <div
            key={entry}
            className={cn("rounded px-2 py-1.5", idx === 0 ? "bg-white/[0.06] text-zinc-200" : "")}
          >
            {entry}
          </div>
        ))}
      </div>
      <div className="border-t border-white/[0.1] bg-white/[0.03] p-4">
        <div className="flex items-center justify-between font-mono text-[10px] text-zinc-400">
          <span>STAGING AREA · 4 ITEMS</span>
          <span className="text-zinc-500">DRAG OUT TO MOVE · RETURN UNTOUCHED</span>
        </div>
        <div className="mt-3 grid grid-cols-2 gap-2 sm:grid-cols-4">
          {staged.map((item) => (
            <div
              key={item.name}
              className="rounded-lg border border-white/[0.1] bg-black/40 px-2.5 py-2 font-mono"
            >
              <div className="truncate text-[10px] text-zinc-200">{item.name}</div>
              <div className="mt-1 text-[9px] text-zinc-500">{item.from}</div>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

function DevModeCanvas() {
  return (
    <div className="grid min-h-[290px] grid-cols-1 divide-y divide-white/[0.08] sm:grid-cols-[minmax(0,1fr)_210px] sm:divide-x sm:divide-y-0">
      <div className="p-4 font-mono text-[11px]">
        <div className="text-[10px] text-zinc-500">TREE · release/v1.0</div>
        <div className="mt-3 space-y-1.5 text-zinc-400">
          <div>▾ internal/</div>
          <div className="pl-4 text-zinc-200">▸ mountfs/</div>
          <div className="pl-4 text-zinc-200">▸ mcp/</div>
          <div className="pl-4">▸ provider/</div>
          <div>▾ website/</div>
          <div className="pl-4 rounded bg-white/[0.07] py-0.5 text-zinc-100">src/lib/home.ts</div>
        </div>
      </div>
      <div className="bg-white/[0.015] p-4 font-mono text-[10px]">
        <div className="text-zinc-500">DEV SIDEBAR</div>
        <div className="mt-3 space-y-3">
          <div>
            <div className="text-zinc-500">BRANCH / WORKTREE</div>
            <div className="mt-1 text-zinc-200">release/v1.0 · clean</div>
          </div>
          <div>
            <div className="text-zinc-500">CHANGES</div>
            <div className="mt-1 text-emerald-300">+349  -120  4 files</div>
          </div>
          <div>
            <div className="text-zinc-500">PULL REQUESTS</div>
            <div className="mt-1 text-zinc-300">#576 · pr-gate</div>
          </div>
        </div>
      </div>
    </div>
  );
}

function RollbackCanvas() {
  const ops = [
    { op: "MOVE", detail: "12 files → s3-media:/2026", time: "2m ago", status: "UNDOABLE" },
    { op: "SYNC", detail: "~/Docs → prod-eu-1 (SHA-256)", time: "18m ago", status: "VERIFIED" },
    { op: "DELETE", detail: "old-export.zip → Trash", time: "Yesterday", status: "RESTORE" },
  ];
  return (
    <div className="min-h-[290px] divide-y divide-white/[0.07]">
      {ops.map((row, idx) => (
        <div
          key={row.detail}
          className={cn(
            "flex items-center justify-between gap-3 px-5 py-4 font-mono text-[11px]",
            idx === 0 ? "bg-white/[0.05]" : "",
          )}
        >
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <span className="text-zinc-100">{row.op}</span>
              <span className="text-[10px] text-zinc-500">{row.time}</span>
            </div>
            <div className="mt-1 truncate text-[11px] text-zinc-400">{row.detail}</div>
          </div>
          <FrameStatus tone={idx === 0 ? "bright" : "muted"}>{row.status}</FrameStatus>
        </div>
      ))}
    </div>
  );
}

export function WorkbenchSection() {
  const { lang } = useSite();
  const copy = homeCopyByLang[lang].workbench;
  const [activeId, setActiveId] = useState<WorkbenchStageId>("splits");
  const [splitMode, setSplitMode] = useState<SplitMode>("dual");
  const active = copy.tabs.find((tab) => tab.id === activeId) ?? copy.tabs[0];

  const splitToggle =
    active.id === "splits" ? (
      <div className="flex items-center gap-1" role="group" aria-label="Split layout">
        {copy.splitModes.map((mode) => (
          <button
            key={mode.id}
            type="button"
            aria-pressed={splitMode === mode.id}
            onClick={() => setSplitMode(mode.id)}
            className={cn(
              "rounded-full px-2.5 py-0.5 font-mono text-[10px] transition-colors",
              splitMode === mode.id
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
    <SectionFrame id="workbench">
      <SectionHeader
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
          <MonoTag tone={stageTone(active.badge)}>{active.badge}</MonoTag>
          <h3 className="mt-4 text-balance text-2xl font-semibold leading-[1.24] tracking-[-0.025em] text-foreground sm:text-3xl sm:leading-[1.22]">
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
            slot={`workbench-${active.id}`}
            title={active.canvasTitle}
            meta={active.canvasMeta}
            headerRight={splitToggle}
          >
            {active.id === "splits" && <SplitsCanvas mode={splitMode} />}
            {active.id === "command" && <CommandCanvas />}
            {active.id === "workspaces" && <WorkspacesCanvas />}
            {active.id === "staging" && <StagingCanvas />}
            {active.id === "devmode" && <DevModeCanvas />}
            {active.id === "rollback" && <RollbackCanvas />}
          </EngineeringFrame>
        </div>
      </div>

      <div className="mt-12 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {copy.extras.map((item) => (
          <Link
            key={item.title}
            href={assetPath(item.href)}
            className="group flex flex-col rounded-xl border border-border/60 bg-card/40 p-5 transition-colors hover:border-foreground/30 hover:bg-card/80"
          >
            <div className="flex items-center justify-between gap-2">
              <MonoTag tone={stageTone(item.badge)}>{item.badge}</MonoTag>
              <ArrowUpRight className="h-4 w-4 text-muted-foreground/70 transition-transform group-hover:-translate-y-0.5 group-hover:translate-x-0.5 group-hover:text-foreground" />
            </div>
            <h3 className="mt-4 text-[15px] font-semibold tracking-[-0.02em] text-foreground">
              {item.title}
            </h3>
            <p className="mt-2 text-xs leading-6 text-muted-foreground">{item.description}</p>
          </Link>
        ))}
      </div>

      <div id="native" className="mt-20 scroll-mt-24 border-t border-border/50 pt-16">
        <div className="flex flex-col gap-4 md:flex-row md:items-end md:justify-between">
          <div>
            <h3 className="text-2xl font-semibold leading-[1.24] tracking-[-0.025em] text-foreground sm:text-3xl sm:leading-[1.22]">
              {copy.perfTitle}
            </h3>
            <p className="mt-2 max-w-2xl text-sm leading-6 text-muted-foreground">
              {copy.perfSubtitle}
            </p>
          </div>
          <a
            href={PERF_DOCS_URL}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex shrink-0 items-center gap-1.5 text-sm font-medium text-foreground transition-opacity hover:opacity-80"
          >
            <span>{copy.perfCta}</span>
            <ArrowRight className="h-3.5 w-3.5" />
          </a>
        </div>

        <div className="mt-8 overflow-hidden rounded-xl border border-border/60 bg-card/40">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[600px] border-collapse text-left">
              <thead>
                <tr className="border-b border-border/60 bg-muted/20">
                  <th
                    scope="col"
                    className="px-5 py-3.5 font-mono text-[10px] font-normal uppercase tracking-[0.12em] text-muted-foreground"
                  >
                    Metric
                  </th>
                  {copy.perfColumns.map((column) => (
                    <th
                      key={column}
                      scope="col"
                      className="px-5 py-3.5 text-right font-mono text-[10px] font-normal uppercase tracking-[0.1em] text-muted-foreground"
                    >
                      {column}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody className="divide-y divide-border/50">
                {copy.perfRows.map((row) => (
                  <tr key={row.metric}>
                    <th scope="row" className="px-5 py-3.5 text-sm font-normal text-foreground">
                      {row.metric}
                    </th>
                    <td className="px-5 py-3.5 text-right font-mono text-xs text-foreground/90">
                      {row.macos}
                    </td>
                    <td className="px-5 py-3.5 text-right font-mono text-xs text-foreground/90">
                      {row.linux}
                    </td>
                    <td className="px-5 py-3.5 text-right font-mono text-xs text-foreground/90">
                      {row.windows}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border/60 bg-muted/15 px-5 py-3 font-mono text-[10px] text-muted-foreground">
            <span>{copy.perfEnvironment}</span>
            <Link
              href={assetPath("/features/")}
              className="inline-flex items-center gap-1.5 text-foreground transition-opacity hover:opacity-80"
            >
              <span>{copy.manualCta}</span>
              <ArrowRight className="h-3 w-3" />
            </Link>
          </div>
        </div>
      </div>
    </SectionFrame>
  );
}
