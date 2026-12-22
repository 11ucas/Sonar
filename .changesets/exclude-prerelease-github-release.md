---
issue: 357
---
pre-release（Pre-version）不再发布到 GitHub Release，GitHub Releases 仅保留正式版。

- 移除 `build-release.yml` 中 `preversion` 渠道创建 GitHub Pre-release 的步骤，改为上传为 GitHub Actions Artifact（保留 7 天）
- `preversion` 评论改为指向对应 Actions 运行页面，不再链接 GitHub Release 页面
- `Refresh website release data` 仅在正式版（`main`）发布时触发
