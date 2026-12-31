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

## 运行时 GC 与空闲内存归还

桌面端启动时默认把 Go GC 目标设为 `GOGC=75`，减少大目录加载期间堆目标偏高造成的瞬时内存占用；加载完成后，后台 `memtrim` 会低频观察堆峰值与分配速率，在空闲窗口、峰值阈值和频率上限满足后异步调用 `debug.FreeOSMemory()` 归还空闲页。

这些参数可通过环境变量覆盖，默认值已按日常浏览场景保守设置：

| 环境变量 | 默认值 | 说明 |
| --- | --- | --- |
| `GOGC` | 未设置 | 标准 Go 运行时变量；设置后 Sonar 不再覆盖默认的 `75` |
| `SONAR_GOGC` | 未设置 | Sonar 专用 GC 目标覆盖，支持整数或 `off`，优先于 `GOGC` |
| `GOMEMLIMIT` | 未设置 | 标准 Go 软内存上限；由 Go 运行时直接生效 |
| `SONAR_GOMEMLIMIT` | 未设置 | Sonar 专用软内存上限覆盖，如 `1GiB`、`512MiB` 或 `off` |
| `SONAR_MEMTRIM` | `on` | `on` / `off` 开关后台空闲内存归还 |
| `SONAR_MEMTRIM_MIN_ENTRIES` | `20000` | 触发 memtrim 的大目录条目数阈值 |
| `SONAR_MEMTRIM_MIN_HEAP_MIB` | `64` | 触发 memtrim 的堆峰值下限（MiB） |
| `SONAR_MEMTRIM_IDLE_ALLOC_KB_PER_SEC` | `1024` | 空闲判定：后台观测到的分配速率不超过该值（KiB/s） |
| `SONAR_MEMTRIM_IDLE_DELAY` | `2s` | 大目录加载结束后的空闲去抖窗口 |
| `SONAR_MEMTRIM_MIN_INTERVAL` | `60s` | 两次 `FreeOSMemory` 的最小间隔 |
| `SONAR_MEMTRIM_POLL_INTERVAL` | `2s` | 后台堆观测周期 |

例如需要临时关闭空闲内存归还：

```bash
SONAR_MEMTRIM=off sonar
```
