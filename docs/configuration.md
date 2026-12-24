# 配置

配置文件为 `config.toml`（Linux/macOS 位于 `~/.config/sonar/`）。

## 快捷键

打开 **设置 → 快捷键** 即可搜索、录制、清空或恢复单个命令的快捷键。修改会立即生效并写入 `config.toml`；全局 Quick Jump 热键注册失败时会保留原绑定并在设置页显示错误。`Cmd/Ctrl+/` 速查面板保持只读，但会实时显示当前绑定，并可跳转到快捷键设置。

配置中的 `[shortcuts]` 表按动作 ID 保存别名槽位，数组下标对应现有槽位；空字符串表示清空该槽位，缺少的槽位会回退到默认绑定：

```toml
[shortcuts]
quick_jump = ["CmdOrCtrl+K", "CmdOrCtrl+Shift+F"]
quick_jump_global = ["CmdOrCtrl+Shift+Space"]
view_grid = ["CmdOrCtrl+2"]
rename = ["F2", ""]
```

`CmdOrCtrl` 在 macOS 上表示 `Command`，在 Linux/Windows 上表示 `Control`；也可以显式使用 `Cmd`、`Ctrl`、`Alt`、`Shift`、F1–F12 及常用特殊键。旧配置中的顶层 `global_shortcut` 仍受支持；若 `[shortcuts]` 中存在 `quick_jump_global`，则以新配置为准。系统编辑键、方向键、Enter/Esc、Vim 导航和鼠标手势保持固定，不在可编辑范围内。

## 命令面板工具动作

Quick Jump 的 `$` 模式支持在当前设备与目录执行命令或运行已保存的工具动作。工具动作保存在 `config.toml` 的 `[[tool_actions]]` 中（也可在输出 Tab 点击“保存为工具动作”创建）：

```toml
[[tool_actions]]
name = "Build"
aliases = ["b", "compile"]
command = "go build ./..."
```

`name` 与 `aliases` 均可通过 `$ <名称或别名>` 调用；命令执行仍受 `[policy]` / `[policy.exec]` 约束，并写入操作审计日志。

## 共享策略与操作记录

`[policy]`（访问/执行白名单、敏感路径例外与危险命令拦截）和 `[mcp]` 配置项、判定语义以及 SQLite `operation_logs` 表结构见 [Policy 与审计/操作记录](policy-and-audit.md)。
