"use client";

import type { ReactNode } from "react";
import {
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Clock,
  Columns3,
  Download,
  Eye,
  FileCode2,
  FileSpreadsheet,
  FileText,
  Folder,
  FolderArchive,
  HardDrive,
  Home,
  Image as ImageIcon,
  Info,
  LayoutGrid,
  List,
  MoreHorizontal,
  PanelLeft,
  Plus,
  Search,
  Settings,
  Trash2,
  Layers,
} from "lucide-react";
import { cn } from "@/lib/utils";
import { PlatformIcon } from "../platform-icon";
import type { PlatformOS } from "@/lib/releases";

/**
 * Exact Sonar Monochrome + Liquid Glass surface classes matching
 * docs/ui-design.md & docs/readme/zh/*.png (Dark #0D0E10 / #141517 / #26282D,
 * Light #FFFFFF / #F6F7F8 / #E6E8EC).
 */
export const SONAR = {
  window:
    "overflow-hidden rounded-[14px] border border-[#DCDFE4] bg-[#FFFFFF] text-[#141518] shadow-[0_24px_64px_-24px_rgba(0,0,0,0.2)] dark:border-[#26282D] dark:bg-[#0D0E10] dark:text-[#ECEEF1] dark:shadow-[0_28px_72px_-20px_rgba(0,0,0,0.85)]",
  sidebar:
    "border-r border-[#EBECEF] bg-[#F6F7F8] dark:border-[#1F2125] dark:bg-[#141517]",
  canvas: "bg-[#FFFFFF] dark:bg-[#0D0E10]",
  elevated:
    "border border-[#DCDFE4] bg-[#FFFFFF] dark:border-[#2A2C32] dark:bg-[#1A1B1E]",
  rowActive: "bg-[#E6E8EC] text-[#141518] dark:bg-[#26282D] dark:text-[#ECEEF1]",
  rowHover: "hover:bg-[#F0F1F3] dark:hover:bg-[#1F2125]",
  textPrimary: "text-[#141518] dark:text-[#ECEEF1]",
  textSecondary: "text-[#5A5E68] dark:text-[#9A9EA8]",
  textMuted: "text-[#8C919C] dark:text-[#666A73]",
  borderSubtle: "border-[#EBECEF] dark:border-[#1F2125]",
  borderDefault: "border-[#DCDFE4] dark:border-[#2A2C32]",
  glassPill:
    "rounded-full border border-black/10 bg-black/[0.04] backdrop-blur-md dark:border-white/[0.11] dark:bg-white/[0.05]",
  glassActive:
    "bg-white text-[#141518] shadow-sm dark:bg-white/[0.16] dark:text-[#ECEEF1]",
  homeBadge:
    "rounded-full bg-[#4C7BF0]/15 px-1.5 py-0.5 text-[10px] font-medium text-[#3B6AE0] dark:bg-[#4C7BF0]/20 dark:text-[#7AA2FF]",
};

export function SonarTrafficLights() {
  return (
    <div className="flex items-center gap-[7px]" aria-hidden>
      <span className="h-[11px] w-[11px] rounded-full bg-[#FF5F56] ring-1 ring-inset ring-black/10" />
      <span className="h-[11px] w-[11px] rounded-full bg-[#FFBD2E] ring-1 ring-inset ring-black/10" />
      <span className="h-[11px] w-[11px] rounded-full bg-[#27C93F] ring-1 ring-inset ring-black/10" />
    </div>
  );
}

export function SonarFileGlyph({
  kind,
  className = "h-3.5 w-3.5",
}: {
  kind: "folder" | "code" | "doc" | "image" | "archive" | "csv" | "pdf";
  className?: string;
}) {
  switch (kind) {
    case "folder":
      return <Folder className={cn(className, "shrink-0 text-[#5B9BFF]")} />;
    case "code":
      return <FileCode2 className={cn(className, "shrink-0 text-[#7AA2FF]")} />;
    case "image":
      return <ImageIcon className={cn(className, "shrink-0 text-[#60A5FA]")} />;
    case "archive":
      return <FolderArchive className={cn(className, "shrink-0 text-[#9A9EA8]")} />;
    case "csv":
      return <FileSpreadsheet className={cn(className, "shrink-0 text-[#3FB978]")} />;
    default:
      return <FileText className={cn(className, "shrink-0 text-[#9A9EA8]")} />;
  }
}

