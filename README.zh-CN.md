<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="packaging/logo-dark.svg" />
    <source media="(prefers-color-scheme: light)" srcset="packaging/logo-light.svg" />
    <img alt="SONAR" src="packaging/logo-light.svg" height="52" />
  </picture>
</h1>

<p align="center">
  <strong>不止 Finder，你的全设备、云与 AI 原生文件工作台。</strong>
</p>

<p align="center">
  Go + MyGo 原生 GPU 渲染 · macOS / Windows / Linux · Android / iOS 只读共享端 · ~180 ms 冷启动 · ~137 MiB 内存 · 47.9 MiB 单文件
</p>

<p align="center">
  <a href="README.md">English</a> · <strong>简体中文</strong>
</p>

<p align="center">
  <a href="https://mysonar.app/">官网</a> ·
  <a href="https://mysonar.app/features/">全部功能</a> ·
  <a href="https://github.com/11ucas/Sonar/releases">下载</a> ·
  <a href="https://mysonar.app/alpha/">Alpha 构建</a> ·
  <a href="https://mysonar.app/mcp">MCP 网关</a> ·
  <a href="CHANGELOG.md">更新日志</a> · <a href="CHANGELOG.en.md">English</a>
</p>

<p align="center">
  <img src="docs/readme/zh/v1-hero.jpg" alt="位置与设备侧边栏与原生 Markdown 预览" width="960" />
</p>

## 为什么做 Sonar？

文件散落在笔记本、服务器、NAS、云桶、手机和 AI 工具里。Sonar 把它们收进**同一个轻量原生窗口**：桌面三端流畅一致，支持统一跨设备访问、全格式原生预览编辑、可撤销的操作、给 AI 客户端使用的安全 MCP 文件网关，以及把 S3 / Sonar Connect / Daemon 存储挂载成系统原生磁盘。

