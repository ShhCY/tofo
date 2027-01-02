package main

import (
	_ "embed"
	"fmt"
	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/font/opentype"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	ic "golang.org/x/exp/shiny/materialdesign/icons"
	"image"
	"image/color"
	"math"
	"os"
	"strings"
)

//go:embed subset.ttf
var data []byte

//go:embed symbols.txt
var symbols string

func rgb(c int) color.NRGBA { return color.NRGBA{byte(c >> 16), byte(c >> 8), byte(c), 255} }

const (
	fg    = 0xf4eee7
	clay  = 0xce9665
	muted = 0xc3ab91
	rule  = 0x403934
	bg    = 0x0c0b0b
)

func main() {
	go func() {
		w := new(app.Window)
		w.Option(app.Title("Tofo"), app.Decorated(false), app.Size(890, 593))
		th := material.NewTheme()
		fonts, err := opentype.ParseCollection(data)
		if err != nil {
			panic(err)
		}
		th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts))
		var ops op.Ops
		var toggle, exit widget.Clickable
		var buttons [30]widget.Clickable
		page, tab := 0, 0
		menu, pending, guest, trust, quick := false, true, true, false, true
		online := [4]bool{true, true, false, false}
		records := [4]bool{false, false, false, true}
		hint := ""
		on := true
		for {
			switch e := w.Event().(type) {
			case app.DestroyEvent:
				if e.Err != nil {
					panic(e.Err)
				}
				os.Exit(0)
			case app.FrameEvent:
				g := app.NewContext(&ops, e)
				if exit.Clicked(g) {
					os.Exit(0)
				}
				settings := []string{"网络服务", "后台运行", "外观", "语言", "应用锁", "运行日志", "关于"}
				if toggle.Clicked(g) {
					on = !on
				}
				paint.Fill(&ops, rgb(bg))
				for id := range buttons {
					if !buttons[id].Clicked(g) {
						continue
					}
					switch id {
					case 0:
						menu = !menu
					case 1:
						page = 1
						tab = 0
						if !pending || !on {
							tab = 1
						}
					case 2:
						page--
					case 3:
						page = 2
					case 4, 5, 6:
						tab = id - 4
					case 7:
						pending = false
					case 8:
						pending = false
						online[2] = true
						records[2] = true
						tab = 1
					case 9:
						guest = !guest
					case 10:
						if guest {
							trust = !trust
						}
					case 11:
						if guest {
							quick = !quick
						}
					case 12, 13, 14, 15:
						online[id-12] = false
						if tab == 2 {
							records[id-12] = false
						}
					case 16:
						hint = ""
					case 17, 18:
						hint = []string{"共享资源", "所属空间"}[id-17]
					case 19, 20, 21, 22, 23, 24, 25:
						menu = false
						hint = settings[id-19]
					}
					w.Invalidate()
				}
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
				if page == 0 {
					icon(745, 11, 21, ic.ActionSettings)
					if !menu && hint == "" {
						btn(0, 728, 0, 52, 48)
						hit(203, 81, &toggle)
					}
					icon(34, 84, 35, ic.HardwareDesktopWindows)
					for _, x := range []int{95, 281, 668} {
						box(x, 83, 1, 38, 0, rule)
					}
					label(114, 79, 16, fg, "台式机  ›")
					status, addr, c, off := "运行中", "https://192.168.1.5:8443", clay, 0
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
					for j := 0; j <= 8; j++ {
						y := 344 - 17*j
						box(78, y, 430, 1, 0, 0x262221)
						label(29, y-8, 10, muted, fmt.Sprintf("%2d MB/s", 2*j))
					}
					for j := 0; j <= 10; j++ {
						x := 78 + 43*j
						box(x, 208, 1, 136, 0, 0x262221)
						label(x-13, 349, 10, muted, fmt.Sprintf("17:%d", 40+j))
					}
					for k, col := range []int{clay, muted} {
						x := 34 + k*222
						box(x, 177, 21, 2, 1, col)
						s := []string{"↑  上传 12.6 MB/s", "↓  下载  3.2 MB/s"}[k]
						if !on {
							s = []string{"↑  上传 0 MB/s", "↓  下载 0 MB/s"}[k]
						}
						label(x+30, 167, 13, fg, s)
						stroke(col, 2.3, func(p *clip.Path) {
							for j := 0; j <= 430; j++ {
								a := float64(j) * 0.82
								v := 68 + a*.1 + 6*math.Sin(a*.16) + 10*math.Sin(a*.067) + 6*math.Sin(a*.11)
								if k == 1 {
									v = 22 + a*.018 + 3*math.Sin(a*.15) + 2*math.Sin(a*.075)
								}
								if !on {
									v = 0
								}
								pt := f32.Pt(float32(78+j), 344-float32(v))
								if j == 0 {
									p.MoveTo(pt)
								} else {
									p.LineTo(pt)
								}
							}
						})
					}
					label(34, 402, 16, fg, "存储空间  ›")
					for j := 0; j < 2; j++ {
						y := 442 + 34*j
						label(34, y, 13, fg, []string{"D:  数据盘", "E:  影音盘"}[j])
						label(138, y, 13, fg, []string{"620 GB / 1 TB", "3.4 TB / 4 TB"}[j])
						box(242, y+7, 222, 7, 3, rule)
						box(242, y+7, 138+51*j, 7, 3, clay)
						label(485, y, 13, fg, []string{"62%", "85%"}[j])
					}
					for j, s := range []string{"访问管理", "共享资源", "所属空间"} {
						y := 211 + 111*j
						stroke(fg, 1.35, func(p *clip.Path) {
							for _, seg := range strings.Split(strings.Split(symbols, "\n")[j], "|") {
								for n, pair := range strings.Fields(seg) {
									var dx, dy float32
									fmt.Sscanf(pair, "%f,%f", &dx, &dy)
									pt := f32.Pt(576+dx, float32(y)+dy)
									if n == 0 {
										p.MoveTo(pt)
									} else {
										p.LineTo(pt)
									}
								}
							}
						})
						count := 0
						for _, v := range online {
							if on && v {
								count++
							}
						}
						label(625, y-13, 17, fg, s)
						label(625, y+15, 13, grey, []string{fmt.Sprintf("%d 个终端在线", count), "3 个资源共享中", "已加入 2 个空间"}[j])
						if j < 2 {
							box(567, y+68, 289, 1, 0, 0x2f2b28)
						}
						if j == 0 && pending && on {
							box(794, y+3, 21, 21, 10, clay)
							label(801, y+3, 13, bg, "1")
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
						for j, s := range settings {
							y := 63 + 48*j + 16*min(j/2,1)
							if j >= 5 {
								y += 16
							}
							if j == 2 || j == 5 {
								box(562, y-8, 275, 1, 0, rule)
							}
							icon(566, y+15, 19, [][]byte{ic.ActionLanguage, ic.ActionTimeline, ic.ImageBrightness2, ic.ActionTranslate, ic.ActionLock, ic.ActionDescription, ic.ActionInfo}[j])
							label(601, y+12, 15, fg, s)
							if j >= 2 && j <= 4 {
								label([]int{780, 752, 780}[j-2], y+13, 14, grey, []string{"深色", "跟随系统", "关闭"}[j-2])
							}
							label(826, y+7, 21, grey, "›")
							btn(19+j, 551, y, 296, 46)
						}
					}
					if hint != "" {
						paint.Fill(&ops, color.NRGBA{A: 165})
						box(266, 228, 358, 123, 15, panel)
						label(295, 251, 16, fg, hint+" · 二级功能暂未接入")
						label(548, 304, 15, clay, "关闭")
						btn(16, 0, 0, 890, 593)
					}
				} else {
					icon(86, 79, 23, ic.NavigationArrowBack)
					btn(2, 65, 62, 60, 55)
					label(132, 73, 21, fg, []string{"", "访问管理", "访问设置"}[page])
					if page == 2 {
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
						rows := 0
						for j, name := range []string{"台式机", "平板电脑", "笔记本电脑", "笔记本"} {
							if (tab == 0 && (!pending || !on || j != 2)) || (tab == 1 && (!on || !online[j])) || (tab == 2 && !records[j]) {
								continue
							}
							y := 200 + 115*rows
							rows++
							box(88, y, 710, 103, 12, panel)
							icon(112, y+35, 28, ic.HardwareLaptop)
							label(162, y+17, 17, fg, name)
							label(162, y+43, 13, grey, []string{"Windows · Edge    192.168.1.5", "Android · Chrome    192.168.1.6", "Windows · Chrome    192.168.1.12", "Windows · Edge    192.168.1.9"}[j])
							label(162, y+66, 13, grey, []string{"免账号访问 · 刚刚", "免账号访问 · 在线", "已授权 · 可撤销"}[tab])
							action := func(id, x, c, ink int, s string) {
								box(x, y+32, 100, 39, 8, c)
								label(x+50-len([]rune(s))*7, y+40, 14, ink, s)
								btn(id, x, y+31, 100, 42)
							}
							if tab == 0 {
								action(7, 562, 0x34312e, fg, "拒绝")
								action(8, 674, clay, bg, "允许")
							} else {
								action(12+j, 674, 0x34312e, fg, []string{"", "断开", "撤销授权"}[tab])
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
