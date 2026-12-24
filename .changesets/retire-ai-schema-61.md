---
issue: 61
---
清理已下线 AI 分类功能的旧数据库兼容对象，并将数据库 Schema 从 v10 升级到 v11。

会删除 `file_ai_meta`、`file_tags`、`ai_jobs`、`categories` 四张旧表，`files.category_id` 列，`content_fts.tags` 列，以及相关触发器和索引；Finder 原生标签、`#` 标签检索、全文内容索引和远程离线快照都会完整保留。

Issue #61 创建时数据库版本还是 v5，正文里的“升级到 v6”已经过时；本次按当前代码实际从 v10 升到 v11，避免 v10 用户跳过迁移。迁移支持从 v3 / v4 / v5 / v10 平滑升级，并且可以安全重复执行。
