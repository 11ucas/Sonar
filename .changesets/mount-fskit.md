---
issue: 511
---
新增 macOS 26+ FSKit 挂载扩展：嵌入 Sonar.app 的 SonarFSKit.appex 通过本地 Unix Socket 与 Go 挂载核心通信，支持读写、创建、删除、重命名、截断与只读/冲突错误映射，随官方签名公证包分发。

macOS 13–15 继续不提供 Mount，Sonar 其余功能不受影响。
