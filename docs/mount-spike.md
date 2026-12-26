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
- **Spike 未在真实签名包上完成系统扩展审批**（本机无发布签名身份/审批权限，属于人工启用步骤）；MVP 阶段用 Alpha 包在 VMPal/macOS 26 实机复核，不通过则 macOS 平台 no-go。

### Windows 10/11 · WinFsp
- WinFsp 支持 Windows 7–11、x86/x64/ARM64；本次使用独立 `sonar-mount.exe`，主程序保持 `CGO_ENABLED=0`。
- WinFsp 许可是 GPLv3 + FLOSS exception：需要保留版权声明与项目链接；不把驱动嵌进主程序、不静默安装；设置页打开官方下载页（https://winfsp.dev/rel/）。
- 设置页流程：主开关默认关 → 用户开启时检测 → 未安装弹出引导（说明依赖与许可）→ 用户点击「打开官方下载」→ 安装后点「重新检测」→ 就绪后启用；关闭开关卸载 Sonar 全部挂载但**不卸载系统 WinFsp**。
- 风险：CGO/WinFsp 辅助构建、NSIS/便携包打包和 SignPath 签名需在 Windows CI/VMPal 实测；若 WinFsp 安装需要手工配置驱动/服务多数情况下失败，按 Kill Criteria 评估 Windows 平台 no-go。

### Linux · go-fuse v2
- `github.com/hanwen/go-fuse/v2`（v2.12.1）为纯 Go FUSE 协议实现，保持 `CGO_ENABLED=0`；普通用户通过 `fusermount3` 挂载/卸载，无需 root。
- 缺失 `fuse3` / `/dev/fuse` 时 `sonar mount doctor` 与设置页给出安装提示。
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
- macOS 26+ 实机验证记录（本机 macOS 27.3.1 + VMPal macOS 26.6.2）：已确认系统设置可通过 `sonar-fskit-probe` 检测启用状态；Developer ID 签名的 appex 在启用/启动时被 AMFI 以 `No matching profile found` 拒绝，需 Apple Developer 账号生成包含 `com.apple.developer.fskit.fsmodule` 的 Developer ID provisioning profile 并嵌入后再做真实挂载/性能验收。
- 尚未能在当前开发机自动化验证的部分：macOS 签名包 FSKit 系统扩展启用与真实挂载（需 Apple Developer ID 签名/公证、人工启用扩展与 VMPal macOS 26 虚拟机）、Windows WinFsp 驱动安装与真实挂载、Linux FUSE 需 root 的实机挂载性能；这些必须在 G2/G3/G5 的 VMPal Alpha 验收中按上述指标复核。

## 6. 预估与风险

- 排期：Phase 0 Spike 2 周 → Phase 1 核心+Linux 3 周 → Phase 2 Windows/macOS 适配与打包 4 周（并行）→ Phase 3 只读加固 2 周 → Phase 4 可写/缓存/冲突 5 周 → Phase 5 全量加固 2 周 → Phase 6 发布收尾 2 周；目标 2027-04 中旬发布，含 1–2 周缓冲。
- 最大风险：
  1. macOS 26 FSKit 扩展的签名、公证、系统设置启用与实际挂载稳定性；
  2. Windows WinFsp 辅助构建、安装体验与许可声明；
  3. 可写暂存与 S3 条件写（不同兼容端点条件写能力差异）的冲突语义；
  4. VMPal 三端 E2E 与 Alpha 验收排队时间。

---
后续实现与验收记录将随 M4 子 Issue（#507–#517）与三端 Alpha 复验补充。
