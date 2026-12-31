#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
root=$PWD
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
sdk=${ANDROID_JAR:?path to android.jar}
bt=${BUILD_TOOLS:?path to Android build-tools}
mkdir -p release "$tmp/lib/arm64-v8a" "$tmp/classes"
CGO_ENABLED=0 GOOS=android GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o "$tmp/lib/arm64-v8a/libtofo.so" .
if [[ -n "${ECJ:-}" ]]; then
 java -jar "$ECJ" -proc:none -1.8 -bootclasspath "$sdk:$bt/core-lambda-stubs.jar" -d "$tmp/classes" android/*.java
else
 javac -source 8 -target 8 -bootclasspath "$sdk:$bt/core-lambda-stubs.jar" -d "$tmp/classes" android/*.java
fi
"$bt/aapt" package -f -S android/res -M android/AndroidManifest.xml -I "$sdk" -F "$tmp/raw.apk"
cd "$tmp"
"$bt/d8" --min-api 30 --lib "$sdk" --output . classes/io/tofo/app/*.class
zip -q raw.apk classes.dex lib/arm64-v8a/libtofo.so
"$bt/zipalign" -f 4 raw.apk aligned.apk
"$bt/apksigner" sign --ks "${KEYSTORE:?keystore path}" --ks-pass env:STORE_PASS --out "$root/release/Tofo-Android-arm64.apk" aligned.apk
"$bt/apksigner" verify --verbose "$root/release/Tofo-Android-arm64.apk"
