package view

// 播放栏的**共享实现**：主窗底部播放栏与视频窗底部控件条用的是同一份代码，
// 靠 PlayerBarBind 这个「绑定目标」区分控制谁。
//
// 这不是把主窗那套复制一份改吧改吧：键的尺寸 / 圆角 / 材质 / 悬停过渡 /
// 按压手感 / tooltip / 焦点环、时间文本的字号字重、进度条的轨道与滑块绘制、
// 音量与倍速弹层，全部只有这里一份。两个窗口各自只提供：
//
//   - 一个 PlayerSettings 指针（共享设置：音量/静音/倍速/均衡/广告跳过）；
//   - 传输状态（播放中、位置、时长、缓冲、seek 回调）—— 各绑各的引擎；
//   - 少量开关（这一帧显示哪些键、弹层开着没有、有没有全屏键、热力数据）。
//
// **键的材质只有一套**（playerToolSurface / playerPlaySurface / playerRim）：
// 视频窗控件条压在 Panel 上也照用这套，hover 只换色值、不换层。唯一按底材
// 分叉的是「图标要不要那层白色 drop-shadow 副本」（OnPanel 时不要）——玻璃
// 播放栏背后是应用的背景，面板背后是视频画面；面板上那层白副本会变成一圈
// 白边，且 hover 时图标墨色在过渡、副本不动，看起来就是图标在闪。

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// PlayerTimelineInput 是进度条这一帧的输入结论。
type PlayerTimelineInput struct {
	Held    bool // 指针按住（拖动 / 按下）
	Changed bool // 框架本帧改了值（拖动或方向键）
	Cancel  bool // 按下被系统取消
}

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// PlayerTimelineBind 是一条播放进度条的绑定。主窗与视频窗共用 playerTimeline
// 的输入接线与绘制，只在 OnFrame 里跑各自的状态机：
//
//   - 主窗：progressPlan（拖动中停在目标值、seek 未落地时等、松手后回落）；
//   - 视频窗：直通播放器（拖动即 seek，松手跟随播放位置）。
type PlayerTimelineBind struct {
	Value    *float64
	Dark     bool
	Dur      float64
	Buffered float64
	Segments []Segment
	Chapters []float64
	Colors   rangeColors
	// SkinFor 是这一帧的轨道/滑块材质（按悬停态取）；nil 时按主题取
	// （主窗播放栏）。
	SkinFor func(hovered bool) rangeSkin
	// OnFrame 在框架应用输入之后调用；返回是否提交 seek 与滑块该停的值。
	OnFrame func(PlayerTimelineInput) (commit bool, value float64)
	// OnSeek 是提交 seek 的出口（主窗走 Act.Seek，视频窗直通播放器）。
	OnSeek func(sec float64)
	// Handle 可选：把这条滑块绑到一个 *ui.Element，调用方以后能用它查到
	// 轨道**布局出来的**矩形（弹幕热力就靠它对齐宽度，见 playerHeatPainter）。
	// 主窗传 &App.progressHandle，视频窗传 &VideoChrome.progressHandle ——
	// 两窗都绑，热力才都能量到自己的轨道。
	Handle *ui.Element
	// Bubble 是悬停时间气泡（主窗与视频窗都挂同一份）。
	Bubble *seekBubbleState
	// Live 非 nil 时填充与缓冲比例改在绘制期从进度信号读（引擎心跳只重绘
	// 进度条，不重建整窗）；拖动中仍用当帧的 *Value（指针落点不能有延迟）。
	Live *progressLive
	// Overlay 在轨道画完之后叠一层（可选钩子，默认不叠）。
	Overlay func(p *ui.Painter, r ui.Rect, rp rangePaint)
}

// playerTimeline 画一条播放进度条（外观与交互同主窗播放栏）。
func playerTimeline(b PlayerTimelineBind) ui.Element {
	if b.Value == nil {
		b.Value = new(float64)
	}
	hi := maxF64(b.Dur, 1)
	sb := app10().slider(fmt.Sprintf("timeline:%p", b.Value))
	// 不在拖动、也没有待处理的一次用户改动：把播放位置同步进滑块信号。
	// 拖动中（held）与松手那一帧（changed 尚未消费）都不能覆盖用户的落点。
	if !sb.held.Peek() && !sb.changed.Peek() {
		sb.sig.Set(*b.Value)
	}
	s := ui.SliderBase(sb.sig, 0, hi, ui.SliderOptions{Step: 0.1}).Style(style.Width(style.Fill), style.Height(timelineH), style.Padding(0, timelineInset, 0, timelineInset)).Label("播放进度")
	sb.attach(s)
	// 用户改值立即写进绑定值（拖动中 SeekValue 跟手，松手那次重建用它提交）；
	// 拖动期间主窗时间线岛不重建，滑杆由信号驱动重绘。
	s.OnChange(func() {
		*b.Value = sb.sig.Peek()
	})
	// 按 / 松手各请一次语义重建：时间线岛 key 的 dragSeek 翻面。
	s.OnPress(func(bool) {
		if c := ui.Current(); c != nil {
			c.Post(func() {})
		}
	})
	if b.Handle != nil {
		s.Ref(b.Handle)
	}
	s.Disabled(b.Dur <= 0).DimDisabled(false)
	if b.Dur <= 0 {
		s.Style(ui.LiveOpacity(progressDisabledOpacity))
	}
	focusOutline(s, 0, focusStudio)

	held := sb.held.Peek()
	canceled := sb.canceled.Peek()
	changed := sb.changed.Peek()
	sb.canceled.Set(false)
	sb.changed.Set(false)
	if held || changed {
		*b.Value = sb.sig.Peek()
	}

	commit, next := false, *b.Value
	if b.OnFrame != nil {
		commit, next = b.OnFrame(PlayerTimelineInput{Held: held, Changed: changed, Cancel: canceled})
	}
	*b.Value = next
	sb.sig.Set(next)
	if commit && b.OnSeek != nil {
		// 用用户放下的值提交（主窗的 progressPlan 已经把 next 夹好）。
		b.OnSeek(next)
	}

	frac := float32(0)
	if b.Dur > 0 {
		frac = float32(clampF(*b.Value/b.Dur, 0, 1))
	}
	var skin *rangeSkin
	if b.SkinFor != nil {
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		sk := b.SkinFor(sb.hover.Peek())
		skin = &sk
	}
	// 滑块缩放走 paint-only 的持久动画值；悬停态由滑杆桥的 hover 信号驱动，
	// 不靠 elHovered 请岛重建。
	hovered := sb.hover.Peek()
	thumbAnim := app10().elPoseAnim(s, "player-thumb-scale", "", rangeThumbScale(hovered, held), thumbScaleAnim)
	if reduceMotion() {
		thumbAnim.Jump(rangeThumbScale(hovered, held))
	}
	// 悬停现在只重绘不重建岛：滑块肿胀目标要跟着 hover 信号补一次 Animate。
	ui.Watch(func() bool { return sb.hover.Get() }, func(on, _ bool) {
		target := rangeThumbScale(on, sb.held.Peek())
		if reduceMotion() {
			thumbAnim.Jump(target)
		} else {
			thumbAnim.Animate(target, thumbScaleAnim)
		}
	})
	rp := rangePaint{
		Frac:         frac,
		Dark:         b.Dark,
		Buffered:     bufferedFrac(b.Buffered, b.Dur),
		Segs:         b.Segments,
		Dur:          b.Dur,
		ChapterMarks: b.Chapters,
		Hovered:      hovered,
		Held:         held,
		Colors:       b.Colors,
		Geom:         timelineGeom,
		Skin:         skin,
	}
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		if b.Bubble != nil {
			// 视图每帧重建：构建时元素的 Bounds 还是 0（本帧尚未布局），
			// 气泡要用「上一帧画出来的宽度」算比例。
			b.Bubble.seekBubbleTrackW = r.W
		}
		draw := rp
		// 拖动 / 待消费改动期间直接读滑杆当前信号：主窗拖动不再重建岛，
		// 指针移动只让这条 Effect 重绘进度条。
		heldNow, changedNow := sb.held.Peek(), sb.changed.Peek()
		draw.Held = heldNow
		draw.Hovered = sb.hover.Peek()
		if heldNow || changedNow {
			hi := maxF64(b.Dur, 1)
			draw.Frac = float32(clampF(sb.sig.Peek()/hi, 0, 1))
		} else if b.Live != nil {
			// 稳态（没按住 / 没待消费的改动）的填充与缓冲读进度信号：心跳只让
			// 这条 Effect 重绘进度条，整窗不重建。
			draw.Frac = b.Live.liveFrac()
			draw.Buffered = b.Live.liveBuffered()
		}
		draw.ThumbScale = thumbAnim.Peek()
		paintTimeline(p, r, draw)
		if b.Overlay != nil {
			b.Overlay(p, r, draw)
		}
	})
	ui.Effect(func() {
		thumbAnim.Get()
		sb.sig.Get()
		sb.held.Get()
		sb.hover.Get()
		s.Repaint()
	})
	if b.Live != nil {
		ui.Effect(func() {
			b.Live.watch()
			s.Repaint()
		})
	}
	if b.Bubble != nil {
		b.Bubble.draw(s, sb.px, sb.hover, b.Dur, 0)
	}
	return s
}

