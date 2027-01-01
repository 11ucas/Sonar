# Mount 技术选型 Spike 与 go/no-go 结论

> 对应 Issue：v1.0 路线图 V1-30 / [#423](https://github.com/11ucas/Sonar/issues/423)
> 决策日期：2026-12-26 · 决策：**GO**（受限于下述平台与门禁条件）
> 目标：把 S3 与 Sonar Connect 设备挂载为系统原生磁盘（只读 + 可写），复用 Sonar 现有 provider、缓存与冲突模型。

## 1. 结论摘要

**GO：Mount 只读与可写能力全量进入 v1.0**，按平台限定边界：

| 平台 | 方案 | 最低要求 | 依赖获取方式 |
|---|---|---|---|
| macOS | FSKit 文件系统扩展（App Extension）+ Go helper IPC | **macOS 26+** | 随 Sonar.app 签名/公证分发；用户在系统设置启用 File System Extension |
| Windows | WinFsp + 独立 `sonar-mount.exe` helper | Windows 10/11 | **默认关闭**；用户在「设置 → 挂载」打开开关时引导安装官方 WinFsp（UAC，不静默安装） |
| Linux | 纯 Go `github.com/hanwen/go-fuse/v2` + FUSE3 | 内核 FUSE + `fusermount3` | 用户安装发行版 `fuse3` 包；无需 root |

关键决策：
- Mount 不再作为 1.0 之后期权；#423（Spike）/ #424（只读）/ #425（可写 + 缓存 + 冲突）均为 v1.0 P1。
- macOS 13–15 不提供 Mount，但 Sonar 主程序继续支持 macOS 13+；macOS 上不使用 kext / 不要求 Recovery Mode。
- Windows 不静默安装内核驱动；设置页主开关默认关闭，开启时检测 WinFsp 并引导官方下载安装。
- 核心是 OS 无关的 `internal/mountfs`，平台适配层保持薄；主 Sonar 二进制维持 `CGO_ENABLED=0`，如 WinFsp 绑定需要 CGO 仅隔离在独立 helper。

## 2. 平台可行性与门槛

### macOS 26+ · FSKit
- 事实基线：FSKit 于 macOS 15.4 提供，但远程/URL 资源类型（`FSGenericURLResource` / `FSPathURLResource`）自 macOS 26 才可用；因此 Mount 功能限定 macOS 26+。
- 采用 FSKit App Extension 嵌入 `Sonar.app/Contents/PlugIns`（bundle id `com.11ucas.sonar.mountfs`），通过 `FSPathURLResource` + `/sbin/mount -F -t sonarmount` 挂载；扩展从安全作用域目录读取 `mount.json`，通过目录内本地 Unix Socket（`0700` 会话目录、每次挂载随机 token 鉴权）与 Go `mountfs` 核心通信，不暴露 TCP、不使用 macOS 27 才提供的 `FSClient.mountSingleVolume`。
- 启用路径：授予扩展权限后在「系统设置 → 通用 → 登录项与扩展 → 文件系统扩展」中打开 Sonar Mount，无重启、无 kext、无 Recovery。
- 分发要求：Developer ID Application 签名、Hardened Runtime、entitlements（扩展 `com.apple.developer.fskit.fsmodule` + App Sandbox + network client）、Apple 公证与装订；`packaging/macos/build-app.sh` 调用 `build-fskit.sh` 构建并签名 `SonarFSKit.appex`（需要 macOS 26+ SDK，`SONAR_REQUIRE_FSKIT=1` 可强制校验）。
- **真实签名包验收（2026-12-27）**：本机 macOS 27.3.1 使用 Developer ID Application + Hardened Runtime 签名并嵌入匹配的 Developer ID provisioning profile（App ID `com.11ucas.sonar.mountfs`），`notarytool` 公证 Accepted、`stapler validate` 通过；在系统设置「按类别 → 文件系统扩展」完成启用/停用，`sonar mount doctor` 返回 `ready: yes`，`TestLiveFSKitMountReadWrite` PASS（含创建、覆盖、截断与目录重命名），100 次 mount/unmount 循环 PASS（13.42s），无残留挂载或会话目录。
- 说明：macOS 26 的「按 App」扩展开关存在 Apple 缺陷（`fskitd` 以 EPERM 拒绝请求），文档与验收统一使用「按类别 → 文件系统扩展」；CI `Alpha On Demand` 因仓库约 14GB 的全量 checkout 在 prepare 阶段超时，无法产出 Alpha 包，本次以本地等价的官方签名/公证包完成验收。
- **Alpha On Demand 修复与复验（2026-12-27）**：`alpha.yml` prepare 与 `build-release.yml` publish 改为 `filter: blob:none` + 稀疏检出（仅 `packaging` / `.changesets`），消除全量历史 checkout 超时；PR #547 触发的 Alpha 构建产出了 macOS arm64/amd64 包，Developer ID Application 签名、嵌入 FSKit provisioning profile、`notarytool` Accepted、`stapler validate` 与 Gatekeeper 验收均通过。

### Windows 10/11 · WinFsp
- WinFsp 支持 Windows 7–11、x86/x64/ARM64；本次使用独立 `sonar-mount.exe`，主程序保持 `CGO_ENABLED=0`。
- WinFsp 许可是 GPLv3 + FLOSS exception：需要保留版权声明与项目链接；不把驱动嵌进主程序、不静默安装；设置页打开官方下载页（https://winfsp.dev/rel/）。
- 设置页流程：主开关默认关 → 用户开启时检测 → 未安装弹出引导（说明依赖与许可）→ 用户点击「打开官方下载」→ 安装后点「重新检测」→ 就绪后启用；关闭开关卸载 Sonar 全部挂载但**不卸载系统 WinFsp**。
- **真实挂载验收（2026-12-27）**：VMPal Windows 11 26H2 ARM64 + WinFsp 2.2.26323 SxS（普通用户）中 `TestLiveWinFspMountReadWrite` PASS（0.20s），`TestLiveWinFspMountUnmountCycles` **100 次 mount/unmount PASS（11.68s）**；修复了可写挂载所需的 `-o uid=-1,gid=-1,AddWriteEAAccess`、可写 stat mode（目录 0777 / 文件 0666，只读保持 0555/0444）以及 Getattr/Readdir 叠加尚未关闭的暂存文件，使新建、覆盖、截断、重命名、删除与目录操作内容一致。
- **真实 S3 凭据与 Connect 局域网复验（2026-12-27）**：Aliyun OSS 测试桶通过 1Password 读取凭据执行 `TestLiveOSMountS3`（FUSE3 2.25s / WinFsp 2.69s）PASS，覆盖真实远端读、创建、覆盖与删除；经官方 Connect 中继配对、同局域网直连后，256 MiB 文件顺序读 **235.69 MiB/s**（≥ 50 MiB/s）PASS。
- 风险：CGO/WinFsp 辅助构建、NSIS/便携包打包和 SignPath 签名仍需在 Windows CI 持续覆盖；WinFsp 安装依赖用户主动完成，不静默安装驱动。

### Linux · go-fuse v2
- `github.com/hanwen/go-fuse/v2`（v2.12.1）为纯 Go FUSE 协议实现，保持 `CGO_ENABLED=0`；普通用户通过 `fusermount3` 挂载/卸载，无需 root。
- 缺失 `fuse3` / `/dev/fuse` 时 `sonar mount doctor` 与设置页给出安装提示。
- **真实挂载验收（2026-12-27）**：Ubuntu 26.04.1 LTS（VMPal，fuse3，`/dev/fuse` 可用）中 `TestLiveFUSEMountReadWrite` PASS（读取、写入、覆盖、截断、mkdir、文件/目录重命名、删除、rmdir、卸载及 provider 内容校验），100 次 mount/unmount 循环 PASS（0.35s），无残留挂载内容；同时修复了 go-fuse 重命名后 inode 仍使用旧路径的问题（改为从 inode 层级动态解析当前路径）。
- **真实 S3 凭据与 Connect 局域网复验（2026-12-27）**：Aliyun OSS 测试桶 `TestLiveOSMountS3` PASS（2.25s，覆盖真实远端读、创建、覆盖与删除）；经官方 Connect 中继配对、局域网直连后，256 MiB 文件顺序读 **357.05 MiB/s**（≥ 50 MiB/s）PASS；挂载进程空闲 30s 采样 **RSS 57,812 KiB（56.5 MiB）**、**CPU 0.00%**（分别满足 ≤128 MiB / <1%）。
- 风险最低，作为首条打通与性能基线平台。

## 3. 核心架构

```text
FUSE / WinFsp / FSKit
        │
        ▼
平台薄适配层（Node/Attr/Read/Write → errno）
        │
        ▼
internal/mountfs（OS 无关 VFS）
  ├─ S3 / Connect provider 路径映射（S3 d-/f- 编码与虚拟 POSIX 路径）
  ├─ 元数据/目录缓存：短 TTL、singleflight、LRU 条目与字节上限
  ├─ 分块读取缓存：2 MiB 默认块、跨块随机读、顺序预读、并发上限、超时重试
  ├─ 可写后端：Connect CreateFile/WriteFile(expectedModTime)、S3 Upload(ETag)
  └─ 本地暂存：copy-on-write、fsync/flush/close 提交、配额、崩溃恢复
        │
        ▼
现有 provider.FileProvider（S3 / Sonar Connect Daemon）
```

### 路径与只读语义
- 虚拟路径为绝对 POSIX 路径，拒绝 `..`、NUL 与非法组件；支持挂载设备子路径（`device:/sub/path`）。
- S3 provider 使用 `d-* / f-*` 编码路径：`/a/b.txt` → `/d-a/f-b.txt`，目录 `/a/b` → `/d-a/d-b`；根 `/` 保持 `/`。
- 只读权限：目录 `0555`、文件 `0444`；只读 S3 连接自动保持只读。

### 缓存与并发
- 元数据/目录缓存默认 TTL 5s，最大 4096 条目 / 16 MiB；文件块默认 2 MiB，共享缓存上限 48 MiB；每挂载默认最多 4 个并发 provider 操作，单次操作超时 30s，瞬态错误最多重试 2 次；默认顺序预读 2 块。
- 缓存总预算约 64 MiB/挂载，低于 128 MiB/挂载的验收上限。

### 可写语义（2026-12-26 补充）
- **Connect / Daemon**：创建走 `SafeFileProvider.CreateFile`（独占）；覆盖走 `WriteFile(expectedModTime)`，mtime 不匹配返回 `provider.ErrConflict`；建目录 `MkdirSingle`；重命名 `RenameNoReplace`；删除走 `RemoveSingle`，不递归删除。
- **S3**：创建/覆盖走 `Upload`，创建用空 ETag（`If-None-Match`/HEAD 预检），覆盖要求捕获的 ETag（`If-Match`/HEAD 预检）；只读连接拒绝写入；**重命名/移动返回 `ErrUnsupported`（POSIX ENOTSUP）**，不做非原子复制+删除降级。
- **本地暂存**：打开写入建立 copy-on-write 暂存文件；已有文件按需拉取；读取返回暂存内容（read-your-writes）；`fsync`/`flush`/`Close` 前通过上述后端提交；冲突或失败保留暂存与恢复元数据并返回错误；成功后失效对应父目录元数据与分块缓存。
- **配额**：暂存默认上限 1 GiB，超限返回 `mountfs.ErrNoSpace`（适配层映射 ENOSPC）；崩溃/强杀后的 `.meta.json + .data` 残留可由新进程发现（`RecoveredStaging`）并清理（`DiscardStaging`）。

## 4. 量化 Kill Criteria

### 安装与权限门槛
- macOS 26+：FSKit 扩展启用 ≤ 2 步，无重启、无 Recovery、无 kext；
- Windows：默认关闭；用户主动开启后引导官方 WinFsp，最多一次 UAC、无需重启、安装后自动检测成功；
- Linux：仅需系统 fuse3 包且无需 root。
- 任一平台不满足 → 在 G0/G2/G3 评估排除该平台或上报；三端多数不满足 → Mount 整体 no-go。

### 性能下限（对同一 provider 直连测试对照）
- 顺序读吞吐 ≥ 直连 `provider.OpenRead` 的 **80%**；
- Connect 局域网 256 MiB 顺序读 ≥ **50 MiB/s**；
- Stat 缓存命中 p95 < **2 ms**，冷 Stat p95 < **1 s**；
- 1,000 条目目录冷列举 p95 < **2 s**；
- 发起挂载到可读 < **5 s**；
- 空闲内存 ≤ **128 MiB/挂载**，空闲 CPU < **1%**。

#### 实测基线（2026-12-27）

VFS 指标由 `go test -count=1 -v -run TestMountKillCriteriaBaseline ./internal/mountfs` 在无 OS 挂载层的 in-memory provider 上测量（顺序读受限速 provider 对照、关闭预读，取中位数）；三端真实挂载由各自 `live*` 测试在 VMPal 实机验证。

| 指标 | Kill Criteria | 实测结果 | 结论 |
|---|---|---|---|
| 顺序读吞吐 / 直连 `provider.OpenRead` | ≥ 80% | **110%**（直连 82.4 MiB/s，挂载 90.9 MiB/s，16 MiB 文件，`ReadAheadChunks=0` 保守测量） | PASS |
| Connect 局域网 256 MiB 顺序读 | ≥ 50 MiB/s | **Linux FUSE3 357.05 MiB/s；Windows WinFsp 235.69 MiB/s**（Mac 主机官方 Connect 中继配对、局域网直连，256 MiB 文件） | PASS |
| Stat 缓存命中 p95 | < 2 ms | **0.459 µs** | PASS |
| 冷 Stat p95 | < 1 s | **5.96 µs** | PASS |
| 1,000 条目目录冷列举 p95 | < 2 s | **3.52 ms** | PASS |
| 发起挂载到可读 | < 5 s | VFS 核心读取就绪 **384 µs**；三端 live 测试（挂载 + 读写 + 卸载）macOS 0.70s、Windows 0.20s、Linux 0.01–0.02s | PASS（OS live 总时延远低于门禁） |
| 100 次 mount/unmount 无残留 | 100 次通过 | macOS 100 次 13.42s PASS；Linux 100 次 0.35s PASS；Windows 100 次 11.68s PASS | PASS |
| 空闲内存 / 缓存预算 | ≤ 128 MiB/挂载 | 默认缓存预算约 64 MiB；Linux 挂载进程空闲 30s 采样 **RSS 57,812 KiB（56.5 MiB）**；60m soak 缓存 147,651 bytes，暂存清空 | PASS |
| 空闲 CPU | < 1% | Linux 挂载进程空闲 30s 采样 **0.00%** | PASS |
| 24h soak | 无崩溃、卡死、明显内存增长 | 按用户决定以 **60m soak** 代替完整 24h：`SONAR_MOUNT_SOAK_DURATION=60m` × 4 workers，**637,302 ops**，`heap_start=372,584` / `heap_end=12,023,536`，缓存 147,651 bytes，暂存清空；期间无崩溃/内存异常 | 短时验证 PASS（完整 24h 未执行） |

### 稳定性与可写
- 断线/离线在超时内返回明确错误，不永久 hang；
- 100 次 mount/unmount 无残留挂载；
- 24h soak 无崩溃、无系统级卡死、无明显内存增长；
- 外部修改冲突绝不静默覆盖；截断/追加/随机写最终内容校验一致；
- S3 上传失败无半成品对象（multipart abort）；崩溃暂存可识别/清理；超配额返回明确 `ENOSPC`。

## 5. 已完成原型与测试范围

- `internal/mountfs` 只读核心：路径映射、S3/Connect 读取、元数据/目录缓存、分块缓存与预读、重试/离线重连测试通过（macOS 本机 `go test -race ./internal/mountfs`）。
- 可写后端与本地暂存：Connect/S3 写入与冲突前置条件、配额、关闭提交、冲突保留、崩溃恢复与清理测试通过（同一套 `internal/mountfs` 测试）。
- `internal/mountdep` 平台依赖检测（Linux fuse3、Windows WinFsp、macOS 26+ FSKit）纯函数与平台探测实现，单元测试通过。
- `internal/mountcli` / `cmd/sonar-mount`：CLI 参数、主开关门控、resolver、状态文件、doctor、挂载/卸载/列表流程测试通过；Linux/Windows/macOS 交叉编译通过。
- 设置页「挂载」：默认关闭开关、平台状态、Windows 引导安装与重新检测、关闭卸载全部挂载、i18n 与 UI 测试通过。
- macOS 26+ FSKit 扩展与可写回调：Swift 扩展通过 `swiftc -typecheck` 与 appex 构建/签名校验；Go 侧实现 `/sbin/mount -F -t sonarmount` 挂载、会话目录 IPC、Unix Socket 读写/建删/重命名/截断/提交与只读/错误映射，darwin 单元测试通过。
- 三端 live 挂载测试：`TestLiveFSKitMountReadWrite` / `TestLiveFSKitMountUnmountCycles`（macOS 26+）、`TestLiveWinFspMountReadWrite`（Windows + WinFsp）、`TestLiveFUSEMountReadWrite` / `TestLiveFUSEMountUnmountCycles`（Linux + fuse3）；`TestMountKillCriteriaBaseline` 记录性能基线，`TestMountSoak`（`-tags mountsoak`）支持可配置时长/并发 soak。
- 核心稳定性回归：断线/离线、外部修改冲突不静默覆盖、暂存保留与恢复、配额 `ENOSPC`、S3 multipart abort/崩溃恢复、缓存失效与并发刷新由 `internal/mountfs` 与 `tests/e2e/mount_*` 覆盖；修复了写提交后自身元数据缓存未失效以及失效与在途刷新竞争回填旧缓存的问题（`cacheEpoch`），并在 2026-12-27 的 soak 中进一步发现并修复 ListDir/Stat/分块读取在失效后回填旧缓存的问题（`cacheMu` + epoch 双重校验，新增 `cache_race_test.go` 确定性回归测试）。
- 最终复验完成情况（2026-12-27）：
  - 短时 soak（60m × 4 workers，637,302 ops，暂存清空、缓存稳定）PASS；
  - Windows `TestLiveWinFspMountUnmountCycles` 100 次 PASS（11.68s）；
  - 真实 S3 测试桶凭据挂载：Linux FUSE3 PASS（2.25s）、Windows WinFsp PASS（2.69s），覆盖读/创建/覆盖/删除；
  - 真实 Connect 局域网 256 MiB 顺序读：Linux 357.05 MiB/s、Windows 235.69 MiB/s；Linux 空闲 30s RSS 57,812 KiB、CPU 0.00%；
  - CI `Alpha On Demand` 超时修复（blobless + sparse checkout），PR #547 的 Alpha 构建/签名/公证成功。
- 仍需后续按需安排：完整 24h soak（本次按用户决定以 60m soak 替代；如发布前必须 24h，可单独执行 `SONAR_MOUNT_SOAK_DURATION=24h go test -tags mountsoak -run TestMountSoak -timeout 0 -v ./internal/mountfs`）。

## 6. 预估与风险

- 排期：Phase 0 Spike 2 周 → Phase 1 核心+Linux 3 周 → Phase 2 Windows/macOS 适配与打包 4 周（并行）→ Phase 3 只读加固 2 周 → Phase 4 可写/缓存/冲突 5 周 → Phase 5 全量加固 2 周 → Phase 6 发布收尾 2 周；目标 2027-04 中旬发布，含 1–2 周缓冲。
- 最大风险：
  1. macOS 26 FSKit 扩展的签名、公证、系统设置启用与实际挂载稳定性；
  2. Windows WinFsp 辅助构建、安装体验与许可声明；
  3. 可写暂存与 S3 条件写（不同兼容端点条件写能力差异）的冲突语义；
  4. VMPal 三端 E2E 与 Alpha 验收排队时间。

---
后续实现与验收记录将随 M4 子 Issue（#507–#517）与三端 Alpha 复验补充。
