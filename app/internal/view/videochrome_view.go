package view

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------------------------------------------------------------- 视图

// videoChromeLayout 是一帧的排布结论（纯函数，测试直接钉）。
//
// 收纳顺序按用户要求：窄了先收起**滑块**（音量条搬进共享弹层，键始终在），
// 再收起**文字时间**（先总时长、后当前时间），中间按宽度收掉次要的设置键。
// 任何一档都不允许控件溢出窗口或被裁切。
type videoChromeLayout struct {
	// TwoRows 表示进度条独占一行（窄窗）。
	TwoRows bool
	// TimePos / TimeDur 是两枚时间标签是否显示。
	TimePos bool
	TimeDur bool
	// Next / Sponsor 是次要键是否显示。均衡键不在视频窗的控件集合里
	// （视频的声音不经过本仓库的 DSP 管线，见 playerSettingsItems）。
	Next    bool
	Sponsor bool
}

func videoChromeLayoutFor(w float32) videoChromeLayout {
	lo := videoChromeLayout{
		TimePos: w >= videoChromeTimePos,
		TimeDur: w >= videoChromeTimeDur,
		Next:    w >= videoChromeKeysNarrow,
		Sponsor: w >= videoChromeKeysNarrow,
		TwoRows: w < videoChromeTwoRows,
	}
	// 两行布局里进度条独占一行，当前时间到 400 才收起；一行布局在
	// 520..560 之间时时间列已收，进度条拿到全部余量。
	return lo
}

