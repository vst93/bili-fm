package view

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestCoverToggleHoverShowsAndHides 钉住主页左侧封面栏右下角三个开关的悬停
// 显隐（原版 `.cover-shell:hover .cover-mode-toggle { opacity: .85 }`）。
//
// 根因：悬停 Watch 的 apply 在帧外的输入事件里跑，回调里再调 app10() 会落到
// 按窗口的回退 App，动画目标写进了另一张表，渲染端（真实 App）读不到 ——
// 表现为悬停/移开不触发淡入淡出，要点一下触发整岛重建才更新。现在窗口挂载
// 时登记真正的 App，app10() 在事件处理器/Watch apply 里也落回它。
func TestCoverToggleHoverShowsAndHides(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	a.Info = &Info{Bvid: "BV1", OwnerMid: 1, OwnerName: "示例", OwnerFace: ""}
	a.Track = &Track{Bvid: "BV1", Title: "标题", Up: "UP"}
	a.Images = solidImageStore{bmp: solidBitmap(style.RGB(24, 32, 44))}
	tt := ui.NewTester(func() { a.Shell() }, 1000, 700)
	settleTester(tt)
	coverPose := func() (target, value float32, ok bool) {
		a.bridgeMu.Lock()
		defer a.bridgeMu.Unlock()
		for k, v := range a.elPoses {
			if k.base == "cover-toggles" {
				return v.Target(), v.Peek(), true
			}
		}
		return 0, 0, false
	}
	tv, _, ok := coverPose()
	if !ok {
		t.Fatal("没有 cover-toggles 动画通道")
	}
	if tv != 0 {
		t.Fatalf("初始目标 opacity = %v，应为 0", tv)
	}
	// 悬停在封面区域内（右下角模式切换键的位置也在 cover shell 里）。
	key, ok := tt.Find("切换为封面模式")
	if !ok {
		t.Fatal("找不到封面小开关")
	}
	tt.MoveTo(ui.Point{X: key.X + key.W/2, Y: key.Y + key.H/2})
	tt.Advance(250 * time.Millisecond)
	tv, val, _ := coverPose()
	if tv != 0.85 {
		t.Fatalf("悬停封面后目标 opacity = %v，应为 0.85（悬停显隐没接上真实 App）", tv)
	}
	if val < 0.8 {
		t.Fatalf("悬停 250ms 后 opacity = %v，应已淡入到 0.85", val)
	}
	// 移开：不需要点击，自动淡出到 0。
	tt.MoveTo(ui.Point{X: 800, Y: 50})
	tt.Advance(300 * time.Millisecond)
	tv, val, _ = coverPose()
	if tv != 0 {
		t.Fatalf("移开封面后目标 opacity = %v，应为 0", tv)
	}
	if val > 0.02 {
		t.Fatalf("移开 300ms 后 opacity = %v，应已隐藏到 0", val)
	}
}

// TestCoverToggleHidesAfterClickAndPointerLeave 钉住鼠标点过封面/封面开关后，
// 指针移开必须淡出：点击只给按钮指针焦点（FocusWithin 为真但 FocusVisible
// 为假），不能把它当成键盘焦点把整组开关钉在屏幕上。
func TestCoverToggleHidesAfterClickAndPointerLeave(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	a.Info = &Info{Bvid: "BV1", OwnerMid: 1, OwnerName: "示例", OwnerFace: ""}
	a.Track = &Track{Bvid: "BV1", Title: "标题", Up: "UP"}
	a.Images = solidImageStore{bmp: solidBitmap(style.RGB(24, 32, 44))}
	tt := ui.NewTester(func() { a.Shell() }, 1000, 700)
	settleTester(tt)
	coverPose := func() (target, value float32, ok bool) {
		a.bridgeMu.Lock()
		defer a.bridgeMu.Unlock()
		for k, v := range a.elPoses {
			if k.base == "cover-toggles" {
				return v.Target(), v.Peek(), true
			}
		}
		return 0, 0, false
	}
	checkHidden := func(what string) {
		t.Helper()
		tt.MoveTo(ui.Point{X: 800, Y: 50})
		tt.Advance(300 * time.Millisecond)
		tv, val, ok := coverPose()
		if !ok {
			t.Fatal("没有 cover-toggles 动画通道")
		}
		if tv != 0 {
			t.Fatalf("%s 后指针移开：目标 opacity = %v，应为 0（点击后的焦点不该钉住开关）", what, tv)
		}
		if val > 0.02 {
			t.Fatalf("%s 后指针移开 300ms：opacity = %v，应已隐藏到 0", what, val)
		}
	}

	// 点封面右下角的模式切换键。
	key, ok := tt.Find("切换为封面模式")
	if !ok {
		t.Fatal("找不到封面小开关")
	}
	p := ui.Point{X: key.X + key.W/2, Y: key.Y + key.H/2}
	tt.MoveTo(p)
	tt.Advance(250 * time.Millisecond)
	tt.ClickAt(p)
	checkHidden("点击封面小开关")

	// 点旋转封面本身（唱片按钮）。
	disc, ok := tt.Find("播放")
	if !ok {
		t.Fatal("找不到封面碟片按钮")
	}
	dp := ui.Point{X: disc.X + disc.W/2, Y: disc.Y + disc.H/2}
	tt.MoveTo(dp)
	tt.Advance(250 * time.Millisecond)
	tt.ClickAt(dp)
	checkHidden("点击封面本身")
}
