# Sonar v1.0 三端性能与内存实测数据

> 用途：作为 README 与官网内容更新的统一数据来源。本文所有数字来自 VMPal 虚拟机实测，不是本机宣传数字；对外引用时请同时标注测试环境与口径，避免把虚拟机引擎耗时写成用户可见耗时。

## 1. 测试环境与方法

### 1.1 环境

- 宿主机：Apple M1 Pro / 32 GB。
- 虚拟机（VMPal，均为 ARM64、5 vCPU / 16 GB）：
  - macOS 26.6.2（GPU 加速关闭，软件渲染）
  - Windows 11 26H2（VirtIO GPU）
  - Ubuntu 26.04（GPU 加速关闭，llvmpipe 软件渲染）
- 被测构建：`origin/release/v1.0` 发布构建（`CGO_ENABLED=0`、`-trimpath`、`packaging/go-build-flags.env` 中的 `SONAR_GO_GCFLAGS` 与版本 ldflags），三端 ARM64。

### 1.2 版本节点

| 代号 | 提交 | 说明 |
| --- | --- | --- |
| 优化前 | `0c2da661` | 本轮性能优化开始前的 v1.0 候选 |
| 第一批后 | `c266757b` | 复制缓冲区/平台快速路径、解压同卷发布、Windows 回收站快速路径、ListDir 排序与基准守卫（PR #585–#588） |
| 第二批后 | `383395de` | 复制并行、ZIP 并行解压、永久删除并行、大目录内存与 Windows 批量枚举（PR #599–#602） |
| 内存专项后 | `8b03acd6` | Filtered 别名与去重排序、ListDir 分配优化、GC/memtrim、`provider.Entry` 瘦身（PR #613/#614/#615/#620 与同期 `989f3e07`） |

### 1.3 数据集

| 名称 | 内容 |
| --- | --- |
| `src20k` | 20,011 个文件（20 个子目录 × 1,000 + 11 个顶层文件），共 163,938,403 B（156.3 MiB） |
| `archive.zip` | 10,000 项（100 个目录 + 9,900 个小文件） |
| `src100k` | 单目录 100,000 个空文件 |
| `flat20k` | 单目录 20,000 个空文件（用于独立文件批量移动测法） |

### 1.4 口径

- **核心文件操作基准**：调用 `internal/provider/local` 与 `internal/preview` 的真实代码路径（复制 / 移动 / 回收站 / 永久删除 / 解压 / 列举），1 次预热 + 3 次测量取中位数，热缓存。计时在操作调用返回时立刻停止；文件数校验与数据准备不计时（准备数据使用硬链接）。**不包含 UI 刷新与确认框**。
- **系统原生基线**：同一虚拟机、同一数据集上的系统命令/API 等价操作（macOS：`cp -R`、`mv`、`rm -rf`、`ditto -x -k`、`ls -f`、重命名进 `~/.Trash`；Windows：`Copy-Item`、`Move-Item`、`Remove-Item`、`Expand-Archive`、`Get-ChildItem`、VisualBasic 回收站；Linux：`cp -a`、`mv`、`rm -rf`、`unzip -q`、`ls -f`、`gio trash`），不是 GUI 键按到完成耗时。
- **应用级指标**：真实发布二进制；每次使用全新 `HOME` / `XDG` 数据目录，3 次中位数。冷启动首帧取 `startup.log` 的 `ui.first_frame`；空闲内存在启动 5 秒后读取（macOS/Linux 为 RSS，Windows 为 Working Set）；打开 10 万目录读取 `ui.first_frame`、`ui.initial_dir_load` 与加载完成后 +1s/+5s 的内存。
- **注意事项**：每平台只有一台虚拟机；macOS/Linux 为软件渲染；存在虚拟机噪声（例如 Windows 复制在刚启动/Defender 活跃时明显偏高）；核心引擎耗时与系统原生命令都含不同层面的开销，不能直接等同用户体感。

---

## 2. 核心文件操作基准（中位数，越低越好）

