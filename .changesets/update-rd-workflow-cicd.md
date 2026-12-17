---
issue: 218
---
升级研发流程与 CI/CD 多端测试准出体系，并补齐 Windows 与 Android 正式版发版产物。

- 开发 PR 触发全量多端单元测试回归（Linux / macOS / Windows / Android / Connectivity / Website），全部通过后才自动构建并发布 Alpha 包；
- 新增跨平台核心 E2E 回归套件（`tests/e2e`）与多系统 E2E 工作流（`e2e.yml`），在每日发版阶段自动维护发版 Issue 与 `release/next` PR，完成全量单测 + 多系统核心 E2E + Pre-version 预发包全部通过后，于 18:00 自动合入并发布正式版；
- 新增 Windows 打包脚本，Alpha、Pre-version 与正式版均统一包含 macOS、Windows、Linux 与 Android 签名 APK。