export interface SonarSidebarProps {
  lang: "zh" | "en";
  deviceName: string;
  deviceOs?: PlatformOS;
  homeBadge?: string;
  remoteMode?: boolean;
  cloudMode?: boolean;
  activeNav?: string;
  pickerSlot?: ReactNode;
  onDevicePickerClick?: () => void;
  deviceDropdownOpen?: boolean;
}

export function SonarSidebar({
  lang,
  deviceName,
  deviceOs = "macos",
  homeBadge = "Studio",
  remoteMode = false,
  cloudMode = false,
  activeNav = "docs",
  pickerSlot,
  onDevicePickerClick,
  deviceDropdownOpen = false,
}: SonarSidebarProps) {
  const zh = lang === "zh";

  return (
    <aside
      className={cn(
        "relative flex w-[196px] shrink-0 flex-col justify-between select-none",
        SONAR.sidebar,
      )}
    >
      <div>
        {/* Top traffic lights + sidebar/search icons (matches hero-poster.jpg) */}
        <div className="flex h-[42px] items-center justify-between px-3.5">
          <SonarTrafficLights />
          <div className={cn("flex items-center gap-2", SONAR.textSecondary)}>
            <PanelLeft className="h-3.5 w-3.5" />
            <Search className="h-3.5 w-3.5" />
          </div>
        </div>

        {/* Device Picker Capsule */}
        <div className="relative px-2.5 pb-2">
          <button
            type="button"
            onClick={onDevicePickerClick}
            className={cn(
              "flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 text-left text-[12px] font-medium transition-colors",
              SONAR.elevated,
              deviceDropdownOpen && "ring-1 ring-[#3B3E46]",
            )}
          >
            <span className="flex min-w-0 items-center gap-2">
              <PlatformIcon
                os={deviceOs}
                className={cn("h-3.5 w-3.5 shrink-0", SONAR.textSecondary)}
              />
              <span className="truncate">{deviceName}</span>
            </span>
            <ChevronDown className={cn("h-3 w-3 shrink-0", SONAR.textMuted)} />
          </button>
          {pickerSlot}
        </div>

        {/* Favorites */}
        <div className="px-2 pt-1.5">
          <div className={cn("px-2 pb-1 text-[10px] font-medium", SONAR.textMuted)}>
            {zh ? "常用位置" : "Favorites"}
          </div>
          <div className="space-y-0.5 text-[12px]">
            {!remoteMode && !cloudMode && (
              <div className={cn("flex items-center gap-2 rounded-md px-2 py-1.5", SONAR.textSecondary)}>
                <Clock className="h-3.5 w-3.5 text-[#5B9BFF]" />
                <span>{zh ? "最近使用" : "Recent"}</span>
              </div>
            )}
            <div
              className={cn(
                "flex items-center gap-2 rounded-md px-2 py-1.5",
                activeNav === "home" ? SONAR.rowActive : SONAR.textSecondary,
              )}
            >
              <Home className="h-3.5 w-3.5 text-[#7AA2FF]" />
              <span>{zh ? "主目录" : "Home"}</span>
              {homeBadge && !cloudMode ? (
                <span className={SONAR.homeBadge}>{homeBadge}</span>
              ) : null}
            </div>
            {!remoteMode && !cloudMode && (
              <>
                <div className={cn("flex items-center gap-2 rounded-md px-2 py-1.5", SONAR.textSecondary)}>
                  <ImageIcon className="h-3.5 w-3.5 text-[#F472B6]" />
                  <span>{zh ? "图片" : "Pictures"}</span>
                </div>
                <div
                  className={cn(
                    "flex items-center gap-2 rounded-md px-2 py-1.5 font-medium",
                    activeNav === "docs" ? SONAR.rowActive : SONAR.textSecondary,
                  )}
                >
                  <FileText className="h-3.5 w-3.5 text-[#F59E0B]" />
                  <span>{zh ? "文稿" : "Documents"}</span>
                </div>
                <div className={cn("flex items-center gap-2 rounded-md px-2 py-1.5", SONAR.textSecondary)}>
                  <Download className="h-3.5 w-3.5 text-[#3FB978]" />
                  <span>{zh ? "下载" : "Downloads"}</span>
                </div>
              </>
            )}
          </div>
        </div>

        {/* Locations */}
        <div className="px-2 pt-3">
          <div className={cn("px-2 pb-1 text-[10px] font-medium", SONAR.textMuted)}>
            {zh ? "位置" : "Locations"}
          </div>
          <div className="space-y-0.5 text-[12px]">
            {!remoteMode && !cloudMode && (
              <>
                <div className={cn("flex items-center gap-2 rounded-md px-2 py-1.5", SONAR.textSecondary)}>
                  <HardDrive className="h-3.5 w-3.5" />
                  <span className="truncate">Macintosh HD</span>
                </div>
                <div className={cn("flex items-center gap-2 rounded-md px-2 py-1.5", SONAR.textSecondary)}>
                  <Trash2 className="h-3.5 w-3.5" />
                  <span>{zh ? "废纸篓" : "Trash"}</span>
                </div>
              </>
            )}
            <div className={cn("flex items-center gap-2 rounded-md px-2 py-1.5", SONAR.textSecondary)}>
              <Layers className="h-3.5 w-3.5 text-[#5B9BFF]" />
              <span>{zh ? "暂存空间" : "Sonar Space"}</span>
            </div>
          </div>
        </div>

        {/* Known Tags (local macOS only) */}
        {!remoteMode && !cloudMode && (
          <div className="px-2 pt-3">
            <div className={cn("px-2 pb-1 text-[10px] font-medium", SONAR.textMuted)}>
              {zh ? "已知标签" : "Tags"}
            </div>
            <div className="space-y-0.5 text-[11px]">
              {[
                { name: "#Approved", color: "#3FB978", count: 4 },
                { name: "#Design", color: "#A855F7", count: 4 },
                { name: "#Review", color: "#F59E0B", count: 4 },
              ].map((tag) => (
                <div
                  key={tag.name}
                  className={cn("flex items-center justify-between rounded-md px-2 py-1", SONAR.textSecondary)}
                >
                  <span className="flex items-center gap-2">
                    <span
                      className="h-2 w-2 rounded-full"
                      style={{ backgroundColor: tag.color }}
                    />
                    <span>{tag.name}</span>
                  </span>
                  <span className="rounded bg-[#4C7BF0]/15 px-1.5 py-0.5 font-mono text-[10px] text-[#7AA2FF]">
                    {tag.count}
                  </span>
                </div>
              ))}
            </div>
          </div>
        )}
      </div>

      {/* Bottom Settings Row */}
      <div className={cn("flex items-center gap-2 px-4 py-2.5 text-[12px]", SONAR.textMuted)}>
        <Settings className="h-3.5 w-3.5" />
        <span>{zh ? "设置" : "Settings"}</span>
      </div>
    </aside>
  );
}