// seekBubbleState 是悬停时间气泡的文案与位置。主窗与视频窗各持一份，
// 绘制代码只有一份（drawSeekBubble）。
type seekBubbleState struct {
	seekBubbleTrackW float32
	seekBubbleLabel  string
	seekBubbleWidth  float32
	seekBubbleLeft   float32
}

// bubbleGeom 由指针 x、轨道宽 w 与总时长算出时间气泡的文案、盒宽与左边界。
func bubbleGeom(measure func(string) float32, dur float64, w, px float32) (label string, bw, left float32) {
	span := w - 2*timelineInset
	if span <= 0 {
		return "", 0, 0
	}
	ratio := clampF(float64((px-timelineInset)/span), 0, 1)
	label = fmtTime(dur * ratio)
	bw = seekBubbleWidth(measure, label)
	left = px - bw/2
	if left < 0 {
		left = 0
	}
	if maxLeft := w - bw; left > maxLeft {
		left = maxLeft
	}
	return label, bw, left
}

// draw 在进度条上方画 / 淡出时间气泡。语义见原 seekBubble：
// 文案与位置只在悬停时更新，移开后停在最后位置淡出。
//
// 悬停时位置/文案跟随滑块桥的指针信号 px（style.Dynamic + 响应式文本），
// 指针在进度条上移动只重绘气泡，不重建整窗；移开后 show 变假，冻结在最后
// 一次的取值上淡出。
func (st *seekBubbleState) draw(s ui.Element, px *ui.Signal[float32], hover *ui.Signal[bool], dur float64, w float32) {
	over := hover != nil && hover.Peek() && dur > 0
	if w <= 0 {
		w = st.seekBubbleTrackW
	}
	if w <= 0 {
		w = s.Bounds().W
	}
	measure := seekBubbleMeasure()
	// 气泡的动态几何取元素当前布局宽度（首帧布局后即可用）；st.seekBubbleTrackW
	// 只是主窗 Draw 里的上一帧快照，mini 没有这步更新。
	trackW := func() float32 {
		if ww := s.Bounds().W; ww > 0 {
			return ww
		}
		if st.seekBubbleTrackW > 0 {
			return st.seekBubbleTrackW
		}
		return w
	}
	if ww := trackW(); dur > 0 && ww-2*timelineInset > 0 {
		// 先用当前指针值初始化一次（测试在构建后直接读这些字段）。
		st.seekBubbleLabel, st.seekBubbleWidth, st.seekBubbleLeft = bubbleGeom(measure, dur, ww, px.Peek())
	}
	bw := st.seekBubbleWidth
	left := st.seekBubbleLeft
	th, tsh := textLineBox(seekBubbleFont, seekBubbleLH)
	s.Children(func() {
		box := ui.Box().Key("seek-bubble").
			Style(style.Position(style.Absolute), style.Left(left), style.Bottom(timelineH+6), style.Width(bw), style.Height(seekBubbleH), style.Align(style.Center), style.Justify(style.Center), style.Padding(seekBubblePadY, seekBubblePadX), style.Radius(seekBubbleRadius), style.Background(style.Hex("#ffffff").Alpha(0.86)), style.BorderWidth(seekBubbleBorder), style.BorderColor(style.Hex("#ffffff").Alpha(0.72)), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: seekBubbleTopHighlight(), Inset: true}, style.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.14)})).PassThrough(true)
		if dur > 0 {
			box.Style(style.Dynamic(func() style.Attr {
				l, bw2, left2 := bubbleGeom(measure, dur, trackW(), px.Get())
				st.seekBubbleLabel, st.seekBubbleWidth, st.seekBubbleLeft = l, bw2, left2
				return style.Of(style.Left(left2), style.Width(bw2))
			}))
		}
		target := float32(0)
		if over {
			target = 1
		}
		fade := app10().elPoseAnim(box, "seek-bubble-fade", "", target, seekBubbleFadeAnim)
		if reduceMotion() {
			fade.Jump(target)
		}
		box.Style(ui.LiveOpacity(fade))
		if hover != nil {
			ui.Watch(func() bool { return hover.Get() && dur > 0 }, func(on, _ bool) {
				target := float32(0)
				if on {
					target = 1
				}
				if reduceMotion() {
					fade.Jump(target)
				} else {
					fade.Animate(target, seekBubbleFadeAnim)
				}
			})
		}
		if dur > 0 {
			box.Children(func() {
				numericTextFunc(func() string {
					l, bw2, left2 := bubbleGeom(measure, dur, trackW(), px.Get())
					st.seekBubbleLabel, st.seekBubbleWidth, st.seekBubbleLeft = l, bw2, left2
					return l
				}).Style(style.FontSize(seekBubbleFont), style.FontWeight(650), style.Height(th), style.Translate(0, tsh), style.TextColor(style.Hex("#0f172a")))
			})
		}
	})
}

