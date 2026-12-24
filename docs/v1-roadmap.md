# Sonar v1.0 路线图

> 状态：规划定稿（2026-12-24 讨论，2026-12-25 建 Milestone 与 Issue）
> 范围：v1.0.0 · 主线：**B + A**（开发者跨机器工作台 + Agent 文件网关）
> 跟踪：Milestone [M0](https://github.com/11ucas/Sonar/milestone/1) / [M1](https://github.com/11ucas/Sonar/milestone/2) / [M2](https://github.com/11ucas/Sonar/milestone/3) / [M3](https://github.com/11ucas/Sonar/milestone/4) / [M4](https://github.com/11ucas/Sonar/milestone/5) / [M5](https://github.com/11ucas/Sonar/milestone/6)

## 0. 一眼看懂

- **北极星**：一个窗口里浏览、操作你所有机器与云桶上的文件；AI Agent 通过同一个入口安全访问这些文件。
- **主线**：先把接入层（SSH 补强 / SMB / WebDAV / rclone）与操作深度（回滚 / 对比计划 / `$` 命令面板）做厚，再用 MCP 网关与 Agent 放大价值，Mount 作为 1.0 之后的期权。
- **开发方式**：全部攒到 **v1.0.0**，从 `main` 切出长期集成分支 `release/v1.0`；功能 PR 只合 `release/v1.0`，完成后一次性合回 `main` 发布。
- **约定**：1 Issue = 1 PR = 1 changeset = 1 个 `feat/fix` 分支。
- **规模**：33 个实施 Issue（其中 #380、#134、#381 沿用；#392 拆为 #400 / #401 后关闭）+ 本文档 Issue [#427](https://github.com/11ucas/Sonar/issues/427)。
- **关键路径**：`V1-01 → V1-06 → V1-12 → V1-20 → V1-21 → V1-33`，同时 `V1-18 → V1-19 → V1-20` 并行汇入。

## 1. 定位、原则与不做清单

### 1.1 为什么是 B + A

Sonar 已有能力（本地 + SSH/SFTP + Sonar Connect + 7 家对象存储 + Space + Sync + Dev Mode + 全格式预览编辑 + 插件）已经超出「Beyond Finder」的叙事，本质是一个**跨主机文件控制面**。v1.0 把它讲清楚：

- **B**：开发者/运维的跨机器工作台 —— 有 Linux 服务器、云桶、多台机器的人，一个窗口里像本机一样找、看、改、比、同步。
- **A**：AI Agent 的安全文件网关 —— 同一套 provider / 权限 / 审计，通过 MCP 给 Claude Code、Codex CLI、Cursor、Claude Desktop 使用；A 是 B 的放大器而不是独立产品。

### 1.2 迭代原则

1. **新产品想法先过三问**：服务于「跨机器/跨云的一个窗口」吗？让用户少装一个工具，还是只更漂亮？会不会破坏「值得信任」（新写路径、后台服务、网络面）？
2. **架构约定**：`compare/apply` 引擎与本地路径无关，任意两个 provider 都能参与；`internal/sync` 只是它的一个触发方（本地 watcher，源仍是本地）。**不泛化 Sync，不做远端↔远端后台同步。**
3. **单一来源**：审计/操作记录 schema 只由 V1-06 定义；V1-12 / V1-14 / V1-24 只消费。
4. **UI 接缝**：会改 `internal/ui/mainwin` 的功能全部排在 V1-04 / V1-05 之后，各自新建文件、只做最小注册改动，合并窗口串行。
5. **哈希可信度分级**：强比较（内容哈希）/ 弱比较（size+mtime）必须显式标注，弱比较不得默认覆盖。

### 1.3 不做清单（v1.0）

- 不再增加对象存储厂商预设（现有 7 家够了）；rclone 导入只映射已实现后端。
- 不再做预览格式的微观打磨、不再加 UI 动效条目（液态玻璃这一轮已足够）。
- Android 保持共享端定位，不扩张功能；不做 iOS 原生重做。
- 不自研模型、模型权重不进二进制（语义搜索接 Ollama/兼容 API，可关闭）。
- 不做远端↔远端连续后台同步（「服务器→云桶」用「保存的计划 + 定时重跑」承接）。
- 不做 Daemon / Connect 的远程命令执行（`$` 面板 v1 只覆盖本机 + SSH）。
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
| `origin/feat/mcp-file-gateway-2026-12-24` | 13 commits、47 文件、约 +13.7k 行；含 changeset 与 `tests/e2e/mcp_gateway_e2e_test.go`；PR #390 已关闭未合并 | [#381](https://github.com/11ucas/Sonar/issues/381)（V1-24）；先抽 V1-06 的 policy / audit 基础 |
| `origin/feat/ssh-config-proxyjump-2026-12-24` | 2 commits；#380 实现 | [#380](https://github.com/11ucas/Sonar/issues/380)（V1-16），优先 rebase 合入 |
| `feat/workspace-2026-12-13` | PR #137 仍 open | [#134](https://github.com/11ucas/Sonar/issues/134)（V1-17，P2 可顺延） |
| `#392`（已关闭） | 原 mainwin Step 3 拆分清单 | 拆为 [#400](https://github.com/11ucas/Sonar/issues/400)（V1-04）与 [#401](https://github.com/11ucas/Sonar/issues/401)（V1-05） |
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

### M2 · Compare & Plan（Sprint 3–6）

> 出口：任意两个 provider 可对比并执行「审阅过的计划」，弱比较有显式提示，执行可验证可回滚，计划可保存与定时重跑。**1.0 核心价值所在。**

| ID | Issue | 级别 | 规模 | 依赖 | 排期 |
|---|---|---|---|---|---|
| V1-18 | [#412](https://github.com/11ucas/Sonar/issues/412) Hash 能力补齐与置信度语义（本地 / S3 / SSH / Connect） | P1 | M | V1-01 | Sprint 1 |
| V1-19 | [#413](https://github.com/11ucas/Sonar/issues/413) Compare 引擎深模块（任意两个 provider） | P1 | L | V1-18 | Sprint 3 |
| V1-20 | [#414](https://github.com/11ucas/Sonar/issues/414) Apply 引擎：plan→apply 两阶段、校验、重试与回滚联动 | P1 | L | V1-19, V1-11, V1-12 | Sprint 4 |
| V1-21 | [#415](https://github.com/11ucas/Sonar/issues/415) Compare & Plan UI：双端对比、置信度提示与计划执行 | P1 | L | V1-20, V1-04, V1-05 | Sprint 4–5 |
| V1-22 | [#416](https://github.com/11ucas/Sonar/issues/416) 保存的计划与定时重跑 | P2 | M | V1-21 | Sprint 6 |
| V1-23 | [#417](https://github.com/11ucas/Sonar/issues/417) Sync 改为复用 compare/apply 引擎（行为不变） | P2 | M | V1-20 | Sprint 5 |

### M3 · Agent（Sprint 7–8）

> 出口：MCP 网关 GA（#381 落地）+ 审计看板/官网；语义搜索与 Agent 侧栏为 P2/P3，可顺延。

| ID | Issue | 级别 | 规模 | 依赖 | 排期 |
|---|---|---|---|---|---|
| V1-24 | [#381](https://github.com/11ucas/Sonar/issues/381) 新增全设备安全文件网关（`sonar mcp`）MVP v1 | P1 | L | V1-06, V1-12, V1-04, V1-05 | Sprint 7 |
| V1-25 | [#418](https://github.com/11ucas/Sonar/issues/418) MCP 审计看板与权限可视（设置页） | P2 | M | V1-24 | Sprint 7 |
| V1-26 | [#419](https://github.com/11ucas/Sonar/issues/419) 官网 /mcp 落地页与 README/文档更新 | P2 | S | V1-24 | Sprint 7 |
| V1-27 | [#420](https://github.com/11ucas/Sonar/issues/420) 本地语义搜索索引（embedding 可关闭、增量、无内置模型） | P2 | L | V1-01 | Sprint 8 |
| V1-28 | [#421](https://github.com/11ucas/Sonar/issues/421) 语义搜索接入全局搜索：? 混合排序与片段展示 | P2 | M | V1-27 | Sprint 8 |
| V1-29 | [#422](https://github.com/11ucas/Sonar/issues/422) 应用内 Agent 侧栏与 Sonar Space 打通（P3，可后置） | P3 | L | V1-24, V1-27 | 1.0 后 |

### M4 · Mount（Sprint 9+，全部可顺延）

> 出口：先做技术选型 go/no-go，再只读 MVP；不达标即止损。

| ID | Issue | 级别 | 规模 | 依赖 | 排期 |
|---|---|---|---|---|---|
| V1-30 | [#423](https://github.com/11ucas/Sonar/issues/423) Mount 技术选型 spike 与 go/no-go 结论 | P2 | S | V1-01 | Sprint 9 |
| V1-31 | [#424](https://github.com/11ucas/Sonar/issues/424) Mount 只读 MVP（S3 / Connect） | P2 | XL | V1-30（结论为 go） | Sprint 9+ |
| V1-32 | [#425](https://github.com/11ucas/Sonar/issues/425) Mount 可写 + 缓存 + 冲突策略（P3） | P3 | XL | V1-31 | 1.0 后 |

### M5 · v1.0.0 发布

| ID | Issue | 级别 | 规模 | 依赖 | 排期 |
|---|---|---|---|---|---|
| V1-33 | [#426](https://github.com/11ucas/Sonar/issues/426) v1.0.0 发布准备与收尾：VERSION 1.0.0、文档官网、release/v1.0 → main | P0 | M | 全部 P0/P1（及已完成的 P2） | R |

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
 │                                               └─► V1-21（#415 Plan UI，← 拆分）─► V1-22（#416 保存计划）
 │                                               └─► V1-23（#417 Sync 重构）
 ├─ V1-27（#420 语义索引）─► V1-28（#421 语义接入）
 ├─ V1-27 ─► V1-29（#422 Agent 侧栏，← V1-24）
 ├─ V1-30（#423 Mount spike）─► V1-31（#424 只读 MVP）─► V1-32（#425 可写）
 └─ 所有 P0/P1 ─………………─► V1-33（#426 发布）
```

依赖关系同时写入了各 Issue 的 GitHub 原生 blocked-by 关系。

## 6. 关键路径、并行与范围控制

### 6.1 关键路径

```text
V1-01 → V1-06 → V1-12 → V1-20 → V1-21 → V1-33
          └─► V1-14 → V1-15
同时并行汇入关键路径：V1-18 → V1-19 → V1-20
```

**瓶颈**：V1-12（回滚引擎）与 V1-19 / V1-20（Compare / Apply 引擎）——它们一延，1.0 就延。**V1-24（MCP GA）** 是 M3 的门面，依赖 V1-06 / V1-12 / 主窗口拆分完成后 rebase 现有分支。

### 6.2 并行轨道

- 轨道 A（集成）：V1-01 → V1-02 / V1-03 / V1-06。
- 轨道 B（接入层）：V1-16 → V1-07 → V1-08 / V1-09 → V1-10。
- 轨道 C（Compare）：V1-18 → V1-19 → V1-20 → V1-21 → V1-22 / V1-23。
- 轨道 D（信任/操作）：V1-11 → V1-12 → V1-13；V1-14 → V1-15。
- 轨道 E（Agent）：V1-24 → V1-25 / V1-26；V1-27 → V1-28 / V1-29。
- 轨道 F（Mount）：V1-30 → V1-31 → V1-32。

**同一时段优先合并顺序**：先 M0 的基础设施与 mainwin 拆分，再接入层与 Compare 引擎并行；所有 UI 改动在拆分完成后串行合并。

### 6.3 范围控制（延期先砍顺序）

若 M2 结束时进度紧张，按此顺序顺延（不动 V1-20 / V1-21 / V1-24）：

1. V1-31 / V1-32 Mount（P2/P3）
2. V1-27 / V1-28 语义搜索（P2）
3. V1-17 工作区（P2）
4. V1-22 保存计划 / V1-23 Sync 重构（P2）
5. V1-25 / V1-26 MCP 看板与官网（P2）

**Mount kill criteria**（写进 V1-30 结论）：若只读挂载流式读性能或大文件播放达不到量化指标，或 macOS/Windows/Linux 任一平台安装/权限门槛导致用户无法启用，则不做 V1-31，更不做 V1-32。

### 6.4 级别定义

- **P0**：阻塞 v1.0 发布。
- **P1**：v1.0 核心，正常不进顺延名单。
- **P2**：v1.0 应做，可顺延到 1.1 而不阻塞 1.0。
- **P3**：明确排在 1.0 之后。

## 7. 变更记录

- **2026-12-24**：路线讨论定稿（Plan）：确定 B + A 主线、三阶段方向与「比较/执行引擎与本地路径无关」原则；删除“泛化 Sync 源”债务；把远端↔远端连续同步移出 v1。
- **2026-12-25**：建立 Milestones M0–M5、标签 `v1.0` / `P0–P3` 与 Issue：#397–#426、#427；沿用 #380（V1-16）、#134（V1-17）、#381（V1-24）；#392 拆为 #400 / #401 后关闭；写入本文档。
