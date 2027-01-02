# v0.7.0-alpha.3 构建说明

使用 Go 1.26.12、Node 24。仓库根目录执行以下命令。

```sh
(cd web && npm ci && npm run typecheck && npm run build)
go test ./...
go test -race ./...
go vet ./...
TOFO_BROWSER=1 go test -count=1 -run TestChrome
bash tests/native.sh
bash windows/build.sh
bash android/build.sh
```

浏览器测试需要 Python Playwright 和 /usr/bin/chromium。JNI 测试需要 JDK 17+ 和 JAVA_HOME 或 ANDROID_NDK_HOME。早期版本的 Python 脚本使用已移除的双服务和旧配对协议，不适用于本版本。

Windows 构建需要 ImageMagick 7，输出 release/Tofo.exe。可将 FFmpeg 与 FFprobe 放在同级 media 目录启用兼容播放。发行包请附上第三方声明和媒体许可。

Android 使用 JDK 17、Gradle 8.11.1、SDK 35、NDK r28c。设置 ANDROID_HOME、ANDROID_NDK_HOME、BUILD_TOOLS、KEYSTORE 和 STORE_PASS。脚本在 Gradle 构建后加入 ARM64 原生库，对齐并签名。UNSIGNED_UI 仅用于传入同一版源码构建的未签名界面 APK。不得直接安装 Gradle 中间产物。

验证设备需覆盖应用锁、后台休眠、网络切换、升级及授权撤销。不要提交签名材料。
