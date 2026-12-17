package view

// 原生视频窗（mygo 的 ui/video）的窗口外壳：标题栏、控件条、全屏、快捷键。
//
// 为什么这段在 view 里而不是 internal/video：视频窗的键必须与主窗**同一套**
// 形状与材质 —— 140ms 的悬停过渡、按压 0.93、tooltip、主题令牌
// （Ink/Muted/Line/Blue/Panel/Glass）。这些都在这个包里
// （theme.go / playerbar.go / playerbar_shared.go / headeraction.go /
// focus.go），internal/video 只有窗口与播放器。控件条更是直接用共享播放栏
// （playerbar_shared.go）：视频窗只贡献一个绑定值 + 一颗全屏键。
//
// 对照原版（tauri:src/components/playerVideo.tsx + globals.css 的
// `body.video-open` 块）：
//
//   - 画面满铺整窗，控件浮在画面上，**默认隐去**，指针进顶部热区才唤回
//     （原版 TITLEBAR_HOTZONE_PX = 48，这里换成「指针一晃就当场浮出，静止
//     2.5s 且鼠标不在栏上 / 不在拖动 / 不暂停 / 面板关着才淡出；指针离开
//     窗口也当场淡出」的统一规则 —— 原版只有顶部热区，底部原生控件条是
//     浏览器画的，原生版没有浏览器兜底，所以底部必须自己画，也就必须自己
//     管自动隐藏）；
//   - 原版单击画面 = 播放/暂停、双击 = 全屏（`<video controls>` 的浏览器默认
//     行为，WebKit 与 Chromium 一致）。这里照做，但双击的第一下不能又切一次
//     播放 —— 单击动作延后 videoDoubleClick 提交，双击会把它撤销；
//   - 原版关闭键是右上角 38px 圆形按钮；这里按本应用的键族（28×28）放进
//     标题栏右端，位置与主窗的窗控键对齐。**只此一颗**：控件条不再有关闭键
//     （用户 2026-11 报「上下各有一个关闭按钮」，重复且顶上那颗曾经退出应用）。
//   - 原版把播放设置放在页面自己的控件里；原生版统一收进顶栏齿轮键弹出的
//     **设置面板**（videosettings.go）—— 弹幕 5 项 + 播放 3 项（共享设置）+
//     原生视频播放，主窗菜单里一处都不留（用户 2026-11 的要求）。
//
// 视频窗的两种「离开」（语义见 PLAN.md 的「视频窗关闭语义」一节）：
//
//   - **退出视频播放**（顶栏第五颗键 / 窗口态 Esc）：关视频窗回主窗，是否
//     续播音频按 video.RelayOnClose 判定。**不退应用。**（设置面板开着时
//     Esc 只关面板，见 do()。）
//   - **最小化**（顶栏第四颗键 / Ctrl+W）：窗口最小化，播放与声音继续
//     （最小化 ≠ 暂停），恢复后画面与进度接续。
//
// 退出应用只能从主窗发起：视频窗里**没有任何一颗按钮**能走到 quit()。

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/vst93/bili-fm/app/internal/danmaku"
)

// 尺寸与间距全部来自 videotokens.go 的视频窗令牌（顶栏与控件条同宽同缩进、
// 全部图标键 30×30 圆角 6、间距 4/8 两档）。这里只剩**渐进收纳的宽度档**：
// 它管的是「窄了收谁」，不是视觉取值。
const (
	// 渐进收纳的宽度档（从宽到窄）：
	//   < 720 收起总时长
	//   < 560 收起下一集 / 跳过广告（下一集在视频窗本来就没有目标；均衡键
	//         不在视频窗的控件集合里）
	//   < 520 进度条独占一行（两行布局）
	//   < 400 收起当前时间（只留进度条）
	//
	// **没有**「窄了把音量条摊平在控件条里」这一档：音量在任何宽度都是主窗
	// 那颗键 + 同一个弹层（用户 2026-11：音量/倍速「要和音频播放栏保持一致
	// 逻辑，不要平铺出来」）。
	videoChromeTimeDur    float32 = 720
	videoChromeKeysNarrow float32 = 560
	videoChromeTwoRows    float32 = 520
	videoChromeTimePos    float32 = 400
)

// 计时。视频窗的控件条自动隐藏与全屏过渡都按这几个值走。
const (
	// videoChromeIdleDelay 是指针静止多久后控件条开始淡出。原版是
	// 「鼠标离开顶部热区就收」，原生版把标题栏与控件条合成一套，所以用
	// 「静止 2.5s」而不是「离开热区」——2~3s 是播放器控件条的通行区间。
	videoChromeIdleDelay = 2500 * time.Millisecond
	// videoChromeShowFade / videoChromeHideFade 是浮出 / 淡出的时长。
	// 浮出要快（手已经动了，界面要跟上；用户 2026-11 报「动了鼠标要等」），
	// 压到 110ms —— 人眼在这个量级里读作「立刻」。淡出慢一档（不抢画面
	// 的注意力）。
	videoChromeShowFade = 110 * time.Millisecond
	videoChromeHideFade = 220 * time.Millisecond
	// videoChromeSample 是**指针采样兜底**的周期：控件条收起之后，没有指针
	// 事件的平台 / 场景靠它把坐标重读一遍（坐标一变就当场浮出）。
	//
	// mygo 没有 OnMouseMove 回调，但指针在窗内一动，框架就会因为 root 每帧
	// 读了 PointerPosition（flagTrackPointer）而重建一帧 —— 那是「有事件」
	// 的那条路，正常情况下坐标一变**这一帧**就唤醒，根本用不到下面的采样。
	// 兜底覆盖的是：指针压在某个把 hover 抢走、又没请求重画的东西上，合成器
	// 只报 leave 不报 move，等等 —— 那时引擎缓存里坐标已经变了，但没人重画。
	//
	// 33ms（30Hz）是要求区间 16~33ms 的上限：唤醒延迟 ≤ 一帧半；选它而不是
	// 16ms，是因为收起状态可能持续整集，60Hz 会把没有指针事件的窗口也锁在
	// 满帧重画上（播放中的画面本来就在逐帧重绘，30Hz 采样能被合并进同一批帧）。
	videoChromeSample = 33 * time.Millisecond
	// videoProgressTick 是播放中控件条可见时进度 / 时间刷新的唤醒节拍：
	// 播放器位置按 250ms 量化，逐帧重建只是重复采样同一个值。
	videoProgressTick = 250 * time.Millisecond
	// videoFullScreenFade 是全屏进出时那层黑幕的淡出时长：它盖住「窗口尺寸
	// 突然变化 + 控件条重新布局」的那一下，原版没有（浏览器自己处理），
	// 原生窗口需要这一层过渡。起点不是全黑（0.85）—— 一瞬间刷成纯黑像闪屏，
	// 压到 0.85 再淡出读起来是一次「眨眼」，既盖住跳变又不刺眼。
	videoFullScreenFade            = 260 * time.Millisecond
	videoFullScreenFadeMax float32 = 0.85
	// videoFullScreenWait 是等窗口确认全屏状态的上限：macOS 的
	// `toggleFullScreen:` 与 GTK 的 fullscreen 都是异步的（合成器动画 / 状态
	// 事件），Wayland 下合成器还可能直接拒绝。超时后按窗口的实际状态收尾，
	// 不让「请求中」这个闩锁挂死。
	videoFullScreenWait = 1200 * time.Millisecond
	// videoDoubleClick 是单击 / 双击的判定窗口（与系统双击间隔同量级）。
	videoDoubleClick = 300 * time.Millisecond
	// videoSeekStep 是 ← / → 的步长（秒）。原版 playerVideo.tsx 的
	// SEEK_STEP_SECONDS = 10，媒体的 seekbackward/seekforward 也用它。
	videoSeekStep = 10.0
	// videoVolumeStep 是 ↑ / ↓ 的步长，与主窗 nudgeVolume(0.05) 一致。
	videoVolumeStep = 0.05
)