// View 画出整个视频窗：画面铺满，标题栏与控件条浮在画面上，按自动隐藏的
// 状态淡入淡出，全屏切换时压一层黑幕做过渡。
func (v *VideoChrome) View() {
	bridge := v.Bridge()
	bridgeApp = bridge
	if frameAppActive != bridge {
		// 无头测试直接跑 View（PerFrameBody 清的是按窗口的回退 App）：这里
		// 补清这个窗口自己的桥，否则悬停 / 按下注册每帧堆积。
		bridge.beginFrame()
	}
	c := ui.Current()
	now := c.Now()
	v.init(now)
	// 忙态先算：控件条的 holdChrome、播放键的圆环、以及回传主窗的
	// VideoBusy 都用这一份（迟滞在 videoBusyState 里，见上面的说明）。
	v.busy.shown = v.busy.observe(now, v.rawPlayerBusy(), v.Pl.Playing())
	// 先问隐藏状态（框架靠视图第一次问它来决定隐藏/重现时各给一帧构建）。
	// 隐藏时**不能**整棵早退：Content 就是生产路径里的 ui.Video，框架要靠
	// 它每帧 advance 去轮询 State、更新 Ready/Buffering，并保留框架自己的
	// 媒体推进 / hold（遮挡暂停）处理。这里只保证这些处理照常发生，**不**
	// 承诺隐藏后 muted 视频会继续播——框架会故意 hold 被遮挡的 muted 视频。
	// 所以隐藏分支只保留 Content，跳过控件条 / 忙态圆环 / 弹幕 / 点击层。
	// TODO(mygo 1.0): c.WindowHidden() returns a ui.Reader[bool] in 1.0: read it with Get in a binding to follow it
	hidden := c.WindowHidden().Peek()
	t := v.Theme
	c.SetTheme(t.uiTheme())

	root := c.Root()
	root.Style(style.Background(style.Hex("#000000")))
	// 指针位置每帧经 ui.Pointer() 读（见下）；这里只负责在指针移动时把
	// 本窗的逐帧重建唤醒（控件条浮出 / 自动隐藏重新计时）。不再用
	// root.OnHover 维护「指针在窗内」信号：视图每帧重建退休悬停节点时，
	// 引擎在按下期间会先送一次 hover(false)（按下 != 0 时 rehover 不重找
	// 悬停），ptrOver 会被错翻成 false，控件条随即当成「指针离开窗口」淡出
	// —— 点音量 / 倍速时上下栏闪一下就是这条。ui.Pointer() 的 pointerIn
	// 只看平台进入 / 离开，与悬停链重建无关。
	root.OnPointerMove(func(_, _ float32) {
		v.initBridge().requestRebuild()
	})

	// 广告跳过是共享设置：主窗开着它时，视频窗也按同一份分段真的跳过。
	// 只在播放中判（暂停在恰饭段上不应该自己跳走）。
	if v.Pl.Playing() {
		v.skipSponsor(now)
	}

	// 全屏状态以窗口为准（用户也可能用系统手势 / F11 进出）。
	v.fs.observe(now, v.Win)
	full := v.fs.full
	// 全屏进出后重新下发置顶：Windows 的全屏会重设窗口 style、macOS 的
	// 独立全屏 Space 会重建窗口层级、GTK 的 keep-above hint 在 state 事件
	// 之后可能被清掉 —— 只靠进全屏前那一次调用，退出全屏后就不一定还是
	// 置顶。这里按**当前**状态再下发一次，置顶既不因进全屏被取消，也不因
	// 出全屏被丢掉。
	if full != v.pinFull {
		v.pinFull = full
		v.applyPin()
	}

	// 画面。Content 为 nil 时留一块黑底（无头测试与「播放器还没起来」）。
	// 隐藏时也照常建它：见上面的说明，引擎的推进不能停。
	if !v.ChromeOnly {
		v.PlaceVideo()
	}
	if hidden {
		return
	}

	sz := c.Size().Peek()
	ptr, in := ui.Pointer()
	px, py := ptr.X, ptr.Y
	// 指针在窗内：平台的进入 / 离开位（pointerIn）加上窗口边界检查。
	// Tester 与部分平台把「指针移到窗外」只报成一次越界坐标（不补
	// PointerLeave），所以越界坐标同样算离开。不能拿悬停链当判据：按下
	// 期间每帧重建会让悬停链短暂清空，反而误判成离开。
	over := in && px >= 0 && py >= 0 && px < sz.Width && py < sz.Height
	// 指针是不是落在两条栏（或它们弹出的弹层）的矩形里，**按几何算**，
	// 不看命中测试。原因是一个正反馈环：alpha 一降 → 栏被 IgnoreInput →
	// Hovered 变假 → 不再 hold → alpha 继续降 → 冲到 0（按钮与滑块全部
	// 收不到输入，拖不动），随后指针事件又把 alpha 拉满 —— 看到的正是
	// 「整个 UI 闪 + 控件失效」。几何判定与 alpha 无关，环就断了。
	inChrome := over && v.pointerInChrome(px, py, sz.Width, sz.Height)
	frame := v.idle.observe(now, px, py, over, v.holdChrome(full) || inChrome)
	alpha := frame.Alpha
	// 上一帧的悬停结论已经用掉，这一帧的两条栏重新读。
	v.barHover = inChrome

	// 弹幕覆盖层画在画面上、控件条之下。它自己 IgnoreInput，点击照常穿到
	// 下面那块「视频画面」上。
	// 弹幕数量每帧都可能变。把它们放在独立父节点下，避免后面的控件
	// 按兄弟序号换身份，丢掉悬停 / 按压 / 滑块的指针捕获（倍速时更频繁）。
	ui.Box().Key("video-danmaku").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Bottom(0)).
		PassThrough(true).Children(func() { v.danmaku() })

	// 画面上的单击 / 双击。它铺满整窗、在控件条之下：控件条可见时点键不会
	// 落到这里，控件条收起时（IgnoreInput）点击正好穿到画面上。
	pic := ui.Box().Key("video-picture").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Bottom(0)).Label("视频画面")
	pic.OnPointer(func(ev ui.PointerEvent) {
		// 1.0 的双击在**按下**那一帧报（Clicks>=2），松开那一帧是 quietClick
		// （Clicks=1）：双击只认按下，单击只认松开，否则双击会被当成两次单击。
		if ev.Kind == ui.PointerPress {
			if ev.Clicks >= 2 {
				v.clicks.double()
				v.toggleFullScreen(now)
			}
			return
		}
		if ev.Kind != ui.PointerRelease || ev.Clicks < 1 {
			return
		}
		v.clicks.single(now)
	})
	if v.clicks.due(now) {
		// 点画面也是一次交互：控件条浮出并重新计时（和按空格同一条路）。
		v.idle.touch(now)
		v.togglePlay()
	}

	// 顶栏返回这一帧的齿轮键：设置面板的弹出位置由它定（框架按它摆平，
	// 放不下时左右挪进窗口）。
	// 完全隐藏后不再为每一帧视频构建按钮、进度条、热力和弹层。
	// 媒体推进、弹幕、画面点击、快捷键与自动唤醒仍照常运行。
	if alpha > 0 {
		v.titleBar(t, alpha, full)
		v.controlBar(t, alpha, full)
		v.settingsPanel(t, v.gearAnchor)
		v.qualityPanel(t)
	}

	// 全屏进出的黑幕（画在控件条之上，连它们一起过渡）。
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if f := v.fs.fade(now); f > 0 {
		// TODO(mygo 1.0): .Opacity(f) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Bottom(0), style.Background(style.Hex("#000000")), style.Opacity(f)).IgnoreInput(true)
	}

	v.bindKeys(full)

	if frame.Animating || v.fs.fading(now) {
		bridge.framePending = true
	}
	if v.clicks.pending {
		bridge.framePending = true
	}
	// 播放中控件条可见时进度 / 时间按 250ms 一拍唤醒重建（播放器位置本身
	// 就按 250ms 量化，逐帧重建只为采样同一个值）。控件条收起后不再为播放
	// 进度唤醒，输入会唤醒。
	progressWake := time.Duration(0)
	if v.Pl.Playing() && alpha > 0 {
		progressWake = videoProgressTick
	}
	if v.seek.busy || v.seek.wasHeld || v.fs.inFlight {
		bridge.framePending = true
	}
	// 弹幕在播放时是连续运动：播放本身每帧有新画面会带着重建，这里再兜一层。
	if v.Danmaku && v.DanmakuOverlay != nil && v.DanmakuOverlay.HasItems() && v.Pl.Playing() {
		bridge.framePending = true
	}
	// 按最早期限排一次唤醒（静置淡出 / 缓冲迟滞）。真实窗口静止时每帧重建
	// 循环会停（OnFrameIdle），靠这个定时器把它叫回来；无头测试没有真窗口
	// （bridge.Win == nil），照旧逐帧手动驱动。
	wake := frame.Wake
	if frame.Alpha == 0 && wake == videoChromeSample {
		wake = 0 // 收起后由输入事件唤醒，不做 33ms 空转采样
	}
	if frame.Animating {
		wake = 0 // 过渡中靠 framePending 逐帧走完
	}
	if progressWake > 0 && (wake == 0 || progressWake < wake) {
		wake = progressWake
	}
	if b := v.busy.wake(now); b > 0 && (wake == 0 || b < wake) {
		wake = b
	}
	if bridge.Win != nil {
		if wake > 0 {
			deadline := now.Add(wake)
			if v.wakeTimer == nil || !deadline.Equal(v.wakeDeadline) {
				if v.wakeTimer != nil {
					v.wakeTimer()
				}
				v.wakeDeadline = deadline
				bb := bridge
				v.wakeTimer = c.After(wake, func() { bb.Update(func() {}) })
			}
		} else if v.wakeTimer != nil {
			v.wakeTimer()
			v.wakeTimer = nil
			v.wakeDeadline = time.Time{}
		}
	}
}

// PlaceVideo 画出画面层（Content 或黑底）。生产路径里由 nativeWindow 在
// 每帧重建之外调用一次；无头测试直接走 View 的默认路径。
func (v *VideoChrome) PlaceVideo() {
	if v.Content != nil {
		v.Content()
		return
	}
	ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Hex("#000000"))).PassThrough(true)
}

