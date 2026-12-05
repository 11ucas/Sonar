# Sonar

面向 macOS 与 Linux（远期扩展至 Android）的极简黑白灰跨平台智能文件管理器，基于 **全栈 Go + [MyGo](https://mygo.run/zh)** 构建。

## 核心特性（v0.1 – v0.3）

- **原生 GPU 三栏界面 + 按需内嵌 WebView**：侧边栏（低饱和点缀色图标）、多标签/双栏文件列表、真实 GPU 缩略图网格画廊、可点击编辑的面包屑地址栏（`⌘L`）与全局快搜浮窗均由 MyGo GPU 原生 UI 绘制；右侧预览区为图片提供秒开原生检视器（含可交互 `General` / `Permissions` `chmod` 矩阵），并对富媒体格式按需挂载内嵌 `ui.WebView`。
- **本地分层索引 & 模糊路径直达**：纯 Go SQLite（`modernc.org/sqlite` + FTS5）+ 内存路径模糊匹配 + Frecency 访问热度排序，支持 `/`（仅目录）、`#`（分类/标签）、`?`（全文内容）、`@`（远程主机/联邦搜索）前缀语法与全局快捷键呼出。
- **类 VSCode 插件化多格式预览**：内置代码（支持显式开关轻量编辑与 `mtime` 冲突检测）、Markdown、图片/音视频（滚轮缩放/拖拽平移/旋转/棋盘格 + HTTP Range 流式播放）、PDF、CSV/JSON 表格、Zip/Tar 压缩包目录树 6 个插件，同时支持 `~/.config/sonar/plugins/` 第三方插件与 `config.toml` CLI 适配器。
- **内容层增量索引 & AI 自动分类（v0.2）**：纯 Go 文本/Markdown/HTML/DOCX/PDF 增量提取写入 FTS5；规则引擎预分类 + 可插拔 OpenAI 兼容模型（默认本地 Ollama，可选云端 API，支持 `Local Only` 与敏感目录 `never_upload_paths` 隐私围栏）；支持右键手动修正并锁定分类、以及杂乱目录「整理方案 Diff 预览 → 确认执行 → `⌘Z` 整批撤销」。
- **去中心化远程主机互联与移动端核心（v0.3）**：支持无头 mTLS `sonar daemon`（6 位一次性配对码 + Ed25519 证书指纹钉扎）与零部署 `SSH / SFTP` 双接入；支持 `@host` / `@all` 实时跨机联邦搜索、离线元数据快照缓存、跨主机流式传输拷贝，并提供 Android `gomobile` 导出层（`cmd/mobile`）。
- **纯 Go 零 CGO 构建**：默认 `CGO_ENABLED=0`，单二进制 18–20 MB 跨平台编译分发。

## 文档

- 架构设计：[docs/architecture.md](docs/architecture.md)
- UI 设计规范与概念图：[docs/ui-design.md](docs/ui-design.md)

## S3 兼容对象存储

从设备菜单打开「添加远程主机」，选择「S3」以及 AWS S3、Cloudflare R2 或自定义端点。每个连接指向一个已知桶，可限定起始前缀，也可选用只读模式。AWS 可使用本地 Profile。手动凭据含可选的 Session Token，由系统凭据库保存。如果凭据库不可用，连接仅在当前会话中有效。

桶按前缀分页浏览，文件名过滤覆盖已加载的项目。可预览、下载、新建对象、上传、替换及删除。已确认支持条件写入的端点可安全替换现有对象及新建空文件夹。其他端点可用随机后缀上传新对象。删除空文件夹只移除目录标记。S3 连接不建立索引，也不提供应用内删除撤销。

真实桶验收使用临时前缀写入并清理测试对象。仅对专用测试桶运行：

```bash
go test -v ./internal/provider/s3 -run '^TestLiveS3$'
```

AWS 测试读取 `SONAR_S3_TEST_AWS_BUCKET`、`SONAR_S3_TEST_AWS_REGION` 和可选的 `SONAR_S3_TEST_AWS_PROFILE`。R2 测试读取 `SONAR_S3_TEST_R2_BUCKET` 和 `SONAR_S3_TEST_R2_ENDPOINT`。两者都支持同前缀的 `ACCESS_KEY`、`SECRET_KEY` 和 `SESSION_TOKEN` 环境变量。未指定桶的用例会跳过。

## 开发与运行

```bash
# 运行全部单元测试（含无头 MyGo UI 测试、预览桥接与模糊搜索测试）
CGO_ENABLED=0 go test ./...

# 编译单二进制（纯 Go 无 CGO）
CGO_ENABLED=0 go build -o bin/sonar ./cmd/sonar

# 启动桌面端
./bin/sonar

# CLI 索引、搜索、内容分类、目录整理预览与远程无头守护进程
./bin/sonar index
./bin/sonar search "snr/int/pv"
./bin/sonar classify ~/Documents
./bin/sonar organize ~/Downloads
./bin/sonar daemon --listen 0.0.0.0:9842 --name linux-nas --pair
```

## 快捷键自定义

打开 **设置 → 快捷键** 即可搜索、录制、清空或恢复单个命令的快捷键。修改会立即生效并写入 `config.toml`；全局 Quick Jump 热键注册失败时会保留原绑定并在设置页显示错误。`Cmd/Ctrl+/` 速查面板保持只读，但会实时显示当前绑定，并可跳转到快捷键设置。

配置中的 `[shortcuts]` 表按动作 ID 保存别名槽位，数组下标对应现有槽位；空字符串表示清空该槽位，缺少的槽位会回退到默认绑定：

```toml
[shortcuts]
quick_jump = ["CmdOrCtrl+K", "CmdOrCtrl+Shift+F"]
quick_jump_global = ["CmdOrCtrl+Shift+Space"]
view_grid = ["CmdOrCtrl+2"]
rename = ["F2", ""]
```

`CmdOrCtrl` 在 macOS 上表示 `Command`，在 Linux/Windows 上表示 `Control`；也可以显式使用 `Cmd`、`Ctrl`、`Alt`、`Shift`、F1–F12 及常用特殊键。旧配置中的顶层 `global_shortcut` 仍受支持；若 `[shortcuts]` 中存在 `quick_jump_global`，则以新配置为准。系统编辑键、方向键、Enter/Esc、Vim 导航和鼠标手势保持固定，不在可编辑范围内。

## 安装

### macOS（推荐一键安装，自动识别 Apple Silicon / Intel 且无浏览器 Gatekeeper 隔离）

```bash
curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash
```

也可以在 [GitHub Releases](https://github.com/11ucas/Sonar/releases) 下载对应架构的 `.dmg`（拖拽 `Sonar.app` 到 `Applications`）或 `.zip`。若通过浏览器下载后首次打开被 macOS Gatekeeper 拦截（当前为 ad-hoc 签名），执行一次：

```bash
xattr -cr /Applications/Sonar.app
```

### Linux

从 [GitHub Releases](https://github.com/11ucas/Sonar/releases) 下载 `sonar-<ver>-linux-<arch>.tar.gz`，解压后执行 `./install.sh`（可选 `--with-daemon` 启用 `systemd --user` 守护进程）。

### Linux 运行时依赖
- GTK 3 与 WebKitGTK 4.1（Debian/Ubuntu：`sudo apt install libgtk-3-0 libwebkit2gtk-4.1-0`）

## 自动构建与发布流程（GitHub Actions）

- **`feat/*` 分支 PR**：每次向 `feat/*` 分支推送代码更新，自动跑全量测试并在原生 `macos-latest` 与 `ubuntu-latest` 上构建 macOS（`arm64`/`amd64` `.dmg` + `.zip` + `.icns` + ad-hoc `codesign`）与 Linux（`amd64`/`arm64` `.tar.gz`）产物，发布 `v<next>-alpha.<slug>.<sha>` **Alpha Prerelease**，并在 PR 下自动评论直达下载链接。
- **合并到 `main` 分支**：自动按 `VERSION` 与最新稳定标签递增正式 SemVer（如 `v0.3.0` → `v0.3.1`），构建全平台产物 + `SHA256SUMS.txt` 并发布正式 **Latest Release**（如需升大/中版本，更新根目录 `VERSION` 文件即可）。
