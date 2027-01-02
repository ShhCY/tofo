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
foreach($s in 'home','stopped','restarted'){
 $img=New-Object Drawing.Bitmap($w,$b)
 $g=[Drawing.Graphics]::FromImage($img)
 $g.CopyFromScreen($r.l,$r.t,0,0,$img.Size)
 $img.Save("$pwd/Windows-$s.png",[Drawing.Imaging.ImageFormat]::Png)
 $g.Dispose()
 $img.Dispose()
 if($s -ne 'restarted'){
 $xy=[int]($w*230/890)+65536*[int]($b*101/593)
 [UI]::SetCursorPos(($r.l+230),($r.t+101))
 Start-Sleep -Milliseconds 250
 [UI]::mouse_event(2,0,0,0,0)
 Start-Sleep -Milliseconds 150
 [UI]::mouse_event(4,0,0,0,0)
 Start-Sleep 1
 }
}
Stop-Process -Id $p.Id
if((Get-FileHash Windows-home.png).Hash -eq (Get-FileHash Windows-stopped.png).Hash){throw 'unchanged'}
