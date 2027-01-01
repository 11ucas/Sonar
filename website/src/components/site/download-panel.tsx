"use client";

import { useEffect, useRef, useState, type KeyboardEvent } from "react";
import { CopyButton } from "./copy-button";
import { ArrowUpRightIcon, ChevronDownIcon, DownloadIcon } from "./icons";
import { PlatformIcon } from "./platform-icon";
import type { DesktopOS, DownloadOS, SiteContent } from "@/lib/content";
import {
  ALPHA_URL,
  RELEASES_URL,
} from "@/lib/site";
import {
  detectPlatformSync,
  fetchReleaseSet,
  getDownloadUrl,
  refinePlatform,
  type DetectedPlatform,
  type PlatformArch,
  type ReleaseSet,
} from "@/lib/releases";
import { cx } from "@/lib/utils";

const OS_ORDER: DownloadOS[] = ["macos", "windows", "linux", "android", "ios"];

function isDesktop(os: DownloadOS): os is DesktopOS {
  return os === "macos" || os === "windows" || os === "linux";
}

function defaultArch(os: DownloadOS, platform: DetectedPlatform | null): PlatformArch {
  if (!isDesktop(os)) return "x64";
  if (platform?.os === os) return platform.arch;
  return os === "macos" ? "arm64" : "x64";
}

interface DownloadPanelProps {
  copy: SiteContent["download"];
  releaseSet: ReleaseSet;
}

