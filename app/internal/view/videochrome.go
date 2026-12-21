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
	"time"

	"github.com/egoist/mygo"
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

	// Qualities / Quality / OnQualityPick 是设置面板里的清晰度档位（见
	// videoquality.go）：列表由主窗按当前稿件 + 账号权限实际能拿到的 AVC
	// 轨道下发（internal/bilibili 的 videoQualities），Quality 是当前选中的
	// qn；点某一档走 OnQualityPick 回主窗换源，成功后由主窗回写实际档位
	// （Manager.SetVideoQuality）。
	Qualities     []QualityOption
	Quality       int
	OnQualityPick func(qn int)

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
	// volPopoverOpen 记音量弹层上一帧是否开着（justOpened 判据）。
	volPopoverOpen bool
	// showSettings 表示顶栏齿轮键弹出的**设置面板**展开着（见
	// videosettings.go）。展开期间控件条不自动隐藏（holdChrome）。
	showSettings bool
	// showQuality 表示顶栏清晰度快捷按钮弹出的下拉菜单展开着（见
	// videoquality.go）；qualityAnchor 是这一帧那颗按钮（弹层的锚点）。
	showQuality     bool
	gearAnchor      ui.Element
	qualityAnchor   ui.Element
	qualityOff      float32
	qualityViewH    float32
	qualityContentH float32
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
