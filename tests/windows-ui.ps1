Add-Type -AssemblyName System.Drawing
Add-Type @'
using System;
using System.Runtime.InteropServices;
public class UI{
 [DllImport("user32.dll",CharSet=CharSet.Unicode)] public static extern IntPtr FindWindow(string clazz,string title);
 [DllImport("user32.dll")] public static extern bool SetWindowPos(IntPtr h, IntPtr z,int x,int y,int w,int b,int flags);
 [DllImport("user32.dll")] public static extern bool SetCursorPos(int x,int y);
 [DllImport("user32.dll")] public static extern void mouse_event(int f,int x,int y,int d,int ex);
 [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT rect);
 [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h,int msg,int wp,int lp);
 public struct RECT {public int l,t,r,b;}
}
'@
$p=Start-Process ./Tofo.exe -PassThru -RedirectStandardError error.log
Start-Sleep 5
$p.Refresh()
$p | Format-List Id,HasExited,ExitCode,MainWindowHandle,MainWindowTitle
$h=$p.MainWindowHandle
if ($p.HasExited -or $h -eq [IntPtr]::Zero){Get-Content error.log;throw "no Tofo window"}
if(!$h){Get-Content error.log;throw 'No HWND'}
[UI]::SetWindowPos($h,[IntPtr]::Zero,16,16,890,593,64)
Start-Sleep 2
$r=New-Object UI+RECT
[UI]::GetWindowRect($h,[ref]$r)
$w=$r.r-$r.l
if ($w -lt 20) {Get-Content error.log;throw "lost window"}
$b=$r.b-$r.t
Write-Host $r.l $r.t $w $b
function Press-Point($x,$y){
 [UI]::SetCursorPos(($r.l+$x),($r.t+$y))
 Start-Sleep -Milliseconds 180
 [UI]::mouse_event(2,0,0,0,0)
 Start-Sleep -Milliseconds 130
 [UI]::mouse_event(4,0,0,0,0)
 Start-Sleep -Milliseconds 450
}
function Save-Screen($s){
 $img=New-Object Drawing.Bitmap($w,$b)
 $g=[Drawing.Graphics]::FromImage($img)
 $g.CopyFromScreen($r.l,$r.t,0,0,$img.Size)
 $img.Save("$pwd/Windows-$s.png",[Drawing.Imaging.ImageFormat]::Png)
 $g.Dispose()
 $img.Dispose()
}
function Assert-UI($name) {
 $p.Refresh()
 if($p.HasExited -or !$p.Responding){throw "unresponsive at $name"}
 Save-Screen $name
 Write-Host "responding at $name"
}
function Assert-Change($name, $expectHome=$false) {
 Assert-UI $name
 $a=[Drawing.Bitmap]::new("$pwd/Windows-home.png")
 $d=[Drawing.Bitmap]::new("$pwd/Windows-$name.png")
 $diff=0
 for($i=40;$i -lt 850;$i+=10){for($j=55;$j -lt 550;$j+=10){
 if($a.GetPixel($i,$j).ToArgb() -ne $d.GetPixel($i,$j).ToArgb()){$diff++}
 }}
 $a.Dispose();$d.Dispose()
 Write-Host "$name changed $diff samples"
 if($expectHome){if($diff -gt 160){throw "failed to return home at $name"};return}
 if($diff -lt 55){throw "no navigation at $name"}
}
Assert-UI home
Press-Point 755 21
Assert-Change settings
Press-Point 655 85
Assert-Change network
Press-Point 95 90
Press-Point 229 100
Start-Sleep 2
curl.exe -ksSf https://127.0.0.1:8443/ -o index.html
if($LASTEXITCODE -ne 0){throw 'HTTPS'}
Assert-UI home
foreach($y in 217,331,444){
 Press-Point 650 $y
 Assert-Change "page$y"
 Press-Point 95 90
 Assert-Change "back$y" $true
}
Press-Point 619 99
Assert-Change qr
Press-Point 320 312
Assert-Change backqr $true
Press-Point 755 21
Press-Point 651 135
Assert-Change background
Press-Point 93 87
Assert-Change backbg $true
curl.exe -ksSf -X POST -H "X-Tofo: 1" -d "{}" https://127.0.0.1:8443/api/door-request -o request.json
if($LASTEXITCODE -ne 0){throw 'request failed'}
Start-Sleep 3
Press-Point 650 217
Assert-Change approval
Press-Point 610 249
Start-Sleep 2
Assert-UI denied
$req=Get-Content -Raw request.json
$code=curl.exe -ks -o poll.txt -w '%{http_code}' -X POST -H "X-Tofo: 1" -d $req https://127.0.0.1:8443/api/door-poll
if($code -ne '400'){throw "reject not confirmed: $code"}
if(Get-NetTCPConnection -LocalPort 8444 -ErrorAction SilentlyContinue){throw 'second port'}
Stop-Process -Id $p.Id
