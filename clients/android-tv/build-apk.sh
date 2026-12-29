#!/usr/bin/env bash
# Zero-Gradle reproducible build script for KidsTV Android TV Leanback APK.
# Produces a tiny, pure-Java APK with zero 64-bit native .so libraries
# (supports 32-bit armeabi-v7a and 64-bit arm64-v8a Android TVs).
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP_DIR="$SCRIPT_DIR/app/src/main"
OUT_DIR="$SCRIPT_DIR/out"

ANDROID_HOME="${ANDROID_HOME:-$HOME/Library/Android/sdk}"
JAVA_HOME="${JAVA_HOME:-$HOME/.local/share/jvm/current}"
BUILD_TOOLS="${BUILD_TOOLS:-$(ls -d "$ANDROID_HOME"/build-tools/* 2>/dev/null | sort -V | tail -n 1)}"
ANDROID_JAR="${ANDROID_JAR:-$ANDROID_HOME/platforms/android-30/android.jar}"
KEYSTORE="${KEYSTORE:-$HOME/.android/debug.keystore}"

if [[ ! -f "$ANDROID_JAR" ]]; then
  echo "ERROR: android-30 platform jar not found at $ANDROID_JAR" >&2
  exit 1
fi
if [[ ! -x "$BUILD_TOOLS/aapt2" ]]; then
  echo "ERROR: Android build-tools (aapt2/d8/apksigner) not found under $ANDROID_HOME/build-tools" >&2
  exit 1
fi

export PATH="$JAVA_HOME/bin:$BUILD_TOOLS:$PATH"

rm -rf "$OUT_DIR"
mkdir -p "$OUT_DIR/res_compiled" "$OUT_DIR/gen" "$OUT_DIR/classes" "$OUT_DIR/dex"

# 1. Compile resources with aapt2
aapt2 compile --dir "$APP_DIR/res" -o "$OUT_DIR/res_compiled/resources.zip"

# 2. Link resources & generate R.java + base APK
aapt2 link \
  -I "$ANDROID_JAR" \
  --manifest "$APP_DIR/AndroidManifest.xml" \
  --java "$OUT_DIR/gen" \
  -o "$OUT_DIR/app-unaligned.apk" \
  "$OUT_DIR/res_compiled/resources.zip"

# 3. Compile Java sources (target Java 11 bytecode for Android SDK 30 / d8)
javac \
  --release 11 \
  -classpath "$ANDROID_JAR" \
  -d "$OUT_DIR/classes" \
  "$OUT_DIR/gen/store/akang/kidstv/R.java" \
  "$APP_DIR/java/store/akang/kidstv/MainActivity.java"

# 4. Convert class files to Dalvik DEX
d8 \
  --min-api 21 \
  --lib "$ANDROID_JAR" \
  --output "$OUT_DIR/dex" \
  $(find "$OUT_DIR/classes" -name "*.class")

# 5. Package classes.dex into APK
(cd "$OUT_DIR/dex" && zip -q -u "$OUT_DIR/app-unaligned.apk" classes.dex)

# 6. Zipalign
zipalign -f -p 4 "$OUT_DIR/app-unaligned.apk" "$OUT_DIR/app-aligned.apk"

# 7. Create local debug keystore if absent (never committed to git)
if [[ ! -f "$KEYSTORE" ]]; then
  mkdir -p "$(dirname "$KEYSTORE")"
  keytool -genkeypair -v \
    -keystore "$KEYSTORE" \
    -storepass android -keypass android \
    -alias androiddebugkey \
    -keyalg RSA -keysize 2048 -validity 10000 \
    -dname "CN=KidsTV Debug,O=KidsTV,C=US"
fi

# 8. Sign APK (v1 + v2 for broad Android 5-14 TV compatibility)
apksigner sign \
  --ks "$KEYSTORE" \
  --ks-pass pass:android \
  --key-pass pass:android \
  --ks-key-alias androiddebugkey \
  --v1-signing-enabled true \
  --v2-signing-enabled true \
  --out "$OUT_DIR/kidstv-android-tv.apk" \
  "$OUT_DIR/app-aligned.apk"

apksigner verify "$OUT_DIR/kidstv-android-tv.apk"
ls -lh "$OUT_DIR/kidstv-android-tv.apk"
