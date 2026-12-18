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
  <a href="https://11ucas.github.io/Sonar/">Website</a> ·
  <a href="https://github.com/11ucas/Sonar/releases">Download</a> ·
  <a href="https://11ucas.github.io/Sonar/alpha/">Alpha builds</a> ·
  <a href="CHANGELOG.md">Changelog</a>
</p>

<p align="center">
  <img src="docs/screenshots/main-light-split.png" alt="Sonar main window" width="760" />
</p>

## About

Your files are scattered across a laptop, a NAS, servers, cloud storage and a phone, and you end up switching between several tools to reach them. In Sonar they are just devices in one window: search them, preview them, and copy between them.

The desktop app draws a native GPU interface with Go and [MyGo](https://mygo.run/zh), with no Electron. The Android app uses Kotlin and Jetpack Compose. Both share one Go core.

## Features

- **Three-pane UI**: sidebar, file area (list, grid and tree views, tabs and split panes), and a preview pane.
- **Quick search**: Spotlight on macOS, Windows Search on Windows. `/` searches folders only, `#` searches Finder tags, `?` searches file contents, `@host` searches other devices.
- **Preview**: code, Markdown, images, audio and video, PDF, tables and archives. Extensible with plugins.
- **Multiple devices**: connect other computers through `sonar daemon`, SSH/SFTP or Sonar Connect, then search and copy files across them.
- **Object storage**: AWS S3, Cloudflare R2, Alibaba Cloud OSS, Tencent Cloud COS, Qiniu Kodo, Volcano Engine TOS, and S3-compatible endpoints such as MinIO.
- **Sonar Space**: a staging area across devices. Collect files first, then copy, move or compress them in one go.
- **Finder tags**: read and edit system tags directly on macOS.
- **Pure Go build**: `CGO_ENABLED=0` by default, a single binary.

## Install

Stable builds are on [Releases](https://github.com/11ucas/Sonar/releases). Test builds of feature branches are on the [Alpha page](https://11ucas.github.io/Sonar/alpha/).

| Platform | Requirements | Package |
| --- | --- | --- |
| macOS | arm64 / amd64 | `.dmg`, `.zip` |
| Windows | Windows 10/11, WebView2 Runtime | portable `.zip`, run `sonar.exe` |
| Linux | GTK 3, WebKitGTK 4.1 | `.tar.gz` |
| Android | Android 13+ | `.apk`, share-only: it cannot browse local phone files |

**macOS**: the install script is the easiest way.

```bash
curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash
```

If you install manually and Gatekeeper blocks the first launch, run `xattr -cr /Applications/Sonar.app`. Releases are currently ad-hoc signed, so permissions such as Full Disk Access may need to be granted again after an update. To keep them, you can [build and sign it yourself](docs/macos-signing.md).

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
- Turn on **Settings → Sonar Connect**, then **Add device** generates a one-time link and QR code that is valid for 10 minutes. Paste it on another computer to connect.
- Opening a directory that contains `.git` switches to Git Project mode.

Command line:

```bash
sonar search --in ~/Documents "report"                        # search
sonar daemon --listen 0.0.0.0:9842 --name nas --pair          # run a daemon on a remote machine
sonar daemon --connect                                        # expose this machine via Sonar Connect
```

## Configuration

Settings live in `config.toml`: shortcuts, the Sonar Connect relay, preview plugins and more. Most of them can also be changed in the Settings UI. For example, to change shortcuts:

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
- [Building and signing on macOS](docs/macos-signing.md)
- [Android build](android/README.md) · [Sonar Connect relay](connectivity/README.md)

## Contributing

Issues and pull requests are welcome. Please read [AGENTS.md](AGENTS.md) first; it describes the full workflow: open an Issue, branch from `main` as `feat/<name>-<date>`, add a note under `.changesets/`, then push and let Actions open the PR. For release cadence and CI, see [Development and release process](docs/development.md).

```bash
make test    # unit tests
make e2e     # end-to-end tests
```

## License

[MIT](LICENSE)
