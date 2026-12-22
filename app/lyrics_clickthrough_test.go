package main

import (
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"

	"github.com/vst93/bili-fm/app/internal/view"
)

// fakeRegionWindow 记录下发给「窗口」的输入区域与整窗穿透状态。真窗口在无头
// 测试里建不出来（mygo 的 NewWindow 要事件循环），所以穿透内核只依赖
// lyricsRegionTarget 这一个接口。
type fakeRegionWindow struct {
	bounds  mygo.Rectangle
	regions [][]mygo.Rectangle // 每次 SetInputRegion 的入参（nil = 收回整窗）
	ignores []bool             // 每次 SetIgnoreMouseEvents 的入参
	// stuck 模拟「后端没吃下输入区域」：读回永远是 true（还在整窗穿透）。
	stuck bool
	// ignoring 是最后一次下发的值，读回时返回它（帧架就是它自己）。
	ignoring bool
}

func (f *fakeRegionWindow) Bounds() mygo.Rectangle { return f.bounds }
func (f *fakeRegionWindow) SetInputRegion(rects []mygo.Rectangle) {
	f.regions = append(f.regions, rects)
}
func (f *fakeRegionWindow) SetIgnoreMouseEvents(v bool) {
	f.ignores = append(f.ignores, v)
	f.ignoring = v
}
func (f *fakeRegionWindow) IgnoresMouseEvents() bool {
	if f.stuck {
		return true
	}
	return f.ignoring
}

func (f *fakeRegionWindow) lastRegion() ([]mygo.Rectangle, bool) {
	if len(f.regions) == 0 {
		return nil, false
	}
	return f.regions[len(f.regions)-1], true
}

func (f *fakeRegionWindow) lastIgnore() (bool, bool) {
	if len(f.ignores) == 0 {
		return false, false
	}
	return f.ignores[len(f.ignores)-1], true
}

// TestLyricsInputRegionRects 钉住「穿透时仍然收点击的矩形」：与绘制出来的设置
// 键同源（view.LyricsGearInset / LyricsGearSize + slop），并随窗口缩放走、夹在
// 窗口内、小窗口不产生负尺寸。
func TestLyricsInputRegionRects(t *testing.T) {
	// 560×100（显示页默认宽度）：两颗工具键总宽 26+4+26=56，左缘
	// 560-4-56-6=494，右边与上边的 slop 落在窗口外，夹掉后 66×36。
	got := lyricsInputRegionRects(560, 100)
	if len(got) != 1 {
		t.Fatalf("560×100 的输入区域有 %d 块，应为 1 块", len(got))
	}
	if want := (mygo.Rectangle{X: 494, Y: 0, Width: 66, Height: 36}); got[0] != want {
		t.Errorf("560×100 的输入区域 = %+v，应为 %+v", got[0], want)
	}

	// 窗口缩放：区域跟着右上角走（宽窗右移，高窗上边不再被夹）。
	got = lyricsInputRegionRects(900, 200)
	if want := (mygo.Rectangle{X: 834, Y: 0, Width: 66, Height: 36}); len(got) != 1 || got[0] != want {
		t.Errorf("900×200 的输入区域 = %+v，应为 [%+v]", got, want)
	}
	// 足够高的窗口：上边留出 inset-slop = -2 → 仍夹到 0；加大 inset 对比看
	// 「夹进窗口」只在越界时发生。
	got = lyricsInputRegionRects(560, 100)
	if got[0].Y != 0 {
		t.Errorf("上边 slop 越界时应夹到 0，得到 y=%d", got[0].Y)
	}

	// 最小尺寸：比设置键还小的窗口也要给出正宽高，且不超出窗口。
	got = lyricsInputRegionRects(20, 10)
	if len(got) != 1 {
		t.Fatalf("小窗口的输入区域有 %d 块，应为 1 块", len(got))
	}
	if r := got[0]; r.Width <= 0 || r.Height <= 0 || r.X < 0 || r.Y < 0 ||
		r.X+r.Width > 20 || r.Y+r.Height > 10 {
		t.Errorf("20×10 的输入区域 = %+v，应为窗口内的正矩形", r)
	}

	// 还没布局（宽高为 0）：没有可交互矩形，调用方据此回退整窗穿透。
	if got := lyricsInputRegionRects(0, 0); got != nil {
		t.Errorf("零尺寸的输入区域 = %+v，应为 nil", got)
	}
}

