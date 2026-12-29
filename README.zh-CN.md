<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="packaging/logo-dark.svg" />
    <source media="(prefers-color-scheme: light)" srcset="packaging/logo-light.svg" />
    <img alt="SONAR" src="packaging/logo-light.svg" height="52" />
  </picture>
</h1>

<p align="center">
  <strong>不止 Finder，你的全设备原生文件工作台。</strong>
</p>

<p align="center">
  Go + MyGo 原生 GPU 渲染 · macOS / Windows / Linux / Android · ~180 ms 冷启动 · ~137 MiB 内存 · 47.9 MiB 单文件
</p>

<p align="center">
  <a href="README.md">English</a> · <strong>简体中文</strong>
</p>

<p align="center">
  <a href="https://mysonar.app/">官网</a> ·
  <a href="https://github.com/11ucas/Sonar/releases">下载</a> ·
  <a href="https://mysonar.app/alpha/">Alpha 构建</a> ·
  <a href="https://mysonar.app/mcp">MCP 网关</a> ·
  <a href="CHANGELOG.md">更新日志</a>
</p>

<p align="center">
  <img src="docs/readme/zh/hero.gif" alt="Sonar 桌面端动态演示" width="960" />
</p>

## 为什么做 Sonar？

日常文件散落在笔记本、公司台式机、NAS、云服务器、云对象存储和手机里——为了找一个文件、传一张原图或改两行配置，不得不在 Finder、资源管理器、SSH 终端、SFTP 工具、云控制台和重型编辑器之间来回切换。

**Sonar 把它们全部收进同一个原生 GPU 窗口里**：轻量流畅、三端统一、自由分屏、原地预览编辑，按下 `Cmd/Ctrl+K` 毫秒级跨设备直达。