// UseBridgeContext 把这个窗口的迁移桥设为当前视图的桥上下文（在每帧重建
// 之外调用一次；OnFrame 的按住检测要读同一份桥）。
func (v *VideoChrome) UseBridgeContext() {
	bridgeApp = v.initBridge()
}

// initBridge 返回这个窗口自己的迁移桥，并把它设为当前视图的桥上下文。
func (v *VideoChrome) initBridge() *App {
	if v.bridge == nil {
		v.bridge = &App{}
	}
	return v.bridge
}

// Bridge 返回这个窗口自己的迁移桥（生产路径把它交给 PerFrameBodyOwner，
// 让停帧判断与每帧清理作用在同一个 App 上）。
func (v *VideoChrome) Bridge() *App { return v.initBridge() }

// init 补齐零值：主题按当前时段取，倍速落在合法档位上，播放器缺失时换成
// 一个空实现（无头测试只画布局，不碰媒体框架）。
func (v *VideoChrome) init(now time.Time) {
	if v.bridge == nil {
		v.bridge = &App{}
	}
	if v.inited {
		return
	}
	v.inited = true
	if v.Theme.Mode == "" && v.Theme.Ink.A == 0 {
		v.Theme = ThemeAt(now)
	}
	if v.Pl == nil {
		v.Pl = nopVideoPlayer{}
	}
	set := v.settings()
	set.Ensure()
	// 共享设置一变就落到这个窗口的播放器上：主窗改音量 / 倍速，下一帧
	// 视频窗就是新值；视频窗自己改，也是同一条路。
	// 音量均衡（SettingEQ）**不**在这里下发：原生视频的音频由系统媒体
	// 框架直接解码输出，ui/video 的导出面没有任何 PCM 钩子，下发了也没有
	// 东西可落（视频窗也因此没有均衡键与设置项，见 playerSettingsItems）。
	// SettingSponsor 同理由跳过逻辑直接读共享值（View → skipSponsor →
	// 播放器 Seek），不需要监听。
	v.detachSettings = set.OnChange(func(k PlayerSettingKind) {
		switch k {
		case SettingVolume:
			if v.Pl != nil {
				v.Pl.SetVolume(set.Volume)
				v.Pl.SetMuted(set.Muted)
			}
		case SettingSpeed:
			if v.Pl != nil {
				v.Pl.SetRate(set.Speed)
			}
		}
		// 设置是主窗和视频窗共享的：主窗改倍速 / 音量时视频窗的每帧循环
		// 可能停在空闲（控件条收着时没有进度唤醒），不唤醒就不会跑
		// n.view() 里的 prepareFastPlayback —— 3 倍速仍留在 HLS 源上做
		// 时间轴压缩，画面就变成幻灯片（用户 2026-12 报）。Update 走
		// Context.Post，推 WakeEpoch 把停住的逐帧重建循环叫回来。
		v.initBridge().Update(func() {})
	})
	// 每帧把共享设置下发给播放器：监听器只覆盖「设置变了」的路径，主窗
	// 直接按帧同步的写法不经过监听器，靠监听会漏（见 TestPlayerSettingsSharedTwoWay）。
	if v.Pl != nil {
		v.Pl.SetVolume(set.Volume)
		v.Pl.SetMuted(set.Muted)
		v.Pl.SetRate(set.Speed)
	}
	// 置顶：开窗就按当前状态下发一次（用户上次把视频窗置顶了，这次打开
	// 仍是置顶）。pinFull 与这一帧的全屏值对齐，免得第一帧重复下发。
	v.applyPin()
	v.pinFull = v.fs.full
}

// settings 返回共享设置；没有注入时建一份本窗口自己的（无头测试 / 独立
// 使用）。生产路径由 internal/video 注入主窗的 &App.PlayerSettings。
func (v *VideoChrome) settings() *PlayerSettings {
	if v.Set == nil {
		v.Set = &PlayerSettings{}
		v.Set.Ensure()
	}
	return v.Set
}

// Detach 注销共享设置监听。关窗时由 internal/video 调用：不注销的话，
// 每开一次视频窗就多挂一个闭包，还会往已经关掉的播放器上下发设置。
func (v *VideoChrome) Detach() {
	if v.detachSettings != nil {
		v.detachSettings()
		v.detachSettings = nil
	}
	if v.wakeTimer != nil {
		v.wakeTimer()
		v.wakeTimer = nil
	}
}

// nopVideoPlayer 是「还没有播放器」时的空实现：视图、快捷键与布局照常
// 工作，只是什么都不播。
type nopVideoPlayer struct{}

func (nopVideoPlayer) Play()                   {}
func (nopVideoPlayer) Pause()                  {}
func (nopVideoPlayer) Playing() bool           { return false }
func (nopVideoPlayer) Ended() bool             { return false }
func (nopVideoPlayer) Ready() bool             { return false }
func (nopVideoPlayer) Buffering() bool         { return false }
func (nopVideoPlayer) Duration() time.Duration { return 0 }
func (nopVideoPlayer) Position() time.Duration { return 0 }
func (nopVideoPlayer) Seek(time.Duration)      {}
func (nopVideoPlayer) SetRate(float64)         {}
func (nopVideoPlayer) SetVolume(float64)       {}
func (nopVideoPlayer) SetMuted(bool)           {}

// holdChrome 是「不许淡出」的条件。用户 2026-11 要求的四条硬条件都在这里，
// 加上两条过渡态：
//
//	暂停 / 播完 / 缓冲中  用户在看状态（暂停就藏等于把进度藏了）
//	指针停在控件条上      barHover（两条栏及其内嵌弹层）
//	正在拖进度条          seek.wasHeld（松手后指针还在栏上，自然接 barHover）
//	设置面板 / 弹层开着   showSettings / showVolume / showSpeed
//
// 忙态用的是**迟滞后**的 v.busy（见 videoBusyState）：缓冲位一两帧的抖动
// 不能把控件条反复淡入淡出。
//
// 再加全屏切换还没落定（fs.inFlight）：那一下尺寸在变，藏了就像闪一下。
// hold 为真时静止计时不走，控件条一直亮着；hold 一解除，若已经静止超过 2.5s
// 就立即淡出（touch 会重新计时，不会误伤）。
func (v *VideoChrome) holdChrome(full bool) bool {
	switch {
	case v.Pl == nil:
		return true
	case !v.Pl.Playing(), v.playerBusy() != PlayerIdle, v.seek.wasHeld, v.barHover,
		v.showVolume, v.showSpeed, v.showSettings, v.showQuality, v.fs.inFlight:
		return true
	}
	return false
}

