<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="packaging/logo-dark.svg" />
    <source media="(prefers-color-scheme: light)" srcset="packaging/logo-light.svg" />
    <img alt="SONAR" src="packaging/logo-light.svg" height="52" />
  </picture>
</h1>

<p align="center">
  <strong>Beyond Finder — your native file workspace across every device.</strong>
</p>

<p align="center">
  Go + MyGo Native GPU UI · macOS / Windows / Linux / Android · ~180 ms cold start · ~137 MiB RSS · 47.9 MiB single binary
</p>

<p align="center">
  <strong>English</strong> · <a href="README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <a href="https://mysonar.app/">Website</a> ·
  <a href="https://github.com/11ucas/Sonar/releases">Download</a> ·
  <a href="https://mysonar.app/alpha/">Alpha builds</a> ·
  <a href="https://mysonar.app/mcp">MCP Gateway</a> ·
  <a href="CHANGELOG.md">Changelog</a>
</p>

<p align="center">
  <img src="docs/readme/en/hero.gif" alt="Sonar desktop app in action" width="960" />
</p>

## Why Sonar?

Your files are scattered across a laptop, a Windows desktop, a NAS, Linux servers, cloud object storage and your phone — forcing you to jump between Finder, Explorer, SSH terminals, SFTP clients, cloud consoles and heavy editors just to move a file or edit two lines of config.

**Sonar brings them all into one native GPU window**: lightweight and consistent across platforms, with free split panes, in-place previews and editing, and millisecond global search via `Cmd/Ctrl+K`.