// VideoPlayer 是外壳驱动播放器所需的最小面。*ui.VideoPlayer 的方法带返回值
// （SetRate 返回 *VideoPlayer），不满足它；internal/video 的 uiPlayer 适配器
// 与本文件无关，测试里塞纯逻辑桩即可。
type VideoPlayer interface {
	Play()
	Pause()
	Playing() bool
	Ended() bool
	Ready() bool
	Buffering() bool
	Duration() time.Duration
	Position() time.Duration
	Seek(time.Duration)
	SetRate(float64)
	SetVolume(float64)
	SetMuted(bool)
}

// VideoWindow 是外壳要操作的那部分窗口。*mygo.Window 满足它（方法名与签名
// 与框架一致），测试里换成记录调用的桩。
//
// 平台差异（框架侧，见 mygo/internal/{darwin,windows,linux}/window.go）：
//   - macOS：SetFullScreen 走 `toggleFullScreen:`，**异步**（系统动画约 0.5s），
//     IsFullScreen 读 styleMask，动画结束才变；窗口自己保留退出前的 frame，
//     所以 SetBounds 一般不会被调用（只有 frame 真的变了才兜底）。
//   - Windows：SetFullScreen 同步改 style + SetWindowPlacement，框架自己保存
//     并恢复 placement，退出后尺寸位置由它还原。
//   - Linux/GTK：gtk_window_fullscreen / unfullscreen，Wayland 下是向合成器
//     请求（xdg_toplevel.set_fullscreen），X11 下由 WM 处理；状态从
//     window-state-event 回来，也是异步的。平铺合成器（Sway/Hyprland）可能
//     拒绝或改成「填满工作区」，所以必须按 IsFullScreen 的实际值收尾。
type VideoWindow interface {
	SetFullScreen(bool)
	IsFullScreen() bool
	Bounds() mygo.Rectangle
	SetBounds(mygo.Rectangle)
	// SetAlwaysOnTop 是顶栏「置顶」键的目标，各平台都只是「尽力」（见
	// applyPin）。它与全屏是两条独立的窗口属性，互不覆盖。
	SetAlwaysOnTop(bool)
}

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// VideoChrome 是原生视频窗的界面外壳。零值可用（主题按当前时段取）。
type VideoChrome struct {
	// Theme 是主窗这一帧的主题（main.openVideo 传 c.app.Theme）。深浅两态
	// 都直接用它：控件条是浮在画面上的**应用面板**，不是画面的一部分。
	Theme Theme
	Title string
	Pl    VideoPlayer
	Win   VideoWindow

	// Content 画画面本身（internal/video 传 ui.Video）。为 nil 时画一块黑底，
	// 布局与命中测试仍照常工作（无头测试不需要真播放器）。
	Content func() ui.Element
	// ChromeOnly 为真时 View 不画 Content（画面由调用方在每帧重建之外只挂
	// 一次 —— 1.0 的 VideoPlayer 是保留式元素，每帧重建会反复注册状态效果）。
	ChromeOnly bool

	// OnClose 是「退出视频播放」：关掉视频窗、回主窗（是否续播音频由
	// video.RelayOnClose 决定）。它**不是**退出应用 —— 调用方必须把它接到
	// 「关这个视频窗」，不能接到主窗的 quit() / OnQuit / 窗口关闭回调。
	//
	// OnMinimize 是「最小化」：窗口最小化，播放与声音继续（最小化 ≠ 暂停）。
	// OnQuit 只由 Ctrl/Cmd+Q 触发（系统级退出，与 macOS 应用菜单同一个动作），
	// **任何按钮都不走它**。
	OnClose    func()
	OnMinimize func()
	OnQuit     func()
	// OnReplay 在「播完再点播放」把播放器拉回 0 时调用：窗口那边有一个
	// 「已经报过播完」的闩（endedFired），不在这里清掉，重播这一集播到结尾
	// 就不会再报一次播完（主窗的自动下一集 / 看完标记都不会触发）。
	OnReplay func()

	// Danmaku 是弹幕总开关。与主窗设置菜单的「弹幕」是同一个事实源：
	// 在这里点一下会走 OnDanmakuToggle 回到主窗落盘，再由 internal/video
	// 把状态同步回来。
	Danmaku bool
	// DanmakuOverlay 是这一集的弹幕层（轨道分配 / 滑窗 / 时间轴都在
	// internal/danmaku）。nil 表示没有数据（webview 回退 / 测试桩）。
	DanmakuOverlay *danmaku.Overlay
	// DanmakuSettings 是主窗落盘的基本设置（不透明度 / 字号 / 区域 / 上限）。
	DanmakuSettings danmaku.Settings
	// OnDanmakuToggle 在视频窗内点弹幕键（顶栏那颗 / 设置面板里的总开关）时
	// 调用（参数是点击后的开关值）。
	OnDanmakuToggle func(on bool)
	// OnDanmakuSettings 在设置面板里改不透明度 / 字号 / 显示区域 / 同屏上限
	// 时调用：主窗落盘并同步回来（总开关走 OnDanmakuToggle）。
	OnDanmakuSettings func(s danmaku.Settings)

	// NativeVideo 是「原生视频播放」开关的当前值（设置面板「播放引擎」那
	// 一行）。与主窗 App.NativeVideo 同源：面板里改会走 OnNativeToggle 回
	// 主窗落盘，再由 internal/video 把新值同步回这个字段。
	//
	// 它**始终**保留给用户自己选（用户要求：WebView 兜底与切换开关都保留）：
	// 关掉就是固定走 WebView；开着时若本机不可用，起播会先询问（不自己切）。
	NativeVideo bool
	// OnNativeToggle 在面板里点「原生视频播放」时调用（参数是点击后的值）。
	OnNativeToggle func(on bool)

	// Pinned 是视频窗的「置顶」（顶栏最前面那颗图钉）。语义与主窗迷你模式
	// 的 Pinned 完全一致：默认 false（迷你模式默认不置顶），切换只改窗口的
	// always-on-top，不碰播放。落盘由调用方在 OnPinToggle 里做（新键
	// videoPinned；迷你模式那颗不落盘，所以两边各记各的）。
	Pinned bool
	// OnPinToggle 在视频窗点「置顶」键时调用（参数是点击后的状态）。
	OnPinToggle func(on bool)

	// Set 是主窗与视频窗共享的设置（音量 / 静音 / 倍速 / 均衡 / 广告跳过）。
	// internal/video 把主窗的 &App.PlayerSettings 传进来，两边是同一份内存：
	// 这里改音量，主窗立刻看见；主窗改倍速，这里下一帧就按新值播。
	// nil 时用本窗口自己的一份（无头测试 / 独立使用），见 settings()。
	Set *PlayerSettings
	// SponsorSegments 是当前这一集的恰饭分段（主窗查询后同步进来）。
	// 视频窗的进度条会画出这些段，开关打开时还会真的跳过。
	SponsorSegments []Segment

	inited bool

	// 指针位置（1.0 桥）：视图每帧重建，root 的 OnPointerMove/OnHover 写入，
	// 视图体每帧读（原 root.PointerPosition()）。
	ptrX, ptrY *ui.Signal[float32]
	ptrOver    *ui.Signal[bool]
	// bridge 是这个窗口自己的 1.0 迁移桥（与主窗分开，避免滑块/悬停信号
	// 串窗）。
	bridge *App
	// pinFull 是上一次下发置顶时的全屏状态：全屏进出后要重新下发一次
	// （见 View，DWM / AppKit / GTK 的顶层窗口等级在状态切换时可能被清）。
	pinFull  bool
	idle     videoChromeIdle
	clicks   videoClickArbiter
	fs       videoFullScreen
	seek     videoSeek
	busy     videoBusyState
	barHover bool

	// 控件条上的两个弹层（与主窗同一份实现）与音量拖动提交的上一帧状态。
	showVolume bool
	showSpeed  bool
	wasVolHeld bool
	// showSettings 表示顶栏齿轮键弹出的**设置面板**展开着（见
	// videosettings.go）。展开期间控件条不自动隐藏（holdChrome）。
	showSettings bool
	// bubble 是进度条的悬停时间气泡（与主窗共用 seekBubbleState.draw）。
	bubble seekBubbleState
	// progressHandle 是这条进度条的 ui.Handle：拖动走共享 playerTimeline，
	// 弹幕热力靠它量出**进度条轨道**的布局矩形（热力宽度必须等于轨道宽，
	// 见 playerHeatPainter）。主窗用的是 App.progressHandle，同一个字段。
	progressHandle ui.Element

	// HeatOn / DanmakuHeat / HeatVersion 是弹幕热力：与主窗**同一份数据**
	// （App.HeatOn / DanmakuHeat / HeatVersion，internal/video 每帧推过来，
	// 数据本身来自主窗那条 cid 缓存）。这里只存引用，不另拉一次。
	HeatOn      bool
	DanmakuHeat []HeatPoint
	HeatVersion uint64
	// heatPainted / heatTrack 与主窗同义：上一次请整窗重绘的版本、上一帧
	// 实际画出的热力矩形（测试拿它断言几何）。
	heatPainted uint64
	heatTrack   ui.Rect
	// detachSettings 注销共享设置监听（关窗时调用，避免闭包挂在设置对象上）。
	detachSettings func()

	// settingsOff / settingsContentH / settingsViewH：视频设置面板的内滚
	// （1.0 的滚轮 glide 在重建下不可用，内滚由视图自己按滚轮事件摆内容）。
	settingsOff      float32
	settingsContentH float32
	settingsViewH    float32
	// lastSponsorSeek 是上一次自动跳过恰饭段的时间：避免 seek 还没落地时
	// 连续几帧重复下发（与主窗的 skipped 表同一个目的，视频窗用时间闩）。
	lastSponsorSeek time.Time

	// dmFrame 是上一帧的时间点：弹幕本地时钟按它推进（暂停时不动）。
	dmFrame time.Time
	// wakeTimer / wakeDeadline 是静置淡出 / 缓冲迟滞的定时唤醒（真实窗口
	// 静止时每帧循环会停，到点要把它叫回来）。
	wakeTimer    func()
	wakeDeadline time.Time
	// danmakuDrawn 是上一帧真正建出的弹幕文字元素数（无头测试的渲染点
	// 计数；开关关掉时应为 0）。
	danmakuDrawn int
}