// titleBar 是顶部那条：标题（单行省略）+ 拖动区 + 五颗键。
//
// 五颗键从左到右：**置顶 / 弹幕 / 设置 / 最小化 / 退出视频播放**。置顶是
// 窗口动作，排在整排最前面（用户要求），图标、键尺寸与激活态材质都用主窗
// 迷你模式那颗固定键的同一份（见 pinKey）；弹幕是这一集最常用的开关（原版
// 浮层里它在底部浏览器控件条上，原生版没有浏览器兜底，移到顶栏与标题同一行）；
// 设置（齿轮）弹出视频窗自己的设置面板（videosettings.go）；最小化与退出
// 视频播放是窗口动作，位置与主窗的窗控键对齐。
//
// 设置键放**顶栏**而不是控件条：控件条已经是「跟这一集播放相关」的一排
// （播放键 / 进度 / 时间 / 音量 / 倍速 / 均衡 / 跳过 / 全屏），320 宽时已经
// 收到两行；设置是窗口级的（与置顶 / 最小化同一类），且它打开的面板要在
// 控件条收起时也能操作 —— 放控件条右侧会把本来最满的那一行再挤掉一档。
//
// 全屏时只收掉最小化（全屏窗口没有「最小化」这回事，系统也不给），弹幕、
// 设置与退出视频播放仍在 —— 全屏里除了 Esc，还需要一条纯指针的出路。
//
// 返回值是这一帧的齿轮键（设置面板的锚点）。
func (v *VideoChrome) titleBar(t Theme, alpha float32, full bool) {
	bar := ui.Row().Key("video-title-bar").Style(style.Position(style.Absolute), style.Left(videoInset), style.Right(videoInset), style.Top(videoInset), style.Height(videoChromeTitleH), style.Padding(0, videoPadX), style.Radius(videoChromeRadius), style.Align(style.Center), style.Gap(videoGap)).DragWindow()
	// 顶栏的 hairline 在**下沿**（对着画面的那条边）：一条 1px 低对比线，
	// 不靠更厚的玻璃建立层次。
	bar = t.videoTitleBar(bar)
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	bar.Style(ui.LiveOpacity(alpha))
	if alpha <= 0.01 {
		bar.IgnoreInput(true)
	}
	bar.Children(func() {
		// TODO(mygo 1.0): .TextColor(t.Ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(v.Title).Style(style.FontSize(videoFontTitle), style.FontWeight(style.Weight(videoTitleWeight)), style.TextColor(t.Ink), style.Grow(1), style.SingleLine(true), style.Ellipsis("…"))
		// 置顶排第一（最左）：它是窗口级动作，与主窗迷你模式的固定键同源。
		v.pinKey(t)
		// 弹幕：与设置面板里的「弹幕总开关」是同一个事实源（主窗落盘后
		// 同步回来）。主窗菜单与 macOS 菜单里的入口本轮已按用户要求移除。
		v.danmakuKey(t)
		// 清晰度：单独的快捷切换按钮（显示当前档位，点开下拉菜单）；只在
		// 有实际可选档位时出现（见 videoquality.go）。
		v.qualityKey(t)
		// 设置：弹出视频窗内置设置面板（同一族：30×30、齿轮、同一套悬停态）。
		v.gearAnchor = v.settingsGearKey(t)
		if !full {
			videoKeyTitle(t, "video-min", "最小化", "最小化", iconMinus, false).OnClick(func() {
				v.minimize()
			})
		}
		// 退出视频播放：关窗回主窗，**不是**退出应用（见 OnClose 的注释）。
		videoKeyTitle(t, "video-exit", "退出视频播放", "退出视频播放", iconClose, false).OnClick(func() {
			v.close()
		})
	})
	// 键盘焦点也算「在这条栏上」；指针位置已由 pointerInChrome 的几何判定
	// 计入（不再用 Hovered：那条路依赖 alpha，会与淡出互相拽着抖）。
	v.watchBarFocus(bar)
}

// watchBarFocus 记「键盘焦点在栏上」：焦点恢复要等重建后的元素接回焦点
// （帧末），构建体里直接读 bar.FocusWithin() 只能读到上一帧的空链，所以
// 用 Watch 订阅这条栏的焦点信号，接回后把 barHover 置真，下一帧的
// holdChrome 才不会把带键盘焦点的控件条淡出。
func (v *VideoChrome) watchBarFocus(bar ui.Element) {
	v.barHover = v.barHover || bar.FocusWithin()
	ui.Watch(func() bool { return bar.FocusWithin() }, func(on, _ bool) {
		if on {
			v.barHover = true
		}
	})
}

// settingsGearKey 是顶栏的「设置」键（齿轮）：与置顶 / 弹幕 / 最小化 /
// 退出视频播放**同一个** videoKeyTitle（30×30、圆角 6、图标 16、同一条
// 140ms 悬停过渡、按下 0.94、同一个四态材质）。图标与桌面字幕窗的设置键
// 同一个字形：「设置」在这个应用里只有一个图标。
//
// 它是 disclosure（会弹出一块面板），读屏需要听到展开 / 收起，所以
// RoleDisclosure + Expanded。
func (v *VideoChrome) settingsGearKey(t Theme) ui.Element {
	c := ui.Current()
	b := videoKeyTitle(t, "video-settings", "视频设置", "视频设置",
		iconLyricsGear, v.showSettings)
	b.Role(ui.RoleDisclosure).Expanded(v.showSettings)
	// TODO(mygo 1.0): this handler changes v.showSettings, v.showSpeed, v.showVolume, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		v.showSettings = !v.showSettings
		// 两个控件条弹层与设置面板 / 清晰度菜单是同一类东西：同一时刻只开一个。
		if v.showSettings {
			v.showSpeed, v.showVolume, v.showQuality = false, false, false
		}
		v.idle.touch(c.Now())
	})
	return b
}

