#!/bin/bash
# Linux host test of the same Go shared library/JNI entrypoint as Android.
set -euo pipefail
cd "$(dirname "$0")/.."
t=$(mktemp -d)
trap 'rm -rf "$t"' EXIT
if [[ -n "${ANDROID_NDK_HOME:-}" ]]; then
    cp "$ANDROID_NDK_HOME/toolchains/llvm/prebuilt/linux-x86_64/sysroot/usr/include/jni.h" "$t/"
    export CGO_CFLAGS="-I$t"
else
    export CGO_CFLAGS="-I${JAVA_HOME:?}/include -I$JAVA_HOME/include/linux"
fi
CGO_ENABLED=1 go build -tags jnitest -buildmode=c-shared -o "$t/libtofo.so" .
curl -fsSL https://repo.maven.apache.org/maven2/org/json/json/20240303/json-20240303.jar -o "$t/json.jar"
echo "3cf6cd6892e32e2b4c1c39e0f52f5248a2f5b37646fdfbb79a66b46b618414ed  $t/json.jar" | sha256sum -c -
if [[ -n "${ECJ:-}" ]]; then
    compiler=(java -jar "$ECJ" -proc:none -17)
else
    compiler=(javac --release 17)
fi
"${compiler[@]}" -cp "$t/json.jar" -d "$t" android/Core.java android/Recovery.java tests/NativeSmoke.java
java -Djava.library.path="$t" -cp "$t:$t/json.jar" io.tofo.app.NativeSmoke "$t/data"