// TestLyricsClickThroughRouteFor 钉住回退选择逻辑：要穿透 + 输入区域可用才走
// 区域，其余全部退回整窗穿透（用户不能因为换实现就失去「穿透 + 设置键可点」）。
func TestLyricsClickThroughRouteFor(t *testing.T) {
	cases := []struct {
		name       string
		click      bool
		regionOK   bool
		wantRegion lyricsClickThroughRoute
	}{
		{"穿透 + 区域可用", true, true, lyricsRouteInputRegion},
		{"穿透 + 区域不可用（回退）", true, false, lyricsRouteWholeWindow},
		{"不穿透（区域可用）", false, true, lyricsRouteWholeWindow},
		{"不穿透（区域不可用）", false, false, lyricsRouteWholeWindow},
	}
	for _, c := range cases {
		if got := lyricsClickThroughRouteFor(c.click, c.regionOK); got != c.wantRegion {
			t.Errorf("%s：选路 = %v，应为 %v", c.name, got, c.wantRegion)
		}
	}
}

// TestLyricsApplyClickThroughRegion 钉住首选路径：输入区域可用时下发设置键那
// 一块，并且**显式关掉整窗穿透** —— mygo 里 SetIgnoreMouseEvents 的优先级高于
// SetInputRegion，留着 true 新 API 就白设了。
func TestLyricsApplyClickThroughRegion(t *testing.T) {
	w := &fakeRegionWindow{bounds: mygo.Rectangle{X: 100, Y: 200, Width: 560, Height: 100}}
	region, whole := lyricsApplyClickThrough(w, true, true, false)
	if !region || whole {
		t.Fatalf("穿透 + 区域可用：region=%v whole=%v，应为 true/false", region, whole)
	}
	rects, ok := w.lastRegion()
	if !ok || len(rects) != 1 {
		t.Fatalf("没有下发输入区域：%+v", w.regions)
	}
	if want := (mygo.Rectangle{X: 494, Y: 0, Width: 66, Height: 36}); rects[0] != want {
		t.Errorf("下发的输入区域 = %+v，应为 %+v", rects[0], want)
	}
	if v, ok := w.lastIgnore(); !ok || v {
		t.Errorf("整窗穿透应为 false（否则盖掉输入区域），得到 %v（设置过：%v）", v, ok)
	}

	// 齿轮热区为真也不影响首选路径：区域自己就保证了键可点。
	w = &fakeRegionWindow{bounds: mygo.Rectangle{Width: 560, Height: 100}}
	if region, whole := lyricsApplyClickThrough(w, true, true, true); !region || whole {
		t.Errorf("齿轮热区不应改变首选路径：region=%v whole=%v", region, whole)
	}
}

// TestLyricsApplyClickThroughFallback 钉住回退路径：区域不可用时退回整窗穿透 +
// 「指针在设置键上就临时不穿透」，并且把输入区域收回（否则区域外还是点不动）。
func TestLyricsApplyClickThroughFallback(t *testing.T) {
	// 指针不在齿轮上：整窗穿透。
	w := &fakeRegionWindow{bounds: mygo.Rectangle{Width: 560, Height: 100}}
	region, whole := lyricsApplyClickThrough(w, true, false, false)
	if region || !whole {
		t.Fatalf("回退路径 + 指针不在齿轮上：region=%v whole=%v，应为 false/true", region, whole)
	}
	if v, ok := w.lastIgnore(); !ok || !v {
		t.Errorf("整窗穿透应为 true，得到 %v（设置过：%v）", v, ok)
	}
	if rects, ok := w.lastRegion(); !ok || rects != nil {
		t.Errorf("回退路径要把输入区域收回（nil），得到 %+v（设置过：%v）", rects, ok)
	}

	// 指针压在设置键上：临时取消穿透，键才点得到。
	w = &fakeRegionWindow{bounds: mygo.Rectangle{Width: 560, Height: 100}}
	region, whole = lyricsApplyClickThrough(w, true, false, true)
	if region || whole {
		t.Fatalf("回退路径 + 指针在齿轮上：region=%v whole=%v，应为 false/false", region, whole)
	}

	// 不穿透：区域收回、整窗可交互。
	w = &fakeRegionWindow{bounds: mygo.Rectangle{Width: 560, Height: 100}}
	region, whole = lyricsApplyClickThrough(w, false, true, false)
	if region || whole {
		t.Fatalf("不穿透：region=%v whole=%v，应为 false/false", region, whole)
	}
	if rects, ok := w.lastRegion(); !ok || rects != nil {
		t.Errorf("不穿透时输入区域应收回（nil），得到 %+v", rects)
	}
}