The desktop app renders natively on the GPU with Go and [MyGo](https://mygo.run/zh) — no Electron and no bundled Chromium. The Android share endpoint uses Kotlin and Jetpack Compose. Both share one Go core.

## Core Selling Points

### 1. Native GPU Rendering: Fast, Lean, Cross-Platform

No Electron memory overhead and no sluggish scrolling. Sonar draws its entire desktop interface natively on the GPU with Go and MyGo, mounting a single reused system WebView only when needed for rich previews and editing. Built with `CGO_ENABLED=0` into one self-contained executable with unified shortcuts across macOS, Windows and Linux.

| Measured on Apple M1 Pro / 32 GB / macOS 26.5.1 (re-measured 2026-12-20) | Result |
| --- | --- |
| Cold start to first frame (fresh data dir, median) | **~180 ms** |
| Idle memory after launch (5 s) | **~137 MiB RSS** |
| Fuzzy search over 200,000 paths (core engine, p50 / p95) | **9.6 / 11.4 ms** |
| Release binary size (`CGO_ENABLED=0`, compressed PDFium module and built-in plugins embedded) | **47.9 MiB** |

> Search uses the core engine over 200k synthetic paths (5 query types × 40 runs); actual numbers depend on machine, library size and runtime state.

<p align="center">
  <img src="docs/readme/en/01-platforms.png" alt="Sonar running natively on macOS, Windows and Linux" width="960" />
</p>

### 2. Multi-Device Access: One Entry Point for Every Machine

Add your **macOS, Windows, Linux and Android** devices and open them from **Locations & Devices** in the sidebar — remote files behave just like local folders, and network locations and devices share one add dialog:

- **Zero-deploy SSH / SFTP**: Reuse existing SSH keys or passwords to browse servers and NAS boxes, pin remote favorites, search and edit configs in place — no server agent required.
- **Sonar Connect**: Automatically prefers **LAN mTLS direct** on the same network (full local bandwidth, zero relay overhead) and falls back seamlessly to the official relay (`connect.mysonar.app`) or your self-hosted relay when away.

### 3. Real-World Device Flows: Scan or Paste a Link

- **Mac ⇄ Windows**: Enable **Settings → Sonar Connect** to get a persistent link and QR code; paste it once on the other desktop to pair. Enjoy LAN direct transfers, drag-and-drop copying and one-way folder sync with **Sonar Sync**.
- **Mac / Win ⇄ Android**: Open **Add Device → Sonar Connect → Scan with phone** on desktop, scan the one-time QR code from the Android app and approve only the folders you want to share — preview and export original photos wirelessly with no cables or MTP headaches. Android acts as a share endpoint only.
- **Local ⇄ Linux / NAS**: Connect over zero-install SSH/SFTP to inspect logs, edit configs with syntax highlighting and pull backups in one window.

<p align="center">
  <img src="docs/readme/en/04-devices.gif" alt="Switching to a remote device and browsing its files seamlessly" width="960" />
</p>

### 4. Multi-Cloud Object Storage: Major Global & Domestic Providers

Manage buckets across cloud providers without juggling browser consoles. Pick a built-in preset, enter your region ID and let Sonar derive the S3-compatible endpoint automatically:

| Providers | Built-in Capabilities |
| --- | --- |
| **AWS S3 & Cloudflare R2** | Local AWS Profile or key auth, atomic conditional-write protection (`If-Match`) enabled by default |
| **Alibaba Cloud OSS, Tencent Cloud COS, Qiniu Kodo, Volcengine TOS** | Auto-derived endpoints from region ID, custom VPC/acceleration/CNAME override, pre-check conflict protection |
| **MinIO / Ceph & Custom S3** | Path-style addressing, start prefix scoping and optional read-only mode |

Preview objects in place, upload and replace safely, store credentials in the system keychain, and configure **external URLs / temporary signed links** for one-click copying.

<p align="center">
  <img src="docs/readme/en/04-storage-presets.png" alt="Object storage provider presets" width="440" />
  &nbsp;
  <img src="docs/readme/en/04-storage-browse.png" alt="Browsing and previewing files in an object storage bucket" width="440" />
</p>

### 5. Multi-Tab & Free Split Layouts: Stop Juggling Windows

Organize assets, compare two files or move data across drives inside a single calm window:

- **Multi-Tab Workspace**: Spring-animated tab reordering, cross-pane tab dragging, and drop-a-folder onto the tab bar to open a new tab.
- **Free Directory Splits (up to 4 panes)**: Mix **vertical splits** and **horizontal splits** freely, or **drag any tab or folder to a pane edge** to split on the fly.
- **Split Previews**: Open multiple preview tabs and split the preview pane **right or down** to compare two documents, configs or images side by side.

### 6. Full-Format Preview & In-Place Editing

Inspect and edit everyday files right inside Sonar without waiting for heavy apps to launch:

| Capability | Highlights |
| --- | --- |
| **Native Markdown Preview & Editing** | Render Markdown with native MyGo views (headings, checklists, GFM tables, alerts, footnotes, code highlighting, images, outline, collapsible frontmatter) and edit in a native WYSIWYG editor or native source editor in one click, with encoding/EOL preservation and conflict checks. Formulas and Mermaid show as TeX/highlighted code without running page JavaScript; blocks WYSIWYG cannot lay out yet stay inline as editable source boxes, and whole-document fallbacks edit source inside WYSIWYG mode instead of disabling it |
| **In-Place Code & Config Editing** | Syntax-highlighted editing and saving for dozens of languages and configs (Go, TS, Python, YAML, TOML, JSON, Dockerfile) — works locally and over SSH/SFTP |
| **Multi-Column Archive Preview** | Click `.zip`, `.tar.gz`, `.7z` or `.rar` in List view to expand contents across columns and preview files inside without extracting first |
| **Dedicated Image Editor** | Open a standalone Liquid Glass editor from any image preview to **rotate, flip, crop, resize, convert formats and compress**, with undo/redo, Save As and full EXIF/ICC preservation |

Also includes built-in previews for **PDF, Word (.docx), Excel / CSV / TSV, JSON, audio and video**, extensible via third-party plugins in `~/.config/sonar/plugins/` or CLI adapters in `config.toml`.

<p align="center">
  <img src="docs/readme/en/03-preview.gif" alt="Switching between Markdown, code, table, PDF, archive and video previews" width="960" />
</p>

### 7. Millisecond Global Search: `Cmd/Ctrl+K` with Semantic Prefixes

macOS reuses Spotlight, Windows reuses Windows Search, and Linux / SSH / S3 search recursively inside folders — with **9.6 ms (p50)** fuzzy matching over 200,000 paths in the core engine. Optionally enable **Settings → Semantic Search** (Ollama or OpenAI-compatible embedding service, off by default) to blend semantic recall into `?` content search with snippets and graceful keyword fallback.

| Prefix | Filter | Example |
| --- | --- | --- |
| `/` | Folders only | `/design` |
| `#` | macOS Finder tags | `#important` |
| `?` | File contents | `?relay` |
| `@host` / `@all` | Paired device or federated search across all hosts | `@studio` / `@all release` |
| `$` | Run a command on the current device & directory (policy guarded, streamed to a read-only output tab) or run a saved tool action by name/alias | `$ echo hi` / `$ build` |

<p align="center">
  <img src="docs/readme/en/02-search.gif" alt="Global Quick Jump search with / # ? @ prefixes" width="960" />
</p>

### 8. AI Agent File Gateway (MCP): Let AI Clients Read Authorized Files Safely

`sonar mcp` exposes a small, guarded file tool surface to Claude Code, Codex CLI, Cursor and Claude Desktop over standard MCP. It reuses Sonar's device connections, search index and multi-format reader — local files, SSH, SMB, WebDAV, object storage, Sonar Connect and WeChat resources — without giving AI clients broad filesystem access.

- **Off by default, read-only by default**: grant access per device and per folder; sensitive paths such as `~/.ssh`, cloud credentials, keychains, `.env` and private keys are hardcoded blocks.
- **Local-only transport**: Unix Socket on macOS/Linux, Windows Named Pipe, optional loopback Streamable HTTP with Host/Origin/Bearer validation; every call is written to the local audit log and visible in Settings → AI Gateway (MCP).
- **One-click client setup**: configure Claude Code, Codex CLI, Cursor and Claude Desktop from Settings, or run `sonar mcp --when-closed=launch|headless|error`.
- **Budgeted multi-format reads**: text/code, Word, Excel/CSV, PDF, images, archive members and WeChat `.dat` with byte/line/page/image limits and iCloud CloudOnly protection.

See the [MCP setup and security documentation](docs/configuration.md#ai-网关mcp) and [mysonar.app/mcp](https://mysonar.app/mcp).

## More Thoughtful Details

- **Dev Mode**: Opening a `.git` folder automatically activates tree view, hidden files and a right-hand Dev sidebar for branches, worktrees, stacked Changes diffs, GitHub PRs via `gh` and default-editable code files.
- **Staging Area**: A bottom staging tray to collect files from local, remote and cloud folders, select them in a compact grid (click, multi-select, select all or marquee), then drag them out to move them into place; put items back without touching files; while dragging, the top-right toolbar buttons turn into a dashed drop target on every platform.
- **Sonar Sync**: One-way folder sync from your machine to another paired device with automatic reconnect and resume when offline targets return.
- **Native Finder Tags & WeChat Assets**: Read and batch-edit macOS Finder color tags in place, plus optional read-only browsing and export of WeChat app image assets.
- **Deep OS Integration**: Shared file clipboard with Finder & Windows Explorer, system Open With routing, in-app Trash/Recycle Bin restore, and checksum-verified cross-volume moves.

## Install

Stable builds are on [Releases](https://github.com/11ucas/Sonar/releases). Test builds of feature branches are on the [Alpha page](https://mysonar.app/alpha/).

| Platform | Requirements | Package |
| --- | --- | --- |
| macOS | arm64 / amd64 | `.dmg`, `.zip` |
| Windows | Windows 10/11, WebView2 Runtime | installer `.exe` (recommended), portable `.zip` |
| Linux | GTK 3, WebKitGTK 4.1 | `.tar.gz` |
| Android | Android 13+ | `.apk`, Sonar Connect share endpoint for desktop access |

**Code signing**: Windows releases are code-signed through the SignPath Foundation program. **Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org).** macOS releases are signed with an Apple Developer ID and notarized by Apple. See the [Code signing policy](CODE_SIGNING_POLICY.md) and [Privacy policy](docs/privacy.md).

**macOS**: the install script is the easiest way.

```bash
curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash
```

macOS releases are signed with a Developer ID and notarized by Apple, so `.dmg` and `.zip` builds open without Gatekeeper warnings. If you are upgrading from an older ad-hoc build, grant Full Disk Access and other permissions once more after this update; later updates keep them. To build and sign locally from source, see [macOS code signing and notarization](docs/macos-signing.md).

**Windows**: run `Sonar-<version>-windows-<arch>-setup.exe` and follow the wizard. It installs per user (no administrator rights required), creates Start Menu and optional desktop shortcuts, registers an uninstaller under **Settings → Apps**, and checks for the WebView2 Runtime. The portable `.zip` still works without installing: extract it and run `sonar.exe`. Both packages include `sonar-cli.exe` for command-line use.

**Linux**: extract the archive and run the install script. `--with-daemon` also enables a `systemd --user` daemon.

```bash
sudo apt install libgtk-3-0 libwebkit2gtk-4.1-0   # use libgtk-3-0t64 on Ubuntu 24.04+
./install.sh
```

### Build from source

Requires Go 1.27.4 or newer.

```bash
make build        # outputs bin/sonar
./bin/sonar [start-directory]
```

## Usage

- Click the address bar or press `Cmd/Ctrl+L` to type a path. `Cmd/Ctrl+/` lists all shortcuts.
- Switch devices with the picker at the top left. Add devices under **Settings → Devices**; see [Remote devices and object storage](docs/remote-hosts.md).
- Turn on **Settings → Sonar Connect**; the **Connection** tab automatically shows a QR code and link that stay valid until you regenerate them. Paste the link on another computer to connect — same-LAN peers upgrade to direct automatically.
- Opening a directory that contains `.git` switches to Dev Mode.

Command line:

```bash
sonar search --in ~/Documents "report"                        # search
sonar daemon --listen 0.0.0.0:9842 --name nas --pair          # run a daemon on a remote machine
sonar daemon --connect                                        # expose this machine via Sonar Connect
```

On Windows, use `sonar-cli.exe` (or `sonar.exe` from an existing terminal) for these commands.

## Configuration

Settings live in `config.toml`: shortcuts, a self-hosted Sonar Connect relay, preview plugins and more. Most of them can also be changed in the Settings UI. For example, to change shortcuts:

```toml
[shortcuts]
quick_jump = ["CmdOrCtrl+K"]
rename = ["F2", ""]
```

See the [configuration guide](docs/configuration.md) for details. Third-party preview plugins go in `~/.config/sonar/plugins/`.

## Documentation

Most documents below are currently written in Chinese.

- [Architecture](docs/architecture.md)
- [UI design guidelines](docs/ui-design.md)
- [Remote devices and object storage](docs/remote-hosts.md)
- [Configuration](docs/configuration.md)
- [AI Agent File Gateway (MCP)](docs/configuration.md#ai-网关mcp)
- [macOS code signing and notarization](docs/macos-signing.md)
- [Windows code signing](docs/windows-signing.md)
- [Android build](android/README.md) · [Sonar Connect relay](connectivity/README.md)

## Contributing

Issues and pull requests are welcome. Please read [AGENTS.md](AGENTS.md) first; it describes the full workflow: open an Issue, branch from `main` as `feat/<name>-<date>`, add a note under `.changesets/`, then push and let Actions open the PR. For release cadence and CI, see [Development and release process](docs/development.md).

```bash
make test    # unit tests
make e2e     # end-to-end tests
```

## License

[Apache-2.0](LICENSE)

Third-party components bundled in this repository remain under their own licenses; see [NOTICE](NOTICE) and the license files in their directories. Versions released before the license switch remain available under the MIT License.
