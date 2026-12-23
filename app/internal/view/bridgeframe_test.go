package view

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 桥的每帧注册（hoverKeys / pressKeys）必须清**正在构建视图的那个** App：
// 以 ui.Element 为键，元素每帧重建，不清就是每帧往里塞几百个用不到的键
// （实测静止 1000 帧涨 45MB，修后 55.6MB → 10.5MB 并持平）。用户 2026-12 报的
// 「内存占用很高」里最大的一笔。
func TestBeginFrameClearsTheViewApp(t *testing.T) {
	a := NewApp(func() {})
	a.Theme = ThemeFor(PeriodAt(12))
	a.Drawer = ""
	tt := settleTester(ui.NewTester(func() { a.Shell() }, 800, 600))
	a.bridgeMu.Lock()
	first := len(a.hoverKeys)
	a.bridgeMu.Unlock()
	if first == 0 {
		t.Fatal("首帧没登记任何悬停键，测试前提不成立")
	}
	for i := 0; i < 20; i++ {
		tt.Frame()
	}
	a.bridgeMu.Lock()
	after := len(a.hoverKeys)
	a.bridgeMu.Unlock()
	if after > first*2 {
		t.Errorf("每帧注册没有清掉：首帧 %d 个悬停键，20 帧后 %d 个（只应保持一帧的量）", first, after)
	}
}

// 视频窗的桥（VideoChrome.bridge）同样每帧清掉悬停 / 按下注册：无头测试走
// PerFrameBody(ch.View)，清的是按窗口的回退 App，View 必须补清自己的桥；
// 否则视频窗每帧泄漏几十个 ui.Element 键。
func TestVideoChromeBridgeClearsPerFrameKeys(t *testing.T) {
	pl := &videoStubPlayer{playing: true, ready: true, dur: time.Hour, pos: time.Minute, rate: 3}
	ch := &VideoChrome{Pl: pl, Theme: ThemeFor(PeriodAt(12))}
	tt := perFrameTester(ch.View, 960, 600)
	tt.Frame()
	ch.Bridge().bridgeMu.Lock()
	first := len(ch.Bridge().hoverKeys)
	ch.Bridge().bridgeMu.Unlock()
	if first == 0 {
		t.Fatal("首帧没登记任何悬停键，测试前提不成立")
	}
	for i := 0; i < 20; i++ {
		tt.Frame()
	}
	ch.Bridge().bridgeMu.Lock()
	after := len(ch.Bridge().hoverKeys)
	ch.Bridge().bridgeMu.Unlock()
	if after > first*2 {
		t.Errorf("视频窗每帧注册没有清掉：首帧 %d 个，20 帧后 %d 个", first, after)
	}
}

// TestPaintOnlyAnimationDoesNotRebuildShell 钉住「只更新绘制值的动画不重建
// 整棵视图」：LivePose / LiveOpacity 的中间帧是 paint-only 工作，1.0 的
// FrameBuildWork 不算它，逐帧重建桥必须让循环停下来（否则唱片旋转、弹窗
// 入场、播放列表滑动都会 60fps 重跑整个主窗）。
func TestPaintOnlyAnimationDoesNotRebuildShell(t *testing.T) {
	owner := NewApp(func() {})
	owner.Win = &mygo.Window{}
	var anim *ui.Animated
	builds := 0
	tt := ui.NewTester(func() {
		PerFrameBodyOwner(owner, func() {
			builds++
			if anim == nil {
				anim = ui.NewAnimatedDetached(0, ui.Animation{})
				anim.Animate(100, ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.Linear})
			}
			ui.Box().Style(ui.LivePose(ui.AnimatedPose{Rotate: anim}))
		})
	}, 100, 100)
	tt.Frame()
	first := builds
	if first == 0 || anim == nil {
		t.Fatal("首帧没有构建或创建动画")
	}
	start := anim.Peek()
	tt.Advance(60 * time.Millisecond)
	if anim.Peek() <= start {
		t.Fatalf("动画没有推进：%v -> %v", start, anim.Peek())
	}
	if builds != first {
		t.Errorf("paint-only 动画期间整棵视图被重建了：%d -> %d 次", first, builds)
	}
}

// TestAnimatePoseDoesNotRebuildShell 钉住姿势动画（按钮按压/悬停上浮）走
// style.Dynamic 跟随动画值：动画期间只重绘，不重建整棵视图。
func TestAnimatePoseDoesNotRebuildShell(t *testing.T) {
	owner := NewApp(func() {})
	owner.Win = &mygo.Window{}
	target := float32(1)
	builds := 0
	tt := ui.NewTester(func() {
		PerFrameBodyOwner(owner, func() {
			builds++
			b := ui.Box().Style(style.Width(10), style.Height(10))
			owner.animatePose(b, "test-pose", style.Transform{Scale: target}, ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.Linear})
		})
	}, 100, 100)
	tt.Frame()
	before := builds
	owner.contexts[0].Post(func() { target = 0.5 })
	tt.Frame()
	started := builds
	if started == before {
		t.Fatal("Post 之后没有重建")
	}
	owner.bridgeMu.Lock()
	var pose *ui.Animated
	for k, v := range owner.elPoses {
		if k.sub == "|scale" {
			pose = v
		}
	}
	owner.bridgeMu.Unlock()
	if pose == nil {
		t.Fatal("没有创建姿势动画值")
	}
	start := pose.Peek()
	tt.Advance(60 * time.Millisecond)
	if pose.Peek() >= start {
		t.Fatalf("姿势动画没有推进：%v -> %v", start, pose.Peek())
	}
	if builds != started {
		t.Errorf("姿势动画期间整棵视图被重建：%d -> %d 次", started, builds)
	}
}

// TestPointerMoveOnlyRebuildsOnHoverChange 钉住：普通指针移动（不按键、不跨
// 元素）不唤醒整窗重建；悬停进入/离开有 Go 侧样式的元素（hovered 信号翻转）
// 才重建一次。卡片内移动由光晕的 Draw+Effect 自己重绘。
func TestPointerMoveOnlyRebuildsOnHoverChange(t *testing.T) {
	owner := NewApp(func() {})
	owner.Win = &mygo.Window{}
	builds := 0
	tt := ui.NewTester(func() {
		PerFrameBodyOwner(owner, func() {
			builds++
			b := ui.Box().Style(style.Width(100), style.Height(100))
			owner.hovered(b, "test-hover")
		})
	}, 200, 200)
	tt.Frame()
	tt.MoveTo(ui.Point{X: 150, Y: 150})
	n := builds
	tt.MoveTo(ui.Point{X: 160, Y: 150})
	if builds != n {
		t.Fatalf("空白处移动指针重建了整窗：%d -> %d", n, builds)
	}
	tt.MoveTo(ui.Point{X: 50, Y: 50})
	if builds == n {
		t.Fatal("进入悬停元素后没有重建（hovered 样式不会更新）")
	}
	n = builds
	tt.MoveTo(ui.Point{X: 60, Y: 55})
	if builds != n {
		t.Fatalf("悬停元素内移动指针重建了整窗：%d -> %d", n, builds)
	}
}