// PlayerKeyMetrics 是控件条键的尺寸令牌：播放 42 正圆、传输键 32 正圆、
// 设置键（音量 / 倍速 / 均衡 / 跳过 / 全屏）统一 34×32、时间列 56。
//
// 只有**一套**，主窗与视频窗共用：视频窗控件条就是这条播放栏，两窗的键不可能
// 再漂开（视频窗旧的 videoPanelKeys 已删）。结构体留着是为了把尺寸收在一处
// 文档化，绘制函数只读它、不写字面量。
//
// 2026-12-23：用户报视频窗底栏右侧几个键宽度不统一（倍速 40 明显更宽），
// 设置键全部收成同一个宽度 Wide（34），列宽也用同一个 ToolSlot（34），
// 不再有 40/34/32 混排。34 宽在 11px/700 下仍放得下最宽的「0.75x」（30px）。
type PlayerKeyMetrics struct {
	Key   float32 // 方形图标键的边长
	KeyR  float32 // 方形图标键的圆角
	Wide  float32 // 设置类键的统一宽度（音量/倍速/均衡/跳过/全屏 34）
	Play  float32 // 播放键边长（直径）
	PlayR float32 // 播放键圆角（RadiusPill 正圆）
	// TransportR 是传输键（上一集 / 下一集）的圆角：与播放键一样是 RadiusPill
	// 正圆，**不是**设置键那 8px 方角。458c170 把控件条抽到这里时，工具键统一
	// 成 KeyR，把传输键一起带成了方块（原版 #player 的 32×32 换集键是正圆）。
	TransportR float32
	// ToolSlot 是设置类键的列宽：与键同宽 34，键在列里居中，列间距就是行间距。
	ToolSlot     float32
	TransportGap float32
	TimeW        float32 // 时间码列宽（固定宽度）
	TimeSize     float32 // 时间码字号
}

// playerBarKeyMetrics 是播放栏那套尺寸（原版 #player 的 grid 列）。
//
// 这是**唯一**一套：主窗底部播放栏与视频窗控件条共用（用户 2026-11：
// 「视频窗控件条 == 主窗播放栏，只多一个全屏按钮」）。视频窗不再有自己的
// 键令牌（旧的 videoPanelKeys 已删）—— 两窗的键尺寸、列宽、时间列、图标
// 尺寸因此不可能再漂开。
var playerBarKeyMetrics = PlayerKeyMetrics{
	Key: 32, KeyR: Radius, Wide: 34,
	Play: 42, PlayR: RadiusPill, TransportR: RadiusPill,
	ToolSlot: 34, TransportGap: 6, TimeW: 56, TimeSize: 11,
}

// playerTransportRadius 是传输键（上一集 / 下一集）的圆角：两键同族、同尺寸
// （32×32），形状也只有**一个**来源 —— 键自己的 .Radius 与描边玩家 playerRim
// 都取这里的值，不会出现「键是圆的、描边还是方的」。
//
// 界面这一版传输列只画下一集（上一集是同一族的另一半，iconPrev 保留未上键）；
// 按名字取值是为了让测试能把两键一起钉住，也提醒后来者：加回上一集键时直接用
// 这个函数，不要再自己写圆角。
func playerTransportRadius(key string) float32 {
	if key == "prev" || key == "next" {
		return playerBarKeyMetrics.TransportR
	}
	return playerBarKeyMetrics.KeyR
}

// PlayerBusy 是播放键上的「忙」提示（issue #42）。它只影响播放键自己的
// 图标 / 文案 / accessibility busy 态，不占额外布局、不加遮罩或横幅。
//
// 主窗、迷你窗与原生视频窗共用这一套：主窗/迷你窗的值来自 App.playerBusy，
// 视频窗来自 VideoChrome.playerBusy（直接读播放器）。「加载中」是起播/首帧
// 还没到，「缓冲中」是播放已经建立、声卡/画面在等数据。
type PlayerBusy uint8

const (
	PlayerIdle PlayerBusy = iota
	PlayerLoading
	PlayerBuffering
)

// playerBusyTip 是忙态下播放键的 tooltip / accessibility 名称。加载中点击
// 不会「播放」（起播已经在路上），缓冲中点击仍然可以暂停，所以两条文案不同。
func playerBusyTip(b PlayerBusy) string {
	switch b {
	case PlayerLoading:
		return "加载中…"
	case PlayerBuffering:
		return "缓冲中 · 点击暂停"
	default:
		return ""
	}
}

// playerTip 是播放键这一帧的 tooltip / accessibility 名称：忙态优先，闲时
// 回到普通播放/暂停。主窗、迷你窗、视频窗都从这里取，避免各自再拼一遍。
func playerTip(playing bool, busy PlayerBusy) string {
	if busy != PlayerIdle {
		return playerBusyTip(busy)
	}
	return playTip(playing)
}