export function SonarTopbar({
  tabs,
  activeTab = 0,
  onSelectTab,
  viewMode = "list",
  rightExtra,
}: {
  tabs: string[];
  activeTab?: number;
  onSelectTab?: (idx: number) => void;
  viewMode?: "list" | "grid" | "columns";
  rightExtra?: ReactNode;
}) {
  return (
    <div className="flex h-[42px] items-center justify-between gap-2 px-3">
      <div className="flex min-w-0 items-center gap-2">
        {/* Back / Forward Glass Capsule */}
        <div className={cn("hidden h-[28px] items-center px-1.5 sm:inline-flex", SONAR.glassPill, SONAR.textMuted)}>
          <ChevronLeft className="h-3.5 w-3.5" />
          <ChevronRight className="h-3.5 w-3.5 opacity-50" />
        </div>

        {/* Liquid Glass Rounded-Full Folder Tabs */}
        <div className="flex min-w-0 items-center gap-1.5 overflow-x-auto scrollbar-hide">
          {tabs.map((tab, idx) => {
            const active = idx === activeTab;
            return (
              <button
                key={tab}
                type="button"
                onClick={() => onSelectTab?.(idx)}
                className={cn(
                  "inline-flex h-[28px] shrink-0 items-center gap-1.5 rounded-full border px-3 text-[12px] font-medium transition-colors",
                  active
                    ? "border-black/10 bg-black/[0.06] text-[#141518] dark:border-white/[0.14] dark:bg-white/[0.08] dark:text-[#ECEEF1]"
                    : "border-transparent text-[#8C919C] hover:bg-black/[0.04] dark:text-[#9A9EA8] dark:hover:bg-white/[0.05]",
                )}
              >
                <Folder className="h-3 w-3 opacity-75" />
                <span>{tab}</span>
              </button>
            );
          })}
          <span
            aria-hidden
            className={cn(
              "inline-flex h-[28px] w-[28px] shrink-0 items-center justify-center",
              SONAR.glassPill,
              SONAR.textSecondary,
            )}
          >
            <Plus className="h-3.5 w-3.5" />
          </span>
        </div>
      </div>

      {/* Right Liquid Glass View Switcher + Actions */}
      <div className="flex shrink-0 items-center gap-1.5">
        {rightExtra}
        <div className={cn("hidden h-[28px] items-center gap-0.5 p-0.5 sm:inline-flex", SONAR.glassPill)}>
          <span
            className={cn(
              "inline-flex h-[22px] w-[26px] items-center justify-center rounded-full",
              viewMode === "list" ? SONAR.glassActive : SONAR.textMuted,
            )}
          >
            <List className="h-3.5 w-3.5" />
          </span>
          <span
            className={cn(
              "inline-flex h-[22px] w-[26px] items-center justify-center rounded-full",
              viewMode === "grid" ? SONAR.glassActive : SONAR.textMuted,
            )}
          >
            <LayoutGrid className="h-3.5 w-3.5" />
          </span>
          <span
            className={cn(
              "inline-flex h-[22px] w-[26px] items-center justify-center rounded-full",
              viewMode === "columns" ? SONAR.glassActive : SONAR.textMuted,
            )}
          >
            <Columns3 className="h-3.5 w-3.5" />
          </span>
        </div>
        <div className={cn("hidden h-[28px] items-center gap-2 px-2.5 md:inline-flex", SONAR.glassPill, SONAR.textSecondary)}>
          <MoreHorizontal className="h-3.5 w-3.5" />
          <Search className="h-3.5 w-3.5" />
        </div>
      </div>
    </div>
  );
}

