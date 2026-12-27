# Mount（系统磁盘挂载）

Sonar 可以把 **S3** 与 **Sonar Connect / Daemon** 设备挂载为系统原生磁盘，让访达、资源管理器、终端和其他应用像访问本地磁盘一样访问远端文件。本功能默认关闭，由用户在「设置 → 挂载」中手动开启。

## 平台支持

| 平台 | 系统要求 | 原生依赖 | 说明 |
|---|---|---|---|
| macOS | **macOS 26 或更高版本** | FSKit 文件系统扩展 | 随 Sonar.app 签名/公证分发，在系统设置中启用；macOS 13–15 不提供 Mount |
| Windows | Windows 10 / 11 | **WinFsp** | 不随 Sonar 静默安装；在设置中开启开关时引导安装官方 WinFsp |
| Linux | 内核 FUSE + FUSE3 | `fuse3`（`fusermount3`） | 普通用户可挂载/卸载，无需 root |
| Android / iOS | — | — | 不提供 Mount |

## 启用步骤

### 1. 打开总开关

进入 **设置 → 挂载**，打开「启用磁盘挂载」。默认关闭。

- **macOS 26+**：按提示在「系统设置 → 通用 → 登录项与扩展 → 文件系统扩展」启用 Sonar Mount，然后返回设置点击「重新检测」。
  - 如果打开 Sonar 的扩展详情后开关点击无反应或自动弹回，请切换到「按类别」，进入「文件系统扩展」分类启用 Sonar Mount。macOS 26 的「按 App」开关存在系统缺陷（`LoginItems-Settings` 缺少 `com.apple.private.LiveFS.connection` entitlement，请求会被 `fskitd` 以 EPERM 拒绝），不是签名或扩展本身的问题。
  - 扩展随 `Sonar.app/Contents/PlugIns/SonarFSKit.appex` 分发（bundle id `com.11ucas.sonar.mountfs`），由 `packaging/macos/build-fskit.sh` 使用 macOS 26+ SDK 构建，并以 ExtensionKit 的 `_NSExtensionMain` 作为入口；正式包需 Developer ID Application 签名、Hardened Runtime、公证与装订。
  - `com.apple.developer.fskit.fsmodule` 是受限 entitlement：Developer ID 分发必须把包含该 entitlement 的 provisioning profile 放入 appex 的 `Contents/embedded.provisionprofile`，构建时可通过 `SONAR_FSKIT_PROVISIONING_PROFILE=/path/to/profile.mobileprovision` 自动嵌入。缺少匹配 profile 时扩展会被 AMFI 拒绝（`No matching profile found`）。appex 的签名 entitlements 还需包含与 profile 一致的 `com.apple.application-identifier` 与 `com.apple.developer.team-identifier`。CI 正式/Pre-version/Alpha 构建可在仓库 Secrets 中配置 `SONAR_MACOS_FSKIT_PROFILE_B64`（对应 App ID `com.11ucas.sonar.mountfs` 的 Developer ID profile base64），`ci-signing.sh` 会解码并自动传入构建。
  - 设置页与 `sonar mount doctor` 通过随包的 `sonar-fskit-probe`（`FSClient.fetchInstalledExtensions`）判断扩展是否已在系统设置启用，旧包回退到 `pluginkit` 检测。
  - 挂载时 Sonar 在 `~/Library/Containers/com.11ucas.sonar.mountfs/Data/tmp/sm-*` 创建权限为 `0700` 的会话目录，写入 `mount.json`（会话 token、卷名、本地 IPC socket 路径）并通过 `/sbin/mount -F -t sonarmount` 交给 FSKit 扩展；该目录位于 FSKit 扩展的沙盒容器内，扩展可连接其中权限为 `0600` 的 Unix Socket 与 Go `mountfs` 核心通信，不监听 TCP。
  - 扩展需要启用 `Sonar Mount` 文件系统扩展；若未启用，`sonar mount doctor` 会说明原因并给出系统设置路径。