// ---------------------------------------------------------------- 自动隐藏

// videoChromeIdle 是控件条自动隐藏的状态机：指针一有移动（或任何交互）就
// 记一次「刚活动过」，静止 videoChromeIdleDelay 后目标变成隐藏，不透明度按
// 各自的方向匀速过渡。暂停 / 悬停在控件条上 / 拖动进度条 / 设置面板与弹层
// 开着 / 全屏还没落定时 hold 为真 —— 这几种情况下用户正在跟控件打交道，藏起来
// 就是跟他作对。指针离开窗口时不等静置计时，直接朝隐藏走（left）。
//
// 「有事件用事件」这条路：mygo 的指针在窗内一动，框架就会重建一帧（root 每帧
// 读 PointerPosition，见 ui/input.go 的 pointerMove）。所以 observe 每帧读一次
// 指针就够了 —— 坐标一变就是**这一帧**唤醒，没有阈值、也没有「等下一个轮询
// 拍」。videoChromeSample 是收起之后给没有指针事件的平台兜底的采样周期
// （见 rest）。
type videoChromeIdle struct {
	seen bool
	px   float32
	py   float32
	// over 是上一帧指针是否在**窗口**内（root.PointerPosition 的 over）。
	over bool
	// left 记「指针刚离开窗口」：离开后跳过静置计时直接淡出，回到窗内一有
	// 动作就清掉。平台能力：Windows 的 WM_MOUSELEAVE / macOS 的 mouseExited /
	// GTK 的 leave-notify 都会让 mygo 发 PointerLeave → pointerIn=false；
	// Wayland 与触屏上合成器可能不报，那就退回「坐标不再变化」的静置计时。
	left  bool
	last  time.Time
	frame time.Time
	alpha float32
}

