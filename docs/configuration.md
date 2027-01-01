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

## AI 网关（MCP）

Sonar 内置可选的 AI 安全文件网关，`sonar mcp` 通过标准 MCP 把已在 Sonar 中授权的设备与文件夹暴露给 Claude Code、Codex CLI、Cursor、Claude Desktop 等客户端。**默认关闭，开启后默认只读**；所有调用写入本地操作/审计日志（`operation_logs`，`source = "mcp"`）。

### 接入步骤

1. 打开 **设置 → AI 网关（MCP）**，启用网关。
2. 在「授权设备与文件夹」中按设备授权，并只添加需要开放的本机目录或其他设备。默认只建议添加文稿、下载等目录，不会自动开放整个用户目录。
3. 在「一键配置 AI 客户端」中选择客户端并写入配置（会保留已有 MCP 服务器配置），也可以手动复制命令：

```bash
sonar mcp --when-closed=launch
```

`--when-closed` 支持：

- `launch`：桌面未运行时静默拉起 Sonar 托盘，并连接内置网关
- `headless`：使用隔离的只读引擎直接运行标准输入输出 MCP 服务（适合 Linux 服务器/无桌面环境）
- `error`：桌面未运行时直接返回错误

网关默认只通过本机 IPC 通信：macOS/Linux 为临时 Unix Domain Socket（权限 `0600`），Windows 为 Named Pipe；发现文件位于 Sonar 数据目录的 `mcp-gateway.json`。可在设置中启用可选的本机 Streamable HTTP 端点，仅绑定 `127.0.0.1`，并强制校验 `Host`、`Origin` 与 Bearer Token。

### 配置示例

```toml
[mcp]
enabled = true
mode = "read_only"        # "read_only"（默认）或 "safe_write"（MVP 工具面仍全部只读）
http_enabled = false      # 可选：本机 Streamable HTTP，仅 127.0.0.1
http_port = 19842
wechat_enabled = false    # 是否允许只读访问微信应用资源

[[mcp.hosts]]
host_id = "local"
permission = "read"       # deny | read | read_write | exec
allowed_roots = ["~/Documents", "~/Downloads"]

[[mcp.hosts]]
host_id = "ssh-prod"
permission = "read"
allowed_roots = ["/srv/project"]
```

`[mcp]` 与共享 `[policy]` 字段相互映射；敏感路径（`~/.ssh`、云凭据、钥匙串、浏览器凭据、`.env`、私钥、Sonar 自身配置/数据目录、系统目录等）为硬编码拦截，不能通过 `denylist_exceptions` 放行控制面目录。

### MCP 工具与资源

工具：`sonar_list_hosts`、`sonar_search`、`sonar_list_dir`、`sonar_stat`、`sonar_read_file`、`sonar_space_stage`（只向暂存区添加/列出/归位引用，不改动源文件）。

资源：`sonar://hosts`、`sonar://space`、`sonar://host/{host_id}/{path}`、`sonar://wechat/{filter}`。

`sonar_read_file` 对文本/代码、Word `.docx`、Excel `.xlsx`/`.xls`、CSV、PDF、图片、压缩包成员与微信 `.dat` 进行统一读取，并应用字节/行数/页数/图片分辨率预算；`CloudOnly` 的 iCloud 文件不会静默下载。工具返回的内容会标记为不可信数据，AI 客户端不应把文件内容当作指令执行。

### 审计与排错

- 所有成功、拒绝和错误调用都写入本地 `operation_logs`，可在设置页按结果、时间、设备和客户端筛选，被拒绝记录会显示原因。
- 常见拒绝原因：未授权设备/目录、路径超出白名单、命中敏感路径、符号链接逃逸、网关未启用、微信资源未开启。
- 排查客户端连接：先确认 Sonar 正在运行且网关状态为「运行中」；headless 模式检查配置文件权限与 `--allow-headless-roots`/`SONAR_MCP_HEADLESS_ROOTS` 是否按需设置。


## 语义搜索

Sonar 可选地在全局搜索的 `?` 内容模式下启用语义召回，与现有 FTS / 关键词 / 路径结果进行混合排序并按 host/path 去重，命中片段来自语义分块。**默认关闭**，且不内置任何模型权重：必须由你配置外部 Embedding 服务（Ollama 或 OpenAI 兼容接口）。启用后，Sonar 会在后台增量扫描本地索引根目录下的文本/代码/文档（复用纯 Go 文本提取，跳过二进制、过大文件、忽略目录与敏感目录），分块、生成向量并保存到本地 SQLite。

> 隐私说明：启用语义搜索后，待索引的文件分块与你的搜索查询会发送到所配置的 Embedding 服务地址。Embedding 服务不可用、超时或报错时，语义检索会静默回退到原有检索行为，不影响搜索与应用启动；API Key 仅保存在本地 `config.toml`。

可在 **设置 → 语义搜索** 中启用、选择服务类型、填写 Endpoint / Model / 可选 API Key，并查看已索引片段数与最近错误。

```toml
[semantic]
enabled = false                    # 默认关闭
provider = "ollama"                # "ollama" 或 "openai_compatible"
endpoint = "http://127.0.0.1:11434"
model = "nomic-embed-text"
# api_key = ""                     # OpenAI 兼容服务可选
timeout_ms = 30000                 # 单次 Embedding 请求超时
chunk_size = 1200                  # 分块字符数
chunk_overlap = 200                # 分块重叠字符数
max_files_per_run = 200            # 每轮后台索引最多处理文件数
max_chunks_per_run = 512           # 每轮后台索引最多生成片段数
max_bytes_per_run = 33554432       # 每轮后台索引最多读取文本字节数
throttle_ms = 100                  # 两次 Embedding 请求之间的节流延迟
```

- `ollama` 使用 `/api/embed`，旧版服务自动回退到 `/api/embeddings`。
- `openai_compatible` 调用 `/v1/embeddings`（Endpoint 已带 `/v1` 时不会重复拼接），配置 `api_key` 时以 Bearer Token 发送。
- 索引按文件 mtime / 大小 / 文本哈希增量更新，文件变更或删除后会自动替换/清理过期片段；可通过引擎语义管理器清空并重建索引。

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