// TestLyricsApplyClickThroughFallsBackWhenNoRects 钉住「区域可用但窗口还没布局」：
// 拿不到矩形时不能下发空区域（那等于整窗穿透，齿轮就点不到了），必须回退。
func TestLyricsApplyClickThroughFallsBackWhenNoRects(t *testing.T) {
	w := &fakeRegionWindow{} // 宽高为 0
	region, whole := lyricsApplyClickThrough(w, true, true, false)
	if region || !whole {
		t.Fatalf("窗口未布局：region=%v whole=%v，应为 false/true", region, whole)
	}
	if v, ok := w.lastIgnore(); !ok || !v {
		t.Errorf("回退路径应设整窗穿透 true，得到 %v（设置过：%v）", v, ok)
	}
}

// TestLyricsRegionChanged 钉住「穿透状态变化时会重新下发区域」的接线判据：
// 开关翻转一定要重下发，尺寸变化（设置页展开 / 宽度比例 / 显示器切换）也要，
// 否则可点区域会停在旧位置。
func TestLyricsRegionChanged(t *testing.T) {
	cases := []struct {
		name               string
		prevOn             bool
		prevW, prevH, w, h float32
		on                 bool
		want               bool
	}{
		{"首次打开穿透", false, 0, 0, 560, 100, true, true},
		{"关掉穿透", true, 560, 100, 560, 100, false, true},
		{"穿透中尺寸没变", true, 560, 100, 560, 100, true, false},
		{"穿透中窗口变宽（设置页展开）", true, 560, 100, 900, 100, true, true},
		{"穿透中窗口变高（设置页展开）", true, 560, 100, 560, 420, true, true},
		{"不穿透时尺寸变化不重下发", false, 560, 100, 900, 100, false, false},
	}
	for _, c := range cases {
		got := lyricsRegionChanged(c.prevOn, c.prevW, c.prevH, c.on, c.w, c.h)
		if got != c.want {
			t.Errorf("%s：lyricsRegionChanged = %v，应为 %v", c.name, got, c.want)
		}
	}
}

// TestLyricsClickThroughToggleRedownloadsRegion 钉住整条接线：穿透关 → 开 时，
// 窗口一定收到一次「设置键那一块」的输入区域，再切回关时区域被收回。
//
// 这就是「穿透状态变化会重新下发区域」的行为断言（applyLyricsClickThrough 每次
// 同步都会走 lyricsApplyClickThrough，不存在只在初始化时下发一次的漏洞）。
func TestLyricsClickThroughToggleRedownloadsRegion(t *testing.T) {
	w := &fakeRegionWindow{bounds: mygo.Rectangle{X: 0, Y: 0, Width: 560, Height: 100}}

	// 初始：不穿透。
	if region, _ := lyricsApplyClickThrough(w, false, true, false); region {
		t.Fatal("不穿透时不该走输入区域")
	}
	if rects, _ := w.lastRegion(); rects != nil {
		t.Fatalf("不穿透时应收回输入区域，得到 %+v", rects)
	}

	// 打开穿透：立刻下发设置键那一块。
	region, whole := lyricsApplyClickThrough(w, true, true, false)
	if !region || whole {
		t.Fatalf("打开穿透：region=%v whole=%v，应为 true/false", region, whole)
	}
	rects, _ := w.lastRegion()
	if len(rects) != 1 || rects[0] != (mygo.Rectangle{X: 494, Y: 0, Width: 66, Height: 36}) {
		t.Fatalf("打开穿透后下发的区域 = %+v，应为设置键那一块", rects)
	}

	// 关掉穿透：区域收回。
	if region, _ := lyricsApplyClickThrough(w, false, true, false); region {
		t.Fatal("关掉穿透后不该再走输入区域")
	}
	if rects, _ := w.lastRegion(); rects != nil {
		t.Fatalf("关掉穿透后应收回输入区域，得到 %+v", rects)
	}
}

