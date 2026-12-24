---
issue: 397
---
v1 集成分支工具链适配：PR 目标分支、changeset/CI 基线与 Alpha 说明可通过仓库变量 RELEASE_BASE 指向集成分支。

默认仍为 main。设置 RELEASE_BASE=release/v1.0 后，功能分支会开向集成分支、diff 基线随目标分支计算，PR 正文使用 Refs #N 而不提前关闭 Issue。
