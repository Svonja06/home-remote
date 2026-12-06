# Widget Wake button fix (2026-12-06)

## Symptom

The Wake button inside the app worked, but the Wake button on the home-screen widget did nothing (or only flashed a "Wake failed" toast).

## Cause

The widget button fires a broadcast to `WakeWidgetProvider.onReceive()`, which sent the Wake-on-LAN UDP packets directly. `onReceive()` runs on the Android **main thread**, where network I/O is forbidden: `DatagramSocket.send()` throws `NetworkOnMainThreadException`. The code caught it and only showed a toast, so no magic packet ever left the phone. The in-app button uses Dart's `RawDatagramSocket` (off the main thread), which is why it worked.

## Fix

`app/android/app/src/main/kotlin/com/dusan/homeremote/WakeWidgetProvider.kt`:

- `onReceive()` now calls `goAsync()` and sends the packets on a worker thread, then calls `finish()`.
- Holds a Wi-Fi `MulticastLock` while sending (helps broadcast on some devices).
- Toasts are posted back to the main looper; the error toast never says "null".
- Uses `applicationContext`.

No other files needed to change (manifest, layout, and Dart code were already fine).

## Build and verify

```bash
cd app
flutter build apk --release --target-platform android-arm64
```

On the phone:

1. Install the new APK over the existing app (keeps devices and settings).
2. Open the app, device menu → "Use on wake widget" for the device (re-pins the data), and re-add the widget if it was removed.
3. Tap Wake on the widget; you should see "Wake sent to <name>".
