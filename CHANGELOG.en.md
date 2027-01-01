# Changelog

[更新日志（简体中文）](CHANGELOG.md)

> English release notes for Sonar 1.0.0. Older release notes are available in the Chinese changelog.

## v1.0.0

Sonar 1.0 is a major release. On top of the native GPU desktop and cross-device file workbench, it adds native OS mounting, an AI Agent file gateway (MCP), SMB / WebDAV and deeper SSH capabilities, and moves every built-in preview and editor to native rendering.

### Upgrade notes

- Supported platforms: macOS 13+ (Mount requires 26+), Windows 10/11 (WebView2 Runtime; official WinFsp for Mount), Linux (GTK 3 + WebKitGTK 4.1; fuse3 for Mount), Android 13+ and iOS 17+ (Sonar Connect share endpoints).
- AI Gateway (MCP) and Mount are off by default. Enable them in Settings → AI Gateway (MCP) and Settings → Mount.
- Built-in previews and editors are all native in 1.0 and no longer mount the old built-in WebView plugins; third-party preview plugins and CLI adapters remain compatible.
- Upgrading a macOS stable install from an old ad-hoc build requires re-granting Full Disk Access and other system permissions one final time.
- **License switched to Apache-2.0** (#555): starting with 1.0, Sonar is licensed under Apache-2.0 with a `NOTICE` file covering copyright and third-party components; previously released versions remain available under the MIT License.

### New capabilities

#### AI Agent and semantic search

- **AI file gateway (MCP)** (#381): `sonar mcp` exposes a guarded file tool surface over standard MCP to Claude Code, Codex CLI, Cursor and Claude Desktop. Off by default and read-only by default, with per-device/folder grants; `~/.ssh`, cloud credentials, keychains, `.env` and private keys are hardcoded blocks. Local-only Unix Socket / Windows Named Pipe transport, optional loopback HTTP with Host/Origin/Bearer validation, and local audit for every allowed and denied call in Settings. Includes one-click client config, `--when-closed=launch|headless|error`, budgeted multi-format reads and the MCP tool surface (#456–#463).
- **Optional local semantic search** (#420, #421): connect Ollama or an OpenAI-compatible embedding service — off by default, no bundled models. Incremental budgeted indexing blends semantic recall into `?` global search with snippets and falls back to keyword search when unavailable.
- **AI Gateway settings redesign** (#466, #470, #473): category tabs for Gateway / Permissions / AI Clients / Audit with lazy-loaded audit; permission folders support multi-select locally and directory browsing on remote devices.

#### Native OS Mount

- **Mount core and three-platform adapters** (#423, #424, #425, #507–#512): mount S3 and Sonar Connect / Daemon devices as native filesystems. macOS 26+ uses an FSKit file system extension signed and notarized inside Sonar.app; Windows 10/11 uses official WinFsp with guided installation (never silent); Linux uses pure-Go go-fuse v2 and FUSE3. Android and iOS do not provide Mount.
- **Mount settings and CLI** (#508, #512): a new Mount settings category with a default-off master switch, WinFsp / FSKit / FUSE3 checks and re-detect; turning it off unmounts all Sonar mounts first. CLI commands: `sonar mount`, `unmount`, `list`, `doctor`.
- **Writable staging and conflict protection** (#514–#517): writes use local copy-on-write staging and commit on fsync / flush / close / rename / unmount. Connect verifies modification time; S3 prefers ETag `If-Match` / `If-None-Match` conditional writes with HEAD pre-check fallback. Conflicts and failures never silently overwrite and keep staged data and recovery metadata. Default staging quota is 1 GiB per mount with an explicit out-of-space error; crashed leftovers can be cleaned up or recovered.
- **Read caching and performance**: short metadata/directory caches, chunked range-read cache, sequential read-ahead, concurrency limits, timeouts, retries and offline reconnect. Measured sequential read reaches 110% of direct provider, Stat cache hit p95 0.459 µs, 1,000-entry cold directory listing p95 3.52 ms; macOS, Windows and Linux all complete 100 mount/unmount cycles without leftovers.
- **Docs and troubleshooting**: new [Mount guide](docs/mount.md) covering platform requirements, enabling steps, write limits, troubleshooting and CLI (#513).

#### Devices, networking and mobile

- **SSH for daily professional use** (#374, #380): OpenSSH `known_hosts` verification with first-use SHA256 fingerprint confirmation and MITM warning on change; import from `~/.ssh/config`; single-hop and multi-hop ProxyJump (with known_hosts checks on every hop); encrypted key passphrase prompts and login passwords / passphrases stored in the system keychain.
- **SMB and WebDAV providers** (#403, #404, #405): pure-Go SMB2/3 (read/write, rename, delete and capability fallback) and WebDAV (HTTP/HTTPS, Basic/Bearer). SFTP, SMB and WebDAV share one network host model, keychain credentials and add form.
- **rclone.conf import** (#406): import S3-family / SFTP / SMB / WebDAV devices with a preview before saving; credentials move to the system keychain.
- **iOS share endpoint** (#346, #368): a native iOS app (iOS 17+, iPhone and iPad) with Connection / Directories / Settings, QR pairing, folder grants, share control and dark mode, distributed via TestFlight.
- **Sonar Connect reliability** (#370): Android restores sharing automatically after reopening the app or process recreation; clicking a paired offline desktop device reconnects immediately.

#### Workbench and trustworthy operations

- **Workspaces** (#134, #453): collect files and folders from any host into one virtual directory; the new/edit dialog is a two-step form with a dual-list member picker that auto-connects offline hosts.
- **`$` command panel and Provider Exec** (#410, #411): Quick Jump `$` runs commands on the current local or SSH device and directory, streams output to a read-only terminal tab and saves reusable tool actions. Execution passes policy allowlists / confirmation, timeouts and audit logging.
- **Persistent operation log and cross-session rollback** (#408, #409): moves, deletes, overwrites and transfers are recorded and undoable across sessions; the operation timeline UI and Settings table + detail drawer support search, pagination and hover undo.
- **Transfer hardening** (#407): bandwidth limits, post-transfer checksums and persistent queue history.
- **Underlying Compare / Apply engine and hash confidence** (#412, #413, #414, #417): powers Sonar Sync and safe file operations with path-independent recursive comparison across any two providers, filters and confidence levels; two-phase Apply with checksums, retries, idempotency and rollback integration; strong content hashes and weak size+mtime comparisons are explicitly distinguished.
- **Shared policy and audit store** (#402): the policy guard and operation/audit record store are reused by MCP, command execution and rollback.
- **Staging Area redesign** (#478): a unified bottom grid under file panes with multi-select, select-all, marquee and put-back; dragging out moves files and put-back does not touch source files; old staging groups and expiry were removed.

#### Native preview and editing

- **Native Markdown and Mermaid** (#382, #487): native rendering, WYSIWYG and source modes with a fixed format bar; formulas render as native TeX and Mermaid as highlighted code without running page scripts.
- **Native code and JSON editor** (#468): covers all device sources and removes the 4 MiB file size limit; JSON format/minify, BOM/CRLF preservation and external-change conflict confirmation.
- **Native PDF rendering** (#496): embedded PDFium (WebAssembly) with streaming range loading for large remote files, unembedded CJK fonts, thumbnails, outline, full-text search, text selection and copy, zoom, dark invert and password-protected PDFs.
- **Native Word rendering** (#499, #530): paragraph styles, lists, merged/nested tables, images, links, outline, search and zoom; outline starts collapsed and the page fits the available width.
- **Native Excel / CSV / TSV tables** (#497, #498): Excel virtual grid with multi-sheet switching, sort/filter, frozen header, merged cells and TSV copy; CSV/TSV with virtual scrolling, sort, filter and column resizing.
- **Image preview and standalone editor** (#472, #494): native preview with zoom, pan, rotate, 1:1 and two-stage quality; the standalone editor renders natively and keeps rotate, flip, crop, resize, format conversion, compression, undo/redo, Save As and EXIF/ICC.
- **Native audio and video players** (#484, #495): local and remote playback, seek, speed, volume/mute, fullscreen and shortcuts; remote video can temporarily download on failure; media WebView plugins were removed.

### Experience, performance and UI

- **v1.0 performance work and gates** (#398, #536): 10k-file folders use FSEvents watching and getattrlistbulk enumeration; Finder tags fill asynchronously; the PDFium module is compressed and cached/prewarmed in the background; Excel loads sheets lazily and Word parses XML as a stream. Added Windows/Linux and remote provider / Mount VFS / transfer / audio-video benchmarks; release binary stayed within the 48.20 MiB gate (measured 47.9 MiB).
- **Measured baseline**: ~180 ms cold start, ~137 MiB idle RSS, 200k-path fuzzy search p50 / p95 ~9.6 / 11.4 ms.
- **Sidebar and add dialog consolidation** (#476, #480, #482, #485, #490): removed the top-left device picker and moved remote devices into Locations & Devices; remote favorites merge into Favorites with host labels; hover connection details; drag reorder and pin; one unified add dialog for locations and devices with connection method switching inside Network Location (SSH / SMB / WebDAV / Connect to Server / Map Drive).
- **Settings and operation history redesign** (#489, #493): settings became an in-place content pane; operation history is grouped by date with search, pagination and a right-hand detail drawer.
- **File and folder icons** (#532): macOS-style built-in vector icons and faster large-folder browsing.
- **Resilient in-app update downloads** (#371): HTTP Range resume, automatic retries, idle timeout and macOS system proxy (including PAC) fixes.
- **Linux / Daemon global search** (#375): lightweight path-index fallback for Linux desktops without a system index and headless Daemon; restores global filename/folder/media search and federated search.

### Known limitations

- Mount supports S3 and Sonar Connect / Daemon only. macOS requires 26+, Windows requires official WinFsp, Linux requires fuse3; Android and iOS are not supported. S3 rename/move returns `ENOTSUP` and read-only connections stay read-only.
- AI Gateway (MCP) is off by default and read-only by default. Semantic search requires an external Ollama or OpenAI-compatible service; no models are bundled.
- Provider Exec for the `$` command panel covers local and SSH in v1 and does not enable remote command execution for Daemon / Sonar Connect.