桌面端由 Go 与 [MyGo](https://mygo.run/zh) 直接进行原生 GPU 绘制，不携带 Electron 或 Chromium；Android 共享端使用 Kotlin 与 Jetpack Compose，两端共用一套 Go 核心。

## 核心卖点

### 1. 原生 GPU 渲染：轻量、流畅、多平台统一

告别 Electron 动辄数百 MB 内存开销与启动卡顿。Sonar 主界面完全由 Go 与 MyGo 原生 GPU 绘制，仅在富媒体预览与文档编辑时按需复用单个系统 WebView，默认以 `CGO_ENABLED=0` 编译为单个可执行文件；在 macOS、Windows 与 Linux 上保持一致的界面与快捷键。

| 实测环境：Apple M1 Pro / 32 GB / macOS 26.5.1（2026-12-20 重测） | 结果 |
| --- | --- |
| 冷启动到首帧（全新数据目录，中位数） | **约 180 ms** |
| 启动后空闲内存（5 秒） | **约 137 MiB RSS** |
| 20 万路径模糊搜索（核心引擎，p50 / p95） | **9.6 / 11.4 ms** |
| 发布构建单文件体积（`CGO_ENABLED=0`，PDFium 模块与内置插件压缩内嵌） | **47.9 MiB** |

> 搜索为 20 万条合成路径核心引擎，5 类查询各 40 次；实际表现会随机器、文件库规模与运行状态变化。

<p align="center">
  <img src="docs/readme/zh/01-platforms.png" alt="Sonar 在 macOS、Windows 和 Linux 上的原生界面" width="960" />
</p>

### 2. 多设备互联：一个入口管理你的所有终端

把 **macOS、Windows、Linux 和 Android** 全部添加进 Sonar，从侧边栏「位置」直接打开，远程管理就像操作本地文件夹一样直接：

- **SSH / SFTP 零部署**：复用现有密钥或密码，无需在远端服务器或 NAS 安装任何客户端，即可浏览、收藏常用目录、搜文件与原地改配置。
- **Sonar Connect 智能互联**：同一局域网内自动优先 **mTLS 直连**（流量不绕公网、跑满内网带宽），跨网环境自动无缝回落至内置官方中转（`connect.mysonar.app`）或自建中转。

### 3. 跨端互联场景：扫码或粘贴链接即连

- **Mac ⇄ Windows（桌面互访）**：在 **设置 → Sonar Connect** 开启服务生成持久链接/二维码，在另一台电脑粘贴一次即可配对；同网自动直连，支持跨系统拖拽拷贝与 **Sonar Sync** 文件夹单向自动同步。
- **Mac / Win ⇄ Android（电脑直管手机）**：在桌面端 **添加设备 → Sonar Connect → 用手机扫码**，用 Android 端扫码并勾选授权目录，电脑即可无线高速预览并导出原图与文件（免数据线、免云盘压缩）。Android 仅作为共享端。
- **本机 ⇄ Linux 服务器 / NAS**：零部署 SSH/SFTP 直连，日志预览、配置文件高亮编辑与备份拉取在一个窗口完成。

<p align="center">
  <img src="docs/readme/zh/04-devices.gif" alt="切换到远程设备并像本地目录一样浏览和预览文件" width="960" />
</p>

### 4. 多云对象存储：国内外主流大厂云桶一窗搞定

无需在各家厚重的云控制台网页间来回登录切换，内置原生服务商预设，填地域 ID 自动推导 S3 兼容端点：

| 服务商 | 接入方式与特性 |
| --- | --- |
| **AWS S3 / Cloudflare R2** | 支持本地 AWS Profile 与密钥认证，默认开启原子条件写入保护（`If-Match`） |
| **阿里云 OSS / 腾讯云 COS / 七牛云 Kodo / 火山引擎 TOS** | 填地域 ID 自动推导端点，支持内网/加速/CNAME 自定义覆盖与冲突预检防覆盖 |
| **MinIO / Ceph 等自定义 S3** | 支持路径式寻址、自定义前缀与只读模式 |

支持直接预览、上传替换、凭据安全存入系统钥匙串，以及**外链配置与一键复制访问链接 / 临时链接**。

<p align="center">
  <img src="docs/readme/zh/04-storage-presets.png" alt="对象存储服务商预设" width="440" />
  &nbsp;
  <img src="docs/readme/zh/04-storage-browse.png" alt="浏览并预览对象存储桶中的文件" width="440" />
</p>

### 5. 多 Tab 与自由分屏：告别满屏窗口打架

整理素材、对照文档或跨主机搬运文件时，不必再开三四个窗口叠来叠去：

- **多 Tab 标签页**：支持弹簧占位拖拽重排、跨窗格移动，以及拖拽文件夹到顶栏直接新建 Tab。
- **目录自由分屏（最多 4 窗格）**：支持**垂直分屏**、**水平分屏**，以及**拖拽 Tab 或文件夹贴近窗格边缘直接触发分屏**，跨分屏拖拽文件一步到位。
- **预览区同样支持分屏**：右侧预览区支持多预览 Tab 与**向右 / 向下分屏预览**，一边翻目录、一边并排对照两份代码或文档。

### 6. 全格式预览与原地编辑：不必动辄启动重型软件

看一眼、改两行，在 Sonar 里即开即完成：

| 核心能力 | 说明 |
| --- | --- |
| **原生 Markdown 预览与编辑** | 使用原生 MyGo 渲染 Markdown（标题、任务清单、GFM 表格、提示块、脚注、代码高亮、图片、大纲、可折叠 frontmatter），一键切换原生所见即所得或原生源码编辑，自动保留编码换行并做冲突检测。公式以 TeX、Mermaid 以高亮代码展示，不执行页面脚本；暂不支持富文本排版的片段在所见即所得模式内以可直接编辑的源码框保留，整篇级回退也在所见即所得模式内编辑 Markdown 源码，不再禁用该模式 |
| **代码与配置原地编辑** | 覆盖 Go、TS、Python、YAML、TOML、JSON、Dockerfile 等几十种格式，语法高亮与行号清晰，连上 SSH 远端主机也能直接修改保存 |
| **压缩包免解压多栏预览** | 列表视图单击 `.zip` / `.tar.gz` / `.7z` / `.rar` 等压缩包，直接在主目录区横向多栏逐级展开浏览内部文件并即时预览，无需先解压弄乱目录 |
| **独立图片编辑能力** | 从图片预览一键打开独立液态玻璃编辑窗口，支持**旋转、翻转、裁剪、缩放、格式转换与压缩**，支持撤销重做、覆盖或另存为并完整保留 EXIF/ICC 元数据 |

此外同样原生内置 **PDF、Word（.docx）、Excel / CSV / TSV、JSON、音视频** 预览，并可通过 `~/.config/sonar/plugins/` 第三方插件或 `config.toml` CLI 适配器持续扩展。

<p align="center">
  <img src="docs/readme/zh/03-preview.gif" alt="在 Markdown、代码、表格、PDF、压缩包与媒体预览间切换" width="960" />
</p>

### 7. 毫秒级全局搜索：`Cmd/Ctrl+K` 语义前缀直达

macOS 复用 Spotlight，Windows 复用 Windows Search，Linux / SSH / S3 支持当前目录及子目录递归检索；核心模糊引擎 20 万路径匹配仅 **9.6 ms（p50）**。可在 **设置 → 语义搜索** 可选开启语义召回（Ollama 或 OpenAI 兼容 Embedding 服务，默认关闭），与 `?` 内容搜索结果混合排序并展示片段，服务不可用时自动回退关键词搜索。

| 前缀 | 用途 | 示例 |
| --- | --- | --- |
| `/` | 只搜文件夹 | `/design` |
| `#` | 按 macOS Finder 标签筛选 | `#重要` |
| `?` | 搜索文件正文内容 | `?relay` |
| `@主机` / `@all` | 搜索指定已配对设备或全设备联邦搜索 | `@studio` / `@all release` |
| `$` | 在当前设备与目录执行命令（策略门 + 只读流式输出 Tab），或按名称/别名运行已保存的工具动作 | `$ echo hi` / `$ build` |

<p align="center">
  <img src="docs/readme/zh/02-search.gif" alt="带 / # ? @ 前缀的全局快搜" width="960" />
</p>

### 8. AI Agent 安全文件网关（MCP）：让 AI 助手只读你授权的文件

`sonar mcp` 通过标准 MCP 向 Claude Code、Codex CLI、Cursor、Claude Desktop 暴露一组受控文件工具，复用 Sonar 的设备连接、搜索索引和多格式读取能力——覆盖本机、SSH、SMB、WebDAV、对象存储、Sonar Connect 与微信资源，同时不向 AI 开放整个文件系统。

- **默认关闭、默认只读**：按设备和文件夹授权；`~/.ssh`、云凭据、钥匙串、浏览器凭据、`.env` 与私钥等敏感路径硬编码拦截，永远不可豁免。
- **仅本机通信**：macOS/Linux 使用 Unix Socket，Windows 使用 Named Pipe；可选 Streamable HTTP 仅绑定本机回环并校验 Host/Origin/Bearer Token。所有允许与拒绝调用写入本地审计日志，可在「设置 → AI 网关（MCP）」筛选查看。
- **一键配置客户端**：在设置页或通过 `sonar mcp --when-closed=launch|headless|error` 接入。
- **预算化多格式读取**：文本/代码、Word、Excel/CSV、PDF、图片、压缩包成员与微信 `.dat`，统一字节/行数/页数/分辨率限制，并保护 iCloud 仅云端文件不被静默下载。

详见 [MCP 配置与安全说明](docs/configuration.md#ai-网关mcp) 和 [mysonar.app/mcp](https://mysonar.app/mcp)。

## 更多顺手细节

- **Dev Mode（开发模式）**：打开含 `.git` 的目录自动启用树形视图、隐藏文件与右侧固定 Dev 侧栏，管理分支 / worktree、审阅 Changes diff、查看 GitHub PR 并默认可编辑代码文件。
- **暂存区**：文件目录底部的底部暂存托盘，跨文件夹收集本机、远端与云桶文件，支持小网格点击/多选/全选/框选，拖出即移动到目标位置，归位只移除引用不动文件；拖拽文件时顶部右侧按钮区会切换为虚线放置目标，全平台通用。
- **Sonar Sync（目录自动同步）**：将本机文件夹单向自动同步到另一台已配对设备，目标离线恢复后自动重连续传。
- **Finder 原生标签 & 微信资源**：macOS 完整读写原生彩色标签并支持批量编辑；支持只读浏览与导出微信应用图片资源。
- **深度融入系统**：与 Finder / Windows 资源管理器剪贴板直接互通，支持系统「打开方式」路由、应用内废纸篓放回与清空、跨卷安全校验移动。

## 安装

正式版在 [Releases](https://github.com/11ucas/Sonar/releases)，功能分支的测试版在 [Alpha 下载页](https://mysonar.app/alpha/)。

| 平台 | 要求 | 安装包 |
| --- | --- | --- |
| macOS | arm64 / amd64 | `.dmg`、`.zip` |
| Windows | Windows 10/11，需要 WebView2 Runtime | 安装包 `.exe`（推荐）、便携版 `.zip` |
| Linux | GTK 3、WebKitGTK 4.1 | `.tar.gz` |
| Android | Android 13+ | `.apk`，作为 Sonar Connect 共享端供电脑连接 |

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
- 侧边栏 **位置与设备（Locations & Devices）** 统一收纳本机位置与远程设备；标题栏加号打开添加位置与设备弹窗；远程设备点击即可像本地文件夹一样打开，远程收藏会并入顶部 **常用位置**，并带远程角标、主机名标签与 tooltip 区分所属主机。位置项支持拖拽排序与置顶，悬停设备可查看连接详情；添加位置与设备共用同一个整合弹窗。细节见[远程设备与对象存储](docs/remote-hosts.md)。
- 在 **设置 → Sonar Connect** 开启后，「连接」页签会自动显示二维码和链接（重新生成前持续有效），在另一台电脑上粘贴即可连接；同局域网自动优先直连。
- 打开带 `.git` 的目录时，会自动进入 Dev Mode。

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
- [AI Agent 安全文件网关（MCP）](docs/configuration.md#ai-网关mcp)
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

[Apache-2.0](LICENSE)

仓库内捆绑的第三方组件仍遵循各自许可证，详见 [NOTICE](NOTICE) 及对应目录中的许可证文件。协议切换前发布的版本仍按 MIT 许可证提供。
