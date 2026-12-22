package view

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// TestLyricsAutoAdvanceWithoutInput 钉住桌面字幕自动切换：播放进度推进字幕时
// 没有输入事件，字幕窗的每帧构建体可能停在空闲，新句必须靠响应式文本当场
// 刷新（不需要点击/选中触发整窗重建）。
//
// 原实现把 LyricCurrent/LyricNext 读进静态 Text 元素，字幕窗走 PerFrameBodyOwner
// 且真窗口停帧后，syncLyricsAt 改普通字段 + Window.Update 不会重建构建体，
// 只有鼠标点击/悬停等输入事件才顺带刷新。
func TestLyricsAutoAdvanceWithoutInput(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	a.LyricsOn = true
	a.LyricsFontSize = 20
	a.LyricCurrent, a.LyricNext = "第一句", "第二句"
	builds := 0
	h := float32(LyricsDisplayHeight(a.LyricsFontSize))
	tt := ui.NewTester(func() {
		PerFrameBodyOwner(a, func() {
			builds++
			a.LyricsShell()
		})
	}, 560, h)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	base := builds
	if !tt.HasText("第一句") || !tt.HasText("第二句") {
		t.Fatalf("初始字幕不对：%v", tt.Texts())
	}
	// 生产路径 syncLyricsAt 走 SetLyricsLines：只推信号，不请整窗重建。
	a.SetLyricsLines("新一句", "再下一句")
	if !tt.FrameRequested() {
		t.Fatal("推进字幕文本没有请求重绘帧")
	}
	tt.Frame()
	if builds != base {
		t.Fatalf("字幕切换重建了字幕窗构建体：%d -> %d（应只重排文字）", base, builds)
	}
	if !tt.HasText("新一句") || !tt.HasText("再下一句") || tt.HasText("第一句") {
		t.Fatalf("字幕没有自动更新：%v", tt.Texts())
	}
	// 下一句消失：显隐也走响应式，不需要点击。
	a.SetLyricsLines("只有一句", "")
	tt.Frame()
	if tt.HasText("再下一句") {
		t.Fatalf("下一句没有隐藏：%v", tt.Texts())
	}
	if builds != base {
		t.Fatalf("下一句显隐重建了构建体：%d -> %d", base, builds)
	}
}

// TestLyricsGearShowsOnClickThroughPoll 钉住穿透模式下设置键的显隐：穿透窗收
// 不到指针事件，app 侧轮询改 LyricsHover/LyricsGearHot 时必须直接驱动设置键
// 显隐（之前只改普通字段，轮询的 Update 不唤醒停住的每帧构建体，键要等一次
// 真实输入事件才浮出）。
func TestLyricsGearShowsOnClickThroughPoll(t *testing.T) {
	a := NewApp(func() {})
	a.Win = &mygo.Window{}
	a.Theme = ThemeFor(PeriodAt(12))
	a.LyricsOn = true
	a.LyricsFontSize = 20
	a.LyricsClickThrough = true
	a.LyricCurrent, a.LyricNext = "第一句", "第二句"
	tt := ui.NewTester(func() { PerFrameBodyOwner(a, a.LyricsShell) }, 560, float32(LyricsDisplayHeight(a.LyricsFontSize)))
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if tt.HasText("桌面字幕设置") {
		t.Fatalf("穿透且指针不在字幕区时设置键不该出现：%v", tt.Texts())
	}
	if !a.SetLyricsHoverState(true, false) {
		t.Fatal("SetLyricsHoverState 没有报告状态变化")
	}
	tt.Frame()
	if !tt.HasText("桌面字幕设置") {
		t.Fatalf("指针进入字幕区后设置键没有浮出：%v", tt.Texts())
	}
	a.SetLyricsHoverState(false, false)
	tt.Frame()
	if tt.HasText("桌面字幕设置") {
		t.Fatalf("指针离开字幕后设置键没有隐藏：%v", tt.Texts())
	}
}
