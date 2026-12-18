# 多系统验证报告

- Issue: #222
- 测试提交: `98c3ef08940cf77189dcc8c24c2ab8bfeea0a22e`
- 测试日期: 2026-12-17
- 结论: 未经过多系统测试

> 下表界面用例在功能提交 `01cc0e0` 上于 Windows 11 与 Ubuntu 26.04.1 完成；合并 main 后的测试提交 `98c3ef0` 在 Windows、Ubuntu 实机与 macOS 本机重新通过了自动化核心 E2E（含 Sonar Space）和全量单元测试。按用户要求跳过 macOS 本机界面实机验证，因此没有完成三系统全部界面验证，结论按规范记为「未经过多系统测试」。

## 环境

| 平台 | 环境 | 系统版本 | 架构 | 被测构建 |
| --- | --- | --- | --- | --- |
| Windows | VMPal：Windows虚拟机1 | Windows 11 (24H2)，build 26100.4349 | ARM64 | 界面用例：`01cc0e0` 交叉编译并运行 `sonar-space.exe gui`；合并后回归：`98c3ef0` 交叉编译 sonar 与 `tests/e2e` 测试二进制并在虚拟机内运行 |
| Ubuntu | VMPal：Ubuntu虚拟机2 | Ubuntu 26.04.1 LTS | aarch64 | 界面用例：`01cc0e0` 交叉编译并在桌面会话运行 `sonar-space gui`；合并后回归：`98c3ef0` 交叉编译 sonar 与 `tests/e2e` 测试二进制并在虚拟机内运行 |
| macOS | 本机（MacBook Pro，Apple M1 Pro） | macOS 26.5.1 (25F80) | arm64 | `98c3ef0` 上运行 `go test ./...` 与 `make e2e`；本机界面实机验证按用户要求跳过 |

## 用例与结果

| 编号 | 用例与步骤 | 预期结果 | Windows | Ubuntu | macOS | 证据 |
| --- | --- | --- | --- | --- | --- | --- |
| TC-01 | 打开 Sonar 主窗口，查看左侧「Locations / 位置」，点击底部 Space 入口 | 位置底部显示 Space；点击后以专用新窗口打开暂存空间 | 通过 | 通过 | 阻塞* | [Windows 侧边栏](screenshots/windows/TC-01-sidebar.png) · [Windows 暂存空间窗口](screenshots/windows/TC-01-space-window.png) · [Ubuntu 侧边栏](screenshots/ubuntu/TC-01-sidebar.png) |
| TC-02 | 在文件列表对 SpaceDemo 右键选择 Add to Sonar Space，再打开暂存空间 | 文件加入暂存空间并按添加时间分组展示名称、主机、添加时间 | 通过 | 通过 | 阻塞* | [Windows](screenshots/windows/TC-02-space-view.png) · [Ubuntu](screenshots/ubuntu/TC-02-space-view.png) |
| TC-03 | 在普通文件列表右键 SpaceDemo，查看「发送到」区域下方 | 右键菜单在 Send to Remote 下方显示 Add to Sonar Space | 通过 | 通过 | 阻塞* | [Windows](screenshots/windows/TC-03-file-menu.png) · [Ubuntu](screenshots/ubuntu/TC-03-file-menu.png) |
| TC-04 | 在暂存空间右键 SpaceDemo，查看可用操作 | 菜单包含打开、复制、剪切、移动、发送、压缩到暂存空间、移出暂存空间、删除 | 通过 | 通过 | 阻塞* | [Windows](screenshots/windows/TC-04-space-menu.png) · [Ubuntu](screenshots/ubuntu/TC-04-space-menu.png) |
| TC-05 | 在暂存空间右键 SpaceDemo → Compress to Sonar Space → ZIP | 暂存空间新增真实的 SpaceDemo.zip，源条目保留在同一组中 | 通过 | 通过 | 阻塞* | [Windows](screenshots/windows/TC-05-archive.png) · [Ubuntu](screenshots/ubuntu/TC-05-archive.png) |
| TC-06 | 在暂存空间移出引用项并检查源目录；对空间内压缩包执行移出 | 移出引用项不删除源文件；移出空间内压缩包前弹出删除确认 | 通过 | 部分通过** | 阻塞* | [Windows 确认框](screenshots/windows/TC-06-archive-confirm.png) · [Windows 移出后](screenshots/windows/TC-06-removed.png) · [Windows 源文件日志](logs/windows/TC-06-source-remains.log) · [Ubuntu 移出后](screenshots/ubuntu/TC-06-removed.png) · [Ubuntu 源文件日志](logs/ubuntu/TC-06-source-remains.log) |
| TC-07 | macOS HUD：添加后确认提示、待处理计数、悬停展开列表、点击打开暂存空间、5 分钟隐藏；无刘海屏使用顶部胶囊 | HUD 按状态机显示并自然展开/回收 | 不适用 | 不适用 | 阻塞* | 无（macOS 本机界面验证按用户要求跳过） |