### 2.1 Windows 11 26H2（NTFS，ARM64）

| 操作 | 优化前 `0c2da661` | 第一批 `c266757b` | 第二批 `383395de` | 系统原生基线 |
| --- | ---: | ---: | ---: | ---: |
| 复制 20,011 文件（156 MiB） | 40.72 s | 13.09 s | **8.07 s** ¹ | 10.97 s（Copy-Item） |
| 移入回收站（20,011 文件文件夹） | 1.80 s | 1.1 ms | **1.1 ms** | 2.42 s（VisualBasic 回收站） |
| 永久删除 20,011 文件 | 1.62 s | 1.90 s | **1.48 s** | 2.75 s（Remove-Item） |
| 同盘移动 20,011 文件（整目录 rename） | 0.5 ms | 0.5 ms | **0.0 ms** | 15.2 ms（Move-Item） |
| 解压 ZIP（10,000 项） | 35.29 s | 15.87 s | **15.26 s** | 61.07 s（Expand-Archive） |
| 列举 100,000 文件 | 79.4 ms | 68.3 ms | **55.1 ms** | 3,149 ms（Get-ChildItem） |

¹ 第二轮复跑（热态）中位数 8.07 s；同一版本在 VM 刚启动时第一次跑为 17.35 s 中位数（12.3–17.7 s），原始文件 `core-engine-383395de-windows-cold-start.csv` 已保留，冷启动/Defender 后台扫描影响很大。

### 2.2 macOS 26.6.2（APFS，ARM64）

| 操作 | 优化前 `0c2da661` | 第一批 `c266757b` | 第二批 `383395de` | 系统原生基线 |
| --- | ---: | ---: | ---: | ---: |
| 复制 20,011 文件（156 MiB） | 3.90 s | 0.267 s | **0.222 s** | 4.18 s（`cp -R`） |
| 移入回收站（20,011 文件文件夹） | 0.2 ms | 0.2 ms | 0.2 ms | 10.7 ms（rename 入 `~/.Trash`） |
| 永久删除 20,011 文件 | 0.69 s | 0.85 s | **0.739 s** | 1.28 s（`rm -rf`） |
| 同盘移动 20,011 文件（整目录 rename） | 0.1 ms | 0.1 ms | 0.1 ms | 10.9 ms（`mv`） |
| 解压 ZIP（10,000 项） | 3.95 s | 1.26 s | **0.486 s** | 2.34 s（`ditto -x -k`） |
| 列举 100,000 文件 | 0.201 s | 0.249 s | **0.233 s** | 0.213 s（`ls -f`） |

### 2.3 Ubuntu 26.04（ext4，ARM64，软件渲染）

| 操作 | 优化前 `0c2da661` | 第一批 `c266757b` | 第二批 `383395de` | 系统原生基线 |
| --- | ---: | ---: | ---: | ---: |
| 复制 20,011 文件（156 MiB） | 1.10 s | 0.413 s | **0.232 s** | 0.342 s（`cp -a`） |
| 移入回收站（20,011 文件文件夹） | 0.1 ms | 0.1 ms | 0.1 ms | 49.3 ms（`gio trash`） |
| 永久删除 20,011 文件 | 43 ms | 50 ms | 91 ms ² | 118 ms（`rm -rf`） |
| 同盘移动 20,011 文件（整目录 rename） | <0.1 ms | <0.1 ms | 0.0 ms | 2.65 ms（`mv`） |
| 解压 ZIP（10,000 项） | 542 ms | 180 ms | **93 ms** | 128 ms（`unzip -q`） |
| 列举 100,000 文件 | 221 ms | 181 ms | 233 ms ² | 61 ms（`ls -f`）/ 486 ms（`ls -l`） |

² Linux 删除与列举在第二批复测中相对第一批变慢（并行删除在 ext4 单卷小目录上的竞争、VM 波动），仍快于 `rm -rf` / `ls -l`，但已标记为回退观察项。`ls -l` 486 ms 为既有汇总记录，未保留逐次样本；`raw/native-baseline-linux.csv` 仅归档 `ls -f` 实测。

