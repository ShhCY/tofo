package main

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

func ptr(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
func capacity(path string) [2]uint64 {
	var out [2]uint64
	if path != "" {
		windows.GetDiskFreeSpaceEx(ptr(path), &out[0], &out[1], nil)
	}
	return out
}
func put(h win.HWND, text string) {
	p := ptr(text)
	win.SendMessage(h, win.WM_SETTEXT, 0, uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
}
func get(h win.HWND) string {
	var b [4096]uint16
	win.SendMessage(h, win.WM_GETTEXT, uintptr(len(b)), uintptr(unsafe.Pointer(&b[0])))
	return strings.TrimSpace(windows.UTF16ToString(b[:]))
}

type config struct {
	Name, Dir, Quick, Port, Alias, Bind string
	ReadOnly                            bool
}
type notice struct {
	cmd  *exec.Cmd
	line string
}

const (
	serviceEvent = win.WM_APP + 1
	trayEvent    = win.WM_APP + 2
)

func launch() {
	runtime.LockOSThread()
	instance, err := windows.CreateMutex(nil, false, ptr("Local\\Tofo.Client"))
	if err != nil {
		win.MessageBox(0, ptr("请从任务栏或系统托盘打开已运行的来去。"), ptr("来去 Tofo"), win.MB_OK)
		return
	}
	defer windows.CloseHandle(instance)
	win.CoInitializeEx(nil, 2)
	defer win.CoUninitialize()
	home, _ := os.UserConfigDir()
	dir := filepath.Join(home, "Tofo")
	settings := filepath.Join(dir, "client.json")
	name, _ := os.Hostname()
	cfg := config{name, "", "", "8443", "共享文件", "0.0.0.0", false}
	readJSON(settings, &cfg)
	var window, device, root, drop, alias, port, bind, ro, start, stop, open, lan, state, heading win.HWND
	var controls []win.HWND
	var child *exec.Cmd
	var input io.WriteCloser
	var local, history string
	var tray win.NOTIFYICONDATA
	var hasTray bool
	events := make(chan notice, 32)
	alert := func(s string) { win.MessageBox(window, ptr(s), ptr("来去 Tofo"), win.MB_OK) }
	record := func(s string) {
		history = time.Now().Format("15:04:05") + "  " + s + "\r\n" + history
		if len(history) > 8000 {
			history = history[:8000]
		}
	}
	update := func() {
		for _, v := range controls {
			win.EnableWindow(v, child == nil)
		}
		win.EnableWindow(start, child == nil)
		win.EnableWindow(stop, child != nil)
		win.EnableWindow(open, local != "")
	}
	choose := func(field win.HWND) {
		var buf [260]uint16
		bi := win.BROWSEINFO{HwndOwner: window, PszDisplayName: &buf[0], LpszTitle: ptr("选择本机存储目录"), UlFlags: 0x51}
		id := win.SHBrowseForFolder(&bi)
		if id != 0 {
			defer win.CoTaskMemFree(id)
			if win.SHGetPathFromIDList(id, &buf[0]) {
				put(field, windows.UTF16ToString(buf[:]))
			}
		}
	}
	run := func() {
		if child != nil {
			return
		}
		cfg = config{get(device), get(root), get(drop), get(port), get(alias), get(bind), win.SendMessage(ro, win.BM_GETCHECK, 0, 0) == 1}
		if cfg.Bind == "" {
			cfg.Bind = "0.0.0.0"
		}
		if os.MkdirAll(dir, 0700) != nil || persist(settings, cfg) != nil {
			alert("保存参数失败")
			return
		}
		exe, e := os.Executable()
		if e != nil {
			alert(e.Error())
			return
		}
		args := []string{"-watch", "-name", cfg.Name, "-dir", cfg.Dir, "-quick", cfg.Quick, "-alias", cfg.Alias, "-bind", cfg.Bind, "-port", cfg.Port}
		if cfg.ReadOnly {
			args = append(args, "-ro")
		}
		cmd := exec.Command(exe, args...)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		out, e := cmd.StdoutPipe()
		if e != nil {
			alert(e.Error())
			return
		}
		cmd.Stderr = cmd.Stdout
		input, e = cmd.StdinPipe()
		if e != nil {
			alert(e.Error())
			return
		}
		if e = cmd.Start(); e != nil {
			alert(e.Error())
			return
		}
		child = cmd
		update()
		put(state, "正在启动…")
		go func(target win.HWND) {
			post := func(line string) { events <- notice{cmd, line}; win.PostMessage(target, serviceEvent, 0, 0) }
			scan := bufio.NewScanner(out)
			for scan.Scan() {
				if scan.Text() != "" {
					post(scan.Text())
				}
			}
			cmd.Wait()
			post("")
		}(window)
	}
	handle := func(m notice) {
		if child != m.cmd {
			return
		}
		s := m.line
		switch {
		case s == "":
			child = nil
			input.Close()
			local = ""
			put(state, "共享已停止")
			put(lan, "")
			record("停止服务")
		case strings.HasPrefix(s, "LOCAL "):
			local = s[6:]
		case strings.HasPrefix(s, "LAN "):
			a := strings.Split(s[4:], ",")[0]
			put(lan, a)
			record("启动服务 " + a)
		case strings.HasPrefix(s, "READ "):
			put(state, "服务运行中      只读口令   "+s[5:])
		case strings.HasPrefix(s, "ID "): // Fingerprint is displayed in the local web workspace.
		default:
			record(s)
			if local == "" {
				alert(s)
			}
		}
		update()
	}
	wndproc := func(h win.HWND, msg uint32, w, l uintptr) uintptr {
		switch msg {
		case win.WM_COMMAND:
			switch uint16(w) {
			case 1:
				run()
			case 2:
				if child != nil {
					input.Close()
				}
			case 3:
				if local != "" {
					win.ShellExecute(h, ptr("open"), ptr(local), nil, nil, win.SW_SHOWNORMAL)
				}
			case 4:
				choose(root)
			case 5:
				choose(drop)
			case 6:
				win.SendMessage(lan, win.EM_SETSEL, 0, ^uintptr(0))
				win.SendMessage(lan, win.WM_COPY, 0, 0)
			case 7:
				alert("本次运行日志\r\n" + history)
			case 8:
				win.DestroyWindow(h)
			case 9:
				put(root, "")
			}
			return 0
		case win.WM_CTLCOLORSTATIC:
			if heading != 0 && win.HWND(l) == heading {
				win.SetTextColor(win.HDC(w), 0x0c41c2)
				win.SetBkMode(win.HDC(w), win.TRANSPARENT)
				return uintptr(win.GetSysColorBrush(win.COLOR_BTNFACE))
			}
		case serviceEvent:
			select {
			case ev := <-events:
				handle(ev)
			default:
			}
			return 0
		case trayEvent:
			if l == win.WM_LBUTTONUP || l == win.WM_RBUTTONUP {
				win.ShowWindow(h, win.SW_RESTORE)
				win.SetForegroundWindow(h)
			}
			return 0
		case win.WM_CLOSE:
			if child != nil && hasTray {
				win.ShowWindow(h, win.SW_HIDE)
			} else {
				win.DestroyWindow(h)
			}
			return 0
		case win.WM_DESTROY:
			if input != nil {
				input.Close()
			}
			win.Shell_NotifyIcon(win.NIM_DELETE, &tray)
			win.PostQuitMessage(0)
			return 0
		}
		return win.DefWindowProc(h, msg, w, l)
	}
	inst := win.GetModuleHandle(nil)
	icon := win.LoadIcon(inst, win.MAKEINTRESOURCE(1))
	if icon == 0 {
		icon = win.LoadIcon(0, win.MAKEINTRESOURCE(win.IDI_APPLICATION))
	}
	wc := win.WNDCLASSEX{LpfnWndProc: windows.NewCallback(wndproc), HInstance: inst, HIcon: icon, HCursor: win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_ARROW)), HbrBackground: win.GetSysColorBrush(win.COLOR_BTNFACE), LpszClassName: ptr("TofoControl")}
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	if win.RegisterClassEx(&wc) == 0 {
		return
	}
	window = win.CreateWindowEx(0, wc.LpszClassName, ptr("来去 Tofo  ·  本机服务"), win.WS_CAPTION|win.WS_SYSMENU|win.WS_MINIMIZEBOX, win.CW_USEDEFAULT, win.CW_USEDEFAULT, 610, 595, 0, 0, inst, nil)
	if window == 0 {
		return
	}
	font := func(height, weight int32) win.HFONT {
		lf := win.LOGFONT{LfHeight: height, LfWeight: weight}
		copy(lf.LfFaceName[:], syscall.StringToUTF16("Microsoft YaHei UI"))
		return win.CreateFontIndirect(&lf)
	}
	normal := font(-15, 400)
	add := func(class, label string, x, y, w, h int32, id uintptr, style uint32) win.HWND {
		v := win.CreateWindowEx(0, ptr(class), ptr(label), style|win.WS_CHILD|win.WS_VISIBLE, x, y, w, h, window, win.HMENU(id), inst, nil)
		win.SendMessage(v, win.WM_SETFONT, uintptr(normal), 1)
		return v
	}
	label := func(text string, x, y, w int32) win.HWND { return add("STATIC", text, x, y, w, 30, 0, 0) }
	btn := func(text string, x, y, width int32, id uintptr) win.HWND {
		return add("BUTTON", text, x, y, width, 35, id, win.WS_TABSTOP)
	}
	field := func(title, value string, x, y, width int32) win.HWND {
		label(title, x, y+4, 84)
		return add("EDIT", value, x+90, y, width, 28, 0, win.WS_BORDER|win.ES_AUTOHSCROLL|win.WS_TABSTOP)
	}
	heading = label("来去 Tofo", 24, 18, 154)
	win.SendMessage(heading, win.WM_SETFONT, uintptr(font(-25, 700)), 1)
	state = label("共享已停止", 186, 24, 382)
	start = btn("启动共享", 24, 66, 122, 1)
	stop = btn("停止共享", 157, 66, 122, 2)
	open = btn("打开工作区 · 配对与二维码", 291, 66, 272, 3)
	lan = field("访问地址", "", 24, 122, 344)
	win.SendMessage(lan, win.EM_SETREADONLY, 1, 0)
	btn("复制", 468, 118, 95, 6)
	device = field("设备名称", cfg.Name, 24, 176, 196)
	port = field("端口", cfg.Port, 336, 176, 137)
	bind = field("监听地址", cfg.Bind, 24, 221, 196)
	label("0.0.0.0 表示全部局域网接口", 336, 225, 240)
	root = field("共享目录", cfg.Dir, 24, 266, 275)
	pick := btn("选择", 400, 262, 76, 4)
	clear := btn("清除", 486, 262, 77, 9)
	alias = field("目录别名", cfg.Alias, 24, 311, 196)
	ro = add("BUTTON", "共享目录只读", 337, 311, 225, 28, 0, win.BS_AUTOCHECKBOX|win.WS_TABSTOP)
	if cfg.ReadOnly {
		win.SendMessage(ro, win.BM_SETCHECK, 1, 0)
	}
	drop = field("快传位置", cfg.Quick, 24, 356, 344)
	quickPick := btn("选择", 468, 352, 95, 5)
	label("目录留空时仅开启快传。快传位置留空时使用应用数据目录。", 24, 407, 550)
	label("运行时关闭窗口将收起到托盘。电脑休眠会中断共享。", 24, 439, 550)
	btn("查看日志", 24, 490, 120, 7)
	btn("停止并退出", 420, 490, 143, 8)
	controls = []win.HWND{device, port, root, alias, drop, bind, ro, pick, clear, quickPick}
	tray = win.NOTIFYICONDATA{HWnd: window, UID: 1, UFlags: win.NIF_MESSAGE | win.NIF_ICON | win.NIF_TIP, UCallbackMessage: trayEvent, HIcon: icon}
	tray.CbSize = uint32(unsafe.Sizeof(tray))
	copy(tray.SzTip[:], syscall.StringToUTF16("来去 Tofo"))
	hasTray = win.Shell_NotifyIcon(win.NIM_ADD, &tray)
	update()
	win.ShowWindow(window, win.SW_SHOWNORMAL)
	var msg win.MSG
	for win.GetMessage(&msg, 0, 0, 0) > 0 {
		if !win.IsDialogMessage(window, &msg) {
			win.TranslateMessage(&msg)
			win.DispatchMessage(&msg)
		}
	}
}