// videoChromeFrame 是一帧的自动隐藏结论。
type videoChromeFrame struct {
	// Alpha 是控件条这一帧的不透明度（0 表示完全收起、不接收指针）。
	Alpha float32
	// Animating 表示这一帧在过渡中：调用方必须 c.AnimationFrame()。
	Animating bool
	// Wake 是静置到点或指针采样的下一次定时唤醒。
	Wake time.Duration
}

// observe 推进一帧。指针位置每帧读一次（root.PointerPosition）：坐标一变就是
// 「动过」，当场唤醒；指针从窗外回来也算。hold 是「不许淡出」的条件（暂停、
// 悬停控件条、拖动进度条、设置面板 / 弹层打开、全屏过渡中），指针离开窗口
// 则跳过静置计时直接淡出（见 left）。点击与按键另走 touch。
func (s *videoChromeIdle) observe(now time.Time, px, py float32, over, hold bool) videoChromeFrame {
	if !s.seen {
		s.seen = true
		s.px, s.py, s.over = px, py, over
		s.last, s.frame, s.alpha = now, now, 1
		// 首帧就按「亮着等静置」排一次：不排的话，没有任何输入 / 画面帧时
		// 控件条永远不会自己收。
		return videoChromeFrame{Alpha: 1, Wake: videoChromeIdleDelay}
	}
	// 一帧里可能同时发生「动过」与「离开」，三个判断都用旧状态算完再落字段。
	moved := px != s.px || py != s.py
	entered := over && !s.over
	left := s.over && !over
	s.px, s.py, s.over = px, py, over
	if moved || entered {
		// 指针动 1px 也算：立刻浮出 + 重新计时。
		s.last, s.left = now, false
	}
	if left {
		s.left = true
	}
	dt := now.Sub(s.frame)
	s.frame = now

	target := float32(1)
	switch {
	case hold:
		// 用户正在跟控件打交道（暂停 / 悬停 / 拖动 / 面板），一直亮着。
		target = 1
	case s.left:
		// 指针离开窗口：不等静置计时。
		target = 0
	case now.Sub(s.last) >= videoChromeIdleDelay:
		target = 0
	}
	if s.alpha == target {
		return s.rest(now, hold, target)
	}
	dur := videoChromeHideFade
	if target > s.alpha {
		dur = videoChromeShowFade
	}
	// 输入 / 布局可能在同一个 c.Now() 下重建多次。重建不消耗时间，
	// 不能把 dt=0 当成「一步走完」，否则进度条连同按钮会瞬间消失。
	step := float32(max(dt, 0)) / float32(dur)
	if target > s.alpha {
		s.alpha = minF(s.alpha+step, 1)
	} else {
		s.alpha = maxFloat32(s.alpha-step, 0)
	}
	// float32 累加可能在端点剩下一点舍入误差，导致永远保留动画 / 控件树。
	remaining := s.alpha
	if target == 1 {
		remaining = 1 - s.alpha
	}
	if remaining < 0.000001 {
		s.alpha = target
	}
	if s.alpha == target {
		return s.rest(now, hold, target)
	}
	return videoChromeFrame{Alpha: s.alpha, Animating: true}
}

// rest 是不在过渡时的下一次唤醒。三条路：
//
//   - 亮着、在等静置到点：按剩余时间唤醒（时长变一变不重要，指针一动会
//     立刻重建一帧，见 observe）；这里不排采样定时器 —— mygo 一个窗口只有
//     一个 After 定时器（先到先得），排一个 16ms 的采样会把别人的定时器
//     （双击窗口等）全量化到采样拍上；
//   - 收起之后：按采样周期（videoChromeSample）兜一次 —— 没有指针事件的
//     平台靠它把坐标重读一遍，一变就当场浮出；
//   - hold（暂停 / 悬停 / 拖动 / 面板）：不排唤醒。这种状态只有输入能改变，
//     输入自己会重建这一帧。
func (s *videoChromeIdle) rest(now time.Time, hold bool, target float32) videoChromeFrame {
	f := videoChromeFrame{Alpha: s.alpha}
	switch {
	case target == 0:
		f.Wake = videoChromeSample
	case hold:
		// 一直亮着，等输入。
	default:
		f.Wake = videoChromeIdleDelay - now.Sub(s.last)
	}
	return f
}

// touch 记一次用户交互（点击 / 按键）：控件条立刻浮出并重新计时。键盘也算
// 「有操作」—— 空格 / 方向键 / M / F / Esc 都是用户在跟这一集打交道，控件条
// 这时候淡出就是把他刚按的键的回饋藏起来。
func (s *videoChromeIdle) touch(now time.Time) {
	s.last, s.left = now, false
}

// ---------------------------------------------------------------- 单击 / 双击

