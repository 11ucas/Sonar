---
issue: 426
---
更新 v1.0 官网、中英文 README 与审校版 1.0 发布说明，并支持从 `docs/releases/` 注入发布说明。

- 重构官网首页、全部功能页与 MCP 网关页，补充真实界面截图与交互演示，同步 v1.0 能力范围（Mount、MCP 网关、SMB/WebDAV/rclone、`$` 命令面板、操作时间线与跨会话回滚、全格式原生预览编辑）并对齐 Apache-2.0 协议。
- 重写中英文 README 并新增 `CHANGELOG.en.md` 与 `docs/releases/v1.0.0.md`，去除已移除的「对比与计划」界面表述；保持根目录 `CHANGELOG.md` 不变以确保 `release/v1.0` 合入 `main` 后正常触发 `release/next` 与 Release Gate。
- `packaging/changesets.sh` 在 `docs/releases/v<version>.md` 存在时将其注入 `release/next` 生成的 `CHANGELOG.md` 及 Pre-version / 正式版 Release Notes。
