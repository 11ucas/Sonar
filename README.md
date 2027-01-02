<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="packaging/logo-dark.svg" />
    <source media="(prefers-color-scheme: light)" srcset="packaging/logo-light.svg" />
    <img alt="SONAR" src="packaging/logo-light.svg" height="52" />
  </picture>
</h1>

<p align="center">
  <strong>Every file, one window — local, remote, cloud and AI in one native workspace.</strong>
</p>

<p align="center">
  Go + MyGo native GPU UI · Zero Electron · Zero built-in WebView · macOS / Windows / Linux · Android &amp; iOS read-only endpoints · ~180 ms cold start · ~137 MiB RSS · 47.9 MiB single binary
</p>

<p align="center">
  <strong>English</strong> · <a href="README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <a href="https://mysonar.app/">Website</a> ·
  <a href="https://mysonar.app/features/">Feature manual</a> ·
  <a href="https://mysonar.app/mcp/">MCP gateway</a> ·
  <a href="https://github.com/11ucas/Sonar/releases">Download</a> ·
  <a href="https://mysonar.app/alpha/">Alpha</a> ·
  <a href="CHANGELOG.en.md">Changelog</a> · <a href="CHANGELOG.md">简体中文</a>
</p>

<p align="center">
  <img src="docs/readme/en/v1-hero.jpg" alt="Sonar workspace with Locations &amp; Devices and native Markdown preview" width="960" />
</p>

