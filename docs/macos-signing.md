# macOS 代码签名与公证

## 公开发布签名（Developer ID + Apple 公证）

GitHub Actions 的 `.github/workflows/build-release.yml` 为 Alpha、Pre-version 与正式版 macOS 产物执行 Developer ID 签名与 Apple 公证：

- 使用 Apple Developer Program 签发的 `Developer ID Application` 证书签名 `.app` 内的可执行文件和 `.app`，并启用 Hardened Runtime 与安全时间戳；
- 使用 App Store Connect API Key 调用 `xcrun notarytool submit --wait` 公证 `.app` 与 `.dmg`，再通过 `xcrun stapler staple` 装订公证票据；
- 打包后使用 `codesign --verify --deep --strict`、`xcrun stapler validate` 和 `spctl --assess` 校验产物。

证书与私钥只在 GitHub Actions 的临时钥匙串中使用，相关凭据存放在仓库的 GitHub Actions Secrets 中，不会进入仓库：

| Secret | 说明 |
| --- | --- |
| `SONAR_MACOS_CERT_P12_B64` | `Developer ID Application` 证书与私钥导出的 `.p12`（base64） |
| `SONAR_MACOS_CERT_PASSWORD` | `.p12` 导出密码 |
| `SONAR_MACOS_KEYCHAIN_PASSWORD` | CI 临时钥匙串密码 |
| `SONAR_MACOS_NOTARY_KEY_P8_B64` | App Store Connect API Key 的 `.p8`（base64） |
| `SONAR_MACOS_NOTARY_KEY_ID` | App Store Connect API Key ID |
| `SONAR_MACOS_NOTARY_ISSUER_ID` | App Store Connect Issuer ID |

缺少任意 Secret、证书导入失败或公证未通过时，发布工作流会直接失败，不会降级为 ad-hoc 构建。`e2e.yml` 的测试构建仍使用 ad-hoc 签名。

正式发布产物可直接下载 `.dmg` 或 `.zip`，无需执行 `xattr -cr`。从旧 ad-hoc 版本首次升级到 Developer ID 签名版本时，应用代码身份会变化，完全磁盘访问、辅助功能等系统权限需要重新授权一次；之后的更新沿用同一证书身份，授权保持不变。

### 本机复现公开签名与公证

需要本机钥匙串中已安装 `Developer ID Application` 证书与私钥，并准备 App Store Connect API Key。如果签名时报 `unable to build chain to self-signed root`，请先将仓库内的 `packaging/macos/DeveloperIDG2CA.pem`（Apple Developer ID G2 中间证书）导入登录钥匙串：

```bash
security import packaging/macos/DeveloperIDG2CA.pem -k ~/Library/Keychains/login.keychain-db
```

然后设置环境变量并构建：

```bash
export SONAR_CODESIGN_IDENTITY="Developer ID Application: <证书名称> (TEAMID)"
export SONAR_NOTARIZE=1
export SONAR_NOTARY_KEY_PATH="$HOME/Downloads/AuthKey_XXXXXXXXXX.p8"
export SONAR_NOTARY_KEY_ID="XXXXXXXXXX"
export SONAR_NOTARY_ISSUER_ID="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
./packaging/macos/build-app.sh arm64 <版本号>
```

验证产物：

```bash
codesign -dv --verbose=4 dist/macos-arm64/Sonar.app
spctl --assess --type execute --verbose=4 dist/macos-arm64/Sonar.app
xcrun stapler validate dist/macos-arm64/Sonar.app
xcrun stapler validate dist/Sonar-<版本号>-darwin-arm64.dmg
```

## 本机开发签名构建

从源码构建前，先为当前 macOS 登录账号创建一次固定的本机代码签名身份。证书与私钥只保存在登录钥匙串中，不会进入仓库；后续重构建必须继续使用同一身份：

```bash
./packaging/macos/setup-local-signing.sh
./packaging/macos/build-app.sh arm64 <版本号>
```

将 `dist/macos-arm64/Sonar.app` 放入 `Applications` 后启动。系统快搜使用 Spotlight 已索引的文件。浏览或直接扫描受保护的目录时，macOS 会按该位置的权限规则处理。

本机签名构建会禁用应用内自动更新，避免公开的发布包覆盖稳定签名身份。需要升级时，用同一证书重新执行构建并手动替换应用。构建脚本支持 `SONAR_CODESIGN_IDENTITY` 指定其他稳定身份；只有明确接受权限不稳定的临时构建才应设置 `SONAR_ALLOW_ADHOC=1`。

如果安装过旧的 ad-hoc 版本并已产生混乱的权限记录，先退出 Sonar，再重置一次该 Bundle ID 的 TCC 记录：

```bash
tccutil reset All com.11ucas.sonar
```

随后用同一本机身份重新构建、替换 `Applications/Sonar.app` 并启动，只需授予一次完全磁盘访问权限。之后连续退出重启，或用同一证书重新构建替换应用，都不应再次出现文件夹权限弹窗。重新生成或更换证书会改变应用身份，届时需要重新授权。
