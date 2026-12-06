# Sonar Android

Android 13 and later, for arm64 devices and x86_64 emulators. Install the signed APK
from the GitHub Alpha release. Open **我的文件** to authorize local folders, **设备**
to scan a desktop Sonar Connect invitation, and **Sonar Connect** to let a desktop
access the folders you marked for sharing.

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
