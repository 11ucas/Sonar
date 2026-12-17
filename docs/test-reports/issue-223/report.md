# 多系统验证报告

- Issue: #223
- 测试提交: `dc780196ff3db8e6e61c75075b2af19fc25d41ab`
- 测试日期: 2026-12-17
- 结论: 通过

## 环境

| 平台 | 环境 | 系统版本 | 架构 | 被测构建 |
| --- | --- | --- | --- | --- |
| Windows | VMPal：Windows虚拟机1 | Windows 11 (24H2)，10.0.26100.4349 | ARM64 | `CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build ./cmd/sonar`（`sonar-windows-arm64.exe`） |
| Ubuntu | VMPal：Ubuntu虚拟机2 | Ubuntu 26.04.1 LTS，内核 7.0.0-30-generic | ARM64 | `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build ./cmd/sonar`（`sonar-linux-arm64`） |
| macOS | 本机 | macOS 26.5.1（25F80） | ARM64 | `CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build ./cmd/sonar`（`sonar-darwin-arm64`） |

## 用例与结果

| 编号 | 用例与步骤 | 预期结果 | Windows | Ubuntu | macOS | 证据 |
| --- | --- | --- | --- | --- | --- | --- |
| TC-01 | 左侧栏入口：右键收藏项（Windows/Ubuntu 为 Home，macOS 为 beta 测试目录），选择「在新窗口打开 / Open in New Window」；再右键「最近使用 / Recents」执行同一操作 | 两个菜单都出现该选项；收藏打开目标目录，最近使用打开最近使用视图并保留子分类；源窗口仍停留在原标签与目录 | 通过 | 通过 | 通过 | **Windows**：[收藏菜单](screenshots/windows/TC-01-favorite-menu.png) · [收藏新窗口](screenshots/windows/TC-01-favorite-new-window.png) · [最近使用菜单](screenshots/windows/TC-01-recents-menu.png) · [最近使用新窗口](screenshots/windows/TC-01-recents-new-window.png)<br>**Ubuntu**：[收藏菜单](screenshots/ubuntu/TC-01-favorite-menu.png) · [收藏新窗口](screenshots/ubuntu/TC-01-favorite-new-window.png) · [最近使用菜单](screenshots/ubuntu/TC-01-recents-menu.png) · [最近使用新窗口](screenshots/ubuntu/TC-01-recents-new-window.png)<br>**macOS**：[收藏新窗口](screenshots/macos/TC-01-favorite-new-window.png) · [最近使用新窗口](screenshots/macos/TC-01-recents-new-window.png) · [交互日志](logs/macos/interaction.log) |
| TC-02 | 顶部目录 Tab：右键当前目录标签页，选择「在新窗口打开 / Open in New Window」，随后关闭新窗口 | 菜单出现该选项；新窗口打开同一目录；当前窗口的目录标签页仍然保留，没有被移动或关闭 | 通过 | 通过 | 通过 | **Windows**：[菜单](screenshots/windows/TC-02-tab-menu.png) · [新窗口](screenshots/windows/TC-02-tab-new-window.png) · [源窗口保留](screenshots/windows/TC-02-source-retained.png)<br>**Ubuntu**：[菜单](screenshots/ubuntu/TC-02-tab-menu.png) · [新窗口](screenshots/ubuntu/TC-02-tab-new-window.png)<br>**macOS**：[新窗口](screenshots/macos/TC-02-tab-new-window.png) · [交互日志](logs/macos/interaction.log) |
| TC-03 | 文件列表右键：右键单个文件夹并选择「在新窗口打开 / Open in New Window」；关闭新窗口后回来右键普通文件 | 文件夹菜单出现该选项，新窗口显示文件夹内容且关闭后源窗口保留；普通文件菜单不出现该选项 | 通过 | 通过 | 通过 | **Windows**：[文件夹菜单](screenshots/windows/TC-03-folder-menu.png) · [文件夹新窗口](screenshots/windows/TC-03-folder-new-window.png) · [源窗口保留](screenshots/windows/TC-03-source-retained.png) · [文件菜单无选项](screenshots/windows/TC-03-file-menu-absent.png)<br>**Ubuntu**：[文件夹菜单](screenshots/ubuntu/TC-03-folder-menu.png) · [文件夹新窗口](screenshots/ubuntu/TC-03-folder-new-window.png) · [源窗口保留](screenshots/ubuntu/TC-03-source-retained.png) · [文件菜单无选项](screenshots/ubuntu/TC-03-file-menu-absent.png)<br>**macOS**：[文件夹新窗口](screenshots/macos/TC-03-folder-new-window.png) · [交互日志](logs/macos/interaction.log) |
| TC-04 | 目录空白处右键：在文件区空白处右键并选择「在新窗口打开 / Open in New Window」 | 菜单出现该选项；新窗口打开当前目录 | 通过 | 通过 | 通过 | **Windows**：[菜单](screenshots/windows/TC-04-background-menu.png) · [新窗口](screenshots/windows/TC-04-background-new-window.png)<br>**Ubuntu**：[菜单](screenshots/ubuntu/TC-04-background-menu.png) · [新窗口](screenshots/ubuntu/TC-04-background-new-window.png)<br>**macOS**：[新窗口](screenshots/macos/TC-04-background-new-window.png) · [交互日志](logs/macos/interaction.log) |

## 自动化检查

- `go test ./internal/ui/mainwin ./internal/i18n ./cmd/sonar` 通过。
- 新增测试覆盖：左侧栏收藏与最近使用、桌面目录标签页与虚拟视图标签页、分屏面板标签页、多列子栏文件夹、目录空白处、文件/多选/App 包隐藏规则、新窗口按目录/最近使用/Finder 标签直接初始化、源窗口状态不变，以及中英文菜单文案。

## 失败与偏差

- 无失败用例。
- Windows 上新窗口默认与源窗口位置重合，需要关闭新窗口或在任务栏切换来确认源窗口仍保留；TC-02、TC-03 已通过关闭新窗口后的截图确认。

## 跳过与限制

- macOS 本机当前自动化进程没有屏幕录制与辅助功能权限，无法对本机真实窗口执行系统级截图和点击注入。macOS 的交互用例由同一被测提交构建的原生 UI 渲染测试器在本机执行，驱动真实的 `App.View`、菜单与窗口目标初始化并输出新窗口截图；弹出菜单文本及交互断言记录在 [macOS 交互日志](logs/macos/interaction.log)。Windows 与 Ubuntu 用例均在 VMPal 虚拟机的真实桌面中操作并截图。除上述 macOS 截图方式外，没有跳过其他用例。