// videoClickArbiter 把画面上的单击与双击分开。mygo 的双击**两次都报
// Clicked()**（第二下走 quietClick，见 ui/input.go 的 pointerUp），所以不能
// 见到 Clicked 就切播放：单击先挂起，等 videoDoubleClick；双击到了就撤销挂起
// 的那一下，只切全屏（原版 `<video>` 的浏览器行为正是如此）。
type videoClickArbiter struct {
	pending bool
	at      time.Time
	// quiet 记「双击已经按按下那一帧处理过」：mygo 的双击在**按下**那一帧报
	// DoubleClicked，到**松开**那一帧还会以 quietClick 再报一次 Clicked
	// （ui/input.go 的 pointerUp）。不吞掉它，双击就会留下一个挂起的单击，
	// 300ms 后的下一帧顺带切一次播放/暂停。旧代码里这个挂起常常碰不到帧
	// （控件条收起时不排唤醒）而没暴露；收起后按采样周期重画之后它必然触发。
	quiet bool
}

func (s *videoClickArbiter) single(now time.Time) {
	if s.quiet {
		// 双击的第二下在松开帧的尾巴：已经在按下那一帧处理过了。
		s.quiet = false
		return
	}
	s.pending, s.at = true, now
}

// double 撤销挂起的单击并报告刚才有没有挂起。
func (s *videoClickArbiter) double() bool {
	had := s.pending
	s.pending, s.quiet = false, true
	return had
}

// due 报告挂起的单击是否该执行了。
func (s *videoClickArbiter) due(now time.Time) bool {
	if !s.pending || now.Sub(s.at) < videoDoubleClick {
		return false
	}
	s.pending = false
	return true
}

// ---------------------------------------------------------------- 全屏

// videoFullScreen 是全屏的状态机：记住窗口态的尺寸与位置，向窗口发出请求，
// 等窗口确认（异步平台），退出后按需恢复原尺寸。
//
// 三件事都由它负责：
//   - **不抖动**：请求发出后到窗口确认之前（inFlight）再来的切换一律忽略。
//     双击是两次快速点击，连点两下就是两次切换请求；不闩住的话
//     SetFullScreen(true/false) 会在同几帧里互相打断，macOS 上表现为窗口
//     抖两下、Linux 上表现为「点了没反应」。
//   - **恢复原尺寸与位置**：进入前记 Bounds()；确认退出后若当前 bounds 与
//     记下的不同（Wayland 合成器不还原、或用户在别的显示器上），SetBounds
//     补一次。Windows 的框架自己恢复 placement、macOS 的 AppKit 自己保留
//     frame，两处这个兜底都不会真的调用。
//   - **过渡**：每次接受的切换都把黑幕的淡出重新计时（见 fade）。
type videoFullScreen struct {
	full      bool // 窗口确认过的状态
	requested bool // 正在请求的目标
	inFlight  bool
	since     time.Time
	saved     mygo.Rectangle
	haveSaved bool
	fadeAt    time.Time
}

// toggle 请求切换全屏。返回 false 表示被闩住（过渡中）或没有窗口可用。
func (f *videoFullScreen) toggle(now time.Time, w VideoWindow) bool {
	if w == nil || f.inFlight {
		return false
	}
	next := !f.full
	if next {
		f.saved, f.haveSaved = w.Bounds(), true
	}
	f.requested, f.inFlight, f.since = next, true, now
	f.fadeAt = now
	w.SetFullScreen(next)
	return true
}

// exit 请求退出全屏（Esc）。窗口态时返回 false，调用方据此决定是否关窗。
func (f *videoFullScreen) exit(now time.Time, w VideoWindow) bool {
	if w == nil || f.full == false && !f.requested {
		return false
	}
	if f.inFlight || !f.full {
		return true // 已经在退：当作处理过
	}
	f.requested, f.inFlight, f.since = false, true, now
	f.fadeAt = now
	w.SetFullScreen(false)
	return true
}

// observe 读窗口的实际状态，处理确认、超时与退出后的尺寸恢复。
func (f *videoFullScreen) observe(now time.Time, w VideoWindow) {
	if w == nil {
		return
	}
	actual := w.IsFullScreen()
	if actual != f.full {
		f.full = actual
		f.inFlight = false
		f.requested = actual
		if !actual && f.haveSaved {
			// 平台自己还原时这里什么都不做（bounds 已经相等）。
			if b := w.Bounds(); b != f.saved {
				w.SetBounds(f.saved)
			}
			f.haveSaved = false
		}
		return
	}
	if f.inFlight && now.Sub(f.since) > videoFullScreenWait {
		// 窗口一直没确认（Wayland 合成器拒绝 / 平台不支持）：按实际状态收尾。
		f.inFlight = false
		f.requested = f.full
		if !f.full && f.haveSaved {
			f.haveSaved = false
		}
	}
}

// fade 是黑幕这一帧的不透明度：1 → 0，盖住窗口尺寸变化的那一下。
func (f *videoFullScreen) fade(now time.Time) float32 {
	if f.fadeAt.IsZero() {
		return 0
	}
	d := now.Sub(f.fadeAt)
	if d >= videoFullScreenFade {
		return 0
	}
	if d < 0 {
		return videoFullScreenFadeMax
	}
	return videoFullScreenFadeMax * (1 - float32(d)/float32(videoFullScreenFade))
}

func (f *videoFullScreen) fading(now time.Time) bool { return f.fade(now) > 0 }

// ---------------------------------------------------------------- 进度

// videoSeek 是视频窗进度条的状态。字段与主窗 App 的 SeekValue / wasHeld /
// SeekBusy / SeekStableAt 一一对应，决策也走同一个 progressPlan —— 两个窗口
// 的进度条语义必须一样（用户 2026-11 的明确要求）。
//
// 视频窗与主窗的唯一差别是 busy 的来源：音频引擎的 seek 有完成回调，视频的
// seek 没有。这里用「播放位置追上目标」或超时来收 busy（见 observe）。
type videoSeek struct {
	value     float64
	wasHeld   bool
	busy      bool
	target    float64
	hasTarget bool
	seekAt    time.Time
	stableAt  time.Time
}

// videoSeekReached 是「播放器已经追上目标」的判据（秒）。
const videoSeekReached = 1.5

