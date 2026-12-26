# 性能回归门禁

性能回归门禁（Issue #398 / 路线图 V1-02）把 README 第一屏承诺的三项指标固化为可重复的度量脚本、基线与阈值，并输出可读报告与 GitHub Actions job summary，方便在回归时及时发现。

## 指标口径

| 指标 | 口径 | 采集方式 |
| --- | --- | --- |
| 冷启动到首帧 | 从应用进入 `main` 到首次 UI 渲染（`ui.first_frame`）的时间 | 每次使用全新数据目录启动发布二进制，从 `startup.log` 读取 `ui.first_frame` 时间 |
| 空闲内存 | 启动 5 秒后的进程 RSS | 同一批全新数据目录启动，进程启动后等待至第 5 秒，用 `ps -o rss=` 读取 RSS 并换算 MiB |
| 发布二进制体积 | `CGO_ENABLED=0` 发布构建产物体积 | `make build`（`-trimpath -ldflags="-s -w ..."`）后统计 `bin/sonar` 字节数 |

每次启动都会把 `HOME`、`XDG_CONFIG_HOME`、`XDG_DATA_HOME` 指向独立的临时目录，避免用户现有配置、索引缓存或历史数据影响基线。启动完成后脚本发送 `SIGTERM` 结束进程，超时才使用 `SIGKILL`。

## 基线、阈值与首次实测

基线记录在 [`packaging/perf-baseline.env`](../packaging/perf-baseline.env)，相对容忍和噪声下限同样以配置文件为准：

`阈值上限 = 基线 × (1 + 相对容忍%) + 噪声下限`

| 指标 | 基线（README 第一屏） | 相对容忍 | 噪声下限 | 阈值上限 | 优化后实测（2026-12-26，Apple M1 Pro / 32 GB / macOS 27.3.1 / Go 1.27.4，`2d1d1bdf` + P0/P1 优化） |
| --- | ---: | ---: | ---: | ---: | ---: |
| 冷启动到首帧 | 180 ms | +100% | +100 ms | 460 ms | 中位数 181 ms（173 / 181 / 185 / 180 / 185 ms） |
| 空闲 RSS（5 秒） | ~137 MiB | +25% | 0 | 171.25 MiB | 中位数 136.92 MiB（135.27 / 136.92 / 136.53 / 137.59 / 138.17 MiB） |
| 发布二进制体积（`CGO_ENABLED=0`） | 35.7 MiB | +35% | 0 | 48.20 MiB | 47.910 MiB（50,237,218 bytes） |

> 说明：2026-12-25 首次实测为 45.305 MiB（冷启动 168 ms / 空闲 132.61 MiB）。此后 v1.0 合入 PDFium WebAssembly、原生 Excel/Word/Markdown 预览、SMB/WebDAV/Mount 等能力，体积一度增长到 58.16 MiB。本次保持原有 35.7 MiB / +35%（48.20 MiB）门禁不放宽：PDFium WASM 改用 Brotli 压缩内嵌（减少约 3.8 MiB），内置插件资源改为 `plugins.zip` 压缩嵌入并移除旧 PDF.js worker/cmap 资源，再对非热点大型依赖（云 SDK、旧编解码/归档、设置页支撑包等，见 `packaging/go-build-flags.env`）关闭内联，最终发布二进制约 47.9 MiB。热点包（本地列举、索引、Store、搜索、PDF、预览解析、传输、远程 Provider、Mount VFS 等）保持正常内联。

## 热点性能守卫

[`packaging/perf-hotpaths.sh`](../packaging/perf-hotpaths.sh) 与 [`packaging/perf-hotpaths.env`](../packaging/perf-hotpaths.env) 覆盖大目录 / PDF / Excel / 搜索热点，防止本次 P0/P1 修复的场景回归：