/**
 * Real Sonar Preview Floating Liquid Glass Action Capsule
 * (matches 03-preview-poster.jpg & 04-devices-poster.jpg: [预览 | 元信息 | 更多])
 */
export function SonarPreviewFAB({
  items,
  activeId,
  onSelect,
}: {
  items: Array<{ id: string; label: string; icon?: "eye" | "info" | "more" | "custom"; customIcon?: ReactNode }>;
  activeId: string;
  onSelect?: (id: string) => void;
}) {
  return (
    <div
      className={cn(
        "inline-flex items-center gap-0.5 rounded-full border border-black/15 bg-white/85 p-1 shadow-[0_8px_24px_rgba(0,0,0,0.16)] backdrop-blur-xl dark:border-white/[0.16] dark:bg-[#1A1C21]/90 dark:shadow-[0_12px_32px_rgba(0,0,0,0.65)]",
      )}
    >
      {items.map((item) => {
        const active = item.id === activeId;
        return (
          <button
            key={item.id}
            type="button"
            onClick={() => onSelect?.(item.id)}
            className={cn(
              "inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-[11px] font-medium transition-all",
              active
                ? "bg-black/10 text-[#141518] ring-1 ring-inset ring-black/10 dark:bg-white/[0.18] dark:text-[#ECEEF1] dark:ring-white/20"
                : "text-[#5A5E68] hover:text-[#141518] dark:text-[#9A9EA8] dark:hover:text-[#ECEEF1]",
            )}
          >
            {item.customIcon ? (
              item.customIcon
            ) : item.icon === "eye" ? (
              <Eye className="h-3 w-3" />
            ) : item.icon === "info" ? (
              <Info className="h-3 w-3" />
            ) : (
              <MoreHorizontal className="h-3 w-3" />
            )}
            <span>{item.label}</span>
          </button>
        );
      })}
    </div>
  );
}