// controlBar 是底部那条：与主窗播放栏**同一份控件代码**（playerbar_shared.go
// 的 playerTransportItems / playerTimelineItems / playerSettingsItems），
// 绑定目标是这个窗口的播放器（videoPlayerBind）。
//
// 没有关闭键：关闭只在顶栏有一颗（用户报的「上下各有一个关闭按钮」）。
// 也没有弹幕键：它已按用户要求移进顶栏那四颗里，同一个开关不做两处入口。
//
// 宽度不够时按 videoChromeLayout 渐进收纳：先收总时长、再收次要键、最后收
// 当前时间；520 以下进度条独占一行。**不收音量条** —— 它本来就不在栏里
// （音量在任何宽度都是同一颗键 + 同一个弹层）。
func (v *VideoChrome) controlBar(t Theme, alpha float32, full bool) {
	c := ui.Current()
	w := c.Size().Get().Width
	lo := videoChromeLayoutFor(w)
	var bar ui.Element
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if lo.TwoRows {
		bar = ui.Column().Key("video-control-bar").Style(style.Position(style.Absolute), style.Left(videoInset), style.Right(videoInset), style.Bottom(videoInset), style.Height(videoChromeBarTwoH), style.Padding(videoRowGap, videoPadX), style.Radius(videoChromeRadius), style.Gap(videoRowGap))
	} else {
		bar = ui.Row().Key("video-control-bar").Style(style.Position(style.Absolute), style.Left(videoInset), style.Right(videoInset), style.Bottom(videoInset), style.Height(videoChromeBarH), style.Padding(0, videoPadX), style.Radius(videoChromeRadius), style.Align(style.Center), style.Gap(videoGap))
	}
	// 控件条的 hairline 在**上沿**（对着画面的那条边）。
	bar = t.videoControlBar(bar)
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	bar.Style(ui.LiveOpacity(alpha))
	if alpha <= 0.01 {
		bar.IgnoreInput(true)
	}

	b := v.videoPlayerBind(t, lo, full)
	// 弹幕热力：数据与主窗同一份（同一个 cid 缓存），绘制与主窗同一个
	// painter。Draw 在栏底色之后、所有子元素之前 —— 热力是一条贴底的
	// 背景带，落在进度条轨道那一段宽度里（见 playerHeatPainter）。
	if heat := playerHeatPainter(b.Heat); heat != nil {
		bar.Draw(heat)
	}
	var volumeSlot, speedSlot ui.Element
	bar.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if lo.TwoRows {
			ui.Row().Style(style.Width(style.Fill), style.Height(timelineH), style.Align(style.Center), style.Gap(videoGap)).Children(func() {
				playerTimelineItems(b)
			})
			ui.Row().Style(style.Width(style.Fill), style.Height(playerBarKeyMetrics.Play), style.Align(style.Center), style.Gap(videoGap)).Children(func() {
				playerTransportItems(b)
				playerSettingsItems(b, &volumeSlot, &speedSlot)
				ui.Box().Style(style.Grow(1))
			})
		} else {
			ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.Align(style.Center), style.Gap(videoGap)).Children(func() {
				playerTransportItems(b)
				playerTimelineItems(b)
				playerSettingsItems(b, &volumeSlot, &speedSlot)
			})
		}
		// 弹层与主窗同一份实现：倍速用 4 列网格（视频窗窄，7 个档位一行
		// 放不下），音量是 184×42 的横条。
		if v.showSpeed {
			playerSpeedPopover(t, b.Set, &v.showSpeed, speedSlot, 4, !b.ShowSpeed)
		}
		if v.showVolume {
			justOpened := !v.volPopoverOpen
			v.volPopoverOpen = true
			playerVolumePopover(t, b.Set, &v.showVolume, volumeSlot, &v.wasVolHeld,
				justOpened, func() { b.Set.PersistVolume() })
		} else {
			v.volPopoverOpen = false
		}
	})
	// 键盘焦点也算「在这条栏上」；指针位置已由 pointerInChrome 的几何判定
	// 计入（不再用 Hovered：那条路依赖 alpha，会与淡出互相拽着抖）。
	v.watchBarFocus(bar)
}

