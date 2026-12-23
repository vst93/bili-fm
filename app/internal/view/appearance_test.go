package view

import (
	"bytes"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestAppearancePreservesPreferences(t *testing.T) {
	a := NewApp(func() {})
	a.SetAppearance("dark", .237)
	a.RefreshTheme()
	a.SetReduceTransparency(true)
	if a.Theme.Mode != "dark" || a.Theme.Transparency != .237 || a.Theme.backgroundOpacity() != 1 {
		t.Fatalf("appearance lost across refresh / accessibility change: %+v", a.Theme)
	}
	a.SetReduceTransparency(false)
	if math.Abs(float64(a.Theme.backgroundOpacity())-.763) > 0.0001 {
		t.Fatal("transparency did not restore")
	}
	a.SetAppearance("light", 0)
	base := ThemeFor(a.Theme.Period)
	if a.Theme.Ink != base.Ink || a.Theme.PlayerSurface != base.PlayerSurface {
		t.Fatal("light appearance did not restore")
	}
	for _, value := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), -1, 2} {
		a.SetAppearance("unknown", value)
		if a.AppearancePref() != "light" || a.Theme.Mode != "light" || a.Theme.Transparency < 0 || a.Theme.Transparency > .4 || math.IsNaN(a.Theme.Transparency) {
			t.Fatal("invalid persisted appearance was not normalized")
		}
	}
}

