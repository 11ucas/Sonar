---
issue: 334
---
macOS 正式版、预发布版与 Alpha 包启用 Apple Developer ID 签名与公证，浏览器下载首次打开不再被 Gatekeeper 拦截，系统权限在更新后保持稳定。

macOS 的 `.dmg` / `.zip` 现使用 Developer ID Application 证书签名并开启 Hardened Runtime，已提交 Apple 公证并装订票据。从旧 ad-hoc 版本首次升级到本版本时，由于应用身份变更，完全磁盘访问等系统权限需要最后重新授权一次，之后更新会沿用授权。