// videoPlayerBind 把视频窗的控件条绑到视频播放器：播放/暂停、进度、时间
// 各走各的；设置类键读写共享的 PlayerSettings。
//
// 绑定目标只贡献**值**：键的尺寸 / 材质 / 图标 / 弹层 / 拖动全部来自
// playerbar_shared.go（与主窗同一份）。这里多传的只有两样：OnPanel（这条栏
// 压在视频窗的 Panel 上，图标不再叠玻璃那层白压印）与 FullScreen（主窗没有
// 的那一颗全屏键）。热力条传的是主窗同一个 cid 缓存里的数据。
func (v *VideoChrome) videoPlayerBind(t Theme, lo videoChromeLayout, full bool) PlayerBarBind {
	c := ui.Current()
	set := v.settings()
	dur := v.Pl.Duration().Seconds()
	pos := v.Pl.Position().Seconds()
	shown := pos
	if v.seek.wasHeld || v.seek.busy {
		// 与主窗 App.shownPos 同一条：操作中 / seek 未落地时显示滑块的值。
		shown = v.seek.value
	}
	colors := videoRangeColors(t)
	return PlayerBarBind{
		Theme:   t,
		Set:     set,
		Playing: v.Pl.Playing(),
		Busy:    v.playerBusy(),
		OnPlay: func() {
			// 控件条上的播放键也算交互（暂停 → 播放时不让栏当场淡出）。
			v.idle.touch(c.Now())
			v.togglePlay()
		},
		HasSrc:     true,
		Pos:        shown,
		Dur:        dur,
		SeekValue:  &v.seek.value,
		OnFrame:    v.seekFrame(dur),
		OnSeek:     v.seekTo,
		Segments:   v.SponsorSegments,
		NextTip:    "视频窗没有换集：回主窗用播放列表",
		CanNext:    false,
		ShowVolume: v.showVolume,
		ShowSpeed:  v.showSpeed,
		OnVolumeKey: func() {
			v.showVolume = !v.showVolume
			v.showSpeed = false
			v.showQuality = false
			v.idle.touch(c.Now())
		},
		OnSpeedKey: func() {
			v.showSpeed = !v.showSpeed
			v.showVolume = false
			v.showQuality = false
			v.idle.touch(c.Now())
		},
		ShowPos:  lo.TimePos,
		ShowDur:  lo.TimeDur,
		ShowNext: lo.Next,
		// ShowEQ 不传（false）：原生视频的 PCM 在系统媒体框架内部就送去
		// 声卡，本仓库的均衡器拿不到那路采样 —— 视频窗不出现均衡键，也
		// 不在设置面板里留一个不生效的配置项（用户 2026-11 的裁决）。
		ShowSponsor: lo.Sponsor,
		// 压在视频窗的 Panel 上（不是播放栏那层玻璃）：图标只画一层。
		OnPanel: true,
		// 全屏键：控件条比主窗多出来的唯一一颗键。
		FullScreen: &PlayerFullScreenBind{
			Full:     full,
			OnToggle: func() { v.toggleFullScreen(c.Now()) },
		},
		// 弹幕热力：同一份数据（App.DanmakuHeat，同一个 cid 缓存）、同一个
		// painter；几何从这条进度条的句柄量（轨道矩形，不是整条栏）。
		Heat: &PlayerHeatBind{
			On:      v.HeatOn,
			Points:  v.DanmakuHeat,
			Dur:     dur,
			Dark:    t.Dark,
			Track:   &v.progressHandle,
			Painted: &v.heatTrack,
			Version: v.HeatVersion,
			Seen:    &v.heatPainted,
		},
		// 进度条句柄：热力与拖动都要它（主窗同一个字段）。
		TimelineHandle: &v.progressHandle,
		// 面板上那对「轨道描边 / 底色」用墨色低透明度，否则白上白看不见
		// （主窗那对是给半透明玻璃的）。绘制代码仍是同一份。
		TimelineColors: &colors,
		TimelineSkinFor: func(hovered bool) rangeSkin {
			return videoRangeSkin(t, hovered)
		},
		Bubble: &v.bubble,
	}
}

// seekFrame 是视频窗进度条的状态机 —— 与主窗**同一份** progressPlan，
// 包括同一个 seekSettle 与同一组输入（held / changed / cancel / busy / pos）：
//
//	拖动中      一次 seek 都不发，滑块只跟手（长视频的精确 seek 很贵，
//	            逐位移下发会把绘制线程堵死 —— 用户报的「长视频拖不动」）
//	松手        当帧提交一次，落点就是滑块停的值（与主窗一样，没有确认窗口、
//	            也没有「挪得太少就不算拖动」这种私有规则）
//	没在拖动    跟随播放位置；seek 还没落地时停在目标值，别被旧位置拽回；
//	            落地（或超时）后再等 seekSettle 才恢复跟随
//
// 唯一的差别是 busy 的来源：音频引擎的 seek 有完成回调，视频的 seek 没有，
// 所以用视频进度条自己的 observe 判定「位置追上了」。语义与主窗
// c.runSeek 的 done 回调一致。
func (v *VideoChrome) seekFrame(dur float64) func(PlayerTimelineInput) (bool, float64) {
	return func(in PlayerTimelineInput) (bool, float64) {
		pos := clampF(v.Pl.Position().Seconds(), 0, maxF64(dur, 0))
		// 先收掉上一帧已经落地的 seek：busy 一变，progressPlan 才能恢复跟随。
		v.seek.observe(pos)
		if in.Held != v.seek.wasHeld {
			v.seek.stableAt = time.Now() // 交接点：按下 / 松手
		}
		seek, next := progressPlan(progressInput{
			held:    in.Held,
			changed: in.Changed,
			cancel:  in.Cancel,
			busy:    v.seek.busy,
			settle:  time.Since(v.seek.stableAt),
			pos:     pos,
		}, v.seek.value, v.seek.wasHeld, seekSettle)
		v.seek.value = next
		v.seek.wasHeld = in.Held
		if seek {
			// 提交：滑块停在落点，直到播放器追上（或超时）。
			v.seek.target, v.seek.hasTarget = next, true
			v.seek.busy, v.seek.seekAt = true, time.Now()
		}
		return seek, next
	}
}

// danmakuKey 是弹幕总开关（视频窗内的入口之一，紧跟在置顶后面）。
// 状态回到主窗落盘，再经 internal/video 同步回这个窗口；设置面板里的
// 「弹幕总开关」是同一个方法、同一个事实源。
func (v *VideoChrome) danmakuKey(t Theme) {
	tip := "弹幕 · 已开"
	if !v.Danmaku {
		tip = "弹幕 · 已关"
	}
	b := videoKeyTitle(t, "video-danmaku", "弹幕", tip, iconDanmaku, v.Danmaku)
	b.OnClick(func() {
		v.toggleDanmaku()
	})
}

// pinKey 是顶栏最前面（最左）那颗「置顶」键：与主窗迷你模式的固定键
// **同一个图标**（miniPinIcon：未置顶是 icon-park 描边图钉、置顶是实心变体）、
// 同一个图标档（videoKeyTitle 的 16px 光学尺寸）、同一条激活态规则（单一
// accent：accent 图标 + 淡 accent 底），浅深两态都跟随主题令牌。
//
// 它是保持型开关（原版置顶键是 aria-pressed 的 toggle button）：把 Pinned 作为
// 按压态交给读屏。切换只动窗口的 always-on-top 与这个状态，不碰播放器。
func (v *VideoChrome) pinKey(t Theme) {
	tip := pick(v.Pinned, "取消置顶", "置顶")
	b := videoKeyTitle(t, "video-pin", tip, tip, miniPinIcon(v.Pinned), v.Pinned)
	b.Role(ui.RoleToggleButton).Checked(v.Pinned)
	b.OnClick(func() {
		v.togglePin()
	})
}

