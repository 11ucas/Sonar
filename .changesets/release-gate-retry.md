---
issue: 551
---
修复每日发版在 Release Gate 因 macOS runner 抢占失败后长期卡住的问题：同一提交的瞬时失败会自动重试，并把重试结果同步回 Release PR 状态。