桌面端由 Go 与 [MyGo](https://mygo.run/zh) 直接进行原生 GPU 绘制，不携带 Electron 或 Chromium；Android / iOS 共享端复用同一套 Go 核心，凭据、权限与审计都收在同一处。

## 既有能力 × 1.0 新增

Sonar 1.0 保留 0.x 原生工作台底座，并补齐以下版本级能力。完整清单见[功能手册](https://mysonar.app/features/)与[更新日志](CHANGELOG.md)。

| 领域 | 既有能力 | 1.0 新增 / 重建 |
| --- | --- | --- |
| 原生桌面 | Go + MyGo 原生 GPU 界面，无 Electron / Chromium，单个 `CGO_ENABLED=0` 可执行文件 | 性能门禁与跨平台热点实测；Brotli 压缩内嵌 PDFium WASM；万级目录批量列举与 FSEvents 优化 |
| 统一接入 | 本机、零部署 SSH / SFTP、Sonar Connect、6 家对象存储预设 + 自定义 S3、Android 共享端 | 纯 Go SMB2/3 与 WebDAV、`~/.ssh/config` 导入、多跳 ProxyJump、known_hosts / SHA256 校验与钥匙串凭据、`rclone.conf` 导入、统一「位置与设备」、iOS 17+ TestFlight 共享端 |
| 工作台与操作 | 多标签与最多四窗格分屏、Quick Jump（`/` `#` `?` `@host` `@all`）、Dev Mode、Sonar Sync、Finder 标签与系统集成 | `$` 命令面板与 Provider Exec、Workspaces 与暂存区改版、可选本地语义搜索、持久化操作日志与跨会话回滚、传输加固、Compare / Apply 引擎、共享策略与 `operation_logs` 审计 |
| 预览与编辑 | 旧内置 WebView 插件提供的 Markdown、代码 / JSON、PDF、Office、图片、音视频与压缩包预览编辑 | 零内置 WebView 的 100% 原生 MyGo 预览编辑：Markdown 三态、PDFium WASM、原生 Word / Excel / CSV / TSV、带撤销重做与另存为的独立图片编辑器、原生音视频、移除 4 MiB 限制的代码编辑器 |
| 安全与自动化 | 系统钥匙串凭据、按设备授权、iCloud CloudOnly 保护 | AI 安全文件网关（MCP）、支持 S3 与 Sonar Connect / Daemon 的系统原生 Mount、8 类硬编码敏感路径黑名单（仅 Sonar 控制面永不可豁免，其余类别可用 `denylist_exceptions` 配置精确 / 前缀 / glob 例外） |

## 1.0 新特性

- **系统原生挂载 Mount**：在 macOS 26+（FSKit）、Windows 10/11（官方 WinFsp）与 Linux（fuse3）上把 S3 与 Sonar Connect / Daemon 设备挂载为原生磁盘，写入走本地暂存，冲突显式报错。
- **AI Agent 安全文件网关（MCP）**：Claude Code、Codex CLI、Cursor 与 Claude Desktop 像访问本地文件一样访问本机、远程主机、NAS、云存储与手机共享端；默认关闭、默认只读，受 8 类硬编码敏感路径黑名单、本机 IPC 与本地审计保护。
- **更完整的设备与存储**：SMB2/3、WebDAV、`~/.ssh/config` 导入、ProxyJump、known_hosts 校验、钥匙串凭据、统一网络主机模型、`rclone.conf` 导入与 iOS 17+ TestFlight 共享端。
- **工作台深度与可托付操作**：工作区 Workspaces、带策略门的 `$` 命令面板、持久化操作日志与跨会话回滚、操作时间线、限速 / 校验传输、跨 Provider Compare / Apply 引擎以及共享策略 / 审计。
- **100% 原生预览与编辑**：Markdown、代码 / JSON、PDF、Word、Excel、CSV / TSV、图片、音视频与压缩包的内置预览编辑全部原生渲染，不再挂载旧的内置 WebView 插件。
- **可选本地语义搜索**：接入 Ollama 或 OpenAI 兼容 Embedding，默认关闭、增量索引、不内置模型；结果混入 `?` 内容搜索，服务不可用时自动回退关键词。

## 核心特色

### 1. 原生 GPU 性能：轻量、流畅、三端统一

Go 与 MyGo 直接在 GPU 上绘制桌面界面，没有 Electron 内存开销，也不打包 Chromium；macOS、Windows 与 Linux 共用同一套交互模型与快捷键，默认以 `CGO_ENABLED=0` 编译为单个可执行文件。

| 实测环境：Apple M1 Pro / 32 GB / macOS 27.3.1 / Go 1.27.4（2026-12-26） | 结果 |
| --- | --- |
| 冷启动到首帧（全新数据目录，中位数） | **约 180 ms** |
| 启动 5 秒后空闲内存 | **约 137 MiB RSS** |
| 20 万路径模糊搜索（核心引擎，p50 / p95） | **9.6 / 11.4 ms** |
| 发布单文件体积（`CGO_ENABLED=0`，PDFium 与内置插件压缩内嵌） | **47.9 MiB** |

> 性能由 CI 基线与热点守卫保护（[docs/perf-gate.md](docs/perf-gate.md)）；同一文档记录 macOS arm64、Ubuntu 26.04 arm64 与 Windows 11 arm64 的跨平台热点实测。实际表现会随机型、文件库规模与运行状态变化。

### 2. 所有设备与云，一个入口

侧边栏 **位置与设备（Locations & Devices）** 统一收纳本机目录、远程主机、手机与云桶；位置与设备共用一个添加弹窗，远程收藏并入顶部常用位置并标注所属主机。

| 接入方式 | 核心能力 |
| --- | --- |
| **SSH / SFTP** | 零部署直连；导入 `~/.ssh/config`、多跳 ProxyJump、known_hosts / TOFU SHA256 指纹校验与变化告警、加密私钥口令与登录密码进入系统钥匙串 |
| **SMB / WebDAV** | 纯 Go SMB2/3，支持读写、重命名与删除；WebDAV 支持 HTTP / HTTPS、Basic 或 Bearer 凭据；共用统一主机模型与凭据 |
| **Sonar Connect** | 持久链接或二维码配对；同局域网优先 mTLS 直连，跨网自动回落官方或自建中转；Android 13+ / iOS 17+ 作为只读共享端 |
| **对象存储** | AWS S3、Cloudflare R2、阿里云 OSS、腾讯云 COS、七牛云 Kodo、火山引擎 TOS，以及 MinIO / Ceph / 自定义 S3；条件写保护与外链 / 临时链接 |
| **rclone 导入** | 从 `rclone.conf` 预览并导入已支持的 S3 系 / SFTP / SMB / WebDAV 设备，凭据进系统钥匙串 |

<p align="center">
  <img src="docs/readme/zh/v1-connect.jpg" alt="位置与设备：SSH、SMB、WebDAV、Sonar Connect 与对象存储" width="960" />
</p>

### 3. 100% 原生预览与原地编辑

所有内置预览与编辑均由 MyGo 原生绘制，**零内置 WebView**。PDF 通过内嵌 PDFium（WebAssembly）直接渲染，不是 WebView；仍可通过 `~/.config/sonar/plugins/` 第三方插件或 `config.toml` CLI 适配器扩展格式。

| 格式 | 能力 |
| --- | --- |
| **Markdown** | 原生预览、原生所见即所得与源码编辑三态。预览支持 GFM 表格、任务清单、Callout、脚注、代码高亮、大纲与可折叠 frontmatter，公式显示 TeX 源码、Mermaid 显示高亮代码块；所见即所得支持常规 GFM 富文本，frontmatter、脚注、Callout、原始 HTML、公式与 Mermaid 等暂不支持无损排版的片段保留为可编辑源码框；MDX、引用式链接或超过 256 KB 的文档在所见即所得中整篇回退原生源码编辑器并说明原因。不执行页面脚本 |
| **代码与 JSON** | 原生 MyGo 编辑器覆盖本地、SSH、SMB、WebDAV 与对象存储上的几十种语言和配置文件；移除 4 MiB 限制；保留 BOM / CRLF；保存前检测外部修改冲突；JSON 支持格式化 / 压缩 |
| **PDF** | 内嵌 PDFium（WebAssembly）：远程大文件 Range 流式加载、未嵌入中文字体、缩略图、大纲、全文搜索、文本复制、缩放、暗色反色与加密 PDF |
| **Word / Excel / CSV / TSV** | Word 原生排版，支持段落样式、列表、合并 / 嵌套表格、图片、链接、大纲（默认收起）、查找与缩放；Excel 虚拟网格支持多工作表、排序筛选、冻结首行、合并单元格与 TSV 复制；CSV / TSV 虚拟滚动 |
| **图片** | 预览支持缩放、拖拽、旋转、1:1 与两级清晰度；独立原生编辑器支持旋转、翻转、裁剪、调整大小、格式转换、压缩、撤销重做与另存为，保留 EXIF / ICC |
| **音视频** | 原生本地与远程播放器，支持进度拖动、倍速、音量 / 静音、全屏与快捷键；远程视频失败时可临时下载后播放 |
| **压缩包与扩展** | 多栏浏览 `.zip` / `.tar.gz` / `.7z` / `.rar` 无需解压，微信 `.dat` 只读资源支持图片 / 音频 / 视频预览，第三方预览插件与 CLI 适配器保持兼容 |

Windows WebView2 Runtime 与 Linux WebKitGTK 4.1 **仅**用于可选的第三方 HTML 预览插件；内置预览与编辑不依赖它们。

<p align="center">
  <img src="docs/readme/zh/v1-preview.jpg" alt="Sonar 原生 Excel 预览" width="960" />
</p>

### 4. 跨机器效率工作流

- **多标签与自由分屏**：单窗口最多 4 个独立目录窗格，支持垂直、水平与边缘拖拽分屏；预览区可向右 / 向下分屏对照。
- **Quick Jump（`Cmd/Ctrl+K`）**：`/` 目录 · `#` macOS Finder 标签 · `?` 文件正文 · `@主机` / `@all` 联邦搜索 · `$` 命令。可选本地语义搜索（Ollama 或 OpenAI 兼容 Embedding，默认关闭、增量索引、不内置模型）混入 `?` 并自动回退关键词。
- **`$` 命令面板**：在当前本机或 SSH 设备与目录执行命令，流式输出到只读 Tab，可保存为工具动作；执行经过策略白名单 / 确认门与审计落盘；Provider Exec v1 仅覆盖本机与 SSH。
- **工作区 Workspaces**：把任意主机的文件与文件夹汇聚到虚拟目录；两步式编辑器与左右穿梭框选成员，离线主机自动尝试连接。
- **暂存区 Staging Area**：底部小网格跨本机、远端与云桶收集文件，支持多选、全选、框选与归位；拖出即移动，归位不移动源文件。
- **Dev Mode**：打开 `.git` 目录自动启用树形视图、隐藏文件与右侧 Dev 侧栏，管理分支 / worktree、Changes diff、GitHub PR 并默认编辑代码。
- **Sonar Sync**：单向文件夹同步到已配对的 S3 / SSH / Sonar Connect 目标，离线自动重连续传，底层复用 Compare / Apply 引擎。
- **Finder 标签与系统集成**：原生彩色标签读写与批量编辑；与 Finder / Windows 资源管理器剪贴板互通、系统「打开方式」路由、应用内废纸篓放回与清空、跨卷校验移动。

<p align="center">
  <img src="docs/readme/zh/v1-quickjump.jpg" alt="带 / # ? @ $ 前缀的 Quick Jump" width="960" />
</p>

### 5. 可托付、可撤销的操作

- **持久化操作日志与回滚**：记录移动、删除、覆盖与传输，跨会话查询并撤销；操作历史采用表格 + 抽屉详情，支持搜索、分页与悬停撤销。
- **传输加固**：带宽限制、完成后校验和、持久化队列历史与重试恢复。
- **Compare / Apply 引擎与哈希置信度**：服务于 Sonar Sync 与安全文件操作的跨 Provider 递归对比与两阶段执行引擎，支持过滤、置信度分级、校验和、重试、幂等并与回滚联动，明确区分强内容哈希与弱 size + mtime 比较。
- **共享策略与审计**：MCP、Provider Exec、传输、文件操作、Sync 与回滚复用本地策略守卫与 `operation_logs` 审计存储。
- **凭据与隐私**：密码与密钥进入系统钥匙串；iCloud CloudOnly 文件不会被预览、同步或 MCP 静默下载。

<p align="center">
  <img src="docs/readme/zh/v1-history.jpg" alt="操作历史与跨会话撤销抽屉" width="960" />
</p>

### 6. AI Agent 安全文件网关（MCP）

`sonar mcp` 让 **Claude Code、Codex CLI、Cursor 与 Claude Desktop** 通过标准 MCP 像访问本地文件一样访问本机、SSH、SMB、WebDAV、对象存储、Sonar Connect 与手机共享端，权限、敏感路径保护与审计始终由 Sonar 管控。

在 **设置 → AI 网关（MCP）** 启用后快速上手：

```bash
sonar mcp --when-closed=launch     # 默认：桥接桌面网关；桌面未运行时拉起托盘
sonar mcp --when-closed=headless   # 不启动桌面，使用隔离只读 stdio 引擎
sonar mcp --when-closed=error      # 桌面未运行时直接报错

# 写入 Claude Code 或 Codex CLI 配置
claude mcp add --transport stdio --scope user sonar -- sonar mcp --when-closed=launch
codex mcp add sonar -- sonar mcp --when-closed=launch

# 配置中 MCP 关闭时：为本次会话显式开启只读访问
SONAR_MCP_HEADLESS_ROOTS="$HOME/Documents,$HOME/Projects" \
  sonar mcp --when-closed=headless --allow-headless-roots
```

Linux 无 `DISPLAY` / `WAYLAND_DISPLAY` 时，省略 `--when-closed` 默认使用 `headless`。当配置中 MCP 关闭时，必须显式传入 `--allow-headless-roots`，才会用配置的索引根目录加上 `SONAR_MCP_HEADLESS_ROOTS` 临时补充的目录开启本次只读访问。headless 不会自动开放整个磁盘。

- **默认关闭、默认只读**：按设备与文件夹逐项授权；全局模式默认 `read_only`，当前工具面除暂存区引用外均为只读。写入需策略 `safe_write` 且主机为 `read_write`；Provider Exec v1 仍只覆盖本机 / SSH 目录。
- **仅本机通信，可选回环 HTTP**：macOS / Linux 使用 `0600` Unix Domain Socket，Windows 使用 Named Pipe；可选 Streamable HTTP 只绑定 `127.0.0.1`，每次请求校验 `Host`、`Origin` 与 Bearer Token。
- **5 套客户端配置**：

| 客户端 | 配置位置 | 接入方式 |
| --- | --- | --- |
| Claude Code | `~/.claude.json` | `claude mcp add --transport stdio --scope user sonar -- sonar mcp --when-closed=launch` |
| Codex CLI | `~/.codex/config.toml` | `codex mcp add sonar -- sonar mcp --when-closed=launch` |
| Cursor | `~/.cursor/mcp.json` | 按 [/mcp](https://mysonar.app/mcp) 添加 `sonar` stdio 服务器 |
| Claude Desktop | macOS：`~/Library/Application Support/Claude/claude_desktop_config.json`<br>Windows：`%APPDATA%\Claude\claude_desktop_config.json`<br>Linux：`~/.config/Claude/claude_desktop_config.json` | 添加 `sonar` stdio 服务器并重启 Claude Desktop |
| Generic stdio / Headless | 任意支持 stdio MCP 的客户端或 Linux 服务器 | `SONAR_MCP_HEADLESS_ROOTS="$HOME/Documents,$HOME/Projects" sonar mcp --when-closed=headless --allow-headless-roots` |

- **6 个工具**：`sonar_list_hosts`（已授权主机）、`sonar_search`（受控搜索，默认 20 / 最多 50 条）、`sonar_list_dir`（受控目录、压缩包成员、虚拟微信列表）、`sonar_stat`（元数据）、`sonar_read_file`（预算化多格式读取）、`sonar_space_stage`（添加 / 列出 / 移除暂存区引用，不改动源文件）。
- **4 个资源**：`sonar://hosts`、`sonar://space`、`sonar://host/{host_id}/{path}`、`sonar://wechat/{filter}`。
- **硬编码敏感路径安全模型**：路径在进入任何 Provider 前统一规范化、解析符号链接并做敏感类别判定，敏感路径先于允许列表拦截。8 类硬编码规则覆盖 Sonar 控制面、SSH、云 / 代码托管凭据、钥匙串 / 密码管理器、浏览器敏感数据、`.env` / 私钥 / 证书、系统目录与远程凭据目录。仅 Sonar 自身控制面目录与 `config.toml` 永不可豁免；其余类别可通过 `denylist_exceptions` 配置精确路径、前缀或 shell glob（`*`、`?`、`[]`）例外，且例外永远不能绕过控制面。
- **审计与预算化读取**：每次允许、拒绝与错误均写入 `operation_logs`（`source = "mcp"`），可在 **设置 → AI 网关（MCP）→ 审计** 查看。`sonar_read_file` 在字节 / 行数 / 页数 / 分辨率预算内读取文本 / 代码、Markdown、CSV、Excel、Word、PDF、图片、压缩包成员与微信 `.dat`；返回内容统一标记 `untrusted_content`，CloudOnly 文件不会静默下载。

详见 [MCP 配置与安全说明](docs/configuration.md#ai-网关mcp) 和 [mysonar.app/mcp](https://mysonar.app/mcp)。

<p align="center">
  <img src="docs/readme/zh/v1-mcp.jpg" alt="AI 网关（MCP）设置：已授权文件夹与已配置 AI 客户端" width="960" />
</p>

### 7. 系统原生挂载 Mount

把 **S3** 与 **Sonar Connect / Daemon** 设备挂载为系统原生文件系统，让 Finder、资源管理器、终端与任意 App 像本地磁盘一样读写。**设置 → 挂载** 主开关默认关闭。

| 平台 | 要求 | 说明 |
| --- | --- | --- |
| **macOS 26+** | FSKit 文件系统扩展 | 随 Sonar.app 签名 / 公证分发，在系统设置 → 通用 → 登录项与扩展 → 文件系统扩展中启用；macOS 13–15 不提供 |
| **Windows 10/11** | 官方 **WinFsp** | 开启开关时检测并引导安装（最多一次 UAC，不静默安装）；关闭只卸载 Sonar 挂载，不卸载 WinFsp |
| **Linux** | `fuse3`（`fusermount3`） | 普通用户挂载 / 卸载，无需 root |
| **Android / iOS** | — | 不提供 Mount |

- **可写与本地暂存**：copy-on-write 暂存，在 fsync / flush / 关闭 / 重命名 / 卸载前提交；冲突显式报错、**绝不静默覆盖**。Connect 校验修改时间，S3 优先 ETag `If-Match` / `If-None-Match`，兼容端点回退 HEAD 预检；提交失败保留暂存，默认每挂载 1 GiB 配额，崩溃残留可识别清理 / 恢复。
- **限制**：S3 不支持原子重命名 / 移动，返回 `ENOTSUP`；只读连接保持只读。
- **CLI**：`sonar mount <device> <mountpoint> [--read-only]`、`sonar mount list [--json]`、`sonar unmount [--force] <mountpoint>`、`sonar mount doctor`。

完整说明见 [Mount 使用文档](docs/mount.md)。

<p align="center">
  <img src="docs/readme/zh/v1-mount.jpg" alt="挂载为系统原生磁盘的 S3 存储桶" width="960" />
</p>

## 更多顺手细节

- **液态玻璃组件**：设置页、工具栏、弹窗与编辑器使用独立开源的 MyGo 液态玻璃组件模块，带真实背景折射与弹簧动效。
- **微信资源**：可选只读浏览与导出微信应用图片资源。
- **iCloud 保护**：仅云端文件不会被预览、同步或 MCP 读取静默下载。
- **Alpha 与预发通道**：功能分支按需构建 Alpha；正式版前经过全平台 Release Gate 的 Pre-version 预发校验。

## 安装

正式版在 [Releases](https://github.com/11ucas/Sonar/releases)，测试版在 [Alpha 下载页](https://mysonar.app/alpha/)。

| 平台 | 要求 | 安装包 |
| --- | --- | --- |
| macOS | macOS 13+（Mount 需 26+）；arm64 / amd64 | `.dmg`、`.zip` |
| Windows | Windows 10/11；Mount 需官方 WinFsp | 安装包 `.exe`（推荐）、便携版 `.zip` |
| Linux | GTK 3；Mount 需 `fuse3` | `.tar.gz` |
| Android | Android 13+ | `.apk`，Sonar Connect 只读共享端；不提供 Mount |
| iOS | iOS 17+，iPhone &amp; iPad | TestFlight 分发的 Sonar Connect 只读共享端；不提供公开邀请链接，不提供 Mount |

内置预览与编辑**不**依赖 WebView2 或 WebKitGTK。Windows WebView2 Runtime 与 Linux WebKitGTK 4.1 仅用于可选的第三方 HTML 预览插件。

**代码签名**：Windows 版本通过 SignPath Foundation 项目进行代码签名。**Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org)。** macOS 版本使用 Apple Developer ID 签名并通过 Apple 公证。详见[代码签名政策](CODE_SIGNING_POLICY.md)和[隐私政策](docs/privacy.md)。

**macOS** 推荐用安装脚本：

```bash
curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash
```

macOS 版本使用 Developer ID 签名并经 Apple 公证，`.dmg` / `.zip` 首次打开无需额外处理。从旧 ad-hoc 版本升级时，需要最后重新授权一次完全磁盘访问等系统权限。想自行构建签名见 [macOS 签名与公证](docs/macos-signing.md)。

**Windows** 运行 `Sonar-<版本>-windows-<架构>-setup.exe` 按向导安装即可：默认按用户安装（无需管理员权限），创建开始菜单与可选桌面快捷方式，在「设置 → 应用」注册卸载入口，并附带 `sonar-cli.exe` 供命令行使用。便携版 `.zip` 解压后直接运行 `sonar.exe`。

**Linux** 解压后运行安装脚本，`--with-daemon` 会同时启用 `systemd --user` 守护进程：

```bash
sudo apt install libgtk-3-0   # Ubuntu 24.04+ 用 libgtk-3-0t64
./install.sh
```

Linux 使用 Mount 还需安装 `fuse3` 并确认 `/dev/fuse` 可用。`libwebkit2gtk-4.1-0` 仅用于可选的第三方 HTML 预览插件。

### 从源码构建

需要 Go 1.27.4 或更高版本。

```bash
make build        # 输出 bin/sonar
./bin/sonar [初始目录]
```

## 使用

- `Cmd/Ctrl+L` 输入路径，`Cmd/Ctrl+K` 打开 Quick Jump，`Cmd/Ctrl+/` 查看所有快捷键。
- 侧边栏 **位置与设备（Locations & Devices）** 统一收纳本机位置与远程设备；点击远程设备即可在当前标签页像本地文件夹一样打开。可通过顶栏 **+** 或 **设置 → 设备** 添加位置与设备，详见[远程设备与对象存储](docs/remote-hosts.md)。
- 在 **设置 → Sonar Connect** 开启后生成持久链接与二维码；同局域网自动优先直连。
- 打开包含 `.git` 的目录自动进入 Dev Mode。
- 在 **设置 → AI 网关（MCP）** 授权设备与文件夹给 AI 客户端，详见[配置说明](docs/configuration.md#ai-网关mcp)。
- 在 **设置 → 挂载** 配置 S3 / Sonar Connect 挂载，详见 [Mount 文档](docs/mount.md)。

命令行：

```bash
sonar search --in ~/Documents "报告"                          # 搜索
sonar mcp --when-closed=launch                                # 为 AI 客户端启动 MCP 网关
sonar mcp --when-closed=headless                              # 无桌面的只读 MCP 引擎
sonar mount doctor                                            # 检查 Mount 依赖
sonar mount <device> <mountpoint>                             # 挂载 S3 / Connect（支持时可写）
sonar daemon --listen 0.0.0.0:9842 --name nas --pair          # 在远端机器启动守护进程
sonar daemon --connect                                        # 通过 Sonar Connect 暴露本机
```

在 Windows 上请使用 `sonar-cli.exe`（或在已有终端中用 `sonar.exe`）。

## 配置

配置文件是 `config.toml`：快捷键、自建 Sonar Connect 中转、预览插件、工具动作、Mount 与 AI 网关选项都在其中，大部分也可在设置页修改。例如：

```toml
[shortcuts]
quick_jump = ["CmdOrCtrl+K"]
rename = ["F2", ""]
```

MCP、语义搜索、策略 / 审计与工具动作详见[配置说明](docs/configuration.md)。

## 文档

- [全部功能](https://mysonar.app/features/) · [MCP 网关](https://mysonar.app/mcp)
- [架构设计](docs/architecture.md)
- [远程设备与对象存储](docs/remote-hosts.md)
- [配置（MCP、语义搜索、工具动作）](docs/configuration.md)
- [系统原生挂载 Mount](docs/mount.md)
- [共享策略与操作 / 审计记录](docs/policy-and-audit.md)
- [性能回归门禁](docs/perf-gate.md)
- [macOS 代码签名与公证](docs/macos-signing.md) · [Windows 代码签名](docs/windows-signing.md)
- [Android 构建](android/README.md) · [iOS App](ios/README.md) · [Sonar Connect 中转服务](connectivity/README.md)
- [更新日志（简体中文）](CHANGELOG.md) · [English Changelog](CHANGELOG.en.md)

## 参与贡献

欢迎提 Issue 和 PR。提交前请读 [AGENTS.md](AGENTS.md)：先建 Issue，从目标基线开 `feat/<名称>-<日期>` 或 `fix/<名称>-<日期>` 分支，加一个 `.changesets/` 说明，然后推送由 Actions 自动创建 PR。发布节奏和 CI 见[研发与发布流程](docs/development.md)。

## 许可证

Sonar 1.0 采用 [Apache-2.0](LICENSE) 许可证；此前发布的版本仍按 MIT 许可证提供。版权归属与第三方组件说明见 [NOTICE](NOTICE)。
