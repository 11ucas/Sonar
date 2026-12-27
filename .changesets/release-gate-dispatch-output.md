---
issue: 557
---
修复每日发版自动重试 Release Gate 时，`gh workflow run` 输出的运行链接混入 run id 导致 schedule 立即失败的问题。
