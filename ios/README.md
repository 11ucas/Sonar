# Sonar iOS

原生 SwiftUI 应用，对标 Android 仅共享端（连接 / 目录 / 设置），作为 Sonar Connect 共享端让已配对电脑访问 iPhone / iPad 上授权共享的目录。

- 最低 iOS 17，iPhone + iPad 通用。
- 复用 `cmd/mobile` 的 Go 核心：`ios/build-core.sh` 调用 `gomobile bind -target=ios` 生成 `ios/build/SonarCore.xcframework`（构建产物不提交）；`DocumentsBridge` 用 Swift 实现 `MobileSharedDocuments` 目录读写与 security-scoped bookmark 持久化，并注入局域网地址。
- 共享仅在前台活跃期间保持：开启共享时关闭自动锁屏，切到后台会断开，回到前台或下次启动自动重连；不申请通知权限。
- 默认内置 `Sonar` 目录（App 沙盒 Documents，在“文件”App 中可见）且默认不共享；也可通过“文件”目录选择器添加外部目录。

## Build and test

需要完整 Xcode（含 iOS Simulator，`xcodebuild`、`xcrun simctl` 可用）与 Go 1.27.4+。

```bash
make ios-core        # 构建 ios/build/SonarCore.xcframework
make ios-build       # 模拟器 Debug 构建（MARKETING_VERSION 跟随根目录 VERSION）
make ios-test IOS_DESTINATION='platform=iOS Simulator,name=iPhone 17'   # XCTest + XCUITest
```

也可以直接用 Xcode 打开 `ios/Sonar.xcodeproj`，选择 `Sonar` scheme 与任意 iPhone 模拟器运行。Xcode 构建阶段会在 `SonarCore.xcframework` 缺失或 Go 源码更新时自动调用 `build-core.sh`。

PR CI 与 Release Gate 的 `ios-unit-tests` 作业在 GitHub macOS runner 上运行同样的模拟器构建、XCTest 与轻量 XCUITest。

签名、TestFlight 上传与 CI Secrets 见 [docs/ios-signing.md](../docs/ios-signing.md)。
