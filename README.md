<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="packaging/logo-dark.svg" />
    <source media="(prefers-color-scheme: light)" srcset="packaging/logo-light.svg" />
    <img alt="SONAR" src="packaging/logo-light.svg" height="52" />
  </picture>
</h1>

<p align="center">
  A file manager that reaches all your devices. macOS, Windows, Linux and Android.
</p>

<p align="center">
  <strong>English</strong> · <a href="README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <a href="https://mysonar.app/">Website</a> ·
  <a href="https://github.com/11ucas/Sonar/releases">Download</a> ·
  <a href="https://mysonar.app/alpha/">Alpha builds</a> ·
  <a href="CHANGELOG.md">Changelog</a>
</p>

<p align="center">
  <img src="docs/readme/en/hero.gif" alt="Sonar desktop app in action" width="960" />
</p>

## About

Your files are scattered across a laptop, a NAS, servers, cloud storage and a phone, and you end up switching between several tools to reach them. In Sonar they are just devices in one window: search them, preview them, and copy between them.

The desktop app draws a native GPU interface with Go and [MyGo](https://mygo.run/zh), with no Electron. The Android app uses Kotlin and Jetpack Compose. Both share one Go core.

## Features

### 1. One calm interface across macOS, Windows and Linux

The same native three-pane workspace on every desktop: sidebar, file views (list, grid, tree, gallery), tabs and split panes, editable breadcrumb bar and preview pane share the same shortcuts and interactions across macOS, Windows and Linux.

<p align="center">
  <img src="docs/readme/en/01-platforms.png" alt="Sonar on macOS, Windows and Linux" width="960" />
</p>

### 2. Global search that understands prefixes

Open Quick Jump with `Cmd/Ctrl+K`. macOS uses Spotlight and Windows uses Windows Search; Linux, SSH and S3 search the current directory and its subfolders. Use `/` for folders, `#` for Finder tags, `?` for file contents and `@host` for paired devices (`@all` for federated search); results highlight matched path segments and jump straight to the file.

<p align="center">
  <img src="docs/readme/en/02-search.gif" alt="Global Quick Jump search with / # ? @ prefixes" width="960" />
</p>

### 3. Rich previews for many formats

Preview code, Markdown, images, audio and video, PDF, Word (DOCX), tables (CSV/TSV/Excel), JSON and archives in the right pane. List view also expands folders and archives in place in multiple columns. Extend formats with third-party plugins in `~/.config/sonar/plugins/` or CLI adapters in `config.toml`.

<p align="center">
  <img src="docs/readme/en/03-preview.gif" alt="Switching between Markdown, code, table, PDF, archive and video previews" width="960" />
</p>

### 4. One entry point for every device

**Remote computers.** Connect other Windows, macOS and Linux machines over zero-install SSH/SFTP or through Sonar Connect: enable it in **Settings → Sonar Connect**, then share the QR code or link shown in the Connection tab and paste it on the other computer. The link stays valid until you regenerate it. To connect a phone, choose **Scan with phone** in **Add Device → Sonar Connect**, then scan the one-time QR code from the Android app and confirm which folders to share. Android acts only as a Sonar Connect share endpoint.

**Object storage.** Browse and manage buckets from AWS S3, Cloudflare R2, Alibaba Cloud OSS, Tencent Cloud COS, Qiniu Kodo, Volcengine TOS, or any S3-compatible endpoint such as MinIO/Ceph, with preview, upload, replace and conditional-write conflict protection.

<p align="center">
  <img src="docs/readme/en/04-devices.gif" alt="Switching to a remote SSH device and browsing its files" width="960" />
</p>

<p align="center">
  <img src="docs/readme/en/04-storage-presets.png" alt="Object storage provider presets" width="440" />
  &nbsp;
  <img src="docs/readme/en/04-storage-browse.png" alt="Browsing and previewing files in an S3 bucket" width="440" />
</p>

### 5. Dev Mode

Opening a folder that contains `.git` automatically enters Dev Mode: tree view, hidden files, preview and the fixed right-hand Dev sidebar turn on. Switch or create branches and worktrees from the sidebar, review uncommitted changes in a stacked diff tab, check the current branch's GitHub pull request via `gh`, and edit Code / JSON / Markdown directly by default.

<p align="center">
  <img src="docs/readme/en/05-git.gif" alt="Dev Mode with branch and worktree popovers" width="960" />
</p>

### 6. Sonar Space

A cross-host staging area for files from local, remote and cloud devices. Items are grouped by 5-minute windows and expire after 7 days on their own; select any batch to copy, cut, move, send, compress (ZIP / TAR / TAR.GZ / TAR.XZ / TAR.ZST) or remove. On macOS a notch/top capsule shows pending items.

<p align="center">
  <img src="docs/readme/en/06-space.gif" alt="Adding files to Sonar Space and compressing them in place" width="960" />
</p>

### 7. Native Finder tags

Read and edit existing macOS Finder tags in place. Browse files by tag from the sidebar, with sorting, filtering, pagination and drag-and-drop editing, and manage tags in bulk from **More → Set Finder Tags**, including creating new tags and colors. Hosts without tag support hide the tag column and tell you tags will not copy across hosts.

<p align="center">
  <img src="docs/readme/en/07-tags.png" alt="Finder Tags editor with native tag colors" width="960" />
</p>

### 8. Built on MyGo: speed and memory

The desktop UI is drawn natively on the GPU with Go and MyGo, with no Electron and no bundled Chromium. Rich previews mount a single reused WebView only when needed, and the app builds with `CGO_ENABLED=0` into one self-contained executable.

| Measured on Apple M1 Pro / 32 GB / macOS 26.5.1 (re-measured 2026-12-20) | Result |
| --- | --- |
| Cold start to first frame (fresh data dir, median of 3) | **154 ms** |
| Idle memory after launch (5 s) | **~137 MiB RSS** |
| Fuzzy search over 200,000 paths (core engine, p50 / p95) | **9.6 / 11.4 ms** |
| Release binary size (`CGO_ENABLED=0`) | **35.7 MiB** |

Search uses the core engine over 200k synthetic paths (5 query types × 40 runs); actual numbers depend on machine, library size and runtime state.

## Install

Stable builds are on [Releases](https://github.com/11ucas/Sonar/releases). Test builds of feature branches are on the [Alpha page](https://mysonar.app/alpha/).

| Platform | Requirements | Package |
| --- | --- | --- |
| macOS | arm64 / amd64 | `.dmg`, `.zip` |
| Windows | Windows 10/11, WebView2 Runtime | installer `.exe` (recommended), portable `.zip` |
| Linux | GTK 3, WebKitGTK 4.1 | `.tar.gz` |
| Android | Android 13+ | `.apk`, share-only: it cannot browse local phone files |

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
- Turn on **Settings → Sonar Connect**; the **Connection** tab automatically shows a QR code and link that stay valid until you regenerate them. Paste the link on another computer to connect.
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

[MIT](LICENSE)
