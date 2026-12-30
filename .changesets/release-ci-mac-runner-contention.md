---
issue: 578
---
修复每日发版 CI 中 macOS Runner 资源抢占与瞬时失败卡点。

合并 Release Gate 中的 macOS 单测、打包 E2E（含 Spotlight）与 iOS 模拟器测试到同一 macOS Runner，移除 `main` 推送时与 Release Gate 重复争抢的 CI 触发，修复 `build-release.yml` 在 macOS Runner `abandoned` 超时后误执行 `publish` 报错的问题，并为 `release-pr.sh` 与 `release-schedule.sh`（覆盖 Release Gate 与正式发布）补充增量 `gh run rerun --failed` 自动重试。