func TestAppearanceControls(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	saved := 0
	a.Act.PersistAppearance = func() { saved++ }
	tt := shellTester(t, a)
	trigger, ok := tt.Find("外观")
	if !ok {
		t.Fatal("missing appearance trigger")
	}
	premium, ok := tt.Find("关闭高级质感（更省电）")
	if !ok || math.Abs(float64(trigger.Y-premium.Y)) > 1 || math.Abs(float64(trigger.X+trigger.W+6-premium.X)) > 1 {
		t.Fatalf("appearance is not next to existing cover controls: %v / %v", trigger, premium)
	}
	tt.MoveTo(ui.Point{X: trigger.X + trigger.W/2, Y: trigger.Y + trigger.H/2})
	tt.Advance(250 * time.Millisecond)
	if err := tt.Click("外观"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.ShowAppearance {
		t.Fatal("trigger did not open appearance")
	}
	if err := tt.Click("深色主题"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Theme.Mode != "dark" || !a.ShowAppearance || saved != 1 {
		t.Fatalf("theme choice: mode=%s open=%v saved=%d", a.Theme.Mode, a.ShowAppearance, saved)
	}
	if err := tt.Click("透明度 25%"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Theme.Transparency != .25 || saved != 2 {
		t.Fatal("preset did not apply and persist")
	}
	r, ok := tt.Find("调整背景透明度")
	if !ok {
		t.Fatal("missing slider")
	}
	// Click near a detent, then use the keyboard to leave it by a fine step.
	tt.ClickAt(ui.Point{X: r.X + 8 + (r.W-16)*.245/.4, Y: r.Y + r.H/2})
	tt.Frame()
	if math.Abs(a.Theme.Transparency-.25) > .00001 {
		t.Fatalf("pointer failed to snap: %v, rect %v", a.Theme.Transparency, r)
	}
	before := saved
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if a.Theme.Transparency <= .25 || a.Theme.Transparency >= .26 || saved <= before {
		t.Fatalf("keyboard fine adjustment failed: %v saved=%d", a.Theme.Transparency, saved)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.ShowAppearance {
		t.Fatal("escape did not close appearance")
	}
}

// These renders exercise the same native view tree as the app and can be
// exported for visual QA without opening a user's data store or playback.
func TestAppearanceRender(t *testing.T) {
	for _, mode := range []string{"light", "dark"} {
		for _, width := range []int{800, 400} {
			a := NewApp(func() {})
			a.Theme = ThemeFor(PeriodAt(12))
			a.SetAppearance(mode, .25)
			a.Info = &Info{Bvid: "BVdemo", Title: "让喜欢的声音，陪你度过今天", OwnerName: "音乐现场", Desc: "一段旋律，一点日常。"}
			a.Track = &Track{Bvid: "BVdemo", Title: a.Info.Title, Up: a.Info.OwnerName}
			a.ShowAppearance = true
			tt := shellTesterSize(t, a, width, 600)
			for _, label := range []string{"浅色主题", "自动主题", "深色主题", "透明度 40%"} {
				r, ok := tt.Find(label)
				if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > float32(width)+1 || r.Y+r.H > 600 {
					t.Fatalf("%s %d: clipped %s: %v", mode, width, label, r)
				}
			}
			if dir := os.Getenv("BILI_APPEARANCE_SHOTS"); dir != "" {
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
				f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%d.png", mode, width)))
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, tt.Image())
				f.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

func TestAppearanceDragPreview(t *testing.T) {
	a := NewApp(func() {})
	a.ShowAppearance = true
	saved := 0
	a.Act.PersistAppearance = func() { saved++ }
	tt := shellTester(t, a)
	r, ok := tt.Find("调整背景透明度")
	if !ok {
		t.Fatal("missing slider")
	}
	x := func(value float32) float32 { return r.X + 8 + (r.W-16)*value/.4 }
	y := r.Y + r.H/2
	tt.Press(ui.Point{X: x(.1), Y: y}, 0)
	tt.MoveTo(ui.Point{X: x(.197), Y: y})
	tt.Frame()
	if math.Abs(a.Theme.Transparency-.197) > .001 || saved != 0 {
		t.Fatalf("continuous live preview: value=%v saves=%d", a.Theme.Transparency, saved)
	}
	tt.MoveTo(ui.Point{X: x(.246), Y: y})
	tt.Frame()
	if a.Theme.Transparency != .25 || saved != 0 {
		t.Fatalf("drag snap: value=%v saves=%d", a.Theme.Transparency, saved)
	}
	tt.Release(ui.Point{X: x(.246), Y: y})
	tt.Frame()
	if saved != 1 {
		t.Fatalf("release must persist once, got %d", saved)
	}
	tt.ClickAt(ui.Point{X: 10, Y: 500})
	tt.Frame()
	if a.ShowAppearance {
		t.Fatal("outside click did not close appearance")
	}
}

func TestAppearanceWindowAlpha(t *testing.T) {
	for _, mode := range []string{"light", "dark"} {
		for _, mini := range []bool{false, true} {
			a := NewApp(func() {})
			a.Theme = ThemeFor(PeriodAt(12))
			a.Mini = mini
			a.Info = &Info{Title: "保持文字清晰"}
			a.Track = &Track{Title: a.Info.Title}
			a.SetAppearance(mode, .4)
			tt := shellTester(t, a)
			alpha := tt.Image().RGBAAt(10, 300).A
			if alpha >= 245 || alpha < 150 {
				t.Fatalf("%s mini=%v: transparent background alpha=%d", mode, mini, alpha)
			}
			if !mini {
				r, ok := tt.Find("保持文字清晰")
				if !ok {
					t.Fatal("missing foreground title")
				}
				opaqueInk := false
				frame := tt.Image()
				for y := int(r.Y); y < int(r.Y+r.H); y++ {
					for x := int(r.X); x < int(r.X+r.W); x++ {
						if frame.RGBAAt(x, y).A == 255 {
							opaqueInk = true
							break
						}
					}
				}
				if !opaqueInk {
					t.Fatal("window transparency faded the foreground title")
				}
			}
			a.SetReduceTransparency(true)
			tt.Frame()
			if alpha := tt.Image().RGBAAt(10, 300).A; alpha != 255 {
				t.Fatalf("reduced transparency alpha=%d", alpha)
			}
			if a.Theme.Transparency != .4 {
				t.Fatal("accessibility override discarded saved preference")
			}
		}
	}
}

func TestAppearanceDarkSurfaces(t *testing.T) {
	for _, scenario := range []string{"playlist", "modal", "login", "mini", "light-playlist", "controls"} {
		t.Run(scenario, func(t *testing.T) {
			a := NewApp(func() {})
			a.Theme = ThemeFor(PeriodAt(12))
			a.SetAppearance("dark", .4)
			a.Track = &Track{Bvid: "BVdemo", Title: "喜欢的声音", Part: "现场演出", Up: "音乐现场"}
			width, height := 800, 600
			switch scenario {
			case "playlist", "light-playlist":
				if scenario == "light-playlist" {
					a.SetAppearance("light", .4)
				}
				a.Drawer, a.PlaylistTab, a.PlayingPlaylist = DrawerPlaylist, DefaultPlaylistID, DefaultPlaylistID
				testDefaultPlaylist(a).Items = []PlayItem{{ID: "a", Part: "第一集 · 钢琴", Title: "午后音乐会"}, {ID: "b", Part: "第二集 · 小提琴", Title: "现场演奏"}}
			case "modal":
				a.Modal = &Modal{Kind: "message", Type: "question", Title: "发现新版本", Message: "新版本已准备好，是否现在更新？", Buttons: []ModalButton{{Label: "立即更新", Primary: true}, {Label: "稍后再说"}}}
				a.modalOpenedAt = time.Now().Add(-time.Second)
			case "login":
				a.Modal = &Modal{Kind: "login"}
				a.modalOpenedAt = time.Now().Add(-time.Second)
			case "controls":
				testDefaultPlaylist(a).Items = []PlayItem{{ID: "a", Title: "喜欢的声音"}, {ID: "b", Title: "继续聆听"}}
				a.PlayingPlaylist = DefaultPlaylistID
				a.Info = &Info{Title: "喜欢的声音", OwnerName: "音乐现场", Desc: "一段旋律，一点日常。"}
			case "mini":
				a.Mini = true
				width, height = 400, 155
			}
			tt := shellTesterSize(t, a, width, height)
			tt.Advance(time.Second)
			if scenario == "modal" {
				r, ok := tt.Find("稍后再说")
				if !ok {
					t.Fatal("missing secondary action")
				}
				pixel := tt.Image().RGBAAt(int(r.X+8), int(r.Y+r.H/2))
				if pixel.R > 110 {
					t.Fatalf("dark secondary button has a light fill: %v", pixel)
				}
			}
			if dir := os.Getenv("BILI_APPEARANCE_SHOTS"); dir != "" {
				f, err := os.Create(filepath.Join(dir, "dark-"+scenario+".png"))
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, tt.Image())
				f.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

// Render the real panes over contrasting backgrounds: more transparency must
// reveal more background variation without fading the controls themselves.
func TestAppearanceGlassTransmitsBackground(t *testing.T) {
	for _, mode := range []string{"light", "dark"} {
		for _, pane := range []string{"search", "player", "drawer"} {
			luma := func(transparency float64, background string) float64 {
				a := NewApp(func() {})
				a.SetAppearance(mode, transparency)
				tt := settleTester(perFrameTester(func() {
					c := ui.Current()
					c.SetTheme(a.Theme.uiTheme())
					c.Root().Style(s.Background(s.Hex(background)))
					switch pane {
					case "search":
						a.searchBar(homeLayout{SearchWidth: 520})
					case "player":
						a.playerBar()
					case "drawer":
						a.Drawer = DrawerPlaylist
						a.drawer()
					}
				}, 600, 300))
				x, y := 300, 5
				if pane == "drawer" {
					y = 270
				}
				p := tt.Image().RGBAAt(x, y)
				return .2126*float64(p.R) + .7152*float64(p.G) + .0722*float64(p.B)
			}
			spread := func(transparency float64) float64 {
				return luma(transparency, "#dce5f0") - luma(transparency, "#17263b")
			}
			solid, clear := spread(0), spread(.4)
			// 深色的大面积 veil 已经收到 .018（用户 2026-11-11 两轮要求「再透
			// 40%」「再透一半」），默认档就已经几乎全透 —— 滑块拉满能再加的余量
			// 只剩一点点，所以门槛放到「不能变差」；**单调性**（clear > solid）
			// 仍然钉死，veil 要是被加厚回来这里立刻红。
			minGain := 8.0
			if mode == "dark" {
				minGain = 1
			}
			if clear < 75 || clear < solid+minGain {
				t.Fatalf("%s %s: backdrop variation %.1f -> %.1f; transparency should make the pane lighter", mode, pane, solid, clear)
			}
		}
	}
}

// TestAppearanceReducedTransparencyControls 钉住「减少透明度」下外观设置仍可操作。
//
// 用户 2026-11-11：「透明背景的设置无法点击，也就是无法配置」。此前滑块与四个
// 预设都被 `Disabled(t.ReducedTransparency)` 禁用 —— 用户既调不了、也不知道
// 该去哪儿改。「减少透明度」是**系统级**偏好，本应用只是尊重它，不该因此把
// 自己的设置项锁死：值要能先设好，系统开关恢复后立即生效。
//
// 两个契约：
//   - 预设与滑块**可点**（偏好真的变、也真的落盘）；
//   - 但画面**暂时仍是实色**（backgroundOpacity 仍为 1）—— 那由系统偏好决定。
func TestAppearanceReducedTransparencyControls(t *testing.T) {
	a := NewApp(func() {})
	a.SetAppearance("dark", .25)
	a.SetReduceTransparency(true)
	a.ShowAppearance = true
	saved := 0
	a.Act.PersistAppearance = func() { saved++ }
	tt := shellTester(t, a)

	// ① 四个预设之一：点了必须真的改掉偏好并落盘（不再被禁用）。
	r, ok := tt.Find("透明度 40%")
	if !ok {
		t.Fatal("missing 透明度 40%")
	}
	tt.ClickAt(ui.Point{X: r.X + r.W*.5, Y: r.Y + r.H/2})
	tt.Frame()
	if a.Theme.Transparency != .40 {
		t.Fatalf("减少透明度下点「40%%」没生效：Transparency = %v（用户要求这些设置仍然可配置）", a.Theme.Transparency)
	}
	if saved == 0 {
		t.Error("改了偏好却没落盘")
	}

	// ② 滑块：同样可点。
	before := a.Theme.Transparency
	sl, ok := tt.Find("调整背景透明度")
	if !ok {
		t.Fatal("missing 调整背景透明度")
	}
	tt.ClickAt(ui.Point{X: sl.X + sl.W*.2, Y: sl.Y + sl.H/2})
	tt.Frame()
	if a.Theme.Transparency == before {
		t.Error("减少透明度下滑块点不动（用户报的正是这个）")
	}

	// ③ 但画面仍是实色：减少透明度是系统偏好，本应用只尊重、不覆盖。
	if got := a.Theme.backgroundOpacity(); got != 1 {
		t.Errorf("减少透明度下 backgroundOpacity = %v，应为 1（系统要求实色）", got)
	}

	// ④ 外观（浅色 / 深色 / 自动）照常工作。
	if err := tt.Click("浅色主题"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Theme.Mode != "light" || a.Theme.backgroundOpacity() != 1 {
		t.Fatal("appearance choice must still work with reduced transparency")
	}
}

func TestAppearanceDarkEdgesStayInsideGlass(t *testing.T) {
	for _, size := range []struct {
		width, height int
		radius        float32
	}{{42, 42, 21}, {520, 46, 13}, {520, 300, 18}} {
		th := ThemeFor(PeriodAt(12)).withAppearance("dark", .25)
		bg := s.Hex("#101d31")
		tt := perFrameTester(func() {
			c := ui.Current()
			c.SetTheme(th.uiTheme())
			c.Root().Style(s.Background(bg))
			// TODO(mygo 1.0): .Size(float32(size.width)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Position(s.Absolute), s.Left(12), s.Top(12), s.Width(float32(size.width)), s.Height(float32(size.height))).
				Draw(func(p *ui.Painter, r ui.Rect) { paintPlayerRim(p, r, size.radius, .3) })
		}, float32(size.width+24), float32(size.height+24))
		frame := tt.Image()
		for x := 12; x < 12+size.width; x++ {
			pixel := frame.RGBAAt(x, 12+size.height)
			if pixel.R != bg.R || pixel.G != bg.G || pixel.B != bg.B {
				t.Fatalf("%dx%d: bright fringe escaped the bottom curve at x=%d: %v", size.width, size.height, x, pixel)
			}
		}
		top := frame.RGBAAt(12+size.width/2, 12)
		bottom := frame.RGBAAt(12+size.width/2, 11+size.height)
		if int(top.R)-int(bottom.R) < 10 {
			t.Fatalf("glass reflection should fade toward the bottom: %v / %v", top, bottom)
		}
	}
}

// TestAppearanceTriggerDoesNotShiftWhenPressed 钉住封面上的外观键按下时
// 几何不变：此前它用 b.Scale(.97,.97) 做按压缩放，而旁边三颗封面开关
// 只做底色过渡；缩放还在亚像素落点上让图标看起来“往下跳一下”。
func TestAppearanceTriggerDoesNotShiftWhenPressed(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	tt := shellTester(t, a)
	rest, ok := tt.Find("外观")
	if !ok {
		t.Fatal("missing appearance trigger")
	}
	tt.MoveTo(ui.Point{X: rest.X + rest.W/2, Y: rest.Y + rest.H/2})
	tt.Advance(300 * time.Millisecond)
	tt.Press(ui.Point{X: rest.X + rest.W/2, Y: rest.Y + rest.H/2}, 0)
	tt.Advance(100 * time.Millisecond)
	pressed, _ := tt.Find("外观")
	if abs32(pressed.X-rest.X) > .01 || abs32(pressed.Y-rest.Y) > .01 ||
		abs32(pressed.W-rest.W) > .01 || abs32(pressed.H-rest.H) > .01 {
		t.Fatalf("外观键按下时几何变了：rest=%+v pressed=%+v", rest, pressed)
	}
	tt.Release(ui.Point{X: rest.X + rest.W/2, Y: rest.Y + rest.H/2})
	tt.Advance(100 * time.Millisecond)
	if !a.ShowAppearance {
		t.Fatal("appearance trigger no longer opens the popover")
	}
}

// TestAppearanceAutoPeriods 钉住自动模式的时间表：与播放栏烟熏玻璃共用
// darkPeriods，18:00–06:00 深色，06:00–18:00 浅色。
func TestAppearanceAutoPeriods(t *testing.T) {
	for _, tc := range []struct {
		hour int
		want string
	}{
		{0, "dark"}, {5, "dark"}, {6, "light"}, {7, "light"},
		{12, "light"}, {17, "light"}, {18, "dark"}, {21, "dark"}, {23, "dark"},
	} {
		got := ThemeFor(PeriodAt(tc.hour)).withAppearance("auto", .2).Mode
		if got != tc.want {
			t.Errorf("%02d:00 auto mode = %s, want %s", tc.hour, got, tc.want)
		}
	}
}

// TestAppearanceAutoPreserved 钉住 RefreshTheme / 减少透明度重推时不会把
// "auto" 偏好丢掉，并且每次按新的时段重新解析。
func TestAppearanceAutoPreserved(t *testing.T) {
	a := NewApp(func() {})
	a.SetAppearance("auto", .25)
	a.RefreshTheme()
	want := appearanceForPeriod(PeriodAt(time.Now().Hour()))
	if a.AppearancePref() != "auto" || a.Theme.Mode != want || a.Theme.Transparency != .25 {
		t.Fatalf("auto lost on refresh: pref=%s mode=%s transparency=%v", a.AppearancePref(), a.Theme.Mode, a.Theme.Transparency)
	}
	a.SetReduceTransparency(true)
	want = appearanceForPeriod(PeriodAt(time.Now().Hour()))
	if a.AppearancePref() != "auto" || a.Theme.Mode != want || a.Theme.Transparency != .25 {
		t.Fatalf("auto lost on reduce-transparency: pref=%s mode=%s transparency=%v", a.AppearancePref(), a.Theme.Mode, a.Theme.Transparency)
	}
}

// TestAppearanceAutoControl 走真实面板：点「自动主题」后偏好是 auto、
// 解析到当前时段；再点「浅色主题」能回到显式浅色。
func TestAppearanceAutoControl(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(21)) // evening → auto dark
	saved := 0
	a.Act.PersistAppearance = func() { saved++ }
	tt := shellTester(t, a)
	trigger, ok := tt.Find("外观")
	if !ok {
		t.Fatal("missing appearance trigger")
	}
	tt.MoveTo(ui.Point{X: trigger.X + trigger.W/2, Y: trigger.Y + trigger.H/2})
	tt.Advance(250 * time.Millisecond)
	if err := tt.Click("外观"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("自动主题"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.AppearancePref() != "auto" || a.Theme.Mode != "dark" || saved != 1 {
		t.Fatalf("auto selection: pref=%s mode=%s saved=%d", a.AppearancePref(), a.Theme.Mode, saved)
	}
	if _, ok := tt.Find("自动 · 当前深色（18:00–06:00）· 拖动调整"); !ok {
		t.Fatalf("auto hint missing: %v", tt.Texts())
	}
	if err := tt.Click("浅色主题"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.AppearancePref() != "light" || a.Theme.Mode != "light" || saved != 2 {
		t.Fatalf("explicit light after auto: pref=%s mode=%s saved=%d", a.AppearancePref(), a.Theme.Mode, saved)
	}
}

// TestAppearancePopoverHeightStableForAuto 钉住弹层高度不随「自动」选择变化：
// 自动提示替换同一条底部提示，不再额外插一行（用户报设置窗口一会儿高一会儿低）。
func TestAppearancePopoverHeightStableForAuto(t *testing.T) {
	height := func(mode string) float32 {
		a := NewApp(func() {})
		a.Theme = ThemeFor(PeriodAt(21)) // 固定 evening，auto 解析为 dark
		a.SetAppearance(mode, .25)
		a.ShowAppearance = true
		tt := shellTesterSize(t, a, 900, 620)
		r, ok := tt.Find("外观设置")
		if !ok {
			t.Fatalf("%s: missing appearance panel", mode)
		}
		return r.H
	}
	light, dark, auto := height("light"), height("dark"), height("auto")
	system := height("system")
	if abs32(light-dark) > .5 || abs32(light-auto) > .5 || abs32(light-system) > .5 {
		t.Fatalf("popover height changes with mode: light=%v dark=%v auto=%v system=%v", light, dark, auto, system)
	}
}

// TestAppearanceSystemTooltip 钉住第四颗键的 tooltip 写明「跟随系统深色模式」：
// 无头 Tester 拿不到悬浮时钟，这里直接看源码里 .Tooltip 真的接上了
// （写了常量不接等于没写）。
func TestAppearanceSystemTooltip(t *testing.T) {
	src, err := os.ReadFile("appearance.go")
	if err != nil {
		t.Fatalf("读 appearance.go 失败：%v", err)
	}
	if !bytes.Contains(src, []byte(`.Tooltip("跟随系统深色模式")`)) {
		t.Error("「跟随系统」那颗键没有接 tooltip「跟随系统深色模式」")
	}
}

// TestAppearanceSystemResolves 钉住纯函数 resolveAppearance：系统深色 → dark、
// 系统浅色 → light，**系统信息未知时退回按时间（auto）**。未知不能 panic、
// 也不能停在某一档不动：无头测试与后端不提供读数的桌面都会走到那里。
func TestAppearanceSystemResolves(t *testing.T) {
	for _, tc := range []struct {
		name        string
		known, dark bool
		hour        int
		want        string
	}{
		{"系统深色·白天", true, true, 12, "dark"},
		{"系统深色·夜里", true, true, 21, "dark"},
		{"系统浅色·白天", true, false, 12, "light"},
		{"系统浅色·夜里", true, false, 21, "light"},
		{"系统未知·白天按时间", false, false, 12, "light"},
		{"系统未知·夜里按时间", false, false, 21, "dark"},
		// 未知时连「读到的 dark」都不该信：按时间表走。
		{"系统未知·带读值也按时间", false, true, 12, "light"},
	} {
		p := PeriodAt(tc.hour)
		if got := resolveAppearance("system", tc.known, tc.dark, p); got != tc.want {
			t.Errorf("%s: resolveAppearance = %s, want %s", tc.name, got, tc.want)
		}
	}
	// 其余三档不受系统读数影响。
	for _, mode := range []string{"light", "dark"} {
		if got := resolveAppearance(mode, true, mode == "light", PeriodAt(21)); got != mode {
			t.Errorf("显式 %s 被系统读数改成了 %s", mode, got)
		}
	}
	if got := resolveAppearance("auto", true, false, PeriodAt(21)); got != "dark" {
		t.Errorf("auto 应按时间（21 点深色），得到 %s", got)
	}
}

// TestAppearanceSystemDarkUpdatesTheme 钉住 App.SetSystemDark：真换了主题，
// 值没变时返回 false 且**不重建**主题（调用方靠返回值决定要不要重画一帧）。
func TestAppearanceSystemDarkUpdatesTheme(t *testing.T) {
	a := NewApp(func() {})
	a.SetAppearance("system", .25)
	// 还没读到系统外观：退回按时间。
	want := appearanceForPeriod(PeriodAt(time.Now().Hour()))
	if a.Theme.Mode != want || a.Theme.SystemKnown {
		t.Fatalf("未知系统时应按时间：mode=%s known=%v", a.Theme.Mode, a.Theme.SystemKnown)
	}
	if !a.SetSystemDark(true) {
		t.Fatal("第一次读系统外观（未知 → 已知）必须算变化")
	}
	if !a.Theme.SystemKnown || !a.Theme.SystemDark || a.Theme.Mode != "dark" {
		t.Fatalf("系统深色没生效：%+v", a.Theme)
	}
	if a.AppearancePref() != "system" {
		t.Fatalf("落盘偏好被解析值覆盖了：%s", a.AppearancePref())
	}
	// 值没变：返回 false，主题一模一样（不重建）。
	before := a.Theme
	if a.SetSystemDark(true) {
		t.Fatal("值没变却返回 true")
	}
	if !reflect.DeepEqual(before, a.Theme) {
		t.Fatal("值没变却重建了主题")
	}
	if !a.SetSystemDark(false) {
		t.Fatal("系统转浅色必须算变化")
	}
	if a.Theme.Mode != "light" || a.Theme.SystemDark || a.Theme.Transparency != .25 {
		t.Fatalf("系统浅色没生效：%+v", a.Theme)
	}
	// 令牌也得真回到浅色：只把 Mode 改回 light、把深色令牌留在原地是
	// 「面板选了 system 但主题不跟」的另一半。
	if light := ThemeFor(a.Theme.Period).withAppearance("light", .25); a.Theme.Ink != light.Ink || a.Theme.PlayerSurface != light.PlayerSurface {
		t.Fatalf("系统转浅色后仍是深色令牌：ink=%v want %v", a.Theme.Ink, light.Ink)
	}
	// 其它档位不吃系统读数：选浅色后系统转深色，主题仍是浅色。
	a.SetAppearance("light", .25)
	if !a.SetSystemDark(true) || a.Theme.Mode != "light" {
		t.Fatalf("显式浅色被系统读数改掉了：%s", a.Theme.Mode)
	}
}

// TestAppearanceSystemSurvivesRebuilds 钉住「面板选了 system 但主题不跟」那个
// 坑：减少透明度 / 高对比 / RefreshTheme 这些重建路径都必须把系统读数带上。
func TestAppearanceSystemSurvivesRebuilds(t *testing.T) {
	a := NewApp(func() {})
	a.SetAppearance("system", .25)
	a.SetSystemDark(true)
	if a.Theme.Mode != "dark" {
		t.Fatalf("system 深色没生效：%s", a.Theme.Mode)
	}
	for _, step := range []struct {
		name string
		run  func()
	}{
		{"减少透明度", func() { a.SetReduceTransparency(true) }},
		{"高对比", func() { a.Theme = a.Theme.withPreferences(true, true) }},
		{"RefreshTheme", func() { a.RefreshTheme() }},
		{"重设外观", func() { a.SetAppearance("system", .25) }},
	} {
		step.run()
		if a.Theme.Mode != "dark" || !a.Theme.SystemKnown || !a.Theme.SystemDark {
			t.Fatalf("%s 之后 system 读数丢了：mode=%s known=%v dark=%v",
				step.name, a.Theme.Mode, a.Theme.SystemKnown, a.Theme.SystemDark)
		}
	}
}

// TestAppearanceSystemControl 走真实面板：第四颗按钮「跟随系统」存在、可点，
// 点了之后偏好是 system 并落盘（落盘的仍是 system，不是解析出的 light/dark）。
func TestAppearanceSystemControl(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12)) // 白天，未知系统时 system 会解析成浅色
	saved := 0
	a.Act.PersistAppearance = func() { saved++ }
	tt := shellTester(t, a)
	trigger, ok := tt.Find("外观")
	if !ok {
		t.Fatal("missing appearance trigger")
	}
	tt.MoveTo(ui.Point{X: trigger.X + trigger.W/2, Y: trigger.Y + trigger.H/2})
	tt.Advance(250 * time.Millisecond)
	if err := tt.Click("外观"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	button, ok := tt.Find("跟随系统主题")
	if !ok {
		t.Fatalf("第四档「跟随系统」不存在：%v", tt.Texts())
	}
	// 四档同一行：四颗按钮的纵向中心一致。
	for _, label := range []string{"浅色主题", "深色主题", "自动主题"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing %s", label)
		}
		if abs32((r.Y+r.H/2)-(button.Y+button.H/2)) > .5 {
			t.Fatalf("%s 与「跟随系统」不在同一行：%v / %v", label, r, button)
		}
	}
	if err := tt.Click("跟随系统主题"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.AppearancePref() != "system" || saved != 1 {
		t.Fatalf("点「跟随系统」：pref=%s saved=%d", a.AppearancePref(), saved)
	}
	if a.Theme.Mode != "light" {
		t.Fatalf("未知系统 + 白天应解析成浅色，得到 %s", a.Theme.Mode)
	}
	if _, ok := tt.Find("跟随系统 · 未读到系统外观，暂按时间切换"); !ok {
		t.Fatalf("system 档提示没写清「跟随系统」：%v", tt.Texts())
	}
	// 读到系统深色之后，同一档立刻变深，提示也换成「当前深色」。
	a.SetSystemDark(true)
	tt.Frame()
	if a.Theme.Mode != "dark" {
		t.Fatalf("读到系统深色后主题没换：%s", a.Theme.Mode)
	}
	if _, ok := tt.Find("跟随系统 · 当前深色（系统外观）· 拖动调整"); !ok {
		t.Fatalf("system 深色提示缺失：%v", tt.Texts())
	}
	// 落盘再读：偏好仍是 system（不是 dark）。
	if a.AppearancePref() != "system" {
		t.Fatalf("落盘偏好应为 system，得到 %s", a.AppearancePref())
	}
}

// TestThemeChangeNotifiesVideoHook 钉住视频窗跟随深浅色的**接线**：主窗四档
// 外观（浅 / 深 / 按时间 / 跟随系统）与系统外观变化、高对比、减少透明度，
// 每一次真的换主题都要经 App.setTheme 通知 OnThemeChange —— 视频窗是独立
// 窗口，读不到 a.Theme，全靠这一手推送（见 main.go 的 wireVideo）。
func TestThemeChangeNotifiesVideoHook(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	var pushed []Theme
	a.OnThemeChange = func(th Theme) { pushed = append(pushed, th) }
	last := func() Theme {
		t.Helper()
		if len(pushed) == 0 {
			t.Fatal("主题变了，但没有通知视频窗")
		}
		return pushed[len(pushed)-1]
	}

	// 四档外观：每一档都要推一次，且推出去的就是 a.Theme。
	sameTheme := func(x, y Theme) bool {
		return x.Mode == y.Mode && x.Dark == y.Dark && x.Period.Name == y.Period.Name &&
			x.Ink == y.Ink && x.Panel == y.Panel &&
			x.HighContrast == y.HighContrast && x.ReducedTransparency == y.ReducedTransparency
	}
	for _, mode := range []string{"dark", "light", "auto", "system"} {
		pushed = nil
		a.SetAppearance(mode, 0)
		got := last()
		if !sameTheme(got, a.Theme) {
			t.Errorf("外观 %s：推给视频窗的令牌与 a.Theme 不一致", mode)
		}
		want := mode
		if mode == "auto" || mode == "system" {
			// auto / system 解析成 light 或 dark，Appearance 仍保留原档位。
			want = got.Mode
			if want != "light" && want != "dark" {
				t.Errorf("外观 %s 解析出了非浅非深的 Mode %q", mode, want)
			}
		}
		if got.Mode != want {
			t.Errorf("外观 %s：推出去的 Mode 是 %q，想要 %q", mode, got.Mode, want)
		}
		if a.AppearancePref() != mode {
			t.Errorf("外观 %s：偏好没有按原档位保留（%q）", mode, a.AppearancePref())
		}
	}

	// 跟随系统：桌面外观一变，视频窗必须收到（这就是「含跟随系统下系统外观
	// 变化」那条要求）。
	a.SetAppearance("system", 0)
	pushed = nil
	if !a.SetSystemDark(true) {
		t.Fatal("系统外观从浅变深没有生效")
	}
	if got := last(); got.Mode != "dark" {
		t.Errorf("系统转深色后推给视频窗的是 %q", got.Mode)
	}
	pushed = nil
	if a.SetSystemDark(true) {
		t.Error("系统外观没变却报告变了")
	}
	if len(pushed) != 0 {
		t.Errorf("系统外观没变却推了一份令牌（%d 次）", len(pushed))
	}

	// 无障碍偏好同样要走同一条推送：高对比由 Shell 每帧比较、减少透明度由
	// 主程序在 mygo.Theme.OnUpdated 里写入。
	pushed = nil
	a.SetAppearance("light", 0)
	a.Theme.HighContrast = true
	a.Theme.ReducedTransparency = true
	a.setTheme(a.Theme.withPreferences(true, true))
	if got := last(); !got.HighContrast || !got.ReducedTransparency {
		t.Errorf("无障碍偏好变化没有推给视频窗：%+v", got)
	}
}

// TestAppearanceSliderStopsAfterRelease 钉住「松手后滑块不再跟鼠标」：
// 1.0 每帧重建下，按下身份必须跨帧保持、松手当帧清掉，否则松手后再移动
// 鼠标会重新按下滑块（用户 Linux 实测「松开后依然跟着移动」）。
func TestAppearanceSliderStopsAfterRelease(t *testing.T) {
	a := NewApp(func() {})
	a.ShowAppearance = true
	tt := shellTester(t, a)
	r, ok := tt.Find("调整背景透明度")
	if !ok {
		t.Fatal("missing slider")
	}
	x := func(value float32) float32 { return r.X + 8 + (r.W-16)*value/.4 }
	y := r.Y + r.H/2
	tt.Press(ui.Point{X: x(.1), Y: y}, 0)
	tt.MoveTo(ui.Point{X: x(.2), Y: y})
	tt.Frame()
	if math.Abs(a.Theme.Transparency-.2) > .001 {
		t.Fatalf("drag value = %v, want .2", a.Theme.Transparency)
	}
	tt.Release(ui.Point{X: x(.2), Y: y})
	tt.Frame()
	tt.Frame()
	tt.MoveTo(ui.Point{X: x(.35), Y: y})
	tt.Frame()
	if math.Abs(a.Theme.Transparency-.2) > .001 {
		t.Fatalf("slider followed pointer after release: %v (want .2)", a.Theme.Transparency)
	}
}
