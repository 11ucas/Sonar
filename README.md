<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="packaging/logo-dark.svg" />
    <source media="(prefers-color-scheme: light)" srcset="packaging/logo-light.svg" />
    <img alt="SONAR" src="packaging/logo-light.svg" height="52" />
  </picture>
</h1>

<p align="center">
  一个能连上你所有设备的文件管理器，支持 macOS、Windows、Linux 和 Android。
</p>

<p align="center">
  <a href="https://11ucas.github.io/Sonar/">官网</a> ·
  <a href="https://github.com/11ucas/Sonar/releases">下载</a> ·
  <a href="https://11ucas.github.io/Sonar/alpha/">Alpha 构建</a> ·
  <a href="CHANGELOG.md">更新日志</a>
</p>

<!-- TODO: 介绍视频上传后，把下面的链接换成视频地址（B 站 / YouTube / GitHub 上传的 mp4） -->
<p align="center">
  <a href="https://11ucas.github.io/Sonar/">
    <img src="docs/screenshots/main-light-split.png" alt="Sonar 介绍视频" width="760" />
  </a>
  <br />
  <sub>▶ 介绍视频</sub>
</p>

## 简介

Sonar 想解决的是：文件散落在笔记本、NAS、服务器、云存储和手机里，却要在好几个工具之间来回切。在 Sonar 里它们是同一个窗口里的几个设备，可以直接搜索、预览，也可以在设备之间拷贝。

桌面端用 Go 和 [MyGo](https://mygo.run/zh) 绘制原生 GPU 界面，不带 Electron。Android 端用 Kotlin 和 Jetpack Compose，两端共用一套 Go 核心。

## 特性

- **三栏界面**：侧边栏、文件区（列表、网格、树形，多标签和分屏）、预览区。
- **快搜**：macOS 用 Spotlight，Windows 用 Windows Search。`/` 只搜目录，`#` 搜 Finder 标签，`?` 搜正文，`@主机` 搜其他设备。
- **预览**：代码、Markdown、图片、音视频、PDF、表格、压缩包，也可以写插件扩展。
- **多设备**：通过 `sonar daemon`、SSH/SFTP 或 Sonar Connect 连接其他电脑，跨设备搜索和拷贝文件。
- **对象存储**：AWS S3、Cloudflare R2、阿里云 OSS、腾讯云 COS、七牛云 Kodo、火山引擎 TOS，以及 MinIO 等兼容端点。
- **Sonar Space**：跨设备的暂存区，先把文件攒在一起，再批量复制、移动或压缩。
- **Finder 标签**：macOS 上直接读写系统标签。
- **纯 Go 构建**：默认 `CGO_ENABLED=0`，单个二进制文件。

## 安装

正式版在 [Releases](https://github.com/11ucas/Sonar/releases)，功能分支的测试版在 [Alpha 下载页](https://11ucas.github.io/Sonar/alpha/)。

| 平台 | 要求 | 安装包 |
| --- | --- | --- |
| macOS | arm64 / amd64 | `.dmg`、`.zip` |
| Windows | Windows 10/11，需要 WebView2 Runtime | 便携版 `.zip`，解压后运行 `sonar.exe` |
| Linux | GTK 3、WebKitGTK 4.1 | `.tar.gz` |
| Android | Android 13+ | `.apk`，只能作为共享端，不能浏览手机本地文件 |

**macOS** 推荐用安装脚本：

```bash
curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash
```

手动安装的话，如果首次打开被 Gatekeeper 拦下，执行 `xattr -cr /Applications/Sonar.app`。正式版目前是 ad-hoc 签名，更新后系统权限（如完全磁盘访问）可能需要重新授权。想长期保留权限，可以[自己签名构建](docs/macos-signing.md)。

**Linux** 解压后运行安装脚本，加 `--with-daemon` 会同时启用 `systemd --user` 守护进程：

```bash
sudo apt install libgtk-3-0 libwebkit2gtk-4.1-0   # Ubuntu 24.04+ 用 libgtk-3-0t64
./install.sh
```

### 从源码构建

需要 Go 1.27.4 或更高版本。

```bash
make build        # 输出 bin/sonar
./bin/sonar [初始目录]
```

## 使用

- 点击地址栏或按 `Cmd/Ctrl+L` 输入路径，`Cmd/Ctrl+/` 查看所有快捷键。
- 左上角的设备选择器用来切换设备。添加设备在 **设置 → 设备**，细节见[远程设备与对象存储](docs/remote-hosts.md)。
- 在 **设置 → Sonar Connect** 打开开关后，**添加设备** 会生成一个 10 分钟有效的一次性链接和二维码，在另一台电脑上粘贴即可连接。
- 打开带 `.git` 的目录时，会进入 Git Project 模式。

命令行：

```bash
sonar search --in ~/Documents "报告"                          # 搜索
sonar daemon --listen 0.0.0.0:9842 --name nas --pair          # 在远端机器上启动守护进程
sonar daemon --connect                                        # 通过 Sonar Connect 暴露本机
```

## 配置

配置文件是 `config.toml`，快捷键、Sonar Connect 中转地址、预览插件等都在里面，也可以在设置界面里改。例如修改快捷键：

```toml
[shortcuts]
quick_jump = ["CmdOrCtrl+K"]
rename = ["F2", ""]
```

完整说明见[配置文档](docs/configuration.md)。第三方预览插件放在 `~/.config/sonar/plugins/`。

## 文档

- [架构设计](docs/architecture.md)
- [UI 设计规范](docs/ui-design.md)
- [远程设备与对象存储](docs/remote-hosts.md)
- [配置](docs/configuration.md)
- [macOS 本机签名构建](docs/macos-signing.md)
- [Android 构建](android/README.md) · [Sonar Connect 中转服务](connectivity/README.md)

## 参与贡献

欢迎提 Issue 和 PR。提交前请读 [AGENTS.md](AGENTS.md)，里面是完整的研发流程：先建 Issue，从 `main` 开 `feat/<名称>-<日期>` 分支，加一个 `.changesets/` 说明，然后推送，PR 由 Actions 自动创建。发布节奏和 CI 见[研发与发布流程](docs/development.md)。

```bash
make test    # 单元测试
make e2e     # 端到端测试
```

## 许可证

仓库目前还没有 LICENSE 文件，使用或分发前请先联系作者。
