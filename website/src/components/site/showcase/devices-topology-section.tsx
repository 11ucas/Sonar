"use client";

import { useState } from "react";
import { AnimatePresence, motion } from "framer-motion";
import {
  Check,
  Globe,
  Plus,
  Terminal,
  Wifi,
} from "lucide-react";
import { showcaseByLang, type DeviceNode } from "@/lib/showcase";
import { cn } from "@/lib/utils";
import { PlatformIcon } from "../platform-icon";
import { useSite } from "../site-provider";
import { SectionFrame } from "./section-frame";
import {
  SONAR,
  SonarFileGlyph,
  SonarPreviewFAB,
  SonarSidebar,
  SonarTopbar,
} from "./sonar-ui";

function deviceOsIcon(id: DeviceNode["id"]) {
  if (id === "mac") return "macos" as const;
  if (id === "windows") return "windows" as const;
  if (id === "linux") return "linux" as const;
  return "android" as const;
}

function deviceTypeBadge(id: DeviceNode["id"], zh: boolean) {
  if (id === "mac") return zh ? "本机" : "Local";
  if (id === "linux") return "SSH / SFTP";
  return "Sonar Connect";
}

export function DevicesTopologySection() {
  const { lang } = useSite();
  const zh = lang === "zh";
  const data = showcaseByLang[lang].topology;
  const [selectedId, setSelectedId] = useState<DeviceNode["id"]>("windows");
  const [networkMode, setNetworkMode] = useState<"lan" | "wan">("lan");
  const [selectedFileIdx, setSelectedFileIdx] = useState(1);

  const activeDevice =
    data.devices.find((item) => item.id === selectedId) ?? data.devices[0];
  const transport =
    networkMode === "lan" ? activeDevice.transportLan : activeDevice.transportWan;
  const activeFile = activeDevice.files[selectedFileIdx] ?? activeDevice.files[0];

  const pathTone =
    transport.kind === "lan"
      ? "border-[#3FB978]/35 bg-[#3FB978]/10 text-[#2E9E63] dark:text-[#3FB978]"
      : transport.kind === "ssh"
        ? "border-[#4C7BF0]/35 bg-[#4C7BF0]/10 text-[#3B6AE0] dark:text-[#7AA2FF]"
        : "border-[#D4A72C]/35 bg-[#D4A72C]/10 text-[#B08618] dark:text-[#E5B84B]";

  return (
    <SectionFrame
      id="devices"
      eyebrow={data.eyebrow}
      title={data.title}
      subtitle={data.subtitle}
      tinted
    >
      {/* Network Path Mode Toggle (LAN Direct vs Connect Relay) */}
      <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
        <div className={cn("inline-flex items-center gap-2 rounded-full border px-3 py-1 text-xs", pathTone)}>
          {transport.kind === "ssh" ? (
            <Terminal className="h-3.5 w-3.5" />
          ) : transport.kind === "lan" ? (
            <Wifi className="h-3.5 w-3.5" />
          ) : (
            <Globe className="h-3.5 w-3.5" />
          )}
          <span className="font-medium">{transport.label}</span>
          <span className="font-mono text-[11px] opacity-80">· {transport.latency}</span>
        </div>

        <div
          className="inline-flex rounded-full border border-border/80 bg-card p-1"
          role="tablist"
          aria-label={data.networkModeLabel}
        >
          <button
            type="button"
            role="tab"
            aria-selected={networkMode === "lan"}
            onClick={() => setNetworkMode("lan")}
            className={cn(
              "inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-medium transition-colors",
              networkMode === "lan"
                ? "bg-foreground text-background shadow-sm"
                : "text-muted-foreground hover:text-foreground",
            )}
          >
            <Wifi className="h-3.5 w-3.5" />
            <span>{data.lanLabel}</span>
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={networkMode === "wan"}
            onClick={() => setNetworkMode("wan")}
            className={cn(
              "inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-medium transition-colors",
              networkMode === "wan"
                ? "bg-foreground text-background shadow-sm"
                : "text-muted-foreground hover:text-foreground",
            )}
          >
            <Globe className="h-3.5 w-3.5" />
            <span>{data.wanLabel}</span>
          </button>
        </div>
      </div>

      {/* Authentic Sonar 3-Pane Window with Real Device Picker Dropdown Open (matches device-dropdown-zh-dark.png & 04-devices-poster.jpg) */}
      <div className={cn(SONAR.window, "min-h-[450px]")}>
        <div className="flex flex-col md:flex-row">
          {/* Left Real Sonar Sidebar + Open Device Dropdown Popover */}
          <div className="relative flex md:block">
            <SonarSidebar
              lang={lang}
              deviceName={activeDevice.name}
              deviceOs={deviceOsIcon(activeDevice.id)}
              homeBadge={activeDevice.id === "mac" ? "Studio" : activeDevice.name}
              remoteMode={activeDevice.id !== "mac"}
              activeNav="home"
              deviceDropdownOpen
              pickerSlot={
                <div className="relative z-20 mt-2 w-[238px] rounded-xl border border-[#DCDFE4] bg-[#FFFFFF]/95 p-1.5 shadow-[0_14px_36px_rgba(0,0,0,0.18)] backdrop-blur-xl dark:border-[#32353C] dark:bg-[#181A1E]/95 dark:shadow-[0_18px_48px_rgba(0,0,0,0.75)]">
                  <div className="space-y-0.5">
                    {data.devices.map((device) => {
                      const active = device.id === activeDevice.id;
                      return (
                        <button
                          key={device.id}
                          type="button"
                          onClick={() => {
                            setSelectedId(device.id);
                            setSelectedFileIdx(1);
                          }}
                          className={cn(
                            "flex w-full items-center justify-between gap-2 rounded-lg px-2 py-2 text-left text-[12px] transition-colors",
                            active
                              ? "bg-black/[0.07] font-medium text-[#141518] dark:bg-white/[0.09] dark:text-[#ECEEF1]"
                              : "text-[#5A5E68] hover:bg-black/[0.04] dark:text-[#9A9EA8] dark:hover:bg-white/[0.05]",
                          )}
                        >
                          <span className="flex min-w-0 items-center gap-2">
                            <span className="h-1.5 w-1.5 shrink-0 rounded-full bg-[#3FB978]" />
                            <PlatformIcon
                              os={deviceOsIcon(device.id)}
                              className="h-3.5 w-3.5 shrink-0 opacity-80"
                            />
                            <span className="truncate">{device.name}</span>
                          </span>
                          <span className="flex shrink-0 items-center gap-1.5">
                            <span className="rounded bg-black/[0.06] px-1.5 py-0.5 font-mono text-[9px] text-[#5A5E68] dark:bg-white/[0.07] dark:text-[#9A9EA8]">
                              {deviceTypeBadge(device.id, zh)}
                            </span>
                            {active ? <Check className="h-3 w-3 text-[#141518] dark:text-[#ECEEF1]" /> : null}
                          </span>
                        </button>
                      );
                    })}
                  </div>
                  <div className={cn("mt-1.5 border-t pt-1.5", SONAR.borderSubtle)}>
                    <div className={cn("flex items-center gap-2 rounded-md px-2 py-1.5 text-[11px]", SONAR.textMuted)}>
                      <Plus className="h-3 w-3" />
                      <span>{zh ? "添加设备..." : "Add device..."}</span>
                    </div>
                  </div>
                </div>
              }
            />
          </div>

          {/* Center File Pane + Right Preview Pane */}
          <div className="flex min-w-0 flex-1 flex-col">
            <SonarTopbar
              tabs={[activeDevice.path.split(/[\\/]/).filter(Boolean).pop() || "Home"]}
              rightExtra={
                <span className={cn("hidden items-center gap-1.5 rounded-full border px-2.5 py-0.5 font-mono text-[10px] lg:inline-flex", pathTone)}>
                  <span className="h-1.5 w-1.5 rounded-full bg-current" />
                  <span>{transport.label}</span>
                </span>
              }
            />

            <div className="grid flex-1 grid-cols-1 gap-3 px-3 pb-3 lg:grid-cols-12">
              {/* File List */}
              <div className="flex flex-col lg:col-span-7">
                <div
                  className={cn(
                    "grid grid-cols-[1fr_auto] items-center border-b px-2.5 py-1.5 text-[11px]",
                    SONAR.borderSubtle,
                    SONAR.textMuted,
                  )}
                >
                  <span>{zh ? "名称 ↑" : "Name ↑"}</span>
                  <span>{zh ? "大小 / 类型" : "Size / Kind"}</span>
                </div>

                <AnimatePresence mode="wait">
                  <motion.div
                    key={`${activeDevice.id}-${networkMode}`}
                    initial={{ opacity: 0, y: 4 }}
                    animate={{ opacity: 1, y: 0 }}
                    exit={{ opacity: 0, y: -4 }}
                    transition={{ duration: 0.16 }}
                    className="mt-1 space-y-0.5"
                  >
                    {activeDevice.files.map((file, idx) => {
                      const active = idx === selectedFileIdx;
                      return (
                        <button
                          key={file.name}
                          type="button"
                          onClick={() => setSelectedFileIdx(idx)}
                          className={cn(
                            "flex h-[34px] w-full items-center justify-between gap-3 rounded-md px-2.5 text-left text-[13px] transition-colors",
                            active ? SONAR.rowActive : SONAR.rowHover,
                          )}
                        >
                          <span className="flex min-w-0 items-center gap-2.5">
                            <SonarFileGlyph kind={file.kind} />
                            <span className="truncate font-medium">{file.name}</span>
                          </span>
                          <span className={cn("shrink-0 font-mono text-[11px]", SONAR.textMuted)}>
                            {file.meta}
                          </span>
                        </button>
                      );
                    })}
                  </motion.div>
                </AnimatePresence>

                {/* Connection Path Info Strip (matches real Sonar connection_path_ui.go) */}
                <div
                  className={cn(
                    "mt-auto rounded-lg border px-3 py-2.5 text-[11px]",
                    SONAR.borderSubtle,
                    "bg-[#F6F7F8] dark:bg-[#141517]",
                  )}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className={cn("font-mono", SONAR.textPrimary)}>
                      {activeDevice.path}
                    </span>
                    <span className="font-mono text-[#3FB978]">
                      {transport.latency}
                    </span>
                  </div>
                  <p className={cn("mt-1", SONAR.textMuted)}>{transport.detail}</p>
                </div>
              </div>

              {/* Right Authentic Sonar Preview Pane */}
              <div
                className={cn(
                  "relative flex min-h-[300px] flex-col justify-between rounded-xl border lg:col-span-5",
                  SONAR.borderSubtle,
                  SONAR.canvas,
                )}
              >
                <div className={cn("flex h-[36px] items-center border-b px-3", SONAR.borderSubtle)}>
                  <span className="inline-flex items-center gap-1.5 rounded-md bg-black/[0.05] px-2 py-0.5 text-[11px] font-medium italic dark:bg-white/[0.06]">
                    <SonarFileGlyph kind={activeFile.kind} className="h-3 w-3" />
                    <span className="truncate">{activeFile.name}</span>
                  </span>
                </div>

                <div className="flex flex-1 flex-col items-center justify-center p-5 text-center">
                  <div className="flex w-full max-w-[216px] flex-col items-center justify-center rounded-xl border border-[#EBECEF] bg-[#F6F7F8] px-4 py-5 dark:border-[#222429] dark:bg-[#141517]">
                    <SonarFileGlyph kind={activeFile.kind} className="h-8 w-8" />
                    <span className={cn("mt-2.5 max-w-full truncate text-xs font-medium", SONAR.textPrimary)}>
                      {activeFile.name}
                    </span>
                    <span className={cn("mt-0.5 font-mono text-[10px]", SONAR.textMuted)}>
                      {activeFile.meta}
                    </span>
                  </div>
                  <p className={cn("mt-3 text-[11px]", SONAR.textMuted)}>
                    {data.openLocalFeel}
                  </p>
                </div>

                <div className="flex justify-center pb-3">
                  <SonarPreviewFAB
                    activeId="preview"
                    items={[
                      { id: "preview", label: zh ? "预览" : "Preview", icon: "eye" },
                      { id: "meta", label: zh ? "元信息" : "Info", icon: "info" },
                      { id: "more", label: zh ? "更多" : "More", icon: "more" },
                    ]}
                  />
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </SectionFrame>
  );
}
