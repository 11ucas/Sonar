"use client";

import { useState } from "react";
import { AnimatePresence, motion } from "framer-motion";
import {
  ArrowLeftRight,
  Cloud,
  Folder,
  Maximize2,
  QrCode,
  Radio,
  Sparkles,
  Terminal,
  X,
} from "lucide-react";
import { showcaseByLang, type ScenarioItem } from "@/lib/showcase";
import { cn } from "@/lib/utils";
import { AutoMedia } from "../media";
import { useSite } from "../site-provider";
import { SectionFrame } from "./section-frame";
import { SONAR } from "./sonar-ui";

/**
 * Authentic Desktop "添加设备 → Sonar Connect (用手机扫码)" modal
 * paired with authentic Android Compose monochrome "连接" screen (ConnectScreen.kt).
 */
function AndroidPairingRealMock() {
  const { lang, assets, openLightbox } = useSite();
  const zh = lang === "zh";
  const ui = showcaseByLang[lang].scenarios.androidPairUi;
  const scenario = showcaseByLang[lang].scenarios.items.find(
    (item) => item.id === "desktop-android",
  )!;

  return (
    <div className="grid grid-cols-1 items-stretch gap-4 sm:grid-cols-12">
      {/* Left: Authentic Sonar Desktop "添加设备" Modal (matches 04-storage-presets.png) */}
      <div
        className={cn(
          "flex flex-col justify-between rounded-[14px] border border-[#DCDFE4] bg-[#FFFFFF] p-5 text-[#141518] shadow-[0_20px_50px_-20px_rgba(0,0,0,0.2)] sm:col-span-7 dark:border-[#2A2C32] dark:bg-[#16171A] dark:text-[#ECEEF1] dark:shadow-[0_24px_60px_-20px_rgba(0,0,0,0.85)]",
        )}
      >
        <div>
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2 text-[14px] font-semibold">
              <Radio className="h-4 w-4 text-[#9A9EA8]" />
              <span>{zh ? "添加设备" : "Add Device"}</span>
            </div>
            <span className="flex h-6 w-6 items-center justify-center rounded-full border border-[#DCDFE4] text-[#8C919C] dark:border-[#2A2C32] dark:text-[#666A73]">
              <X className="h-3.5 w-3.5" />
            </span>
          </div>

          {/* Real 3-Card Host Type Selector */}
          <div className="mt-4 grid grid-cols-3 gap-2">
            <div className="relative flex flex-col items-center gap-1.5 rounded-lg border border-[#3B3E46] bg-black/[0.04] py-2.5 text-center dark:bg-white/[0.06]">
              <span className="absolute right-2 top-2 h-1.5 w-1.5 rounded-full bg-[#4C7BF0]" />
              <Radio className="h-4 w-4 text-[#4C7BF0]" />
              <span className="text-[11px] font-medium">Sonar Connect</span>
            </div>
            <div className="flex flex-col items-center gap-1.5 rounded-lg border border-[#EBECEF] py-2.5 text-center opacity-60 dark:border-[#26282D]">
              <Cloud className="h-4 w-4" />
              <span className="text-[11px]">{zh ? "对象存储" : "Storage"}</span>
            </div>
            <div className="flex flex-col items-center gap-1.5 rounded-lg border border-[#EBECEF] py-2.5 text-center opacity-60 dark:border-[#26282D]">
              <Terminal className="h-4 w-4" />
              <span className="text-[11px]">SSH / SFTP</span>
            </div>
          </div>

          {/* Sub-mode pill: 用手机扫码 */}
          <div className="mt-3.5 flex items-center justify-between rounded-lg border border-[#EBECEF] bg-[#F6F7F8] p-1 text-[11px] dark:border-[#26282D] dark:bg-[#0D0E10]">
            <span className="flex-1 rounded-md py-1 text-center text-[#8C919C] dark:text-[#666A73]">
              {zh ? "粘贴邀请链接" : "Paste invite link"}
            </span>
            <span className="flex-1 rounded-md bg-white py-1 text-center font-medium text-[#141518] shadow-sm dark:bg-[#26282D] dark:text-[#ECEEF1]">
              {zh ? "用手机扫码" : "Scan with phone"}
            </span>
          </div>

          {/* One-time Pairing QR */}
          <div className="mt-4 flex flex-col items-center rounded-xl border border-[#EBECEF] bg-[#F6F7F8] py-4 dark:border-[#222429] dark:bg-[#0D0E10]">
            <div className="rounded-xl bg-white p-2.5 text-[#0D0E10] shadow-sm ring-1 ring-black/10">
              <QrCode className="h-24 w-24 stroke-[1.5]" />
            </div>
            <div className="mt-2.5 flex items-center gap-1.5 font-mono text-[11px] text-[#3FB978]">
              <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-[#3FB978]" />
              <span>{ui.qrStatus}</span>
            </div>
          </div>
        </div>

        <div className="mt-4 flex items-center justify-between">
          <button
            type="button"
            onClick={() => openLightbox(assets.devices, scenario.title)}
            className="inline-flex items-center gap-1.5 text-xs text-[#5A5E68] hover:text-[#141518] dark:text-[#9A9EA8] dark:hover:text-[#ECEEF1]"
          >
            <Maximize2 className="h-3.5 w-3.5" />
            <span>{scenario.watchVideoLabel}</span>
          </button>
          <span className="rounded-lg bg-[#141518] px-3 py-1.5 text-xs font-medium text-white dark:bg-[#ECEEF1] dark:text-[#0D0E10]">
            {zh ? "等待手机确认" : "Waiting for phone"}
          </span>
        </div>
      </div>

      {/* Right: Authentic Android Compose Monochrome ConnectScreen.kt */}
      <div className="flex flex-col justify-between rounded-[24px] border-[3px] border-[#DCDFE4] bg-[#F6F7F8] p-4 text-[#141518] shadow-lg sm:col-span-5 dark:border-[#2A2C32] dark:bg-[#0D0E10] dark:text-[#ECEEF1]">
        <div>
          {/* Phone notch indicator */}
          <div className="mx-auto mb-3 h-1 w-12 rounded-full bg-black/15 dark:bg-white/15" />
          <div className="text-[20px] font-semibold tracking-tight">
            {zh ? "连接" : "Connect"}
          </div>

          {/* ActiveHero card from ConnectScreen.kt */}
          <div className="mt-3 rounded-2xl border border-[#DCDFE4] bg-[#FFFFFF] p-3.5 dark:border-[#222429] dark:bg-[#141517]">
            <div className="flex items-center justify-between">
              <span className="inline-flex items-center gap-1.5 text-xs font-semibold">
                <span className="h-2 w-2 rounded-full bg-[#3FB978]" />
                <span>{zh ? "正在共享" : "Sharing active"}</span>
              </span>
              <span className="rounded-full bg-[#3FB978]/15 px-2 py-0.5 font-mono text-[10px] text-[#3FB978]">
                {zh ? "局域网直连" : "LAN direct"}
              </span>
            </div>
            <p className={cn("mt-1.5 text-[11px]", SONAR.textSecondary)}>
              {zh ? "已连接：MacBook Pro" : "Connected: MacBook Pro"}
            </p>
          </div>

          {/* 已开放目录 card from ConnectScreen.kt */}
          <div className={cn("mt-3.5 px-1 text-[11px] font-medium", SONAR.textMuted)}>
            {zh ? "已开放目录" : "Shared folders"}
          </div>
          <div className="mt-1.5 overflow-hidden rounded-2xl border border-[#DCDFE4] bg-[#FFFFFF] dark:border-[#222429] dark:bg-[#141517]">
            {[
              { title: zh ? "照片与视频" : "Photos & Videos", perm: zh ? "仅可阅读" : "Read-only" },
              { title: "Download", perm: zh ? "电脑可读写" : "Read & write" },
              { title: zh ? "音乐与音频" : "Audio", perm: zh ? "仅可阅读" : "Read-only" },
            ].map((row, idx) => (
              <div
                key={row.title}
                className={cn(
                  "flex items-center justify-between px-3 py-2.5 text-xs",
                  idx > 0 && "border-t border-[#EBECEF] dark:border-[#1F2125]",
                )}
              >
                <span className="flex items-center gap-2 font-medium">
                  <Folder className="h-3.5 w-3.5 text-[#9A9EA8]" />
                  <span>{row.title}</span>
                </span>
                <span className={cn("text-[10px]", SONAR.textMuted)}>{row.perm}</span>
              </div>
            ))}
            <div className="border-t border-[#EBECEF] py-2 text-center text-[11px] font-medium dark:border-[#1F2125]">
              {zh ? "管理目录" : "Manage folders"}
            </div>
          </div>
        </div>

        <div className="mt-3 text-center font-mono text-[10px] text-[#666A73]">
          Sonar Android · Jetpack Compose + Go Core
        </div>
      </div>
    </div>
  );
}

export function ScenariosSection() {
  const { lang, assets, openLightbox } = useSite();
  const data = showcaseByLang[lang].scenarios;
  const [activeId, setActiveId] = useState<ScenarioItem["id"]>("mac-win");

  const active = data.items.find((item) => item.id === activeId) ?? data.items[0];

  return (
    <SectionFrame
      id="scenarios"
      eyebrow={data.eyebrow}
      title={data.title}
      subtitle={data.subtitle}
    >
      {/* Scenario Switcher Tabs */}
      <div className="flex flex-wrap gap-2" role="tablist" aria-label={data.title}>
        {data.items.map((item) => {
          const isSelected = item.id === active.id;
          return (
            <button
              key={item.id}
              type="button"
              role="tab"
              aria-selected={isSelected}
              onClick={() => setActiveId(item.id)}
              className={cn(
                "inline-flex items-center gap-2 rounded-xl border px-4 py-2.5 text-sm font-medium transition-all",
                isSelected
                  ? "border-foreground bg-foreground text-background shadow-sm"
                  : "border-border/80 bg-card text-muted-foreground hover:border-border hover:text-foreground",
              )}
            >
              <ArrowLeftRight className="h-3.5 w-3.5" />
              <span>{item.tabLabel}</span>
            </button>
          );
        })}
      </div>

      {/* Scenario Detail Stage */}
      <AnimatePresence mode="wait">
        <motion.div
          key={active.id}
          initial={{ opacity: 0, y: 10 }}
          animate={{ opacity: 1, y: 0 }}
          exit={{ opacity: 0, y: -8 }}
          transition={{ duration: 0.2 }}
          className="mt-6 grid grid-cols-1 items-start gap-6 lg:grid-cols-12"
        >
          {/* Left: Pain + 3 Crisp Steps */}
          <div className="flex flex-col justify-between rounded-2xl border border-border/80 bg-card p-6 lg:col-span-5">
            <div>
              <span className="inline-flex items-center gap-1.5 rounded-full border border-border bg-muted/50 px-3 py-1 font-mono text-[11px] font-medium text-foreground">
                <Sparkles className="h-3 w-3 text-muted-foreground" />
                <span>{active.badge}</span>
              </span>
              <h3 className="mt-4 font-heading text-xl font-semibold leading-snug text-foreground">
                {active.title}
              </h3>
              <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
                {active.pain}
              </p>

              <ol className="mt-6 space-y-4">
                {active.steps.map((step) => (
                  <li key={step.step} className="flex items-start gap-3.5">
                    <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-border bg-muted/60 font-mono text-xs font-semibold text-foreground">
                      {step.step}
                    </span>
                    <div>
                      <div className="text-sm font-semibold text-foreground">
                        {step.title}
                      </div>
                      <p className="mt-0.5 text-xs leading-relaxed text-muted-foreground">
                        {step.desc}
                      </p>
                    </div>
                  </li>
                ))}
              </ol>
            </div>

            <div className="mt-6 flex flex-wrap gap-2 border-t border-border/60 pt-4">
              {active.highlights.map((chip) => (
                <span
                  key={chip}
                  className="rounded-full border border-border/80 bg-muted/40 px-2.5 py-1 text-xs font-medium text-foreground"
                >
                  {chip}
                </span>
              ))}
            </div>
          </div>

          {/* Right: Visual Stage — Real Desktop+Android UI Mock or Frameless Real Video */}
          <div className="lg:col-span-7">
            {active.id === "desktop-android" ? (
              <AndroidPairingRealMock />
            ) : (
              <div className={cn(SONAR.window)}>
                <button
                  type="button"
                  onClick={() => openLightbox(assets.devices, active.title)}
                  className="group relative block w-full overflow-hidden text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                >
                  <AutoMedia
                    media={assets.devices}
                    alt={active.title}
                    lazy
                    className="aspect-[1200/764] w-full object-cover object-top transition-transform duration-500 group-hover:scale-[1.01]"
                  />
                </button>
                <div className={cn("flex items-center justify-between gap-3 border-t px-4 py-2.5 text-xs", SONAR.borderSubtle, SONAR.textSecondary)}>
                  <span className="truncate">{active.visualHint}</span>
                  <button
                    type="button"
                    onClick={() => openLightbox(assets.devices, active.title)}
                    className="inline-flex shrink-0 items-center gap-1 rounded-md border border-border px-2.5 py-1 text-[11px] font-medium text-foreground hover:bg-muted"
                  >
                    <Maximize2 className="h-3 w-3" />
                    <span>{active.watchVideoLabel}</span>
                  </button>
                </div>
              </div>
            )}
          </div>
        </motion.div>
      </AnimatePresence>
    </SectionFrame>
  );
}
