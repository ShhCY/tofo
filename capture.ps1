Add-Type -AssemblyName System.Drawing
Add-Type @'
using System;
using System.Runtime.InteropServices;
public class UI{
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
$h=$p.MainWindowHandle
if(!$h){Get-Content error.log;throw 'No HWND'}
[UI]::SetWindowPos($h,[IntPtr]::Zero,16,16,890,593,64)
Start-Sleep 2
$r=New-Object UI+RECT
[UI]::GetWindowRect($h,[ref]$r)
$w=$r.r-$r.l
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
Save-Screen home
Press-Point 756 20
Save-Screen settings
Press-Point 306 202
Press-Point 665 217
Save-Screen pending
Press-Point 265 144
Save-Screen online
Press-Point 396 148
Save-Screen history
Press-Point 783 93
Save-Screen policy
Press-Point 743 164
Save-Screen disabled
Press-Point 743 164
Press-Point 99 88
Press-Point 131 142
Press-Point 734 248
Save-Screen approved
Press-Point 94 87
Save-Screen updated
Stop-Process -Id $p.Id
if((Get-FileHash Windows-*.png | Sort-Object Hash -Unique).Count -ne 9){throw 'missing state'}
