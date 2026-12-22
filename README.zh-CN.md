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
  <a href="README.md">English</a> · <strong>简体中文</strong>
</p>

<p align="center">
  <a href="https://mysonar.app/">官网</a> ·
  <a href="https://github.com/11ucas/Sonar/releases">下载</a> ·
  <a href="https://mysonar.app/alpha/">Alpha 构建</a> ·
  <a href="CHANGELOG.md">更新日志</a>
</p>

<p align="center">
  <img src="docs/readme/zh/hero.gif" alt="Sonar 桌面端动态演示" width="960" />
</p>

## 简介

Sonar 想解决的是：文件散落在笔记本、NAS、服务器、云存储和手机里，却要在好几个工具之间来回切。在 Sonar 里它们是同一个窗口里的几个设备，可以直接搜索、预览，也可以在设备之间拷贝。

桌面端用 Go 和 [MyGo](https://mygo.run/zh) 绘制原生 GPU 界面，不带 Electron。Android 端用 Kotlin 和 Jetpack Compose，两端共用一套 Go 核心。

## 特性

### 1. 简洁一致的多端界面

macOS、Windows 和 Linux 共用同一套 MyGo 原生界面：侧边栏、列表/网格/树形/画廊视图、多标签与分栏、可编辑面包屑地址栏和右侧预览区保持一致的交互与快捷键。

<p align="center">
  <img src="docs/readme/zh/01-platforms.png" alt="Sonar 在 macOS、Windows 和 Linux 上的界面" width="960" />
</p>

### 2. 全局搜索

`Cmd/Ctrl+K` 打开全局快搜：macOS 复用 Spotlight，Windows 复用 Windows Search，Linux、SSH 与 S3 可搜索当前目录及子目录。`/` 只搜目录，`#` 按 Finder 标签筛选，`?` 搜索文件正文，`@主机` 搜已配对设备（`@all` 联邦搜索）；结果会高亮匹配片段并直接定位文件。

<p align="center">
  <img src="docs/readme/zh/02-search.gif" alt="带 / # ? @ 前缀的全局快搜" width="960" />
</p>

### 3. 丰富的多格式预览

右侧预览区内置代码、Markdown、图片/音视频、PDF、Word（DOCX）、表格（CSV/TSV/Excel）、JSON 与压缩包预览；列表视图还支持多栏展开浏览文件夹与压缩包内容。可在 `~/.config/sonar/plugins/` 安装第三方插件，或在 `config.toml` 中接入 CLI 适配器扩展格式。

<p align="center">
  <img src="docs/readme/zh/03-preview.gif" alt="在 Markdown、代码、表格、PDF、压缩包和视频预览间切换" width="960" />
</p>

### 4. 一个入口，管理多种设备

**远程终端**：通过零部署的 SSH/SFTP，或 Sonar Connect 中转连接其他 Windows、macOS、Linux 设备。在 **设置 → Sonar Connect** 开启后，在「连接」页签分享二维码或链接，在另一台电脑粘贴即可；链接在重新生成前持续有效。连接手机时，在「添加设备 → Sonar Connect」选择「用手机扫码」，再用 Android App 扫描一次性二维码并确认要开放的目录即可。Android 仅作为 Sonar Connect 共享端。

**对象存储**：支持 AWS S3、Cloudflare R2、阿里云 OSS、腾讯云 COS、七牛云 Kodo、火山引擎 TOS 以及 MinIO/Ceph 等 S3 兼容端点，可预览、上传、替换文件，并支持条件写入冲突保护。

<p align="center">
  <img src="docs/readme/zh/04-devices.gif" alt="切换到远程 SSH 设备并浏览文件" width="960" />
</p>

<p align="center">
  <img src="docs/readme/zh/04-storage-presets.png" alt="对象存储服务商预设" width="440" />
  &nbsp;
  <img src="docs/readme/zh/04-storage-browse.png" alt="浏览并预览 S3 桶中的文件" width="440" />
</p>

### 5. Dev Mode

打开包含 `.git` 的目录会自动进入 Dev Mode：自动启用树形视图、隐藏文件、预览区与右侧固定 Dev 侧栏。可在侧栏切换或新建分支与 worktree，在堆叠 diff Tab 中审阅未提交改动，通过 `gh` 查看当前分支的 GitHub Pull Request，并默认直接编辑 Code / JSON / Markdown 文件。

<p align="center">
  <img src="docs/readme/zh/05-git.gif" alt="Dev Mode 与分支、工作树弹层" width="960" />
</p>

### 6. 暂存空间

Sonar Space 是跨主机暂存区：可以把本机、远程主机和对象存储中的文件先收集到一起，按 5 分钟时间窗分组，单条 7 天后自动过期；支持批量复制、剪切、移动、发送、压缩到暂存空间（ZIP / TAR / TAR.GZ / TAR.XZ / TAR.ZST）和移出。macOS 刘海或顶部胶囊会显示待处理提醒。

<p align="center">
  <img src="docs/readme/zh/06-space.gif" alt="将文件加入暂存空间并原地压缩" width="960" />
</p>

### 7. Finder 原生标签

在 macOS 上直接读写文件已有的 Finder 原生标签。侧边栏按标签聚合浏览，支持分页、排序、过滤与拖拽编辑；在 **更多 → 设置 Finder 标签** 中可多选批量勾选、新建标签并选择颜色。目标主机不支持标签时界面会隐藏标签列，并提示标签不会随跨主机操作复制。

<p align="center">
  <img src="docs/readme/zh/07-tags.png" alt="带原生标签颜色的 Finder 标签编辑器" width="960" />
</p>

### 8. 基于 MyGo 的性能与内存

桌面界面由 Go 与 MyGo 直接进行原生 GPU 绘制，不携带 Electron，也不打包 Chromium；仅富媒体预览按需挂载并复用同一个 WebView。应用默认以 `CGO_ENABLED=0` 构建为单个可执行文件。

| 实测环境：Apple M1 Pro / 32 GB / macOS 26.5.1（2026-12-20 重测） | 结果 |
| --- | --- |
| 冷启动到首帧（全新数据目录，3 次中位数） | **154 ms** |
| 启动后空闲内存（5 秒） | **约 137 MiB RSS** |
| 20 万路径模糊搜索（核心引擎，p50 / p95） | **9.6 / 11.4 ms** |
| 发布构建单文件体积（`CGO_ENABLED=0`） | **35.7 MiB** |

搜索为 20 万条合成路径核心引擎，5 类查询各 40 次；实际表现会随机器、文件库规模与运行状态变化。

## 安装

正式版在 [Releases](https://github.com/11ucas/Sonar/releases)，功能分支的测试版在 [Alpha 下载页](https://mysonar.app/alpha/)。

| 平台 | 要求 | 安装包 |
| --- | --- | --- |
| macOS | arm64 / amd64 | `.dmg`、`.zip` |
| Windows | Windows 10/11，需要 WebView2 Runtime | 安装包 `.exe`（推荐）、便携版 `.zip` |
| Linux | GTK 3、WebKitGTK 4.1 | `.tar.gz` |
| Android | Android 13+ | `.apk`，只能作为共享端，不能浏览手机本地文件 |

**代码签名**：Windows 版本通过 SignPath Foundation 项目进行代码签名。**Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org)。** macOS 版本使用 Apple Developer ID 签名并通过 Apple 公证。详见[代码签名政策](CODE_SIGNING_POLICY.md)和[隐私政策](docs/privacy.md)。

**macOS** 推荐用安装脚本：

```bash
curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash
```

macOS 版本使用 Developer ID 签名并经 Apple 公证，`.dmg` 和 `.zip` 首次打开不会再被 Gatekeeper 拦截。从旧 ad-hoc 版本升级到本版本时，需要最后重新授权一次完全磁盘访问等系统权限，之后的更新会沿用这些授权。想从源码自行构建和签名，参见[macOS 代码签名与公证](docs/macos-signing.md)。

**Windows** 运行 `Sonar-<版本>-windows-<架构>-setup.exe` 按向导安装即可：默认按用户安装到 `%LOCALAPPDATA%\Programs\Sonar`（无需管理员权限），创建开始菜单和可选桌面快捷方式，在「设置 → 应用」注册卸载入口，并检测 WebView2 Runtime。仍可下载便携版 `.zip`，解压后直接运行 `sonar.exe`。两种包都附带命令行版 `sonar-cli.exe`。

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
- 在 **设置 → Sonar Connect** 开启后，「连接」页签会自动显示二维码和链接（重新生成前持续有效），在另一台电脑上粘贴即可连接。
- 打开带 `.git` 的目录时，会进入 Dev Mode。

命令行：

```bash
sonar search --in ~/Documents "报告"                          # 搜索
sonar daemon --listen 0.0.0.0:9842 --name nas --pair          # 在远端机器上启动守护进程
sonar daemon --connect                                        # 通过 Sonar Connect 暴露本机
```

在 Windows 上请使用 `sonar-cli.exe`（或在已有终端中用 `sonar.exe`）执行这些命令。

## 配置

配置文件是 `config.toml`，快捷键、自建 Sonar Connect 中转地址、预览插件等都在里面。例如修改快捷键：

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
- [macOS 代码签名与公证](docs/macos-signing.md)
- [Windows 代码签名](docs/windows-signing.md)
- [Android 构建](android/README.md) · [Sonar Connect 中转服务](connectivity/README.md)

## 参与贡献

欢迎提 Issue 和 PR。提交前请读 [AGENTS.md](AGENTS.md)，里面是完整的研发流程：先建 Issue，从 `main` 开 `feat/<名称>-<日期>` 分支，加一个 `.changesets/` 说明，然后推送，PR 由 Actions 自动创建。发布节奏和 CI 见[研发与发布流程](docs/development.md)。

```bash
make test    # 单元测试
make e2e     # 端到端测试
```

## 许可证

[MIT](LICENSE)
