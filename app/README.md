# Home Remote (Flutter)

Android app, package `com.dusan.homeremote`, dark Material 3.

- Device list with status dots (custom agent `GET /status` first, then TCP 9843/22/3389/21118)
- Wake-on-LAN (UDP ports 9 and 7, `255.255.255.255` and the subnet broadcast)
- Connect: RustDesk (`rustdesk://` + official `com.carriez.flutter_hbb` intent, Play Store fallback) or MeshCentral web URL `/?gotonode=&viewmode=11`
- Shutdown / reboot / sleep via the Go agent or optional SSH (`dartssh2`)
- Optional home-screen quick-wake widget (`WakeWidgetProvider`)
- Secrets (RustDesk password, agent token/HMAC, SSH password) in `flutter_secure_storage`

A fresh install starts with an **empty device list**. Add your PCs in the app (name, MAC, IP, agent URL, optional RustDesk or MeshCentral). Nothing is preloaded.

```bash
flutter pub get
flutter analyze
flutter test
flutter build apk --debug
# or a release arm64 APK:
flutter build apk --release --target-platform android-arm64
```
