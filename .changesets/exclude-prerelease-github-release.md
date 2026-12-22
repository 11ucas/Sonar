---
issue: 357
---
pre-release（Pre-version）不再发布到 GitHub Release，改为独立网页下载；GitHub Releases 仅保留正式版。

- 移除 `build-release.yml` 中 `preversion` 渠道创建 GitHub Pre-release 的步骤，改为参照 `alpha-builds` 推送到 `preversion-builds` 分支（默认保留最新 5 个构建）
- 新增 `packaging/preversion-site.sh` 与 `packaging/preversion-site_test.sh`，并在 `pages.yml` 中发布预发包下载页 `/preversion/`
- `preversion` 评论改为链接 `https://mysonar.app/preversion/` 与对应直链下载地址
- `Refresh website release data` 仅在正式版（`main`）发布时触发
- 已清理 GitHub Releases 上现有的 23 个历史 Pre-release（`v0.4.7-rc.*`、`v0.4.8-rc.*`、`v0.4.9-rc.*`）
