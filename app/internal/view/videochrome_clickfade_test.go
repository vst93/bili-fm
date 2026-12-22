package view

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// TestVideoChromeBarClickDoesNotFade 钉住用户报的「视频窗点音量 / 倍速时
// 上下栏闪一下」。
//
// 根因：控件条的「指针在窗内」原来由 root.OnHover 写进 ptrOver 信号。视图
// 每帧重建时按下会退休悬停节点，引擎在按下期间（pressed != 0）不重找悬停，
// 先在帧尾送一次 hover(false) —— ptrOver 被错翻成 false，下一帧
// idle.observe 当成「指针离开窗口」开始淡出，松手后又淡入，看起来就是整条
// 上下栏闪一下。播放中（弹幕/进度让每帧都重建）必现。
//
// 现在改为每帧读 ui.Pointer()（pointerIn + 窗口边界），悬停链清空不再影响
// 「在窗内」判定。用真窗口停帧语义 + 连续重建（framePending）复现旧行为：
// 旧代码这里 alpha 会掉到 0.7 左右，松开再跳回 1。
func TestVideoChromeBarClickDoesNotFade(t *testing.T) {
	for _, label := range []string{"音量", "播放速度 1 倍"} {
		t.Run(label, func(t *testing.T) {
			ch := newSyncChrome(t)
			ch.Bridge().Win = &mygo.Window{}
			tt := ui.NewTester(func() {
				PerFrameBodyOwner(ch.Bridge(), func() {
					ch.View()
					// 等价于播放中弹幕 / 进度让本窗每帧都有活要建。
					ch.Bridge().framePending = true
				})
			}, 900, 500)
			tt.Frame()
			tt.Advance(2000 * 1e6)
			r, ok := tt.Find(label)
			if !ok {
				t.Fatalf("找不到 %q", label)
			}
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			tt.MoveTo(ui.Point{X: cx, Y: cy})
			// 记录按下前顶栏（没有按钮 / 弹层）的一小块像素亮度。
			luma := func() float64 {
				img := tt.Image()
				var sum float64
				n := 0
				for y := 18; y < 40; y++ {
					for x := 30; x < 200; x++ {
						i := img.PixOffset(x, y)
						sum += float64(img.Pix[i]) + float64(img.Pix[i+1]) + float64(img.Pix[i+2])
						n++
					}
				}
				return sum / float64(n)
			}
			before := luma()
			minAlpha := ch.idle.alpha
			tt.PressButton(ui.Point{X: cx, Y: cy}, 0, 1)
			for i := 0; i < 5; i++ {
				tt.Frame()
				if ch.idle.alpha < minAlpha {
					minAlpha = ch.idle.alpha
				}
				if d := luma() - before; d > 0.5 || d < -0.5 {
					t.Errorf("按下保持期第 %d 帧顶栏亮度变了 %.2f（barHover=%v alpha=%.3f）", i, d, ch.barHover, ch.idle.alpha)
				}
			}
			tt.ReleaseButton(ui.Point{X: cx, Y: cy}, 0)
			for i := 0; i < 5; i++ {
				tt.Frame()
				if ch.idle.alpha < minAlpha {
					minAlpha = ch.idle.alpha
				}
			}
			if minAlpha != 1 {
				t.Fatalf("点击 %s 期间上下栏淡出了：最低 alpha=%v（旧行为复现）", label, minAlpha)
			}
			if !ch.showVolume && !ch.showSpeed {
				t.Fatalf("点击 %s 后弹层没有打开", label)
			}
		})
	}
}
