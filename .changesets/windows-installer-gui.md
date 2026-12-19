---
issue: 261
---
Windows 改为传统安装包流程，并去掉启动时的命令行窗口。

新增 `Sonar-<版本>-windows-<架构>-setup.exe` 安装向导：默认按用户安装、创建开始菜单和可选桌面快捷方式、检测 WebView2 Runtime，并在「设置 → 应用」注册卸载入口；仍保留便携版 `.zip`。Windows 的 `sonar.exe` 改为 GUI 子系统，双击启动不再弹出黑色命令行窗口，命令行功能由附带的 `sonar-cli.exe` 提供。
