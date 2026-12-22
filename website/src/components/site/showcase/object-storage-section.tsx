"use client";

import { useState } from "react";
import {
  Check,
  ChevronUp,
  Cloud,
  Database,
  Globe,
  Link2,
  Maximize2,
  Radio,
  Server,
  ShieldCheck,
  Terminal,
  X,
} from "lucide-react";
import { showcaseByLang, type StorageProviderDemo } from "@/lib/showcase";
import { cn, copyText } from "@/lib/utils";
import { useSite } from "../site-provider";
import { SectionFrame } from "./section-frame";
import {
  SONAR,
  SonarFileGlyph,
  SonarPreviewFAB,
  SonarSidebar,
  SonarTopbar,
} from "./sonar-ui";

function providerGlyph(id: StorageProviderDemo["id"]) {
  if (id === "aws") return <Database className="h-3.5 w-3.5 text-[#D9A14A]" />;
  if (id === "r2") return <Globe className="h-3.5 w-3.5 text-[#9A9EA8]" />;
  if (id === "custom") return <Server className="h-3.5 w-3.5 text-[#9A9EA8]" />;
  return <Cloud className="h-3.5 w-3.5 text-[#9A9EA8]" />;
}

export function ObjectStorageSection() {
  const { lang, assets, openLightbox } = useSite();
  const zh = lang === "zh";
  const data = showcaseByLang[lang].storage;
  const [selectedId, setSelectedId] = useState<StorageProviderDemo["id"]>("r2");
  const [selectedFileIndex, setSelectedFileIndex] = useState(1);
  const [copiedMode, setCopiedMode] = useState<"public" | "temp" | null>(null);

  const provider =
    data.providers.find((item) => item.id === selectedId) ?? data.providers[0];
  const activeFile = provider.files[selectedFileIndex] ?? provider.files[0];

  const handleCopyLink = async (mode: "public" | "temp") => {
    const cleanName = activeFile.name.replace(/\/$/, "");
    const url =
      mode === "public"
        ? `${provider.publicBase}/${cleanName}`
        : `${provider.publicBase}/${cleanName}?X-Amz-Expires=3600&X-Amz-Signature=9f3a...`;
    await copyText(url);
    setCopiedMode(mode);
    window.setTimeout(() => setCopiedMode(null), 1600);
  };

  return (
    <SectionFrame
      id="storage"
      eyebrow={data.eyebrow}
      title={data.title}
      subtitle={data.subtitle}
      tinted
    >
      <div className="grid grid-cols-1 items-stretch gap-5 lg:grid-cols-12">
        {/* Left: Authentic Sonar "添加设备 → 对象存储" Modal (1:1 from 04-storage-presets.png) */}
        <div className="flex flex-col justify-between rounded-[14px] border border-[#DCDFE4] bg-[#FFFFFF] p-5 text-[#141518] shadow-[0_20px_50px_-20px_rgba(0,0,0,0.18)] lg:col-span-5 dark:border-[#2A2C32] dark:bg-[#16171A] dark:text-[#ECEEF1] dark:shadow-[0_24px_60px_-20px_rgba(0,0,0,0.85)]">
          <div>
            {/* Modal Title Row */}
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-2 text-[14px] font-semibold">
                <Cloud className="h-4 w-4 text-[#9A9EA8]" />
                <span>{zh ? "添加设备" : "Add Device"}</span>
              </div>
              <span className="flex h-6 w-6 items-center justify-center rounded-full border border-[#DCDFE4] text-[#8C919C] dark:border-[#2A2C32] dark:text-[#666A73]">
                <X className="h-3.5 w-3.5" />
              </span>
            </div>

            {/* Real 3-Card Type Row (matches 04-storage-presets.png) */}
            <div className="mt-4 grid grid-cols-3 gap-2">
              <div className="flex flex-col items-center gap-1.5 rounded-lg border border-[#EBECEF] py-2.5 text-center opacity-55 dark:border-[#26282D]">
                <Radio className="h-4 w-4" />
                <span className="text-[11px]">Sonar Connect</span>
              </div>
              <div className="relative flex flex-col items-center gap-1.5 rounded-lg border border-[#3B3E46] bg-black/[0.04] py-2.5 text-center dark:bg-white/[0.06]">
                <span className="absolute right-2 top-2 h-1.5 w-1.5 rounded-full bg-[#4C7BF0]" />
                <Cloud className="h-4 w-4 text-[#4C7BF0]" />
                <span className="text-[11px] font-medium">
                  {zh ? "对象存储" : "Object Storage"}
                </span>
              </div>
              <div className="flex flex-col items-center gap-1.5 rounded-lg border border-[#EBECEF] py-2.5 text-center opacity-55 dark:border-[#26282D]">
                <Terminal className="h-4 w-4" />
                <span className="text-[11px]">SSH / SFTP</span>
              </div>
            </div>

            {/* Real Dropdown List of Cloud Providers */}
            <div className={cn("mt-4 text-[11px] font-medium", SONAR.textSecondary)}>
              {zh ? "存储服务商" : "Storage provider"}
            </div>
            <div className="mt-1.5 flex items-center justify-between rounded-lg border border-[#DCDFE4] bg-[#F6F7F8] px-3 py-2 text-xs font-medium dark:border-[#2A2C32] dark:bg-[#1E2025]">
              <span className="flex items-center gap-2">
                {providerGlyph(provider.id)}
                <span>{provider.name}</span>
              </span>
              <ChevronUp className="h-3.5 w-3.5 opacity-60" />
            </div>

            <div className="mt-1.5 overflow-hidden rounded-xl border border-[#DCDFE4] bg-[#FFFFFF]/95 p-1 shadow-lg backdrop-blur-xl dark:border-[#32353C] dark:bg-[#1E2025]/95">
              {data.providers.map((item) => {
                const active = item.id === provider.id;
                return (
                  <button
                    key={item.id}
                    type="button"
                    onClick={() => {
                      setSelectedId(item.id);
                      setSelectedFileIndex(1);
                      setCopiedMode(null);
                    }}
                    className={cn(
                      "flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 text-left text-[12px] transition-colors",
                      active
                        ? "bg-black/[0.07] font-medium text-[#141518] dark:bg-white/[0.09] dark:text-[#ECEEF1]"
                        : "text-[#5A5E68] hover:bg-black/[0.04] dark:text-[#9A9EA8] dark:hover:bg-white/[0.05]",
                    )}
                  >
                    <span className="flex items-center gap-2">
                      {providerGlyph(item.id)}
                      <span>{item.name}</span>
                    </span>
                    <span className="flex items-center gap-2">
                      <span className="font-mono text-[10px] opacity-65">{item.region}</span>
                      {active ? <Check className="h-3.5 w-3.5" /> : null}
                    </span>
                  </button>
                );
              })}
            </div>
          </div>

          {/* Endpoint + Modal Footer Buttons (matches real white primary button in 04-storage-presets.png) */}
          <div className="mt-4">
            <div className="rounded-lg border border-[#EBECEF] bg-[#F6F7F8] px-3 py-2 font-mono text-[11px] dark:border-[#222429] dark:bg-[#0D0E10]">
              <div className="truncate">{provider.endpoint}</div>
              <div className="mt-1 flex items-center gap-1.5 text-[10px] text-[#3FB978]">
                <ShieldCheck className="h-3 w-3 shrink-0" />
                <span>
                  {provider.conditionalWrite
                    ? data.conditionalOn
                    : data.conditionalPrecheck}
                </span>
              </div>
            </div>

            <div className="mt-3 flex items-center justify-between gap-2">
              <div className="flex items-center gap-1.5">
                <button
                  type="button"
                  onClick={() => openLightbox(assets.storagePresets, data.presetsShotLabel)}
                  className="inline-flex items-center gap-1 rounded-md border border-[#DCDFE4] px-2 py-1 text-[11px] text-[#5A5E68] hover:text-[#141518] dark:border-[#2A2C32] dark:text-[#9A9EA8] dark:hover:text-[#ECEEF1]"
                >
                  <Maximize2 className="h-3 w-3" />
                  <span>{data.presetsShotLabel}</span>
                </button>
                <button
                  type="button"
                  onClick={() => openLightbox(assets.storageBrowse, data.browseShotLabel)}
                  className="inline-flex items-center gap-1 rounded-md border border-[#DCDFE4] px-2 py-1 text-[11px] text-[#5A5E68] hover:text-[#141518] dark:border-[#2A2C32] dark:text-[#9A9EA8] dark:hover:text-[#ECEEF1]"
                >
                  <Maximize2 className="h-3 w-3" />
                  <span>{data.browseShotLabel}</span>
                </button>
              </div>
              <span className="rounded-lg bg-[#141518] px-3 py-1.5 text-xs font-medium text-white dark:bg-[#ECEEF1] dark:text-[#0D0E10]">
                {zh ? "连接对象存储" : "Connect"}
              </span>
            </div>
          </div>
        </div>

        {/* Right: Authentic Sonar Cloud Bucket Window (1:1 from 04-storage-browse.png) */}
        <div className={cn(SONAR.window, "flex flex-col lg:col-span-7")}>
          <div className="flex flex-1 flex-col sm:flex-row">
            <div className="hidden sm:flex">
              <SonarSidebar
                lang={lang}
                deviceName={`${provider.badge} · ${provider.bucket}`}
                deviceOs="unknown"
                cloudMode
                activeNav="home"
              />
            </div>

            <div className="flex min-w-0 flex-1 flex-col">
              <SonarTopbar tabs={[`/${provider.bucket}/`]} />

              <div className="flex flex-1 flex-col justify-between px-3 pb-3">
                <div>
                  <div
                    className={cn(
                      "grid grid-cols-[1fr_auto_auto] items-center gap-4 border-b px-2.5 py-1.5 text-[11px]",
                      SONAR.borderSubtle,
                      SONAR.textMuted,
                    )}
                  >
                    <span>{zh ? "名称 ↑" : "Name ↑"}</span>
                    <span>{zh ? "大小" : "Size"}</span>
                    <span className="hidden sm:inline">{zh ? "添加时间" : "Updated"}</span>
                  </div>

                  <div className="mt-1 space-y-0.5">
                    {provider.files.map((file, idx) => {
                      const selected = idx === selectedFileIndex;
                      return (
                        <button
                          key={file.name}
                          type="button"
                          onClick={() => {
                            setSelectedFileIndex(idx);
                            setCopiedMode(null);
                          }}
                          className={cn(
                            "grid h-[34px] w-full grid-cols-[1fr_auto_auto] items-center gap-4 rounded-md px-2.5 text-left text-[13px] transition-colors",
                            selected ? SONAR.rowActive : SONAR.rowHover,
                          )}
                        >
                          <span className="flex min-w-0 items-center gap-2.5">
                            <SonarFileGlyph kind={file.kind} />
                            <span className="truncate font-medium">{file.name}</span>
                          </span>
                          <span className={cn("font-mono text-[11px]", SONAR.textMuted)}>
                            {file.size}
                          </span>
                          <span className={cn("hidden font-mono text-[11px] sm:inline", SONAR.textMuted)}>
                            {file.updated}
                          </span>
                        </button>
                      );
                    })}
                  </div>
                </div>

                {/* Authentic Bottom External Link / Preview Panel */}
                <div
                  className={cn(
                    "mt-5 rounded-xl border p-3.5",
                    SONAR.borderSubtle,
                    "bg-[#F6F7F8] dark:bg-[#141517]",
                  )}
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="inline-flex items-center gap-1.5 rounded-md bg-black/[0.05] px-2 py-0.5 text-[11px] font-medium italic dark:bg-white/[0.06]">
                      <SonarFileGlyph kind={activeFile.kind} className="h-3 w-3" />
                      <span>{activeFile.name}</span>
                    </span>
                    <span className={cn("font-mono text-[10px]", SONAR.textMuted)}>
                      {provider.badge} · {provider.region}
                    </span>
                  </div>
                  <div className={cn("mt-2 truncate font-mono text-[11px]", SONAR.textSecondary)}>
                    {provider.publicBase}/{activeFile.name.replace(/\/$/, "")}
                  </div>
                  <div className="mt-3 flex flex-wrap items-center justify-between gap-2">
                    <SonarPreviewFAB
                      activeId={copiedMode ?? "preview"}
                      onSelect={(id) => {
                        if (id === "public" || id === "temp") void handleCopyLink(id);
                      }}
                      items={[
                        { id: "preview", label: zh ? "预览" : "Preview", icon: "eye" },
                        {
                          id: "public",
                          label: copiedMode === "public" ? data.copied : data.copyUrl,
                          icon: "custom",
                          customIcon:
                            copiedMode === "public" ? (
                              <Check className="h-3 w-3 text-[#3FB978]" />
                            ) : (
                              <Link2 className="h-3 w-3" />
                            ),
                        },
                        {
                          id: "temp",
                          label: copiedMode === "temp" ? data.copied : data.copyTempUrl,
                          icon: "custom",
                          customIcon:
                            copiedMode === "temp" ? (
                              <Check className="h-3 w-3 text-[#3FB978]" />
                            ) : (
                              <Link2 className="h-3 w-3" />
                            ),
                        },
                      ]}
                    />
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </SectionFrame>
  );
}
