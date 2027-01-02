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
				if toggle.Clicked(g) {
					on = !on
				}
				paint.Fill(&ops, rgb(bg))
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
				icon(745, 11, 21, ic.ActionSettings)
				label(784, 6, 18, fg, "−     □     ×")
				hit := func(x, y int, b *widget.Clickable) {
					at(x, y, 54, 40, func(t layout.Context) layout.Dimensions {
						return b.Layout(t, func(u layout.Context) layout.Dimensions { return layout.Dimensions{Size: u.Constraints.Min} })
					})
				}
				hit(842, 0, &exit)
				hit(203, 81, &toggle)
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
				label(740, 88, 17, bg, "开始来去 ↗")
				box(545, 171, 1, 333, 0, rule)
				for j := 0; j <= 8; j++ {
					y := 344 - 17*j
					box(78, y, 350, 1, 0, 0x262221)
					label(29, y-8, 10, muted, fmt.Sprintf("%2d MB/s", 2*j))
				}
				for j := 0; j <= 10; j++ {
					x := 78 + 35*j
					box(x, 208, 1, 136, 0, 0x262221)
					label(x-13, 349, 10, muted, fmt.Sprintf("17:%d", 40+j))
				}
				for k, col := range []int{clay, muted} {
					x := 50 + k*187
					box(x, 177, 21, 2, 1, col)
					s := []string{"↑  上传 12.6 MB/s", "↓  下载  3.2 MB/s"}[k]
					if !on {
						s = []string{"↑  上传 0 MB/s", "↓  下载 0 MB/s"}[k]
					}
					label(x+30, 167, 13, fg, s)
					stroke(col, 2.3, func(p *clip.Path) {
						for j := 0; j <= 349; j++ {
							a := float64(j)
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
				icon(33, 405, 21, ic.DeviceStorage)
				label(69, 402, 16, fg, "存储空间  ›")
				for j := 0; j < 2; j++ {
					y := 442 + 34*j
					icon(40, y+2, 17, ic.DeviceStorage)
					label(72, y, 13, fg, []string{"D:  数据盘", "E:  影音盘"}[j])
					label(168, y, 13, fg, []string{"620 GB / 1 TB", "3.4 TB / 4 TB"}[j])
					box(261, y+7, 206, 7, 3, rule)
					box(261, y+7, 128+47*j, 7, 3, clay)
					label(485, y, 13, fg, []string{"62%", "85%"}[j])
				}
				for j, s := range []string{"当前访问", "资源", "所属空间", "网络服务", "后台运行", "运行日志"} {
					y := 185 + 55*j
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
					label(627, y, 15, fg, s)
					if j < 5 {
						box(567, y+41, 299, 1, 0, rule)
					}
					count := []string{"2", "3", "2", "", "", ""}[j]
					if !on && j == 0 {
						count = "0"
					}
					label(824, y, 15, fg, count)
					label(848, y-5, 22, fg, "›")
				}
				tr.Pop()
				e.Frame(&ops)
			}
		}
	}()
	app.Main()
}
