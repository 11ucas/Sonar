"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { Search } from "lucide-react";
import { GITHUB_URL, RELEASES_URL } from "@/lib/site";
import { cn, copyText } from "@/lib/utils";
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
  const {
    lang,
    t,
    paletteOpen,
    openPalette,
    closePalette,
    toggleLang,
    toggleTheme,
    reducedMotion,
  } = useSite();
  const [query, setQuery] = useState("");
  const [index, setIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);

  const scrollToSection = (selector: string) => {
    const el = document.querySelector(selector);
    if (el) el.scrollIntoView({ behavior: reducedMotion ? "auto" : "smooth" });
  };

  const items = useMemo<PaletteItem[]>(() => {
    const findCommand = (id: string) =>
      t.hero.installTabs.find((tab) => tab.id === id)?.command ?? "";
    return [
      {
        id: "jump-performance",
        group: "jump",
        label: t.nav.performance,
        hint: "#performance",
        keywords: "performance mygo gpu speed memory rss startup 性能 内存 原生",
        run: () => scrollToSection("#performance"),
      },
      {
        id: "jump-devices",
        group: "jump",
        label: lang === "zh" ? "多设备互联" : "Multi-Device Access",
        hint: "#devices",
        keywords: "devices remote ssh sftp sonar connect lan relay android 多设备 互联 远程",
        run: () => scrollToSection("#devices"),
      },
      {
        id: "jump-scenarios",
        group: "jump",
        label: lang === "zh" ? "跨端互联场景" : "Device Scenarios",
        hint: "#scenarios",
        keywords: "scenarios mac windows android qr pair sync 场景 扫码 互传",
        run: () => scrollToSection("#scenarios"),
      },
      {
        id: "jump-storage",
        group: "jump",
        label: lang === "zh" ? "多云对象存储" : "Object Storage",
        hint: "#storage",
        keywords: "s3 r2 oss cos kodo tos minio bucket 对象存储 云存储 外链",
        run: () => scrollToSection("#storage"),
      },
      {
        id: "jump-split",
        group: "jump",
        label: lang === "zh" ? "多 Tab 与自由分屏" : "Multi-Tab & Split Panes",
        hint: "#split",
        keywords: "tab split vertical horizontal drag preview 分屏 标签 拖拽",
        run: () => scrollToSection("#split"),
      },
      {
        id: "jump-preview-edit",
        group: "jump",
        label: lang === "zh" ? "全格式预览与原地编辑" : "Preview & In-Place Edit",
        hint: "#preview-edit",
        keywords: "preview edit markdown wysiwyg code archive image 预览 编辑 压缩包 图片",
        run: () => scrollToSection("#preview-edit"),
      },
      {
        id: "jump-search",
        group: "jump",
        label: lang === "zh" ? "毫秒级全局搜索" : "Global Search",
        hint: "#search",
        keywords: "search quick jump spotlight prefix 全局搜索 前缀",
        run: () => scrollToSection("#search"),
      },
      {
        id: "jump-install",
        group: "jump",
        label: t.nav.install,
        hint: "#install",
        keywords: "install macos windows linux android build download 安装 下载",
        run: () => scrollToSection("#install"),
      },
      {
        id: "act-copy-mac",
        group: "action",
        label: t.palette.actions.copyMac,
        hint: "curl | bash",
        keywords: "copy macos install curl command 复制安装",
        run: () => void copyText(findCommand("macos")),
      },
      {
        id: "act-copy-windows",
        group: "action",
        label: t.palette.actions.copyWindows,
        hint: "setup.exe",
        keywords: "copy windows installer setup portable zip exe 复制安装",
        run: () => void copyText(findCommand("windows")),
      },
      {
        id: "act-copy-linux",
        group: "action",
        label: t.palette.actions.copyLinux,
        hint: "install.sh",
        keywords: "copy linux daemon install command 复制",
        run: () => void copyText(findCommand("linux")),
      },
      {
        id: "act-lang",
        group: "action",
        label: t.palette.actions.toggleLang,
        hint: "EN / 中文",
        keywords: "language english chinese 中文 英文 切换语言",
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
        keywords: "github repo source code 仓库",
        run: () => window.open(GITHUB_URL, "_blank", "noopener,noreferrer"),
      },
      {
        id: "act-releases",
        group: "action",
        label: t.palette.actions.openReleases,
        hint: "Releases",
        keywords: "releases dmg zip tarball apk download 下载",
        run: () => window.open(RELEASES_URL, "_blank", "noopener,noreferrer"),
      },
    ];
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [lang, t, toggleLang, toggleTheme, reducedMotion]);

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
  const renderGroup = (title: string, groupItems: PaletteItem[]) => {
    if (groupItems.length === 0) return null;
    return (
      <div className="mb-1">
        <div className="px-2 py-1.5 font-mono text-[10px] uppercase tracking-[0.16em] text-muted-foreground">
          {title}
        </div>
        {groupItems.map((item) => {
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
                active
                  ? "bg-accent text-accent-foreground"
                  : "text-foreground hover:bg-accent/60",
              )}
            >
              <span className="truncate">{item.label}</span>
              <span className="shrink-0 font-mono text-[11px] text-muted-foreground">
                {item.hint}
              </span>
            </button>
          );
        })}
      </div>
    );
  };

  const jumps = filtered.filter((item) => item.group === "jump");
  const actions = filtered.filter((item) => item.group === "action");

  return (
    <div
      className="fixed inset-0 z-[150] flex items-start justify-center bg-black/60 px-4 pt-[12vh] backdrop-blur-sm"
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
            placeholder={t.palette.placeholder}
            aria-label="Quick Jump"
            className="min-w-0 flex-1 bg-transparent text-sm text-foreground outline-none placeholder:text-muted-foreground"
          />
          <span className="rounded border border-border bg-muted px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">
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
              {renderGroup(t.palette.sectionJump, jumps)}
              {renderGroup(t.palette.sectionAction, actions)}
            </>
          )}
        </div>
        <div className="flex items-center justify-between gap-4 border-t border-border px-4 py-2 text-[11px] text-muted-foreground">
          <span>{t.palette.footerHint}</span>
          <span className="font-mono">Sonar Quick Jump</span>
        </div>
      </div>
    </div>
  );
}
