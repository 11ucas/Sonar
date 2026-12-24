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

| 指标 | 基线（README 第一屏） | 相对容忍 | 噪声下限 | 阈值上限 | 首次实测（2026-12-25，Apple M1 Pro / 32 GB / macOS 27.3.1 / Go 1.27.4） |
| --- | ---: | ---: | ---: | ---: | ---: |
| 冷启动到首帧 | 154 ms | +100% | +100 ms | 408 ms | 中位数 168 ms（191 / 148 / 168 ms） |
| 空闲 RSS（5 秒） | ~137 MiB | +25% | 0 | 171.25 MiB | 中位数 132.61 MiB（132.61 / 133.97 / 132.58 MiB） |
| 发布二进制体积（`CGO_ENABLED=0`） | 35.7 MiB | +35% | 0 | 48.20 MiB | 45.305 MiB（47,505,666 bytes） |

> 说明：当前 v1 集成分支的发布二进制为 45.305 MiB，高于 README 的 35.7 MiB 历史数值（合并 Markdown/Mermaid 等内置前端资源后体积增长）。门禁按相对容忍 +35%（上限 48.20 MiB）放行；后续若继续逼近上限，需要优化体积或更新 README 基线数值。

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
- Job summary 直接展示 Markdown 报告；同时上传 `perf-gate-report` artifact（`report.md` / `report.json` / `metrics.env`，保留 30 天）。
- 普通 CI 的 Linux 工具链测试会运行 `packaging/perf-gate_test.sh`，`go test ./...` 会运行 `packaging/perf_gate_test.go`，确保脚本、阈值计算与配置不被悄悄破坏。
