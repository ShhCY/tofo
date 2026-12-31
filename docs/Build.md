# 构建和复测

在仓库根目录执行。网页资源由 Go 嵌入，修改 Web 后需重新构建两个平台。参考工具链为 Linux、Go 1.26.12、Node.js 24、npm、JDK 21。

## Web 和核心

```sh
cd web
npm ci
npm run typecheck
npm run build
cd ..
go vet ./...
go test -race ./...
mkdir -p release
go build -o release/tofo .
python3 tests/network.py ./release/tofo
python3 tests/mounts.py ./release/tofo
python3 tests/shares_browser.py ./release/tofo
python3 tests/video.py ./release/tofo
python3 tests/browser.py ./release/tofo
python3 tests/paired_browser.py ./release/tofo
python3 tests/local_restart.py ./release/tofo
python3 tests/reconnect.py ./release/tofo
python3 tests/performance.py ./release/tofo
```

重连测试可在最后追加旧版本核心路径，以验证跨版本读取与恢复。

浏览器测试依赖 Python 3、Playwright、Pillow、reportlab、FFmpeg（含 ffprobe、libx265、libx264、libvpx）和支持 H.264 的 Chromium，可用 CHROMIUM 环境变量指定可执行文件。自动测试只使用回环地址与临时目录，样本在本机临时生成。网络测试额外构建三个独立身份与存储目录。

## Windows x64

使用 ImageMagick 7 的 magick 命令与 Go 资源工具生成窗口图标，构建单个 GUI 程序。

```sh
bash windows/build.sh
```

产物为 release/Tofo.exe。Windows 启动窗口通过 Win32 API 实现，子进程运行共享核心并跟随启动窗口退出。默认数据目录为用户 AppData 下的 Roaming/Tofo。

### 打包视频组件

运行时从 Tofo.exe 同级的 media 子目录加载 ffmpeg.exe 与 ffprobe.exe。只构建单个 EXE 时可以直接播放浏览器能解码的格式。完整包另需 Python 3.11+、包含 hls.js 等依赖声明的第三方许可清单，以及 [Gyan Windows FFmpeg 9.1 essentials](https://www.gyan.dev/ffmpeg/builds/packages/ffmpeg-9.1-essentials_build.zip)。打包脚本检查存档 SHA-256 并保留原版许可证及构建说明。

```sh
python3 windows/package.py /path/to/ffmpeg-9.1-essentials_build.zip /path/to/Third-Party-Notices.txt release/Tofo-0.3.1-Windows-x64.zip
```

## Android ARM64

使用 Linux x64、Android SDK Platform 35、Build Tools 35、NDK r28c、JDK、curl、unzip、zip 与自己的签名密钥。构建脚本从 Maven Central 取 Shizuku 13.1.5 依赖并校验 SHA-256，可设置 SHIZUKU_DIR 指向已下载的四个 AAR 文件所在目录。脚本也支持通过 ECJ 指定 Eclipse 编译器 JAR。构建时通过环境变量 STORE_PASS 安全提供口令，请勿提交密钥或凭据。

```sh
export ANDROID_NDK_HOME="$ANDROID_HOME/ndk/28.2.13676358"
export ANDROID_JAR="$ANDROID_HOME/platforms/android-35/android.jar"
export BUILD_TOOLS="$ANDROID_HOME/build-tools/35.0.0"
export KEYSTORE="$HOME/.android/tofo.jks"
read -rs -p 'Keystore password ' STORE_PASS
export STORE_PASS
bash android/build.sh
unset STORE_PASS
```

产物为 release/Tofo-Android-arm64.apk。Android 适配层使用 Java Activity、系统目录选择器与前台服务，通过 JNI 加载 Go c-shared 库。APK 使用测试签名，仅适合受控试用。更新签名不同的安装包前需备份应用私有数据。

在 Linux 上可用 `bash tests/native.sh` 验证 JNI 入口。需要 Go、GCC、JDK 17+、JAVA_HOME 或 ANDROID_NDK_HOME、curl。脚本下载并校验测试用的 org.json 包，使用临时目录测试同进程重启与会话恢复。本机浏览器重启测试需要 TCP 8443 和 8444 空闲。

## 核心模块

| 位置 | 用途 |
| --- | --- |
| engine.go、bridge.go | 服务生命周期、会话恢复和 Android JNI 接口 |
| main.go | 设备证书、回环与局域网监听、会话、静态资源和受限代理 |
| discovery.go | 组播地址提示和已配对身份复核 |
| mounts.go | 多目录路由、只读与路径排除 |
| video.go、android/VideoFrame.java | 本机视频封面、兼容播放和按需分段 |
| peers.go | 邀请、配对、地址更新和本机授权 |
| disk.go | 根目录约束、缩略图、分段读取、快传、回收站和临时写入 |
| transfer.go | 短期复制凭证、目标节点接管传输、取消与 SHA-256 校验 |
| platform_windows.go、android | 平台适配与本机服务生命周期 |
| web/src | React、TypeScript、Vite、Tailwind CSS、shadcn 风格组件、Lucide、React Router、Zod、Zustand |
