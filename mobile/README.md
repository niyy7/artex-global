# ARTEX Global for Android

This is a lightweight Android WebView client for a separately hosted ARTEX Global server. It does not embed the Go backend or PostgreSQL database in the APK.

## Build

The GitHub Actions workflow .github/workflows/android-apk.yml builds an installable debug APK and uploads it as the artifact artex-global-android-debug. Debug APKs are for personal testing and are not Play Store release packages.

## First launch

1. Install the APK.
2. Enter the HTTPS address of your own ARTEX instance.
3. The app opens the instance's existing login or first-run setup screen.
4. On a new server, finish the protected one-time /setup process using the setup token from the server logs, then create your private administrator password.

You can change the server address from the Android app menu.

## Server requirement

The Android client is not a hosted server. ARTEX still requires its Go service and PostgreSQL database. Deploy this repository with its Docker Compose configuration on a server you control, then use its HTTPS address here. For HTTP development on a private LAN, the app accepts only localhost and RFC1918 IPv4 addresses (10/8, 172.16/12, 192.168/16).

Do not expose the initial setup endpoint publicly before setting an administrator password. Prefer HTTPS, a private VPN, and a firewall.

## Account model

This edition currently has one administrator/operator account (ARTEX), not multi-user registration. The app uses the existing protected first-run setup flow; it does not bypass the setup token or authentication.

## Scope

The Android wrapper only displays the normal ARTEX web UI. It does not add scanning permissions, bypass controls, or change agent safeguards.
