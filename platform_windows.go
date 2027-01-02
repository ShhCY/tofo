package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/font/opentype"
	"gioui.org/io/clipboard"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/lxn/win"
	qr "github.com/skip2/go-qrcode"
	ic "golang.org/x/exp/shiny/materialdesign/icons"
	"golang.org/x/sys/windows"
	"image"
	"image/color"
	"io"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

//go:embed windows/subset.ttf
var data []byte

//go:embed android/src/main/assets/symbols.txt
var symbols string

func rgb(c int) color.NRGBA { return color.NRGBA{byte(c >> 16), byte(c >> 8), byte(c), 255} }

const (
	fg    = 0xf4eee7
	clay  = 0xce9665
	muted = 0xc3ab91
	rule  = 0x403934
	bg    = 0x0c0b0b
)

func ptr(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
func capacity(path string) [2]uint64 {
	var out [2]uint64
	if path != "" {
		windows.GetDiskFreeSpaceEx(ptr(path), &out[0], &out[1], nil)
	}
	return out
}

type config struct {
	Mounts                                                                []mountSpec
	Name, Dir, Quick, Port, Alias, Bind                                   string
	Login, StartHidden, CloseTray, NoDiscovery, Lock, KeepAwake, ReadOnly bool
}

func hideMedia(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }

type uiSnapshot struct {
	Online, Resources map[string]string
	Pending           []door
	Active            map[string]grant
	Spaces            map[string]struct {
		Name   string
		Paused bool
	}
	Guest, Quick, Remember, Bound, Migration bool
	Tx, Rx                                   int64
}

func shorten(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
func verifyUser() bool {
	cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", `
 $ErrorActionPreference="Stop"
 Add-Type -AssemblyName System.Runtime.WindowsRuntime
 $op=[Windows.Security.Credentials.UI.UserConsentVerifier,Windows.Security.Credentials.UI,ContentType=WindowsRuntime]::RequestVerificationAsync("Tofo")
 $t=[Windows.Security.Credentials.UI.UserConsentVerificationResult,Windows.Security.Credentials.UI,ContentType=WindowsRuntime]
 $m=[System.WindowsRuntimeSystemExtensions].GetMethods()|Where-Object {$_.Name -eq 'AsTask' -and $_.IsGenericMethod -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation`+"`"+`1'}|Select-Object -First 1
 if($m.MakeGenericMethod($t).Invoke($null,@($op)).Result.ToString() -eq 'Verified'){exit 0};exit 1`)
	hideMedia(cmd)
	return cmd.Run() == nil
}
func launch() {
	go func() {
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
		cfg := config{Name: name, Port: "8443", Alias: "共享文件", Bind: "0.0.0.0"}

		os.MkdirAll(dir, 0700)
		readJSON(settings, &cfg)
		if cfg.Mounts == nil && cfg.Dir != "" {
			cfg.Mounts = []mountSpec{{Dir: cfg.Dir, Alias: cfg.Alias, ReadOnly: cfg.ReadOnly}}
		}
		for j := range cfg.Mounts {
			if cfg.Mounts[j].UID == "" {
				cfg.Mounts[j].UID = token()
			}
		}
		cfg.Dir = ""
		w := new(app.Window)
		var window win.HWND
		var tray *win.NOTIFYICONDATA
		lastPending := 0
		started := false
		alert := func(s string) { w.Run(func() { win.MessageBox(window, ptr(s), ptr("来去"), win.MB_OK) }) }
		ask := func(s string) bool {
			var yes bool
			w.Run(func() {
				yes = win.MessageBox(window, ptr(s), ptr("来去"), win.MB_YESNO|win.MB_DEFBUTTON2) == win.IDYES
			})
			return yes
		}
		save := func() {
			if err := persist(settings, cfg); err != nil {
				alert(err.Error())
			}
		}
		save()
		locked := cfg.Lock
		var svc *engine
		var snap uiSnapshot
		var addr string
		logs := filepath.Join(dir, "service.log")
		logEvent := func(msg string) {
			file, err := os.OpenFile(logs, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
			if err == nil {
				fmt.Fprintln(file, time.Now().Format(time.DateTime), msg)
				file.Close()
			}
		}
		awake := windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadExecutionState")
		stop := func() {
			if svc != nil {
				svc.stop()
				svc = nil
				logEvent("已停止")
			}
			snap = uiSnapshot{}
			addr = ""
			awake.Call(0x80000000)
		}
		start := func() {
			port, err := strconv.Atoi(cfg.Port)
			if err != nil || port < 1 || port > 65535 {
				alert("端口无效")
				return
			}
			raw, _ := json.Marshal(cfg.Mounts)
			svc, err = startEngine(options{NoDiscovery: cfg.NoDiscovery, Home: dir, Bind: cfg.Bind, Port: port, Name: cfg.Name, Quick: cfg.Quick, Mounts: string(raw)})
			if err != nil {
				logEvent(err.Error())
				alert(err.Error())
				return
			}
			addr = strings.Split(svc.info().LAN, ",")[0]
			logEvent("启动 " + addr)
			if cfg.KeepAwake {
				awake.Call(0x80000001)
			}
		}
		do := func(op, id, mode, res, remember string) bool {
			if svc == nil {
				alert("请先启动服务")
				return false
			}
			b, _ := json.Marshal(map[string]string{"Op": op, "ID": id, "Mode": mode, "Resources": res, "Remember": remember})
			v := svc.n.control(string(b))
			if strings.HasPrefix(v, "Error: ") {
				alert(v[7:])
				return false
			}
			return true
		}
		open := func(bind bool) {
			if svc == nil {
				alert("请先启动服务")
				return
			}
			url := addr
			if bind {
				if !ask("在本机浏览器登录并关联此节点？链接 5 分钟内有效，请勿分享。") {
					return
				}
				var x struct{ Token string }
				json.Unmarshal([]byte(svc.n.control(`{"Op":"bind"}`)), &x)
				url += "#bind=" + x.Token
			}
			win.ShellExecute(0, ptr("open"), ptr(url), nil, nil, win.SW_SHOWNORMAL)
		}
		browse := func() string {
			var buf [260]uint16
			bi := win.BROWSEINFO{HwndOwner: window, PszDisplayName: &buf[0], LpszTitle: ptr("选择本机存储目录"), UlFlags: 0x51}
			id := win.SHBrowseForFolder(&bi)
			if id != 0 {
				defer win.CoTaskMemFree(id)
				if win.SHGetPathFromIDList(id, &buf[0]) {
					return windows.UTF16ToString(buf[:])

				}
			}
			return ""
		}

		choose := func() string {
			var path string
			w.Run(func() { win.CoInitializeEx(nil, 2); defer win.CoUninitialize(); path = browse() })
			return path
		}
		w.Option(app.Title("Tofo"), app.Decorated(false), app.Size(890, 593))
		th := material.NewTheme()
		fonts, err := opentype.ParseCollection(data)
		if err != nil {
			panic(err)
		}
		th.Shaper = text.NewShaper(text.WithCollection(fonts))
		var ops op.Ops
		var toggle, exit widget.Clickable
		var buttons [80]widget.Clickable
		page, tab := 0, 0

		var editor [3]widget.Editor
		for j := range editor {
			editor[j].SingleLine = true
		}
		// Sample without blocking the input loop on SQLite or an offline volume.
		type sample struct {
			source *engine
			addr   string
			data   uiSnapshot
		}
		samples := make(chan sample, 1)
		var sampling bool
		var probeAt, diskAt time.Time
		disks := make(chan map[string][2]uint64, 1)
		var checking bool
		var space map[string][2]uint64
		var last time.Time
		var tx, rx int64
		var history [2][60]float64
		menu := false
		hint := ""
		offset := 0
		var action [80]func()
		go func() {
			for range time.Tick(time.Second) {
				w.Invalidate()
			}
		}()
		for {
			switch e := w.Event().(type) {
			case app.Win32ViewEvent:
				window = win.HWND(e.HWND)
				if window != 0 && !started {
					started = true
					tray = trayFor(window)
					if len(os.Args) > 1 && os.Args[1] == "-startup" && cfg.Login {
						start()
						if cfg.StartHidden && tray != nil {
							w.Run(func() { win.ShowWindow(window, win.SW_HIDE) })
						}
					}
				}
			case app.DestroyEvent:
				stop()
				if tray != nil {
					win.Shell_NotifyIcon(win.NIM_DELETE, tray)
				}
				os.Exit(0)
			case app.FrameEvent:
				g := app.NewContext(&ops, e)
				if locked {
					paint.Fill(&ops, rgb(bg))
					if win.IsWindowVisible(window) && !win.IsIconic(window) {
						if verifyUser() {
							locked = false
							g.Execute(op.InvalidateCmd{})
						} else {
							w.Perform(system.ActionMinimize)
						}
					}
					e.Frame(&ops)
					continue
				}
				if exit.Clicked(g) {
					if cfg.CloseTray && svc != nil && tray != nil {
						locked = cfg.Lock
						w.Run(func() { win.ShowWindow(window, win.SW_HIDE) })
						g.Execute(op.InvalidateCmd{})
						e.Frame(&ops)
						continue
					}
					if svc == nil || ask("停止共享并退出？") {
						stop()
						if tray != nil {
							win.Shell_NotifyIcon(win.NIM_DELETE, tray)
						}
						os.Exit(0)
					}
				}
				if toggle.Clicked(g) {
					if svc != nil {
						stop()
					} else {
						start()
					}
				}
				for id := range buttons {
					if buttons[id].Clicked(g) && action[id] != nil {
						// The click already belongs to this frame. Never synchronously
						// request another driver wakeup while dispatching it.
						done := make(chan struct{})
						go func(key int) {
							select {
							case <-done:
							case <-time.After(6 * time.Second):
								buf := make([]byte, 256<<10)
								size := runtime.Stack(buf, true)
								logEvent(fmt.Sprintf("Slow control %d\n%s", key, buf[:size]))
							}
						}(id)
						action[id]()
						close(done)
					}
					action[id] = nil
				}
				paint.Fill(&ops, rgb(bg))
				on := svc != nil
				select {
				case x := <-samples:
					sampling = false
					if x.source == svc {
						addr, snap = x.addr, x.data
					}
				default:
				}
				if on && !sampling && time.Now().After(probeAt) {
					sampling = true
					probeAt = time.Now().Add(750 * time.Millisecond)
					go func(src *engine) {
						x := sample{source: src, addr: strings.Split(src.info().LAN, ",")[0]}
						json.Unmarshal([]byte(src.n.control(`{"Op":"list"}`)), &x.data)
						samples <- x
						w.Invalidate()
					}(svc)
				}
				if time.Since(last) >= time.Second {
					for k, v := range []int64{snap.Tx - tx, snap.Rx - rx} {
						copy(history[k][:], history[k][1:])
						history[k][59] = max(0, float64(v)/time.Since(last).Seconds()/1048576)
					}
					last = time.Now()
					tx = snap.Tx
					rx = snap.Rx
				}
				guest, trust, quick := snap.Guest, snap.Remember, snap.Quick
				pending := len(snap.Pending) > 0
				if len(snap.Pending) > lastPending {
					notifyApproval(tray)
				}
				lastPending = len(snap.Pending)
				settingsLabels := []string{"网络服务", "后台运行", "外观", "语言", "应用锁", "运行日志", "关于"}

				scale := min(float32(g.Constraints.Max.X)/890, float32(g.Constraints.Max.Y)/593)
				tr := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(scale, scale))).Push(&ops)
				g.Metric.PxPerDp = 1
				g.Metric.PxPerSp = 1
				at := func(x, y, a, b int, f layout.Widget) {
					defer op.Offset(image.Pt(x, y)).Push(&ops).Pop()
					t := g
					t.Constraints = layout.Exact(image.Pt(a, b))
					f(t)
				}
				box := func(x, y, a, b, r, c int) {
					paint.FillShape(&ops, rgb(c), clip.UniformRRect(image.Rect(x, y, x+a, y+b), r).Op(&ops))
				}
				label := func(x, y, n, c int, s string) {
					at(x, y, 400, 38, func(t layout.Context) layout.Dimensions {
						t.Constraints.Min = image.Point{}
						l := material.Label(th, unit.Sp(n), s)
						l.Color = rgb(c)
						return l.Layout(t)
					})
				}
				icon := func(x, y, n int, d []byte) {
					i, _ := widget.NewIcon(d)
					at(x, y, n, n, func(t layout.Context) layout.Dimensions { return i.Layout(t, rgb(fg)) })
				}
				stroke := func(c int, width float32, fn func(*clip.Path)) {
					var p clip.Path
					p.Begin(&ops)
					fn(&p)
					paint.FillShape(&ops, rgb(c), clip.Stroke{Path: p.End(), Width: width}.Op())
				}
				stroke(clay, 2.7, func(p *clip.Path) {
					p.MoveTo(f32.Pt(28, 21))
					p.CubeTo(f32.Pt(22, 15), f32.Pt(16, 19), f32.Pt(16, 25))
					p.CubeTo(f32.Pt(16, 33), f32.Pt(27, 35), f32.Pt(31, 25))
					p.CubeTo(f32.Pt(35, 15), f32.Pt(46, 17), f32.Pt(46, 25))
					p.CubeTo(f32.Pt(46, 31), f32.Pt(40, 35), f32.Pt(34, 29))
				})
				label(59, 10, 18, fg, "来去")
				label(784, 6, 18, fg, "−     □     ×")
				hit := func(x, y int, b *widget.Clickable) {
					at(x, y, 54, 40, func(t layout.Context) layout.Dimensions {
						return b.Layout(t, func(u layout.Context) layout.Dimensions { return layout.Dimensions{Size: u.Constraints.Min} })
					})
				}
				hit(842, 0, &exit)
				btn := func(id, x, y, a, b int) {
					at(x, y, a, b, func(t layout.Context) layout.Dimensions {
						return buttons[id].Layout(t, func(u layout.Context) layout.Dimensions { return layout.Dimensions{Size: u.Constraints.Min} })
					})
				}
				const grey = 0xafa9a4
				const panel = 0x201e1d

				region := clip.Rect(image.Rect(0, 0, 720, 43)).Push(&ops)
				system.ActionInputOp(system.ActionMove).Add(&ops)
				region.Pop()
				btn(70, 770, 0, 35, 42)
				action[70] = func() { locked = cfg.Lock; w.Perform(system.ActionMinimize) }
				btn(71, 810, 0, 30, 42)
				action[71] = func() {
					w.Run(func() {
						if win.IsZoomed(window) {
							win.ShowWindow(window, win.SW_RESTORE)
						} else {
							win.ShowWindow(window, win.SW_MAXIMIZE)
						}
					})
				}
				glyph := func(j, x, y int) {
					stroke(fg, 1.35, func(p *clip.Path) {
						for _, seg := range strings.Split(strings.Split(symbols, "\n")[j], "|") {
							for n, pair := range strings.Fields(seg) {
								var dx, dy float32
								fmt.Sscanf(pair, "%f,%f", &dx, &dy)
								pt := f32.Pt(float32(x)+dx, float32(y)+dy)
								if n == 0 {
									p.MoveTo(pt)
								} else {
									p.LineTo(pt)
								}
							}
						}
					})
				}
				network := func() {
					page = 5
					for j, v := range []string{cfg.Name, cfg.Port, cfg.Bind} {
						editor[j].SetText(v)
					}
				}
				if page == 0 {
					if !menu && hint == "" {
						action[0] = func() { menu = true }
						action[1] = func() {
							page = 1
							offset = 0
							tab = 1
							if pending {
								tab = 0
							}
						}
						action[17] = func() { page = 3; offset = 0 }
						action[18] = func() { page = 4; offset = 0 }
						btn(27, 710, 80, 150, 45)
						action[27] = func() { open(false) }
						btn(28, 535, 80, 40, 45)
						action[28] = func() {
							if on {
								g.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(addr))})
							}
						}
						btn(29, 603, 80, 40, 45)
						action[29] = func() {
							if on {
								hint = "qr"
							}
						}
						btn(30, 102, 82, 96, 43)
						action[30] = network
					}

					icon(745, 11, 21, ic.ActionSettings)
					if !menu && hint == "" {
						btn(0, 728, 0, 52, 48)
						hit(203, 81, &toggle)
					}
					icon(34, 84, 35, ic.HardwareDesktopWindows)
					for _, x := range []int{95, 281, 668} {
						box(x, 83, 1, 38, 0, rule)
					}
					label(110, 79, 15, fg, shorten(cfg.Name, 6)+" ›")
					status, addr, c, off := "运行中", addr, clay, 0
					if !on {
						status, addr, c, off = "已停止", "服务未启动", rule, -20
					}
					box(115, 110, 8, 8, 4, map[bool]int{true: 0x47b562, false: rule}[on])
					label(131, 104, 13, fg, status)
					box(209, 91, 42, 22, 11, c)
					box(231+off, 93, 18, 18, 9, fg)
					label(319, 88, 15, fg, addr)
					icon(540, 89, 23, ic.ContentContentCopy)
					box(586, 90, 1, 22, 0, rule)
					for _, xy := range [][2]int{{610, 90}, {622, 90}, {610, 102}} {
						x, y := xy[0], xy[1]
						box(x, y, 9, 9, 0, fg)
						box(x+1, y+1, 7, 7, 0, bg)
						box(x+3, y+3, 3, 3, 0, fg)
					}
					box(622, 102, 4, 4, 0, fg)
					box(628, 106, 3, 5, 0, fg)
					box(622, 108, 3, 3, 0, fg)
					box(713, 83, 144, 37, 7, c)
					label(751, 88, 17, bg, "开始来去")
					box(545, 171, 1, 333, 0, rule)

					peak := max(1., math.Ceil(max(slices.Max(history[0][:]), slices.Max(history[1][:]))))
					for j := 0; j <= 8; j++ {
						y := 344 - 17*j
						box(78, y, 430, 1, 0, 0x262221)
						label(29, y-8, 10, muted, fmt.Sprintf("%.1f MB/s", peak*float64(j)/8))
					}
					for j := 0; j <= 10; j++ {
						x := 78 + 43*j
						box(x, 208, 1, 136, 0, 0x262221)
						label(x-13, 349, 10, muted, time.Now().Add(time.Duration(j*6-60)*time.Second).Format("04:05"))
					}
					for k, col := range []int{clay, muted} {
						x := 34 + k*222
						box(x, 177, 21, 2, 1, col)

						label(x+30, 167, 13, fg, fmt.Sprintf("%s %.2f MB/s", []string{"↑ 上传", "↓ 下载"}[k], history[k][59]))
						stroke(col, 2, func(p *clip.Path) {
							var prev float32
							for j, v := range history[k] {
								x := float32(78 + 430*j/59)
								y := 344 - float32(v/peak)*136
								if j == 0 {
									p.MoveTo(f32.Pt(x, y))
								} else {
									p.CubeTo(f32.Pt(x-4, prev), f32.Pt(x-4, y), f32.Pt(x, y))
								}
								prev = y
							}
						})
					}
					label(34, 402, 16, fg, "存储空间")
					drives := map[string]bool{}
					num := 0
					for _, m := range cfg.Mounts {
						if !m.Disabled {
							num++
							drives[filepath.VolumeName(m.Dir)] = true
						}
					}
					if len(drives) == 0 {
						drives[filepath.VolumeName(dir)] = true
					}
					select {
					case space = <-disks:
						checking = false
					default:
					}
					if !checking && time.Now().After(diskAt) {
						checking = true
						diskAt = time.Now().Add(10 * time.Second)
						go func() {
							values := map[string][2]uint64{}
							for d := range drives {
								values[d] = capacity(d + string(os.PathSeparator))
							}
							disks <- values
							w.Invalidate()
						}()
					}
					for j, d := range slices.Sorted(maps.Keys(drives)) {
						if j > 3 {
							break
						}
						c := space[d]
						if c[1] == 0 {
							continue
						}
						y := 443 + 31*j
						ratio := 1 - float64(c[0])/float64(c[1])
						label(34, y, 14, fg, shorten(d, 7))
						label(93, y, 13, fg, fmt.Sprintf("%.1f / %.1f GB", float64(c[1]-c[0])/1e9, float64(c[1])/1e9))
						box(242, y+7, 222, 7, 3, rule)
						box(242, y+7, int(222*ratio), 7, 3, clay)
						label(480, y, 13, fg, fmt.Sprintf("%.0f%%", ratio*100))
					}
					for j, s := range []string{"访问管理", "共享资源", "所属空间"} {
						y := 211 + 111*j
						glyph(j, 576, y)
						count := len(snap.Online)
						label(625, y-13, 17, fg, s)
						label(625, y+15, 13, grey, []string{fmt.Sprintf("%d 个终端在线", count), fmt.Sprintf("%d 个资源共享中", num), fmt.Sprintf("已加入 %d 个空间", len(snap.Spaces))}[j])
						if j < 2 {
							box(567, y+68, 289, 1, 0, 0x2f2b28)
						}
						if j == 0 && pending && on {
							box(794, y+3, 21, 21, 10, clay)
							label(801, y+3, 13, bg, strconv.Itoa(len(snap.Pending)))
						}
						label(840, y-6, 23, grey, "›")
						if !menu && hint == "" {
							btn([]int{1, 17, 18}[j], 561, y-38, 302, 104)
						}
					}
					if menu {
						paint.Fill(&ops, color.NRGBA{A: 130})
						btn(0, 0, 0, 890, 593)
						box(543, 48, 314, 397, 15, panel)
						for j, s := range settingsLabels {
							y := 63 + 48*j + 16*min(j/2, 1)
							if j >= 5 {
								y += 16
							}
							if j == 2 || j == 5 {
								box(562, y-8, 275, 1, 0, rule)
							}

							glyph(j+3, 565, y+12)
							action[0] = func() { menu = false }
							action[19+j] = func() {
								menu = false
								switch j {
								case 0:
									network()
								case 1:
									page = 6
								case 2:
									alert("深色 · 陶土橙")
								case 3:
									alert("简体中文")
								case 4:
									if verifyUser() {
										cfg.Lock = !cfg.Lock
										save()
									} else {
										alert("未通过 Windows Hello 验证，请检查系统设置")
									}
								case 5:
									logEvent("查看日志")
									win.ShellExecute(0, ptr("open"), ptr("notepad.exe"), ptr("\""+logs+"\""), nil, win.SW_SHOWNORMAL)
								case 6:
									alert("来去 · v0.7.0-alpha.3")
								}
							}
							label(601, y+12, 15, fg, s)
							if j >= 2 && j <= 4 {
								label([]int{780, 752, 780}[j-2], y+13, 14, grey, []string{"深色", "简体中文", map[bool]string{true: "开启", false: "关闭"}[cfg.Lock]}[j-2])
							}
							label(826, y+7, 21, grey, "›")
							btn(19+j, 551, y, 296, 46)
						}
					}

					if hint != "" {
						paint.Fill(&ops, color.NRGBA{A: 205})
						code, err := qr.New(addr, qr.Medium)
						if err == nil {
							m := code.Bitmap()
							n := len(m)
							box(445-4*n, 296-4*n, n*8, n*8, 0, 0xffffff)
							for y, row := range m {
								for x, v := range row {
									if v {
										box(445-4*n+x*8, 296-4*n+y*8, 8, 8, 0, 0)
									}
								}
							}
						}
						btn(16, 0, 0, 890, 593)
						action[16] = func() { hint = "" }
					}
				} else {
					action[2] = func() {
						if page == 2 {
							page = 1
						} else {
							page = 0
						}
						offset = 0
					}
					icon(86, 79, 23, ic.NavigationArrowBack)
					btn(2, 65, 62, 60, 55)
					label(132, 73, 21, fg, []string{"", "访问管理", "访问设置", "共享资源", "所属空间", "网络服务", "后台运行"}[page])

					link := func(id, x, y int, s string, fn func()) {
						label(x, y, 15, clay, s)
						btn(id, x-4, y-7, 92, 38)
						action[id] = fn
					}
					pages := func(total, step int) {
						if offset >= total {
							offset = 0
						}
						if offset > 0 {
							link(66, 120, 542, "上一页", func() { offset = max(0, offset-step) })
						}
						if offset+step < total {
							link(67, 711, 542, "下一页", func() { offset += step })
						}
					}
					if page == 6 {
						for j, title := range []string{"登录后启动服务", "登录启动时最小化", "关闭窗口时隐藏至托盘", "服务运行时阻止自动睡眠"} {
							y := 160 + j*72
							label(130, y, 16, fg, title)
							box(130, y+45, 610, 1, 0, rule)
							val := []*bool{&cfg.Login, &cfg.StartHidden, &cfg.CloseTray, &cfg.KeepAwake}[j]
							link(36+j, 655, y, map[bool]string{true: "开启", false: "关闭"}[*val], func() {
								if j == 0 {
									if err := loginStart(!*val); err != nil {
										alert(err.Error())
										return
									}
								}
								if (j == 1 || j == 2) && tray == nil {
									alert("系统托盘不可用")
									return
								}
								*val = !*val
								save()
								if j == 3 {
									if cfg.KeepAwake && on {
										awake.Call(0x80000001)
									} else {
										awake.Call(0x80000000)
									}
								}
							})
						}
						link(42, 130, 468, "运行检测", func() {
							if svc == nil {
								alert("请先启动服务")
								return
							}
							if strings.HasPrefix(svc.n.control(`{"Op":"health"}`), "Error") {
								alert("HTTPS 无响应")
							} else {
								alert("本机 HTTPS 正常，跨终端连通性需另行验证。")
							}
						})
					} else if page == 3 {
						if on {
							label(121, 130, 14, grey, "请先停止服务再更改共享资源")
						} else {
							link(31, 120, 130, "添加目录", func() {
								dir := choose()
								if dir == "" {
									return
								}
								alias := filepath.Base(dir)
								if !component(alias) {
									alias = "共享目录" + strconv.Itoa(len(cfg.Mounts)+1)
								}
								for _, m := range cfg.Mounts {
									if strings.EqualFold(m.Alias, alias) || containsPath(dir, m.Dir) || containsPath(m.Dir, dir) {
										alert("目录重名或重叠")
										return
									}
								}
								cfg.Mounts = append(cfg.Mounts, mountSpec{UID: token(), Alias: alias, Dir: dir, ReadOnly: true})
								save()
							})
							link(32, 265, 130, "快传位置", func() {
								if d := choose(); d != "" {
									cfg.Quick = filepath.Join(d, "TofoDrop")
									save()
								}
							})
						}
						pages(len(cfg.Mounts), 5)
						for j, m := range cfg.Mounts[offset:min(offset+5, len(cfg.Mounts))] {
							y := 192 + j*65
							label(120, y, 16, fg, shorten(m.Alias, 19))
							label(120, y+23, 13, grey, shorten(m.Dir, 41))
							idx := offset + j
							link(34+j, 500, y, map[bool]string{true: "只读", false: "读写"}[m.ReadOnly], func() {
								if !on {
									cfg.Mounts[idx].ReadOnly = !m.ReadOnly
									save()
								}
							})
							link(40+j, 592, y, map[bool]string{true: "已停用", false: "已启用"}[m.Disabled], func() {
								if !on {
									cfg.Mounts[idx].Disabled = !m.Disabled
									save()
								}
							})
							if !on {
								link(46+j, 703, y, "移除", func() {
									if ask("移除此共享资源？原文件将保留。") {
										cfg.Mounts = slices.Delete(cfg.Mounts, idx, idx+1)
										save()
									}
								})
							}
						}
					} else if page == 5 {
						label(130, 360, 16, fg, "局域网发现")
						link(51, 652, 360, map[bool]string{true: "关闭", false: "开启"}[cfg.NoDiscovery], func() {
							if !on {
								cfg.NoDiscovery = !cfg.NoDiscovery
								save()
							}
						})
						if on {
							link(52, 125, 463, "证书指纹", func() { alert(svc.n.me.ID) })
						}
						for j, s := range []string{"节点名称", "服务端口", "网络接口"} {
							y := 160 + 75*j
							label(130, y, 16, fg, s)
							box(300, y-8, 431, 43, 8, panel)
							at(317, y, 395, 32, func(t layout.Context) layout.Dimensions {
								t.Constraints.Min = image.Point{}
								v := material.Editor(th, &editor[j], s)
								v.Color = rgb(fg)
								return v.Layout(t)
							})
						}
						if on {
							label(130, 407, 15, grey, "请先停止服务再保存网络设置")
						} else {
							link(32, 652, 407, "保存", func() {
								p, err := strconv.Atoi(editor[1].Text())
								if err != nil || p < 1 || p > 65535 || strings.TrimSpace(editor[0].Text()) == "" {
									alert("请核对名称和端口")
									return
								}
								cfg.Name = editor[0].Text()
								cfg.Port = strconv.Itoa(p)
								cfg.Bind = editor[2].Text()
								save()
								page = 0
							})
						}
					} else if !on {
						label(120, 160, 16, grey, "请先启动服务")
					} else if page == 4 {
						if snap.Migration {
							link(61, 560, 139, "确认迁移", func() {
								if ask("清理旧配对并按新权限管理？") {
									do("migrate", "", "", "", "")
								}
							})
						}
						if !snap.Bound {
							link(31, 120, 138, "关联账号", func() { open(true) })
						} else {
							label(120, 138, 16, clay, "已关联我的空间")
						}
						ids := slices.Sorted(maps.Keys(snap.Spaces))
						pages(len(ids), 5)
						for j, id := range ids[offset:min(offset+5, len(ids))] {
							y := 210 + j*58
							r := snap.Spaces[id]
							label(120, y, 16, fg, shorten(r.Name, 20))
							link(34+j, 573, y, map[bool]string{true: "恢复", false: "暂停"}[r.Paused], func() { do("space", id, "", "", "") })
							link(40+j, 692, y, "退出", func() {
								if ask("确认退出空间？") {
									do("space", id, "leave", "", "")
								}
							})
						}
					} else if page == 2 {
						for j, s := range []string{"免账号访问", "访问审批", "免账号快传"} {
							y := 155 + j*75
							col := fg
							if j != 0 && !guest {
								col = grey
							}
							label(128, y, 16, col, s)
							box(128, y+49, 632, 1, 0, rule)
							if j == 1 {
								v, x := "每次审批  ›", 680
								if trust {
									v = "允许记住终端  ›"
									x = 650
								}
								c := clay
								if !guest {
									c = grey
								}
								label(x, y, 15, c, v)
							} else {
								x, c := 719, rule
								if guest && (j == 0 || quick) {
									x = 738
									c = clay
								}
								box(716, y, 43, 24, 12, c)
								box(x, y+3, 18, 18, 9, fg)
							}
							btn(9+j, 120, y-18, 650, 60)

							action[9+j] = func() {
								if j > 0 && !guest {
									return
								}
								do("policy", []string{"guest", "remember", "quick"}[j], map[bool]string{true: "off", false: "on"}[[]bool{guest, trust, quick}[j]], "", "")
							}
						}
						msg := "免账号访问和快传均需本机批准。"
						if !guest {
							msg = "仅允许已登录账号访问。"
						} else if trust {
							msg = "已批准的终端可被记住，授权可随时撤销。"
						}
						label(128, 380, 14, grey, msg)
					} else {
						icon(775, 79, 23, ic.ActionSettings)
						btn(3, 755, 64, 58, 50)
						box(88, 175, 710, 1, 0, rule)
						for j, s := range []string{"待审批", "当前访问", "授权记录"} {
							x := 90 + 130*j
							c := grey
							if j == tab {
								c = clay
								box(x, 174, 102, 2, 0, c)
							}
							label(x+18, 135, 16, c, s)
							btn(4+j, x, 124, 105, 50)
						}

						action[3] = func() { page = 2 }
						for j := 0; j < 3; j++ {
							action[4+j] = func() { tab = j; offset = 0 }
						}
						entries := map[string]string{}
						if tab == 0 {
							for _, r := range snap.Pending {
								entries[r.ID] = r.Name
							}
						} else if tab == 1 {
							entries = snap.Online
						} else {
							for id, r := range snap.Active {
								entries[id] = r.Name
							}
						}
						ids := slices.Sorted(maps.Keys(entries))
						pages(len(ids), 3)
						rows := 0
						for j, id := range ids[offset:min(len(ids), offset+3)] {
							desc := entries[id]
							name, detail, _ := strings.Cut(desc, " · ")
							y := 200 + 115*rows
							rows++
							box(88, y, 710, 103, 12, panel)
							icon(112, y+35, 28, ic.HardwareLaptop)

							label(162, y+12, 16, fg, shorten(name, 24))
							label(162, y+39, 13, grey, shorten(detail, 44))
							subtitle := []string{"核对码  ", "当前在线", "已授权"}[tab]
							if tab == 0 {
								for _, p := range snap.Pending {
									if p.ID == id {
										subtitle += p.Code
									}
								}
							}
							if tab == 2 {
								subtitle += " · 到期 " + time.Unix(snap.Active[id].Until, 0).Format("01-02 15:04")
							}
							label(162, y+64, 14, clay, subtitle)
							if tab == 0 {
								action[35+j] = func() { do("reject", id, "", "", "") }
								action[40+j] = func() {
									var set []string
									for _, k := range slices.Sorted(maps.Keys(snap.Resources)) {
										if ask("允许访问共享资源「" + snap.Resources[k] + "」？") {
											set = append(set, k)
										}
									}
									mode, remember := "read", "no"
									if len(set) > 0 && ask("允许修改所选可写资源？") {
										mode = "write"
									}
									if trust && ask("记住该终端 30 天？") {
										remember = "yes"
									}
									if quick && !ask("本次授权包含快传区上传和下载。确认允许？") {
										return
									}
									if do("approve", id, mode, strings.Join(set, ","), remember) {
										tab = 1
										offset = 0
									}
								}
							} else {
								action[45+j] = func() {
									if tab == 1 {
										do("end", id, "", "", "")
									} else if ask("撤销此授权并断开访问？") {
										do("disconnect", id, "", "", "")
									}
								}
							}
							action := func(id, x, c, ink int, s string) {
								box(x, y+32, 100, 39, 8, c)
								label(x+50-len([]rune(s))*7, y+40, 14, ink, s)
								btn(id, x, y+31, 100, 42)
							}
							if tab == 0 {
								action(35+j, 562, 0x34312e, fg, "拒绝")
								action(40+j, 674, clay, bg, "允许")
							} else {
								action(45+j, 674, 0x34312e, fg, []string{"", "断开", "撤销授权"}[tab])
							}
						}
						if rows == 0 {
							label(370, 264, 16, grey, []string{"暂无待审批申请", "暂无在线终端", "暂无授权记录"}[tab])
						}
					}
				}
				tr.Pop()
				e.Frame(&ops)
			}
		}
	}()
	app.Main()

}