// videoSeekWait 是等播放器追上的上限：超过它认为这次 seek 被丢弃了，
// 交还控制权（与主窗音频引擎 seek 失败时清 SeekBusy 同一个语义）。
const videoSeekWait = 3 * time.Second

// observe 在每一帧开头收掉已经落地的 seek：位置追上目标，或等得太久。
// 收掉时要记一次交接点，progressPlan 的 settle 会再挡一小段，避免滑块
// 在「落地那一帧」被播放位置拽一下。
func (s *videoSeek) observe(pos float64) {
	if !s.hasTarget {
		return
	}
	if abs(s.target-pos) <= videoSeekReached || time.Since(s.seekAt) >= videoSeekWait {
		s.hasTarget, s.busy = false, false
		s.stableAt = time.Now()
	}
}

// videoBusyConfirm / videoBusyRelease 是忙态的迟滞窗口。
//
// 为什么要迟滞：HLS / 网络播放的 buffering 位会在一两帧里来回翻（尤其 3 倍
// 速这种吃数据的场景）。忙态直接跟随它有两个可见后果 —— 播放键的图标在
// 「暂停」与圆环之间闪、控件条因为 holdChrome 反复淡入淡出（用户报的
// 「3 倍速时按钮闪动」）。进入要连续这么久才算，离开也要稳定这么久才放行。
const (
	videoBusyConfirm = 180 * time.Millisecond
	videoBusyRelease = 600 * time.Millisecond
)

// videoBusyState 把播放器报的忙态变成界面上稳定的一个值（迟滞，见上）。
type videoBusyState struct {
	shown PlayerBusy
	raw   PlayerBusy
	since time.Time
}

// wake 报告忙态迟滞还需要多少时间才该重算一次（0 表示不需要排帧）。
//
// 缓冲开始 / 结束都不一定带来新帧（卡住时画面不动），没有这一拍就会出现
// 「其实在缓冲、播放键却一直不转」或者「缓冲早就结束、圆环还在转」。
func (s *videoBusyState) wake(now time.Time) time.Duration {
	switch {
	case s.shown == PlayerBuffering && s.raw != PlayerBuffering:
		if left := videoBusyRelease - now.Sub(s.since); left > 0 {
			return left
		}
	case s.raw == PlayerBuffering && s.shown != PlayerBuffering:
		if left := videoBusyConfirm - now.Sub(s.since); left > 0 {
			return left
		}
	}
	return 0
}

// observe 推进一帧：raw 是播放器这一刻的状态（见 rawPlayerBusy），playing
// 表示播放器是否仍在播。暂停 / 片尾是**用户明确的意图**，忙态必须立刻放行
// （与 issue #42「暂停时 Player.Buffering() 恒 false」同一条），不能因为
// 上一段缓冲的迟滞再挂一个圆环；只有「还在播、缓冲位又抖回去」才走 release
// 窗口。进入缓冲则一律要连续 videoBusyConfirm。
func (s *videoBusyState) observe(now time.Time, raw PlayerBusy, playing bool) PlayerBusy {
	if raw != s.raw {
		s.raw, s.since = raw, now
	}
	if !playing {
		s.shown = raw
		return s.shown
	}
	if s.shown == PlayerBuffering {
		if raw != PlayerBuffering && now.Sub(s.since) >= videoBusyRelease {
			s.shown = raw
		}
		return s.shown
	}
	if raw == PlayerBuffering {
		if now.Sub(s.since) >= videoBusyConfirm {
			s.shown = PlayerBuffering
		}
		return s.shown
	}
	s.shown = raw
	return s.shown
}

// ---------------------------------------------------------------- 快捷键

// videoKeyAction 是视频窗里一个键要做的动作。
type videoKeyAction int

const (
	videoKeyNone videoKeyAction = iota
	videoKeyPlayPause
	videoKeyBack
	videoKeyForward
	videoKeyVolumeUp
	videoKeyVolumeDown
	videoKeyMute
	videoKeyFullScreen
	videoKeyExitFullScreen
	// videoKeyExit 是「退出视频播放」（关窗回主窗），不是退出应用。
	videoKeyExit
	videoKeyMinimize
	videoKeyQuit
)

// repeats 报告按住不放时是否连续执行。音量是**步进**（与原生 range 一致），
// 其余都是开关或一次性动作 —— 自动重复会让暂停/播放来回切、全屏反复进出。
func (a videoKeyAction) repeats() bool {
	return a == videoKeyVolumeUp || a == videoKeyVolumeDown
}

// VideoKeyBinding 是一条键位：注册用（外壳按它逐条挂 handler），也供测试
// 逐条核对「哪个键归谁」。
type VideoKeyBinding struct {
	Mods ui.Modifiers
	Key  ui.Key
}

// VideoKeyBindings 是视频窗监听的全部键位。主窗的 shortcuts.go 注册在**主窗
// 自己的 ui.Context** 上，而 mygo 的快捷键是每个窗口一份（ui/actions.go 的
// action.window + engine.actions），所以两套键互不可见：
//
//	键          视频窗（本表）        主窗（shortcuts.go）
//	空格        播放 / 暂停           播放 / 暂停（音频）
//	← →         倒退 / 前进 10s       上一集 / 下一集（视频窗开着时主窗 return）
//	↑ ↓         音量 ±5%              音量 ±5%（视频窗开着时主窗 return）
//	M           静音                  无
//	F           全屏                  无
//	Esc         退全屏 / 退出视频播放 关抽屉 / 关面板（视频窗开着时主窗转给 CloseVideo）
//	Cmd/Ctrl+W  最小化视频窗          最小化主窗
//	Cmd/Ctrl+Q  退出应用              退出应用
//
// 注意：表里唯一能退出应用的是 Cmd/Ctrl+Q（系统级，与 macOS 应用菜单同一个
// 动作）。它是**键盘**，不是按钮 —— 视频窗里没有任何一颗按钮能走到 quit()
// （退出应用只能从主窗发起，见 OnClose 的注释）。
//
// 结论：**焦点在视频窗时视频窗全胜**，因为主窗根本没收到这些键事件；唯一
// 跨窗口的是 macOS 原生菜单里的 Cmd+Q 加速键（应用级），它与视频窗自己的
// Cmd+Q 是同一个动作（退出），谁先到都一样。Esc 是唯一「同一个键在两个窗口
// 有不同含义」的一条，而两边不会同时收到它。
var VideoKeyBindings = []VideoKeyBinding{
	{0, ui.KeySpace},
	{0, ui.KeyLeft},
	{0, ui.KeyRight},
	{0, ui.KeyUp},
	{0, ui.KeyDown},
	{0, ui.KeyM},
	{0, ui.KeyF},
	{0, ui.KeyEscape},
	{ui.Cmd, ui.KeyW},
	{ui.Cmd, ui.KeyQ},
}