// TestLyricsInputRegionMatchesGearHot 钉住「输入区域与设置键热区同源」：输入
// 区域的矩形必须与 lyricsGearHot 判定的那一块重合（绘制 / 点击 / 穿透三处一致）。
func TestLyricsInputRegionMatchesGearHot(t *testing.T) {
	w, h := float32(560), float32(100)
	rects := lyricsInputRegionRects(w, h)
	if len(rects) != 1 {
		t.Fatalf("输入区域有 %d 块，应为 1 块", len(rects))
	}
	r := rects[0]
	bounds := mygo.Rectangle{Width: int(w), Height: int(h)}
	// 矩形正中：既在输入区域里，也在设置键热区里。
	inside := mygo.Point{X: r.X + r.Width/2, Y: r.Y + r.Height/2}
	if !lyricsGearHot(inside, bounds) {
		t.Errorf("输入区域中心 %v 不在设置键热区里", inside)
	}
	// 设置键与关闭键的中心（view 常量算出的位置）都必须落在输入区域里。
	gear := mygo.Point{
		X: int(w - view.LyricsGearInset - view.LyricsGearSize/2),
		Y: int(view.LyricsGearInset + view.LyricsGearSize/2),
	}
	if gear.X < r.X || gear.X >= r.X+r.Width || gear.Y < r.Y || gear.Y >= r.Y+r.Height {
		t.Errorf("设置键中心 %v 不在输入区域 %+v 里（两处几何不同源）", gear, r)
	}
	closeBtn := mygo.Point{
		X: int(w - view.LyricsGearInset - view.LyricsGearSize - view.LyricsCloseGap - view.LyricsGearSize/2),
		Y: int(view.LyricsGearInset + view.LyricsGearSize/2),
	}
	if closeBtn.X < r.X || closeBtn.X >= r.X+r.Width || closeBtn.Y < r.Y || closeBtn.Y >= r.Y+r.Height {
		t.Errorf("关闭键中心 %v 不在输入区域 %+v 里（两处几何不同源）", closeBtn, r)
	}
	// 字幕文字区：既不在输入区域里，也不该被判成「在齿轮上」。
	text := mygo.Point{X: 100, Y: 60}
	if lyricsGearHot(text, bounds) {
		t.Error("字幕文字区不该判成在齿轮上")
	}
}

// TestLyricsApplyClickThroughReadsBackRegion 钉住 mygo 0.9.1（#1758）的「读回
// 是否生效」：设完输入区域、关掉整窗穿透之后读一次 `IgnoresMouseEvents`。
// 框架说「这窗还在穿透」，就说明这一轮的区域没接住（后端没实现 / 库缺失 /
// 窗口还没 realize），必须当场退回整窗穿透，而不是留一个既穿透又点不到齿轮的窗。
func TestLyricsApplyClickThroughReadsBackRegion(t *testing.T) {
	// 读回 false（区域接住了）：走区域路径，且先收了整窗穿透。
	w := &fakeRegionWindow{bounds: mygo.Rectangle{Width: 560, Height: 100}}
	region, whole := lyricsApplyClickThrough(w, true, true, false)
	if !region || whole {
		t.Fatalf("读回「不穿透」：region=%v whole=%v，应为 true/false", region, whole)
	}
	if v, ok := w.lastIgnore(); !ok || v {
		t.Errorf("走区域前必须把整窗穿透设成 false，得到 %v（设置过：%v）", v, ok)
	}

	// 读回 true（区域没接住）：退回整窗穿透，并把区域收回。
	w = &fakeRegionWindow{bounds: mygo.Rectangle{Width: 560, Height: 100}, stuck: true}
	region, whole = lyricsApplyClickThrough(w, true, true, false)
	if region || !whole {
		t.Fatalf("读回仍穿透：region=%v whole=%v，应为 false/true", region, whole)
	}
	if rects, ok := w.lastRegion(); !ok || rects != nil {
		t.Errorf("回退路径要把没生效的区域收回（nil），得到 %+v", rects)
	}
	if v, ok := w.lastIgnore(); !ok || !v {
		t.Errorf("回退路径应设整窗穿透 true，得到 %v（设置过：%v）", v, ok)
	}

	// 读回 true + 指针压在齿轮上：回退后仍然临时不穿透（老 API 那条路）。
	w = &fakeRegionWindow{bounds: mygo.Rectangle{Width: 560, Height: 100}, stuck: true}
	region, whole = lyricsApplyClickThrough(w, true, true, true)
	if region || whole {
		t.Fatalf("齿轮热区 + 读回仍穿透：region=%v whole=%v，应为 false/false", region, whole)
	}
}

