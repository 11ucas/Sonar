<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="packaging/logo-dark.svg" />
    <source media="(prefers-color-scheme: light)" srcset="packaging/logo-light.svg" />
    <img alt="SONAR" src="packaging/logo-light.svg" height="52" />
  </picture>
</h1>

<p align="center">
  <strong>所有文件，一个窗口——本机、远程、云端与 AI 共用一个原生工作台。</strong>
</p>

<p align="center">
  Go + MyGo 原生 GPU 界面 · 零 Electron · 零内置 WebView · macOS / Windows / Linux · Android &amp; iOS 只读共享端 · ~180 ms 冷启动 · ~137 MiB 内存 · 47.9 MiB 单文件
</p>

<p align="center">
  <a href="README.md">English</a> · <strong>简体中文</strong>
</p>

<p align="center">
  <a href="https://mysonar.app/">官网</a> ·
  <a href="https://mysonar.app/features/">功能手册</a> ·
  <a href="https://mysonar.app/mcp/">MCP 网关</a> ·
  <a href="https://github.com/11ucas/Sonar/releases">下载</a> ·
  <a href="https://mysonar.app/alpha/">Alpha 构建</a> ·
  <a href="CHANGELOG.md">更新日志</a> · <a href="CHANGELOG.en.md">English</a>
</p>

<p align="center">
  <img src="docs/readme/zh/v1-hero.jpg" alt="Sonar 工作台：位置与设备侧边栏与原生 Markdown 预览" width="960" />
</p>

