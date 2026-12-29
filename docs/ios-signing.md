# iOS 签名与 TestFlight

iOS App 的测试构建通过 TestFlight 分发。签名材料保存在本机 1Password 之外的受限目录与 GitHub Actions Secrets 中，不进入仓库。

## 需要的 Apple 资产

| 资产 | 说明 | 有效期 |
| --- | --- | --- |
| Bundle ID | `io.github.sonarapp.ios`（显式 App ID） | 永久 |
| Distribution 证书 | `Apple Distribution: Xuezhi Li (3R35JXWR94)` | 1 年 |
| 描述文件 | `Sonar App Store Distribution`（App Store 类型） | 1 年 |
| App Store Connect API Key | 用于 `altool` 上传，需要 App Manager 权限 | 不过期，可吊销 |

## 本机打包与上传

本机使用独立钥匙串 `~/.sonar-ios-signing/sonar-signing.keychain-db` 存放 Distribution 身份，避免污染 login 钥匙串。

```bash
# 1. 安装签名材料（首次或证书轮换后）
./ios/ci-signing.sh setup

# 2. Archive + Export + 上传 TestFlight
SONAR_IOS_TEAM_ID=3R35JXWR94 \
SONAR_IOS_PROFILE_NAME='Sonar App Store Distribution' \
SONAR_APPSTORE_CONNECT_KEY_ID=<key id> \
SONAR_APPSTORE_CONNECT_ISSUER_ID=<issuer id> \
./ios/package-ios.sh

# 只打包不上传
SONAR_IOS_SKIP_UPLOAD=1 ./ios/package-ios.sh
```

`package-ios.sh` 会在归档前调用 `ios/build-core.sh` 生成 `SonarCore.xcframework`，并把 `MARKETING_VERSION` 规范为 `X.Y.Z`（例如 `0.4.10-rc.36a2e99` 会以 `0.4.10` 上传，使用递增的 `BUILD_NUMBER` 区分构建），以满足 App Store Connect 对 `CFBundleShortVersionString` 的要求。

App Store 上传要求 App Icon 不含 Alpha 通道；`AppIcon-1024.png` 必须是 RGB PNG。

## GitHub Actions Secrets

`build-release.yml` 在 `main` 与 `preversion` 渠道上传 TestFlight；缺少 `SONAR_IOS_CERT_P12_B64` 时自动跳过并输出提示。

| Secret | 内容 |
| --- | --- |
| `SONAR_IOS_CERT_P12_B64` | Distribution 证书 `.p12` 的 base64 |
| `SONAR_IOS_CERT_PASSWORD` | `.p12` 密码 |
| `SONAR_IOS_PROFILE_B64` | App Store `.mobileprovision` 的 base64 |
| `SONAR_APPSTORE_CONNECT_KEY_P8_B64` | App Store Connect API `.p8` 的 base64 |
| `SONAR_APPSTORE_CONNECT_KEY_ID` | API Key ID |
| `SONAR_APPSTORE_CONNECT_ISSUER_ID` | API Issuer ID |

可选仓库变量（已有默认值）：`SONAR_IOS_TEAM_ID`、`SONAR_IOS_PROFILE_NAME`。

更新证书后需要同步刷新上述 Secrets，并重新安装本机描述文件。

## 出口合规

`Info.plist` 已声明 `ITSAppUsesNonExemptEncryption=false`。App 只使用操作系统提供的标准加密（TLS / Ed25519），属于豁免范围，因此上传后无需每次手动填写加密问卷。
