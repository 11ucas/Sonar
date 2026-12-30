"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { Search } from "lucide-react";
import { GITHUB_URL, RELEASES_URL } from "@/lib/site";
import { assetPath, cn, copyText } from "@/lib/utils";
import { useSite } from "./site-provider";

type PaletteGroup = "jump" | "action";

interface PaletteItem {
  id: string;
  group: PaletteGroup;
  label: string;
  hint: string;
  keywords: string;
  run: () => void;
}

export function QuickJump() {
  const { t, paletteOpen, openPalette, closePalette, toggleLang, toggleTheme } = useSite();
  const [query, setQuery] = useState("");
  const [index, setIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);

  const items = useMemo<PaletteItem[]>(() => {
    const findCommand = (id: string) =>
      t.hero.installTabs.find((tab) => tab.id === id)?.command ?? "";
    const home = assetPath("/");
    const go = (href: string) => () => window.location.assign(href);
    return [
      {
        id: "jump-access",
        group: "jump",
        label: t.nav.access,
        hint: "/#access",
        keywords: "access devices storage connect 接入 设备 存储",
        run: go(`${home}#access`),
      },
      {
        id: "jump-mount",
        group: "jump",
        label: t.nav.mount,
        hint: "/#mount",
        keywords: "mount native disk fskit winfsp fuse3 挂载",
        run: go(`${home}#mount`),
      },
      {
        id: "jump-mcp",
        group: "jump",
        label: t.nav.mcp,
        hint: "/#mcp",
        keywords: "mcp ai gateway agent claude codex cursor",
        run: go(`${home}#mcp`),
      },
      {
        id: "jump-preview",
        group: "jump",
        label: t.nav.preview,
        hint: "/#preview",
        keywords: "preview markdown pdf excel native 原生预览 编辑",
        run: go(`${home}#preview`),
      },
      {
        id: "jump-workbench",
        group: "jump",
        label: t.nav.workbench,
        hint: "/#workbench",
        keywords: "workbench workspace staging quick jump rollback sync 工作台",
        run: go(`${home}#workbench`),
      },
      {
        id: "jump-native",
        group: "jump",
        label: t.nav.native,
        hint: "/#native",
        keywords: "native performance gpu benchmark 性能 基准",
        run: go(`${home}#native`),
      },
      {
        id: "jump-install",
        group: "jump",
        label: t.nav.downloadCta,
        hint: "/#install",
        keywords: "download install macos windows linux android 下载 安装",
        run: go(`${home}#install`),
      },
      {
        id: "jump-all-features",
        group: "jump",
        label: t.nav.allFeatures,
        hint: "/features/",
        keywords: "all features manual list 全部功能 手册",
        run: go(assetPath("/features/")),
      },
      {
        id: "jump-mcp-page",
        group: "jump",
        label: t.nav.mcpManual,
        hint: "/mcp/",
        keywords: "mcp setup security audit manual 网关 手册",
        run: go(assetPath("/mcp/")),
      },
      {
        id: "act-copy-mac",
        group: "action",
        label: t.palette.actions.copyMac,
        hint: "curl | bash",
        keywords: "copy macos install curl command",
        run: () => void copyText(findCommand("macos")),
      },
      {
        id: "act-copy-windows",
        group: "action",
        label: t.palette.actions.copyWindows,
        hint: "setup.exe",
        keywords: "copy windows installer setup",
        run: () => void copyText(findCommand("windows")),
      },
      {
        id: "act-copy-linux",
        group: "action",
        label: t.palette.actions.copyLinux,
        hint: "install.sh",
        keywords: "copy linux install command",
        run: () => void copyText(findCommand("linux")),
      },
      {
        id: "act-lang",
        group: "action",
        label: t.palette.actions.toggleLang,
        hint: "EN / 中文",
        keywords: "language english chinese 切换语言",
        run: toggleLang,
      },
      {
        id: "act-theme",
        group: "action",
        label: t.palette.actions.toggleTheme,
        hint: "Light / Dark",
        keywords: "theme dark light appearance 主题",
        run: toggleTheme,
      },
      {
        id: "act-github",
        group: "action",
        label: t.palette.actions.openGithub,
        hint: "github.com",
        keywords: "github repo source code",
        run: () => window.open(GITHUB_URL, "_blank", "noopener,noreferrer"),
      },
      {
        id: "act-releases",
        group: "action",
        label: t.palette.actions.openReleases,
        hint: "Releases",
        keywords: "releases download",
        run: () => window.open(RELEASES_URL, "_blank", "noopener,noreferrer"),
      },
    ];
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [t, toggleLang, toggleTheme]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return items;
    return items.filter(
      (item) =>
        item.label.toLowerCase().includes(q) ||
        item.hint.toLowerCase().includes(q) ||
        item.keywords.toLowerCase().includes(q),
    );
  }, [items, query]);

  useEffect(() => {
    if (!paletteOpen) return;
    setQuery("");
    setIndex(0);
    const frame = window.requestAnimationFrame(() => inputRef.current?.focus());
    return () => window.cancelAnimationFrame(frame);
  }, [paletteOpen]);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        if (paletteOpen) closePalette();
        else openPalette();
        return;
      }
      if (!paletteOpen) return;
      if (event.key === "Escape") {
        event.preventDefault();
        closePalette();
      } else if (event.key === "ArrowDown") {
        event.preventDefault();
        setIndex((current) => (filtered.length ? (current + 1) % filtered.length : 0));
      } else if (event.key === "ArrowUp") {
        event.preventDefault();
        setIndex((current) => (filtered.length ? (current - 1 + filtered.length) % filtered.length : 0));
      } else if (event.key === "Enter") {
        event.preventDefault();
        const target = filtered[index];
        if (target) {
          closePalette();
          target.run();
        }
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [paletteOpen, filtered, index, closePalette, openPalette]);

  if (!paletteOpen) return null;

  let cursor = 0;
  const renderGroup = (title: string, itemsInGroup: PaletteItem[]) => {
    if (itemsInGroup.length === 0) return null;
    return (
      <div className="mb-1">
        <div className="px-2 py-1.5 text-[10px] font-semibold uppercase tracking-wide text-muted-foreground">
          {title}
        </div>
        {itemsInGroup.map((item) => {
          const itemIndex = cursor++;
          const active = itemIndex === Math.min(index, Math.max(filtered.length - 1, 0));
          return (
            <button
              key={item.id}
              type="button"
              onMouseEnter={() => setIndex(itemIndex)}
              onClick={() => {
                closePalette();
                item.run();
              }}
              className={cn(
                "flex w-full items-center justify-between gap-4 rounded-md px-2.5 py-2 text-left text-sm transition-colors",
                active ? "bg-accent text-accent-foreground" : "text-foreground hover:bg-muted",
              )}
            >
              <span className="truncate">{item.label}</span>
              <span className="shrink-0 font-mono text-[11px] text-muted-foreground">{item.hint}</span>
            </button>
          );
        })}
      </div>
    );
  };

  return (
    <div
      className="fixed inset-0 z-[100] flex items-start justify-center bg-black/50 px-4 pt-[12vh] backdrop-blur-sm"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) closePalette();
      }}
      role="dialog"
      aria-modal="true"
      aria-label="Quick Jump"
    >
      <div className="w-full max-w-lg overflow-hidden rounded-xl border border-border bg-popover text-popover-foreground shadow-2xl">
        <div className="flex items-center gap-3 border-b border-border px-4 py-3">
          <Search className="h-4 w-4 shrink-0 text-muted-foreground" />
          <input
            ref={inputRef}
            type="text"
            value={query}
            onChange={(event) => {
              setQuery(event.target.value);
              setIndex(0);
            }}
            aria-label={t.palette.searchLabel}
            className="min-w-0 flex-1 bg-transparent text-sm text-foreground outline-none"
          />
          <span className="rounded border border-border px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">Esc</span>
        </div>
        <div className="max-h-[52vh] overflow-y-auto p-2">
          {filtered.length === 0 ? (
            <div className="px-3 py-8 text-center text-sm text-muted-foreground">{t.palette.noResults}</div>
          ) : (
            <>
              {renderGroup(t.palette.sectionJump, filtered.filter((item) => item.group === "jump"))}
              {renderGroup(t.palette.sectionAction, filtered.filter((item) => item.group === "action"))}
            </>
          )}
        </div>
        <div className="flex items-center justify-between border-t border-border px-4 py-2 text-[11px] text-muted-foreground">
          <span>{t.palette.footerHint}</span>
          <span className="font-mono">Sonar Quick Jump</span>
        </div>
      </div>
    </div>
  );
}