- PDF 后台预热：启动后 2 秒在短生命周期子进程中生成 wazero 编译缓存，主进程不承担约 2 秒首次编译与临时内存峰值；热缓存后首次打开 PDF 就绪约 0.4 秒（冷缓存首启仍由子进程完成编译）。
- 启动到 10,000 文件目录：`ui.first_frame`、`ui.initial_dir_load`、进程打开 FD 数（旧 fsnotify kqueue 约 10,004 个，新 FSEvents 约 79 个）；
- PDF 预览冷/热缓存首开 RSS（首次通过子进程生成 wazero 编译缓存，主进程不再保留约 300 MB 临时堆；热缓存约 210 MiB）；
- Go benchmark 守卫：`BenchmarkListDir10k`（10k 目录列举耗时/分配）、`BenchmarkParseExcel10kRows`、`BenchmarkPDFPageTextDense`、`BenchmarkSearchFuzzy200K`。

```bash
./packaging/perf-hotpaths.sh run --out-dir perf-hotpaths-report
```

## 跨平台热点基线（2026-12-26 实测）

除 macOS 本机外，使用 VMPal 的 Ubuntu 26.04（arm64，Wayland/llvmpipe）与 Windows 11 26H2（arm64）虚机完成真实测量（同一台 Apple M1 Pro 宿主机）：

| 指标 | macOS arm64 | Linux arm64（Ubuntu 26.04） | Windows arm64（Windows 11） |
| --- | ---: | ---: | ---: |
| 10k 目录启动首帧 | 157–178 ms | 144 ms | 140–238 ms |
| 10k 目录加载 | ~20–22 ms | 17.9 ms | 17.1–46.4 ms |
| 10k 目录打开句柄/FD | 79 FDs | 178 FDs | 492 handles |
| PDF 冷缓存首启 RSS | 215 MiB | 369 MiB | 176 MiB |
| PDF 热缓存 RSS | 208–224 MiB | 290 MiB | 174 MiB |
| PDF 后台预热 / 预热后打开就绪 | 4.3–5.1 s / 0.36–0.50 s | 4.2 s / 93 ms | 4.7 s / 353 ms |
| ListDir 10k（Go benchmark） | 17–22 ms / 20k allocs | 13.7 ms / 60k allocs | 16.4 ms / 37k allocs |
| Excel 10k 行首次视图 | 47–50 ms / 122k allocs | 48.9 ms / 122k allocs | 54.9 ms / 122k allocs |
| Word 2000 段解析 | 16.4–17.9 ms / 250k allocs | 17.2 ms / 250k allocs | 16.4 ms / 250k allocs |
| PDF 密集页 PageText | 0.78 ms / 29 allocs | 0.81 ms / 29 allocs | 0.84 ms / 29 allocs |
| 200K 模糊搜索 | 9.6–9.7 ms | 9.63 ms | 9.63 ms |
| Mount VFS Stat（缓存） | 0.59–0.85 µs | 0.51 µs | 0.31 µs |
| Mount VFS ListDir 1000（缓存） | 89–129 µs | 287 µs | 143 µs |
| 本机 Hash 32MB | 16.5 ms（~2 GB/s） | 16.3 ms（~2.1 GB/s） | 22.2 ms（~1.5 GB/s） |
| 本机 Copy 8MB | 8.2–11.3 ms | 2.0 ms | 24.8 ms |
| WebDAV / S3 / SMB / SSH ListDir | 11.0 / 4.1–4.5 / 0.4–0.9 / 2.0–2.5 ms | 4.7 / 3.1 / 0.32 / 3.0 ms | 16.1 / 3.0 / 0.42 / 1.8 ms |
| 原生音频 WAV 10s 解码 | 1.16 ms（~1.5 GB/s） | 1.16 ms（~1.5 GB/s） | 1.35 ms（~1.3 GB/s） |
| 原生视频 8MB Range 流读取 | 1.21 ms | 0.85 ms | 4.35 ms |

