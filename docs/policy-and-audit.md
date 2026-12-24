# 共享 Policy 与审计/操作记录

> 对应路线图 V1-06（#402）。本模块是 MCP 网关、Provider Exec、传输、文件操作与 Sync 的统一策略守卫和唯一操作/审计记录 schema 来源。V1-12 / V1-14 / V1-24 只消费，不另建表。

## 1. 包边界

| 包 | 职责 | 依赖 |
|---|---|---|
| `internal/policy` | 共享权限判定、路径规范化与敏感路径黑名单、危险命令判定 | 仅标准库 + `internal/config`；无 UI、无 provider、无 MCP 协议依赖 |
| `internal/config`（`policy.go` / `mcp.go`） | `PolicyConfig` / `ExecConfig` 共享配置；`MCPConfig` 保留 MCP 分支兼容字段 | 标准库 + TOML |
| `internal/store`（`operation_logs.go`） | `operation_logs` 表 schema、写入/查询/撤销状态/清理 API | `database/sql` + SQLite |
| `internal/mcp/policy` | MCP 分支兼容薄层：把 `provider.HostID` / `search.Hit` / `MCPConfig` 适配到共享包，并保留原 S3 路径工具 | 共享包 + `provider` / `search` / `s3` |

## 2. 配置结构

共享配置位于 `config.toml` 的 `[policy]`：

```toml
[policy]
enabled = true
mode = "safe_write"          # read_only（默认）| safe_write
denylist_exceptions = ["~/.ssh/config", "~/project/*.pem"]

[[policy.hosts]]
host_id = "local"
permission = "read_write"    # deny | read | read_write | exec
allowed_roots = ["/Users/me/Projects"]

[[policy.hosts]]
host_id = "ssh-prod"
permission = "exec"

[policy.exec]
enabled = true               # 默认 false
dangerous_mode = "block"     # block（默认）| confirm
allowed_commands = ["git", "go", "ls"] # 为空表示允许非危险命令
denied_patterns = ["curl", "wget *"]
```

`[mcp]` 保留 MCP 网关字段（`http_enabled`、`http_port`、`wechat_enabled`）与同构的 host/denylist 配置，可通过 `MCPConfig.Policy()` 转成 `PolicyConfig` 交给共享守卫。所有权限、模式与端口在 `Load()` / `Save()` 时归一化：未知模式回退 `read_only`，未知权限回退 `deny`，非法端口归零，重复 host 后者覆盖前者，根目录去重清理，`DenylistExceptions` 会拦截 NUL。

## 3. 权限与路径判定语义

```go
g := policy.NewGuard(policy.GuardOptions{Config: cfg.Policy, HomeDir: home, ConfigDir: conf, DataDir: data})
canonical, err := g.CheckPath("local", rawPath, write)
```

- **默认拒绝**：`Enabled=false` 返回 `ErrDisabled`；未配置 host 或 `permission=deny` 返回 `ErrHostNotAllowed`。
- **模式**：`write=true` 要求全局 `mode=safe_write` 且该 host 为 `read_write`，否则 `ErrWriteNotAllowed`。`exec` 权限只授予命令执行，不授予文件读写（反之 `read_write` 也不隐含执行权限）。
- **路径规范化**：
  - `local`：相对路径按 `HomeDir` 展开（不按进程 cwd），清理后解析符号链接；目标不存在时沿最长已存在祖先解析，悬空软链直接拒绝。
  - 远程 host：`\\` 转 `/`、补前导 `/`、POSIX `path.Clean`。
- **白名单根目录**：按路径分隔符边界前缀匹配（`/a/b` 不会匹配 `/a/b-evil`）。本地 host 没有配置根目录时拒绝所有路径；远程 host 开启后默认允许整个 host 根。
- **敏感路径拦截**（返回 `ErrSensitivePathBlocked`）：
  - Sonar 自身配置目录、数据目录与 `config.toml`（控制面），**不可被例外放行**；
  - `.ssh`、`.aws`、`.gnupg`、`.kube`、`.azure`、`.docker/config.json`、`.npmrc`、`.netrc`、`.git-credentials`、`.config/gcloud`、`.config/gh/hosts.yml`；
  - macOS `Library/Keychains`、1Password/Keychain 相关路径、浏览器凭据（Chrome/Chromium/Edge/Brave/Firefox/Safari）、`.kdbx`/Bitwarden；
  - `.env`、`.env.*`（`.env.example` / `.env.sample` / `.env.template` 放行）、`.pem`/`.key`/`.p12`/`.pfx`、`id_rsa`/`id_ed25519` 等、`service-account*.json`；
  - 系统目录 `/System`、`/Library`、`/etc`、`/usr`、`/bin` 等及 Windows `C:/Windows`、`C:/Program Files`。
  - `darwin` / `windows` 默认大小写不敏感匹配，`linux` 大小写敏感。