// 忙态圆环沿用 ringSpinner（原版 dialog-spin 的细环 + 顶弧，0.7s linear
// infinite），只换尺寸：播放键 42px 里用 18/2，迷你窗 28px 里用 16/2。
// 图标位本来就是固定尺寸的居中盒子，换成圆环不会改变播放键的几何。
const (
	playerBusyRingSize   float32 = 18
	playerBusyRingStroke float32 = 2
	miniBusyRingSize     float32 = 16
)

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// PlayerBarBind 是一次播放栏渲染的绑定目标快照。主窗与视频窗每帧各建一份，
// 然后调用同一组 playerTransportItems / playerTimelineItems /
// playerSettingsItems。字段全是值或回调，方便无头测试直接构造。
type PlayerBarBind struct {
	Theme Theme
	Set   *PlayerSettings

	// 传输（各自独立，互不镜像）
	Playing bool
	// Busy 是播放键的忙态（见 PlayerBusy）。PlayerIdle 时播放键与以前完全
	// 一样；忙时只把图标换成细圆环、把文案换成「加载中… / 缓冲中 · 点击暂停」，
	// 点击仍然下发 OnPlay（缓冲中必须能暂停；加载中由控制器忽略，避免去
	// Resume 旧引擎）。
	Busy      PlayerBusy
	OnPlay    func()
	HasSrc    bool
	Pos       float64
	Dur       float64
	Buffered  float64
	SeekValue *float64
	OnFrame   func(PlayerTimelineInput) (commit bool, value float64)
	OnSeek    func(sec float64)
	// TimelineHandle 可选：绑定该窗口的进度条元素（主窗 App.progressHandle /
	// 视频窗 VideoChrome.progressHandle）。弹幕热力用它取轨道真正的布局矩形，
	// 宽度才能与进度条一致。
	TimelineHandle *ui.Element
	// Bubble 是悬停时间气泡的状态（每帧复用同一份，不能新建）。
	Bubble *seekBubbleState
	// Live 非 nil 时两枚时间文本与进度条填充改由进度信号驱动（主窗 / 迷你窗：
	// 引擎 500ms 心跳只重绘那几处，不重建整窗）。视频窗为 nil（它有自己的
	// 节拍唤醒，文案直接取自绑定快照）。
	Live *progressLive
	// Timeline 允许调用方换掉材质 / 颜色；零值按主窗播放栏。
	TimelineSkinFor func(hovered bool) rangeSkin
	TimelineColors  *rangeColors
	TimelineOverlay func(p *ui.Painter, r ui.Rect, rp rangePaint)

	// 进度条上的数据。主窗有章节与预读；视频窗只有恰饭段。
	Segments []Segment
	Chapters []float64

	// 上一集 / 下一集。视频窗没有换集能力时 CanNext=false 并给出说明。
	NextTip string
	CanNext bool
	OnNext  func()

	// 弹层开关（各窗口自己的界面状态）
	ShowVolume  bool
	ShowSpeed   bool
	OnVolumeKey func()
	OnSpeedKey  func()

	// 这一帧显示哪些控件（窄窗渐进收纳）。
	ShowPos     bool
	ShowDur     bool
	ShowNext    bool
	ShowEQ      bool
	ShowSponsor bool

	// OnPanel 表示这条控件条压在视频窗的 Panel 上（浅色面板，不是播放栏那层
	// 半透明玻璃）。它只影响一件事：**不**在图标下再画一层播放栏的白色
	// drop-shadow 副本 —— 面板上那层白副本会变成一圈白边，hover 时图标墨
	// 色在 140ms 里过渡、白副本不动，看起来就是「图标在闪」。一颗键只画
	// 一层图标（用户 2026-11 报的播放 / 全屏键悬浮闪烁）。
	OnPanel bool

	// Heat 是弹幕热力条（nil 或 On=false 不画）。数据来自**同一个** cid 缓存，
	// 绘制只有 paintHeatBackdrop 一份：主窗与视频窗都传这一项。
	Heat *PlayerHeatBind
	// FullScreen 是控件条最后那颗全屏键（只有视频窗有；nil = 没有这一颗）。
	FullScreen *PlayerFullScreenBind
}

// PlayerFullScreenBind 是「视频窗唯一多出来的那颗键」的绑定：
// 主窗不传，视频窗传自己的全屏状态与切换回调。键本身（材质 / 尺寸 /
// 图标档 / 悬停与按压手感 / 焦点环）全部走播放栏那套，不另画。
type PlayerFullScreenBind struct {
	Full     bool
	OnToggle func()
}

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// PlayerHeatBind 是一条弹幕热力条的绑定。
//
// 主窗与视频窗用的是同一个 painter（playerHeatPainter → paintHeatBackdrop），
// 几何也只量一次：热力的横向范围 = 进度条**轨道**矩形，不是整条栏。
type PlayerHeatBind struct {
	On     bool
	Points []HeatPoint
	Dur    float64
	Dark   bool
	// Track 是这一帧进度条滑块的句柄：热力从它量出轨道矩形。
	Track *ui.Element
	// Painted 在绘制回调里写入实际画出的矩形（测试拿它断言几何）。
	Painted *ui.Rect
	// Version 变化时请一次整窗重绘（0.7.0 的局部重绘可能漏掉 Draw 层）。
	// Seen 是上一次请求对应的版本。
	Version uint64
	Seen    *uint64
}

// playerTimeText 画一枚播放栏时间标签（主窗与视频窗同一份字号/字重/颜色）。
func playerTimeText(t Theme, sec float64, size, width float32) {
	numericText(fmtTime(sec)).Style(style.FontSize(size), style.FontWeight(playerTimeWeight), style.TextColor(playerTimeInk(t)), style.Width(width), style.Shrink(0), style.LineHeight(18/size), style.TextAlign(style.Center), style.Align(style.Center), style.Justify(style.Center))
}

