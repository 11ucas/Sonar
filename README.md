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
  Go + MyGo native GPU UI · macOS / Windows / Linux · Android & iOS share endpoints · ~180 ms cold start · ~137 MiB RSS · 47.9 MiB single binary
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

Your files are scattered across laptops, servers, NAS boxes, cloud buckets, phones and AI tools. Sonar brings them into **one fast, native window**: smooth and consistent on every desktop, with multi-device access, all-native preview and editing, undoable operations, a safe MCP file gateway for AI clients and native OS mounting for S3 / Connect storage.

The desktop app is rendered natively with Go and [MyGo](https://mygo.run/zh) — no Electron, no Chromium. Android and iOS share endpoints reuse one Go core, so credentials, permissions and audit data stay in one place.

## What's new in 1.0

- **Native OS Mount**: mount S3 and Sonar Connect / Daemon devices as native disks on macOS 26+, Windows (WinFsp) and Linux (FUSE3) with copy-on-write staging and conflict protection.
- **AI Agent file gateway (MCP)**: Claude Code, Codex CLI, Cursor and Claude Desktop access local files, remote hosts, NAS, cloud storage and phones just like local files — with permissions controlled by Sonar, off and read-only by default, hardcoded sensitive-path blocks and local audit. Optional local semantic search is included.
- **More devices and storage**: SSH config import, ProxyJump, known_hosts verification and keychain credentials; pure-Go SMB and WebDAV; unified network host model; rclone.conf import.
- **Workbench depth**: Workspaces, `$` command panel with policy guard, persistent operation log with cross-session rollback, operation timeline, throttled/checksummed transfers and a provider-agnostic Compare/Apply engine behind Sync.
- **All-native preview & editing**: built-in previews and editors for Markdown, code/JSON, PDF, Word, Excel, CSV/TSV, images, audio, video and archives no longer rely on built-in WebView plugins.

See the [full feature list](https://mysonar.app/features/) and [CHANGELOG.en.md](CHANGELOG.en.md).

## Core Features

### 1. Native GPU performance: fast, lean, consistent

Go and MyGo draw the desktop UI directly on the GPU. No Electron memory overhead, no bundled Chromium; macOS, Windows and Linux share one interaction model and shortcuts, and the app builds with `CGO_ENABLED=0` into a single executable.

| Measured on Apple M1 Pro / 32 GB / macOS 27.3.1 / Go 1.27.4 (2026-12-26) | Result |
| --- | --- |
| Cold start to first frame (fresh data dir, median) | **~180 ms** |
| Idle memory 5 s after launch | **~137 MiB RSS** |
| Fuzzy search over 200,000 paths (core engine, p50 / p95) | **9.6 / 11.4 ms** |
| Release binary size (`CGO_ENABLED=0`, compressed PDFium and built-in plugins embedded) | **47.9 MiB** |

> Performance is protected by CI baselines and hot-path guards (`docs/perf-gate.md`). Actual numbers depend on machine, library size and runtime state.


### 2. Every device and cloud in one entry

Open **Locations & Devices** in the sidebar and browse local folders, remote hosts, phones and cloud buckets like local directories. Locations and devices share one add dialog; remote favorites merge into the top Favorites list with host badges.

| Connection | Highlights |
| --- | --- |
| **SSH / SFTP** | Zero-deploy access; import `~/.ssh/config`, multi-hop ProxyJump, known_hosts/TOFU fingerprint verification, encrypted key passphrases and passwords in the system keychain |
| **SMB / WebDAV** | Pure-Go SMB2/3 with read/write/rename/delete; WebDAV over HTTP/HTTPS with Basic or Bearer credentials; shared host model and credentials |
| **Sonar Connect** | Persistent link or QR pairing; same-LAN mTLS direct preferred, automatic fallback to the official or self-hosted relay; Android and iOS read-only share endpoints |
| **Object storage** | Built-in presets for AWS S3, Cloudflare R2, Alibaba Cloud OSS, Tencent Cloud COS, Qiniu Kodo, Volcengine TOS, plus MinIO / Ceph / custom S3; conditional writes and external / temporary URLs |
| **rclone import** | Import supported S3-family, SFTP, SMB and WebDAV devices from `rclone.conf` with a preview; credentials go to the system keychain |

<p align="center">
  <img src="docs/readme/en/v1-connect.jpg" alt="Locations & Devices with SSH, SMB, WebDAV, Sonar Connect and object storage" width="960" />
</p>

### 3. All-native preview and in-place editing

Built-in formats render natively without the old WebView plugins; third-party preview plugins in `~/.config/sonar/plugins/` and CLI adapters in `config.toml` remain extensible.

| Format | Highlights |
| --- | --- |
| **Markdown** | Native rendering, native WYSIWYG and source editing; GFM tables, checklists, alerts, footnotes, code highlighting, outline and collapsible frontmatter; formulas and Mermaid fall back natively without running page scripts |
| **Code & JSON** | Native MyGo editor for dozens of languages and configs, local and over SSH, with no 4 MiB limit |
| **PDF** | Embedded PDFium (WebAssembly): streaming range loading for large remote files, unembedded CJK fonts, thumbnails, outline, search, text copy, zoom, dark invert and encrypted PDFs |
| **Word / Excel / CSV / TSV** | Native Word rendering with outline, search and zoom (outline starts collapsed); virtual-grid Excel with sheets, sort/filter, frozen header, merged cells and TSV copy; virtualized CSV/TSV |
| **Images** | Native preview with zoom, pan, rotate, 1:1 and two-stage quality; standalone native editor for rotate, flip, crop, resize, format conversion and compression with EXIF/ICC preservation |
| **Audio & video** | Native players for local and remote streams with seek, speed, volume, fullscreen and shortcuts; remote video falls back to temporary download if needed |
| **Archives & extras** | Multi-column archive browsing without extraction (.zip / .tar.gz / .7z / .rar), read-only WeChat `.dat` resources and image/audio/video previews |

<p align="center">
  <img src="docs/readme/en/v1-preview.jpg" alt="Native Excel preview in Sonar" width="960" />
</p>

### 4. Cross-machine workflow

- **Tabs and free split layouts**: up to four independent directory panes with vertical, horizontal and drag-to-edge splits; previews split right or down for side-by-side comparison.
- **Quick Jump (`Cmd/Ctrl+K`)**: `/` folders · `#` macOS Finder tags · `?` file contents · `@host` / `@all` paired-device federated search. Optional local semantic search (Ollama or OpenAI-compatible embeddings, off by default, incremental, no bundled model) blends into `?` with automatic keyword fallback.
- **`$` command panel**: run a command on the current local or SSH device/directory, stream output to a read-only tab, and save it as a reusable tool action. Command execution goes through the policy/confirmation gate and audit log.
- **Workspaces**: collect files and folders from any host into one virtual directory; a two-step editor with a dual-list member picker auto-connects offline hosts.
- **Staging Area**: a compact bottom grid to collect files across local, remote and cloud folders; drag out to move, put back without touching the source.
- **Dev Mode**: opening a `.git` folder enables tree view, hidden files and a right-hand Dev sidebar for branches, worktrees, Changes diffs, GitHub PRs via `gh` and default code editing.
- **Sonar Sync**: one-way folder sync from your machine to paired S3 / SSH / Sonar Connect targets with automatic reconnect and resume.
- **Finder tags & OS integration**: native macOS color tags with batch editing, shared clipboard with Finder / Explorer, Open With routing, in-app Trash restore and checksum-verified cross-volume moves.

<p align="center">
  <img src="docs/readme/en/v1-quickjump.jpg" alt="Quick Jump with folder, tag, content, device and command prefixes" width="960" />
</p>

### 5. Operations you can undo and audit

- **Persistent operation log & rollback**: records moves, deletes, overwrites and transfers; query and undo them across sessions with a table + detail drawer timeline, search, pagination and hover undo.
- **Transfer hardening**: bandwidth limits, post-transfer checksums and persistent queue history.
- **Underlying Compare / Apply engine & hash confidence**: powers Sonar Sync and safe file operations with provider-agnostic recursive comparison, filters, confidence levels, two-phase execution, checksums, retries, idempotency and rollback integration — explicitly distinguishing strong content hashes from weak size+mtime checks.
- **Shared policy & audit**: Provider Exec, the MCP gateway and rollback reuse the local policy guard and `operation_logs` audit store.

<p align="center">
  <img src="docs/readme/en/v1-history.jpg" alt="Operation history with cross-session undo drawer" width="960" />
</p>

### 6. AI Agent file gateway (MCP)

`sonar mcp` lets **Claude Code, Codex CLI, Cursor and Claude Desktop** access local files, SSH, SMB, WebDAV, object storage, Sonar Connect and phone share endpoints **just like local files** over standard MCP — with every permission controlled by Sonar.

- **Off by default, read-only by default**: grant access per device and folder; `~/.ssh`, cloud credentials, keychains, browser secrets, `.env` and private keys are hardcoded blocks and never exemptible.
- **Local-only transport**: Unix Socket on macOS/Linux or Windows Named Pipe; optional loopback Streamable HTTP validates Host, Origin and Bearer Token. Every allowed and denied call goes to the local audit log and is visible in Settings → AI Gateway (MCP).
- **One-click client setup**: configure clients in Settings or run `sonar mcp --when-closed=launch|headless|error`. Tools include `sonar_list_hosts`, `sonar_search`, `sonar_list_dir`, `sonar_stat`, `sonar_read_file` and `sonar_space_stage`.
- **Budgeted multi-format reads**: text/code, Word, Excel/CSV, PDF, images, archive members and WeChat `.dat` with byte/line/page/resolution budgets and iCloud CloudOnly protection.

<p align="center">
  <img src="docs/readme/en/v1-mcp.jpg" alt="AI Gateway (MCP) settings with allowed folders and configured AI clients" width="960" />
</p>

See the [MCP setup and security documentation](docs/configuration.md#ai-网关mcp) and [mysonar.app/mcp](https://mysonar.app/mcp).

### 7. Native OS Mount

Mount **S3** and **Sonar Connect / Daemon** devices as native filesystems so Finder, Explorer, terminals and any app can read and write them like local disks. The master switch in **Settings → Mount** is off by default.

| Platform | Requirement | Notes |
| --- | --- | --- |
| **macOS 26+** | FSKit file system extension | Ships signed/notarized inside Sonar.app; enable under System Settings → General → Login Items & Extensions → File System Extensions. macOS 13–15 has no Mount |
| **Windows 10/11** | Official **WinFsp** | Sonar detects WinFsp and guides installation when you enable the switch (at most one UAC, never silent); disabling only unmounts Sonar mounts |
| **Linux** | `fuse3` (`fusermount3`) | Regular users mount and unmount without root |
| **Android / iOS** | — | Mount is not provided |

- **Writable with copy-on-write staging**: commit on fsync / flush / close / rename / unmount. Conflicts return explicit errors and **never silently overwrite**; Connect validates modification time and S3 uses ETag `If-Match` / `If-None-Match` with HEAD pre-check fallback for compatible endpoints. Failed commits keep staged data; default staging quota is 1 GiB per mount; crashed leftovers are detected for cleanup or recovery.
- **Limits**: S3 has no atomic rename/move and returns `ENOTSUP`; read-only connections stay read-only.
- **CLI**: `sonar mount <device> <mountpoint> [--read-only]`, `sonar mount list [--json]`, `sonar unmount [--force] <mountpoint>`, `sonar mount doctor`.

<p align="center">
  <img src="docs/readme/en/v1-mount.jpg" alt="S3 bucket mounted as a native disk" width="960" />
</p>

See the full [Mount guide](docs/mount.md).

## More Thoughtful Details

- **Liquid Glass components**: settings, toolbar, dialogs and editors use an open-source MyGo Liquid Glass component module with real backdrop refraction and spring motion.
- **WeChat assets**: optional read-only browsing and export of WeChat app image assets.
- **iCloud protection**: CloudOnly items are never silently downloaded by previews, sync or MCP reads.
- **Alpha and Pre-version channels**: on-demand Alpha builds per feature branch; Pre-version candidates go through full multi-platform Release Gate before stable release.

## Install

Stable builds are on [Releases](https://github.com/11ucas/Sonar/releases). Test builds are on the [Alpha page](https://mysonar.app/alpha/).

| Platform | Requirements | Package |
| --- | --- | --- |
| macOS | 13+ (Mount requires 26+); arm64 / amd64 | `.dmg`, `.zip` |
| Windows | Windows 10/11, WebView2 Runtime; Mount requires official WinFsp | installer `.exe` (recommended), portable `.zip` |
| Linux | GTK 3, WebKitGTK 4.1; Mount requires `fuse3` | `.tar.gz` |
| Android | Android 13+ | `.apk`, Sonar Connect share endpoint |
| iOS | iOS 17+, iPhone & iPad | Sonar Connect share endpoint (TestFlight) |

**Code signing**: Windows releases are code-signed through the SignPath Foundation program. **Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org).** macOS releases are signed with an Apple Developer ID and notarized by Apple. See the [Code signing policy](CODE_SIGNING_POLICY.md) and [Privacy policy](docs/privacy.md).

**macOS** — recommended install script:

```bash
curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash
```

macOS builds are signed with a Developer ID and notarized by Apple, so `.dmg` and `.zip` open without Gatekeeper warnings. Upgrading from an older ad-hoc build requires granting system permissions such as Full Disk Access once more. See [macOS signing](docs/macos-signing.md).

**Windows** — run `Sonar-<version>-windows-<arch>-setup.exe` and follow the wizard. It installs per user (no admin rights), creates Start Menu and optional desktop shortcuts, registers the uninstaller under **Settings → Apps**, and checks WebView2 Runtime. The portable `.zip` still works by extracting and running `sonar.exe`. Both include `sonar-cli.exe` for command-line use.

**Linux** — extract the archive and run the install script; `--with-daemon` also enables a `systemd --user` service.

```bash
sudo apt install libgtk-3-0 libwebkit2gtk-4.1-0   # use libgtk-3-0t64 on Ubuntu 24.04+
./install.sh
```

For Mount on Linux, install `fuse3` and make sure `/dev/fuse` is available.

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
- Enable **Settings → AI Gateway (MCP)** to authorize devices/folders for AI clients; see [Configuration](docs/configuration.md#ai-网关mcp).
- Enable **Settings → Mount** to configure S3 / Sonar Connect mounting; see [Mount](docs/mount.md).

Command line:

```bash
sonar search --in ~/Documents "report"                          # search
sonar mcp --when-closed=launch                                  # MCP gateway for AI clients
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

See the [configuration guide](docs/configuration.md) for MCP, semantic search, policy/audit and tool actions.

## Documentation

- [All features](https://mysonar.app/features/)
- [Architecture](docs/architecture.md)
- [Remote devices and object storage](docs/remote-hosts.md)
- [Configuration (MCP, semantic search, tool actions)](docs/configuration.md)
- [Native OS Mount](docs/mount.md)
- [Shared policy and operation/audit records](docs/policy-and-audit.md)
- [Performance gate](docs/perf-gate.md)
- [macOS code signing and notarization](docs/macos-signing.md) · [Windows code signing](docs/windows-signing.md)
- [Android build](android/README.md) · [iOS app](ios/README.md) · [Sonar Connect relay](connectivity/README.md)
- [Changelog (English)](CHANGELOG.en.md) · [更新日志（简体中文）](CHANGELOG.md)

## Contributing

Issues and pull requests are welcome. Read [AGENTS.md](AGENTS.md) first: it describes the full workflow — open an Issue, branch from the target base as `feat/<name>-<date>` or `fix/<name>-<date>`, add a note under `.changesets/`, push and let Actions open the PR. For release cadence and CI, see [docs/development.md](docs/development.md).

```bash
make test    # unit tests
make e2e     # end-to-end tests
```

## License

[Apache-2.0](LICENSE)

Third-party components bundled in this repository remain under their own licenses; see [NOTICE](NOTICE) and the license files in their directories. Versions released before the license switch remain available under the MIT License.
