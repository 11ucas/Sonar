---
issue: 217
---
在 AGENTS.md 中约定对象存储测试与添加设备必须从 1Password 读取凭据。

阿里云 OSS、腾讯云 COS、火山引擎 TOS、七牛云 Kodo 的专用测试桶与设备信息保存在 1Password 的 `Sonar` 保险库中；后续测试不得把密钥写入仓库或文件。
