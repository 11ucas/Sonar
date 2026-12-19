# Windows 代码签名（SignPath Foundation）

Sonar 的 Windows 发行产物通过 [SignPath Foundation](https://signpath.org/) 免费开源代码签名计划签名，证书由 SignPath Foundation 签发（详见根目录 [CODE_SIGNING_POLICY.md](../CODE_SIGNING_POLICY.md)）。

当前状态：申请已提交，等待 SignPath Foundation 审核。审批通过并配置好 GitHub 凭据后，正式版流水线会自动对 Windows 可执行文件和安装包签名；未配置凭据时仍发布未签名产物，不阻塞现有发版。

## 签名产物与顺序

Windows 构建使用以下顺序，确保签名后的二进制不会再被重新编译覆盖：

1. `packaging/windows/build-binaries.sh`：为每个架构生成带图标、清单和版本资源（`ProductName` / `ProductVersion` / `FileVersion` / `FileDescription` / `OriginalFilename` / `LegalCopyright`）的 `sonar.exe` 与 `sonar-cli.exe`
2. 上传未签名的 binaries，使用 SignPath artifact configuration `windows-binaries` 签名，并用签名后的二进制覆盖 staging 目录
3. `packaging/windows/build-zip.sh` 与 `packaging/windows/build-installer.sh` 通过 `SONAR_WINDOWS_BINARIES_DIR` 复用已签名二进制，生成便携版 ZIP 与 NSIS 安装包
4. 上传未签名的 `Sonar-<版本>-windows-<架构>-setup.exe`，使用 SignPath artifact configuration `windows-installer` 签名
5. 生成 `SHA256SUMS.txt`，再发布到 GitHub Releases 与 R2 CDN

当前流水线只在 `channel == main`（正式版）时触发 SignPath 签名；Alpha 构建和每日 Pre-version 保持未签名，避免每次预发构建都需要人工审批。如需对 Pre-version 也启用签名，可调整 `.github/workflows/build-release.yml` 中上传/签名步骤的 `if` 条件。

## SignPath 审批通过后的配置步骤

1. 在 GitHub 仓库安装 SignPath GitHub App，并允许其访问 `11ucas/Sonar`。
2. 在 SignPath 项目中将 Trusted Build System 设为 GitHub.com 并关联本仓库。
3. 创建两个 Artifact Configuration（slug 需与流水线一致）：
   - `windows-binaries`：上传 [packaging/windows/signpath-binaries.xml](../packaging/windows/signpath-binaries.xml)
   - `windows-installer`：上传 [packaging/windows/signpath-installer.xml](../packaging/windows/signpath-installer.xml)
4. 配置 Release signing policy（例如 slug 为 `release-signing`），使用 SignPath Foundation 证书，并指定项目 Approver（见 [CODE_SIGNING_POLICY.md](../CODE_SIGNING_POLICY.md)）。
5. 在 SignPath 创建有提交签名请求权限的 CI 用户/API token，添加到 GitHub Actions Secrets：
   - `SIGNPATH_API_TOKEN`
6. 在 GitHub Actions Repository Variables 添加：
   - `SIGNPATH_ORGANIZATION_ID`
   - `SIGNPATH_PROJECT_SLUG`
   - `SIGNPATH_SIGNING_POLICY_SLUG`

配置完成后，下一次正式版发布会在签名请求处等待人工批准（工作流最长等待 3600 秒）。Approver 收到 SignPath 通知后，在 SignPath 页面批准该次请求，签名会自动完成并继续上传发布。

## 验证签名

在 Windows 上检查安装包和二进制：

```powershell
Get-AuthenticodeSignature .\Sonar-<版本>-windows-amd64-setup.exe | Format-List Status, StatusMessage, SignerCertificate
Get-AuthenticodeSignature .\sonar.exe | Format-List Status, SignerCertificate
(Get-Item .\sonar.exe).VersionInfo | Format-List ProductName, ProductVersion, FileVersion, CompanyName, OriginalFilename
```

也可以使用 Windows SDK 的 SignTool：

```powershell
signtool verify /pa /v .\Sonar-<版本>-windows-amd64-setup.exe
```

预期签名状态为 `Valid`，证书由 SignPath Foundation 签发并带 RFC 3161 时间戳。新证书/新文件的 SmartScreen 声誉需要随着下载量逐步积累。

## 本地构建

本地不需要 SignPath 凭据：

```bash
./packaging/windows/build-zip.sh amd64 0.4.8
SONAR_DIST_DIR=/tmp/dist ./packaging/windows/build-installer.sh amd64 0.4.8
```

安装包交叉构建需要 `makensis`（macOS：`brew install nsis`，Ubuntu：`sudo apt-get install nsis`）。打包回归测试：

```bash
./packaging/windows/build-zip_test.sh
```
