package view

import (
	"strings"
	"testing"
	"time"
)

// TestSpeedPopoverDoesNotSqueezeTimeline 钉住用户报的「点倍速按钮弹出倍速
// 档位时，播放时间进度条被压缩掉一点点」。
//
// 根因：playerSpeedPopover 在 AttachTo 之前先建了一个占位的空 Row/Column，
// 它留在播放栏设置岛的 flex 子节点里（哪怕面板之后改挂到 layer 上），行布局
// 会按这个空子节点多算一个 8px 的 gap —— 进度条正好被挤短 8px，音量/倍速
// 等设置键整体左移 8px。现在面板只在 AttachTo 回调里创建，开关弹层不得改变
// 播放栏任何列/进度条的布局；弹层仍按原样挂在倍速列左侧。
func TestSpeedPopoverDoesNotSqueezeTimeline(t *testing.T) {
	a, tst := playerBarProbe(t, nil)
	timeline, ok := tst.Find("播放进度")
	if !ok {
		t.Fatal("播放栏里找不到进度条")
	}
	volBefore, ok := tst.Find("音量")
	if !ok {
		t.Fatal("播放栏里找不到音量键")
	}
	var speedBtn uiRect
	for _, info := range tst.AccessAll() {
		if strings.HasPrefix(info.Name, "播放速度") && info.Bounds.W > 0 {
			speedBtn = uiRect{info.Bounds.X, info.Bounds.Y, info.Bounds.W, info.Bounds.H}
			break
		}
	}
	if speedBtn.W <= 0 {
		t.Fatal("播放栏里找不到倍速键")
	}
	a.ShowSpeed = true
	a.contexts[0].Post(func() {})
	tst.Frame()
	tst.Frame()
	tst.Advance(200 * time.Millisecond)

	timelineAfter, ok := tst.Find("播放进度")
	if !ok {
		t.Fatal("打开倍速弹层后找不到进度条")
	}
	if timelineAfter != timeline {
		t.Errorf("打开倍速弹层后进度条矩形被改变：%+v -> %+v", timeline, timelineAfter)
	}
	volAfter, ok := tst.Find("音量")
	if !ok {
		t.Fatal("打开倍速弹层后找不到音量键")
	}
	if volAfter != volBefore {
		t.Errorf("打开倍速弹层后音量键移位：%+v -> %+v", volBefore, volAfter)
	}
	// 原交互不变：倍速弹层仍挂在倍速列左侧、7 个档位都在。
	for _, label := range []string{"0.5x", "0.75x", "1.25x", "1.5x", "2.0x", "3.0x"} {
		if !tst.HasText(label) {
			t.Errorf("倍速弹层缺少档位 %q", label)
		}
	}
	first, ok := tst.Find("0.5x")
	if !ok {
		t.Fatal("找不到第一个倍速档位")
	}
	if first.X >= speedBtn.X {
		t.Errorf("倍速弹层不在倍速列左侧：首个档位 X=%v，倍速键 X=%v", first.X, speedBtn.X)
	}
}

type uiRect struct{ X, Y, W, H float32 }
