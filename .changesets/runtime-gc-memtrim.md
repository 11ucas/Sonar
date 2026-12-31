---
issue: 611
---
降低大目录加载后的内存占用：默认收紧 GC 目标，并在空闲时自动归还内存页。

桌面端默认将 GOGC 调整为 75，大目录加载完成后由后台 memtrim 低频观测堆峰值与空闲状态，在空闲窗口、最小可归还内存和频率上限内异步归还空闲页。可通过 `GOGC`、`SONAR_GOGC`、`GOMEMLIMIT`、`SONAR_GOMEMLIMIT` 和 `SONAR_MEMTRIM*` 环境变量覆盖。
