# Privacy policy

Sonar is an open-source file manager for macOS, Windows, Linux, and Android. This policy explains how the desktop application and project website handle data.

## Desktop application

- Sonar does **not** collect telemetry, analytics, crash reports, or usage statistics.
- Sonar does **not** upload your files, file listings, or filesystem contents. Files are read, indexed, previewed, and stored locally on your device.
- Settings, search index data, favorites, and caches are stored locally on your device (for example under `~/.config/sonar` and `~/.local/share/sonar`).
- Network connections are made only for functionality you configure or request:
  - **Update checks and downloads** contact release metadata and artifacts hosted on `github.com` and `raw.githubusercontent.com`. These standard HTTPS requests include your IP address and the application version in the User-Agent header.
  - **Remote devices and cloud storage** (SSH/SFTP, paired Sonar daemons, Sonar Connect, S3/R2/OSS/COS/Kodo/TOS or compatible object storage) send data only to the endpoints you configure and when you use those features.
  - **Credentials** you enter are stored locally (in the system keychain where available) and sent only to the corresponding configured service.
- Sonar does not use third-party advertising or tracking SDKs.

## Android application

- Camera access is used only to scan Sonar Connect pairing QR codes shown by your computer. QR codes are decoded on-device with the bundled ML Kit barcode model; camera frames and selected images are never uploaded or stored.
- Shared folders are accessible only to paired computers through end-to-end encrypted Sonar Connect tunnels; the relay stores only encrypted pairing payloads and token hashes.

## Website and downloads

- The project website is a static site and does not use advertising or analytics trackers.
- Website hosting and download providers (such as GitHub Pages, GitHub Releases, and Cloudflare R2) may process standard HTTP request logs, including IP address and user agent, to deliver content and protect the service.
- Downloading releases through GitHub or the project website is subject to those providers' own privacy policies.

## Contact

For privacy questions or requests, open an issue at <https://github.com/11ucas/Sonar/issues>.
