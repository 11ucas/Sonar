# Sonar Android

Android 13 and later, for arm64 devices and x86_64 emulators. Install the signed APK
from the [Alpha download page](https://mysonar.app/alpha/) (GitHub Pages index,
artifacts hosted on GitHub, not a Release). Open Sonar and use the **连接 / 目录 / 设置**
tabs to share local folders with your computers.

## Connect a computer

- **电脑显示二维码，手机扫码**：in Sonar on your computer, open **Add Device → Sonar Connect**
  and choose **Scan with phone**. In the Android app tap **扫描电脑二维码**, confirm the
  folders to share, and tap **允许访问**. The desktop pairs automatically through Sonar
  Connect and opens the phone's shared folders.
- **手机显示二维码，电脑粘贴**：use **让电脑连接这台手机** on the Connect tab to show the
  phone's invitation QR code or copy its link into the desktop's Sonar Connect URL field.

The app is still a share-only endpoint: it does not browse other devices or local phone
files, and the Go mobile bridge does not expose outbound client APIs. Camera permission is
used only for QR scanning (CameraX + bundled ML Kit barcode model).

On the **目录** tab you can also enable **只读媒体** for photos/videos and music/audio. These
are exposed through Android's MediaStore as read-only `/Photos`, `/Videos`, and `/Audio`
virtual locations and appear in the desktop's sidebar favorites for every paired computer.
They are grouped by their media-store relative path, cannot be modified or deleted, and do
not cover documents, Downloads, or app data. On Android 14+ the user may grant access to a
selected subset of photos/videos; that partial grant may expire and can be re-selected.

## In-app updates

Open **设置 → 关于 → 检查更新** to check for a new version; the app also checks silently
at launch at most once every 24 hours. Stable and RC builds follow the latest stable GitHub
Release, while Alpha builds follow the latest build of the same feature slug on the Alpha
index. Downloads require HTTPS, must match the published `SHA256SUMS.txt`, and must be
signed with the same certificate as the installed app before the system installer is opened.
Android always asks the user to confirm installation.

## Build and test

Use the Go version in the root go.mod, JDK 17, Android SDK 36, build-tools 36.0.0,
and NDK 28.2.13676358. Set ANDROID_HOME to your SDK directory.

```bash
cd android
./gradlew :app:testDebugUnitTest :app:assembleDebug
adb install app/build/outputs/apk/debug/app-debug.apk
```

Gradle builds the Go facade into build/core/sonar.aar. The same APK includes both
Android ABIs. Android CI checks that the Go core initializes and reopens its database, then launches Sonar on an API 33 emulator.

Alpha releases use a single PKCS#12 key with the alias sonar-alpha. The repository
Actions Secrets SONAR_ANDROID_KEYSTORE_B64 and SONAR_ANDROID_KEY_PASSWORD contain
the base64 keystore and its password. Keep an offline backup to preserve upgrade
compatibility across future builds.
