package main

import (
	"fmt"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	winreg "golang.org/x/sys/windows/registry"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

const trayEvent = win.WM_APP + 23

func loginStart(enable bool) error {
	key, _, err := winreg.CreateKey(winreg.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, winreg.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if !enable {
		return key.DeleteValue("Tofo")
	}
	file, err := os.Executable()
	if err != nil {
		return err
	}
	return key.SetStringValue("Tofo", fmt.Sprintf(`"%s" -startup`, file))
}
func trayFor(host win.HWND) *win.NOTIFYICONDATA {
	out := make(chan *win.NOTIFYICONDATA, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		proc := func(h win.HWND, msg uint32, w, l uintptr) uintptr {
			if msg == trayEvent {
				if l == win.WM_LBUTTONUP || l == win.WM_RBUTTONUP || l == 0x405 {
					win.ShowWindow(host, win.SW_RESTORE)
					win.SetForegroundWindow(host)
				}
				return 0
			}
			return win.DefWindowProc(h, msg, w, l)
		}
		instance := win.GetModuleHandle(nil)
		icon := win.LoadIcon(instance, win.MAKEINTRESOURCE(1))
		if icon == 0 {
			icon = win.LoadIcon(0, win.MAKEINTRESOURCE(win.IDI_APPLICATION))
		}
		wc := win.WNDCLASSEX{LpfnWndProc: windows.NewCallback(proc), HInstance: instance, LpszClassName: ptr("TofoTray3")}
		wc.CbSize = uint32(unsafe.Sizeof(wc))
		if win.RegisterClassEx(&wc) == 0 {
			out <- nil
			return
		}
		h := win.CreateWindowEx(0, wc.LpszClassName, ptr("TofoTray"), 0, 0, 0, 0, 0, 0, 0, instance, nil)
		if h == 0 {
			out <- nil
			return
		}
		n := &win.NOTIFYICONDATA{HWnd: h, UID: 1, UFlags: win.NIF_MESSAGE | win.NIF_ICON | win.NIF_TIP, UCallbackMessage: trayEvent, HIcon: icon}
		n.CbSize = uint32(unsafe.Sizeof(*n))
		copy(n.SzTip[:], syscall.StringToUTF16("来去"))
		if !win.Shell_NotifyIcon(win.NIM_ADD, n) {
			out <- nil
			return
		}
		out <- n
		var msg win.MSG
		for win.GetMessage(&msg, 0, 0, 0) > 0 {
			win.TranslateMessage(&msg)
			win.DispatchMessage(&msg)
		}
	}()
	return <-out
}
func notifyApproval(n *win.NOTIFYICONDATA) {
	if n == nil {
		return
	}
	b := *n
	b.UFlags = win.NIF_INFO
	copy(b.SzInfoTitle[:], syscall.StringToUTF16("来去 · 访问申请"))
	copy(b.SzInfo[:], syscall.StringToUTF16("请打开访问管理，核对申请终端的数字。"))
	win.Shell_NotifyIcon(win.NIM_MODIFY, &b)
}
