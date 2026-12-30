"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { Search } from "lucide-react";
import { homeCopyByLang } from "@/lib/home";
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
  const { lang, t, paletteOpen, openPalette, closePalette, toggleLang, toggleTheme } = useSite();
  const [query, setQuery] = useState("");
  const [index, setIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);

  const items = useMemo<PaletteItem[]>(() => {
    const home = assetPath("/");
    const installTabs = homeCopyByLang[lang].hero.installTabs;
    const findCommand = (id: string) =>
      installTabs.find((tab) => tab.id === id)?.command ?? "";
    const go = (href: string) => () => window.location.assign(href);
    const zh = lang === "zh";
    return [
      {
        id: "jump-access",
        group: "jump",
        label: t.nav.features,
        hint: "/#access",
        keywords: "access unified connect ssh smb webdav s3 统一接入 设备 云桶",
        run: go(`${home}#access`),
      },
      {
        id: "jump-mount",
        group: "jump",
        label: zh ? "系统原生挂载 Mount" : "Native OS Mount",
        hint: "/#mount",
        keywords: "mount fskit winfsp fuse3 s3 挂载 磁盘",
        run: go(`${home}#mount`),
      },
      {
        id: "jump-mcp",
        group: "jump",
        label: zh ? "AI 安全文件网关" : "Secure MCP gateway",
        hint: "/#mcp",
        keywords: "mcp ai gateway policy audit claude codex cursor 网关 审计",
        run: go(`${home}#mcp`),
      },
      {
        id: "jump-preview",
        group: "jump",
        label: zh ? "原生预览与编辑" : "Native preview & edit",
        hint: "/#preview",
        keywords: "preview markdown pdfium office image media schedule 预览 编辑",
        run: go(`${home}#preview`),
      },
      {
        id: "jump-workbench",
        group: "jump",
        label: zh ? "跨机器工作台" : "Cross-machine workbench",
        hint: "/#workbench",
        keywords: "workbench quick jump workspace staging rollback 工作台 回滚",
        run: go(`${home}#workbench`),
      },
      {
        id: "jump-native",
        group: "jump",
        label: zh ? "原生 GPU 实测" : "Native GPU benchmarks",
        hint: "/#native",
        keywords: "gpu mygo benchmark perf gate 性能 实测",
        run: go(`${home}#native`),
      },
      {
        id: "jump-all-features",
        group: "jump",
        label: t.nav.allFeatures,
        hint: "/features/",
        keywords: "all features manual list 功能手册",
        run: go(assetPath("/features/")),
      },
      {
        id: "jump-mcp-guide",
        group: "jump",
        label: t.palette.actions.openMcp,
        hint: "/mcp/",
        keywords: "mcp guide clients config when-closed tools resources 专题页 配置",
        run: go(assetPath("/mcp/")),
      },
      {
        id: "jump-install",
        group: "jump",
        label: t.nav.downloadCta,
        hint: "/#install",
        keywords: "download install macos windows linux android ios 下载 安装",
        run: go(`${home}#install`),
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
        keywords: "theme dark light appearance 主题 深色 浅色",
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
  }, [lang, t, toggleLang, toggleTheme]);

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
        setIndex((current) =>
          filtered.length ? (current - 1 + filtered.length) % filtered.length : 0,
        );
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
        <div className="mono-label px-3 py-2 text-muted-foreground">{title}</div>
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
                "flex w-full items-center justify-between gap-4 rounded-[2px] px-3 py-2 text-left text-sm transition-colors",
                active
                  ? "bg-foreground text-background"
                  : "text-foreground hover:bg-muted",
              )}
            >
              <span className="truncate">{item.label}</span>
              <span
                className={cn(
                  "shrink-0 font-mono text-[10px]",
                  active ? "text-background/65" : "text-muted-foreground",
                )}
              >
                {item.hint}
              </span>
            </button>
          );
        })}
      </div>
    );
  };

  return (
    <div
      className="fixed inset-0 z-[100] flex items-start justify-center bg-black/70 px-4 pt-[12vh] backdrop-blur-sm"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) closePalette();
      }}
      role="dialog"
      aria-modal="true"
      aria-label="Quick Jump"
    >
      <div className="w-full max-w-xl overflow-hidden rounded-sm border border-border bg-popover text-popover-foreground shadow-2xl">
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
            placeholder={t.palette.placeholder}
            aria-label="Quick Jump"
            className="min-w-0 flex-1 bg-transparent text-sm text-foreground outline-none placeholder:text-muted-foreground"
          />
          <span className="rounded-sm border border-border px-1.5 py-0.5 font-mono text-[9px] text-muted-foreground">
            Esc
          </span>
        </div>
        <div className="max-h-[52vh] overflow-y-auto p-2">
          {filtered.length === 0 ? (
            <div className="px-3 py-8 text-center text-sm text-muted-foreground">
              {t.palette.noResults}
            </div>
          ) : (
            <>
              {renderGroup(t.palette.sectionJump, filtered.filter((item) => item.group === "jump"))}
              {renderGroup(
                t.palette.sectionAction,
                filtered.filter((item) => item.group === "action"),
              )}
            </>
          )}
        </div>
        <div className="flex items-center justify-between border-t border-border px-4 py-2 font-mono text-[10px] text-muted-foreground">
          <span>{t.palette.footerHint}</span>
          <span>SONAR QUICK JUMP</span>
        </div>
      </div>
    </div>
  );
}
