package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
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
	Mounts                                         []mountSpec
	Name, Dir, Quick, Port, Alias, Bind, LocalPort string
	ReadOnly                                       bool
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
		win.MessageBox(0, ptr("请从任务栏或系统托盘打开已运行的来去。"), ptr("来去"), win.MB_OK)
		return
	}
	defer windows.CloseHandle(instance)
	win.CoInitializeEx(nil, 2)
	defer win.CoUninitialize()
	home, _ := os.UserConfigDir()
	dir := filepath.Join(home, "Tofo")
	settings := filepath.Join(dir, "client.json")
	name, _ := os.Hostname()
	cfg := config{Name: name, Port: "8443", LocalPort: "8444", Alias: "共享文件", Bind: "0.0.0.0"}
	readJSON(settings, &cfg)
	if old, err := os.ReadFile(settings); err == nil {
		backup := filepath.Join(dir, "client.before-alpha2.json")
		if _, err = os.Stat(backup); os.IsNotExist(err) {
			if writeAtomic(backup, old) != nil {
				win.MessageBox(0, ptr("无法备份原配置，请检查配置目录权限"), ptr("来去"), win.MB_OK)
				return
			}
		}
	}
	for i := range cfg.Mounts {
		if cfg.Mounts[i].UID == "" {
			cfg.Mounts[i].UID = token()
		}
	}
	var window, device, root, drop, alias, port, admin, bind, ro, start, stop, open, lan, state, heading win.HWND
	var controls []win.HWND
	var child *exec.Cmd
	var input io.WriteCloser
	var local, history string
	var tray win.NOTIFYICONDATA
	var hasTray bool
	events := make(chan notice, 32)
	alert := func(s string) { win.MessageBox(window, ptr(s), ptr("来去"), win.MB_OK) }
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
	var exclude, position, disabled, skip win.HWND
	entries := cfg.Mounts
	if entries == nil && cfg.Dir != "" {
		entries = []mountSpec{{Dir: cfg.Dir, Alias: cfg.Alias, ReadOnly: cfg.ReadOnly}}
	}
	blank := mountSpec{ReadOnly: true}
	if len(entries) == 0 {
		entries = append(entries, blank)
	}
	current := 0
	checked := func(h win.HWND) bool { return win.SendMessage(h, win.BM_GETCHECK, 0, 0) == 1 }
	mark := func(h win.HWND, v bool) {
		var value uintptr
		if v {
			value = 1
		}
		win.SendMessage(h, win.BM_SETCHECK, value, 0)
	}
	capture := func() {
		uid := entries[current].UID
		if uid == "" || get(root) != entries[current].Dir {
			uid = token()
		}
		entries[current] = mountSpec{UID: uid, Dir: get(root), Alias: get(alias), ReadOnly: checked(ro), Disabled: checked(disabled), NoIndex: checked(skip), Exclude: strings.Split(get(exclude), ";")}
	}
	render := func() {
		entry := entries[current]
		put(position, fmt.Sprintf("资源  %d / %d", current+1, len(entries)))
		put(root, entry.Dir)
		put(alias, entry.Alias)
		put(exclude, strings.Join(entry.Exclude, ";"))
		mark(ro, entry.ReadOnly)
		mark(disabled, entry.Disabled)
		mark(skip, entry.NoIndex)
	}

	run := func() {
		if child != nil {
			return
		}
		capture()
		cfg = config{Name: get(device), Quick: get(drop), Port: get(port), LocalPort: get(admin), Bind: get(bind), Mounts: []mountSpec{}}
		p, _ := strconv.Atoi(cfg.Port)
		a, _ := strconv.Atoi(cfg.LocalPort)
		if p < 1 || p > 65535 || a < 1 || a > 65535 || p == a {
			alert("请输入两个不同的端口（1–65535）")
			return
		}
		for _, item := range entries {
			if item.Dir == "" {
				continue
			}
			if !component(item.Alias) || !filepath.IsAbs(item.Dir) {
				alert("请填写绝对路径与资源名称")
				return
			}
			cfg.Mounts = append(cfg.Mounts, item)
		}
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
		raw, _ := json.Marshal(cfg.Mounts)
		args := []string{"-watch", "-name", cfg.Name, "-mounts", string(raw), "-quick", cfg.Quick, "-bind", cfg.Bind, "-port", cfg.Port, "-local-port", cfg.LocalPort}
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
		case s == "ACCESS pending":
			put(state, "有访问请求，请打开「当前访问」")
		case s == "ACCESS cleared":
			put(state, "服务运行中")
		case strings.HasPrefix(s, "READ "):
			put(state, "服务运行中")
		case strings.HasPrefix(s, "ID "): // Fingerprint is displayed in the local web workspace.
		default:
			record(s)
			if local == "" {
				alert(s)
			}
		}
		update()
	}
	var tabs [3][]win.HWND
	showTab := func(i int) {
		for n, group := range tabs {
			for _, h := range group {
				if n == i {
					win.ShowWindow(h, win.SW_SHOW)
				} else {
					win.ShowWindow(h, win.SW_HIDE)
				}
			}
		}
	}
	dark := win.CreateBrushIndirect(&win.LOGBRUSH{LbColor: 0x161515})
	defer win.DeleteObject(win.HGDIOBJ(dark))
	wndproc := func(h win.HWND, msg uint32, w, l uintptr) uintptr {
		switch msg {
		case win.WM_COMMAND:
			switch uint16(w) {
			case 24, 25:
				if local != "" {
					page := "access"
					if uint16(w) == 25 {
						page = "belongs"
					}
					win.ShellExecute(h, ptr("open"), ptr(local+"&page="+page), nil, nil, win.SW_SHOWNORMAL)
				} else {
					alert("请先启动服务")
				}
			case 21, 22, 23:
				showTab(int(uint16(w)) - 21)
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
				if get(root) != "" && get(alias) == "" {
					put(alias, filepath.Base(get(root)))
				}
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
				if win.MessageBox(h, ptr("移除该共享配置？保留原文件。"), ptr("来去"), win.MB_YESNO) != win.IDYES {
					return 0
				}
				entries = append(entries[:current], entries[current+1:]...)
				if len(entries) == 0 {
					entries = append(entries, blank)
				}
				current = min(current, len(entries)-1)
				render()
			case 10, 11:
				capture()
				delta := 1
				if w == 10 {
					delta = -1
				}
				current = (current + len(entries) + delta) % len(entries)
				render()
			case 12:
				capture()
				if entries[current].Dir != "" {
					entries = append(entries, blank)
					current = len(entries) - 1
				}
				render()
				choose(root)
				if get(root) != "" && get(alias) == "" {
					put(alias, filepath.Base(get(root)))
				}
			}
			return 0
		case win.WM_CTLCOLORSTATIC, win.WM_CTLCOLOREDIT:
			win.SetTextColor(win.HDC(w), 0xe8ebef)
			if heading != 0 && win.HWND(l) == heading {
				win.SetTextColor(win.HDC(w), 0x6596ce)
			}
			win.SetBkColor(win.HDC(w), 0x161515)
			return uintptr(dark)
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
	wc := win.WNDCLASSEX{LpfnWndProc: windows.NewCallback(wndproc), HInstance: inst, HIcon: icon, HCursor: win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_ARROW)), HbrBackground: dark, LpszClassName: ptr("TofoControl")}
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	if win.RegisterClassEx(&wc) == 0 {
		return
	}
	window = win.CreateWindowEx(0, wc.LpszClassName, ptr("来去  ·  本机服务"), win.WS_CAPTION|win.WS_SYSMENU|win.WS_MINIMIZEBOX, win.CW_USEDEFAULT, win.CW_USEDEFAULT, 610, 703, 0, 0, inst, nil)
	if window == 0 {
		return
	}
	font := func(height, weight int32) win.HFONT {
		lf := win.LOGFONT{LfHeight: height, LfWeight: weight}
		copy(lf.LfFaceName[:], syscall.StringToUTF16("Microsoft YaHei UI"))
		return win.CreateFontIndirect(&lf)
	}
	normal := font(-15, 400)
	section := -1
	offset := int32(0)
	add := func(class, label string, x, y, w, h int32, id uintptr, style uint32) win.HWND {
		v := win.CreateWindowEx(0, ptr(class), ptr(label), style|win.WS_CHILD|win.WS_VISIBLE, x, y+offset, w, h, window, win.HMENU(id), inst, nil)
		if section >= 0 {
			tabs[section] = append(tabs[section], v)
		}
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
	heading = label("来去", 24, 18, 154)
	win.SendMessage(heading, win.WM_SETFONT, uintptr(font(-25, 700)), 1)
	state = label("共享已停止", 186, 24, 382)
	start = btn("启动共享", 24, 66, 122, 1)
	stop = btn("停止共享", 157, 66, 122, 2)
	open = btn("开始来去", 291, 66, 272, 3)
	lan = field("访问地址", "", 24, 122, 344)
	win.SendMessage(lan, win.EM_SETREADONLY, 1, 0)
	btn("复制", 468, 118, 95, 6)
	btn("资源", 24, 170, 172, 21)
	btn("网络服务", 207, 170, 172, 22)
	btn("节点信息", 390, 170, 172, 23)
	section = 2
	offset = 62
	label("Windows  ·  "+name, 24, 230, 500)
	device = field("节点名称", cfg.Name, 24, 176, 196)
	section = 1
	port = field("局域网端口", cfg.Port, 336, 176, 137)
	bind = field("监听地址", cfg.Bind, 24, 221, 196)
	admin = field("本机端口", cfg.LocalPort, 336, 221, 137)
	section = 0
	offset = -24
	position = label("", 24, 270, 155)
	prev := btn("上一项", 184, 261, 80, 10)
	next := btn("下一项", 272, 261, 80, 11)
	addRoot := btn("＋ 添加", 360, 261, 98, 12)
	clear := btn("移除", 466, 261, 97, 9)
	root = field("实际路径", "", 24, 310, 344)
	pick := btn("选择", 468, 307, 95, 4)
	alias = field("资源名称", "", 24, 352, 190)
	ro = add("BUTTON", "只读", 318, 353, 70, 28, 0, win.BS_AUTOCHECKBOX|win.WS_TABSTOP)
	disabled = add("BUTTON", "停用", 388, 353, 70, 28, 0, win.BS_AUTOCHECKBOX|win.WS_TABSTOP)
	skip = add("BUTTON", "不建索引", 458, 353, 106, 28, 0, win.BS_AUTOCHECKBOX|win.WS_TABSTOP)
	exclude = field("排除目录", "", 24, 397, 449)
	label("填写相对路径，用英文分号分隔。启用的目录不可重叠或重名。", 24, 431, 552)
	drop = field("快传位置", cfg.Quick, 24, 481, 344)
	quickPick := btn("选择", 468, 477, 95, 5)
	section = -1
	offset = 0
	showTab(0)
	label("启动时保存所有配置。运行时关闭窗口将收起到托盘。", 24, 538, 555)
	btn("运行日志", 24, 586, 105, 7)
	btn("当前访问", 138, 586, 120, 24)
	btn("所属空间", 268, 586, 120, 25)
	btn("停止并退出", 420, 586, 143, 8)
	controls = []win.HWND{device, port, admin, root, alias, drop, bind, ro, pick, clear, quickPick, prev, next, addRoot, disabled, skip, exclude}
	render()
	tray = win.NOTIFYICONDATA{HWnd: window, UID: 1, UFlags: win.NIF_MESSAGE | win.NIF_ICON | win.NIF_TIP, UCallbackMessage: trayEvent, HIcon: icon}
	tray.CbSize = uint32(unsafe.Sizeof(tray))
	copy(tray.SzTip[:], syscall.StringToUTF16("来去"))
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

func hideMedia(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
