---
issue: 25
---
Release PR 补跑 CI 时有权限发起检查。

更新 release/next 之后，Actions 会用自己的 token 触发 test-and-build、connectivity 和 macos-native-tags。