Sonar 把本机磁盘、远程主机、NAS 共享、对象存储、手机与 AI 客户端收进**同一个原生桌面窗口**。Go 与 [MyGo](https://mygo.run/zh) 直接在 GPU 上绘制界面——没有 Electron、没有 Chromium，内置预览也不依赖 WebView。macOS、Windows、Linux 与 Android / iOS 只读共享端共用一套 Go 核心，凭据、权限与审计记录只存一处。

## 既有能力 × 1.0 新增

| 模块 | 既有基础 | 1.0 新增或重建 |
| --- | --- | --- |
| **统一接入** | 本机目录、零部署 SSH / SFTP、Sonar Connect、6 大对象存储预设 + 自定义 S3、Android 只读共享端 | 纯 Go SMB2/3 与 WebDAV、`~/.ssh/config` 导入、多跳 ProxyJump、`known_hosts` SHA256 校验、`rclone.conf` 导入、统一的**位置与设备**、iOS 17+ TestFlight 只读共享端 |
| **系统原生挂载** | — | 在 macOS 26+（FSKit）、Windows 10/11（WinFsp）与 Linux（`fuse3`）上把 S3 和 Sonar Connect / Daemon 挂载为原生磁盘，支持 copy-on-write 暂存与显式冲突保护 |
| **AI 网关（MCP）** | — | 面向 Claude Code、Codex CLI、Cursor、Claude Desktop 与通用 stdio 客户端的 `sonar mcp`：默认关闭且只读、8 类硬编码敏感路径、本机 IPC 与 `operation_logs` 审计 |
| **预览与编辑** | 通过旧版 WebView 插件提供内置格式预览 | **100% 原生 MyGo 渲染，零内置 WebView**：三态 Markdown、PDFium WASM、原生 Word / Excel / CSV / TSV、独立图片编辑器、原生音视频、无 4 MiB 上限的代码编辑器 |
| **工作台与可信操作** | 多标签、4 窗格分屏、Quick Jump、Dev Mode、Sonar Sync、Finder 标签与系统集成 | `$` 命令面板（仅本机 / SSH）、Workspaces、底部暂存区、可选本地语义搜索、持久化操作日志与跨会话回滚、Compare / Apply、共享策略与审计 |
| **平台与交付** | Go + MyGo GPU 渲染、单个 `CGO_ENABLED=0` 二进制 | CI 性能门禁与跨平台热路径基线、Liquid Glass 组件、Linux / Daemon 路径索引回退、更新断点续传、SignPath / Developer ID 签名、Apache-2.0 |

> 完整能力边界与已知限制见[在线功能手册](https://mysonar.app/features/)与 [v1.0 更新日志](CHANGELOG.md)。

## 核心特色

### 1. 统一接入：所有设备与云，一个入口

**位置与设备（Locations &amp; Devices）** 把本机目录、远程主机、对象存储与移动端统一到同一个侧边栏和添加弹窗，远程收藏带主机徽标，支持拖拽排序、置顶与系统钥匙串凭据。

| 接入方式 | 核心能力 |
| --- | --- |
| **SSH / SFTP** | 导入 `~/.ssh/config`、多跳 ProxyJump、`known_hosts` / 首次信任 SHA256 校验与指纹变化告警；登录密码与加密私钥口令进入系统钥匙串 |
| **SMB 2/3 与 WebDAV** | 纯 Go SMB2/3（读、写、重命名、删除与能力降级声明）与 WebDAV（HTTP/HTTPS、Basic/Bearer），共用一套网络主机模型和钥匙串存储 |
| **对象存储** | AWS S3、Cloudflare R2、阿里云 OSS、腾讯云 COS、七牛云 Kodo、火山引擎 TOS + MinIO / Ceph / 自定义 S3；条件写保护、公开外链与临时链接；可预览并导入 `rclone.conf` 中的 S3 系、SFTP、SMB 与 WebDAV 设备 |
| **Sonar Connect** | 持久链接或二维码配对；同局域网优先 mTLS 直连，跨网自动回落官方或自建中转；Android 13+ 与 iOS 17+ 作为只读共享端，共享范围可随时收回 |

<p align="center">
  <img src="docs/readme/zh/v1-connect.jpg" alt="位置与设备：SSH、SMB、WebDAV、Sonar Connect 与对象存储" width="960" />
</p>

### 2. 系统原生挂载 Mount（1.0 新增）

把 **S3** 与 **Sonar Connect / Daemon** 设备挂载为原生文件系统，让访达、资源管理器、终端和其他应用像访问本地卷一样读写。**设置 → 挂载**中的开关默认关闭。

| 平台 | 要求 | 说明 |
| --- | --- | --- |
| **macOS 26+** | FSKit 文件系统扩展 | 随 `Sonar.app` 签名并公证分发；在系统设置 → 通用 → 登录项与扩展 → 文件系统扩展中启用。macOS 13–15 不提供 Mount |
| **Windows 10/11** | 官方 **WinFsp** | 开启时检测并引导安装（最多一次 UAC，绝不静默安装）；关闭只卸载 Sonar 创建的挂载 |
| **Linux** | `fuse3`（`fusermount3`） | 纯 Go `go-fuse` v2；普通用户无需 root 即可挂载与卸载 |
| **Android / iOS** | — | 不提供 Mount |

- **可写与 copy-on-write 暂存**：在 fsync / flush / 关闭 / 重命名 / 卸载时提交。冲突显式报错、**绝不静默覆盖**；Connect 校验修改时间，S3 优先使用 ETag `If-Match` / `If-None-Match`，兼容端点回退 HEAD 预检。提交失败保留暂存数据；默认每挂载 1 GiB 配额；崩溃残留可识别并清理或恢复。
- **限制**：仅支持 S3 与 Sonar Connect / Daemon；S3 没有原子重命名 / 移动并返回 `ENOTSUP`；只读连接保持只读。
- **CLI**：`sonar mount <device> <mountpoint> [--read-only]`、`sonar mount list [--json]`、`sonar unmount [--force] <mountpoint>`、`sonar mount doctor`。详见 [docs/mount.md](docs/mount.md)。

<p align="center">
  <img src="docs/readme/zh/v1-mount.jpg" alt="系统原生挂载设置与挂载为原生磁盘的 S3 存储桶" width="960" />
</p>

### 3. AI Agent 安全文件网关 MCP（1.0 新增）

`sonar mcp` 让 **Claude Code、Codex CLI、Cursor 与 Claude Desktop** 通过标准 MCP 访问本机文件、SSH、SMB、WebDAV、对象存储、Sonar Connect 与手机共享端——所有权限都由 Sonar 在本机管控。

```bash
sonar mcp --when-closed=launch     # 桌面默认：桥接内置网关，必要时拉起托盘
sonar mcp --when-closed=headless   # 面向 Linux 服务器 / 无桌面环境的隔离只读 stdio 引擎
sonar mcp --when-closed=error      # 内置网关未运行时直接报错

claude mcp add --transport stdio --scope user sonar -- sonar mcp --when-closed=launch
codex mcp add sonar -- sonar mcp --when-closed=launch

SONAR_MCP_HEADLESS_ROOTS="$HOME/Documents,$HOME/Projects" \
  sonar mcp --when-closed=headless --allow-headless-roots
```

- **默认关闭、默认只读**：按设备与目录授权。8 类硬编码敏感路径在允许列表之前拦截 Sonar 控制面、`~/.ssh`、云与 Git 凭据、钥匙串、浏览器凭据、`.env` / 私钥、系统目录与远程凭据目录；只有 Sonar 控制面目录与 `config.toml` 永不可通过 `denylist_exceptions` 豁免。
- **本机通信、6 工具、4 资源、完整审计**：macOS / Linux 使用 `0600` Unix Domain Socket，Windows 使用 Named Pipe；可选 Streamable HTTP 仅绑定 `127.0.0.1` 并校验 Host、Origin 与 Bearer Token。工具：`sonar_list_hosts`、`sonar_search`、`sonar_list_dir`、`sonar_stat`、`sonar_read_file`、`sonar_space_stage`。资源：`sonar://hosts`、`sonar://space`、`sonar://host/{host_id}/{path}`、`sonar://wechat/{filter}`。每次允许、拒绝与错误都写入 `operation_logs (source = mcp)`，可在**设置 → AI 网关（MCP）**查看。
- **预算化读取与隐私**：文本 / 代码、Word、Excel / CSV、PDF、图片、压缩包成员与微信 `.dat` 统一受字节 / 行数 / 页数 / 分辨率预算约束；返回内容标记为 `untrusted_content`；iCloud `CloudOnly` 文件不会被静默下载。
- **可选语义搜索**：仅接入 Ollama 或 OpenAI 兼容 Embedding，默认关闭、不内置模型、增量索引，服务不可用时自动回退关键词。详见 [MCP 手册](https://mysonar.app/mcp/)与[配置说明](docs/configuration.md#ai-网关mcp)。

<p align="center">
  <img src="docs/readme/zh/v1-mcp.jpg" alt="AI 网关（MCP）设置：已授权文件夹与已配置 AI 客户端" width="960" />
</p>

### 4. 100% 原生预览与编辑（零内置 WebView）

所有内置预览与编辑都由 MyGo 在 GPU 上原生绘制；PDF 使用内嵌 **PDFium（WebAssembly）**，不是 WebView。Windows WebView2 Runtime 与 Linux WebKitGTK 4.1 **仅服务于可选的第三方 HTML 预览插件**；`~/.config/sonar/plugins/` 中的第三方预览插件与 `config.toml` 中的 CLI 适配器仍可扩展。

| 格式 | 核心能力 |
| --- | --- |
| **Markdown** | 预览、所见即所得与源码三态。支持 GFM 表格、任务清单、Callout、脚注、代码高亮、大纲与可折叠 frontmatter；公式显示 TeX 源码，Mermaid 显示高亮代码块，不执行页面脚本。WYSIWYG 中无法无损往返的片段保留为可编辑源码框；MDX、引用式链接或超过 256 KB 的文档整篇回退源码并说明原因 |
| **代码与 JSON** | 覆盖本地、SSH、SMB、WebDAV 与对象存储上的几十种语言和配置；移除 4 MiB 上限，保留 BOM / CRLF，保存前检查外部修改冲突，JSON 支持格式化与压缩 |
| **PDF** | 内嵌 PDFium WASM，远程大文件 Range 流式加载，支持未嵌入中文字体、缩略图、大纲、全文搜索、文本复制、缩放、暗色反色与加密 PDF |
| **Word / Excel / CSV / TSV** | Word 原生排版支持段落样式、列表、合并 / 嵌套表格、图片、链接、大纲（默认收起）、查找与缩放；Excel 虚拟网格支持多工作表、排序筛选、冻结首行、合并单元格与 TSV 复制；CSV / TSV 虚拟滚动 |
| **图片** | 预览支持缩放、拖拽、旋转、1:1 与两级清晰度；独立原生编辑器支持旋转、翻转、裁剪、调整大小、格式转换、压缩、撤销重做与另存为，并保留 **EXIF / ICC** |
| **音视频与压缩包** | 原生本地 / 远程播放器，支持进度拖动、倍速、音量 / 静音、全屏与快捷键（远程视频失败时回退临时下载）；多栏浏览 `.zip` / `.tar.gz` / `.7z` / `.rar` 无需解压；微信 `.dat` 只读预览 |

<p align="center">
  <img src="docs/readme/zh/v1-preview.jpg" alt="Sonar 原生 Excel 预览" width="960" />
</p>

### 5. 跨机器工作台与可信操作

- **Quick Jump（`Cmd/Ctrl+K`）与 `$` 命令面板**：`/` 目录 · `#` Finder 标签 · `?` 文件正文 · `@host` / `@all` 联邦搜索 · `$` 在本机或 SSH 目录执行命令，输出流式进入只读标签页，可保存为工具动作，并经过策略 / 确认门与审计。
- **布局、Workspaces、暂存区与 Dev Mode**：最多 4 个独立目录窗格，支持垂直、水平与边缘拖拽分屏，以及预览并排分屏；跨主机虚拟 **Workspaces** 配左右穿梭框选择成员并自动重连离线主机；底部**暂存区**跨设备收集文件（拖出即移动，归位不改动源文件）；**Dev Mode** 面向 Git 仓库（树形视图、分支 / worktree、Changes diff、通过 `gh` 查看 GitHub PR）。
- **可撤销、可审计的操作**：持久化操作日志记录移动、删除、覆盖与传输，支持跨会话回滚、表格 + 抽屉详情、搜索、分页与悬停撤销；传输限速、完成后校验和与持久化队列历史；Sonar Sync 与安全操作底层的跨 Provider **Compare / Apply** 引擎明确区分强内容哈希与弱 size + mtime 校验。
- **统一信任层与原生细节**：Provider Exec、MCP、传输、文件操作、Sync 与回滚共用本地策略守卫和 `operation_logs`；密码与密钥保存在系统钥匙串；Finder / 资源管理器剪贴板互通、Open With 路由、应用内废纸篓放回与跨卷校验移动；iCloud `CloudOnly` 文件不会被静默下载；打开包含 `.git` 的目录自动进入 Dev Mode。

<p align="center">
  <img src="docs/readme/zh/v1-quickjump.jpg" alt="带目录、标签、正文、设备与命令前缀的 Quick Jump" width="960" />
</p>

<p align="center">
  <img src="docs/readme/zh/v1-history.jpg" alt="操作历史与跨会话撤销抽屉" width="960" />
</p>

### 6. 原生 GPU 性能基线

| 实测环境：Apple M1 Pro / 32 GB / macOS 27.3.1 / Go 1.27.4（2026-12-26） | 结果 |
| --- | --- |
| 冷启动到首帧（全新数据目录，中位数） | **约 180 ms** |
| 启动 5 秒后空闲内存 | **约 137 MiB RSS** |
| 20 万路径模糊搜索（核心引擎，p50 / p95） | **9.6 / 11.4 ms** |
| 发布单文件体积（`CGO_ENABLED=0`，压缩内嵌 PDFium 与内置插件） | **47.9 MiB** |

> CI 基线与跨平台热路径守卫覆盖 macOS arm64、Ubuntu 26.04 arm64 与 Windows 11 arm64；详见 [docs/perf-gate.md](docs/perf-gate.md)。实际表现会随机型、文件库规模与运行状态变化。

## 平台与工程说明

- **Liquid Glass 组件**：设置页、工具栏、弹窗与编辑器采用开源 MyGo Liquid Glass 模块，提供真实背景折射与弹簧动效；开启「降低透明度」时回退为不透明表面，开启「减弱动态效果」时关闭动画。
- **Linux / Daemon 路径索引回退**：缺少系统索引的 Linux 桌面与无头 Daemon 使用轻量路径索引回退，恢复全局文件名、目录、媒体与跨设备联邦搜索。
- **更新断点续传**：应用内更新在连接中断时自动重试并以 HTTP Range 断点续传，服务端不支持 Range 时回退完整重下，使用 45 秒空闲超时，并支持含 PAC 的 macOS 系统代理。
- **Alpha 与预发通道**：功能分支按需构建 Alpha；Pre-version 候选包通过完整多平台 Release Gate 后才进入正式版。
- **Apache-2.0**：Sonar 1.0 采用 [Apache-2.0](LICENSE) 许可证，并附带 [NOTICE](NOTICE) 说明版权与第三方组件；更早版本仍按 MIT 许可证提供。

## 安装

正式版从 [GitHub Releases](https://github.com/11ucas/Sonar/releases) 下载，测试版见 [mysonar.app/alpha](https://mysonar.app/alpha/)。

| 平台 | 要求 | 安装包 |
| --- | --- | --- |
| **macOS** | macOS 13+（Mount 需 26+）；arm64 / amd64 | `.dmg`、`.zip` |
| **Windows** | Windows 10/11；WebView2 Runtime；Mount 需官方 WinFsp | 安装包 `.exe`（推荐）、便携版 `.zip` |
| **Linux** | GTK 3、WebKitGTK 4.1；Mount 需 `fuse3` | `.tar.gz` |
| **Android** | Android 13+ | `.apk`，只读 Sonar Connect 共享端（不提供 Mount） |
| **iOS** | iOS 17+，iPhone &amp; iPad | TestFlight 只读 Sonar Connect 共享端（不提供公开邀请链接；不提供 Mount） |

**macOS 一行安装**：

```bash
curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash
```

- **Windows**：运行 `Sonar-<version>-windows-<arch>-setup.exe`（按用户安装，无需管理员权限；创建开始菜单与可选桌面快捷方式；在「设置 → 应用」注册卸载入口；包含 `sonar-cli.exe`），或解压便携版 `.zip` 后直接运行 `sonar.exe`。
- **Linux**：解压后安装 GTK 3 / WebKitGTK 4.1（`libgtk-3-0` / `libwebkit2gtk-4.1-0`，Ubuntu 24.04+ 使用 `libgtk-3-0t64`），再运行 `./packaging/linux/install.sh`（加 `--with-daemon` 启用 `systemd --user`）；使用 Mount 还需安装 `fuse3` 并确认 `/dev/fuse` 可用。
- **代码签名**：macOS 版本使用 Apple Developer ID 签名并经 Apple 公证（从旧 ad-hoc 版本升级时需重新授权一次完全磁盘访问；见 [docs/macos-signing.md](docs/macos-signing.md)）。Windows 版本通过 SignPath Foundation 签名——**Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org)**（[CODE_SIGNING_POLICY.md](CODE_SIGNING_POLICY.md) · [docs/privacy.md](docs/privacy.md)）。

### 从源码构建

需要 Go 1.27.4 或更高版本。

```bash
make build        # 输出 bin/sonar
./bin/sonar [start-directory]
```

## 快速使用与 CLI

- `Cmd/Ctrl+L` 输入路径 · `Cmd/Ctrl+K` Quick Jump · `Cmd/Ctrl+/` 查看全部快捷键。
- 按需开启 **设置 → Sonar Connect**、**设置 → AI 网关（MCP）** 或 **设置 → 挂载**；Mount 与 MCP 默认关闭。
- 打开包含 `.git` 的目录进入 Dev Mode。配置文件为 `config.toml`——详见 [docs/configuration.md](docs/configuration.md)。

```bash
sonar search --in ~/Documents "report"                          # 快速搜索
sonar mcp --when-closed=launch                                  # 为 AI 客户端启动 MCP 网关
sonar mount doctor                                              # 检查 Mount 依赖
sonar mount <device> <mountpoint>                               # 挂载 S3 / Connect（支持时可写）
sonar daemon --connect                                          # 通过 Sonar Connect 暴露本机
```

在 Windows 上请使用 `sonar-cli.exe`（或在已有终端中运行 `sonar.exe`）。

## 文档

- [功能手册](https://mysonar.app/features/) · [MCP 网关指南](https://mysonar.app/mcp/) · [架构设计](docs/architecture.md) · [远程设备与对象存储](docs/remote-hosts.md)
- [配置说明](docs/configuration.md) · [策略与审计](docs/policy-and-audit.md) · [系统原生挂载 Mount](docs/mount.md) · [性能回归门禁](docs/perf-gate.md)
- [macOS 签名](docs/macos-signing.md) · [Windows 签名](docs/windows-signing.md) · [研发与发布流程](docs/development.md)
- [Android](android/README.md) · [iOS](ios/README.md) · [Sonar Connect 中转服务](connectivity/README.md)
- [English Changelog](CHANGELOG.en.md) · [更新日志（简体中文）](CHANGELOG.md)

## 参与贡献与许可证

欢迎提交 Issue 和 PR——请先阅读 [AGENTS.md](AGENTS.md) 了解 Issue → 分支 → changeset → CI 流程，发布节奏见 [docs/development.md](docs/development.md)。

```bash
make test    # 单元测试
make e2e     # 端到端测试
```

Sonar 1.0 采用 [Apache-2.0](LICENSE) 许可证（更早版本仍为 MIT）。第三方组件仍遵循各自许可证；详见 [NOTICE](NOTICE) 及各目录中的许可证文件。
