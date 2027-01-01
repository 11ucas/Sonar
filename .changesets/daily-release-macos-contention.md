---
issue: 634
---
优化每日发版 CI 与 macOS Runner 资源调度：隔离跨工作流并发抢占、提前预启动 iOS 模拟器、并行打包双架构并补充公证/上传瞬时重试。

- 串行化按需 Alpha 与手动 E2E 的 macOS 并发组并与 `release-macos-runner` 隔离，降低 hosted macOS Runner 排队与超时抢占；
- 在 `macos-native-tags` 与 `ios-run-tests.sh` 中提前后台预启动 iOS 模拟器，减少冷启动空等耗时；
- 在互斥锁保护 `hdiutil` 的前提下并行构建与公证 macOS `arm64`/`amd64` 产物，并为 Apple 公证、stapler 与 TestFlight 上传增加瞬时错误退避重试；
- 识别 0-step Runner 启动失败，并在瞬时失败仍可自动重试时跳过过早的 Release Gate 阻断评论。