- **Windows**：
  1. 打开主开关时若未检测到 WinFsp，会弹出说明与许可提示；
  2. 点击「打开官方下载」，从 https://winfsp.dev/rel/ 安装官方 WinFsp（会触发 UAC，不需要重启）；
  3. 安装完成后回到 Sonar 点击「重新检测」，就绪后自动启用。
  - Sonar 不会静默安装或自动卸载 WinFsp。关闭 Sonar 的挂载开关只会卸载 Sonar 创建的挂载，不会卸载系统上的 WinFsp。
- **Linux**：安装 `fuse3`（例如 `sudo apt install fuse3` 或发行版对应包），确认 `/dev/fuse` 可用后点击「重新检测」。

可随时执行依赖自检：

```bash
sonar mount doctor
```

输出包含 `platform`、`component`、`supported`、`ready`、`detail`、`action` 与官方安装链接（如有）。未就绪时退出码为 1。

### 2. 挂载设备

```bash
# 挂载整个设备（使用设备 ID 或显示名称，子路径默认 /）
sonar mount <device> <mountpoint>

# 只挂载设备下的某个子路径
sonar mount "<device>:/photos/2026" <mountpoint>

# 强制只读挂载（默认在 provider 可写时开启可写挂载）
sonar mount --read-only <device> <mountpoint>

# 也可直接使用独立 helper 二进制
sonar-mount mount <device> <mountpoint>
```

- `mountpoint` 必须是已存在的目录，且不能是文件系统根目录。
- 挂载默认跟随 provider 能力：可写设备默认允许写入（本地暂存 + 提交），只读连接自动只读；`--read-only` 可强制只读。
- 主开关关闭时命令会明确拒绝并提示先到「设置 → 挂载」开启。
- 设备名为模糊匹配：优先精确匹配设备 ID，其次忽略大小写匹配显示名称；重名时需使用设备 ID。

### 3. 查看与卸载

```bash
sonar mount list          # 查看当前 Sonar 挂载
sonar mount list --json   # JSON 输出
sonar unmount <mountpoint>
sonar unmount --force <mountpoint>   # 强制/惰性卸载
```

在「设置 → 挂载」关闭主开关时，Sonar 会先卸载当前全部 Sonar 挂载，再关闭功能；若卸载失败会保留开启状态并显示错误。

## 可写行为与限制

- 写入采用 **本地 copy-on-write 暂存**：打开写入时在本地暂存区创建副本，读取会看到最新写入内容。`fsync` / `flush` / 关闭 / 重命名 / 卸载前提交到远端。
- **冲突保护**：
  - Sonar Connect / Daemon：覆盖时校验捕获的修改时间（`WriteFile(expectedModTime)`），mtime 变化返回冲突；
  - S3：优先使用 ETag 条件写（`If-Match` / `If-None-Match`）；不支持条件写的兼容端点按现有 Sonar S3 行为做 HEAD 预检；
  - 冲突或提交失败时**绝不静默覆盖**，错误会返回给调用方，暂存内容与恢复元数据保留在本地暂存目录。
- **S3 限制**：S3 没有原子重命名/移动，v1.0 在 S3 挂载上执行重命名/移动会返回 `ENOTSUP`（不支持）；只读 S3 连接保持只读。
- **暂存配额**：默认每个挂载 1 GiB（可配置）；超限返回明确的空间不足错误（适配层映射 `ENOSPC`）。
- **崩溃恢复**：异常退出后重新启动同一挂载会识别残留的脏暂存文件，提供清理/恢复提示（`sonar mount` 状态与内部恢复记录）；清理不会影响远端内容。

## 只读缓存与性能

