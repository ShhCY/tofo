# Android Alpha 1

本目录是实验分支当前的 Android 构建入口。父目录的旧 Android 代码仅保留作对照。构建时只编译本目录的 Java，使用 android/shizuku.sha256 校验依赖。无需 Go、NDK 或 Gradle。

上游为 huanleyabo/LiteFerry v5.0.0，提交 7f2f98698cb40d6444f91ebe1b0221ce076c6098。android/upstream 保存 NAS、网络、页面和隧道相关原始源文件，遵循同目录 LICENSE 和 NOTICE，不参与编译。NasService 保留原版锁与前台服务，裁剪多协议和提权相关调用，增加启动及退出日志。NasHttpServer 保留监听、Basic 和范围下载，改为独立目录、受限上传与简化路由。NetworkUtils 更换命名空间。BootReceiver、PowerAccess 和 PowerAction 由 Tofo 上版适配。

在仓库根目录使用 docs/Build.md 中的 ANDROID_JAR、BUILD_TOOLS、KEYSTORE、STORE_PASS 设置执行 `bash android/alpha/build.sh`。支持 ECJ 和 JDK。安装包位于 release。使用 JDK 17+、Playwright 和 Chromium 运行 `python3 tests/alpha_browser.py`，测试时需要 8088 端口空闲。真机测试见 docs/Release-0.4.0-alpha.1.md。
