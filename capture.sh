set -ex
adb shell wm size 1080x2160
adb shell wm density 440
adb install Tofo.apk
adb shell am start -W app.tofo.check/.MainActivity
sleep 4
for s in home stopped restarted; do
 adb exec-out screencap -p > Android-$s.png
 adb shell uiautomator dump /sdcard/view.xml
 adb pull /sdcard/view.xml $s.xml
 if [ "$s" != restarted ]; then adb shell input tap 950 330; sleep 1; fi
done
grep -q 运行中 home.xml
grep -q 已停止 stopped.xml
grep -q 运行中 restarted.xml
