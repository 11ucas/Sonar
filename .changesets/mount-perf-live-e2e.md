---
issue: 513
---
补充 Mount Linux FUSE 实机挂载与 100 次挂载卸载回归、Kill Criteria 性能基线和可配置 Soak 测试，修复重命名路径缓存与并发缓存失效问题，并更新三端验收文档。

- 修复 go-fuse 重命名后 inode 使用旧路径导致移动后读取失败，改为按 inode 层级动态解析当前路径。
- 修复写提交后自身元数据缓存未失效、失效与在途刷新竞争回填旧缓存的问题。
- 新增 `TestMountKillCriteriaBaseline`、`TestMountSoak`（`-tags mountsoak`）与 Linux `livefuse` 读写/100 次挂载卸载测试。
- 更新 `docs/mount.md` 与 `docs/mount-spike.md`，记录 macOS 26+ 官方签名/公证包、Windows WinFsp、Linux fuse3 实机验证及性能基线。
