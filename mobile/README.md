# ARTEX Global on Android

This folder contains the Android client shell and the GitHub Actions workflow that builds a debug APK.

## Important architecture note

The APK is a mobile client, not a replacement for the ARTEX server. The application still needs the Go backend and PostgreSQL database running at an HTTPS address. On first launch, enter that HTTPS origin. The app then opens the existing ARTEX web interface inside Android WebView.

The server already owns authentication. Its first-run `/setup` screen creates the single administrator account (username `ARTEX`); later launches use `/login`. This project does not add public registration or a second account system.

## Build the APK

1. Open the repository's **Actions** tab.
2. Select **Android APK**.
3. Run **Run workflow** on the branch containing the Android client.
4. Download the `artex-global-android-debug` artifact from the completed run.
5. Extract the ZIP and install `app-debug.apk` on the Android device.

The debug APK is for personal testing and is not a Play Store release. A signed release build requires a signing key stored as protected GitHub Actions secrets.

## First launch

Enter only the HTTPS origin of the deployed ARTEX server, for example `https://artex.example.com`. Do not enter API keys or passwords in this field. Account setup and login happen on the server's own pages.

The app blocks cleartext HTTP and invalid TLS certificates. It does not bypass ARTEX's setup token, login, approval gate, target-scope checks, or server-side resource limits.

## Authorized use

Use ARTEX only in an isolated lab or against systems for which you have explicit written authorization. Keep the server private and do not expose an uninitialized instance to the public internet.
