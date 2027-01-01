---
issue: 515
---
新增 Mount 本地暂存写入缓存：copy-on-write 读写、flush/close 提交、冲突时保留暂存、磁盘配额（默认 1 GiB，超限报错）、成功/失败后的缓存失效与崩溃残留识别和清理。