---

## 3. 应用级指标（真实二进制，3 次中位数）

| 指标 | 平台 | `0c2da661` | `c266757b` | `383395de` |
| --- | --- | ---: | ---: | ---: |
| 冷启动到首帧 | macOS | 159 ms | 220 ms | 259 ms |
|  | Windows | 297 ms | 180 ms | 152 ms |
|  | Ubuntu | 152 ms | 139 ms | 130 ms |
| 空闲内存（5 s） | macOS RSS | 128.73 MiB | 133.11 MiB | 134.30 MiB |
|  | Windows Working Set | 111.73 MiB | 112.25 MiB | 108.86 MiB |
|  | Ubuntu RSS | 245.95 MiB | 237.06 MiB | 232.86 MiB |
| 发布二进制体积 | macOS | 47.93 MiB | 47.94 MiB | 47.98 MiB |
|  | Windows | 46.97 MiB | 46.99 MiB | 47.04 MiB |
|  | Ubuntu | 46.38 MiB | 46.38 MiB | 46.38 MiB |
| 打开 100,000 文件：目录加载 | macOS | 301.3 ms | 398.4 ms | 372.3 ms |
|  | Windows | 101.4 ms | 80.4 ms | 78.1 ms |
|  | Ubuntu | 276.7 ms | 277.4 ms | 344.4 ms |
| 打开 100,000 文件：首帧 | macOS | 121–135 ms | 170–197 ms | 179–218 ms |
|  | Windows | 173–197 ms | 149–159 ms | 142–156 ms |
|  | Ubuntu | 147–168 ms | 137–186 ms | 155–163 ms |
| 打开 100,000 文件：内存 | macOS RSS | 401.8 MiB | 403.3 MiB | 403.0 MiB |
|  | Windows Working Set | 212.6 MiB | 212.8 MiB | 213.6 MiB |
|  | Ubuntu RSS | 456.6 MiB | 426.7 MiB | 421.8 MiB |

> macOS 冷启动/打开 10 万目录耗时与 Ubuntu 部分指标在不同轮次间波动较大，属虚拟机噪声（改动未触及启动路径，且每轮数据集为新生成）；README/官网引用建议以内存专项轮（下表）的同轮前后对照为准。

### 3.1 内存专项对照（同一 VM 同一轮，`383395de` → `8b03acd6`）

| 指标 | macOS 前 → 后 | Windows 前 → 后 | Ubuntu 前 → 后 |
| --- | --- | --- | --- |
| 二进制体积 | 50,305,298 → 50,388,818 B（47.98 → 48.05 MiB） | 49,320,960 → 49,381,888 B（47.04 → 47.09 MiB） | 48,627,975 → 48,693,511 B（46.38 → 46.44 MiB） |
| 冷启动到首帧 | 246 → 180 ms | 166 → 148 ms | 132 → 129 ms |
| 空闲内存（5 s） | 140.66 → 139.89 MiB RSS | 118.52 → 111.92 MiB WS | 236.48 → 239.51 MiB RSS |
| 打开 10 万目录：+1s 内存 | 396.08 → **288.20 MiB**（-27.2%） | 215.74 → **153.77 MiB**（-28.7%） | 354.46 → **298.79 MiB**（-15.7%） |
| 打开 10 万目录：+5s 内存 | 414.81 → **290.20 MiB**（-30.0%） | 215.74 → **153.77 MiB**（-28.7%） | 451.64 → **348.52 MiB**（-22.8%） |
| 打开 10 万目录：首帧 | 217 → 171 ms | 177 → 170 ms | 143 → 141 ms |
| 打开 10 万目录：加载耗时 | 364.0 → 281.8 ms | 87.2 → 70.7 ms | 272.4 → 256.8 ms |
| 10 万目录净增内存（+1s 相对空闲） | +255.42 → **+148.31 MiB**（-42%） | +97.22 → **+41.85 MiB**（-57%） | +117.98 → **+59.28 MiB**（-50%） |

