---
issue: 606
---
修复每日发版 CI 剩余卡点：缩短 macOS Runner 占用并规避 hdiutil / Windows 偶发失败。

Release Gate 与正式版发布共享 macOS 并发互斥，iOS 按需构建单个切片，macOS E2E 跳过多余的 `.zip`/`.dmg` 打包并对瞬时 `hdiutil` 占用退避重试；修复 Windows 同步测试轮询与历史快照竞态，放宽每日发版等待窗口，并在超时或流水线已被新提交取代时正确提示。
