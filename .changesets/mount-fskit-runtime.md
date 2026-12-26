---
issue: 542
---
修复 macOS 26+ Sonar Mount 的 FSKit 扩展启动、签名授权与沙盒 IPC 路径，使真实系统挂载可正常读写与卸载。

- FSKit 扩展改用 ExtensionKit 的 `_NSExtensionMain` 入口并补齐 provisioning profile 对应的签名 entitlements。
- 挂载 IPC 会话目录迁移到扩展沙盒容器，修复沙盒内连接 Unix Socket 返回 EPERM 的问题。
- 补充 macOS 26「按类别 → 文件系统扩展」启用路径与排查说明。
