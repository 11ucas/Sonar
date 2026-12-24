---
issue: 375
---
修复 Linux 本机全局搜索与 Linux/NAS Daemon 联邦搜索，新增轻量路径索引回退。

在缺少系统索引（Spotlight / Windows Search）的 Linux 桌面端与无头 Linux/NAS `sonar daemon` 上启用仅路径元数据的轻量索引（不提取文件正文），恢复 `Cmd/Ctrl+K` 全局文件名/目录/媒体搜索与 `@host` / `@all` 联邦检索；支持扫描条目上限保护、`config.toml` 的 `search_index_mode`（`auto` / `off`）、Linux 设置页开关，以及 `sonar daemon --index` / `--index-root` 参数。
