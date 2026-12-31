<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="packaging/logo-dark.svg" />
    <source media="(prefers-color-scheme: light)" srcset="packaging/logo-light.svg" />
    <img alt="SONAR" src="packaging/logo-light.svg" height="52" />
  </picture>
</h1>

<p align="center">
  <strong>Every device, cloud and AI — one native file window.</strong>
</p>

<p align="center">
  Go + MyGo native GPU UI · Zero Electron · Zero built-in WebView · ~180 ms cold start · ~137 MiB RSS · 47.9 MiB single binary
</p>

<p align="center">
  <strong>English</strong> · <a href="README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <a href="https://mysonar.app/">Website</a> ·
  <a href="https://mysonar.app/features/">Feature manual</a> ·
  <a href="https://mysonar.app/mcp/">MCP Gateway</a> ·
  <a href="https://github.com/11ucas/Sonar/releases">Download</a> ·
  <a href="https://mysonar.app/alpha/">Alpha</a> ·
  <a href="CHANGELOG.en.md">Changelog</a> · <a href="CHANGELOG.md">简体中文</a>
</p>

<p align="center">
  <img src="docs/readme/en/v1-hero.jpg" alt="Sonar workspace with Locations & Devices and native Markdown preview" width="960" />
</p>

Sonar brings local drives, remote servers, NAS boxes, cloud object storage, phones and AI coding tools into **one fast, native desktop window**. Rendered directly on the GPU with Go and [MyGo](https://mygo.run/zh) (no Electron or Chromium), Sonar shares a single Go core across macOS, Windows, Linux and Android / iOS read-only endpoints so credentials, permissions and audit logs stay in one place.

## Existing capabilities × 1.0 additions

| Area | Existing foundation | Added or rebuilt in 1.0 |
| --- | --- | --- |
| **Unified access** | Local drives, zero-deploy SSH / SFTP, Sonar Connect, 6 object-storage presets + custom S3, Android share endpoint | Pure-Go SMB2/3 & WebDAV, `~/.ssh/config` import, multi-hop ProxyJump, `known_hosts` SHA256 verification, `rclone.conf` import, unified **Locations & Devices**, iOS 17+ TestFlight read-only endpoint |
| **Native OS Mount** | — | Mount S3 and Sonar Connect / Daemon as native disks on macOS 26+ (FSKit), Windows 10/11 (WinFsp) & Linux (`fuse3`) with copy-on-write staging and explicit conflict guards |
| **AI Gateway (MCP)** | — | `sonar mcp` for Claude Code, Codex CLI, Cursor & Claude Desktop: off & read-only by default, 8-category hardcoded sensitive-path denylist (`denylist_exceptions` cannot bypass Sonar control plane), local IPC & `operation_logs` audit |
| **Preview & editing** | Built-in format previews via legacy WebView plugins | **100% native MyGo rendering with zero built-in WebView**: 3-state Markdown, PDFium WASM, native Word / Excel / CSV / TSV, standalone image editor, native audio / video, code editor with no 4 MiB cap |
| **Workbench & trust** | Tabs, 4-pane splits, Quick Jump (`/` `#` `?` `@host` `@all`), Dev Mode, Sonar Sync, Finder tags & OS integration | `$` command panel (local / SSH), Workspaces, bottom Staging Area, optional local semantic search, persistent operation log & cross-session rollback, Compare / Apply engine, shared policy & audit, `perf-gate` CI & Apache-2.0 |

> Full capability boundaries and known limits live in the [online feature manual](https://mysonar.app/features/) and [v1.0 changelog](CHANGELOG.en.md).

## Core highlights

### 1. Unified access: every device and cloud in one entry

**Locations & Devices** merges local folders, remote hosts, object storage and mobile endpoints into one sidebar and shared add dialog, with host-badged favorites and OS keychain credentials.

| Connection | Highlights |
| --- | --- |
| **SSH / SFTP** | Import `~/.ssh/config`, multi-hop ProxyJump, `known_hosts` / TOFU SHA256 verification with change warnings, keychain passphrases |
| **SMB & WebDAV** | Pure-Go SMB2/3 (read, write, rename, delete) and WebDAV (HTTP/HTTPS, Basic/Bearer) sharing one host model |
| **Object storage** | AWS S3, Cloudflare R2, Alibaba OSS, Tencent COS, Qiniu Kodo, Volcengine TOS + custom S3; conditional writes, public / temporary URLs & `rclone.conf` import |
| **Sonar Connect** | QR / link pairing; same-LAN mTLS direct with official or self-hosted relay fallback; Android 13+ & iOS 17+ read-only share endpoints |

<p align="center">
  <img src="docs/readme/en/v1-connect.jpg" alt="Locations & Devices with SSH, SMB, WebDAV, Sonar Connect and object storage" width="960" />
</p>

### 2. Native OS Mount (new in 1.0)

Mount **S3** and **Sonar Connect / Daemon** devices as native disks so Finder, Explorer, terminals and any app can read and write them like local volumes. The switch under **Settings → Mount** starts off by default.

| Platform | Requirement | Notes |
| --- | --- | --- |
| **macOS 26+** | FSKit extension | Ships signed & notarized inside `Sonar.app` (not available on macOS 13–15) |
| **Windows 10/11** | Official **WinFsp** | Detected and guided on enable (at most one UAC, never silent); disabling only unmounts |
| **Linux** | `fuse3` (`fusermount3`) | Pure-Go `go-fuse` v2; regular users mount and unmount without root |

- **Writable staging & conflict safety**: copy-on-write local staging commits on fsync / flush / close / rename / unmount (default 1 GiB quota per mount, crash-leftover recovery). Connect validates mtime and S3 uses ETag `If-Match` / `If-None-Match` (or HEAD pre-check) — conflicts fail explicitly and **never overwrite silently**.
- **Limits**: S3 and Sonar Connect / Daemon only; S3 rename / move returns `ENOTSUP`; read-only peers stay read-only; no Mount on Android / iOS. See [docs/mount.md](docs/mount.md).

<p align="center">
  <img src="docs/readme/en/v1-mount.jpg" alt="Native OS Mount settings and S3 disk mount" width="960" />
</p>

### 3. AI Agent secure file gateway — MCP (new in 1.0)

`sonar mcp` exposes authorized local, SSH, SMB, WebDAV, object storage, Sonar Connect and phone share files to **Claude Code, Codex CLI, Cursor and Claude Desktop** over standard MCP — off and read-only by default, enforced locally by Sonar.

```bash
sonar mcp --when-closed=launch     # default: bridge desktop gateway (launch tray if closed)
sonar mcp --when-closed=headless   # desktop-free isolated read-only stdio engine
sonar mcp --when-closed=error      # fail immediately if Sonar desktop is not running

# Quick register in Claude Code / Codex CLI
claude mcp add --transport stdio --scope user sonar -- sonar mcp --when-closed=launch
codex mcp add sonar -- sonar mcp --when-closed=launch

# Headless opt-in when MCP is disabled in config
SONAR_MCP_HEADLESS_ROOTS="$HOME/Documents,$HOME/Projects" \
  sonar mcp --when-closed=headless --allow-headless-roots
```

- **Fail-closed security model**: paths are normalized and symlink-resolved before reaching any provider. An 8-category hardcoded denylist blocks Sonar control plane, `~/.ssh`, cloud/git credentials, keychains, browser secrets, `.env`/keys, system dirs and remote credential dirs **before** allowlists; only Sonar's control plane can never be exempted via `denylist_exceptions` (exact / prefix / glob).
- **Local IPC, 6 tools, 4 resources & audit**: uses `0600` Unix Socket / Named Pipe (optional `127.0.0.1` HTTP with Host/Origin/Bearer checks). Exposes `sonar_list_hosts`, `sonar_search`, `sonar_list_dir`, `sonar_stat`, `sonar_read_file` (budgeted multi-format, tagged `untrusted_content`, no silent CloudOnly downloads) and `sonar_space_stage`, plus `sonar://hosts`, `sonar://space`, `sonar://host/{host_id}/{path}` and `sonar://wechat/{filter}`. Every call logs to `operation_logs`.
- Full 5-client copyable configs live on [mysonar.app/mcp](https://mysonar.app/mcp/) and [docs/configuration.md](docs/configuration.md#ai-网关mcp).

<p align="center">
  <img src="docs/readme/en/v1-mcp.jpg" alt="AI Gateway (MCP) settings with allowed folders and configured AI clients" width="960" />
</p>

### 4. 100% native preview and editing (zero built-in WebView)

All built-in previews and editors render natively on GPU with MyGo; PDF renders via embedded **PDFium (WebAssembly)**, not a WebView. Windows WebView2 Runtime and Linux WebKitGTK 4.1 are used **only** for optional third-party HTML preview plugins.

| Format | Highlights |
| --- | --- |
| **Markdown** | Native preview, WYSIWYG and source in 3 states. Preview supports GFM, callouts, footnotes & collapsible frontmatter; math shows TeX source and Mermaid shows a highlighted code block (no scripts). WYSIWYG keeps complex blocks as editable source boxes; MDX, reference links or docs >256 KB fall back cleanly to source |
| **PDF** | Embedded PDFium (WASM): streamed Range loading for large remote files, unembedded CJK fonts, thumbnails, outline, search, copy, dark invert & encrypted PDFs |
| **Word / Excel / CSV** | Native Word layout (outline collapsed by default); virtual-grid Excel (multi-sheet, sort/filter, frozen header, merged cells, TSV copy); virtualized CSV / TSV |
| **Images** | Fast zoom/pan/rotate/1:1 preview + standalone native editor (rotate, flip, crop, resize, convert, compress, undo/redo, Save As) preserving **EXIF / ICC** |
| **Code & JSON** | Native editor across local and remote storage, no 4 MiB limit, BOM / CRLF preserved, external-edit conflict checks & native JSON format / minify |
| **Audio, video & archives** | Native local / remote streaming players; multi-column `.zip` / `.tar.gz` / `.7z` / `.rar` browsing without extraction; read-only WeChat `.dat` & plugin/CLI extensibility |

<p align="center">
  <img src="docs/readme/en/v1-preview.jpg" alt="Native Excel preview in Sonar" width="960" />
</p>

### 5. Cross-machine workbench and trustworthy operations

- **Quick Jump (`Cmd/Ctrl+K`) & `$` command panel**: `/` folders · `#` Finder tags · `?` content (with optional local Ollama / OpenAI-compatible semantic search, off by default, keyword fallback) · `@host` / `@all` federated search · `$` local / SSH command execution with policy confirmation and read-only output tabs.
- **Layouts, Workspaces & Dev Mode**: up to 4 independent panes + split preview, cross-host virtual **Workspaces**, bottom **Staging Area** grid, **Dev Mode** for Git repos (tree view, branches / worktrees, Changes diffs, GitHub PRs) and **Sonar Sync** (one-way sync with auto-resume).
- **Undoable, audited operations**: persistent operation timeline with cross-session rollback, throttled & checksummed transfers, provider-agnostic **Compare / Apply** engine distinguishing strong content hashes from weak size + mtime, shared `operation_logs` policy/audit, OS keychain credentials, Liquid Glass native UI and iCloud CloudOnly protection.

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
| Release binary size (`CGO_ENABLED=0`, compressed PDFium & built-in plugins) | **47.9 MiB** |

> Guarded continuously by CI baselines and cross-platform hotpath benchmarks (macOS arm64, Ubuntu 26.04 arm64, Windows 11 arm64) in [docs/perf-gate.md](docs/perf-gate.md).

## Install

Download stable builds from [GitHub Releases](https://github.com/11ucas/Sonar/releases) or test builds from [mysonar.app/alpha](https://mysonar.app/alpha/).

| Platform | Requirements | Package |
| --- | --- | --- |
| **macOS** | macOS 13+ (Mount requires 26+); arm64 / amd64 | `.dmg`, `.zip` |
| **Windows** | Windows 10/11 (Mount requires official WinFsp) | installer `.exe` (recommended), portable `.zip` |
| **Linux** | GTK 3 (Mount requires `fuse3`) | `.tar.gz` |
| **Android** | Android 13+ | `.apk` (read-only Sonar Connect endpoint; no Mount) |
| **iOS** | iOS 17+, iPhone &amp; iPad | TestFlight read-only Sonar Connect endpoint (no public invite link; no Mount) |

**macOS one-line install**:

```bash
curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash
```

- **Windows**: run `Sonar-<version>-windows-<arch>-setup.exe` (per-user install, no admin rights, includes `sonar-cli.exe`), or extract the portable `.zip`.
- **Linux**: install `libgtk-3-0` (`libgtk-3-0t64` on Ubuntu 24.04+) and run `./install.sh` (add `--with-daemon` for `systemd --user`); install `fuse3` for Mount.

**Code signing**: macOS builds are signed with an Apple Developer ID and notarized by Apple ([docs/macos-signing.md](docs/macos-signing.md); upgrading from legacy ad-hoc builds requires re-granting Full Disk Access once). Windows releases are signed via SignPath Foundation — **Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org)** ([CODE_SIGNING_POLICY.md](CODE_SIGNING_POLICY.md) · [docs/privacy.md](docs/privacy.md)).

### Build from source

Requires Go 1.27.4+:

```bash
make build && ./bin/sonar [start-directory]
```

## Quick usage & CLI

- `Cmd/Ctrl+K` Quick Jump · `Cmd/Ctrl+L` path input · `Cmd/Ctrl+/` all shortcuts · open a `.git` folder for Dev Mode.
- Enable **Settings → Sonar Connect**, **Settings → AI Gateway (MCP)** or **Settings → Mount** on demand.

```bash
sonar search --in ~/Documents "report"                 # fast search
sonar mcp --when-closed=launch                         # MCP gateway for AI clients
sonar mount doctor                                     # check Mount prerequisites
sonar mount <device> <mountpoint>                      # mount S3 / Connect
sonar daemon --connect                                 # expose this machine via Sonar Connect
```

On Windows, use `sonar-cli.exe` (or `sonar.exe` in an existing terminal). Settings live in `config.toml`; see [docs/configuration.md](docs/configuration.md).

## Documentation

- [Feature manual](https://mysonar.app/features/) · [MCP gateway guide](https://mysonar.app/mcp/) · [Changelog (English)](CHANGELOG.en.md) · [更新日志（简体中文）](CHANGELOG.md)
- [Architecture](docs/architecture.md) · [Remote devices & object storage](docs/remote-hosts.md) · [Configuration](docs/configuration.md)
- [Native OS Mount](docs/mount.md) · [Policy & audit](docs/policy-and-audit.md) · [Performance gate](docs/perf-gate.md)
- [macOS signing](docs/macos-signing.md) · [Windows signing](docs/windows-signing.md) · [Development workflow](docs/development.md)
- [Android](android/README.md) · [iOS](ios/README.md) · [Sonar Connect relay](connectivity/README.md)

## Contributing & License

Issues and PRs are welcome — read [AGENTS.md](AGENTS.md) for the branch, changeset and CI workflow.

Sonar 1.0 is licensed under [Apache-2.0](LICENSE) (earlier releases remain MIT). See [NOTICE](NOTICE) for attribution and third-party notices.
