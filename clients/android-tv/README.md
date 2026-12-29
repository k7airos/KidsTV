# KidsTV Android TV Client (`clients/android-tv/`)

Lightweight native Android TV Leanback client (`store.akang.kidstv`) designed to run cleanly on both **32-bit (`armeabi-v7a`)** and **64-bit (`arm64-v8a`)** smart TVs without any 64-bit native `.so` dependencies.

## Features

- Declares `android.intent.category.LEANBACK_LAUNCHER` + `tv_banner` (`320x180`) so it appears directly on Android TV / `leanback_only` home screens.
- Plays Jellyfin/demo video streams via native hardware `VideoView` / `MediaPlayer` up to `manifest.media.video_cut_sec`, then transitions smoothly into the fullscreen interactive WebView stage.
- Intercepts hardware D-Pad keys (`UP`, `DOWN`, `LEFT`, `RIGHT`, `CENTER`, `BACK`, `MEDIA_PLAY_PAUSE`) natively in `MainActivity.dispatchKeyEvent` and routes them to `window.onNativeDpad(key)` so Chromium WebView never traps TV remote focus.
- Zero hardcoded LAN IPs: configure the companion server URL on first launch, via TV Menu key, or via ADB intent extra:
  ```bash
  adb shell am start -n store.akang.kidstv/.MainActivity \
    --es server_url "http://<your-lan-host>:8097" \
    --es room_code "1001"
  ```

## Build APK

Requires OpenJDK 17+ and Android SDK (`platforms;android-30`, `build-tools;34.0.0`):

```bash
bash clients/android-tv/build-apk.sh
# Output: clients/android-tv/out/kidstv-android-tv.apk
```
