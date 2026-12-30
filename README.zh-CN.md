<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="packaging/logo-dark.svg" />
    <source media="(prefers-color-scheme: light)" srcset="packaging/logo-light.svg" />
    <img alt="SONAR" src="packaging/logo-light.svg" height="52" />
  </picture>
</h1>

<p align="center">
  <strong>所有设备、云端与 AI，一个原生文件窗口。</strong>
</p>

<p align="center">
  Go + MyGo 原生 GPU 渲染 · 零 Electron · 零内置 WebView · ~180 ms 冷启动 · ~137 MiB 内存 · 47.9 MiB 单文件
</p>

<p align="center">
  <a href="README.md">English</a> · <strong>简体中文</strong>
</p>

<p align="center">
  <a href="https://mysonar.app/">官网</a> ·
  <a href="https://mysonar.app/features/">功能手册</a> ·
  <a href="https://mysonar.app/mcp/">MCP 网关</a> ·
  <a href="https://github.com/11ucas/Sonar/releases">下载</a> ·
  <a href="https://mysonar.app/alpha/">Alpha</a> ·
  <a href="CHANGELOG.md">更新日志</a> · <a href="CHANGELOG.en.md">English</a>
</p>

<p align="center">
  <img src="docs/readme/zh/v1-hero.jpg" alt="位置与设备侧边栏与原生 Markdown 预览" width="960" />
</p>

