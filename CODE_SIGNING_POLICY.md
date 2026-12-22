# Code signing policy

Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org).

Windows release artifacts of Sonar are code-signed through the SignPath Foundation program. Only artifacts built by this repository's GitHub Actions workflows from the published source commit are submitted for signing.

## Signed artifacts

- Windows desktop executables: `sonar.exe` (GUI) and `sonar-cli.exe` (console)
- Windows installer: `Sonar-<version>-windows-<arch>-setup.exe`
- Windows portable package: `Sonar-<version>-windows-<arch>.zip` (contains the signed executables)

## Build and signing process

- Build system: GitHub Actions on GitHub-hosted runners (`.github/workflows/ci.yml`, `.github/workflows/build-release.yml`)
- Artifacts are built from the source commit and tag recorded in each release
- Windows executables are signed before being packaged into the portable ZIP and NSIS installer; the installer is signed after packaging
- Private signing keys are held by SignPath's HSM-backed signing service and are never stored in this repository or in CI secrets
- Every release signing request is reviewed by the project Approver and manually approved before the release certificate is applied

## Team roles

Sonar is maintained by a single maintainer:

- **Authors** (commit access): [@11ucas](https://github.com/11ucas)
- **Reviewers** (review changes proposed by non-committers before merge): [@11ucas](https://github.com/11ucas)
- **Approvers** (approve every signing request): [@11ucas](https://github.com/11ucas)

All external pull requests are reviewed before merge. Every release signing request requires explicit approval by the Approver.

## Verification

On Windows, verify a downloaded artifact with:

```powershell
Get-AuthenticodeSignature .\Sonar-<version>-windows-amd64-setup.exe | Format-List Status, SignerCertificate
```

Signed releases show a valid Authenticode signature issued to SignPath Foundation and include a timestamp. Setup and configuration details are in [docs/windows-signing.md](docs/windows-signing.md).

## macOS code signing

macOS release artifacts are built by this repository's GitHub Actions workflows (`.github/workflows/build-release.yml`), signed with a `Developer ID Application` certificate issued by Apple to the project maintainer, and notarized by Apple's notary service. The private signing key is stored only in GitHub Actions encrypted secrets and is never part of this repository.

Signed artifacts:

- `Sonar.app` inside `Sonar-<version>-darwin-<arch>.zip`
- `Sonar-<version>-darwin-<arch>.dmg`

The app and disk image are signed with Hardened Runtime and a secure timestamp, and both carry a stapled Apple notarization ticket. Verification on macOS:

```bash
codesign --verify --deep --strict --verbose=2 /Applications/Sonar.app
spctl --assess --type execute --verbose=4 /Applications/Sonar.app
xcrun stapler validate /Applications/Sonar.app
```

## Privacy policy

See [docs/privacy.md](docs/privacy.md).
