# Sonar v1.0 路线图

> 状态：已发布 v1.0.0（2027-01-01 合并 `release/v1.0` → `main` 并通过 Release Gate 发布；2026-12-24 规划定稿；2026-12-25 移除 Compare & Plan UI；2026-12-26 决策 Mount 全量进入 v1.0；2026-12-29 M0–M4 全部合入 `release/v1.0`）
> 范围：v1.0.0 · 主线：**B + A + Mount**（开发者跨机器工作台 + Agent 文件网关 + 系统原生挂载）
> 跟踪：Milestone [M0](https://github.com/11ucas/Sonar/milestone/1) / [M1](https://github.com/11ucas/Sonar/milestone/2) / [M2](https://github.com/11ucas/Sonar/milestone/3) / [M3](https://github.com/11ucas/Sonar/milestone/4) / [M4](https://github.com/11ucas/Sonar/milestone/5) / [M5](https://github.com/11ucas/Sonar/milestone/6)
> 目标发布窗口：原按 Mount 排期保守估计为 2027 年 4 月中旬；M4 已于 2026-12-27 完成三端实机验证并提前进入 M5（[#426](https://github.com/11ucas/Sonar/issues/426)），v1.0.0 已于 2027-01-01 正式发布（[Release v1.0.0](https://github.com/11ucas/Sonar/releases/tag/v1.0.0)）

## 0. 一眼看懂

- **北极星**：一个窗口里浏览、操作你所有机器与云桶上的文件；AI Agent 通过同一个入口安全访问这些文件。
- **主线**：先把接入层（SSH 补强 / SMB / WebDAV / rclone）与操作深度（持久化回滚与时间线 / 底层 compare & apply 引擎 / `$` 命令面板 / 全格式原生预览与编辑）做厚，再用 MCP 网关与可选本地语义搜索放大价值；Mount（S3 / Connect 只读与可写系统原生挂载）全量纳入 v1.0。注：独立「Compare & Plan 界面」与「保存的计划/定时重跑」已于 [#455](https://github.com/11ucas/Sonar/issues/455)（PR `#464`）从 v1.0 移除，仅保留底层差异比较与安全执行引擎供 Sync 与文件操作复用。
- **开发方式**：全部攒到 **v1.0.0**，从 `main` 切出长期集成分支 `release/v1.0`；功能 PR 只合 `release/v1.0`，完成后一次性合回 `main` 发布。
- **约定**：1 Issue = 1 PR = 1 changeset = 1 个 `feat/fix` 分支。
- **规模**：33 个路线图主 Issue（其中 #380、#134、#381 沿用；#392 拆为 #400 / #401 后关闭；#415/#416 经 #455 从 v1.0 移除）+ Mount 拆分出的 11 个子 Issue（M4-01…M4-11 = #507–#517）+ 文档 Issue #506（原路线图文档 #427 已关闭）+ 路线图外并入 v1.0 的全格式原生预览与 UI/性能优化项。
- **关键路径**：`V1-01 → V1-06 → V1-12 → V1-20 → V1-33`（并行 `V1-18 → V1-19 → V1-20`）与 `V1-30 → V1-31 → V1-32 → V1-33`；截至 2027-01-01，M0–M5 全部完成，v1.0.0 已正式发布。

## 1. 定位、原则与不做清单

### 1.1 为什么是 B + A

Sonar 已有能力（本地 + SSH/SFTP + Sonar Connect + 7 家对象存储 + Space + Sync + Dev Mode + 全格式预览编辑 + 插件）已经超出「Beyond Finder」的叙事，本质是一个**跨主机文件控制面**。v1.0 把它讲清楚：

- **B**：开发者/运维的跨机器工作台 —— 有 Linux 服务器、云桶、多台机器的人，一个窗口里像本机一样找、看、改、比、同步。
- **A**：AI Agent 的安全文件网关 —— 同一套 provider / 权限 / 审计，通过 MCP 给 Claude Code、Codex CLI、Cursor、Claude Desktop 使用；A 是 B 的放大器而不是独立产品。
- **Mount**：把 S3 与 Sonar Connect 设备以系统原生文件系统挂载到桌面文件管理器、终端与任意 App 中只读或可写访问，复用同一套 provider、本地缓存与冲突保护。

### 1.2 迭代原则

1. **新产品想法先过三问**：服务于「跨机器/跨云的一个窗口」吗？让用户少装一个工具，还是只更漂亮？会不会破坏「值得信任」（新写路径、后台服务、网络面）？
2. **架构约定**：`compare/apply` 引擎与本地路径无关，任意两个 provider 都能参与；`internal/sync` 只是它的一个触发方（本地 watcher，源仍是本地）。**不泛化 Sync，不做远端↔远端后台同步。**
3. **单一来源**：审计/操作记录 schema 只由 V1-06 定义；V1-12 / V1-14 / V1-24 只消费。
4. **UI 接缝**：会改 `internal/ui/mainwin` 的功能全部排在 V1-04 / V1-05 之后，各自新建文件、只做最小注册改动，合并窗口串行。
5. **哈希可信度分级**：强比较（内容哈希）/ 弱比较（size+mtime）必须显式标注，弱比较不得默认覆盖。
6. **Mount 架构约定（2026-12-26）**：统一 `internal/mountfs`（与 OS 无关的只读/可写 VFS、缓存、冲突与提交） + 每平台薄适配层（Linux go-fuse/v2、Windows WinFsp、macOS 26+ FSKit） + 独立 `sonar-mount` helper；所有写入走本地暂存并在提交时做版本校验，禁止静默覆盖。

### 1.3 不做清单（v1.0）

- 不再增加对象存储厂商预设（现有 7 家够了）；rclone 导入只映射已实现后端。
- 不再做预览格式的微观打磨、不再加 UI 动效条目（液态玻璃这一轮已足够）。
- Android 保持共享端定位，不扩张功能；不做 iOS 原生重做。
- 不自研模型、模型权重不进二进制（语义搜索接 Ollama/兼容 API，可关闭）。
- 不做远端↔远端连续后台同步；同时经 [#455](https://github.com/11ucas/Sonar/issues/455)（PR `#464`）决策，v1.0 不提供独立「Compare & Plan 界面」与「保存的计划 + 定时重跑」，仅保留底层 `compare/apply` 引擎供 Sync 与文件操作复用。
- 不做 Daemon / Connect 的远程命令执行（`$` 面板 v1 只覆盖本机 + SSH）。
- Mount 仅支持桌面三端（macOS 26+ / Windows 10/11 / Linux FUSE3）；Android / iOS 不提供，macOS 13–15 不提供 Mount 功能。
- Windows Mount 不内置或静默安装 WinFsp 驱动：默认关闭开关，由用户在设置中开启并引导安装官方 WinFsp；关闭开关只卸载 Sonar 挂载，不卸载系统 WinFsp。
- S3 挂载不做非原子重命名/移动，v1.0 以明确 ENOTSUP 返回，不静默降级。
- **1 Issue = 1 PR**；需要多个 PR 的任务先拆 Issue。

## 2. 集成分支、CI 与发布约定

> 前提：先完成 V1-01（[#397](https://github.com/11ucas/Sonar/issues/397)），它是切分支前唯一直接进 `main` 的工具链 PR。

1. **建分支**：V1-01 合入 `main` 后，从 `main` 切出 `release/v1.0`；把仓库变量 `RELEASE_BASE` 设为 `release/v1.0`；为 `release/v1.0` 加保护规则（要求 `pr-gate`）。
2. **开发流**：功能/修复分支从最新 `release/v1.0` 切出（`feat/<slug>-YYYY-MM-DD` / `fix/<slug>-YYYY-MM-DD`），PR 目标为 `release/v1.0`；正文用 `Refs #N`（v1 期不用 `Closes`），Issue 保持打开直到 1.0 发布后统一关闭。
3. **changeset**：每个分支新增一个 `.changesets/<slug>.md`，`issue:` 指向仍打开的 Issue；所有 changeset 随 v1 累积，1.0 发布时自动汇总成更新日志。
4. **同步 main**：`main` 继续日常 0.4.x 小版本发布（v1 分支上的合并不触发每日发版）。每周把 `main` 合回 `release/v1.0`，减少最后一次性冲突；`VERSION` 在开发期不动，避免每周合并冲突。
5. **版本号**：`VERSION` 保持现状直到 V1-33 发布前改为 `1.0.0`（`next-version.sh main` 会返回 1.0.0）；期间 alpha 包显示为 `0.4.x-alpha.*`。
6. **发布**：V1-33 完成清理（`RELEASE_BASE` 恢复 main、临时保护/说明撤掉）→ 合并 `release/v1.0 → main` PR → Release PR / Release Gate（全量单测 + 多系统核心 E2E + Pre-version）→ 发布 `v1.0.0`。
7. **每日发版**：`release-pr.yml` / `release.yml` 只监听 `main`，v1 分支合并不触发发版。

## 3. 在途分支盘点

| 分支 | 状态 | 归属 |
|---|---|---|
| `origin/feat/mcp-file-gateway-2026-12-24` | 已落地：V1-06（PR `#432`）与 M3 MCP/语义搜索（PR `#465` 及设置页迭代 `#467`/`#471`/`#475`）已合入 `release/v1.0` | [#381](https://github.com/11ucas/Sonar/issues/381)（V1-24，已关闭） |
| `origin/feat/ssh-config-proxyjump-2026-12-24` | 已落地：PR `#433` 已合入 `release/v1.0` | [#380](https://github.com/11ucas/Sonar/issues/380)（V1-16） |
| `feat/workspace-2026-12-13` | 已被 PR `#440` + `#454`（均合入 `release/v1.0`）完全替代，旧 PR `#137` 清理关闭 | [#134](https://github.com/11ucas/Sonar/issues/134)（V1-17） |
| `#392`（已关闭） | 原 mainwin Step 3 拆分清单 | 拆为 [#400](https://github.com/11ucas/Sonar/issues/400)（V1-04，PR `#439`）与 [#401](https://github.com/11ucas/Sonar/issues/401)（V1-05，PR `#438`），均已合入 |
| 其余旧 UI PR / Issue（#357、#200、#177、#166、#153、#130、#61 等） | 不纳入 v1.0 主线 | 维持现状，勿混入 v1 范围 |

## 4. 里程碑与 Issue

### M0 · 集成基建与地基（Sprint 0–2）

> 出口：工具链就绪、性能门禁生效、mainwin 行为基线与拆分完成、共享 policy/audit/操作记录 schema 定稿。

| ID | Issue | 级别 | 规模 | 依赖 | 排期 |
|---|---|---|---|---|---|
| V1-01 | [#397](https://github.com/11ucas/Sonar/issues/397) 集成分支工具链适配：可配置 PR base、CI/changeset 基线并建立 release/v1.0 | P0 | M | — | Sprint 0 |
| V1-02 | [#398](https://github.com/11ucas/Sonar/issues/398) 性能回归门禁：冷启动 / 空闲内存 / 二进制体积进 CI | P1 | M | V1-01 | Sprint 1 |
| V1-03 | [#399](https://github.com/11ucas/Sonar/issues/399) mainwin 行为基线与接缝梳理（拆分前） | P1 | M | V1-01 | Sprint 1 |
| V1-04 | [#400](https://github.com/11ucas/Sonar/issues/400) mainwin 拆分 Step 3A：设置页 / 对话框 / 菜单（替代 #392） | P1 | L | V1-03 | Sprint 2 |
| V1-05 | [#401](https://github.com/11ucas/Sonar/issues/401) mainwin 拆分 Step 3B：标签页 / 分屏 / 预览 / 传输（替代 #392） | P1 | L | V1-03 | Sprint 2 |
| V1-06 | [#402](https://github.com/11ucas/Sonar/issues/402) 共享 policy + 审计/操作记录存储（从 MCP 分支提取） | P1 | M | V1-01 | Sprint 1 |
| V1-DOC | [#427](https://github.com/11ucas/Sonar/issues/427) 新增 v1.0 路线图与集成分支工作约定文档 | P1 | S | — | 文档 |

### M1 · Remote Power（Sprint 1–4）

> 出口：接入层补齐（SSH 补强、SMB/WebDAV、rclone），操作可托付（传输加固、回滚、时间线），`$` 命令面板可用；工作区为 P2 可顺延。

| ID | Issue | 级别 | 规模 | 依赖 | 排期 |
|---|---|---|---|---|---|
| V1-16 | [#380](https://github.com/11ucas/Sonar/issues/380) SSH 专业可用性补强：ssh config 导入、ProxyJump、加密私钥口令与密码入钥匙串 | P1 | M | V1-01 | Sprint 1 |
| V1-07 | [#403](https://github.com/11ucas/Sonar/issues/403) 统一网络主机模型与凭据：SFTP / SMB / WebDAV | P0 | M | V1-16, V1-01 | Sprint 1–2 |
| V1-08 | [#404](https://github.com/11ucas/Sonar/issues/404) 新增 SMB Provider（纯 Go，CGO_ENABLED=0） | P0 | L | V1-07 | Sprint 2 |
| V1-09 | [#405](https://github.com/11ucas/Sonar/issues/405) 新增 WebDAV Provider | P1 | M | V1-07 | Sprint 2 |
| V1-10 | [#406](https://github.com/11ucas/Sonar/issues/406) 导入 rclone.conf 为设备配置 | P1 | S | V1-08, V1-09 | Sprint 3 |
| V1-11 | [#407](https://github.com/11ucas/Sonar/issues/407) 传输加固：带宽限制、校验和与队列历史 | P1 | M | V1-01 | Sprint 2 |
| V1-12 | [#408](https://github.com/11ucas/Sonar/issues/408) 操作日志与回滚引擎（持久化，跨会话） | P1 | M | V1-06, V1-11 | Sprint 3 |
| V1-13 | [#409](https://github.com/11ucas/Sonar/issues/409) 操作时间线 UI 与跨会话撤销入口 | P1 | M | V1-12, V1-04, V1-05 | Sprint 4 |
| V1-14 | [#410](https://github.com/11ucas/Sonar/issues/410) Provider Exec 能力与安全门（本机 + SSH） | P1 | M | V1-06 | Sprint 3 |
| V1-15 | [#411](https://github.com/11ucas/Sonar/issues/411) `$` 命令面板：Quick Jump 命令模式 + 只读输出 Tab + 工具箱 | P1 | M | V1-14 | Sprint 4 |
| V1-17 | [#134](https://github.com/11ucas/Sonar/issues/134) 新增工作区：跨主机文件集合的虚拟目录统一管理 | P2 | L | V1-04, V1-05 | Sprint 5 |

### M2 · Compare & Apply 引擎（已合入 `release/v1.0`；UI 与保存计划经 #455 移除）

> 出口：任意两个 provider 具备统一哈希置信度、递归对比与两阶段安全执行引擎，Sync 复用同一引擎且可联动回滚。
> **范围变更（2026-12-25）**：经 [#455](https://github.com/11ucas/Sonar/issues/455)（PR `#464`）决定，移除 `V1-21`（Compare & Plan UI）与 `V1-22`（保存的计划与定时重跑），v1.0 仅保留底层 `compare/apply` 引擎服务于 Sync 与文件操作。

| ID | Issue | 级别 | 规模 | 依赖 | 状态 |
|---|---|---|---|---|---|
| V1-18 | [#412](https://github.com/11ucas/Sonar/issues/412) Hash 能力补齐与置信度语义（本地 / S3 / SSH / Connect） | P1 | M | V1-01 | 已合入 `release/v1.0`（PR `#430`） |
| V1-19 | [#413](https://github.com/11ucas/Sonar/issues/413) Compare 引擎深模块（任意两个 provider） | P1 | L | V1-18 | 已合入 `release/v1.0`（PR `#447`） |
| V1-20 | [#414](https://github.com/11ucas/Sonar/issues/414) Apply 引擎：plan→apply 两阶段、校验、重试与回滚联动 | P1 | L | V1-19, V1-11, V1-12 | 已合入 `release/v1.0`（PR `#448`） |
| V1-21 | [#415](https://github.com/11ucas/Sonar/issues/415) Compare & Plan UI：双端对比、置信度提示与计划执行 | — | L | V1-20, V1-04, V1-05 | **已于 [#455](https://github.com/11ucas/Sonar/issues/455)（PR `#464`）从 v1.0 移除** |
| V1-22 | [#416](https://github.com/11ucas/Sonar/issues/416) 保存的计划与定时重跑 | — | M | V1-21 | **已于 [#455](https://github.com/11ucas/Sonar/issues/455)（PR `#464`）从 v1.0 移除** |
| V1-23 | [#417](https://github.com/11ucas/Sonar/issues/417) Sync 改为复用 compare/apply 引擎（行为不变） | P2 | M | V1-20 | 已合入 `release/v1.0`（PR `#450`） |

### M3 · Agent（已合入 `release/v1.0`；V1-29 保持 post-1.0）

> 出口：MCP 网关 GA（#381 落地）+ 审计看板/官网 + 可选本地语义搜索（#418–#421，均已通过 PR `#465` 等合入 `release/v1.0` 并关闭）；应用内 Agent 侧栏（#422）维持 P3 排在 1.0 之后。

| ID | Issue | 级别 | 规模 | 依赖 | 排期 |
|---|---|---|---|---|---|
| V1-24 | [#381](https://github.com/11ucas/Sonar/issues/381) 新增全设备安全文件网关（`sonar mcp`）MVP v1 | P1 | L | V1-06, V1-12, V1-04, V1-05 | Sprint 7 |
| V1-25 | [#418](https://github.com/11ucas/Sonar/issues/418) MCP 审计看板与权限可视（设置页） | P2 | M | V1-24 | Sprint 7 |
| V1-26 | [#419](https://github.com/11ucas/Sonar/issues/419) 官网 /mcp 落地页与 README/文档更新 | P2 | S | V1-24 | Sprint 7 |
| V1-27 | [#420](https://github.com/11ucas/Sonar/issues/420) 本地语义搜索索引（embedding 可关闭、增量、无内置模型） | P2 | L | V1-01 | Sprint 8 |
| V1-28 | [#421](https://github.com/11ucas/Sonar/issues/421) 语义搜索接入全局搜索：? 混合排序与片段展示 | P2 | M | V1-27 | Sprint 8 |
| V1-29 | [#422](https://github.com/11ucas/Sonar/issues/422) 应用内 Agent 侧栏与暂存区打通（P3，可后置） | P3 | L | V1-24, V1-27 | 1.0 后 |

### M4 · Mount（Sprint 9+；2026-12-26 决策：全量进入 v1.0，不可顺延）

> 出口：先以 V1-30 Spike 完成 go/no-go；通过后完成三端只读 MVP（V1-31）与可写 + 缓存 + 冲突策略（V1-32），全部满足 Kill Criteria 并通过三端 Alpha 验收。
>
> 平台决策（2026-12-26）：
> - **macOS 仅支持 macOS 26+**：FSKit 原生文件系统扩展（App Extension）+ Go helper IPC；macOS 13–15 不提供 Mount。
> - **Windows**：设置 → 挂载新增默认关闭的用户主开关；开启时检测 WinFsp，弹窗说明并引导用户安装官方 WinFsp（经 UAC，不静默安装），完成后自动重新检测；关闭主开关卸载所有 Sonar 挂载但不卸载系统 WinFsp。
> - **Linux**：纯 Go go-fuse/v2 + FUSE3，`CGO_ENABLED=0`，普通用户可挂载/卸载。
> - **写入模型**：copy-on-write 本地暂存，`fsync` / `flush` / 关闭 / 重命名 / 卸载前提交；Connect 用 `WriteFile(expectedModTime)`，S3 优先 ETag 条件写（不支持条件写的兼容端点做 HEAD 预检）；冲突显式错误、绝不静默覆盖；S3 非原子重命名/移动返回 ENOTSUP。

| ID | Issue | 级别 | 规模 | 依赖 | 排期 |
|---|---|---|---|---|---|
| V1-30 | [#423](https://github.com/11ucas/Sonar/issues/423) Mount 技术选型 spike 与 go/no-go 结论 | P1 | S | V1-01 | Phase 0：2026-12-28–2027-01-08 |
| V1-31 | [#424](https://github.com/11ucas/Sonar/issues/424) Mount 只读 MVP（S3 / Connect） | P1 | XL | V1-30（结论为 go） | Phase 1–3：2027-01-11–02-19 |
| V1-32 | [#425](https://github.com/11ucas/Sonar/issues/425) Mount 可写 + 缓存 + 冲突策略 | P1 | XL | V1-31 | Phase 4–5：2027-02-15–03-26 |

#### M4 子 Issue 拆分（1 Issue = 1 PR）

V1-31 只读 MVP（父 Issue [#424](https://github.com/11ucas/Sonar/issues/424)）：

| ID | Issue | 内容 | 依赖 |
|---|---|---|---|
| M4-01 | [#507](https://github.com/11ucas/Sonar/issues/507) | Mount 只读 VFS 核心（`internal/mountfs`） | V1-30 |
| M4-02 | [#508](https://github.com/11ucas/Sonar/issues/508) | Mount helper 与 CLI（mount / unmount / list / doctor） | M4-01 |
| M4-03 | [#509](https://github.com/11ucas/Sonar/issues/509) | Linux FUSE 只读适配（go-fuse v2） | M4-01, M4-02 |
| M4-04 | [#510](https://github.com/11ucas/Sonar/issues/510) | Windows WinFsp 只读适配与分发 | M4-01, M4-02 |
| M4-05 | [#511](https://github.com/11ucas/Sonar/issues/511) | macOS 26 FSKit 只读扩展、IPC 与签名公证 | M4-01, M4-02 |
| M4-06 | [#512](https://github.com/11ucas/Sonar/issues/512) | 设置页「挂载」：主开关、平台依赖检测与 Windows 引导安装 WinFsp | V1-30 |
| M4-07 | [#513](https://github.com/11ucas/Sonar/issues/513) | Mount 只读 E2E、性能基线、文档与三端 Alpha 验收 | M4-03…M4-06 |

V1-32 可写 + 缓存 + 冲突策略（父 Issue [#425](https://github.com/11ucas/Sonar/issues/425)）：

| ID | Issue | 内容 | 依赖 |
|---|---|---|---|
| M4-08 | [#514](https://github.com/11ucas/Sonar/issues/514) | Mount 可写适配层：S3 / Connect 写入与冲突前置条件 | V1-31, M4-01 |
| M4-09 | [#515](https://github.com/11ucas/Sonar/issues/515) | Mount 本地暂存缓存、缓存一致性与崩溃恢复 | M4-01, M4-08 |
| M4-10 | [#516](https://github.com/11ucas/Sonar/issues/516) | 三端可写挂载操作与错误映射（FUSE / WinFsp / FSKit） | M4-03…M4-05, M4-08, M4-09 |
| M4-11 | [#517](https://github.com/11ucas/Sonar/issues/517) | Mount 可写 E2E、冲突/断线/崩溃与配额验证 | M4-10 |

#### M4 排期与门禁（2026-12-26 更新）

| 阶段 | 日期 | 内容 | 门禁 |
|---|---|---|---|
| Phase 0 · V1-30 Spike | 2026-12-28–2027-01-08 | 三端可行性验证（Linux go-fuse、Windows WinFsp + 设置开关原型、macOS 26 FSKit 扩展/IPC/签名公证）；产出 `docs/mount-spike.md` | G0 go/no-go |
| Phase 1 · 只读核心 + Linux + S3/Connect | 2027-01-11–01-29 | `internal/mountfs`、缓存/范围读、helper/CLI、Linux go-fuse、设置页骨架与检测接口 | G1 Linux `ls`/`cat`/`dd`/校验和通过 |
| Phase 2 · 三端只读适配与打包 | 2027-01-18–02-12 | Windows WinFsp helper + 设置开关/引导安装；macOS 26 FSKit `.appex` + IPC + 签名公证 | G2 三端只读演示 |
| Phase 3 · 只读加固与 Alpha | 2027-02-08–02-19 | 只读 E2E、断线重连、性能/soak、文档、VMPal 复验 | G3 只读 Kill Criteria 通过 |
| Phase 4 · V1-32 可写/缓存/冲突 | 2027-02-15–03-19 | 暂存写入/提交、冲突检测、缓存失效、S3/Connect 写入适配、三端写操作、崩溃/配额/恢复 | G4 冲突不静默覆盖、写入 E2E 通过 |
| Phase 5 · 可写加固与全量 Alpha | 2027-03-15–03-26（实际 2026-12-27 完成） | 并发写、断线重试、60m soak（637,302 ops，按用户决定替代完整 24h）、外部 App 编辑/重命名、文档、三端实机与 Alpha 复验 | G5 可写 Kill Criteria 通过（完整 24h soak 未执行，详见 `docs/mount-spike.md`） |

### M5 · v1.0.0 发布

| ID | Issue | 级别 | 规模 | 依赖 | 状态 |
|---|---|---|---|---|---|
| V1-33 | [#426](https://github.com/11ucas/Sonar/issues/426) v1.0.0 发布准备与收尾：VERSION 1.0.0、文档官网、release/v1.0 → main | P0 | M | 全部 P0/P1（含 Mount V1-30–V1-32 与 M4-01…M4-11；不含 #455 移除的 #415/#416） | 已完成（v1.0.0 已于 2027-01-01 发布） |

## 5. 依赖图

```text
V1-01（#397 合 main，切 release/v1.0）
 ├─ V1-02（#398 性能门禁）
 ├─ V1-03（#399 基线）─┬─ V1-04（#400 拆分A）─┐
 │                     └─ V1-05（#401 拆分B）─┴────►（mainwin UI 接缝就绪）
 ├─ V1-16（#380 SSH）─► V1-07（#403 主机模型）─┬─► V1-08（#404 SMB）──┐
 │                                              └─► V1-09（#405 WebDAV）┴─► V1-10（#406 rclone）
 ├─ V1-06（#402 policy/audit/操作存储）─┬─► V1-14（#410 Exec 门）─► V1-15（#411 $ 面板）
 │                                        ├─► V1-12（#408 回滚引擎）─► V1-13（#409 时间线 UI，← 拆分）
 │                                        └─► V1-24（#381 MCP GA，← V1-12、拆分）─┬─► V1-25（#418 看板）
 │                                                                                     └─► V1-26（#419 官网）
 ├─ V1-11（#407 传输加固）───► V1-12；V1-11 ─► V1-20
 ├─ V1-18（#412 Hash）─► V1-19（#413 Compare）─► V1-20（#414 Apply，← V1-11、V1-12）
 │                                               ├─► V1-21（#415 Plan UI，#455 已移除）─► V1-22（#416 保存计划，#455 已移除）
 │                                               └─► V1-23（#417 Sync 重构）
 ├─ V1-27（#420 语义索引）─► V1-28（#421 语义接入）
 ├─ V1-27 ─► V1-29（#422 Agent 侧栏，← V1-24）
 ├─ V1-30（#423 Mount spike）─► V1-31（#424 只读 MVP：M4-01…M4-07）─► V1-32（#425 可写+缓存+冲突：M4-08…M4-11）
 │      └─► M4-01 → M4-02 → M4-03 / M4-04 / M4-05 / M4-06 → M4-07
 │             └─► M4-08 → M4-09 → M4-10 → M4-11
 └─ 所有 P0/P1（含 V1-30–V1-32）………─► V1-33（#426 发布）
```

依赖关系同时写入了各 Issue 的 GitHub 原生 blocked-by 关系。

## 6. 关键路径、并行与范围控制

### 6.1 关键路径

```text
V1-01 → V1-06 → V1-12 → V1-20 → V1-33
          └─► V1-14 → V1-15
同时并行汇入关键路径：V1-18 → V1-19 → V1-20
2026-12-26 起发布关键路径新增：V1-30 → V1-31 → V1-32 → V1-33
```

**当前状态（2027-01-01）**：上述关键路径中的 M0–M4（含 V1-12、V1-19/V1-20、V1-24 MCP GA 与 V1-30–V1-32 Mount 全量）均已合入 `release/v1.0` 并随 v1.0.0 发布；V1-21/V1-22 已于 `#455` 移除；**V1-33（`#426`）发布收尾已完成**。

### 6.2 并行轨道

- 轨道 A（集成）：V1-01 → V1-02 / V1-03 / V1-06（均已合入）。
- 轨道 B（接入层）：V1-16 → V1-07 → V1-08 / V1-09 → V1-10（均已合入）。
- 轨道 C（Compare/Apply）：V1-18 → V1-19 → V1-20 → V1-23（均已合入；V1-21 / V1-22 已于 `#455` 移除）。
- 轨道 D（信任/操作）：V1-11 → V1-12 → V1-13；V1-14 → V1-15（均已合入）。
- 轨道 E（Agent）：V1-24 → V1-25 / V1-26；V1-27 → V1-28（均已合入）；V1-29（P3，排在 1.0 之后）。
- 轨道 F（Mount）：V1-30 → V1-31（M4-01…M4-07）→ V1-32（M4-08…M4-11）（均已合入并完成三端实机验证）。

### 6.3 范围控制与最终交付边界（2026-12-29 审计对齐）

Mount 全量（V1-30 / V1-31 / V1-32 及 M4-01…M4-11）及原 P2 项中的 V1-17 工作区、V1-23 Sync 重构、V1-25/V1-26 MCP 看板与官网、V1-27/V1-28 本地语义搜索均已合入 `release/v1.0`；仅 V1-21/V1-22（Compare & Plan UI 与保存计划）经 `#455` 主动从 v1.0 移除，V1-29（应用内 Agent 侧栏，P3）维持 1.0 之后。

**Mount Kill Criteria**（V1-30 写入 `docs/mount-spike.md`，后续阶段复核）：

- **安装与权限**：macOS 26+ FSKit 扩展启用 ≤2 步且无重启 / Recovery / kext；Windows 默认关闭，用户主动开启后引导安装官方 WinFsp 最多一次 UAC、无需重启、安装后自动检测成功；Linux 仅需系统 fuse3 且无需 root。任一平台不满足则在 G0 / G2 / G3 评估排除该平台；三端多数不满足则 Mount 整体 no-go 并上报。
- **性能**：顺序读吞吐 ≥ 直连 provider 的 80%；Connect 局域网 256 MiB 文件 ≥ 50 MiB/s；Stat 缓存命中 p95 < 2 ms、冷 Stat p95 < 1 s；1,000 条目目录冷列举 p95 < 2 s；发起挂载到可读 < 5 s；空闲内存 ≤ 128 MiB/挂载；空闲 CPU < 1%。
- **稳定性与可写**：断线/离线返回明确错误且在超时内结束，不永久 hang；100 次 mount/unmount 无残留挂载；24h soak 无崩溃/系统级卡死（2026-12-27 按用户决定以 60m soak × 4 workers、637,302 ops 替代完整 24h 并通过，完整 24h 可按需单跑，详见 `docs/mount-spike.md`）；写入冲突绝不静默覆盖；截断/追加/随机写最终内容校验一致；S3 上传失败无半成品对象；崩溃残留可识别清理/恢复；暂存超配额返回明确 `ENOSPC`。

### 6.4 级别定义

- **P0**：阻塞 v1.0 发布。
- **P1**：v1.0 核心，正常不进顺延名单。
- **P2**：v1.0 应做，可顺延到 1.1 而不阻塞 1.0。
- **P3**：明确排在 1.0 之后。

## 7. 变更记录

- **2026-12-24**：路线讨论定稿（Plan）：确定 B + A 主线、三阶段方向与「比较/执行引擎与本地路径无关」原则；删除“泛化 Sync 源”债务；把远端↔远端连续同步移出 v1。
- **2026-12-25**：建立 Milestones M0–M5、标签 `v1.0` / `P0–P3` 与 Issue：#397–#426、#427；沿用 #380（V1-16）、#134（V1-17）、#381（V1-24）；#392 拆为 #400 / #401 后关闭；写入本文档。
- **2026-12-26**：Mount 全量纳入 v1.0（#423 / #424 / #425 从 P2/P3 提升为 P1）；确定 macOS 仅支持 26+ FSKit、Windows 设置默认关闭用户开关 + 引导安装官方 WinFsp、Linux go-fuse/v2 + FUSE3；补充写入暂存/缓存一致性/冲突策略与 Kill Criteria；拆分 M4 子 Issue #507–#517（父 Issue #424 / #425），路线图更新 Issue #506；v1.0.0 目标发布窗口顺延到 2027 年 4 月中旬。
- **2026-12-29**：v1.0.0 发布前审计对齐（Refs `#426`）：记录 [#455](https://github.com/11ucas/Sonar/issues/455)（PR `#464`）已移除 Compare & Plan UI（`#415`）与保存计划（`#416`）仅保留底层引擎；同步 M0–M4 全部实现及路线图外全格式原生预览（Code/JSON、Markdown、图片预览与编辑、视频、音频、PDF、CSV/TSV、Excel、Word）、侧边栏位置与设备整合、底部暂存区、设置内容区与操作历史重做、矢量图标与性能优化均已合入 `release/v1.0`；明确记录 Mount 验收中 60m soak（637,302 ops）按用户决定替代完整 24h soak 的现状，并清理 `.changesets/` 矛盾/重复/内部条目。
- **2027-01-01**：v1.0.0 正式发布：`VERSION` 设为 `1.0.0`，清理 `RELEASE_BASE` 变量与 `release/v1.0` 临时保护规则，合并 `release/v1.0` → `main`（PR `#625`），Release Gate（全量单测 + 多系统核心 E2E + Pre-version `v1.0.0-rc.74780d8`）ALL PASS 后发布正式版 [v1.0.0](https://github.com/11ucas/Sonar/releases/tag/v1.0.0)。