- **例外**：`DenylistExceptions` 支持精确路径、路径前缀与 shell glob（`*`、`?`、`[]`），匹配本地与远程路径；控制面类别永远不可豁免。

## 4. 命令执行守卫（V1-14 复用）

```go
verdict, err := g.EvaluateCommand("ssh-prod", command)
// 或只需放行/拒绝：err := g.CheckCommand("ssh-prod", command)
```

- 需同时满足 `policy.enabled`、`policy.exec.enabled` 且 host 权限为 `exec`，否则 `ErrExecDisabled` / `ErrHostNotAllowed`。
- 解析器会按未加引号的 `;`、`&&`、`||`、`|`、`&`、换行切分复合命令，逐段检查；支持引号、反斜杠转义、前置环境变量（`FOO=1 cmd`），并递归检查 `sh -c` / `bash -c` / `powershell -Command` / `cmd /c` 内层命令（最大深度 4）。
- **白名单** `allowed_commands` 按命令 basename / 原始可执行名做 glob 匹配，为空表示不限制命令名。
- **自定义拒绝** `denied_patterns` 匹配 basename、完整可执行名或整段命令（`*` 可跨越 `/` 与空格）。
- **内置危险命令**：递归删除（`rm -r/-rf/--recursive`、`Remove-Item -Recurse`、`del /s` 等）、`dd`、`mkfs*`、`wipefs`/`fdisk`/`parted`/`shred`、关机重启与 runlevel 0/6、递归 `chmod`/`chown`、`sudo`/`su`/`doas`、`killall`/`pkill`、Windows `format`/`diskpart`、`git reset --hard` / `git clean -f`、fork bomb 特征。
- 危险命令在 `dangerous_mode=block` 时返回 `ErrDangerousCommand`；在 `confirm` 时 `EvaluateCommand` 返回 `NeedsConfirmation=true` 且 `err=nil`，`CheckCommand` 返回 `ErrCommandNeedsConfirm`，由调用方二次确认。
- 空命令、NUL、未闭合引号/转义返回 `ErrInvalidCommand`。

## 5. 操作/审计记录表 `operation_logs`

SQLite schema 版本从 10 升到 **11**，由 `internal/store/store.go` 的迁移流程唯一创建：

| 列 | 类型 | 含义 |
|---|---|---|
| `id` | INTEGER PK AUTOINCREMENT | 行 ID |
| `ts_ns` | INTEGER NOT NULL | Unix 纳秒时间；查询按 `ts_ns DESC, id DESC` |
| `source` | TEXT NOT NULL | 来源：`exec` / `mcp` / `transfer` / `fileops` / `sync`（写入时校验） |
| `host_id` | TEXT | 目标 host（如 `local`、`ssh-prod`、S3/云桶 ID） |
| `path` | TEXT | 目标路径（远程为 POSIX 路径） |
| `action` | TEXT NOT NULL | 动作（MCP tool、`exec`、`move`、`copy`、`sync` 等） |
| `params_summary` | TEXT | 已脱敏的参数/命令摘要 |
| `result` | TEXT | 结果（如 `success` / `failed` / `allow` / `deny` / `error`） |
| `reason` | TEXT | 拒绝/错误原因或审计说明 |
| `risk_level` | TEXT DEFAULT `L0` | MCP 审计风险级别，默认 `L0` |
| `client_name` | TEXT | MCP 客户端或其他调用者标识 |
| `duration_ms` | INTEGER DEFAULT 0 | 耗时毫秒 |
| `batch_id` | TEXT | 批量操作关联 ID；同批操作共享 |
| `undoable` | INTEGER DEFAULT 0 | 是否可撤销（0/1） |
| `undo_of` | INTEGER DEFAULT 0 | 撤销操作指向被撤销记录的行 ID |
| `undo_state` | TEXT | 撤销状态（如 `available` / `undone` / `unreversible`） |
| `meta_json` | TEXT DEFAULT `'{}'` | 扩展元数据 JSON（哈希、来源/目标、回滚快照引用等） |

索引：

- `idx_operation_logs_ts(ts_ns DESC, id DESC)`
- `idx_operation_logs_source_ts(source, ts_ns DESC, id DESC)`
- `idx_operation_logs_host_ts(host_id, ts_ns DESC, id DESC)`
- `idx_operation_logs_batch(batch_id, ts_ns ASC, id ASC)`
- `idx_operation_logs_undo_of(undo_of)`

兼容视图：`mcp_audit_logs` 从 `operation_logs WHERE source='mcp'` 投影出原分支列名（`action AS tool_name`、`result AS decision` 等），供旧查询/诊断只读访问。

### Store API

