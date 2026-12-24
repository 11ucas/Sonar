---
issue: 395
---
PR 按改动范围执行 CI；Alpha 构建改为在 PR 评论 `/alpha <平台>` 按需触发，只打包请求的平台，macOS 打包才占用 macOS runner。
