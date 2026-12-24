# 多系统端到端测试与验证

本文约定 Sonar 在**开发 PR**、**OS 原生特性按需复验**与**每日发版**三个层级的职责分工，尽量把多端回归卸载到 GitHub Actions，避免每次 PR 都在本机启动多台虚拟机。

## 三层验证分工

| 层级 | 执行环境 | 覆盖范围 | 触发条件与准出要求 |
| :--- | :--- | :--- | :--- |
| **1. 日常 PR（免 VMPal）** | 本机当前系统 + GitHub Actions `ci.yml`（按改动命中 Linux / macOS / Windows / iOS / Android 等区域） | 本机单测与当前端验收 + 云端受影响多端单测 + 轻量 `tests/e2e`（真实二进制 CLI、落盘索引检索、mTLS 跨端传输、Headless UI 核心流程） | **所有 PR 默认执行**，零本机虚拟机开销；`pr-gate` ALL PASS 后需要成品包时评论 `/alpha <平台>` 按需构建 |
| **2. OS 原生特性复验（按需 VMPal）** | 本机 macOS + VMPal（仅受影响的 Windows / Ubuntu） | 原生窗口/毛玻璃/标题栏/菜单栏、OS 文件路径/权限/回收站、安装包/自更新、字体与高 DPI 视觉渲染 | **仅涉及强 OS 原生特性时按需执行**；优先直接下载 PR Alpha 包或每日 Pre-version 成品包验证（免 VM 内编译），结论与截图发在 PR/Issue 评论，不强制提交进 Git |
| **3. 每日发版（CI 重型全量回归）** | GitHub Actions `release-gate.yml` + `e2e.yml` | 全量单测 + 真实打包产物 E2E（Linux tarball / macOS `.app` + Spotlight / Windows + WSearch / Android 13 模拟器）+ Pre-version 预发包 | 每日发版硬门禁，全部 PASS 才允许 18:00 自动合入并发布正式版 |

## 自动化核心 E2E 套件（`tests/e2e`）

仓库通过 `//go:build e2e` 标签维护跨平台核心 E2E 套件（位于 `tests/e2e/`）：

```bash
# 本地运行核心 E2E 套件（自动编译当前平台二进制并执行，约数秒）
make e2e

# 或指定已编译好的二进制
SONAR_E2E_BINARY=/path/to/sonar CGO_ENABLED=0 go test -tags=e2e -v -count=1 ./tests/e2e/...
```

- **PR 阶段（`ci.yml`）**：复用了已经在运行的 Linux（`test-and-build`）、macOS（`macos-native-tags`）、Windows（`windows-unit-tests`）Runner，零额外排队、仅增加约十余秒，自动完成三端轻量核心 E2E；
- **每日发版阶段（`e2e.yml`）**：在三端轻量 E2E 基础上，进一步覆盖真实打包产物启动、macOS APFS Spotlight、Windows Search (`WSearch`) 服务与 Android 13 模拟器仪器测试；也可在 GitHub Actions 中手动 `workflow_dispatch` 对任意分支提前触发；
- **用例沉淀原则**：开发新功能或修复核心缺陷时，只要属于可自动化的核心路径，应在同一 PR 中将用例补进 `tests/e2e/`，让后续每个 PR 和每日发版自动在三端回归。

## 按需 VMPal 验证指南（仅强 OS 原生改动）

仅当改动涉及以下强平台差异能力时，才建议打开对应平台的 VMPal 虚拟机验证：
- 原生窗口外观与系统交互（毛玻璃、标题栏、托盘/菜单栏、窗口拖拽、高 DPI、字体回退）
- 平台文件系统与权限差异（符号链接、隐藏文件、回收站、盘符/路径规范、TCC/ACL 权限）
- 安装包、自更新、开机自启、系统搜索或系统级快捷键

### 快速验证步骤（免 VM 编译）

1. 先按正常流程推送代码，等待 PR 的定向 CI 与 `pr-gate` 通过；需要 Alpha 包时在 PR 评论 `/alpha macos`（或 `/alpha windows`、`/alpha linux`、`/alpha all` 等对应平台）按需构建（或等待每日发版产出 Pre-version 成品包）。
2. 确认本地虚拟机状态，仅启动受影响系统的虚拟机：
   ```bash
   command -v vmpal
   vmpal list
   vmpal start "<VM>"
   ```
3. 在虚拟机中直接下载对应的 Alpha / Pre-version 成品包：Windows 运行 `Sonar-<版本>-windows-<架构>-setup.exe` 安装（或解压便携版 `.zip`），Linux 解压 `.tar.gz` 运行，按 Issue 验收标准核对受影响行为。
4. 将验证结论（平台、被测版本、通过/异常说明，必要时附截图）直接评论在 PR 与对应 Issue 下即可，**无需将截图二进制提交进 Git 仓库**（如需存档结构化报告，仍可选用 [docs/test-reports/TEMPLATE.md](test-reports/TEMPLATE.md)）。