// TestLyricsClickThroughDeclaredAtCreation 钉住 mygo 0.9.1（#1758）的「创建时
// 声明穿透」：窗口选项里的 IgnoreMouseEvents 必须由穿透开关算出来（不是常量、
// 不是默认 false）—— 否则从 ShowInactive 到第一次下发输入区域之间的那次点击
// 会落在这个置顶窗上。真窗口在无头测试里建不出来，按本仓库既有做法核源码。
func TestLyricsClickThroughDeclaredAtCreation(t *testing.T) {
	src, err := os.ReadFile("lyrics.go")
	if err != nil {
		t.Fatalf("读 lyrics.go 失败：%v", err)
	}
	flat := strings.Join(strings.Fields(string(src)), "")
	want := "IgnoreMouseEvents:lyricsIgnoreMouse(a.LyricsClickThrough,false),"
	if !strings.Contains(flat, want) {
		t.Fatalf("字幕窗没有在创建时声明穿透（缺 %q）：ShowInactive 与第一次同步之间的点击会落到窗口上", want)
	}
	// 声明值就是「此刻该不该穿透」的那一个纯函数（设置页独占时永远不穿透）。
	if !lyricsIgnoreMouse(true, false) || lyricsIgnoreMouse(false, false) {
		t.Error("lyricsIgnoreMouse 的语义变了：声明值应与它同源")
	}
}

// TestNoHandwrittenWindowRaiseFallback 钉住「置顶不再手写平台兜底」：mygo
// 0.9.1（#1864）起，Wayland 下「无边框 + 置顶 + 不进任务栏」的窗在创建时就是
// overlay 层 surface，压不压得住由框架保证。本仓库的置顶只有一条路
// `Window.SetAlwaysOnTop`（见 internal/view/videochrome.go 的 applyPin /
// main.go 的迷你模式），仓库里**不许**再出现自己 dlopen / 直调平台符号去抬窗口
// 的代码——注释里可以解释各平台语义，代码里不能再有一份。
//
// 用 go/scanner 读，跳过注释（解释性文字不算「手写兜底」）。
func TestNoHandwrittenWindowRaiseFallback(t *testing.T) {
	banned := []string{
		"gtk_window_set_keep_above", // Linux：框架的 keep-above
		"gtk_layer_init_for_window", // Linux：框架的 layer surface
		"gtk_layer_shell_",          // Linux：layer-shell 任何入口
		"HWND_TOPMOST",              // Windows：SetWindowPos 抬窗
		"kCGFloatingWindowLevel",    // macOS：自己设窗口等级
		"setLevel:",                 // macOS：NSWindow setLevel:
	}
	err := filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "build", "frontend", "resources", "testdata", ".git":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		fset := token.NewFileSet()
		f := fset.AddFile(path, fset.Base(), len(src))
		var s scanner.Scanner
		s.Init(f, src, nil, 0)
		for {
			_, tok, lit := s.Scan()
			if tok == token.EOF {
				break
			}
			if tok == token.COMMENT {
				continue
			}
			for _, b := range banned {
				if strings.Contains(lit, b) {
					t.Errorf("%s：出现手写的平台兜底符号 %q（置顶只走 Window.SetAlwaysOnTop）", path, b)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("扫描源码失败：%v", err)
	}
}

// TestLyricsDragExpandsInputRegion 钉住「穿透模式下拖动期间窗口要能收到整窗
// motion」：拖动开始时把输入区域放开（nil + 不穿透），结束后恢复穿透输入区域。
// 不放开的话指针一离开齿轮热区就收不到 motion，窗口停在原地 = 用户报的「不跟手」。
func TestLyricsDragExpandsInputRegion(t *testing.T) {
	w := &fakeRegionWindow{bounds: mygo.Rectangle{X: 100, Y: 200, Width: 560, Height: 100}}
	// 先进入穿透输入区域状态。
	lyricsApplyClickThrough(w, true, true, false)
	if rects, _ := w.lastRegion(); len(rects) != 1 {
		t.Fatalf("前提不成立：穿透时应下发设置键输入区域，得到 %+v", rects)
	}
	// 开始拖动：整窗放开。
	lyricsDragInputApply(w, true)
	if rects, _ := w.lastRegion(); rects != nil {
		t.Errorf("拖动中应放开输入区域（nil），得到 %+v", rects)
	}
	if v, ok := w.lastIgnore(); !ok || v {
		t.Errorf("拖动中不应整窗穿透，得到 %v", v)
	}
	// 结束拖动：重新收敛回设置键输入区域。
	lyricsApplyClickThrough(w, true, true, false)
	rects, _ := w.lastRegion()
	if len(rects) != 1 || rects[0] != (mygo.Rectangle{X: 494, Y: 0, Width: 66, Height: 36}) {
		t.Errorf("拖动结束后输入区域 = %+v，应恢复为设置键那一块", rects)
	}
}