export function DownloadPanel({ copy, releaseSet }: DownloadPanelProps) {
  const [releases, setReleases] = useState(releaseSet);
  const [channel, setChannel] = useState<"stable" | "latest">("stable");
  const [platform, setPlatform] = useState<DetectedPlatform | null>(null);
  const [os, setOs] = useState<DownloadOS>("macos");
  const [arch, setArch] = useState<PlatformArch>("arm64");
  const tabRefs = useRef<Record<string, HTMLButtonElement | null>>({});

  useEffect(() => {
    let active = true;
    const detected = detectPlatformSync();
    setPlatform(detected);
    if (detected.os !== "unknown") {
      setOs(detected.os);
      setArch(defaultArch(detected.os, detected));
    }
    void refinePlatform(detected).then((refined) => {
      if (active) setPlatform(refined);
    });
    void fetchReleaseSet().then((remote) => {
      if (active && remote) setReleases(remote);
    });
    return () => {
      active = false;
    };
  }, []);

  const hasLatest = releases.latest.tag !== releases.stable.tag;
  const release = channel === "latest" && hasLatest ? releases.latest : releases.stable;
  const desktop = isDesktop(os);
  const archs = desktop ? copy.archs[os] : [];
  const current = platform?.os === os;
  const url = os === "ios" ? null : getDownloadUrl(release, os, arch);

  function selectOs(next: DownloadOS) {
    setOs(next);
    setArch(defaultArch(next, platform));
  }

  function onTabKeyDown(event: KeyboardEvent<HTMLButtonElement>, index: number) {
    let dir = 0;
    if (event.key === "ArrowRight") dir = 1;
    else if (event.key === "ArrowLeft") dir = -1;
    else if (event.key === "Home") {
      event.preventDefault();
      selectOs(OS_ORDER[0]);
      tabRefs.current[OS_ORDER[0]]?.focus();
      return;
    } else if (event.key === "End") {
      event.preventDefault();
      const last = OS_ORDER[OS_ORDER.length - 1];
      selectOs(last);
      tabRefs.current[last]?.focus();
      return;
    }
    if (!dir) return;
    event.preventDefault();
    const next = OS_ORDER[(index + dir + OS_ORDER.length) % OS_ORDER.length];
    selectOs(next);
    tabRefs.current[next]?.focus();
  }

  const selectedArchLabel = desktop
    ? archs.find((item) => item.id === arch)?.label ?? ""
    : "";
  const fileHint = desktop
    ? `${selectedArchLabel} · ${copy.fileHints[os]}`
    : os === "android"
      ? copy.fileHints.android
      : "";

  return (
    <div className="download-panel">
      <div className="download-tabs" role="tablist" aria-label={copy.eyebrow}>
        {OS_ORDER.map((item, index) => (
          <button
            key={item}
            ref={(node) => {
              tabRefs.current[item] = node;
            }}
            type="button"
            role="tab"
            id={`download-tab-${item}`}
            aria-selected={os === item}
            aria-controls="download-tabpanel"
            tabIndex={os === item ? 0 : -1}
            className="download-tab"
            onClick={() => selectOs(item)}
            onKeyDown={(event) => onTabKeyDown(event, index)}
          >
            <PlatformIcon os={item} width={17} height={17} />
            <span>{copy.tabs[item]}</span>
          </button>
        ))}
      </div>

      <div
        className="download-body"
        id="download-tabpanel"
        role="tabpanel"
        aria-labelledby={`download-tab-${os}`}
      >
        <div className="download-main">
          <div className="download-os-head">
            <PlatformIcon os={os} width={24} height={24} />
            <div>
              <h3>{copy.tabs[os]}</h3>
              <p>{copy.requirements[os]}</p>
            </div>
            {current ? (
              <span className="current-flag">
                <span className="current-dot" aria-hidden />
                {copy.currentLabel}
              </span>
            ) : null}
          </div>

          {desktop ? (
            <div className="download-arch">
              <span className="field-label">{copy.archLabel}</span>
              <div className="segmented" role="group" aria-label={copy.archLabel}>
                {archs.map((item) => (
                  <button
                    key={item.id}
                    type="button"
                    className="segment"
                    aria-pressed={arch === item.id}
                    onClick={() => setArch(item.id)}
                  >
                    {item.label}
                  </button>
                ))}
              </div>
            </div>
          ) : null}

          {os === "ios" ? (
            <p className="download-ios-status">{copy.primary.ios}</p>
          ) : url ? (
            <a className="button button-primary download-primary" href={url}>
              <DownloadIcon width={18} height={18} />
              {copy.primary[os]}
            </a>
          ) : (
            <span className="button button-primary download-primary is-disabled" aria-disabled="true">
              {copy.unavailable}
            </span>
          )}

          {fileHint ? <p className="download-hint">{fileHint}</p> : null}
          {os === "android" ? <p className="download-note">{copy.androidNote}</p> : null}
          {os === "ios" ? <p className="download-note">{copy.iosNote}</p> : null}
        </div>

        <aside className="download-meta">
          <div>
            <span className="field-label">{copy.channelLabel}</span>
            <div className="version-row">
              <span className="version-number">v{release.version}</span>
            </div>
            {hasLatest ? (
              <div className="channel-toggle" role="group" aria-label={copy.channelLabel}>
                <button
                  type="button"
                  className="channel-button"
                  aria-pressed={channel === "stable"}
                  onClick={() => setChannel("stable")}
                >
                  {copy.channelStable}
                </button>
                <button
                  type="button"
                  className="channel-button"
                  aria-pressed={channel === "latest"}
                  onClick={() => setChannel("latest")}
                >
                  {copy.channelLatest}
                </button>
              </div>
            ) : null}
          </div>
          <div className="download-links">
            <a href={RELEASES_URL} target="_blank" rel="noopener noreferrer">
              {copy.links.all}
              <ArrowUpRightIcon width={15} height={15} />
            </a>
            <a href={ALPHA_URL} target="_blank" rel="noopener noreferrer">
              {copy.links.alpha}
              <ArrowUpRightIcon width={15} height={15} />
            </a>
          </div>
        </aside>
      </div>

      <details className="download-install">
        <summary>
          <span>{copy.install.title}</span>
          <ChevronDownIcon width={17} height={17} />
        </summary>
        <div className="install-content">
          <p>{copy.install.notes[os]}</p>
          {os === "macos" ? (
            <div className="command-box">
              <code>{copy.install.macCommand}</code>
              <CopyButton
                text={copy.install.macCommand}
                label={copy.install.copy}
                copiedLabel={copy.install.copied}
              />
            </div>
          ) : null}
        </div>
      </details>
    </div>
  );
}