// togglePin 切换视频窗的置顶：先翻本地状态并下发，再把新状态交给调用方
// 落盘（internal/video → 主窗的 OnPinToggle）。
func (v *VideoChrome) togglePin() {
	v.Pinned = !v.Pinned
	v.applyPin()
	if v.OnPinToggle != nil {
		v.OnPinToggle(v.Pinned)
	}
}

// applyPin 把当前置顶状态下发给窗口。各平台都只是「尽力」，没有返回值可判：
//
//   - macOS：`setLevel:`（浮窗等级 / 复原），全屏是系统接管的独立 Space，
//     值本身不会被拒；
//   - Windows：SetWindowPos(HWND_TOPMOST)；另一个进程的独占全屏会压住它，
//     但调用本身不失败；
//   - Linux/GTK：gtk_window_set_keep_above，X11 下由 WM 采信。
//
// Wayland 下 keep-above 这条 xdg-toplevel 协议不存在，但 **mygo 0.9.1 起置顶
// 由框架保证**（#1864）：创建时就带 `AlwaysOnTop + SkipTaskbar + Frameless`
// 的窗在 Wayland 上直接是 layer-shell 的 overlay 层 surface，比任何顶层窗都
// 高。本仓库**没有**、也不需要自己发 keep-above / layer-shell —— 置顶只有这
// 一条 `SetAlwaysOnTop`（源码级断言见 app 包的
// TestNoHandwrittenWindowRaiseFallback）。
//
// 视频窗刻意不把自己声明成那种 overlay：它要留在任务栏里、置顶要能随时取消，
// 而 overlay 一旦成了 layer surface 就永远在上（框架里 `SetAlwaysOnTop` 对它是
// 空操作），那等于把「取消置顶」在 Wayland 上变成不可用，比「置顶尽力而为」
// 更糟。桌面字幕窗是 `Panel`（框架建的 layer surface），已经吃到这条保证。
//
// 所以置顶失败**不影响**播放与其它键：那颗键翻的是一个窗口属性，画面、声音、
// 进度与控件条都不依赖它，也没有任何状态机以 IsAlwaysOnTop 为闸。
func (v *VideoChrome) applyPin() {
	if v.Win == nil {
		return
	}
	v.Win.SetAlwaysOnTop(v.Pinned)
}

// DanmakuDrawn 是上一帧真正画出的弹幕文字元素数。无头测试用它断言
// 「关掉开关后渲染点为 0」。
func (v *VideoChrome) DanmakuDrawn() int { return v.danmakuDrawn }

// danmaku 推进并画出弹幕层。时间轴以播放器位置为准，本地时钟按 dt*倍速
// 前进（见 danmaku.Overlay.Sync）；宽度用 ui 的真实字形测量，轨道间距才
// 与屏幕上的字对得上。
func (v *VideoChrome) danmaku() {
	c := ui.Current()
	v.danmakuDrawn = 0
	o := v.DanmakuOverlay
	if o == nil {
		return
	}
	sz := c.Size().Peek()
	w, h := sz.Width, sz.Height
	now := c.Now()
	var dt time.Duration
	if !v.dmFrame.IsZero() {
		dt = now.Sub(v.dmFrame)
	}
	v.dmFrame = now

	// 播完（自然结束）：清掉可视集，画面停在最后一帧时不再挂着弹幕。
	// 重播时 Ended 变回假，下一帧按新位置重建（SetItems 没动，条目还在）。
	if v.Pl.Ended() {
		o.Clear()
		return
	}

	s := v.DanmakuSettings
	s.On = s.On && v.Danmaku
	o.SetMeasure(func(text string, size float32) float32 {
		return ui.ShapeText(text, style.FontSize(size), 0).Width
	})
	// 加载 / 缓冲中位置不动，但 Playing() 可能仍为真：这时按暂停处理，
	// 弹幕不能自己往前跑（否则每次缓冲回来都要被 resync 拽回去）。
	playing := v.Pl.Playing() && v.playerBusy() == PlayerIdle
	// 弹幕区固定在两条栏**之间**：顶栏下沿与控件条上沿各留一个间距，上下
	// 边距一致（顶/底固定弹幕与滚动弹幕因此共用同一条起跑线），弹幕也不会
	// 压在控件条的视觉重量上。
	top, areaH := videoDanmakuArea(w, h)
	o.Sync(v.Pl.Position().Seconds(), playing, v.settings().Speed, dt.Seconds(), float32(w), areaH, s)
	if !s.On {
		return
	}
	size := s.FontSize()
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, sp := range o.Sprites() {
		// 还没从右沿进场 / 已经完全从左边出去：不建元素（渲染点计数只算
		// 真正可见的条目）。
		if sp.X >= float32(w) || sp.X+sp.W <= 0 {
			continue
		}
		// TODO(mygo 1.0): .FontSize(size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(danmakuInk(sp.Color, true)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Left(sp.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(sp.Y + top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		el := ui.Text(sp.Text).Style(style.FontSize(size), style.SingleLine(true), style.TextColor(danmakuInk(sp.Color, true)), ui.TextShadow(0, 1, 2, style.RGBA(0, 0, 0, 0.55)), style.Position(style.Absolute), style.Left(sp.X), style.Top(sp.Y+top)).IgnoreInput(true)
		if s.Opacity < 1 {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			el.Style(ui.LiveOpacity(float32(s.Opacity)))
		}
		v.danmakuDrawn++
	}
}

