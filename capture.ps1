Add-Type -AssemblyName System.Drawing
Add-Type @'
using System;
using System.Runtime.InteropServices;
public class UI{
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
 [UI]::PostMessage($h,512,0,$xy)
 [UI]::PostMessage($h,513,1,$xy)
 Start-Sleep -Milliseconds 200
 [UI]::PostMessage($h,514,0,$xy)
 Start-Sleep 1
 }
}
Stop-Process -Id $p.Id
if((Get-FileHash Windows-home.png).Hash -eq (Get-FileHash Windows-stopped.png).Hash){throw 'unchanged'}