Sonar brings local drives, remote hosts, NAS shares, cloud object storage, phones and AI clients into **one native desktop window**. Go and [MyGo](https://mygo.run/zh) draw the interface directly on the GPU — no Electron, no Chromium and no built-in WebView for previews. macOS, Windows, Linux and Android / iOS read-only endpoints share one Go core, so credentials, permissions and audit records stay in one place.

## Existing capabilities × 1.0 additions

| Area | Existing foundation | Added or rebuilt in 1.0 |
| --- | --- | --- |
| **Unified access** | Local folders, zero-deploy SSH / SFTP, Sonar Connect, 6 object-storage presets + custom S3, Android read-only endpoint | Pure-Go SMB2/3 &amp; WebDAV, `~/.ssh/config` import, multi-hop ProxyJump, `known_hosts` SHA256 verification, `rclone.conf` import, unified **Locations &amp; Devices**, iOS 17+ TestFlight read-only endpoint |
| **Native OS Mount** | — | Mount S3 and Sonar Connect / Daemon as native disks on macOS 26+ (FSKit), Windows 10/11 (WinFsp) and Linux (`fuse3`) with copy-on-write staging and explicit conflict guards |
| **AI Gateway (MCP)** | — | `sonar mcp` for Claude Code, Codex CLI, Cursor, Claude Desktop and generic stdio clients: off &amp; read-only by default, 8-category hardcoded sensitive-path denylist, local IPC and `operation_logs` audit |
| **Preview &amp; editing** | Built-in format previews through legacy WebView plugins | **100% native MyGo rendering with zero built-in WebView**: 3-state Markdown, PDFium WASM, native Word / Excel / CSV / TSV, standalone image editor, native audio / video, code editor with no 4 MiB cap |
| **Workbench &amp; trust** | Tabs, 4-pane splits, Quick Jump, Dev Mode, Sonar Sync, Finder tags &amp; OS integration | `$` command panel (local / SSH only), Workspaces, bottom Staging Area, optional local semantic search, persistent operation log &amp; cross-session rollback, Compare / Apply, shared policy &amp; audit |
| **Platform &amp; delivery** | Go + MyGo GPU rendering, single `CGO_ENABLED=0` binary | CI performance gate &amp; cross-platform hot-path baselines, Liquid Glass components, Linux / Daemon path-index fallback, resumable updates, SignPath / Developer ID signing, Apache-2.0 |

> Full capability boundaries and known limits live in the [online feature manual](https://mysonar.app/features/) and [v1.0 changelog](CHANGELOG.en.md).

## Core highlights

### 1. Unified access: every device and cloud in one entry

**Locations & Devices** merges local folders, remote hosts, object storage and mobile endpoints into one sidebar and shared add dialog, with host-badged favorites, drag-to-reorder, pinning and OS keychain credentials.

| Connection | Highlights |
| --- | --- |
| **SSH / SFTP** | Import `~/.ssh/config`, multi-hop ProxyJump, `known_hosts` / TOFU SHA256 verification with change warnings; login passwords and encrypted key passphrases go to the system keychain |
| **SMB 2/3 &amp; WebDAV** | Pure-Go SMB2/3 (read, write, rename, delete and capability downgrade reporting) and WebDAV (HTTP/HTTPS, Basic/Bearer) sharing one network host model and keychain store |
| **Object storage** | AWS S3, Cloudflare R2, Alibaba Cloud OSS, Tencent Cloud COS, Qiniu Kodo, Volcengine TOS + MinIO / Ceph / custom S3; conditional writes, public and temporary URLs; preview and import `rclone.conf` for S3-family, SFTP, SMB and WebDAV entries |
| **Sonar Connect** | Persistent link or QR pairing; same-LAN mTLS direct preferred, automatic fallback to the official or self-hosted relay; Android 13+ &amp; iOS 17+ read-only endpoints with revocable share scope |

<p align="center">
  <img src="docs/readme/en/v1-connect.jpg" alt="Locations &amp; Devices with SSH, SMB, WebDAV, Sonar Connect and object storage" width="960" />
</p>

### 2. Native OS Mount (new in 1.0)

Mount **S3** and **Sonar Connect / Daemon** devices as native filesystems so Finder, Explorer, terminals and any other app can read and write them like local volumes. The switch under **Settings → Mount** starts off by default.

| Platform | Requirement | Notes |
| --- | --- | --- |
| **macOS 26+** | FSKit file system extension | Ships signed and notarized inside `Sonar.app`; enable under System Settings → General → Login Items &amp; Extensions → File System Extensions. macOS 13–15 has no Mount |
| **Windows 10/11** | Official **WinFsp** | Sonar detects WinFsp and guides installation on enable (at most one UAC prompt, never silent); disabling only unmounts Sonar mounts |
| **Linux** | `fuse3` (`fusermount3`) | Pure-Go `go-fuse` v2; regular users mount and unmount without root |
| **Android / iOS** | — | Mount is not provided |

- **Writable with copy-on-write staging**: commit on fsync / flush / close / rename / unmount. Conflicts fail explicitly and **never silently overwrite**; Connect validates modification time and S3 uses ETag `If-Match` / `If-None-Match` with HEAD pre-check fallback for compatible endpoints. Failed commits keep staged data; the default quota is 1 GiB per mount; crashed leftovers can be cleaned or recovered.
- **Limits**: S3 and Sonar Connect / Daemon only; S3 has no atomic rename / move and returns `ENOTSUP`; read-only connections stay read-only.
- **CLI**: `sonar mount <device> <mountpoint> [--read-only]`, `sonar mount list [--json]`, `sonar unmount [--force] <mountpoint>`, `sonar mount doctor`. See [docs/mount.md](docs/mount.md).

<p align="center">
  <img src="docs/readme/en/v1-mount.jpg" alt="Native OS Mount settings and an S3 bucket mounted as a native disk" width="960" />
</p>

### 3. AI Agent secure file gateway — MCP (new in 1.0)

`sonar mcp` lets **Claude Code, Codex CLI, Cursor and Claude Desktop** reach local files, SSH, SMB, WebDAV, object storage, Sonar Connect and phone share endpoints over standard MCP — with every permission controlled locally by Sonar.

```bash
sonar mcp --when-closed=launch     # default on desktop: bridge the gateway, launching the tray if needed
sonar mcp --when-closed=headless   # isolated read-only stdio engine for Linux servers / no desktop
sonar mcp --when-closed=error      # fail if the desktop gateway is not running

claude mcp add --transport stdio --scope user sonar -- sonar mcp --when-closed=launch
codex mcp add sonar -- sonar mcp --when-closed=launch

SONAR_MCP_HEADLESS_ROOTS="$HOME/Documents,$HOME/Projects" \
  sonar mcp --when-closed=headless --allow-headless-roots
```

- **Off by default, read-only by default**: grant per device and directory. An 8-category hardcoded denylist blocks Sonar's control plane, `~/.ssh`, cloud / git credentials, keychains, browser secrets, `.env` / private keys, system directories and remote credential directories before allowlists; only Sonar control-plane directories and `config.toml` can never be exempted via `denylist_exceptions`.
- **Local transport, 6 tools, 4 resources, full audit**: `0600` Unix Domain Socket on macOS / Linux or Named Pipe on Windows; optional Streamable HTTP binds `127.0.0.1` and validates Host, Origin and Bearer Token. Tools: `sonar_list_hosts`, `sonar_search`, `sonar_list_dir`, `sonar_stat`, `sonar_read_file`, `sonar_space_stage`. Resources: `sonar://hosts`, `sonar://space`, `sonar://host/{host_id}/{path}`, `sonar://wechat/{filter}`. Every allow, deny and error writes to `operation_logs (source = mcp)` and is visible under **Settings → AI Gateway (MCP)**.
- **Budgeted reads and privacy**: text / code, Word, Excel / CSV, PDF, images, archive members and WeChat `.dat` share byte / line / page / resolution budgets; returned content is tagged `untrusted_content`; iCloud `CloudOnly` files are never silently downloaded.
- **Optional semantic search**: Ollama or OpenAI-compatible embeddings only, off by default, no bundled model, incremental indexing, automatic keyword fallback. See the [MCP manual](https://mysonar.app/mcp/) and [configuration](docs/configuration.md#ai-网关mcp).

<p align="center">
  <img src="docs/readme/en/v1-mcp.jpg" alt="AI Gateway (MCP) settings with allowed folders and configured AI clients" width="960" />
</p>

### 4. 100% native preview and editing (zero built-in WebView)

Every built-in preview and editor is drawn natively by MyGo on the GPU; PDF uses embedded **PDFium (WebAssembly)**, not a WebView. Windows WebView2 Runtime and Linux WebKitGTK 4.1 serve **optional third-party HTML preview plugins only**; third-party preview plugins in `~/.config/sonar/plugins/` and CLI adapters in `config.toml` remain extensible.

| Format | Highlights |
| --- | --- |
| **Markdown** | Preview, WYSIWYG and source in 3 states. GFM tables, task lists, callouts, footnotes, highlighted code, outline and collapsible frontmatter; formulas render as TeX source and Mermaid as a highlighted code block without executing page scripts. WYSIWYG keeps non-round-trippable fragments as editable source boxes; MDX, reference-style links or documents over 256 KB fall back to source as a whole with a clear reason |
| **Code &amp; JSON** | Native editing for dozens of languages and configs across local, SSH, SMB, WebDAV and object storage; removes the 4 MiB limit, preserves BOM / CRLF, checks external-change conflicts before save, and formats or minifies JSON |
| **PDF** | Embedded PDFium WASM with streaming Range loads for large remote files, unembedded CJK fonts, thumbnails, outline, full-text search, text copy, zoom, dark invert and encrypted PDFs |
| **Word / Excel / CSV / TSV** | Native Word layout with paragraph styles, lists, merged / nested tables, images, links, outline (collapsed by default), search and zoom; virtual-grid Excel with sheets, sort / filter, frozen header, merged cells and TSV copy; virtualized CSV / TSV |
| **Images** | Preview with zoom, pan, rotate, 1:1 and two-stage clarity; standalone native editor for rotate, flip, crop, resize, format conversion, compression, undo / redo and Save As while preserving **EXIF / ICC** |
| **Audio, video &amp; archives** | Native local / remote players with seek, speed, volume / mute, fullscreen and shortcuts (remote video falls back to a temporary download on failure); multi-column `.zip` / `.tar.gz` / `.7z` / `.rar` browsing without extraction; read-only WeChat `.dat` previews |

<p align="center">
  <img src="docs/readme/en/v1-preview.jpg" alt="Native Excel preview in Sonar" width="960" />
</p>

### 5. Cross-machine workbench and trustworthy operations

- **Quick Jump (`Cmd/Ctrl+K`) &amp; `$` command panel**: `/` folders · `#` Finder tags · `?` file contents · `@host` / `@all` federated search · `$` local or SSH command execution with streamed read-only output, reusable tool actions, policy / confirmation gate and audit.
- **Layouts, Workspaces, Staging &amp; Dev Mode**: up to 4 independent directory panes with vertical, horizontal and drag-to-edge splits, plus side-by-side preview splits; cross-host virtual **Workspaces** with dual-list member picker and offline reconnect; bottom **Staging Area** for cross-device collection (drag out to move, put back without touching the source); **Dev Mode** for Git repos (tree view, branches / worktrees, Changes diffs, GitHub PRs via `gh`).
- **Undoable, audited operations**: persistent operation log records moves, deletes, overwrites and transfers with cross-session rollback, table + detail drawer, search, pagination and hover undo; throttled and checksummed transfers with persistent queue history; provider-agnostic **Compare / Apply** engine behind Sonar Sync and safe operations, explicitly distinguishing strong content hashes from weak size + mtime checks.
- **One trust layer and native details**: Provider Exec, MCP, transfers, file operations, Sync and rollback share the local policy guard and `operation_logs`; passwords and keys stay in the system keychain; Finder / Explorer clipboard bridge, Open With routing, in-app Trash restore and checksum-verified cross-volume moves; iCloud `CloudOnly` files are never silently downloaded; opening `.git` enables Dev Mode automatically.

<p align="center">
  <img src="docs/readme/en/v1-quickjump.jpg" alt="Quick Jump with folder, tag, content, device and command prefixes" width="960" />
</p>

<p align="center">
  <img src="docs/readme/en/v1-history.jpg" alt="Operation history with cross-session undo drawer" width="960" />
</p>

### 6. Native GPU performance baseline

| Measured on Apple M1 Pro / 32 GB / macOS 27.3.1 / Go 1.27.4 (2026-12-26) | Result |
| --- | --- |
| Cold start to first frame (fresh data dir, median) | **~180 ms** |
| Idle memory 5 s after launch | **~137 MiB RSS** |
| Fuzzy search over 200,000 paths (core engine, p50 / p95) | **9.6 / 11.4 ms** |
| Release binary size (`CGO_ENABLED=0`, compressed PDFium and built-in plugins embedded) | **47.9 MiB** |

> CI baselines and cross-platform hot-path guards cover macOS arm64, Ubuntu 26.04 arm64 and Windows 11 arm64; see [docs/perf-gate.md](docs/perf-gate.md). Actual numbers depend on machine, library size and runtime state.

## Platform & engineering notes

- **Liquid Glass components**: settings, toolbar, dialogs and editors use an open-source MyGo Liquid Glass module with real backdrop refraction and spring motion; Reduce Transparency falls back to opaque surfaces and Reduce Motion disables animation.
- **Linux / Daemon path-index fallback**: Linux desktops and headless Daemons without a system index use a lightweight path-index fallback to restore global filename, directory, media and federated search.
- **Resumable updates**: in-app updates retry interrupted connections and resume with HTTP Range requests, fall back to a full download when Range is unsupported, use a 45-second idle timeout and support macOS system proxy settings including PAC.
- **Alpha and Pre-version channels**: on-demand Alpha builds per feature branch; Pre-version candidates pass the full multi-platform Release Gate before stable release.
- **Apache-2.0**: Sonar 1.0 is licensed under [Apache-2.0](LICENSE) and ships a [NOTICE](NOTICE) for attribution and third-party components; earlier releases remain available under MIT.

## Install

Download stable builds from [GitHub Releases](https://github.com/11ucas/Sonar/releases) or test builds from [mysonar.app/alpha](https://mysonar.app/alpha/).

| Platform | Requirements | Package |
| --- | --- | --- |
| **macOS** | macOS 13+ (Mount requires 26+); arm64 / amd64 | `.dmg`, `.zip` |
| **Windows** | Windows 10/11; WebView2 Runtime; Mount requires official WinFsp | installer `.exe` (recommended), portable `.zip` |
| **Linux** | GTK 3, WebKitGTK 4.1; Mount requires `fuse3` | `.tar.gz` |
| **Android** | Android 13+ | `.apk`, read-only Sonar Connect endpoint (no Mount) |
| **iOS** | iOS 17+, iPhone &amp; iPad | TestFlight read-only Sonar Connect endpoint (no public invite link; no Mount) |

**macOS one-line install**:

```bash
curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash
```

- **Windows**: run `Sonar-<version>-windows-<arch>-setup.exe` (per-user install, no admin rights, Start Menu and optional desktop shortcuts, uninstaller under Settings → Apps, includes `sonar-cli.exe`), or extract the portable `.zip` and run `sonar.exe`.
- **Linux**: extract the archive, install GTK 3 / WebKitGTK 4.1 (`libgtk-3-0` / `libwebkit2gtk-4.1-0`, or `libgtk-3-0t64` on Ubuntu 24.04+), then run `./packaging/linux/install.sh` (add `--with-daemon` for `systemd --user`); install `fuse3` and ensure `/dev/fuse` is available for Mount.
- **Code signing**: macOS builds are signed with an Apple Developer ID and notarized by Apple (upgrading from legacy ad-hoc builds requires re-granting Full Disk Access once; see [docs/macos-signing.md](docs/macos-signing.md)). Windows releases are signed through SignPath Foundation — **Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org)** ([CODE_SIGNING_POLICY.md](CODE_SIGNING_POLICY.md) · [docs/privacy.md](docs/privacy.md)).

### Build from source

Requires Go 1.27.4 or newer.

```bash
make build        # outputs bin/sonar
./bin/sonar [start-directory]
```

## Quick usage & CLI

- `Cmd/Ctrl+L` path input · `Cmd/Ctrl+K` Quick Jump · `Cmd/Ctrl+/` all shortcuts.
- Enable **Settings → Sonar Connect**, **Settings → AI Gateway (MCP)** or **Settings → Mount** on demand; Mount and MCP are off by default.
- Open a folder containing `.git` to enter Dev Mode. Settings live in `config.toml` — see [docs/configuration.md](docs/configuration.md).

```bash
sonar search --in ~/Documents "report"                          # fast search
sonar mcp --when-closed=launch                                  # MCP gateway for AI clients
sonar mount doctor                                              # check Mount prerequisites
sonar mount <device> <mountpoint>                               # mount S3 / Connect (writable when supported)
sonar daemon --connect                                          # expose this machine via Sonar Connect
```

On Windows, use `sonar-cli.exe` (or `sonar.exe` from an existing terminal).

## Documentation

- [Feature manual](https://mysonar.app/features/) · [MCP gateway guide](https://mysonar.app/mcp/) · [Architecture](docs/architecture.md) · [Remote devices &amp; object storage](docs/remote-hosts.md)
- [Configuration](docs/configuration.md) · [Policy &amp; audit](docs/policy-and-audit.md) · [Native OS Mount](docs/mount.md) · [Performance gate](docs/perf-gate.md)
- [macOS signing](docs/macos-signing.md) · [Windows signing](docs/windows-signing.md) · [Development workflow](docs/development.md)
- [Android](android/README.md) · [iOS](ios/README.md) · [Sonar Connect relay](connectivity/README.md)
- [Changelog (English)](CHANGELOG.en.md) · [更新日志（简体中文）](CHANGELOG.md)

## Contributing & License

Issues and PRs are welcome — read [AGENTS.md](AGENTS.md) for the Issue → branch → changeset → CI workflow, and [docs/development.md](docs/development.md) for release cadence.

```bash
make test    # unit tests
make e2e     # end-to-end tests
```

Sonar 1.0 is licensed under [Apache-2.0](LICENSE) (earlier releases remain MIT). Third-party components remain under their own licenses; see [NOTICE](NOTICE) and the license files in their directories.