```go
id, err := st.InsertOperation(ctx, store.OperationRecord{
    Source: store.OperationSourceFileops, HostID: "local", Path: dst, Action: "move",
    ParamsSummary: "src=/a dst=/b", Result: "success", BatchID: "batch-7", Undoable: true,
    MetaJSON: `{"snapshot":"trash/..."}`,
})
recs, err := st.ListOperations(ctx, store.OperationFilter{
    Source: "fileops", HostID: "local", PathPrefix: "/Users/me", Since: since, Limit: 100,
})
rec, ok, err := st.GetOperation(ctx, id)
batch, err := st.ListOperationsByBatch(ctx, "batch-7") // 时间正序，便于逆序回滚
ok, err := st.SetOperationUndoState(ctx, id, "undone")
err = st.PruneOperations(ctx, 5000)            // 全局保留最近 N 条；<=0 清空
removed, err := st.PruneOperationsBefore(ctx, cutoff) // 删除早于 cutoff 的行
```

- 写入时 `source` 小写归一化并校验，`action` 必填；空 `risk_level`/`meta_json` 回填 `L0`/`{}`，空时间取当前时间。
- `OperationFilter` 支持 `Source`、`HostID`、`Action`、`Result`、`BatchID`、`PathPrefix`（LIKE 通配符已转义）、`Since`/`Until`、`Limit`（默认 50，上限 500）与 `Offset`。
- 兼容适配：`InsertMCPAuditLog` / `ListMCPAuditLogs` / `PruneMCPAuditLogs` 读写 `source='mcp'` 的行；MCP prune 不会影响其他来源。

## 6. 从 MCP 分支的映射

来源分支：`origin/feat/mcp-file-gateway-2026-12-24`。

| 分支文件/符号 | 本模块位置 | 说明 |
|---|---|---|
| `internal/mcp/policy/guard.go` | `internal/policy/guard.go` + `internal/mcp/policy/guard.go` | 核心守卫去掉 `provider`/`search`/`MCPConfig` 依赖，改用字符串 host ID 与 `PolicyConfig`；MCP 薄层保留原 API、错误别名与 WeChat 开关 |
| `internal/mcp/policy/denylist.go` | `internal/policy/denylist.go` | 分类、控制面、敏感路径与例外逻辑保持原语义 |
| `internal/mcp/policy/s3path.go` | `internal/mcp/policy/s3path.go` | S3 显示/内部路径转换属于 MCP/Provider 适配，留在兼容层 |
| `internal/mcp/policy/policy_test.go` | `internal/policy/policy_test.go` + `internal/mcp/policy/policy_test.go` | 分支原测试验证薄层兼容；核心测试新增命令守卫覆盖 |
| `internal/config/mcp.go` | `internal/config/policy.go` + `internal/config/mcp.go` | 抽出 `PolicyConfig`/`PolicyHostRule`/`ExecConfig`；`MCPConfig` 保留分支字段与别名并复用归一化 |
| `internal/config/mcp_test.go` | `internal/config/policy_test.go` + `internal/config/mcp_test.go` | 原 MCP TOML 测试保留，补充 Policy/Exec 测试 |
| `internal/store/mcp_audit.go` + `mcp_audit_logs` 表 | `internal/store/operation_logs.go`（规范实现）与 `internal/store/mcp_audit.go`（兼容） | 统一写入 `operation_logs`；旧 MCP API 作为 `source='mcp'` 适配器 |
| `internal/store/store.go` schema v10→v11 | `internal/store/store.go` schema v11 | 新建 `operation_logs` + 索引 + `mcp_audit_logs` 视图；v10 数据库无损升级 |
| `internal/store/mcp_audit_test.go` | `internal/store/operation_logs_test.go` + `internal/store/mcp_audit_test.go` | 保留分支兼容测试，并新增统一存储、过滤、批量/撤销、迁移测试 |
| `internal/mcp/server.go` 审计调用 | V1-24 接入时改用 `InsertOperation(Source: mcp)`（或继续调用兼容方法） | 不依赖具体 MCP 协议类型 |

## 7. 接入方式

- **V1-12 操作日志与回滚**：所有可撤销写操作写 `operation_logs`（`source=fileops/transfer/sync`），使用 `batch_id` 关联批量操作、`undoable` 标记可撤销、`undo_state` 记录状态；回滚本身写一条记录并通过 `undo_of` 指向原记录，使用 `ListOperationsByBatch` / `ListOperations` 查询，`PruneOperationsBefore` 做保留期清理。
- **V1-14 Provider Exec**：使用 `config.Config.Policy.Exec` 与 `policy.Guard.CheckCommand`/`EvaluateCommand`；每次执行写 `OperationRecord{Source: OperationSourceExec, HostID, Path: workdir, Action: "exec", ParamsSummary: command, Result, ...}`。
- **V1-24 MCP**：继续使用 `internal/mcp/policy` 兼容层或直接迁移到 `internal/policy` + `config.PolicyConfig`；调用记录通过 `InsertOperation` 或 `InsertMCPAuditLog` 写入，`mcp_audit_logs` 视图保持只读兼容。
