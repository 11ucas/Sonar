# Sonar

面向 macOS 与 Linux（远期扩展至 Android）的极简黑白灰跨平台智能文件管理器，基于 **全栈 Go + [MyGo](https://mygo.run/zh)** 构建。

## 核心特性（v0.1 + v0.2）

- **原生 GPU 三栏界面 + 按需内嵌 WebView**：侧边栏、多标签/双栏文件列表、虚拟网格视图与全局快搜浮窗均由 MyGo GPU 原生 UI 绘制；右侧预览区按文件格式按需挂载内嵌 `ui.WebView`，兼顾原生流畅与 Web 生态扩展。
- **本地分层索引 & 模糊路径直达**：纯 Go SQLite（`modernc.org/sqlite` + FTS5）+ 内存路径模糊匹配 + Frecency 访问热度排序，支持 `/`（仅目录）、`#`（分类/标签）、`?`（全文内容）、`@`（主机）前缀语法与全局快捷键呼出。
- **类 VSCode 插件化多格式预览**：内置代码（支持显式开关轻量编辑与 `mtime` 冲突检测）、Markdown、图片/音视频（HTTP Range 流式播放）、PDF、CSV/JSON 表格、Zip/Tar 压缩包目录树 6 个插件，同时支持 `~/.config/sonar/plugins/` 第三方插件与 `config.toml` CLI 适配器。
- **内容层增量索引 & AI 自动分类（v0.2）**：纯 Go 文本/Markdown/HTML/DOCX/PDF 增量提取写入 FTS5；规则引擎预分类 + 可插拔 OpenAI 兼容模型（默认本地 Ollama，可选云端 API，支持 `Local Only` 与敏感目录 `never_upload_paths` 隐私围栏）；支持右键手动修正并锁定分类、以及杂乱目录「整理方案 Diff 预览 → 确认执行 → `⌘Z` 整批撤销」。
- **纯 Go 零 CGO 构建**：默认 `CGO_ENABLED=0`，简化 macOS / Linux 跨平台编译分发。

## 文档

- 架构设计：[docs/architecture.md](docs/architecture.md)
- UI 设计规范与概念图：[docs/ui-design.md](docs/ui-design.md)

## 开发与运行

```bash
# 运行全部单元测试（含无头 MyGo UI 测试、预览桥接与模糊搜索测试）
CGO_ENABLED=0 go test ./...

# 编译单二进制（纯 Go 无 CGO）
CGO_ENABLED=0 go build -o bin/sonar ./cmd/sonar

# 启动桌面端
./bin/sonar

# CLI 索引、搜索、内容分类与目录整理预览
./bin/sonar index
./bin/sonar search "snr/int/pv"
./bin/sonar classify ~/Documents
./bin/sonar organize ~/Downloads
```

### Linux 运行时依赖
- GTK 3 与 WebKitGTK 4.1（Debian/Ubuntu：`sudo apt install libgtk-3-0 libwebkit2gtk-4.1-0`）