Sonar 将本机磁盘、远程服务器、NAS、云对象存储、手机与 AI 编程工具收进**同一个轻量原生桌面窗口**。桌面端基于 Go 与 [MyGo](https://mygo.run/zh) 直接进行原生 GPU 绘制（无 Electron 与 Chromium），并在 macOS、Windows、Linux 及 Android / iOS 只读共享端间复用同一套 Go 核心，凭据、权限与审计统一留在本机。

## 既有能力 × 1.0 新增

| 领域 | 既有能力 | 1.0 新增 / 重建 |
| --- | --- | --- |
| **统一接入** | 本机、零部署 SSH / SFTP、Sonar Connect、6 家对象存储预设 + 自定义 S3、Android 共享端 | 纯 Go SMB2/3 与 WebDAV、`~/.ssh/config` 导入、多跳 ProxyJump、`known_hosts` SHA256 校验、`rclone.conf` 导入、统一**位置与设备**、iOS 17+ TestFlight 只读共享端 |
| **系统原生挂载** | — | 在 macOS 26+（FSKit）、Windows 10/11（WinFsp）与 Linux（`fuse3`）将 S3 与 Sonar Connect / Daemon 挂载为系统磁盘，支持本地暂存可写与显式冲突保护 |
| **AI 网关（MCP）** | — | `sonar mcp` 对接 Claude Code、Codex CLI、Cursor 与 Claude Desktop：默认关闭且只读、8 类硬编码敏感路径黑名单（`denylist_exceptions` 永不可豁免 Sonar 控制面）、本机 IPC 与 `operation_logs` 审计 |
| **预览与编辑** | 基于旧版内置 WebView 插件的格式预览 | **零内置 WebView 的 100% 原生 MyGo 渲染**：Markdown 三态、PDFium WASM、原生 Word / Excel / CSV / TSV、独立图片编辑器、原生音视频、移除 4 MiB 上限的代码编辑器 |
| **工作台与信任** | 多标签、四窗格分屏、Quick Jump（`/` `#` `?` `@host` `@all`）、Dev Mode、Sonar Sync、Finder 标签与系统集成 | `$` 命令面板（本机 / SSH）、Workspaces、底部暂存区、可选本地语义搜索、持久化操作日志与跨会话回滚、Compare / Apply 引擎、共享策略审计、`perf-gate` 门禁与 Apache-2.0 |

> 完整能力边界与已知限制见[在线功能手册](https://mysonar.app/features/)与 [v1.0 更新日志](CHANGELOG.md)。

## 核心亮点

### 1. 统一接入：所有设备与云，一个入口

侧边栏**位置与设备**统一收纳本机目录、远程主机、对象存储与移动共享端，共用添加弹窗、带主机徽标的常用收藏与系统钥匙串凭据。

| 接入方式 | 核心能力 |
| --- | --- |
| **SSH / SFTP** | 导入 `~/.ssh/config`、多跳 ProxyJump、`known_hosts` / TOFU SHA256 指纹校验与变化告警、私钥口令进系统钥匙串 |
| **SMB 与 WebDAV** | 纯 Go SMB2/3（读写、重命名、删除）与 WebDAV（HTTP/HTTPS、Basic/Bearer），共用统一网络主机模型 |
| **对象存储** | AWS S3、Cloudflare R2、阿里云 OSS、腾讯云 COS、七牛云 Kodo、火山引擎 TOS + 自定义 S3；条件写保护、外链 / 临时链接与 `rclone.conf` 导入 |
| **Sonar Connect** | 二维码 / 持久链接配对；同局域网优先 mTLS 直连，跨网回落官方或自建中转；Android 13+ 与 iOS 17+ 只读共享端 |

<p align="center">
  <img src="docs/readme/zh/v1-connect.jpg" alt="位置与设备：SSH、SMB、WebDAV、Sonar Connect 与对象存储" width="960" />
</p>

### 2. 系统原生挂载 Mount（1.0 新增）

把 **S3** 与 **Sonar Connect / Daemon** 设备挂载为系统原生磁盘，让 Finder、资源管理器、终端与任意 App 像本地卷一样读写。**设置 → 挂载** 主开关默认关闭。

| 平台 | 要求 | 说明 |
| --- | --- | --- |
| **macOS 26+** | FSKit 扩展 | 随 `Sonar.app` 签名公证分发（macOS 13–15 不提供） |
| **Windows 10/11** | 官方 **WinFsp** | 开启时检测并引导安装（最多一次 UAC，绝不静默）；关闭只卸载挂载 |
| **Linux** | `fuse3`（`fusermount3`） | 纯 Go `go-fuse` v2，普通用户挂载卸载，无需 root |

- **可写暂存与冲突保护**：copy-on-write 本地暂存在 fsync / flush / 关闭 / 重命名 / 卸载前提交（默认每挂载 1 GiB 配额，崩溃残留可恢复）。Connect 校验 mtime，S3 使用 ETag `If-Match` / `If-None-Match`（或 HEAD 预检），冲突显式报错、**绝不静默覆盖**。
- **限制**：仅支持 S3 与 Sonar Connect / Daemon；S3 重命名 / 移动返回 `ENOTSUP`；只读连接保持只读；Android / iOS 不提供 Mount。详见 [docs/mount.md](docs/mount.md)。

<p align="center">
  <img src="docs/readme/zh/v1-mount.jpg" alt="系统原生挂载设置与 S3 磁盘挂载" width="960" />
</p>

### 3. AI Agent 安全文件网关 — MCP（1.0 新增）

`sonar mcp` 让 **Claude Code、Codex CLI、Cursor 与 Claude Desktop** 通过标准 MCP 像访问本地文件一样访问授权的本机、SSH、SMB、WebDAV、对象存储、Sonar Connect 与手机共享端，默认关闭、默认只读，由 Sonar 在本机强制管控。

```bash
sonar mcp --when-closed=launch     # 默认：桥接桌面网关（桌面未运行时拉起托盘）
sonar mcp --when-closed=headless   # 无桌面隔离只读 stdio 引擎
sonar mcp --when-closed=error      # 桌面未运行时立即报错

# 快速注册到 Claude Code / Codex CLI
claude mcp add --transport stdio --scope user sonar -- sonar mcp --when-closed=launch
codex mcp add sonar -- sonar mcp --when-closed=launch

# 配置中 MCP 关闭时，为本次会话显式开启只读 headless
SONAR_MCP_HEADLESS_ROOTS="$HOME/Documents,$HOME/Projects" \
  sonar mcp --when-closed=headless --allow-headless-roots
```

- **默认拒绝安全模型**：路径在进入任何 Provider 前统一规范化并解析符号链接。8 类硬编码敏感路径黑名单先于白名单拦截 Sonar 控制面、`~/.ssh`、云与代码托管凭据、钥匙串、浏览器凭据、`.env` / 私钥、系统目录与远程凭据目录；仅 Sonar 自身控制面永远不可通过 `denylist_exceptions`（精确 / 前缀 / glob）豁免。
- **本机通信、6 工具 / 4 资源与审计**：采用 `0600` Unix Socket / Named Pipe（可选 `127.0.0.1` 回环 HTTP 并校验 Host / Origin / Bearer）。提供 `sonar_list_hosts`、`sonar_search`、`sonar_list_dir`、`sonar_stat`、`sonar_read_file`（预算化多格式读取，标记 `untrusted_content`，不静默下载 CloudOnly）与 `sonar_space_stage`，以及 `sonar://hosts`、`sonar://space`、`sonar://host/{host_id}/{path}`、`sonar://wechat/{filter}`，每次调用落入 `operation_logs`。
- 完整 5 套可复制客户端配置见 [mysonar.app/mcp](https://mysonar.app/mcp/) 与 [docs/configuration.md](docs/configuration.md#ai-网关mcp)。

<p align="center">
  <img src="docs/readme/zh/v1-mcp.jpg" alt="AI 网关（MCP）设置：已授权文件夹与已配置 AI 客户端" width="960" />
</p>

### 4. 100% 原生预览与编辑（零内置 WebView）

所有内置预览与编辑均由 MyGo 原生 GPU 绘制；PDF 通过内嵌 **PDFium（WebAssembly）** 直接渲染，不是 WebView。Windows WebView2 Runtime 与 Linux WebKitGTK 4.1 **仅**用于可选第三方 HTML 预览插件。

| 格式 | 核心能力 |
| --- | --- |
| **Markdown** | 原生预览、所见即所得与源码三态。预览支持 GFM、Callout、脚注与可折叠 frontmatter；公式显示 TeX 源码、Mermaid 显示高亮代码块（不执行脚本）。所见即所得将复杂片段保留为可编辑源码框；MDX、引用式链接或超过 256 KB 文档整篇回退源码 |
| **PDF** | 内嵌 PDFium（WASM）：远程大文件 Range 流式加载、未嵌入中文字体、缩略图、大纲、全文搜索、复制、暗色反色与加密 PDF |
| **Word / Excel / CSV** | Word 原生排版（大纲默认收起）；Excel 虚拟网格（多表、排序筛选、冻结首行、合并单元格、TSV 复制）；CSV / TSV 虚拟滚动 |
| **图片** | 缩放 / 拖拽 / 旋转 / 1:1 预览 + 独立原生编辑器（旋转、翻转、裁剪、调整大小、格式转换、压缩、撤销重做、另存为），保留 **EXIF / ICC** |
| **代码与 JSON** | 覆盖本机与远程存储的原生编辑器，移除 4 MiB 限制，保留 BOM / CRLF、检测外部修改冲突并支持 JSON 原生格式化 / 压缩 |
| **音视频与压缩包** | 本地与远程流原生播放器；免解压多栏浏览 `.zip` / `.tar.gz` / `.7z` / `.rar`；微信 `.dat` 只读预览，兼容第三方插件与 CLI 适配器 |

<p align="center">
  <img src="docs/readme/zh/v1-preview.jpg" alt="Sonar 原生 Excel 预览" width="960" />
</p>

### 5. 跨机器工作台与可托付操作

- **Quick Jump（`Cmd/Ctrl+K`）与 `$` 命令面板**：`/` 目录 · `#` Finder 标签 · `?` 正文（可选接入 Ollama / OpenAI 兼容本地语义搜索，默认关闭、失败回退关键词）· `@主机` / `@all` 联邦搜索 · `$` 在当前本机或 SSH 目录执行命令，经策略确认后流式输出到只读标签页。
- **自由布局、工作区与 Dev Mode**：单窗口最多 4 个独立窗格 + 预览分屏、跨主机虚拟目录 **Workspaces**、底部**暂存区**网格、面向 Git 仓库的 **Dev Mode**（树形视图、分支 / worktree、Changes diff、GitHub PR）以及 **Sonar Sync**（断线续传单向同步）。
- **可撤销、可审计**：持久化操作时间线支持跨会话回滚，传输限速与校验和加固，跨 Provider **Compare / Apply** 引擎明确区分强内容哈希与弱 size + mtime，共享 `operation_logs` 策略审计，系统钥匙串凭据、Liquid Glass 原生组件与 iCloud CloudOnly 保护。

<p align="center">
  <img src="docs/readme/zh/v1-quickjump.jpg" alt="带 / # ? @ $ 前缀的 Quick Jump" width="960" />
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
| 发布单文件体积（`CGO_ENABLED=0`，PDFium 与内置插件压缩内嵌） | **47.9 MiB** |

> 性能由 CI 基线与跨平台热点实测（macOS arm64 / Ubuntu 26.04 arm64 / Windows 11 arm64）持续守门，详见 [docs/perf-gate.md](docs/perf-gate.md)。

## 安装

正式版前往 [GitHub Releases](https://github.com/11ucas/Sonar/releases)，测试版前往 [mysonar.app/alpha](https://mysonar.app/alpha/)。

| 平台 | 要求 | 安装包 |
| --- | --- | --- |
| **macOS** | macOS 13+（Mount 需 26+）；arm64 / amd64 | `.dmg`、`.zip` |
| **Windows** | Windows 10/11（Mount 需官方 WinFsp） | 安装包 `.exe`（推荐）、便携版 `.zip` |
| **Linux** | GTK 3（Mount 需 `fuse3`） | `.tar.gz` |
| **Android** | Android 13+ | `.apk`（Sonar Connect 只读共享端；不提供 Mount） |
| **iOS** | iOS 17+，iPhone &amp; iPad | TestFlight 只读共享端（不提供公开邀请链接；不提供 Mount） |

**macOS 一键安装**：

```bash
curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash
```

- **Windows**：运行 `Sonar-<版本>-windows-<架构>-setup.exe`（按用户安装、无需管理员权限、附带 `sonar-cli.exe`），或解压便携版 `.zip`。
- **Linux**：安装 `libgtk-3-0`（Ubuntu 24.04+ 为 `libgtk-3-0t64`）并运行 `./install.sh`（加 `--with-daemon` 启用 `systemd --user`）；使用 Mount 需安装 `fuse3`。

**代码签名**：macOS 版本使用 Apple Developer ID 签名并经 Apple 公证（[docs/macos-signing.md](docs/macos-signing.md)；从旧 ad-hoc 版本升级需最后重新授权一次完全磁盘访问权限）。Windows 版本通过 SignPath Foundation 签名 — **Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org)**（[CODE_SIGNING_POLICY.md](CODE_SIGNING_POLICY.md) · [docs/privacy.md](docs/privacy.md)）。

### 从源码构建

需要 Go 1.27.4+：

```bash
make build && ./bin/sonar [初始目录]
```

## 快速上手与 CLI

- `Cmd/Ctrl+K` Quick Jump · `Cmd/Ctrl+L` 输入路径 · `Cmd/Ctrl+/` 查看全部快捷键 · 打开 `.git` 目录进入 Dev Mode。
- 按需在 **设置 → Sonar Connect**、**设置 → AI 网关（MCP）** 与 **设置 → 挂载** 中启用对应能力。

```bash
sonar search --in ~/Documents "报告"                   # 快速搜索
sonar mcp --when-closed=launch                         # 启动 AI 客户端 MCP 网关
sonar mount doctor                                     # 检查 Mount 平台依赖
sonar mount <device> <mountpoint>                      # 挂载 S3 / Connect
sonar daemon --connect                                 # 通过 Sonar Connect 暴露本机
```

Windows 上请使用 `sonar-cli.exe`（或在已有终端中运行 `sonar.exe`）。配置位于 `config.toml`，详见 [docs/configuration.md](docs/configuration.md)。

## 文档

- [功能手册](https://mysonar.app/features/) · [MCP 网关指南](https://mysonar.app/mcp/) · [更新日志（简体中文）](CHANGELOG.md) · [English Changelog](CHANGELOG.en.md)
- [架构设计](docs/architecture.md) · [远程设备与对象存储](docs/remote-hosts.md) · [配置说明](docs/configuration.md)
- [系统原生挂载 Mount](docs/mount.md) · [策略与审计](docs/policy-and-audit.md) · [性能门禁](docs/perf-gate.md)
- [macOS 签名](docs/macos-signing.md) · [Windows 签名](docs/windows-signing.md) · [研发与发布流程](docs/development.md)
- [Android 构建](android/README.md) · [iOS App](ios/README.md) · [Sonar Connect 中转](connectivity/README.md)

## 参与贡献与许可证

欢迎提 Issue 与 PR，请先阅读 [AGENTS.md](AGENTS.md) 了解分支、changeset 与 CI 流程。

Sonar 1.0 采用 [Apache-2.0](LICENSE) 许可证（此前版本仍为 MIT），版权与第三方声明见 [NOTICE](NOTICE)。
