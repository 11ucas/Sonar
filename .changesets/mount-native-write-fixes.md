---
issue: 537
---
修复 Linux FUSE 与 Windows WinFsp 可写挂载覆盖已有文件和挂载点准备问题：FUSE/WinFsp Create 正确区分 O_EXCL/O_TRUNC，路径级截断复用已打开的写句柄避免冲突提交，Windows 自动准备并恢复空挂载目录。