- 远程 Provider 基准使用本地回环测试服务（WebDAV `httptest` + `x/net/webdav`、S3 `httptest`、SSH in-process SFTP/exec 测试服务）或包内 fake（SMB），覆盖真实 Provider 协议路径而非公网带宽；Mount VFS 使用包内 provider 测量缓存命中、共享块缓存与冷读路径。
- 音频为真实 WAV 解码（`mygo/audio`）与远程块缓存流读取；视频为原生播放器所用的 512 KiB Range 流读取路径，实际 GPU 画面解码由系统原生播放器完成，未在无头基准中测量。
- Linux 虚机无 Go 工具链时可用 `--app-only` 运行应用级守门，并配合 `packaging/perf-hotpaths-linux.env` 平台基线：

```bash
./packaging/perf-hotpaths.sh run --binary /path/to/sonar \
  --baseline packaging/perf-hotpaths-linux.env --out-dir perf-hotpaths-report --app-only
```

- Windows 提供 [`packaging/perf-hotpaths-windows.ps1`](../packaging/perf-hotpaths-windows.ps1) 与 [`packaging/perf-hotpaths-windows.env`](../packaging/perf-hotpaths-windows.env)，在 Windows 上以 PowerShell 执行同一组 10k 目录 / PDF 冷热缓存 / 后台预热守门；Go benchmark 守卫使用跨平台测试二进制在 Windows/Linux 上复跑。WinRM/VMPal 下实测 Windows 守门为 `PASS`。

## 采样与判定规则

- **冷启动与空闲 RSS**：默认连续运行 `3` 次全新数据目录启动（可用 `--samples` 或 workflow 手动触发输入调整），分别取中位数作为本次指标值。中位数可过滤单次偶发抖动；单次尖峰不会直接触发失败。
- **二进制体积**：构建结果确定，单次测量。
- **WARN / FAIL**：
  - 指标达到阈值上限的 `95%`（`PERF_WARN_RATIO_PCT`）但未超过上限：状态 `WARN`，报告标黄，退出码仍为 0，用于提前提示。
  - 指标超过阈值上限：状态 `FAIL`，退出码 1，job 失败并在 job summary 与日志中明确列出超限指标。
  - 应用在 30 秒内没有写出 `ui.first_frame`、或进程提前退出：直接失败并打印应用输出与 `startup.log`，避免把测量失败误当成通过。
- **相对阈值**：所有阈值都由基线 + 相对容忍 + 噪声下限计算，不用绝对单点硬编码；冷启动这类噪声较大的指标额外带 +100 ms 噪声下限。

## 本地运行

```bash
# 1) 运行脚本与解析/阈值逻辑测试（无需启动真实 GUI）
./packaging/perf-gate_test.sh
CGO_ENABLED=0 go test ./packaging -run '^TestPerfGate' -count=1

# 2) 在本机运行完整度量（默认构建 bin/sonar，采样 3 次并等待 5 秒空闲 RSS）
./packaging/perf-gate.sh run --out-dir perf-report
# 报告：perf-report/report.md、perf-report/report.json、perf-report/metrics.env

# 只对已有 metrics 重新评估阈值
./packaging/perf-gate.sh report --metrics perf-report/metrics.env --out-dir perf-report
```

`perf-report/` 已加入 `.gitignore`，不会污染工作区。脚本也可用 `--binary <path>` 测量已有二进制，或 `--samples N --idle-wait SECONDS` 调整采样。

## CI 运行方式

新增独立 workflow [`.github/workflows/perf-gate.yml`](../.github/workflows/perf-gate.yml)：

- **不进入普通 PR 关键路径**：不监听 `push` / `pull_request`，只在 `schedule`（每日 UTC 03:17，即上海时间 11:17）和 `workflow_dispatch` 手动触发时运行。
- 固定运行在 `macos-15`（Apple Silicon）runner 上，与 README 基线环境一致，避免不同 OS/架构混测导致阈值失真。
- Job summary 直接展示 Markdown 报告；同时上传 `perf-gate-report` 与 `perf-hotpaths-report` artifact（`report.md` / `report.json` / `metrics.env`，保留 30 天）。
- 普通 CI 的 Linux 工具链测试会运行 `packaging/perf-gate_test.sh`，`go test ./...` 会运行 `packaging/perf_gate_test.go`，确保脚本、阈值计算与配置不被悄悄破坏。