- 元数据/目录短缓存（默认 TTL 5 秒，LRU 上限 4096 条目 / 16 MiB）；分块读取缓存默认块 2 MiB、总上限 48 MiB；默认顺序预读 2 块、每挂载最多 4 个并发 provider 请求、单次操作超时 30 秒、瞬态错误最多重试 2 次。
- 目标门禁：顺序读 ≥ 直连 provider 的 80%，Connect 局域网 256 MiB 文件 ≥ 50 MiB/s，Stat 缓存命中 p95 < 2 ms，1,000 条目目录冷列举 p95 < 2 s，挂载可读 < 5 s，空闲内存 ≤ 128 MiB/挂载。完整指标见 [Mount Spike 决策文档](mount-spike.md)。
- 2026-12-27 实测基线：VFS 顺序读达直连 provider 的 **110%**（无预读保守测量），Stat 缓存命中 p95 **0.459 µs**，冷 Stat p95 **5.96 µs**，1,000 条目目录冷列举 p95 **3.52 ms**，核心读取就绪 **384 µs**；macOS 26+（官方签名/公证包）、Windows WinFsp 与 Linux fuse3 三端真实挂载读写测试通过，三端 100 次挂载/卸载无残留；真实 Connect 局域网 256 MiB 顺序读 Linux **357.05 MiB/s**、Windows **235.69 MiB/s**，Linux 空闲 30s RSS **57,812 KiB**、CPU **0.00%**；真实 S3 测试桶挂载与 60m soak（按用户决定替代完整 24h）通过。详细数据与剩余说明见 Spike 文档。
- 验证命令：`go test ./internal/mountfs ./internal/mountcli`、`go test -run TestMountKillCriteriaBaseline -v ./internal/mountfs`；实机挂载分别在对应平台运行 `-tags livefskit` / `livewinfsp` / `livefuse` 的 `TestLive*` 测试，Windows 循环测试需 `SONAR_WINFSP_LIVE_CYCLES=100`；真实 S3 凭据挂载运行 `-tags lives3` 的 `TestLiveOSMountS3`（凭据按 AGENTS.md 从 1Password 注入），Connect 局域网吞吐/空闲采样运行 `-tags liveconnect` 的 `TestLiveOSMountConnectLAN`（设置 `SONAR_CONNECT_INVITE_URL`、`SONAR_CONNECT_REMOTE_DIR`、可选 `SONAR_CONNECT_IDLE_SECONDS=30`）；长时间稳定性可运行 `SONAR_MOUNT_SOAK_DURATION=24h go test -tags mountsoak -run TestMountSoak -timeout 0 -v ./internal/mountfs`（短时可用 60m）。

## 排查

| 现象 | 处理 |
|---|---|
| `disk mounting is disabled` | 先到「设置 → 挂载」开启主开关 |
| `device "..." not found` | 用 `sonar mount list` 不存在时，查看 Sonar 设备列表确认设备 ID/名称与 S3/Connect 类型 |
| `fuse3/fusermount3 is required` / `/dev/fuse is unavailable` | 安装发行版 `fuse3` 包并确认 FUSE 内核模块可用 |
| Windows 未检测到 WinFsp | 从 https://winfsp.dev/rel/ 安装官方 WinFsp 后点击「重新检测」 |
| macOS 提示 macOS 26 以下不支持 | Mount 仅支持 macOS 26+；Sonar 其余功能仍可在 macOS 13+ 使用 |
| macOS 提示 FSKit 扩展未启用 / 找不到 `SonarFSKit.appex` | 确认运行的是包含 FSKit 扩展的 Sonar.app（正式签名/公证包或本机用 macOS 26+ SDK 构建），并在「系统设置 → 通用 → 登录项与扩展 → 文件系统扩展」启用 Sonar Mount 后重试；若「按 App」中的开关无反应，改到「按类别 → 文件系统扩展」启用。`SONAR_REQUIRE_FSKIT=1` 可在构建时强制要求生成扩展 |
| macOS 挂载失败并提示 `/sbin/mount -F` 错误 | 检查系统是否支持 FSKit 与扩展是否已启用；查看 `log stream --predicate 'process == "SonarFSKit"'` 获取扩展日志 |
| 写入冲突 | 远端文件在打开后已被修改；重新打开文件并在确认后再次写入，暂存数据不会自动覆盖远端 |
| 卸载失败 | 关闭占用挂载点的应用后重试；必要时使用 `sonar unmount --force <mountpoint>` |

> WinFsp 是 Bill Zissimopoulos 的独立开源项目（GPLv3 含 FLOSS 例外），Sonar 仅检测并引导到官方安装页面。
