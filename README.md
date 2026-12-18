<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="packaging/logo-dark.svg" />
    <source media="(prefers-color-scheme: light)" srcset="packaging/logo-light.svg" />
    <img alt="SONAR" src="packaging/logo-light.svg" height="52" />
  </picture>
</h1>

<p align="center">
  <strong>更聪明、多端随行的 Finder</strong><br />
  面向 macOS、Windows、Linux 与 Android 的极简跨平台文件管理器
</p>

<p align="center">
  <a href="https://github.com/11ucas/Sonar/releases"><img alt="GitHub Release" src="https://img.shields.io/github/v/release/11ucas/Sonar?style=flat-square" /></a>
  <a href="https://github.com/11ucas/Sonar/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/11ucas/Sonar/actions/workflows/ci.yml/badge.svg" /></a>
  <img alt="Platforms" src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux%20%7C%20Android-4b5563?style=flat-square" />
</p>

<p align="center">
  <a href="https://11ucas.github.io/Sonar/">官网</a> ·
  <a href="https://github.com/11ucas/Sonar/releases">正式版下载</a> ·
  <a href="https://11ucas.github.io/Sonar/alpha/">Alpha 构建</a> ·
  <a href="CHANGELOG.md">更新日志</a> ·
  <a href="#文档">文档</a>
</p>

