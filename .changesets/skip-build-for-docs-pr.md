---
issue: 234
---
纯文档 PR 自动跳过构建、单测与 Alpha 打包流程。

- 在 `ci.yml` 增加前置 `changes` 路径检测：当 `feat/**` / `fix/**` 分支相对 `origin/main` 仅变更 `*.md`、`docs/**`、`.changesets/**`、`.agents/**`、`.cursor/**` 或 `LICENSE` 时，自动跳过多端构建、单测、轻量 E2E 与 Alpha 打包；
- `pr-gate` 在纯文档 PR 下允许跳过的构建/测试项并继续校验 `changeset-check`，`main` 与 `Release Gate` 仍固定全量执行。
