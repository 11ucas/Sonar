---
issue: 536
---
优化 v1.0 性能：10k 文件目录改用 FSEvents 目录监听与 getattrlistbulk 批量列举、Finder 标签异步补齐与批量同步；PDFium 模块压缩内嵌并缓存/后台预热编译结果，PDF 文本批量提取；Excel 改为按 sheet 懒加载与轻量流式解析（保留格式化回退），Word 改为流式读取文档 XML 并减少运行块分配；补充热点性能守卫、Windows/Linux 与远程 Provider / Mount VFS / 传输 / 音视频基准，并将发布二进制压回原 48.20 MiB 门禁以内。