**目录**：[项目简介](#项目简介) · [核心特性](#核心特性) · [安装与运行](#安装与运行) · [使用说明](#使用说明) · [配置](#配置) · [文档](#文档) · [贡献指南](#贡献指南) · [许可证](#许可证)

## 项目简介

Sonar 是一款面向 macOS、Windows、Linux 与 Android 的跨平台文件管理器，采用极简黑白灰设计语言。桌面端基于 Go 与 [MyGo](https://mygo.run/zh) 绘制原生 GPU 界面，Android 端基于 Kotlin 与 Jetpack Compose，两端共用同一套 Go 核心（搜索、预览、文件操作、远程连接与对象存储）。默认以纯 Go、零 CGO 方式构建，不捆绑 Electron 或浏览器运行时。

更多介绍见[官网](https://11ucas.github.io/Sonar/)。

## 核心特性

| 标题 | 描述 | 截图 |
| --- | --- | --- |
| 原生 GPU 三栏界面 | 侧边栏、多标签 / 分屏文件区、列表 / 网格 / 树形视图、可点击编辑的面包屑地址栏（`Cmd/Ctrl+L`）均由 MyGo 原生 GPU 绘制；右侧预览区按文件类型按需挂载 WebView，支持多预览标签与嵌套分屏。 | <img src="docs/screenshots/main-light-split.png" alt="三栏界面与分栏预览" width="420" /> |
| 系统快搜与目录搜索 | macOS 复用 Spotlight，Windows 复用 Windows Search。支持 `/` 只搜目录、`#` 按 Finder 标签筛选、`?` 搜正文、`@主机` 搜已配对设备（`@all` 联邦搜索）；目录标签页按 `Tab` 切换全局与当前目录搜索。 | <img src="docs/screenshots/quick-jump-dark.png" alt="全局快搜浮窗与前缀提示" width="420" /> |
| 插件化多格式预览 | 内置代码、Markdown、图片 / 音视频、PDF、CSV / TSV、Excel、JSON 与压缩包共 8 个只读预览插件；支持 `~/.config/sonar/plugins/` 第三方插件与 `config.toml` CLI 适配器。 | <img src="docs/screenshots/image-gallery-dark.png" alt="图片网格预览" width="420" /> |
| Finder 原生标签 | macOS 上直接读取和编辑文件现有的 Finder 标签，按标签聚合浏览，支持分页、排序、过滤与拖拽编辑；目标主机不支持标签时隐藏该列，并提示标签不会随跨主机操作复制。 | <img src="docs/screenshots/context-menu-dark.png" alt="右键菜单中的 Finder 标签操作" width="420" /> |
| 跨主机互联与对象存储 | 无头 mTLS `sonar daemon`（6 位配对码 + Ed25519 指纹钉扎）、Sonar Connect 中转（一次性 URL / 二维码）、零部署 SSH / SFTP，以及 AWS S3、Cloudflare R2、阿里云 OSS、腾讯云 COS、七牛云 Kodo、火山引擎 TOS 与自定义 S3 端点；支持 `@host` 联邦搜索与跨主机流式传输。 | <img src="docs/screenshots/add-host-modal-dark.png" alt="添加设备与连接方式选择" width="420" /> |
| 效率工作流 | Sonar Space 跨主机暂存空间（按 5 分钟分组，支持批量复制、剪切、移动、发送、压缩与移出，macOS 刘海显示提醒）、Git Project 模式、右键「压缩至」、可自定义快捷键与中英文界面。 | <img src="docs/screenshots/multiselect-dark.png" alt="多选与批量操作" width="420" /> |
| 纯 Go 零 CGO | 默认 `CGO_ENABLED=0`，可从源码交叉编译 macOS / Windows / Linux 单二进制；GitHub Actions 自动构建四端安装包。 | — |

## 安装与运行

正式版在 [GitHub Releases](https://github.com/11ucas/Sonar/releases) 发布；功能分支的测试构建发布在 [Alpha 下载页](https://11ucas.github.io/Sonar/alpha/)，不创建 Release 或 tag。如果最新正式版暂未包含某个平台的产物，可先从 Alpha 下载页获取该平台的测试构建。

| 平台 | 架构 | 系统要求 | 产物 |
| --- | --- | --- | --- |
| macOS | arm64 / amd64 | macOS 13+ | `.dmg`、`.zip` |
| Windows | amd64 / arm64 | Windows 10/11，需 WebView2 Runtime | 便携版 `.zip`，解压后运行 `sonar.exe` |
| Linux | amd64 / arm64 | GTK 3、WebKitGTK 4.1 | `.tar.gz` |
| Android | arm64 / x86_64 | Android 13+ | 签名 `.apk`（仅作为 Sonar Connect 共享端） |

### macOS

推荐使用一键安装脚本（自动识别 Apple Silicon / Intel，并清除浏览器隔离属性）：

```bash
curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash
```

脚本支持 `--user`（安装到 `~/Applications`）、`--with-daemon`（同时安装 LaunchAgent）与 `--open`（安装后启动）。也可以从 GitHub Releases 下载对应架构的 `.dmg`（拖拽 `Sonar.app` 到 `Applications`）或 `.zip`。

公开正式版目前使用 ad-hoc 签名。若通过浏览器下载后首次打开被 Gatekeeper 拦截，执行一次：

```bash
xattr -cr /Applications/Sonar.app
```

> ad-hoc 签名无法让 macOS 在更新或重新构建后长期识别同一个应用，隐私权限可能丢失。需要稳定保留完全磁盘访问等权限时，请使用下方的本机固定签名构建。

<details>
<summary>本机构建：固定签名与完全磁盘访问权限</summary>

先为当前 macOS 登录账号创建一次固定的本机代码签名身份（证书与私钥只保存在登录钥匙串，不会进入仓库）：

```bash
./packaging/macos/setup-local-signing.sh
./packaging/macos/build-app.sh arm64 <版本号>
```

将 `dist/macos-arm64/Sonar.app` 放入 `Applications` 后启动。本机签名构建会禁用应用内自动更新，避免公开的 ad-hoc 包覆盖稳定签名身份；需要升级时，用同一证书重新构建并手动替换。构建脚本支持通过 `SONAR_CODESIGN_IDENTITY` 指定其他稳定身份；只有明确接受权限不稳定的临时构建才应设置 `SONAR_ALLOW_ADHOC=1`。

如果安装过旧的 ad-hoc 版本并产生混乱的权限记录，先退出 Sonar，再重置该 Bundle ID 的 TCC 记录：

```bash
tccutil reset All com.11ucas.sonar
```

随后用同一身份重新构建、替换 `Applications/Sonar.app` 并启动，只需授予一次完全磁盘访问权限。重新生成或更换证书会改变应用身份，届时需要重新授权。

</details>

### Windows

从 GitHub Releases 下载 `Sonar-<版本>-windows-<arch>.zip`，解压后运行 `sonar.exe`。当前提供便携版，无需安装。系统需具备 WebView2 Runtime（Windows 11 已内置，Windows 10 通常随 Edge 提供；缺失时请先安装 Microsoft Edge WebView2 Runtime）。

### Linux

从 GitHub Releases 下载 `sonar-<版本>-linux-<arch>.tar.gz`，解压后进入目录执行：

```bash
./packaging/linux/install.sh
# 可选：同时启用 systemd --user 守护进程
./packaging/linux/install.sh --with-daemon
```

安装脚本会把 `sonar` 安装到 `~/.local/bin`，并写入桌面入口、图标以及 Nautilus / Dolphin 的「Send to Sonar」右键菜单。

运行时依赖 GTK 3 与 WebKitGTK 4.1：

```bash
# Debian / Ubuntu
sudo apt install libgtk-3-0 libwebkit2gtk-4.1-0
```

Ubuntu 24.04 及更新版本如提示找不到 `libgtk-3-0`，请改用 `libgtk-3-0t64`。

### Android

Android 13 及以上（arm64 设备与 x86_64 模拟器）。从 [Alpha 下载页](https://11ucas.github.io/Sonar/alpha/) 或 GitHub Releases 下载签名 APK。Android 仅作为 Sonar Connect 共享端：授权手机目录、开启共享并生成邀请，由电脑连接访问；不提供从手机连接其他设备或浏览手机本地文件的入口。构建说明见 [android/README.md](android/README.md)。

### 从源码构建与运行

环境要求：Go 1.27.4+（以 `go.mod` 为准）。

```bash
# 编译纯 Go 单二进制（CGO_ENABLED=0）
make build
./bin/sonar

# 也可以直接使用 go
CGO_ENABLED=0 go build -trimpath -o bin/sonar ./cmd/sonar
./bin/sonar
```

启动时可在命令后附加初始目录（例如 `./bin/sonar ~/Documents`）。`make test` 运行全部单元测试，`make e2e` 运行核心端到端测试；打包命令见[贡献指南](#贡献指南)。

## 使用说明

### 界面与工作区

- 三栏布局：左侧栏（收藏、位置、iCloud 云盘、最近使用、Finder 标签、Sonar Space）、中间文件区（列表 / 网格 / 树形视图，多标签与分屏）、右侧预览区（按文件类型挂载预览插件，支持多预览标签与嵌套分屏）。
- 地址栏可直接点击编辑，或按 `Cmd/Ctrl+L`；`Cmd/Ctrl+/` 打开快捷键速查面板。
- 列表视图中单击文件夹或压缩包可展开多栏预览；右键菜单支持「压缩至」与「在新窗口打开」。
- 打开包含 `.git` 的本地仓库时，默认进入 Git Project 展示模式（树形视图、预览与隐藏文件），工具栏提供工作树与分支操作。
- Sonar Space 暂存空间可跨主机收集文件引用，按 5 分钟分组，支持批量复制、剪切、移动、发送、压缩与移出；macOS 刘海会显示待处理提醒。
- 支持中英文界面，以及跟随系统 / 深色 / 浅色主题。

### 快速搜索

按 `Cmd/Ctrl+K` 打开全局快搜。查询前缀如下：

| 前缀 | 作用 | 示例 |
| --- | --- | --- |
| （无） | 路径与文件名模糊匹配 | `snr/int/pv` |
| `/` | 只搜目录 | `/设计` |
| `#` | 按 Finder 原生标签筛选，支持引号精确匹配 | `#重要 报告`、`#"重要" 报告` |
| `?` | 搜索文件正文 | `?TODO` |
| `@` | 搜索指定已配对主机；`@all` 搜索所有在线主机 | `@nas 日志` |

在目录标签页中按 `Tab` 可在全局搜索与当前目录及子目录之间切换（`@主机` 与 `#标签` 模式除外）。macOS 使用 Spotlight，Windows 使用 Windows Search；Linux、SSH、对象存储等没有系统索引的目录可通过 `Tab` 直接扫描当前目录及子目录。

### 设备与远程连接

打开 **设置 → 设备** 可集中管理本机、Sonar Connect、SSH 与对象存储连接。设备页只负责管理，切换设备仍通过左上角设备选择器完成。添加与编辑共用同一个弹窗：

- **Sonar Connect**：粘贴另一台设备生成的一次性邀请 URL。连接成功后自动采用对端设备名，重名时追加短 Host ID；中转 URL 固定，只能改名，移除后重新配对才能更换主机。旧直连 Daemon 记录仍可加载并编辑地址，但新界面不再创建普通 Daemon，CLI 仍提供 `sonar daemon`。
- **SSH / SFTP**：填写主机、端口、用户名、初始目录与认证信息。已保存密码不会回显，留空保持，可显式清除。
- **对象存储**：选择服务商预设并填写 Bucket、Prefix、区域、端点与认证方式（见下节）。

名称修改可离线保存；地址、初始目录、Bucket、认证方式或凭据发生变化时会先验证连接。删除主机会先显示原生破坏性确认，确认后清除该主机的离线索引快照与已保存凭据，所有位于该主机的窗口和标签页回到本机目录；此操作不可撤销。

### 对象存储

从设备菜单打开「添加设备」→「对象存储」，内置以下服务商预设：

| 服务商 | 端点与说明 |
| --- | --- |
| AWS S3 | 支持本地 AWS Profile 与静态 / 临时密钥，默认开启原子条件写入 |
| Cloudflare R2 | 填写账户 S3 API Endpoint，默认开启原子条件写入 |
| 阿里云 OSS | 填写地域 ID 自动推导 `https://s3.oss-<region>.aliyuncs.com`，支持 `oss-` 前缀归一化 |
| 腾讯云 COS | 填写地域 ID 自动推导 `https://cos.<region>.myqcloud.com`，存储桶需含 `-<AppID>` 后缀 |
| 七牛云 Kodo | 填写区域 ID 自动推导 `https://s3.<region>.qiniucs.com` |
| 火山引擎 TOS | 填写地域 ID 自动推导 `https://tos-s3-<region>.volces.com` |
| 自定义 | 支持 MinIO、Ceph 等任意 S3 兼容端点 |

四家国内云存储默认使用 Virtual-Hosted 寻址与密钥认证，可在「高级设置」中覆盖自定义端点（内网 VPC / 传输加速 / CNAME）、切换路径式寻址或开启条件写入。每个连接指向一个已知桶，可限定起始前缀，也可选用只读模式；凭据（含可选 STS Session Token）由系统凭据库保存，已保存凭据不会回显，留空保持、填写则整体替换；凭据库不可用时仅在当前会话有效。

桶按前缀分页浏览，支持预览、下载、新建文件 / 空文件夹、上传、替换及删除。开启条件写入的端点使用原子 `If-None-Match` / `If-Match` 校验；关闭条件写入的端点通过 `HeadObject` / `ListObjects` 预检冲突并在用户确认后安全覆盖。删除空文件夹只移除目录标记。对象存储连接不建立索引，也不提供应用内删除撤销。

### Sonar Connect 与 Android

在 **设置 → Sonar Connect** 直接打开开关即可使用内置中转，无需填写地址；如需自建服务，可在高级设置中覆盖中转地址。上线后点击 **添加设备** 会生成 10 分钟有效、单次使用的 URL 与二维码，另一台桌面端在 **添加设备 → Sonar Connect** 粘贴该 URL 即可连接。

Android 端仅作为共享端：授权手机目录并开启共享后生成邀请，由电脑连接访问；不提供从手机连接其他设备或浏览手机本地文件的入口。Android 13 及以上可从 [Alpha 下载页](https://11ucas.github.io/Sonar/alpha/) 安装签名 APK。

CLI 主机使用同一套能力：

```bash
./bin/sonar daemon --connect
# 自建中转时覆盖默认地址
./bin/sonar daemon --connect --relay https://connect.example.com
# 主机停止后管理已配对客户端
./bin/sonar connect clients list
./bin/sonar connect clients revoke <fingerprint>|--all
```

### 快捷键

打开 **设置 → 快捷键** 可搜索、录制、清空或恢复单个命令的快捷键，修改会立即生效并写入 `config.toml`。全局 Quick Jump 热键注册失败时会保留原绑定，并在设置页显示错误。`Cmd/Ctrl+/` 打开的速查面板保持只读，但会实时显示当前绑定，并可跳转到快捷键设置。

`[shortcuts]` 表按动作 ID 保存别名槽位，数组下标对应现有槽位；空字符串表示清空该槽位，缺少的槽位会回退到默认绑定。`CmdOrCtrl` 在 macOS 上表示 `Command`，在 Linux / Windows 上表示 `Control`；也可以显式使用 `Cmd`、`Ctrl`、`Alt`、`Shift`、F1–F12 及常用特殊键。旧配置中的顶层 `global_shortcut` 仍受支持；若 `[shortcuts]` 中存在 `quick_jump_global`，则以新配置为准。系统编辑键、方向键、Enter/Esc 等保持固定，不在可编辑范围内。配置示例见[配置](#配置)。

### 命令行

```bash
sonar [目录]                         # 启动桌面端（可指定初始目录）
sonar search [--in 目录] <查询>      # 使用系统索引，或扫描指定目录搜索
sonar daemon --listen 0.0.0.0:9842 --name linux-nas --pair
sonar daemon --connect [--relay https://connect.example.com]
sonar connect clients list
sonar connect clients revoke <fingerprint>|--all
sonar --version
```

`sonar daemon` 会生成 6 位一次性配对码，并以 mTLS 与 Ed25519 证书指纹钉扎保护连接；`sonar connect clients` 仅在主机停止后使用。

## 配置

### 配置文件与数据目录

| 用途 | 默认路径 | 覆盖方式 |
| --- | --- | --- |
| 配置文件 | `~/.config/sonar/config.toml` | `XDG_CONFIG_HOME` |
| 第三方预览插件 | `~/.config/sonar/plugins/` | 随配置目录 |
| 本地数据库与日志 | macOS：`~/Library/Application Support/sonar`；Linux / Windows：`~/.local/share/sonar` | `XDG_DATA_HOME` |

设置页中的修改会写回 `config.toml`，也可以手动编辑后重启应用。

### 常用配置示例

```toml
# 外观与语言
theme = "system"              # system | dark | light
language = "auto"             # auto | en | zh-CN

# 文件浏览
show_hidden = false
device_switch_mode = "auto"   # auto | current_window | new_window

# Sonar Connect 中转
[connect]
enabled = false               # 在「设置 → Sonar Connect」打开后自动更新
relay_url = ""                # 留空使用内置官方中转；自建时填写 HTTPS 地址

# 快捷键（动作 ID -> 别名槽位）
[shortcuts]
quick_jump = ["CmdOrCtrl+K", "CmdOrCtrl+Shift+F"]
quick_jump_global = ["CmdOrCtrl+Shift+Space"]
view_grid = ["CmdOrCtrl+2"]
rename = ["F2", ""]

# 自定义预览：调用本地 CLI 渲染冷门格式
[[cli_adapters]]
name = "exif-inspect"
extensions = [".raw", ".cr2", ".nef", ".dng"]
command = ["exiftool", "-j", "{path}"]
output_type = "json"          # text | html | image | json
timeout_ms = 2000
max_output_bytes = 2097152
```

其他配置项（如 `git_auto_tree`、`image_auto_grid`、`auto_folder_size`、`terminal_cmd`、`default_apps`、`favorites`、`ignore_names` 等）通常由设置页维护。

### 环境变量

| 变量 | 作用 |
| --- | --- |
| `XDG_CONFIG_HOME` | 覆盖配置目录（实际使用 `<dir>/sonar`） |
| `XDG_DATA_HOME` | 覆盖数据目录（实际使用 `<dir>/sonar`） |
| `SONAR_CONNECT_BASE_URL` | 覆盖 CLI 主机的 Sonar Connect 中转地址 |
| `SONAR_CONNECT_HOST_SECRET` | 自建中转的部署口令 |
| `SONAR_CODESIGN_IDENTITY` | macOS 本机构建使用的稳定签名身份 |
| `SONAR_ALLOW_ADHOC` | 允许 macOS 临时 ad-hoc 构建（仅调试） |

### Sonar Connect 中转配置

中转 Relay URL 的优先级为 `--relay` > `SONAR_CONNECT_BASE_URL` > `config.toml` 的 `[connect] relay_url` > 内置官方地址。部署口令的优先级为 `--host-secret-file` > `SONAR_CONNECT_HOST_SECRET` > 系统钥匙串；仅当中转部署时设置了 `CONNECT_HOST_SECRET` 才需要填写，它不参与端到端文件访问认证。除本地 Wrangler 开发可用的 `http://127.0.0.1:<port>` 外，只接受 HTTPS。中转服务位于 `connectivity/`，部署、测试、API 与安全说明见 [connectivity/README.md](connectivity/README.md)。

## 文档

| 文档 | 说明 |
| --- | --- |
| [docs/architecture.md](docs/architecture.md) | 架构设计与模块划分 |
| [docs/ui-design.md](docs/ui-design.md) | UI 设计规范（Monochrome Minimalist） |
| [docs/multi-platform-testing.md](docs/multi-platform-testing.md) | 多系统验证流程与证据要求 |
| [docs/object-storage-testing.md](docs/object-storage-testing.md) | 对象存储实网测试 |
| [android/README.md](android/README.md) | Android 构建与安装 |
| [connectivity/README.md](connectivity/README.md) | Sonar Connect 中转服务部署与 API |
| [CHANGELOG.md](CHANGELOG.md) | 版本更新日志 |
| [AGENTS.md](AGENTS.md) | 研发流程与仓库约定 |

## 贡献指南

欢迎通过 Issue 和 Pull Request 参与改进。提交前请先阅读 [AGENTS.md](AGENTS.md)，仓库的研发流程以它为准。

1. 先确认或创建 Issue：问题修复使用 `Bug`，功能或优化使用 `Feature`。
2. 从最新 `origin/main` 开分支：`feat/<slug>-YYYY-MM-DD` 或 `fix/<slug>-YYYY-MM-DD`。
3. 实现并验证：`make test` 运行全量单元测试，`make e2e` 运行核心端到端测试；涉及强 OS 原生特性的改动按 [docs/multi-platform-testing.md](docs/multi-platform-testing.md) 在受影响的系统上复验。
4. 新增 `.changesets/<slug>.md`（`issue` 指向仍然打开的 Issue），格式见 [.changesets/README.md](.changesets/README.md)。
5. 提交并推送。Actions 会自动开 PR、跑 CI 与 changeset 检查；全部通过后把 Alpha 构建发布到 [Alpha 下载页](https://11ucas.github.io/Sonar/alpha/)。

`main` 上出现新的 changeset 后，Actions 会维护 `release/next` PR 与每日发版 Issue；每天 18:00（上海时间）在 Release Gate 全部通过后自动合并并发布正式版到 GitHub Releases。不要手动合并 `release/next` 或直接推 `main`；升中版本或大版本时先更新根目录 `VERSION`。

本地开发环境：Go 1.27.4+（见 `go.mod`）；Connectivity 与官网使用 Node.js 22+；Android 使用 JDK 17、Android SDK 36、build-tools 36.0.0 与 NDK 28.2.13676358（见 [android/README.md](android/README.md)）。

常用命令：

```bash
make test          # 全量单元测试
make e2e           # 核心端到端测试
make build         # 编译 bin/sonar
make package-all   # 构建 macOS / Linux / Windows 安装包（在 macOS 上执行）
make screenshots   # 重新渲染 docs/screenshots 下的 UI 快照
```

项目结构：

| 路径 | 说明 |
| --- | --- |
| `cmd/sonar` | 桌面端与 CLI 入口 |
| `cmd/mobile` | Android `gomobile` 导出层 |
| `internal/` | Go 核心：引擎、搜索、预览、文件操作、远程连接、对象存储与 UI |
| `plugins/` | 内置 WebView 预览插件 |
| `android/` | Android 客户端（Kotlin + Jetpack Compose） |
| `connectivity/` | Sonar Connect Cloudflare Worker 中转 |
| `packaging/` | 各平台打包、安装与发布脚本 |
| `website/` | 官网与 Alpha 下载页 |
| `docs/` | 架构、UI、多系统验证与测试报告 |

对象存储实网测试需要专用测试桶，说明见 [docs/object-storage-testing.md](docs/object-storage-testing.md)；测试凭据需按 `AGENTS.md` 的约定从 1Password 读取。

## 许可证

本项目以 [MIT 许可证](LICENSE) 开源，可免费用于个人或商业项目，包括修改与分发，只需保留版权声明和许可文本。软件按「原样」提供，不附带任何担保。完整条款见 [LICENSE](LICENSE)。