> Ubuntu 打开后 +5s 内存高于 +1s（优化前后均如此，后台活动导致），优化后同期仍低 103.1 MiB。

> 本节前后对照的结构化记录见 `raw/memory-comparison-{macos,windows,linux}.csv`。该轮逐次采样 stdout 未保留，CSV 记录的是本节各指标数值（应用级为 3 次中位数、体积为单次构建）及由其计算的差值和变化率，不是逐次原始输出；后续复测应同时留存逐次输出。

---

## 4. Go 微基准与结构体数据（来自优化 PR 记录，macOS arm64 本机）

| 项目 | 优化前 | 优化后 |
| --- | ---: | ---: |
| `BenchmarkListDir100k`（#601 记录） | 227.5 ms，207.2 MB/op，318,069 allocs/op | 191.4 ms，81.6 MB/op，200,065 allocs/op |
| `BenchmarkListDir100k`（#610 记录） | 207.8 ms，81.6 MB/op，200,079 allocs/op | 187.6 ms，61.6 MB/op，100,071 allocs/op |
| `BenchmarkCopy20kFiles`（默认 clone 路径，#602） | 404.7 ms/op | 338.7 ms/op |
| `BenchmarkCopy20kFiles`（禁用 clone 的回退路径，#602） | 4.912 s/op | 1.888 s/op |
| `BenchmarkExtractZip10k`（#600） | 1.05 s/op，约 341 MB/op | 0.44 s/op，约 18.9 MB/op |
| `BenchmarkDelete20kFiles`（#599） | 约 1.69 s/op（os.RemoveAll） | 约 1.16 s/op |
| `provider.Entry` 结构体大小（#620） | 328 B | **184 B**（稀有字段按需分配 `EntryExtras`） |
| 10 万条默认已排序 `applyFilterAndSort`（#615） | 72.0 MB/op，100,006 allocs/op | 0 B/op，0 allocs/op（别名复用 `Entries`） |

---

## 5. 优化记录索引

| PR | Issue | 合并提交 | 摘要 |
| --- | --- | --- | --- |
| #585 | #583 | `d07d1f5b` | ListDir 排序预计算小写名 + 基准守卫 |
| #586 | #582 | `857bc9fd` | ZIP 解压同卷 staging + rename 发布 |
| #587 | #584 | `3c1321b4` | Windows NTFS 回收站快速路径（`$I` + MoveFileEx，异常回退） |
| #588 | #581 | `c266757b` | 复制缓冲区复用、减少元数据调用、macOS clonefile / Windows CopyFileExW / Linux FICLONE+copy_file_range |
| #599 | #597 | `f45ed904` | 永久删除并行化 |
| #600 | #596 | `b5e8fef2` | ZIP 并行解压 |
| #601 | #598 | `f4957837` | 大目录列举内存/Windows 批量枚举快路径 |
| #602 | #595 | `383395de` | 本机复制并行化（有界 worker） |
| #613 | #611 | `7bd4f4d2` | GOGC=75 + memtrim 空闲内存归还 |
| #615 | #609 | `e67db074` | Filtered 别名复用 Entries + 去重排序 |
| #614 | #610 | `95e5fd11` | ListDir 预分配/紧凑暂存/Name 共享 Path 字节 |
| 同期 | #610 | `989f3e07` | 进一步减少 ListDir 峰值内存重复切片与逐字符串分配 |
| #620 | #612 | `8b03acd6` | `provider.Entry` 瘦身至 184 B（`EntryExtras`） |

---

## 6. 可直接引用的数字（README / 官网草稿用）

以下均为 VMPal ARM64 虚拟机（5 vCPU / 16 GB）实测，引用时请保留「虚拟机实测」限定：