`*` macOS 一列因用户要求跳过本机实机验证，未保留提交级截图证据。

`**` Ubuntu 会话验证了引用项移出后源文件保留；空间内压缩包移出确认框已在 Windows 会话验证，未在 Ubuntu 重复执行。

> 合并 main 后，`98c3ef0` 在 Windows 与 Ubuntu 虚拟机内重新运行 `TestE2EMainWindowCoreWorkflows` / `TestE2ESonarSpaceWorkflow` 通过，日志见 [Windows E2E 日志](logs/windows/e2e-98c3ef0.log) 与 [Ubuntu E2E 日志](logs/ubuntu/e2e-98c3ef0.log)。界面截图证据仍来自合并前的 `01cc0e0`。

## 补充自动化验证

- 在开发机对测试提交 `98c3ef0` 执行 `go test ./...`，全部通过；完整输出见 [go-test-all.log](logs/macos/go-test-all.log)。
- 在测试提交 `98c3ef0` 上执行 `make e2e`，`TestE2EBinaryCLI`、`TestE2EEngineIndexSearchAndFileOps`、`TestE2EDaemonPairingAndRemoteTransfer`、`TestE2EMainWindowCoreWorkflows`、`TestE2ESonarSpaceWorkflow` 全部通过，日志见 [e2e-98c3ef0.log](logs/macos/e2e-98c3ef0.log)。
- `98c3ef0` 的 `tests/e2e` 交叉编译为 Windows ARM64 / Linux ARM64 后可执行文件，在对应 VMPal 虚拟机中运行通过，日志见 [Windows E2E](logs/windows/e2e-98c3ef0.log) 与 [Ubuntu E2E](logs/ubuntu/e2e-98c3ef0.log)。
- `internal/space` 自动化用例覆盖：相邻 5 分钟分组与活动组 5 分钟边界、逐项 7 天过期（引用项不触碰源文件、空间内压缩包到期删除真实文件）、去重、路径重映射、通知重入、跨主机批量复制/移动/删除、全局重名冲突规划、跨主机压缩使用主机顶层目录、校验后清理源文件、部分失败保留暂存项。
- `internal/ui/spacehud` 自动化用例覆盖：悬停意图延迟与移出缓冲、刘海/无刘海目标尺寸、确认数量与待处理数量文案、事件确认计时、打开按钮触发回调并回收；本机开发阶段另做过 HUD 在实体刘海屏上的渲染、悬停展开和按钮打开窗口的非证据性冒烟检查。
- `internal/ui/mainwin` 自动化用例覆盖：侧边栏 Space 入口与专用窗口请求、5 分钟分组渲染、右键添加/移出切换、暂存空间右键菜单、跨窗口共享剪贴板剪切并移出暂存项。

## 失败与偏差

- 已执行的 Windows 与 Ubuntu 用例没有失败。
- Windows 与 Ubuntu 的界面截图证据在合并 main 前的功能提交 `01cc0e0` 采集；合并后的 `98c3ef0` 通过自动化核心 E2E 回归，但没有在虚拟机内重新逐项截取界面截图。
- 未完成 Windows 与 Ubuntu 之间的真实双虚拟机远端配对与跨主机 UI 传输；跨主机逻辑由上述自动化集成用例覆盖。真实跨主机链路仍建议在后续联调环境补测。

## 跳过与限制

- **未经过多系统测试**：按用户要求跳过 macOS 本机实机验证，因此 TC-01 至 TC-06 的 macOS 列和 macOS 专属 TC-07 没有提交级证据，不能给出三系统全部通过的结论。
- Windows 与 Ubuntu 上不存在实体刘海，TC-07（macOS HUD）在这两个平台不适用；Windows/Ubuntu 仅验证不涉及 HUD 的共用桌面功能。
- 跨主机的真实多设备传输未在两台虚拟机之间实机执行，仅以自动化混合主机集成测试覆盖。
