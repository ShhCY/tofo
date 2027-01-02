set -ex
adb shell wm size 1080x2160
adb shell wm density 440
sleep 12
adb shell input keyevent 82
adb shell settings put global window_animation_scale 0
adb shell settings put global animator_duration_scale 0
adb install Tofo.apk
adb shell am start -W app.tofo.check/.MainActivity
sleep 4
shot(){
 sleep 1
 adb shell uiautomator dump /sdcard/view.xml
 adb pull /sdcard/view.xml "$1.xml"
 if grep -q Quickstep "$1.xml"; then adb shell input tap 400 1075; sleep 3; adb shell uiautomator dump /sdcard/view.xml; adb pull /sdcard/view.xml "$1.xml"; fi
 adb exec-out screencap -p > Android-$1.png
 grep -q "$2" "$1.xml"
}
tap(){
 xy=$(python3 - "$1" "$2" <<'PY'
import sys,xml.etree.ElementTree as E,re
for e in E.parse(sys.argv[1]+'.xml').iter('node'):
 if sys.argv[2] in (e.get('text'),e.get('content-desc')):
  x,y,r,b=map(int,re.findall('[0-9]+',e.get('bounds')))
  print((x+r)//2,(y+b)//2);break
else:raise ValueError(sys.argv)
PY
)
 adb shell input tap $xy
}
shot home 访问管理
tap home 设置
shot settings 应用锁
adb shell input keyevent 4
sleep 1
tap home 访问管理
shot pending 允许
tap pending 当前访问
shot online 断开
tap online 授权记录
shot history 撤销授权
tap history 访问设置
shot policy 免账号快传
adb shell input keyevent 4
sleep 1
tap history 待审批
sleep 1
tap pending 允许
shot approved 笔记本电脑
adb shell input keyevent 4
shot updated '3 个终端在线'
