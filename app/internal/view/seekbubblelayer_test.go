package view

import (
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 本轮（进度条悬停时间胶囊的两个层级 / 命中问题）测试。
//
// 用户报两件事：
//  1. 弹出音量 / 倍速弹层时，在弹层上做选择会触发下一层进度条的悬浮时间胶囊
//     （命中链 / 事件穿透）；
//  2. 时间胶囊向上伸出播放栏顶边 10px，栏顶那条 1px 边框画在胶囊之上，
//     把胶囊腰部切出一条线（层级）。
//
// 对应两处修复：seekBubble 的「是否悬停」改读命中链（s.Hovered()）而不是
// PointerPosition 的矩形包含；播放栏顶边从 Absolute 子盒改为 Draw（Draw 在
// 子元素之前绘制）。

// TestVolumePopoverNoLongerCoversTimeline 钉住本轮修复：主窗音量弹层挂在
// 播放栏上方，不再和进度条在垂直方向重叠；进度条悬停时间胶囊在弹层开着时
// 照常工作（原先把弹层挂在音量列左侧会盖住进度条右段，看着像被压短）。
func TestVolumePopoverNoLongerCoversTimeline(t *testing.T) {
	a, tst := playerBarProbe(t, func(a *App) { a.ShowVolume = true })
	timeline, ok := tst.Find("播放进度")
	if !ok {
		t.Fatal("播放栏里找不到进度条")
	}
	slider, ok := tst.Find("音量滑块")
	if !ok {
		t.Fatal("找不到音量弹层滑块")
	}
	panel := volumePopoverFromSlider(slider)
	if panel.Y < timeline.Y+timeline.H && timeline.Y < panel.Y+panel.H &&
		panel.X < timeline.X+timeline.W && timeline.X < panel.X+panel.W {
		t.Errorf("音量弹层仍与进度条重叠：panel=%+v timeline=%+v", panel, timeline)
	}

	// 指针在弹层上（静音键中央）不该触发下面进度条的时间胶囊。
	mute := playerMuteRect(t, tst)
	tst.MoveTo(ui.Point{X: mute.X + mute.W/2, Y: mute.Y + mute.H/2})
	tst.Frame()
	if a.seekBubbleLabel != "" {
		t.Errorf("指针在音量弹层上时时间胶囊被点亮（label=%q）", a.seekBubbleLabel)
	}
	// 指针在进度条上照常点亮（弹层开着也不受影响）。
	tst.MoveTo(ui.Point{X: timeline.X + timeline.W/2, Y: timeline.Y + timeline.H/2})
	tst.Frame()
	if a.seekBubbleLabel == "" {
		t.Error("弹层开着时进度条悬停时间胶囊不出现了")
	}
}

// TestSeekBubbleHoverUsesHitChain 钉住 seekBubble 读的是命中链而不是矩形包含：
// 直接把进度条自己的 Hovered() 与「指针在矩形内」解耦，断言胶囊文案跟着
// Hovered() 走。这里是源码链断言（命中链是框架内部状态，无头测试里靠行为
// 断言已由 TestSeekBubbleIgnoresPopoverHover 覆盖）。
func TestSeekBubbleHoverUsesHitChain(t *testing.T) {
	// 1.0 写法：悬停判定走桥的 elHovered（它读的就是本帧命中链）；气泡的绘制
	// 在 playerbar_shared.go 的 seekBubbleState.draw 里（主窗与视频窗共用）。
	flat := flatten(t, "playerbar_shared.go")
	if !strings.Contains(flat, `over:=elHovered(s,"playerbar_shared.go:153")`) {
		t.Error("seekBubble 的 over 没有改读命中链（elHovered）")
	}
	if strings.Contains(flat, "s.PointerPosition()") {
		t.Error("seekBubble 仍在用 PointerPosition 的矩形包含判定悬停")
	}
}

// TestPlayerBarTopBorderUnderChildren 钉住播放栏顶边 1px 画在子元素之前。
//
// 判法（高对比主题，PlayerBorder 是深 slate）：栏顶那一行在**胶囊之外**应比
// 下一行明显更暗（边框还在）；在**胶囊 x 范围内**则不应明显更暗（边框画在
// 胶囊之上会把胶囊腰部切出一条线——正是用户报的）。
func TestPlayerBarTopBorderUnderChildren(t *testing.T) {
	a, tst := playerBarProbe(t, nil)
	// 高对比主题下 --player-border 是不透明的深 slate（#334155 .52），栏顶那
	// 1px 在胶囊之上时会比胶囊内部明显暗——用它把「边框压过胶囊」放大出来。
	tst.SetPreferences(ui.Preferences{HighContrast: true})
	tst.Frame()
	if !a.Theme.HighContrast {
		t.Fatal("高对比偏好没有生效（Shell 里 Theme 被时段基态重置？）")
	}
	if a.Theme.PlayerBorder == s.Hex("#ffffff").Alpha(0.72) {
		t.Fatal("高对比下 PlayerBorder 仍是浅色白 .72，测不出差异")
	}
	bar, ok := tst.Find("播放进度")
	if !ok {
		t.Fatal("播放栏里找不到进度条")
	}
	// 悬停进度条中段，生成时间胶囊。
	tst.MoveTo(ui.Point{X: bar.X + bar.W*0.5, Y: bar.Y + bar.H/2})
	tst.Advance(200 * time.Millisecond)
	tst.Frame()
	if a.seekBubbleLabel == "" {
		t.Fatal("悬停进度条后没有时间胶囊")
	}
	if a.seekBubbleWidth <= 0 {
		t.Fatal("时间胶囊宽度为 0")
	}

	// 播放栏顶边：窗口 1000×700、栏高 56 → y = 644（取 644 那一行像素）。
	const barTop = 700 - PlayerBarHeight
	img := tst.Image()
	luma := func(x int, y int) float64 {
		i := img.PixOffset(x, y)
		return (float64(img.Pix[i])*299 + float64(img.Pix[i+1])*587 + float64(img.Pix[i+2])*114) / 1000
	}
	// 胶囊范围内的最亮像素：避开时间字形（字是深墨，会比底色暗），
	// 取横带最大值就落在字形之间的胶囊底色上。栏顶边框如果画在胶囊之上，
	// 整条横带（含字形之间）都会被压暗，最大值就抬不起来。
	bubbleMax := func(y int) float64 {
		x0 := int(bar.X+a.seekBubbleLeft) + 3
		x1 := int(bar.X+a.seekBubbleLeft+a.seekBubbleWidth) - 3
		best := 0.0
		for x := x0; x < x1; x++ {
			if v := luma(x, y); v > best {
				best = v
			}
		}
		return best
	}
	// 边框样本：胶囊之外的进度条中段。
	outX := int(bar.X + 12)
	outTop, outBelow := luma(outX, barTop), luma(outX, barTop+1)
	if !(outTop < outBelow-8) {
		t.Errorf("栏顶边框缺失或太淡：顶行亮度 %.1f 未明显暗于下一行 %.1f", outTop, outBelow)
	}
	topMax, belowMax := bubbleMax(barTop), bubbleMax(barTop+2)
	// 阈值 40：胶囊底色是 rgba(255,255,255,.86)，底下那点东西会透出 14%，
	// 所以栏顶边框在胶囊之下时仍会有 ~10 的亮度差（与原版一致）；但如果边框
	// 画在胶囊之上（Absolute 子盒的老写法），深 slate 会把整条带压到 ~154，
	// 与下面相差 ~100。
	if topMax < belowMax-40 {
		t.Errorf("胶囊腰部仍被栏顶边框切过：胶囊内最亮 %.1f 明显暗于下一行 %.1f（left=%v w=%v）",
			topMax, belowMax, a.seekBubbleLeft, a.seekBubbleWidth)
	}
}
