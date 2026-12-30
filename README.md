<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="packaging/logo-dark.svg" />
    <source media="(prefers-color-scheme: light)" srcset="packaging/logo-light.svg" />
    <img alt="SONAR" src="packaging/logo-light.svg" height="52" />
  </picture>
</h1>

<p align="center">
  <strong>Beyond Finder — your native workspace for every device, cloud and AI agent.</strong>
</p>

<p align="center">
  Go + MyGo native GPU UI · macOS / Windows / Linux · Android &amp; iOS read-only endpoints · ~180 ms cold start · ~137 MiB RSS · 47.9 MiB single binary
</p>

<p align="center">
  <strong>English</strong> · <a href="README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <a href="https://mysonar.app/">Website</a> ·
  <a href="https://mysonar.app/features/">All features</a> ·
  <a href="https://github.com/11ucas/Sonar/releases">Download</a> ·
  <a href="https://mysonar.app/alpha/">Alpha builds</a> ·
  <a href="https://mysonar.app/mcp">MCP Gateway</a> ·
  <a href="CHANGELOG.en.md">Changelog</a> · <a href="CHANGELOG.md">简体中文</a>
</p>

<p align="center">
  <img src="docs/readme/en/v1-hero.jpg" alt="Sonar workspace with Locations & Devices and native Markdown preview" width="960" />
</p>

## Why Sonar?

Your files are scattered across laptops, servers, NAS boxes, cloud buckets, phones and AI tools. Sonar brings them into **one fast, native window**: consistent across every desktop, with unified multi-device access, all-native preview and editing, undoable operations, a secure MCP file gateway for AI clients and native OS mounting for S3 and Sonar Connect / Daemon storage.

