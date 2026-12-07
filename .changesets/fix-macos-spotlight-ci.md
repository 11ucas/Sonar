---
issue: 50
---
修复 macOS Spotlight CI 在独立测试卷上的索引稳定性。

将 `macos-spotlight` 工作流改为挂载独立空 APFS 卷运行 Spotlight 索引验证，避免整盘冷索引争抢导致超时，并在测试等待期间定期重试 `mdimport`。