// playerTransportItems 画传输键：播放 + 下一集。视频窗的下一集没有目标
// （没有换集能力）时由 CanNext=false 置灰并给说明。
//
// 尺寸全部来自 playerBarKeyMetrics：主窗与视频窗是同一套（42 正圆 + 32）。
func playerTransportItems(b PlayerBarBind) {
	t := b.Theme
	m := playerBarKeyMetrics
	width := m.Play
	if b.ShowNext {
		width += m.TransportGap + m.Key
	}
	// TODO(mygo 1.0): .Width(width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(m.TransportGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(width), style.NoShrink(true), style.Gap(m.TransportGap), style.Align(style.Center)).Children(func() {
		tip := playerTip(b.Playing, b.Busy)
		// TODO(mygo 1.0): .Size(m.Play) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(m.PlayR) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		play := ui.ButtonBase().Key("play").Style(style.Width(m.Play), style.Height(m.Play), style.Radius(m.PlayR), style.Align(style.Center), style.Justify(style.Center)).
			Label(tip).Tooltip(tip).Busy(b.Busy != PlayerIdle)
		disablePlayerButton(play, !b.HasSrc)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		ap := app10()
		playHov, playPrs := playerButtons(play)
		playerPlaySurface(t, play, b.Playing, playHov, playPrs)
		playerPressPose(play)
		playerRimLive(t, play, m.PlayR, false, sheenKindPlay, b.Playing, playHov)
		play.Children(func() {
			if b.Busy != PlayerIdle {
				// 一颗键里只放一个指示器：忙时是细圆环，闲时才是播放/暂停图标。
				// ringSpinner 的 Loop 在「减少动态效果」下照常转（框架的既有
				// 策略：还在转＝还在忙，见 reduce.go）。
				ringSpinner(t.Blue, playerBusyRingSize, playerBusyRingStroke,
					"player-busy", 0, 0, 0, 0)
				return
			}
			ic := pick(b.Playing, iconPause, iconPlayOne)
			ink := playerPlayInk(t, b.Playing, playHov.Peek())
			// TODO(mygo 1.0): .TextColor(playerFadeColor(play, "player-play-ink", ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Opacity(playerDisabledIconOpacityFor(!b.HasSrc)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			iconInk := playerFadeColorLive(play, "player-play-ink", ink)
			watchPlayerInk(ap, playHov, play, "player-play-ink", func(on bool) style.Color {
				return playerPlayInk(t, b.Playing, on)
			})
			icon := ui.Icon(ic).Style(style.Width(playIconSize), style.Height(playIconSize), style.TextColor(iconInk), style.Opacity(playerDisabledIconOpacityFor(!b.HasSrc)), style.Translate(0.5, 0))
			if !b.OnPanel {
				// 玻璃播放栏才有这层白色压印；面板上它会让一颗键出现两层图标。
				playerIconShadowFn(icon, ic, 0, 1, playerPlayIconShadowInk, iconInk)
			}
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		play.OnClick(func() {

			if b.OnPlay != nil {
				b.OnPlay()

			}

		})

		if !b.ShowNext {
			return
		}
		nextText := b.NextTip
		if nextText == "" {
			nextText = nextTip()
		}
		// 传输键是正圆（原版 32×32 + border-radius: 999px）：圆角与描边同取
		// playerTransportRadius，键面与 rim 不会是两种形状。
		r := playerTransportRadius("next")
		// TODO(mygo 1.0): .Size(m.Key) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(r) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		next := ui.ButtonBase().Key("next").Style(style.Width(m.Key), style.Height(m.Key), style.Radius(r), style.Align(style.Center), style.Justify(style.Center)).
			Label(nextText).Tooltip(nextText)
		disablePlayerButton(next, !b.CanNext)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		nextHov, nextPrs := playerButtons(next)
		playerToolSurface(t, toolNext, next, false, nextHov, nextPrs)
		playerPressPose(next)
		playerRim(t, next, r, true, sheenKindStatic, false, false)
		next.Children(func() {
			ink := playerButtonInk(t, nextHov.Peek())
			// TODO(mygo 1.0): .TextColor(playerFadeColor(next, "player-next-ink", ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Opacity(playerDisabledIconOpacityFor(!b.CanNext)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			iconInk := playerFadeColorLive(next, "player-next-ink", ink)
			watchPlayerInk(ap, nextHov, next, "player-next-ink", func(on bool) style.Color {
				return playerButtonInk(t, on)
			})
			icon := ui.Icon(iconNext).Style(style.Width(nextIconSize), style.Height(nextIconSize), style.TextColor(iconInk), style.Opacity(playerDisabledIconOpacityFor(!b.CanNext)))
			if false && !b.OnPanel {
				playerIconShadowFn(icon, iconNext, 0, 1, playerIconShadowInk, iconInk)
			}
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		next.OnClick(func() {

			if b.CanNext && b.OnNext != nil {
				b.OnNext()

			}

		})
	})
}

// playerTimelineItems 画「当前时间 + 进度条 + 总时长」三列。主窗一行布局与
// 视频窗两行布局的第一行都调它；窄窗只收时间列，进度条始终在。时间列宽度与
// 字号由 playerBarKeyMetrics 给（56 / 11）—— 固定宽度 + 等宽数字，播放时
// 不左右跳。
func playerTimelineItems(b PlayerBarBind) {
	m := playerBarKeyMetrics
	if b.ShowPos {
		if b.Live != nil {
			playerTimeTextLive(b.Theme, b.Live.timeLive(), m.TimeSize, m.TimeW)
		} else {
			playerTimeText(b.Theme, b.Pos, m.TimeSize, m.TimeW)
		}
	}
	colors := rangeColorsFor(b.Theme)
	if b.TimelineColors != nil {
		colors = *b.TimelineColors
	}
	playerTimeline(PlayerTimelineBind{
		Value:    b.SeekValue,
		Dark:     b.Theme.Dark,
		Dur:      b.Dur,
		Buffered: b.Buffered,
		Segments: b.Segments,
		Chapters: b.Chapters,
		Colors:   colors,
		SkinFor:  b.TimelineSkinFor,
		OnFrame:  b.OnFrame,
		OnSeek:   b.OnSeek,
		Overlay:  b.TimelineOverlay,
		Bubble:   b.Bubble,
		Handle:   b.TimelineHandle,
		Live:     b.Live,
	})
	if b.ShowDur {
		if b.Live != nil {
			playerTimeTextLive(b.Theme, b.Live.durLive(), m.TimeSize, m.TimeW)
		} else {
			playerTimeText(b.Theme, b.Dur, m.TimeSize, m.TimeW)
		}
	}
}

// playerSettingsItems 画「设置类」键：音量 / 倍速 / 均衡 / 跳过广告，再在
// 最后接上全屏键（只有视频窗的绑定里有它）。音量与倍速两列的句柄回填给
// 调用方（弹层挂在列上）。这些键都读写 PlayerSettings，由各自窗口的监听把
// 值下发到引擎 —— 这就是「改一边另一边立刻反映」的接线点。
//
// 均衡键由 ShowEQ 控制：主窗传 true；视频窗**不传**（false），因为原生视频的
// PCM 在系统媒体框架内部就送去声卡，本仓库的均衡器拿不到那路采样 —— 一颗
// 永远不生效的键在控件条里就是死入口（用户 2026-11 裁决：直接去掉）。
// 共享的 EQ 值本身不动，主窗照常读写。
//
// 全屏键是**两个窗口控件集合的唯一差别**：视频窗 = 主窗 + 全屏 − 均衡。它
// 在同一个函数里、用同一套键材质画出来（见 playerFullScreenKey），主窗不传
// 绑定就没有它。
//
// volumeSlot / speedSlot 是**回填出口**（列元素，弹层挂在列上），所以是
// `*ui.Element` 而不是值：`go tool mygo migrate-ui` 会建议改成值，但这里要的
// 是「把这一帧建出来的列交回去」，传值拿不到。
func playerSettingsItems(b PlayerBarBind, volumeSlot, speedSlot *ui.Element) {
	m := playerBarKeyMetrics
	*volumeSlot = playerSlot(m.ToolSlot, m.Key, func() { playerVolumeKey(b) })
	*speedSlot = playerSlot(m.ToolSlot, m.Key, func() { playerSpeedKey(b) })
	if b.ShowEQ {
		playerSlot(m.ToolSlot, m.Key, func() { playerEQKey(b) })
	}
	if b.ShowSponsor {
		playerSlot(m.ToolSlot, m.Key, func() { playerSponsorKey(b) })
	}
	if b.FullScreen != nil {
		playerSlot(m.ToolSlot, m.Key, func() { playerFullScreenKey(b) })
	}
}

// playerFullScreenKey 是全屏键：视频窗控件条比主窗播放栏多的**唯一**一颗键。
//
// 形状 / 材质 / 悬停与按压手感 / 焦点环 / 图标档全部与主窗的工具键同一套
// （playerToolSurface + playerPressPose + playerRim）；全屏时换「退出全屏」
// 图标并给出激活态。图标取自应用那套 icon-park 定义（state.go 的
// iconFullScreen / iconExitFullScreen），不在视频窗里另画。
func playerFullScreenKey(b PlayerBarBind) {
	t := b.Theme
	m := playerBarKeyMetrics
	fs := b.FullScreen
	ic, tip := iconFullScreen, "全屏"
	if fs.Full {
		ic, tip = iconExitFullScreen, "退出全屏"
	}
	// TODO(mygo 1.0): .Size(m.Key) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(m.KeyR) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	btn := ui.ButtonBase().Key("fullscreen").Style(style.Width(m.Wide), style.Height(m.Key), style.Radius(m.KeyR), style.Align(style.Center), style.Justify(style.Center)).
		Role(ui.RoleToggleButton).Label(tip).Tooltip(tip).Checked(fs.Full)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	ap := app10()
	fsHov, fsPrs := playerButtons(btn)
	playerToolSurface(t, toolFullScreen, btn, fs.Full, fsHov, fsPrs)
	playerPressPose(btn)
	playerRim(t, btn, m.KeyR, true, sheenKindStatic, fs.Full, false)
	btn.Children(func() {
		ink := playerToolInk(t, toolFullScreen, fs.Full, fsHov.Peek())
		// TODO(mygo 1.0): .TextColor(playerFadeColor(btn, "player-fullscreen-ink", ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		iconInk := playerFadeColorLive(btn, "player-fullscreen-ink", ink)
		watchPlayerInk(ap, fsHov, btn, "player-fullscreen-ink", func(on bool) style.Color {
			return playerToolInk(t, toolFullScreen, fs.Full, on)
		})
		icon := ui.Icon(ic).Style(style.Width(fullScreenIconSize), style.Height(fullScreenIconSize), style.TextColor(iconInk))
		if !b.OnPanel {
			playerIconShadowFn(icon, ic, 0, 1, playerIconShadowInk, iconInk)
		}
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	btn.OnClick(func() {

		if fs.OnToggle != nil {
			fs.OnToggle()

		}

	})
}

// playerVolumeKey 是音量列：点开音量弹层。与主窗播放栏同一颗键（设置键
// 统一 34×32、圆角 Radius、图标 20）。
func playerVolumeKey(b PlayerBarBind) {
	t := b.Theme
	m := playerBarKeyMetrics
	set := b.Set
	// TODO(mygo 1.0): .Size(m.Key) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(m.KeyR) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	btn := ui.ButtonBase().Key("volume").Style(style.Width(m.Wide), style.Height(m.Key), style.Radius(m.KeyR), style.Align(style.Center), style.Justify(style.Center)).
		Role(ui.RoleDisclosure).Label("音量").Tooltip("音量").Expanded(b.ShowVolume)
	disablePlayerButton(btn, !b.HasSrc)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	ap := app10()
	volHov, volPrs := playerButtons(btn)
	playerToolSurface(t, toolVolume, btn, b.ShowVolume, volHov, volPrs)
	playerPressPose(btn)
	playerRim(t, btn, m.KeyR, true, sheenKindStatic, false, false)
	muted := set.Muted || set.Volume <= 0
	btn.Children(func() {
		ic := volumeIconFor(muted)
		ink := playerToolInk(t, toolVolume, b.ShowVolume, volHov.Peek())
		// TODO(mygo 1.0): .TextColor(playerFadeColor(btn, "player-volume-ink", ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Opacity(playerDisabledIconOpacityFor(!b.HasSrc)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		iconInk := playerFadeColorLive(btn, "player-volume-ink", ink)
		watchPlayerInk(ap, volHov, btn, "player-volume-ink", func(on bool) style.Color {
			return playerToolInk(t, toolVolume, b.ShowVolume, on)
		})
		icon := ui.Icon(ic).Style(style.Width(volumeIconSize), style.Height(volumeIconSize), style.TextColor(iconInk), style.Opacity(playerDisabledIconOpacityFor(!b.HasSrc)))
		if !b.OnPanel {
			playerIconShadowFn(icon, ic, 0, 1, playerIconShadowInk, iconInk)
		}
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	btn.OnClick(func() {

		if b.OnVolumeKey != nil {
			b.OnVolumeKey()

		}

	})
}

// playerSpeedKey 是倍速列：显示当前倍速，点开档位菜单。宽度与其它设置键
// 同为令牌的 Wide（34，11px/700 下最宽的「0.75x」约 30px），高度与圆角同档。
func playerSpeedKey(b PlayerBarBind) {
	t := b.Theme
	m := playerBarKeyMetrics
	set := b.Set
	tip := speedTip(set.Speed)
	// TODO(mygo 1.0): .Size(m.Wide) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(m.KeyR) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	btn := ui.ButtonBase().Key("speed").Style(style.Width(m.Wide), style.Height(m.Key), style.Radius(m.KeyR), style.Align(style.Center), style.Justify(style.Center)).
		Role(ui.RoleDisclosure).Label(tip).Tooltip(tip).Expanded(b.ShowSpeed)
	disablePlayerButton(btn, !b.HasSrc)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	ap := app10()
	spdHov, spdPrs := playerButtons(btn)
	playerToolSurface(t, toolSpeed, btn, b.ShowSpeed, spdHov, spdPrs)
	playerPressPose(btn)
	playerRim(t, btn, m.KeyR, true, sheenKindStatic, false, false)
	btn.Children(func() {
		ink := playerToolInk(t, toolSpeed, b.ShowSpeed, spdHov.Peek())
		speedInk := playerFadeColorLive(btn, "player-speed-ink", ink)
		watchPlayerInk(ap, spdHov, btn, "player-speed-ink", func(on bool) style.Color {
			return playerToolInk(t, toolSpeed, b.ShowSpeed, on)
		})
		numericText(speedLabel(set.Speed)).Style(style.FontSize(11), style.FontWeight(700), style.TextColor(speedInk))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	btn.OnClick(func() {

		if b.OnSpeedKey != nil {
			b.OnSpeedKey()

		}

	})
}

// playerEQKey 是第 7 列（34px 宽，与其它设置键同宽）：音量均衡开关。只在主窗出现（视频窗的
// ShowEQ 为 false，见 playerSettingsItems）：这颗键改的是共享设置，由主窗的
// 监听落到 internal/media 的音频引擎。
func playerEQKey(b PlayerBarBind) {
	t := b.Theme
	m := playerBarKeyMetrics
	set := b.Set
	tip := eqTip(set.EQ)
	on := set.EQ
	// TODO(mygo 1.0): .Size(m.Wide) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(m.KeyR) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	btn := ui.ButtonBase().Key("eq").Style(style.Width(m.Wide), style.Height(m.Key), style.Radius(m.KeyR), style.Align(style.Center), style.Justify(style.Center)).
		Role(ui.RoleToggleButton).Label(tip).Tooltip(tip).Checked(on)
	disablePlayerButton(btn, !b.HasSrc)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	eqOn := on
	ap := app10()
	eqHov, eqPrs := playerButtons(btn)
	playerToolSurface(t, toolEq, btn, eqOn, eqHov, eqPrs)
	playerPressPose(btn)
	playerRim(t, btn, m.KeyR, true, sheenKindStatic, false, false)
	btn.Children(func() {
		ink := playerToolInk(t, toolEq, eqOn, eqHov.Peek())
		// TODO(mygo 1.0): .TextColor(playerFadeColor(btn, "player-eq-ink", ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Opacity(playerDisabledIconOpacityFor(!b.HasSrc)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		iconInk := playerFadeColorLive(btn, "player-eq-ink", ink)
		watchPlayerInk(ap, eqHov, btn, "player-eq-ink", func(hoverOn bool) style.Color {
			return playerToolInk(t, toolEq, eqOn, hoverOn)
		})
		icon := ui.Icon(iconEQ).Style(style.Width(eqIconSize), style.Height(eqIconSize), style.TextColor(iconInk), style.Opacity(playerDisabledIconOpacityFor(!b.HasSrc)))
		if !b.OnPanel {
			playerIconShadowFn(icon, iconEQ, 0, 1, playerIconShadowInk, iconInk)
		}
	})
	btn.OnClick(func() {
		set.SetEQ(!set.EQ)
	})
}

// playerSponsorKey 是第 8 列（34px 宽，与其它设置键同宽）：跳过赞助片段开关。状态点与 tooltip
// 读共享设置里的 SponsorStatus / Count / Reason —— 视频窗与主窗同一份。
func playerSponsorKey(b PlayerBarBind) {
	t := b.Theme
	m := playerBarKeyMetrics
	set := b.Set
	// TODO(mygo 1.0): .Size(m.Wide) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(m.KeyR) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	btn := ui.ButtonBase().Key("sponsor").Style(style.Width(m.Wide), style.Height(m.Key), style.Radius(m.KeyR), style.Align(style.Center), style.Justify(style.Center)).
		Role(ui.RoleToggleButton).Label(sponsorTip()).Tooltip(sponsorTip()).Checked(set.Sponsor)
	playerToolSurface(t, toolSponsor, btn, set.Sponsor, nil, nil)
	playerPressPose(btn)
	playerRim(t, btn, m.KeyR, true, sheenKindStatic, false, false)
	btn.Children(func() {
		ink := playerToolInk(t, toolSponsor, set.Sponsor, false)
		// TODO(mygo 1.0): .TextColor(playerFadeColor(btn, "player-sponsor-ink", ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		iconInk := playerFadeColorLive(btn, "player-sponsor-ink", ink)
		icon := ui.Icon(iconSponsor).Style(style.Width(eqIconSize), style.Height(eqIconSize), style.TextColor(iconInk))
		if !b.OnPanel {
			playerIconShadowFn(icon, iconSponsor, 0, 1, playerIconShadowInk, iconInk)
		}
		// TODO(mygo 1.0): .Background(sponsorDotColor(set.SponsorStatus)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(style.Hex("#ffffff").Alpha(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		dot := ui.Box().Style(style.Width(6), style.Height(6), style.Radius(RadiusPill), style.Position(style.Absolute), style.Right(3), style.Top(3), style.Background(sponsorDotColor(set.SponsorStatus)), style.BorderWidth(1), style.BorderColor(style.Hex("#ffffff").Alpha(0.75))).
			Tooltip(sponsorStatusTitle(set.SponsorStatus,
				pick(set.Sponsor, set.SponsorCount, 0), set.SponsorReason))
		dot.PassThrough(true)
	})
	btn.OnClick(func() {
		set.SetSponsor(!set.Sponsor)
	})
}

// ---------------------------------------------------------------- 弹层

// playerSpeedPopover 是倍速弹层（主窗与视频窗共用）。columns > 0 时按网格
// 排（视频窗窄，7 个档位一行放不下）；0 表示主窗那一条横排。
func playerSpeedPopover(t Theme, set *PlayerSettings, show *bool, anchor ui.Element, columns int, justOpened bool) ui.Element {
	var panel ui.Element
	// 注意：不能在 AttachTo 之前先建 ui.Row()/ui.Column() 当占位。那会往当前
	// 上下文（播放栏设置岛的 group）里塞进一个空的流式子节点，flex 行按它多算
	// 一个 8px gap —— 主窗打开倍速弹层时进度条就被挤短 8px（用户报的「进度条
	// 被压缩掉一点点」）。面板必须只在 AttachTo 的 layer 回调里创建。
	ui.AttachTo(anchor, ui.Placement{Side: ui.SideLeft, Align: style.Center, Offset: speedPopoverEdgeGap}, func(p ui.Element) {
		dir := style.Horizontal
		if columns > 0 {
			dir = style.Vertical
		}
		panel = p.Style(style.Direction(dir), style.Padding(4), style.Gap(2), style.Radius(speedPopoverRadius), style.Shadow(style.BoxShadow{X: 0, Y: pick[float32](t.Dark, 10, 8), Blur: 24, Spread: 0, Color: style.Hex("#0f172a").Alpha(pick[float32](t.Dark, 0.14, 0.12))}), style.Align(style.Center))
		border := playerPopoverBorder(t, style.Hex("#ffffff").Alpha(0.72))
		panel = playerPopoverMaterial(t, panel,
			border,
			playerPopoverVeil(t, style.Hex("#ffffff").Alpha(0.82)), speedPopoverBlur)
		panel = applyInsetShadows(panel, playerPopoverInsets(t))
		panel = popoverRing(panel, speedPopoverRadius, speedPopoverSheen(t), border)
		// 打开它的那一次点击会落在弹层之外（弹层这一帧才建出来），不能当成
		// 「点外面关闭」，否则一开就关（justOpened 由调用方按点击前的状态给）。
		if !justOpened {
			panel.OnPressOutside(func() {
				if show != nil {
					*show = false
				}
			})
		}
		panel.Children(func() {
			build := func(opt float64) {
				playerSpeedOption(t, set, opt, func() {
					set.SetSpeed(opt)
					if show != nil {
						*show = false
					}
				})
			}
			if columns <= 0 {
				for _, opt := range speedOptions {
					build(opt)
				}
				return
			}
			// 网格：每行 columns 个，行内仍用主窗那颗档位胶囊。
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i := 0; i < len(speedOptions); i += columns {
				end := i + columns
				if end > len(speedOptions) {
					end = len(speedOptions)
				}
				row := speedOptions[i:end]
				ui.Row().Style(style.Gap(2)).Children(func() {
					for _, opt := range row {
						build(opt)
					}
				})
			}
		})
	})
	return panel
}

// playerSpeedOption 画一颗倍速档位胶囊（原版 .player-speed-option）。
func playerSpeedOption(t Theme, set *PlayerSettings, opt float64, onPick func()) {
	active := abs(opt-set.Speed) < 0.001
	b := ui.ButtonBase().Key(fmt.Sprintf("rate-%v", opt)).
		Style(style.MinWidth(36), style.Padding(4, 8), style.Radius(8), style.Align(style.Center), style.Justify(style.Center)).Label(speedLabel(opt))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if active {
		b.Style(style.Background(t.Blue.Alpha(0.16)))
	} else {
		b.Style(style.Hover(style.Background(t.Blue.Alpha(0.10))))
	}
	b.Children(func() {
		numericText(speedLabel(opt)).Style(style.FontSize(11), style.FontWeight(650), style.TextColor(pick(active, t.Blue, playerSpeedOptionInk(t))))
	})
	b.OnClick(func() {
		onPick()
	})
}

// playerVolumePopover 是音量弹层（主窗与视频窗共用）：静音键 + 音量条。
// onRelease 在拖动提交时调用一次（落盘），held 是各自的「上一帧是否按住」。
func playerVolumePopover(t Theme, set *PlayerSettings, show *bool, anchor ui.Element, held *bool, justOpened bool, onRelease func()) ui.Element {
	lift := playerPopoverLiftSpec(t)
	var panel ui.Element
	// 1.0 的弹层定位不吃 Margin：间距用 Placement.Offset 给（同迷你窗
	// volumePopoverAt）。此前写 Margin 时弹层贴着锚点（间距被吞），
	// 与测试按 edgeGap 算的几何差 10px。
	ui.AttachTo(anchor, ui.Placement{Side: ui.SideLeft, Align: style.Center, Offset: volumePopoverEdgeGap}, func(p ui.Element) {
		panel = p.Style(style.Direction(style.Horizontal), style.Origin(1, 0.5), style.Width(volumePopoverW), style.Height(volumePopoverH), style.Padding(0, volumePopoverPadR, 0, volumePopoverPadL), style.Radius(volumePopoverRadius), style.Shadow(style.BoxShadow{X: lift.X, Y: lift.Y, Blur: lift.Blur, Spread: lift.Spread, Color: lift.C}), style.Gap(volumePopoverGap), style.Align(style.Center))
		border := playerPopoverBorder(t, t.GlassBorder)
		panel = playerPopoverMaterial(t, panel,
			border,
			playerPopoverVeil(t, style.Hex("#ffffff").Alpha(0.34)), volumePopoverBlur)
		panel = applyInsetShadows(panel, playerPopoverInsets(t))
		panel = popoverRing(panel, volumePopoverRadius, volumePopoverSheen(t), border)
		if _, ok := volumePopoverEnter(); ok {
			// 视图每帧重建，Enter 会让面板每帧重新入场（停在 opacity 0）：
			// 入场进度改由跨帧动画值驱动（justOpened 起 0 → 1），paint-only。
			anim := ui.Animation{Duration: volumePopoverEnterDuration, Ease: ui.CubicBezier(0.23, 1, 0.32, 1)}
			enter := app10().elPoseAnim(panel, "volume-popover-enter", "", 1, anim)
			if justOpened {
				enter.Jump(0)
				enter.Animate(1, anim)
			} else {
				enter.Jump(1)
			}
			panel.Style(ui.LiveOpacity(enter), ui.LivePose(ui.AnimatedPose{Scale: enter}))
			// Scale 目标区间是 .96 → 1：用 LivePose 的 scale 语义（0 为未设置，
			// 这里不能直接用 enter，改为 Dynamic 里按 enter 算）。
			panel.Style(style.Dynamic(func() style.Attr {
				t := enter.Get()
				if t >= 0.999 {
					return style.Of()
				}
				return style.Scale(volumePopoverEnterScale + (1-volumePopoverEnterScale)*t)
			}))
		}
		if !justOpened {
			panel.OnPressOutside(func() {
				if show != nil {
					*show = false
				}
			})
		}
		panel.Children(func() {
			muted := set.Muted || set.Volume <= 0
			mute := ui.ButtonBase().Key("volume-mute").Style(style.Width(volumeMuteSize), style.Height(volumeMuteSize), style.Radius(RadiusSmall), style.Align(style.Center), style.Justify(style.Center)).Role(ui.RoleToggleButton).Label(pick(muted, "取消静音", "静音")).
				Tooltip(pick(muted, "取消静音", "静音")).Checked(muted)
			playerMuteSurface(t, mute, muted)
			playerPressPose(mute)
			playerRim(t, mute, RadiusSmall, false, sheenKindStatic, false, false)
			mute.Children(func() {
				ic := volumeIconFor(muted)
				// TODO(mygo 1.0): .TextColor(playerMuteInk(t, muted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				iconInk := playerMuteInk(t, muted)
				icon := ui.Icon(ic).Style(style.Width(16), style.Height(16), style.TextColor(iconInk))
				if false {
					playerIconShadowFn(icon, ic, 0, 1, playerIconShadowInk, iconInk)
				}
			})
			mute.OnClick(func() {
				set.ToggleMute()
			})

			sb := app10().slider("volume")
			// 先消费用户的改动、再按状态回种：反过来会把拖动值盖掉
			// （changed 还没读，信号已被状态回写，改动丢失）。
			if sb.changed.Peek() {
				sb.changed.Set(false)
				// PlayerSettings 是 App 的嵌入字段（a.Volume 就是 set.Volume）：
				// 先写 a.Volume 再 SetVolume 会因「值没变」早退、监听器不响，
				// 视频窗的播放器收不到新音量。只走 SetVolume。
				set.SetVolume(sb.sig.Peek())
			}
			if !sb.held.Peek() {
				sb.sig.Set(set.Volume)
			}
			sl := ui.SliderBase(sb.sig, 0, 1).Style(style.Grow(1), style.Height(timelineH), style.Padding(0, timelineInset, 0, timelineInset)).Label("音量滑块")
			sb.attach(sl)
			// 用户改值立即写回共享设置，不靠岛重建搬运；拖动期间只重绘滑杆。
			sl.OnChange(func() {
				sb.changed.Set(false)
				set.SetVolume(sb.sig.Peek())
			})
			// 按 / 松手各请一次语义重建（设置岛 key 的 dragVol 翻面），拖动中
			// 不重建；松手那次顺手落盘（下方 held 下降沿沿用）。
			sl.OnPress(func(bool) {
				if c := ui.Current(); c != nil {
					c.Post(func() {})
				}
			})
			focusOutline(sl, 0, focusStudio)
			drag := sb.held.Peek()
			sl.Draw(func(p *ui.Painter, r ui.Rect) {
				paintRangeBar(p, r, rangePaint{
					Frac:    float32(sb.sig.Peek()),
					Hovered: sb.hover.Peek(),
					Held:    sb.held.Peek(),
					Dark:    t.Dark,
					Colors:  rangeColorsFor(t),
					Geom:    volumeGeom,
				})
			})
			ui.Effect(func() {
				sb.sig.Get()
				sb.held.Get()
				sb.hover.Get()
				sl.Repaint()
			})
			if held != nil {
				if *held && !drag && onRelease != nil {
					onRelease()
				}
				*held = drag
			}
		})
	})
	return panel
}

// ---------------------------------------------------------------- 布局参数