The desktop app is rendered natively with Go and [MyGo](https://mygo.run/zh) — no Electron, no Chromium. Android and iOS share endpoints reuse one Go core, so credentials, permissions and audit data stay in one place.

## Existing capabilities × 1.0 additions

Sonar 1.0 keeps the native 0.x workspace foundation and adds the release-level capabilities below. See the [full feature manual](https://mysonar.app/features/) and [changelog](CHANGELOG.en.md).

| Area | Existing foundation | Added or rebuilt in 1.0 |
| --- | --- | --- |
| Native desktop | Go + MyGo native GPU UI, no Electron or Chromium, single `CGO_ENABLED=0` executable | Performance gates and cross-platform hotpath measurements; Brotli-compressed embedded PDFium WASM; 10k-directory batching and FSEvents optimizations |
| Unified access | Local drives, zero-deploy SSH / SFTP, Sonar Connect, six object-storage presets plus custom S3, Android share endpoint | Pure-Go SMB2/3 and WebDAV, `~/.ssh/config` import, multi-hop ProxyJump, known_hosts / SHA256 trust and keychain credentials, `rclone.conf` import, unified Locations & Devices, iOS 17+ TestFlight endpoint |
| Workbench & operations | Tabs and up to four split panes, Quick Jump (`/` `#` `?` `@host` `@all`), Dev Mode, Sonar Sync, Finder tags and OS integration | `$` command panel and Provider Exec, Workspaces and Staging Area redesign, optional local semantic search, persistent operation log with cross-session rollback, transfer hardening, Compare / Apply engine, shared policy and `operation_logs` audit |
| Preview & editing | Built-in previews and editors for Markdown, code / JSON, PDF, Office, images, audio / video and archives using the old built-in WebView plugins | 100% native MyGo preview and editing with zero built-in WebView: three-state Markdown, PDFium WASM, native Word / Excel / CSV / TSV, standalone image editor with undo / redo and Save As, native audio / video, code editor with no 4 MiB limit |
| Security & automation | Credentials in the system keychain, per-device access, iCloud CloudOnly protection | AI secure file gateway (MCP), native OS Mount for S3 and Sonar Connect / Daemon, hardcoded 8-category sensitive-path denylist where only Sonar control-plane paths are never exemptible and other categories accept `denylist_exceptions` (exact / prefix / glob) |

## What's new in 1.0

- **Native OS Mount**: mount S3 and Sonar Connect / Daemon devices as native disks on macOS 26+ (FSKit), Windows 10/11 (official WinFsp) and Linux (fuse3), with copy-on-write staging and explicit conflict protection.
- **AI Agent secure file gateway (MCP)**: Claude Code, Codex CLI, Cursor and Claude Desktop access local files, remote hosts, NAS, cloud storage and phone endpoints like local files — off and read-only by default, protected by a hardcoded 8-category sensitive-path denylist, local IPC and local audit.
- **More devices and storage**: SMB2/3, WebDAV, `~/.ssh/config` import, ProxyJump, known_hosts verification, keychain credentials, unified network host model, `rclone.conf` import and iOS 17+ TestFlight endpoint.
- **Workbench depth and trustworthy operations**: Workspaces, `$` command panel with policy guard, persistent operation log with cross-session rollback, operation timeline, throttled / checksummed transfers, provider-agnostic Compare / Apply engine and shared policy / audit.
- **100% native preview and editing**: built-in previews and editors for Markdown, code / JSON, PDF, Word, Excel, CSV / TSV, images, audio, video and archives no longer mount the old built-in WebView plugins.
- **Optional local semantic search**: Ollama or OpenAI-compatible embeddings, off by default, incremental indexing and no bundled model; blends into `?` content search with automatic keyword fallback.

## Core capabilities

### 1. Native GPU performance: fast, lean and consistent

Go and MyGo draw the desktop UI directly on the GPU. No Electron memory overhead, no bundled Chromium; macOS, Windows and Linux share one interaction model and shortcut set, and the app builds with `CGO_ENABLED=0` into a single executable.

| Measured on Apple M1 Pro / 32 GB / macOS 27.3.1 / Go 1.27.4 (2026-12-26) | Result |
| --- | --- |
| Cold start to first frame (fresh data dir, median) | **~180 ms** |
| Idle memory 5 s after launch | **~137 MiB RSS** |
| Fuzzy search over 200,000 paths (core engine, p50 / p95) | **9.6 / 11.4 ms** |
| Release binary size (`CGO_ENABLED=0`, compressed PDFium and embedded plugins) | **47.9 MiB** |

> Performance is protected by CI baselines and hot-path guards ([docs/perf-gate.md](docs/perf-gate.md)). The same document records cross-platform hotpath measurements on macOS arm64, Ubuntu 26.04 arm64 and Windows 11 arm64. Actual numbers depend on machine, library size and runtime state.

### 2. Every device and cloud in one entry

Open **Locations & Devices** in the sidebar and browse local folders, remote hosts, phones and cloud buckets like local directories. Locations and devices share one add dialog; remote favorites merge into the top Favorites list with host badges.

| Connection | Highlights |
| --- | --- |
| **SSH / SFTP** | Zero-deploy access; import `~/.ssh/config`, multi-hop ProxyJump, known_hosts / TOFU SHA256 fingerprint verification with change warnings, encrypted key passphrases and passwords in the system keychain |
| **SMB / WebDAV** | Pure-Go SMB2/3 with read, write, rename and delete; WebDAV over HTTP / HTTPS with Basic or Bearer credentials; shared host model and credentials |
| **Sonar Connect** | Persistent link or QR pairing; same-LAN mTLS direct preferred, automatic fallback to the official or self-hosted relay; Android 13+ and iOS 17+ read-only share endpoints |
| **Object storage** | AWS S3, Cloudflare R2, Alibaba Cloud OSS, Tencent Cloud COS, Qiniu Kodo, Volcengine TOS, plus MinIO / Ceph / custom S3; conditional writes and public / temporary URLs |
| **rclone import** | Preview and import supported S3-family, SFTP, SMB and WebDAV devices from `rclone.conf`; credentials go to the system keychain |

<p align="center">
  <img src="docs/readme/en/v1-connect.jpg" alt="Locations & Devices with SSH, SMB, WebDAV, Sonar Connect and object storage" width="960" />
</p>

### 3. 100% native preview and in-place editing

Every built-in preview and editor is painted natively with MyGo and uses **zero built-in WebView**. PDF renders through embedded PDFium (WebAssembly), not a WebView. Third-party preview plugins in `~/.config/sonar/plugins/` and CLI adapters in `config.toml` remain extensible.

| Format | Highlights |
| --- | --- |
| **Markdown** | Native preview, native WYSIWYG and source editing — three states. Preview supports GFM tables, task lists, callouts, footnotes, code highlighting, outline and collapsible frontmatter; formulas show TeX source and Mermaid shows a highlighted code block. WYSIWYG supports regular GFM rich text; fragments that cannot round-trip losslessly — frontmatter, footnotes, callouts, raw HTML, formulas and Mermaid — stay as editable source boxes. MDX, reference-style links or documents over 256 KB fall back to the native source editor as a whole inside WYSIWYG with a clear reason. No page scripts execute |
| **Code & JSON** | Native MyGo editor for dozens of languages and configs across local, SSH, SMB, WebDAV and object storage; no 4 MiB limit; BOM / CRLF preserved; external-change conflict checks; JSON format / minify |
| **PDF** | Embedded PDFium (WebAssembly): streamed Range loading for large remote files, unembedded CJK fonts, thumbnails, outline, full-text search, text copy, zoom, dark invert and encrypted PDFs |
| **Word / Excel / CSV / TSV** | Native Word rendering with paragraph styles, lists, merged / nested tables, images, links, outline (collapsed by default), search and zoom; virtual-grid Excel with multiple sheets, sort / filter, frozen header, merged cells and TSV copy; virtualized CSV / TSV |
| **Images** | Preview supports zoom, pan, rotate, 1:1 and two-stage clarity. The standalone native editor supports rotate, flip, crop, resize, format conversion, compression, undo / redo and Save As while preserving EXIF / ICC |
| **Audio & video** | Native players for local and remote streams with seek, playback speed, volume / mute, fullscreen and shortcuts; remote video falls back to a temporary download if needed |
| **Archives & extras** | Multi-column archive browsing without extraction (`.zip`, `.tar.gz`, `.7z`, `.rar`), read-only WeChat `.dat` resources with image / audio / video previews, third-party preview plugins and CLI adapters |

Windows WebView2 Runtime and Linux WebKitGTK 4.1 are used **only** for optional third-party HTML preview plugins; built-in previews and editing do not depend on them.

<p align="center">
  <img src="docs/readme/en/v1-preview.jpg" alt="Native Excel preview in Sonar" width="960" />
</p>

### 4. Cross-machine workflow

- **Tabs and free split layouts**: up to four independent directory panes with vertical, horizontal and drag-to-edge splits; previews split right or down for side-by-side comparison.
- **Quick Jump (`Cmd/Ctrl+K`)**: `/` folders · `#` macOS Finder tags · `?` file contents · `@host` / `@all` paired-device federated search · `$` command. Optional local semantic search (Ollama or OpenAI-compatible embeddings, off by default, incremental, no bundled model) blends into `?` with automatic keyword fallback.
- **`$` command panel**: run a command on the current local or SSH device / directory, stream output to a read-only tab and save it as a reusable tool action. Execution goes through the policy / confirmation gate and audit log; Provider Exec v1 covers local and SSH only.
- **Workspaces**: collect files and folders from any host into one virtual directory; a two-step editor with a dual-list member picker auto-connects offline hosts.
- **Staging Area**: a compact bottom grid to collect files across local, remote and cloud folders with multi-select, select-all, marquee and return; drag out to move, return without touching the source.
- **Dev Mode**: opening a `.git` folder enables tree view, hidden files and a right-hand Dev sidebar for branches, worktrees, Changes diffs, GitHub PRs via `gh` and default code editing.
- **Sonar Sync**: one-way folder sync from your machine to paired S3 / SSH / Sonar Connect targets with automatic reconnect and resume, backed by the Compare / Apply engine.
- **Finder tags & OS integration**: native macOS color tags with batch editing, shared clipboard with Finder / Explorer, Open With routing, in-app Trash restore / empty and checksum-verified cross-volume moves.

<p align="center">
  <img src="docs/readme/en/v1-quickjump.jpg" alt="Quick Jump with folder, tag, content, device and command prefixes" width="960" />
</p>

### 5. Operations you can undo and audit

- **Persistent operation log & rollback**: records moves, deletes, overwrites and transfers; query and undo them across sessions with a table + detail drawer timeline, search, pagination and hover undo.
- **Transfer hardening**: bandwidth limits, post-transfer checksums, persistent queue history and retry recovery.
- **Compare / Apply engine & hash confidence**: powers Sonar Sync and safe file operations with provider-agnostic recursive comparison, filters, confidence levels, two-phase execution, checksums, retries, idempotency and rollback — explicitly distinguishing strong content hashes from weak size + mtime checks.
- **Shared policy & audit**: MCP, Provider Exec, transfer, file operations, Sync and rollback reuse the local policy guard and `operation_logs` audit store.
- **Credentials & privacy**: passwords and keys live in the system keychain; CloudOnly iCloud files are never downloaded silently by preview, Sync or MCP.

<p align="center">
  <img src="docs/readme/en/v1-history.jpg" alt="Operation history with cross-session undo drawer" width="960" />
</p>

### 6. AI Agent secure file gateway (MCP)

`sonar mcp` lets **Claude Code, Codex CLI, Cursor and Claude Desktop** access local files, SSH, SMB, WebDAV, object storage, Sonar Connect and phone share endpoints **just like local files** over standard MCP — with permissions, sensitive-path protection and audit controlled by Sonar.

Quick start after enabling **Settings → AI Gateway (MCP)**:

```bash
sonar mcp --when-closed=launch     # default: bridge to the desktop; launch tray-only Sonar if needed
sonar mcp --when-closed=headless   # desktop-free isolated read-only stdio engine
sonar mcp --when-closed=error      # fail when Sonar desktop is not running

# Register with Claude Code or Codex CLI
claude mcp add --transport stdio --scope user sonar -- sonar mcp --when-closed=launch
codex mcp add sonar -- sonar mcp --when-closed=launch

# Headless when MCP is disabled in config: opt in read-only for this session
SONAR_MCP_HEADLESS_ROOTS="$HOME/Documents,$HOME/Projects" \
  sonar mcp --when-closed=headless --allow-headless-roots
```

On Linux without `DISPLAY` or `WAYLAND_DISPLAY`, omitting `--when-closed` defaults to `headless`. When MCP is disabled in config, `--allow-headless-roots` is required to enable one-session read-only access to the configured index roots plus any extra roots supplied by `SONAR_MCP_HEADLESS_ROOTS`. Headless mode never opens the whole disk automatically.

- **Off by default, read-only by default**: grant access per device and per folder. The global mode defaults to `read_only`; the current tool surface is read-only apart from Staging Area references. Write access requires policy `safe_write` plus a `read_write` host, and Provider Exec v1 still covers only local / SSH directories.
- **Local-only transport, optional loopback HTTP**: macOS / Linux use a `0600` Unix Domain Socket and Windows uses a Named Pipe. Optional Streamable HTTP binds `127.0.0.1` only and validates `Host`, `Origin` and a Bearer token on every request.
- **Five client configurations**:

| Client | Config target | Setup |
| --- | --- | --- |
| Claude Code | `~/.claude.json` | `claude mcp add --transport stdio --scope user sonar -- sonar mcp --when-closed=launch` |
| Codex CLI | `~/.codex/config.toml` | `codex mcp add sonar -- sonar mcp --when-closed=launch` |
| Cursor | `~/.cursor/mcp.json` | Add the `sonar` stdio server shown on [/mcp](https://mysonar.app/mcp) |
| Claude Desktop | macOS: `~/Library/Application Support/Claude/claude_desktop_config.json`<br>Windows: `%APPDATA%\Claude\claude_desktop_config.json`<br>Linux: `~/.config/Claude/claude_desktop_config.json` | Add the `sonar` stdio server and restart Claude Desktop |
| Generic stdio / Headless | Any stdio MCP client or Linux server | `SONAR_MCP_HEADLESS_ROOTS="$HOME/Documents,$HOME/Projects" sonar mcp --when-closed=headless --allow-headless-roots` |

- **Six tools**: `sonar_list_hosts` (authorized hosts), `sonar_search` (guarded search, default 20 / max 50 hits), `sonar_list_dir` (guarded directories, archive members, virtual WeChat listings), `sonar_stat` (metadata), `sonar_read_file` (budgeted multi-format read) and `sonar_space_stage` (add / list / remove Staging Area references without changing source files).
- **Four resources**: `sonar://hosts`, `sonar://space`, `sonar://host/{host_id}/{path}` and `sonar://wechat/{filter}`.
- **Hardcoded sensitive-path security model**: paths are normalized, symlink-resolved and classified before reaching any provider, and sensitive paths are blocked before the allowlist. Eight hardcoded categories cover Sonar control plane, SSH, cloud / git credentials, keychains / password managers, browser secrets, `.env` / private keys / certificates, system directories and remote credential directories. Only Sonar's own control-plane directories and `config.toml` are never exemptible; other categories accept `denylist_exceptions` entries with exact paths, prefixes or shell globs (`*`, `?`, `[]`), and exceptions can never bypass the control plane.
- **Audit and budgeted reads**: every allow, deny and error writes to `operation_logs` (`source = "mcp"`) and is visible under **Settings → AI Gateway (MCP) → Audit**. `sonar_read_file` reads text / code, Markdown, CSV, Excel, Word, PDF, images, archive members and WeChat `.dat` within byte / line / page / resolution budgets; returned content is marked `untrusted_content`, and CloudOnly files are not downloaded silently.

See the [MCP setup and security documentation](docs/configuration.md#ai-网关mcp) and [mysonar.app/mcp](https://mysonar.app/mcp).

<p align="center">
  <img src="docs/readme/en/v1-mcp.jpg" alt="AI Gateway (MCP) settings with allowed folders and configured AI clients" width="960" />
</p>

### 7. Native OS Mount

Mount **S3** and **Sonar Connect / Daemon** devices as native filesystems so Finder, Explorer, terminals and any app can read and write them like local disks. The master switch in **Settings → Mount** is off by default.

| Platform | Requirement | Notes |
| --- | --- | --- |
| **macOS 26+** | FSKit file system extension | Ships signed / notarized inside Sonar.app; enable under System Settings → General → Login Items & Extensions → File System Extensions. macOS 13–15 has no Mount |
| **Windows 10/11** | Official **WinFsp** | Sonar detects WinFsp and guides installation when you enable the switch (at most one UAC, never silent); disabling only unmounts Sonar mounts |
| **Linux** | `fuse3` (`fusermount3`) | Regular users mount and unmount without root |
| **Android / iOS** | — | Mount is not provided |

- **Writable with copy-on-write staging**: commit on fsync / flush / close / rename / unmount. Conflicts return explicit errors and **never silently overwrite**; Connect validates modification time and S3 uses ETag `If-Match` / `If-None-Match` with a HEAD pre-check fallback for compatible endpoints. Failed commits keep staged data; default staging quota is 1 GiB per mount; crashed leftovers are detected for cleanup or recovery.
- **Limits**: S3 has no atomic rename / move and returns `ENOTSUP`; read-only connections stay read-only.
- **CLI**: `sonar mount <device> <mountpoint> [--read-only]`, `sonar mount list [--json]`, `sonar unmount [--force] <mountpoint>`, `sonar mount doctor`.

See the full [Mount guide](docs/mount.md).

<p align="center">
  <img src="docs/readme/en/v1-mount.jpg" alt="S3 bucket mounted as a native disk" width="960" />
</p>

## More thoughtful details

- **Liquid Glass components**: settings, toolbar, dialogs and editors use an open-source MyGo Liquid Glass component module with real backdrop refraction and spring motion.
- **WeChat assets**: optional read-only browsing and export of WeChat app image assets.
- **iCloud protection**: CloudOnly items are never silently downloaded by previews, Sync or MCP reads.
- **Alpha and Pre-version channels**: on-demand Alpha builds per feature branch; Pre-version candidates go through the full multi-platform Release Gate before stable release.

## Install

Stable builds are on [Releases](https://github.com/11ucas/Sonar/releases). Test builds are on the [Alpha page](https://mysonar.app/alpha/).

| Platform | Requirements | Package |
| --- | --- | --- |
| macOS | macOS 13+ (Mount requires 26+); arm64 / amd64 | `.dmg`, `.zip` |
| Windows | Windows 10/11; Mount requires official WinFsp | installer `.exe` (recommended), portable `.zip` |
| Linux | GTK 3; Mount requires `fuse3` | `.tar.gz` |
| Android | Android 13+ | `.apk`, read-only Sonar Connect endpoint; no Mount |
| iOS | iOS 17+, iPhone &amp; iPad | read-only Sonar Connect endpoint via TestFlight; no public invite link, no Mount |

Built-in previews and editing do **not** require WebView2 or WebKitGTK. Windows WebView2 Runtime and Linux WebKitGTK 4.1 are only used for optional third-party HTML preview plugins.

**Code signing**: Windows releases are code-signed through the SignPath Foundation program. **Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org).** macOS releases are signed with an Apple Developer ID and notarized by Apple. See the [Code signing policy](CODE_SIGNING_POLICY.md) and [Privacy policy](docs/privacy.md).

**macOS** — recommended install script:

```bash
curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash
```

macOS builds are signed with a Developer ID and notarized by Apple, so `.dmg` and `.zip` open without Gatekeeper warnings. Upgrading from an older ad-hoc build requires granting system permissions such as Full Disk Access once more. See [macOS signing](docs/macos-signing.md).

**Windows** — run `Sonar-<version>-windows-<arch>-setup.exe` and follow the wizard. It installs per user (no admin rights), creates Start Menu and optional desktop shortcuts, registers the uninstaller under **Settings → Apps**, and includes `sonar-cli.exe` for command-line use. The portable `.zip` still works by extracting and running `sonar.exe`.

**Linux** — extract the archive and run the install script; `--with-daemon` also enables a `systemd --user` service.

```bash
sudo apt install libgtk-3-0   # use libgtk-3-0t64 on Ubuntu 24.04+
./install.sh
```

For Mount on Linux, install `fuse3` and make sure `/dev/fuse` is available. `libwebkit2gtk-4.1-0` is only needed for optional third-party HTML preview plugins.

### Build from source

Requires Go 1.27.4 or newer.

```bash
make build        # outputs bin/sonar
./bin/sonar [start-directory]
```

## Usage

- Press `Cmd/Ctrl+L` to type a path, `Cmd/Ctrl+K` for Quick Jump, `Cmd/Ctrl+/` for all shortcuts.
- **Locations & Devices** in the sidebar holds local locations and remote devices; click a remote device to open it in the current tab. Add locations and devices from the header **+** button or **Settings → Devices**; see [Remote devices and object storage](docs/remote-hosts.md).
- Enable **Settings → Sonar Connect** to generate a persistent link and QR code; same-LAN peers upgrade to mTLS direct automatically.
- Opening a folder containing `.git` enters Dev Mode.
- Enable **Settings → AI Gateway (MCP)** to authorize devices / folders for AI clients; see [Configuration](docs/configuration.md#ai-网关mcp).
- Enable **Settings → Mount** to configure S3 / Sonar Connect mounting; see [Mount](docs/mount.md).

Command line:

```bash
sonar search --in ~/Documents "report"                          # search
sonar mcp --when-closed=launch                                  # MCP gateway for AI clients
sonar mcp --when-closed=headless                                # desktop-free read-only MCP engine
sonar mount doctor                                              # check Mount prerequisites
sonar mount <device> <mountpoint>                               # mount S3 / Connect (writable when supported)
sonar daemon --listen 0.0.0.0:9842 --name nas --pair             # run a daemon on a remote machine
sonar daemon --connect                                          # expose this machine via Sonar Connect
```

On Windows, use `sonar-cli.exe` (or `sonar.exe` from an existing terminal).

## Configuration

Settings live in `config.toml` — shortcuts, self-hosted Sonar Connect relay, preview plugins, tool actions, Mount and AI gateway options. Most are also editable in Settings. For example:

```toml
[shortcuts]
quick_jump = ["CmdOrCtrl+K"]
rename = ["F2", ""]
```

See the [configuration guide](docs/configuration.md) for MCP, semantic search, policy / audit and tool actions.

## Documentation

- [All features](https://mysonar.app/features/) · [MCP gateway](https://mysonar.app/mcp)
- [Architecture](docs/architecture.md)
- [Remote devices and object storage](docs/remote-hosts.md)
- [Configuration (MCP, semantic search, tool actions)](docs/configuration.md)
- [Native OS Mount](docs/mount.md)
- [Shared policy and operation / audit records](docs/policy-and-audit.md)
- [Performance gate](docs/perf-gate.md)
- [macOS code signing and notarization](docs/macos-signing.md) · [Windows code signing](docs/windows-signing.md)
- [Android build](android/README.md) · [iOS app](ios/README.md) · [Sonar Connect relay](connectivity/README.md)
- [Changelog (English)](CHANGELOG.en.md) · [更新日志（简体中文）](CHANGELOG.md)

## Contributing

Issues and pull requests are welcome. Read [AGENTS.md](AGENTS.md) first: it describes the full workflow — open an Issue, branch from the target base as `feat/<name>-<date>` or `fix/<name>-<date>`, add a note under `.changesets/`, push and let Actions open the PR. For release cadence and CI, see [docs/development.md](docs/development.md).

## License

Sonar 1.0 is released under the [Apache-2.0](LICENSE) license; earlier releases remain MIT. See [NOTICE](NOTICE) for attribution and third-party components.