// videoDanmakuArea 返回这一帧弹幕可用区域的上边距与高度：顶栏下沿 + 一个
// 间距起，控件条上沿 − 一个间距止（顶 / 底固定弹幕与滚动弹幕因此共用同一条
// 起跑线，上下边距一致，也不会压在控件条的视觉重量上）。窗实在太矮（可用高
// 不足一个进度条高度）时才把顶栏那条边距收成一档 —— 控件条那条边距始终保留。
func videoDanmakuArea(w, h float32) (top, height float32) {
	barH := videoChromeBarH
	if videoChromeLayoutFor(w).TwoRows {
		barH = videoChromeBarTwoH
	}
	top = videoInset + videoChromeTitleH + videoGap
	bottom := videoInset + barH + videoGap
	if h-top-bottom < timelineH {
		top = videoStep2
	}
	return top, maxFloat32(h-top-bottom, videoStep2)
}

// videoRangeColors 是视频窗进度条 / 音量条这一帧的（描边, 底色）。
//
// 主窗那对令牌（--player-track-border / --player-track-rest）是**给半透明
// 玻璃**的：浅色时段是白 .68 / 白 .32，压在视频窗这块白面板（Panel，白 .88）
// 上就是白上白 —— 轨道整个看不见。所以浅色下换成墨色的低透明度；深色时段
// 面板本来就是深的，直接用原令牌。
func videoRangeColors(t Theme) rangeColors {
	if t.Dark {
		return rangeColorsFor(t)
	}
	return rangeColors{Border: t.Ink.Alpha(0.20), Rest: t.Ink.Alpha(0.10)}
}

// videoRangeSkin 是视频窗那条输入条的材质（轨道内影 / 滑块描边底色高光）。
// 与主窗共用同一份绘制代码（paintRangeFill / paintRangeThumb），只把浅色那套
// 白描边换成能压在白面板上的值：滑块底加深到 #bae6fd 实色、描边转白 .95、
// 外投影加重（否则 14px 的滑块在白面板上像一块没边的白斑）。
func videoRangeSkin(t Theme, hovered bool) rangeSkin {
	s := rangeSkinFor(t.Dark, hovered)
	if t.Dark {
		return s
	}
	s.TrackTop = style.Hex("#ffffff").Alpha(0.92)
	s.TrackBottom = shadowInk.Alpha(0.05)
	s.ThumbBorder = style.Hex("#ffffff").Alpha(0.95)
	s.ThumbFill = style.Hex("#bae6fd").Alpha(0.96)
	s.ThumbGlow = style.Hex("#0284c7").Alpha(0.32)
	s.ThumbBottom = style.Hex("#0284c7").Alpha(0.16)
	return s
}

// playerBusy 是视频窗播放键的忙态（与主窗/迷你窗共用 PlayerBusy 与
// ringSpinner）。只看「正在播」的播放器：暂停、播完都不忙 —— 这样片尾不会
// 留下一个永远转的圆环。view.VideoPlayer 没有 Err：原生错误由
// internal/video 的 onFailed 走失败/回退路径（关原生窗或转 webview），
// 这里不负责检测错误。
//
//   - Buffering：系统媒体框架明确在等数据（原生 ui/video 的 media.Buffering）。
//   - Loading：还没出第一帧（Ready=false），但播放意图仍在（Playing=true）。
//
// 主窗的播放栏拿不到这个播放器，忙态由 internal/video 的 OnState 回传
// （State.Buffering / State.Ready）落到 App.VideoBusy。
// playerBusy 返回这一帧对外显示的忙态（已过迟滞）。主窗 / 迷你窗 / 视频窗
// 的播放键都读同一个枚举；视频窗这一份由 View 每帧推进（见 videoBusyState）。
func (v *VideoChrome) playerBusy() PlayerBusy {
	return v.busy.shown
}

// Busy 把这一帧的忙态交给 internal/video 回传主窗（State.Buffering 与
// App.VideoBusy 不能与视频窗自己的播放键打架）。
func (v *VideoChrome) Busy() PlayerBusy { return v.busy.shown }

// rawPlayerBusy 是播放器这一刻的原始忙态（未过迟滞）。判据与 issue #42
// 一致：暂停 / 片尾不忙；首帧未到是加载；等数据是缓冲。
func (v *VideoChrome) rawPlayerBusy() PlayerBusy {
	if v.Pl == nil || v.Pl.Ended() || !v.Pl.Playing() {
		return PlayerIdle
	}
	if v.Pl.Buffering() {
		return PlayerBuffering
	}
	if !v.Pl.Ready() {
		return PlayerLoading
	}
	return PlayerIdle
}

// skipSponsor 按共享设置里的广告跳过开关与主窗同步来的分段，把播放位置
// 推过恰饭段。判据与主窗 maybeSkipSponsor 同一套（时长容差、提前量、片尾
// 余量）；区别是这里没有 toast（视频窗不抢画面的提示），用一个 1s 的时间闩
// 防止 seek 未落地时连发。
func (v *VideoChrome) skipSponsor(now time.Time) {
	set := v.settings()
	if !set.Sponsor || len(v.SponsorSegments) == 0 || v.Pl == nil || !v.Pl.Ready() {
		return
	}
	if !v.lastSponsorSeek.IsZero() && now.Sub(v.lastSponsorSeek) < time.Second {
		return
	}
	pos := v.Pl.Position().Seconds()
	dur := v.Pl.Duration().Seconds()
	const (
		// 与主窗 maybeSkipSponsor 的两个值一致：提前 0.25s 触发、落到
		// 片尾后 0.05s（避免停在分段边界上又被判一次）。
		lead = 0.25
		pad  = 0.05
	)
	for _, seg := range v.SponsorSegments {
		if seg.VideoDuration > 0 && dur > 0 && math.Abs(seg.VideoDuration-dur) > sponsorTolerance {
			continue
		}
		if pos >= seg.Start-lead && pos < seg.End {
			v.lastSponsorSeek = now
			v.seekTo(seg.End + pad)
			return
		}
	}
}
