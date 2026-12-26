---
issue: 511
---
新增 macOS 26+ FSKit 挂载扩展：嵌入 Sonar.app 的 SonarFSKit.appex 通过本地 Unix Socket 与 Go 挂载核心通信，支持读写/创建/删除/重命名/截断与只读/冲突错误映射，并补齐 appex 构建、签名与公证接入。

macOS 13–15 继续不提供 Mount；真实签名包的系统扩展启用与 VMPal macOS 26 验收仍需 Apple Developer ID 签名与人工启用扩展后完成。
