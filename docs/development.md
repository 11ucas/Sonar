# 研发与发布流程

## 研发流程

开发按 `AGENTS.md` 里的顺序走：先建 Issue，问题修复选 Bug，功能或优化选 Feature。再从最新的 `main` 开 `feat/<功能>-YYYY-MM-DD` 分支，做完并测试后新增 `.changesets/<功能>.md`。涉及桌面多端的改动还需要按 `docs/multi-platform-testing.md` 完成 Windows、Ubuntu、macOS 验证并提交测试报告与证据，报告结论和链接会同步到 PR 与 Issue。推送到远端后，Actions 自动开 PR（正文含 `Closes #<issue>`）并按改动范围运行 CI；需要 Alpha 成品包时在 PR 评论 `/alpha <平台>` 按需构建。PR 合并后 Issue 自动关闭。

## 自动构建与发布（GitHub Actions）

- **`feat/<功能>-YYYY-MM-DD` 分支**：CI 按改动路径只运行受影响的检查，并汇总到 `pr-gate`，默认不自动打包。`pr-gate` 通过后，可在 PR 评论 `/alpha macos`、`/alpha windows`、`/alpha linux`、`/alpha android` 或 `/alpha all`（仅仓库写权限成员可用）按需构建并发布到 [Alpha 下载页](https://mysonar.app/alpha/)（GitHub Pages 展示索引，构建产物与 `alphas.json` 托管在 GitHub `alpha-builds` 分支，版本号为 `v<next>-alpha.<功能>.<sha>`），完成后在 PR 下评论实际构建平台的直达链接；**不创建 Release 或 tag**。版本号里的分支标识不含日期。只有请求 macOS 时才会占用 macOS 打包 runner，Linux / Windows / Android 构建使用 Ubuntu runner。
- **正式版**：GitHub Releases 只放正式版；Alpha 测试构建不进入 Releases。应用「关于」页也从 Alpha 下载页读取各功能分支的最新构建。
- **合并到 `main` 分支**：不打正式版。有未发布的 changeset 时，Actions 会开或更新 `release/next` PR，正文是这一批的更新日志。
- **每天下午 6 点（上海时间）**：`release/next` 里还有待发布的变更时，Actions 会合并这个 PR 并发布。没有变更就不发布。版本按 `VERSION` 与最新稳定标签递增（如 `v0.3.0` → `v0.3.1`），构建全平台产物 + `SHA256SUMS.txt`，作为正式 **Latest Release**。更新日志收录上一个稳定标签之后新增的 `.changesets/` 说明。升大版本或中版本时，更新根目录 `VERSION`。

## v1 集成分支（RELEASE_BASE）

仓库变量 `RELEASE_BASE` 默认是 `main`。v1.0 开发期把它设为 `release/v1.0` 后：

- `Open PR` 把 `feat/`、`fix/` 分支的 PR 开向该分支，PR 正文用 `Refs #N`（不自动关闭 Issue）；
- `Changeset`、`CI` 的 diff 基线和 Alpha 说明的 changeset 收集都改为相对 `origin/<RELEASE_BASE>`；
- 每日发版仍只监听 `main`，集成分支上的合并不发布。

发布前恢复变量为 `main` 并把集成分支合回 `main`（见 `docs/v1-roadmap.md`）。