// videoKeyFor 把一次按键翻成动作。full 是全屏状态：Esc 在全屏时先退全屏，
// 窗口态时才关窗（原版 Esc 直接关视频浮层；原生版多了全屏，误关一整集的
// 代价比多按一次高，所以 Esc 分层：先退全屏、再关窗）。
func videoKeyFor(mods ui.Modifiers, key ui.Key, full bool) videoKeyAction {
	switch {
	case mods == ui.Cmd && key == ui.KeyW:
		return videoKeyMinimize
	case mods == ui.Cmd && key == ui.KeyQ:
		return videoKeyQuit
	case mods != 0:
		// 带别的修饰键（Cmd+←、Shift+Space…）不抢：留给系统 / 未来的输入。
		return videoKeyNone
	}
	switch key {
	case ui.KeySpace:
		return videoKeyPlayPause
	case ui.KeyLeft:
		return videoKeyBack
	case ui.KeyRight:
		return videoKeyForward
	case ui.KeyUp:
		return videoKeyVolumeUp
	case ui.KeyDown:
		return videoKeyVolumeDown
	case ui.KeyM:
		return videoKeyMute
	case ui.KeyF:
		return videoKeyFullScreen
	case ui.KeyEscape:
		if full {
			return videoKeyExitFullScreen
		}
		return videoKeyExit
	}
	return videoKeyNone
}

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
	hidden := c.WindowHidden().Get()
	t := v.Theme
	c.SetTheme(t.uiTheme())

	root := c.Root()
	root.Style(style.Background(style.Hex("#000000")))
	root.OnPointerMove(func(x, y float32) {
		v.ptrX.Set(x)
		v.ptrY.Set(y)
		// 指针移动要唤醒本窗（控件条浮出 / 自动隐藏重新计时）。
		v.initBridge().requestRebuild()
	}).OnHover(func(in bool) {
		v.ptrOver.Set(in)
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

	px, py, over := v.ptrX.Get(), v.ptrY.Get(), v.ptrOver.Get()
	// 指针是不是落在两条栏（或它们弹出的弹层）的矩形里，**按几何算**，
	// 不看命中测试。原因是一个正反馈环：alpha 一降 → 栏被 IgnoreInput →
	// Hovered 变假 → 不再 hold → alpha 继续降 → 冲到 0（按钮与滑块全部
	// 收不到输入，拖不动），随后指针事件又把 alpha 拉满 —— 看到的正是
	// 「整个 UI 闪 + 控件失效」。几何判定与 alpha 无关，环就断了。
	sz := c.Size().Get()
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
		gear := v.titleBar(t, alpha, full)
		v.controlBar(t, alpha, full)
		v.settingsPanel(t, gear)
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
	if v.ptrX == nil {
		v.ptrX, v.ptrY, v.ptrOver = ui.NewSignal(float32(0)), ui.NewSignal(float32(0)), ui.NewSignal(true)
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
		v.showVolume, v.showSpeed, v.showSettings, v.fs.inFlight:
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
func (v *VideoChrome) titleBar(t Theme, alpha float32, full bool) ui.Element {
	bar := ui.Row().Key("video-title-bar").Style(style.Position(style.Absolute), style.Left(videoInset), style.Right(videoInset), style.Top(videoInset), style.Height(videoChromeTitleH), style.Padding(0, videoPadX), style.Radius(videoChromeRadius), style.Align(style.Center), style.Gap(videoGap)).DragWindow()
	// 顶栏的 hairline 在**下沿**（对着画面的那条边）：一条 1px 低对比线，
	// 不靠更厚的玻璃建立层次。
	bar = t.videoTitleBar(bar)
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	bar.Style(ui.LiveOpacity(alpha))
	if alpha <= 0.01 {
		bar.IgnoreInput(true)
	}
	var gear ui.Element
	bar.Children(func() {
		// TODO(mygo 1.0): .TextColor(t.Ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(v.Title).Style(style.FontSize(videoFontTitle), style.FontWeight(style.Weight(videoTitleWeight)), style.TextColor(t.Ink), style.Grow(1), style.SingleLine(true), style.Ellipsis("…"))
		// 置顶排第一（最左）：它是窗口级动作，与主窗迷你模式的固定键同源。
		v.pinKey(t)
		// 弹幕：与设置面板里的「弹幕总开关」是同一个事实源（主窗落盘后
		// 同步回来）。主窗菜单与 macOS 菜单里的入口本轮已按用户要求移除。
		v.danmakuKey(t)
		// 设置：弹出视频窗内置设置面板（同一族：30×30、齿轮、同一套悬停态）。
		gear = v.settingsGearKey(t)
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
	v.barHover = v.barHover || bar.FocusWithin()
	return gear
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
		// 两个控件条弹层与设置面板是同一类东西：同一时刻只开一个。
		if v.showSettings {
			v.showSpeed, v.showVolume = false, false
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
			playerVolumePopover(t, b.Set, &v.showVolume, volumeSlot, &v.wasVolHeld,
				!b.ShowVolume, func() { b.Set.PersistVolume() })
		}
	})
	// 键盘焦点也算「在这条栏上」；指针位置已由 pointerInChrome 的几何判定
	// 计入（不再用 Hovered：那条路依赖 alpha，会与淡出互相拽着抖）。
	v.barHover = v.barHover || bar.FocusWithin()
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
			v.idle.touch(c.Now())
		},
		OnSpeedKey: func() {
			v.showSpeed = !v.showSpeed
			v.showVolume = false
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
	sz := c.Size().Get()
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

// ---------------------------------------------------------------- 动作

func (v *VideoChrome) togglePlay() {
	switch {
	case v.Pl == nil:
	case v.Pl.Playing():
		v.Pl.Pause()
	case v.Pl.Ended():
		v.Pl.Seek(0)
		v.Pl.Play()
		if v.OnReplay != nil {
			v.OnReplay()
		}
	default:
		v.Pl.Play()
	}
}

func (v *VideoChrome) seekTo(sec float64) {
	if v.Pl == nil {
		return
	}
	dur := v.Pl.Duration().Seconds()
	v.Pl.Seek(time.Duration(clampF(sec, 0, maxF64(dur, sec)) * float64(time.Second)))
}

// nudge 按 ← / → 走一步（原版的 10s）。
func (v *VideoChrome) nudge(delta float64) {
	if v.Pl == nil {
		return
	}
	target := v.Pl.Position().Seconds() + delta
	dur := v.Pl.Duration().Seconds()
	if dur > 0 && target > dur {
		target = dur
	}
	v.seek.value = clampF(target, 0, maxF64(dur, 0))
	v.seek.wasHeld = false
	// 键盘 seek 不走滑块：自己把 busy / 落点挂上，否则下一帧滑块会被
	// 旧位置拽回（与拖动松手后的等待同一条）。
	v.seek.target, v.seek.hasTarget = v.seek.value, true
	v.seek.busy, v.seek.seekAt = true, time.Now()
	v.seek.stableAt = time.Now()
	v.seekTo(target)
}

// toggleMute / setVolume 改的是共享设置；本窗口的监听会把新值落到播放器，
// 主窗的监听会把同一个值落到音频引擎 —— 两边不各写一套。
func (v *VideoChrome) toggleMute() { v.settings().ToggleMute() }

func (v *VideoChrome) setVolume(x float64) { v.settings().SetVolume(x) }

func (v *VideoChrome) nudgeVolume(delta float64) {
	v.setVolume(v.settings().Volume + delta)
}

func (v *VideoChrome) toggleFullScreen(now time.Time) {
	v.fs.toggle(now, v.Win)
}

// close 是「退出视频播放」：把动作交给调用方（关视频窗、回主窗、按
// video.RelayOnClose 决定是否续播音频）。这里**不碰** OnQuit：视频窗的任何
// 按钮都不能退出应用，退出应用只能从主窗发起。
func (v *VideoChrome) close() {
	if v.OnClose != nil {
		v.OnClose()
	}
}

func (v *VideoChrome) minimize() {
	if v.OnMinimize != nil {
		v.OnMinimize()
	}
}

// bindKeys 注册视频窗的快捷键。Esc 的语义按全屏状态分层（见 videoKeyFor）。
func (v *VideoChrome) bindKeys(full bool) {
	c := ui.Current()
	for _, b := range VideoKeyBindings {
		mods, key := b.Mods, b.Key
		ui.Shortcut(mods, key, func() {
			a := videoKeyFor(mods, key, full)
			if a == videoKeyNone {
				return
			}
			if c.ShortcutRepeated() && !a.repeats() {
				return
			}
			v.idle.touch(c.Now())
			v.do(a, c.Now())
		})
	}
}

// do 执行一个键位动作。
func (v *VideoChrome) do(a videoKeyAction, now time.Time) {
	switch a {
	case videoKeyPlayPause:
		v.togglePlay()
	case videoKeyBack:
		v.nudge(-videoSeekStep)
	case videoKeyForward:
		v.nudge(videoSeekStep)
	case videoKeyVolumeUp:
		v.nudgeVolume(videoVolumeStep)
	case videoKeyVolumeDown:
		v.nudgeVolume(-videoVolumeStep)
	case videoKeyMute:
		v.toggleMute()
	case videoKeyFullScreen:
		v.toggleFullScreen(now)
	case videoKeyExitFullScreen:
		// 设置面板开着时 Esc 先关面板（只关面板，不退全屏）。
		if v.showSettings {
			v.showSettings = false
			return
		}
		v.fs.exit(now, v.Win)
	case videoKeyExit:
		// 同上：面板开着时 Esc 只关面板 —— 调设置时误关一整集的代价太高。
		if v.showSettings {
			v.showSettings = false
			return
		}
		v.close()
	case videoKeyMinimize:
		v.minimize()
	case videoKeyQuit:
		if v.OnQuit != nil {
			go v.OnQuit()
		}
	}
}

// ---------------------------------------------------------------- 纯函数

// maxFloat32 是 float32 的两值取大（theme.go 的 minF 只有取小）。
func maxFloat32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

// maxF64 是 float64 的两值取大（clampF 的 hi 不能小于 lo）。
func maxF64(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// pointerInChrome 判断指针是否落在两条栏或它们的弹层里（窗口坐标）。
//
// 这是「不许淡出」的几何判据，替代 Hovered：Hovered 依赖 alpha（alpha 低于
// 0.01 时栏 IgnoreInput），而 alpha 又依赖 hold —— 两者互相拽会形成正反馈，
// 淡出途中按钮忽然收不到输入、滑块拖不动、整个 UI 闪烁。几何判定只看指针
// 与栏的位置关系，与当前不透明度无关。
//
// 留一圈外扩：栏的边缘是圆角 + 阴影，指针停在边缘上应该算「在里面」，
// 不然贴边悬停会反复进出。
func (v *VideoChrome) pointerInChrome(px, py, w, h float32) bool {
	if w <= 0 || h <= 0 {
		return false
	}
	lo := videoChromeLayoutFor(w)
	const slack float32 = 6
	near := func(x, y, bw, bh float32) bool {
		return px >= x-slack && px <= x+bw+slack && py >= y-slack && py <= y+bh+slack
	}
	// 顶栏
	if near(videoInset, videoInset, w-2*videoInset, videoChromeTitleH) {
		return true
	}
	// 控件条（两行布局更高）
	barH := videoChromeBarH
	if lo.TwoRows {
		barH = videoChromeBarTwoH
	}
	if near(videoInset, h-videoInset-barH, w-2*videoInset, barH) {
		return true
	}
	// 弹层（倍速 / 音量挂在控件条上方，设置面板挂在顶栏下方）的矩形由框架
	// 按 anchor 摆位，这里不去猜：它们开着时由 holdChrome 的 showSpeed /
	// showVolume / showSettings 兜住「不淡出」，本函数只管两条栏本身。
	return false
}
