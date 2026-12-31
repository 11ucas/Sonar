---
issue: 581
---
大幅提升本机文件复制速度，在 macOS 使用 APFS 克隆、Windows 使用系统复制 API、Linux 使用 reflink/copy_file_range，并复用缓冲区、减少多余元数据操作。
