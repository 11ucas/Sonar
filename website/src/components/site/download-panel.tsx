"use client";

import { useEffect, useRef, useState, type KeyboardEvent } from "react";
import { CopyButton } from "./copy-button";
import { ArrowUpRightIcon, ChevronDownIcon, DownloadIcon } from "./icons";
import { PlatformIcon } from "./platform-icon";
import type { DesktopOS, DownloadOS, SiteContent } from "@/lib/content";
import { ALPHA_URL, RELEASES_URL } from "@/lib/site";
import {
  detectPlatformSync,
  fetchReleaseSet,
  getDownloadUrl,
  refinePlatform,
  type DetectedPlatform,
  type PlatformArch,
  type ReleaseInfo,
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
  const userSelectedRef = useRef(false);

  useEffect(() => {
    let active = true;
    const detected = detectPlatformSync();
    setPlatform(detected);
    if (detected.os !== "unknown") {
      setOs(detected.os);
      setArch(defaultArch(detected.os, detected));
    }
    void refinePlatform(detected).then((refined) => {
      if (!active) return;
      setPlatform(refined);
      if (!userSelectedRef.current && refined.os !== "unknown") {
        setOs(refined.os);
        setArch(defaultArch(refined.os, refined));
      }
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
  const channels: Array<{ id: "stable" | "latest"; label: string; release: ReleaseInfo }> =
    hasLatest
      ? [
          { id: "stable", label: copy.channelStable, release: releases.stable },
          { id: "latest", label: copy.channelLatest, release: releases.latest },
        ]
      : [{ id: "stable", label: copy.channelStable, release: releases.stable }];

  function selectOs(next: DownloadOS) {
    userSelectedRef.current = true;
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
            aria-controls={`download-panel-${item}`}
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

      <div className="download-panels">
        {OS_ORDER.map((item) => {
          const desktop = isDesktop(item);
          const archs = desktop ? copy.archs[item] : [];
          const panelArch = item === os ? arch : defaultArch(item, platform);
          const current = platform?.os === item;
          const url = item === "ios" ? null : getDownloadUrl(release, item, panelArch);
          const selectedArchLabel = desktop
            ? archs.find((option) => option.id === panelArch)?.label ?? ""
            : "";
          const fileHint = desktop
            ? `${selectedArchLabel} · ${copy.fileHints[item]}`
            : item === "android"
              ? copy.fileHints.android
              : "";

          return (
            <section
              key={item}
              id={`download-panel-${item}`}
              className={cx("download-os-panel", os === item && "is-active")}
              role="tabpanel"
              aria-labelledby={`download-tab-${item}`}
              data-os={item}
            >
              <div className="download-body">
                <div className="download-main">
                  <div className="download-os-head">
                    <PlatformIcon os={item} width={24} height={24} />
                    <div>
                      <h3>{copy.tabs[item]}</h3>
                      <p>{copy.requirements[item]}</p>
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
                        {archs.map((archItem) => (
                          <button
                            key={archItem.id}
                            type="button"
                            className="segment"
                            aria-pressed={panelArch === archItem.id}
                            onClick={() => {
                              userSelectedRef.current = true;
                              setOs(item);
                              setArch(archItem.id);
                            }}
                          >
                            {archItem.label}
                          </button>
                        ))}
                      </div>
                    </div>
                  ) : null}

                  {item === "ios" ? (
                    <p className="download-ios-status">{copy.primary.ios}</p>
                  ) : url ? (
                    <a className="button button-primary download-primary" href={url}>
                      <DownloadIcon width={18} height={18} />
                      {copy.primary[item]}
                    </a>
                  ) : (
                    <span
                      className="button button-primary download-primary is-disabled"
                      aria-disabled="true"
                    >
                      {copy.unavailable}
                    </span>
                  )}

                  {fileHint ? <p className="download-hint">{fileHint}</p> : null}
                  {item === "android" ? <p className="download-note">{copy.androidNote}</p> : null}
                  {item === "ios" ? <p className="download-note">{copy.iosNote}</p> : null}

                  {item !== "ios" ? (
                    <div className="download-all-links">
                      <span className="field-label">{copy.allDownloads}</span>
                      {channels.map((option) => (
                        <div key={option.id} className="download-all-group">
                          <p className="download-all-version">
                            {option.label} · v{option.release.version}
                          </p>
                          <ul>
                            {desktop ? (
                              archs.map((archItem) => {
                                const href = getDownloadUrl(option.release, item, archItem.id);
                                return (
                                  <li key={archItem.id}>
                                    {href ? (
                                      <a href={href}>
                                        <span>{archItem.label}</span>
                                        <small>{copy.fileHints[item]}</small>
                                      </a>
                                    ) : (
                                      <span className="download-all-unavailable">
                                        {copy.unavailable}
                                      </span>
                                    )}
                                  </li>
                                );
                              })
                            ) : (
                              <li>
                                {(() => {
                                  const href = getDownloadUrl(option.release, "android", "arm64");
                                  return href ? (
                                    <a href={href}>
                                      <span>{copy.primary.android}</span>
                                      <small>{copy.fileHints.android}</small>
                                    </a>
                                  ) : (
                                    <span className="download-all-unavailable">
                                      {copy.unavailable}
                                    </span>
                                  );
                                })()}
                              </li>
                            )}
                          </ul>
                        </div>
                      ))}
                    </div>
                  ) : null}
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
                  <p>{copy.install.notes[item]}</p>
                  {item === "macos" ? (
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
            </section>
          );
        })}
      </div>
    </div>
  );
}
