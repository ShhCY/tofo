#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p release
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
bt=${BUILD_TOOLS:?Android build tools}
mkdir -p "$tmp/lib/arm64-v8a"
CC="${ANDROID_NDK_HOME:?NDK r28c}/toolchains/llvm/prebuilt/linux-x86_64/bin/aarch64-linux-android30-clang" CGO_ENABLED=1 GOOS=android GOARCH=arm64 go build -trimpath -buildmode=c-shared -ldflags="-s -w" -o "$tmp/lib/arm64-v8a/libtofo.so" .
if [[ -z "${UNSIGNED_UI:-}" ]];then
 gradle -p android assembleRelease
 cp android/build/outputs/apk/release/*unsigned.apk "$tmp/app.apk"
else
 cp "$UNSIGNED_UI" "$tmp/app.apk"
fi
(cd "$tmp" && zip -q app.apk lib/arm64-v8a/libtofo.so)
"$bt/zipalign" -P 16 -f 4 "$tmp/app.apk" "$tmp/aligned.apk"
"$bt/apksigner" sign --ks "${KEYSTORE:?signing keystore}" --ks-pass env:STORE_PASS --out release/Tofo-Android-arm64.apk "$tmp/aligned.apk"
"$bt/apksigner" verify --verbose release/Tofo-Android-arm64.apk
