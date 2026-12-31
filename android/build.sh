#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
root=$PWD
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
sdk=${ANDROID_JAR:?path to android.jar}
bt=${BUILD_TOOLS:?path to Android build-tools}
mkdir -p release "$tmp/lib/arm64-v8a" "$tmp/classes"
ndk=${ANDROID_NDK_HOME:?Android NDK r28c}
tools="$ndk/toolchains/llvm/prebuilt/linux-x86_64/bin"
deps=${SHIZUKU_DIR:-"$tmp/deps"}
mkdir -p "$deps" "$tmp/assets/licenses"
cp android/licenses/*.txt "$tmp/assets/licenses/"
jars=()
cpj=""
for dep in api provider aidl shared; do
 if [[ ! -s "$deps/$dep.aar" ]]; then
   curl -fsSL "https://repo.maven.apache.org/maven2/dev/rikka/shizuku/$dep/13.1.5/$dep-13.1.5.aar" -o "$deps/$dep.aar"
 fi
done
(cd "$deps" && sha256sum -c "$root/android/shizuku.sha256")
for dep in api provider aidl shared; do
 unzip -p "$deps/$dep.aar" classes.jar > "$tmp/$dep.jar"
 jars+=("$tmp/$dep.jar")
 cpj="${cpj:+$cpj:}$tmp/$dep.jar"
done
CC="$tools/aarch64-linux-android30-clang" CGO_ENABLED=1 GOOS=android GOARCH=arm64 go build -buildmode=c-shared -trimpath -ldflags="-s -w" -o "$tmp/lib/arm64-v8a/libtofo.so" .
if [[ -n "${ECJ:-}" ]]; then
 java -jar "$ECJ" -proc:none -1.8 -classpath "$cpj" -bootclasspath "$sdk:$bt/core-lambda-stubs.jar" -d "$tmp/classes" android/*.java
else
 javac -source 8 -target 8 -classpath "$cpj" -bootclasspath "$sdk:$bt/core-lambda-stubs.jar" -d "$tmp/classes" android/*.java
fi
"$bt/aapt" package -f -S android/res -M android/AndroidManifest.xml -I "$sdk" -F "$tmp/raw.apk"
cd "$tmp"
"$bt/d8" --min-api 30 --lib "$sdk" --output . classes/io/tofo/app/*.class "${jars[@]}"
zip -q raw.apk assets/licenses/*.txt classes.dex lib/arm64-v8a/libtofo.so
"$bt/zipalign" -f 4 raw.apk aligned.apk
"$bt/apksigner" sign --ks "${KEYSTORE:?keystore path}" --ks-pass env:STORE_PASS --out "$root/release/Tofo-Android-arm64.apk" aligned.apk
"$bt/apksigner" verify --verbose "$root/release/Tofo-Android-arm64.apk"
