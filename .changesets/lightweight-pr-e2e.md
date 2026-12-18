---
issue: 230
---
降低本地多端验证成本：PR CI 复用三端轻量 E2E，取消每 PR 强制开 VMPal。

- `ci.yml` 在已有的 Linux / macOS / Windows 单测 Runner 中顺手执行 `tests/e2e` 核心套件，零额外排队且自动完成三端基础 E2E 回归；
- 更新 `AGENTS.md`、`docs/multi-platform-testing.md` 与 `packaging/changesets.sh`，日常 PR 免开 VMPal 且不再强制提交截图进 Git，仅涉及 OS 原生特性时按需下载 Alpha / Pre-version 成品包在 VMPal 验证。
