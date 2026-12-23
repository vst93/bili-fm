package view

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 播放进度心跳（引擎每 500ms 一次的 OnProgress）的组件化。
//
// 主窗 / 迷你窗里跟着这声心跳变的只有三样：两枚时间文本、进度条的填充与缓冲
// 比例（外加唱片的目标角）。它们改成「信号驱动 / 绘制期取值」：心跳只写
// a.Pos / a.Dur / a.Buffered 与这里的版本信号，框架按信号只重排那几段文字、
// 重绘进度条，不再整窗重建（实测一次心跳 2.4ms / 1.0MB / 2092 allocs → 一帧
// 纯绘制 0 alloc）。
//
// 仍需整窗重建的只有两类，由 App.ProgressTick 比较前后值 + ProgressNeedsRebuild
// 决定：播放态 / 忙态 / 时长本身变了，以及弹幕 / 章节 / 字幕抽屉正开着（它们
// 按播放位置高亮当前条目并自动跟随滚动）。
//
// 为什么是「版本信号」而不是把位置本身存进信号：位置 / 时长 / 缓冲的真值仍是
// App 的普通字段（十几处起播 / seek / 切集路径都在写），视图体里同步信号属于
// 在构建体里写信号（框架会报 owned write），而把每个写入点都改成写信号又漏不
// 起。版本信号只在心跳里加一，消费者订阅它、再读普通字段：语义完全一致，且
// 切集 / seek 后的整窗重建照旧读到最新值。
type progressLive struct {
	app  *App
	tick *ui.Signal[uint64]
}

func newProgressLive(a *App) *progressLive {
	return &progressLive{app: a, tick: ui.NewSignal(uint64(0))}
}

// ensureProgress 懒建进度信号（测试里会直接构造 &App{}）。
func (a *App) ensureProgress() *progressLive {
	if a.progress == nil {
		a.progress = newProgressLive(a)
	}
	return a.progress
}

// bump 推进一拍：订阅它的时间文本与进度条自己重绘。
func (p *progressLive) bump() { p.tick.Update(func(v uint64) uint64 { return v + 1 }) }

// watch 订阅版本信号：给 ui.Effect 用，心跳一来就请一次局部重绘。
func (p *progressLive) watch() { p.tick.Get() }

// UpdateLive 在界面线程跑 fn，但**不请求整窗重建**：fn 只写信号 / 普通字段，
// 由订阅它们的元素（时间文本、进度条、唱片）自己局部重绘。
//
// 与 Update 的区别是那一声 Post 会推进 WakeEpoch，逐帧重建桥据此判定「有外部
// 变化」→ 重建整棵树（实测一次 2.0ms / 1.0MB / 2103 allocs）。心跳是每 500ms
// 一次的常态，不能走那条路。
func (a *App) UpdateLive(fn func()) {
	if a.Win == nil {
		fn()
		return
	}
	mygo.RunOnMain(fn)
}

// ProgressTick 在主线程应用一次进度心跳：fn 改完状态后，只有视图体真正依赖
// 的东西变了（播放态 / 忙态 / 时长 / 正在按进度高亮的抽屉）才整窗重建；否则
// 只推进版本信号（时间文本与进度条局部重绘），并把唱片的目标角往前推一步。
func (a *App) ProgressTick(fn func()) {
	playing, busy, dur, waiting := a.Playing, a.playerBusy(), a.Dur, a.Waiting
	fn()
	if a.Playing != playing || a.playerBusy() != busy || a.Dur != dur || a.Waiting != waiting ||
		a.ProgressNeedsRebuild() {
		a.Update(func() {})
		return
	}
	a.PublishProgress()
}

// watchProgressForDisc 让唱片在心跳不再重建整窗之后仍按挂钟匀速转：进度版本
// 信号一变就把目标角往前推一步。在 Shell 里注册一次（视图构建体之外），
// Watch 的 apply 跑在窗口上下文里（reduceMotion / Animated 都要它）。
func (a *App) watchProgressForDisc() {
	p := a.ensureProgress()
	ui.Watch(func() uint64 { return p.tick.Get() }, func(_, _ uint64) {
		if a.discRot != nil {
			a.stepDisc(ui.Current().Now())
		}
	})
}

// PublishProgress 推进一拍进度（不判断要不要整窗重建）：给「位置已经由调用方
// 写好、只需要重绘进度条」的路径用（拖动中 / 视频时间回传）。
func (a *App) PublishProgress() { a.ensureProgress().bump() }

// ProgressNeedsRebuild 报告这一拍进度变化是否仍要整窗重建：弹幕 / 章节 /
// 字幕抽屉按播放位置高亮当前条目（弹幕与字幕还带自动跟随滚动）。
func (a *App) ProgressNeedsRebuild() bool {
	if a.Drawer != DrawerDanmaku {
		return false
	}
	switch a.DanmakuTab {
	case TabDanmaku, TabChapters, TabSubtitle:
		return true
	}
	return false
}

// stepDisc 把唱片的目标角往前推一步（原先只在整窗重建时顺手做），返回这一
// 步的目标角。心跳不再重建整窗之后，ProgressTick 每 500ms 调它一次，唱片照旧
// 按挂钟匀速转。
func (a *App) stepDisc(now time.Time) float32 {
	reduce := reduceMotion()
	if reduce {
		a.resetDisc(now)
	} else {
		a.advanceDisc(now)
	}
	angle := discTargetAngle(reduce, a.Playing && a.playerBusy() == PlayerIdle, a.discAngle)
	if a.discRot == nil {
		a.discRot = ui.NewAnimatedDetached(angle, ui.Animation{Duration: discSpinStep, Ease: ui.Linear})
	}
	if a.discRot.Target() != angle {
		if reduce {
			a.discRot.Jump(angle)
		} else {
			a.discRot.Animate(angle, ui.Animation{Duration: discSpinStep, Ease: ui.Linear})
		}
	}
	return angle
}

// playerTimeTextLive 是 playerTimeText 的信号驱动版：文案由 sec 给出（先订阅
// 进度版本信号、再读普通字段），信号变化只重排文字、不重建整窗。字号 / 字重 /
// 颜色 / 行盒与静态版逐值一致。
func playerTimeTextLive(t Theme, sec func() float64, size, width float32) ui.Element {
	return numericTextLive(func() string { return fmtTime(sec()) }).Style(style.FontSize(size), style.FontWeight(playerTimeWeight), style.TextColor(playerTimeInk(t)), style.Width(width), style.Shrink(0), style.LineHeight(18/size), style.TextAlign(style.Center), style.Align(style.Center), style.Justify(style.Center))
}

// liveFrac 是进度条的填充比例（绘制期读普通字段，不订阅）。
func (p *progressLive) liveFrac() float32 {
	a := p.app
	if a == nil || a.Dur <= 0 {
		return 0
	}
	return float32(clampF(a.shownPos()/a.Dur, 0, 1))
}

// liveBuffered 是缓冲段比例（绘制期读普通字段，不订阅）。
func (p *progressLive) liveBuffered() float32 {
	a := p.app
	if a == nil {
		return 0
	}
	return bufferedFrac(a.Buffered, a.Dur)
}

// timeLive 返回一个读「当前显示位置」的取值函数：先订阅进度版本信号（心跳来
// 了会重排文字），再读 App 的普通字段。
func (p *progressLive) timeLive() func() float64 {
	a := p.app
	return func() float64 {
		p.tick.Get()
		return a.shownPos()
	}
}

// durLive 同上，读总时长。
func (p *progressLive) durLive() func() float64 {
	a := p.app
	return func() float64 {
		p.tick.Get()
		return a.Dur
	}
}
