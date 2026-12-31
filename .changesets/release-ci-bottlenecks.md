---
issue: 606
---
修复每日发版 CI 中 macOS Runner 占用与跨流程抢占、hdiutil/Windows 偶发失败及编排超时卡点。

按需编译单切片 iOS Go 核心以大幅缩短 macOS Runner 占用时间，并在 Release Gate 与正式版发布之间共享 macOS Runner 并发组避免跨流程抢占；同时修复 macOS E2E 的 `hdiutil` 瞬时失败、Windows `internal/sync` 竞态失败、发版编排等待窗口过短及全历史 checkout 拉取过慢的问题。