- **Windows 11 ARM64**（核心操作用 `383395de`，应用指标用 `8b03acd6`）：复制 20,011 个文件 8.07 s（系统 Copy-Item 10.97 s）；10,000 项 ZIP 解压 15.26 s（Expand-Archive 61.07 s）；20,011 文件文件夹移入回收站 1.1 ms；打开 100,000 文件目录 70.7 ms 加载、+1s 占用 153.8 MiB（Working Set），冷启动首帧 148 ms，空闲 111.9 MiB，发布二进制 47.09 MiB。
- **macOS 26.6.2 ARM64**（核心操作用 `383395de`，应用指标用 `8b03acd6`）：复制 20,011 个文件 0.222 s（APFS 克隆，cp -R 4.18 s）；10,000 项 ZIP 解压 0.486 s（ditto 2.34 s）；打开 100,000 文件目录 281.8 ms 加载、+1s 占用 288.2 MiB RSS，冷启动首帧 180 ms，空闲 139.9 MiB，发布二进制 48.05 MiB。
- **Ubuntu 26.04 ARM64**（核心操作用 `383395de`，应用指标用 `8b03acd6`）：复制 20,011 个文件 0.232 s（cp -a 0.342 s）；10,000 项 ZIP 解压 93 ms（unzip 128 ms）；打开 100,000 文件目录 256.8 ms 加载、+1s 占用 298.8 MiB RSS，冷启动首帧 129 ms，空闲 239.5 MiB，发布二进制 46.44 MiB。
- **大目录内存优化（`383395de` → `8b03acd6`）**：打开 10 万文件目录后 +5s 内存 Windows 215.7 → 153.8 MiB（-28.7%）、macOS 414.8 → 290.2 MiB（-30.0%）、Ubuntu 451.6 → 348.5 MiB（-22.8%）；10 万目录净增内存（+1s 相对空闲）下降 42%–57%，同时加载耗时下降 6%–23%。

---

## 7. 原始数据索引（`raw/`）

| 文件 | 说明 |
| --- | --- |
| `core-engine-0c2da661-{macos,windows,linux}.csv` | 优化前核心基准原始样本（含预热 run 0 与 3 次测量） |
| `core-engine-c266757b-{macos,windows,linux}.csv` | 第一批后核心基准 |
| `core-engine-383395de-{macos,linux}.csv` | 第二批后核心基准 |
| `core-engine-383395de-windows.csv` | 第二批后 Windows 热态复跑（报告采用） |
| `core-engine-383395de-windows-cold-start.csv` | 第二批后 Windows 刚启动首跑（波动样本，保留备查） |
| `native-baseline-{macos,windows,linux}.csv` | 系统原生命令/API 基线原始样本（Linux 文件保留原始记录，其中个别样本误把纳秒时间戳写入 `ms` 列；汇总仅使用有效毫秒样本） |
| `memory-comparison-{macos,windows,linux}.csv` | 内存专项前后对照（`383395de` → `8b03acd6`）结构化记录；逐次采样 stdout 未保留，数值与 3.1 节汇总一致 |
| `app-0c2da661-*`、`app-c266757b-*`、`app-383395de-*` | 各版本应用级指标脚本原始输出（部分版本 macOS 早期输出未单独落盘，汇总表为准） |

## 8. 复测方式

- 应用级冷启动 / 空闲内存 / 二进制体积门禁：`packaging/perf-gate.sh`（见 `docs/perf-gate.md`）；热点守卫：`packaging/perf-hotpaths.sh`。
- 虚拟机：VMPal 的 `Windows虚拟机1`、`Ubuntu虚拟机2`、`macOS虚拟机3`（快照 `arke-bench-base`，账号 `lucas`）。数据集按 1.3 节生成，采样流程按 1.4 节执行。
- 核心文件操作基准由临时 harness 调用 `internal/provider/local` 与 `internal/preview` 的真实入口测得（未入库，避免维护负担）；应用级与 Go 微基准可分别通过 `packaging/perf-gate.sh` 与各包 `go test -bench` 复现。
