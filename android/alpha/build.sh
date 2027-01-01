#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
root=$PWD
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
sdk=${ANDROID_JAR:?path to android.jar}
bt=${BUILD_TOOLS:?path to Android build-tools}
mkdir -p release "$tmp/classes"
deps=${SHIZUKU_DIR:-"$tmp/deps"}
mkdir -p "$deps" "$tmp/assets/licenses"
cp android/licenses/*.txt "$tmp/assets/licenses/"
cp android/upstream/{LICENSE,NOTICE} "$tmp/assets/licenses/"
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
if [[ -n "${ECJ:-}" ]]; then
 java -jar "$ECJ" -proc:none -1.8 -classpath "$cpj" -bootclasspath "$sdk:$bt/core-lambda-stubs.jar" -d "$tmp/classes" android/alpha/*.java
else
 javac -source 8 -target 8 -classpath "$cpj" -bootclasspath "$sdk:$bt/core-lambda-stubs.jar" -d "$tmp/classes" android/alpha/*.java
fi
"$bt/aapt" package -f -S android/alpha/res -M android/alpha/AndroidManifest.xml -I "$sdk" -F "$tmp/raw.apk"
cd "$tmp"
"$bt/d8" --min-api 30 --lib "$sdk" --output . classes/io/tofo/app/alpha/*.class "${jars[@]}"
zip -q raw.apk assets/licenses/* classes.dex
"$bt/zipalign" -f 4 raw.apk aligned.apk
"$bt/apksigner" sign --ks "${KEYSTORE:?keystore path}" --ks-pass env:STORE_PASS --out "$root/release/Tofo-0.4.0-alpha.1-Android.apk" aligned.apk
"$bt/apksigner" verify --verbose "$root/release/Tofo-0.4.0-alpha.1-Android.apk"
