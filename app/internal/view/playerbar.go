package view

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 播放栏（原版 #player）：固定底部、高 56、单行。
//
//	#player .player-controls {
//	    height: 56px; padding: 0 18px;
//	    grid-template-columns: 80px 56px minmax(0,1fr) 56px 34px 40px 34px 40px;
//	    gap: 8px; border-top: 1px solid var(--player-border);
//	    background-color: var(--player-surface);
//	}
//
// 列依次是：传输键（播放 42 + 下一集 32）/ 当前时间 / 进度 / 总时长 /
// 音量 / 倍速 / 均衡 / 跳过赞助。原版没有封面和标题 —— 那些在主区。
func (a *App) playerBar() {
	t := a.Theme
	playerBarEdge(t)
	// 控件本身来自 playerbar_shared.go：与视频窗控件条是同一份代码，只是这里
	// 的绑定目标是音频引擎（见 appPlayerBind）。热力条也是同一份（playerHeatPainter
	// + paintHeatBackdrop），数据是本窗的热力桶。
	heat := a.heatBarBind()
	// 音量弹层（共享实现）读的是 PlayerSettings.Muted/Volume，主窗的开关在
	// App.Muted/Volume 上 —— 每帧把主窗状态同步进设置，两个窗口才一致。
	// PlayerSettings 是 App 的嵌入字段：a.Volume/a.Muted 与设置对象是同一份
	// 内存，两窗天然一致；写入走 SetVolume/SetMuted（它们负责下发播放器）。

	// 播放栏：原版这里是 backdrop-filter: blur(20px) saturate(1.4) 的一层玻璃。
	// 用框架的 Liquid Glass 而不是自铺半透明白 —— 玻璃自带边缘折射与 1px 描光
	// （原版那套 inset 亮线/暗线是在手搓同一件事）。深色时段还要给玻璃染上
	// --player-surface 的烟熏色（见 playerBarTint）。
	//
	// 高度 56，本身仍是普通流式元素；Shell 把它整条套进一个贴底的 absolute 盒里
	// （原版 #player 是 position: fixed，不占文档流 —— 主区因此能探到它背后，
	// 见 homeStage 的高度说明）。单独渲染时（无头测试）它就从 y=0 开始。
	// 热力与顶边共用同一个 Draw：Draw 只能存一个 paintFn，先画热力再画
	// 1px 顶边，顶边才不会被热力层覆盖（覆盖后热力看起来像溢出了播放栏）。
	bar := playerBarPaint(t, applyShadowsIn(
		playerBarMaterial(t,
			ui.Column().Style(style.Width(style.Fill), style.Height(PlayerBarHeight), style.NoShrink(true))),
		// 原版 --player-shadow 的前两层 inset 内影（顶缘内高光 + 下缘内
		// 暗线），逐值见 playerBarShadowInsets。框架玻璃的边缘 1px 描光
		// 是不论上下缘的折光，顶不到这些值、也没有那条下缘暗线。
		playerBarShadowInsets(t, false),
		// 原版 --player-shadow 的第三层：向**上**投到内容区的一道淡影，
		// 随时段变化（深色更淡）。见 playerBarShadowSpec。
		[]shadowSpec{playerBarShadowSpec(t, false)}),
		t.PlayerBorder, playerHeatPainter(heat))
	// `background-image` 的整面洗光 + 顶边 1px（原版 border-top）都由
	// playerBarPaint 的 Draw 画：Draw 在元素自身的背景/材质之后、**所有子
	// 元素之前**；Absolute 子盒却在本元素的所有流式子元素之后绘制。进度条
	// 的时间胶囊（Absolute，挂在进度条滑块下）向上伸出栏顶 10px，正好被
	// Absolute 的顶边切在胶囊腰部（用户报「时间文字腰部被一条线分割」）。
	// Draw 同样不占布局，内容区保持完整 56px。
	// 控件本身来自 playerbar_shared.go：与视频窗控件条是同一份代码，
	// 只是这里的绑定目标是音频引擎（见 appPlayerBind）。
	bar.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.Padding(0, 18), style.Gap(8), style.Align(style.Center)).Children(func() {
			a.island(islandPlayerTransport, true, a.playerTransportKey, func() {
				playerTransportItems(a.appPlayerBind())
			})
			a.island(islandPlayerTimeline, true, a.playerTimelineKey, func() {
				playerTimelineItems(a.appPlayerBind())
			})
			// 后四列：列宽 34/40/34/40，按钮 32×32（原版 grid 列）。
			// 音量 / 倍速这两列记下句柄：弹层挂在这两列上。
			a.island(islandPlayerSettings, true, a.playerSettingsKey, a.playerBarSettingsIsland)
		})
	})
}

// playerBarSettingsIsland 是播放栏设置区（音量/倍速/均衡/跳过）及其两枚弹层
// 的子岛：弹层锚在设置区里建出的列上，因此和这排键一起常驻/重建。
func (a *App) playerBarSettingsIsland() {
	b := a.appPlayerBind()
	var volumeSlot, speedSlot ui.Element
	playerSettingsItems(b, &volumeSlot, &speedSlot)
	// 倍速 / 音量弹层：与视频窗共用同一份弹层实现。
	if a.ShowSpeed {
		playerSpeedPopover(a.Theme, &a.PlayerSettings, &a.ShowSpeed, speedSlot, 0, !b.ShowSpeed)
	}
	if a.ShowVolume {
		// 主窗播放栏弹在音量列上方并右对齐：原先挂在音量列左侧时 184px 的
		// 面板会横盖进度条右段（宽窗里看着像进度条被压缩了一截）。上方悬浮
		// 不遮时间轴；播放栏贴在窗口底部，自动翻转会把它放到栏上沿之外。
		playerVolumePopover(a.Theme, &a.PlayerSettings, &a.ShowVolume, volumeSlot,
			ui.Placement{Side: ui.SideTop, Align: style.End, Offset: volumePopoverAboveGap},
			&a.wasVolHeld, a.volumePopoverJustOpened(), func() {
				if a.Act.PersistVolume != nil {
					a.Act.PersistVolume(a.Volume)
				}
			})
	} else {
		a.volumePopoverClosed()
	}
}

// playerBarEdge 画播放栏上沿那 10px 的滚动边缘效果（原版 `#player::before`
// 那条 `linear-gradient(to bottom, transparent, var(--player-edge-fade))`）。
//
// 常态走框架的 `glass.ScrollEdge`（macOS 26+ 的软边缘淡出）：它会在背后内容
// 滚到栏下时淡出/结霜，栏体上沿才不会是一条硬切线。
//
// **但「减少透明度」下不能用它**（用户 2026-11-11 实测「底部播放器栏的按钮
// 完全看不见颜色」）：`glass.ScrollEdge.PaintMaterial` 在
// `Preferences().ReduceTransparency` 下直接把 `Background` 的 alpha 拉成 255
// 并 `FillRadii` 铺满**整块**（plugins/glass/edge.go），而这一块的高度是
// 「栏高 + 10」、又是绝对定位、在绘制顺序上排在播放栏**之后** —— 于是它把
// 整条播放栏（含所有按钮）盖成一块不透明色（实测 `#475569`）。
//
// 这个分支的本质是「原版用渐变让背后透出来」，而「减少透明度」的语义正是
// 不要透出来 —— 两者本来就矛盾。所以那里改回**自绘一条真正的渐变**：效果比
// 框架的淡出弱（没有背景采样），但不会遮住任何东西 —— 用户明确说「效果差点
// 没问题，但是完全看不见肯定不对」。
func playerBarEdge(t Theme) {
	playerBarEdgeLayer(PlayerBarHeight, PlayerBarPad, t.PlayerEdgeFade)
}

// playerBarEdgeLayer 是上面那个效果的**共用实现**：主窗与迷你窗各给一组
// 「栏高 / 上方留出的淡出高度 / 淡出色」，其余完全一致。
//
// 抽出来是因为两处踩的是同一个坑（见 playerBarEdge 的说明）：迷你播放栏也
// 用了 glass.ScrollEdge，在「减少透明度」下同样会被整块刷成不透明，盖住
// 迷你窗的切曲 / 音量键。
func playerBarEdgeLayer(barHeight, pad float32, ink style.Color) {
	c := ui.Current()
	edge := ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(barHeight+pad), style.NoShrink(true)).PassThrough(true)
	if !c.Preferences().ReduceTransparency {
		// 淡出色用 --player-edge-fade（浅蓝 24%），不是 --player-surface ——
		// 后者是个不透明的蓝灰，淡出来是一条明显的灰带。
		// Bottom: true = 「栏在元素的底部、效果好从栏向上生」；
		// 方向搞反会变成向下淡出（一条硬边）。
		edge.Material(glass.ScrollEdge{Background: ink, Bottom: true})
		return
	}
	// 减少透明度：自绘「上透明 → 下 edge-fade」的渐变，只占顶部 pad 那一段。
	// 高度仍取「栏高 + pad」，但渐变只在顶端 pad 内完成，下面全透明。
	// 原版这一层很淡；实底上再压一道更淡的，保持「栏顶不是硬切线」。
	ink.A = uint8(float32(ink.A) * 0.6)
	edge.Draw(func(p *ui.Painter, r ui.Rect) {
		p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: pad},
			ui.LinearGradient{
				Angle: 180,
				Stops: []ui.GradientStop{
					{At: 0, Color: ink.Alpha(0)},
					{At: 1, Color: ink},
				},
			}, 0)
	})
}

// playerBarTint keeps the original time-of-day hue with a thinner veil.
// Explicit dark appearance uses a navy tint, and the transparency slider
// makes either one lighter. Reduced Transparency keeps an opaque surface.
// The veil keeps four tenths of the CSS token (glassPaneVeil), then scales
// with the window transparency on the stronger pane curve: the user asked for
// more backdrop than the original .36 / smoked .16, while the control fills
// and the rim keep the bar readable.
var playerBarTint = func(t Theme) style.Color {
	if t.ReducedTransparency {
		return t.PlayerSurface
	}
	return t.glassPaneTint(t.PlayerSurface.Alpha(glassPaneVeil), "#101c2d", glassPaneVeilDark)
}

// playerBarMaterial 给出播放栏（主窗 + mini）那一层的材质。默认是框架
// Liquid Glass（背后模糊 + 边缘折射 + 1px 描光，两层用同一个 glassLayer
// 计数）。
//
// 但桌面要求「减少透明度」时（原版 `@media (prefers-reduced-transparency:
// reduce)` 的 `html:root #player .player-controls { backdrop-filter: none }`），
// 原版整条撤掉 `backdrop-filter`，播放栏就变成一块**不透明的 #e6edf4 面**
// （--player-surface）。继续用 Liquid Glass 会采样背后内容，与「不透明」
// 正好相反，所以这里换成一块实底 Box：底色 = Theme.PlayerSurface
// （withReduceTransparency 已把它覆写成 #e6edf4），且不再算 backdrop。
// 该分支的顶缘内高光白 .72 由 playerBarShadowInsets 一并给出（与常态玻璃
// 那条同走一套 inset 接线，不再在这里内联）。
//
// 除底色外原版还给这一层铺 `background-image`（见 playerBarSheen 的说明），
// 它由 playerBarPaint 叠在玻璃之上、子元素之下。
//
// 声明成 var（可换桩）便于无头测试做反证：换桩记录「有没有人被套上 glass」，
// 断言偏好为真时播放栏不再走框架玻璃路径。
var playerBarMaterial = func(t Theme, b ui.Element) ui.Element {
	if t.ReducedTransparency {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		return b.Style(style.Background(t.PlayerSurface))
	}
	// 原版 #player .player-controls：backdrop-filter blur(20px) + 底色
	// --player-surface + background-image 洗光。三层都由 cssGlass 按 CSS 的
	// 绘制顺序铺（模糊 → 底色 → 洗光），不再用 glass.Glass（Regular 把背景的
	// 黑抬到 54%，浅色下整条栏发白、背后的背景透不出来）。
	return b.Material(cssGlassLayer(liquidBlurRadius, playerBarTint(t), playerBarSheen(t), t.glassPaneSheenFade()))
}

// playerBarSheen 是播放栏**本体**这一帧该铺的 `background-image`（原版
// `#player .player-controls { background-image: var(--player-sheen,
// var(--glass-sheen-static)) }`；mini 那条 `body.mini-mode #player .player-controls`
// 是同一条声明加 `!important`）。
//
// 这是「音量 / 倍速弹层的整面洗光」那一批的同族遗漏：按钮族（`::before`）、
// 两层弹层都逐层接上了，唯独**面积最大的播放栏本体**一直只由框架 Liquid Glass
// 的边缘折光承担 —— 玻璃只有 1px 描光，没有 CSS 那条铺满整面的渐变，于是
// 栏体左上（径向中心在 22% -5%）少了一圈白、右上到右下也少了那道 170° 的斜向
// 洗光，整条栏比原版平一档。
//
// 三个分支与 CSS 的层叠逐值对应：
//
//	浅色时段  --player-sheen 未定义 → 落到兜底 --glass-sheen-static（sheenGlass）
//	烟熏玻璃  --player-sheen 被覆写成径向 120%×90% @18% -20% 白 .2 +
//	          线性 170deg 白 .055（sheenDark）——它盖过兜底
//	减少透明度 --player-sheen: none → background-image 整条撤掉（返回 nil）
//
// 声明成 var 便于测试换桩反证（同 volumePopoverSheen 的手法：返回 nil = 这一帧
// 不铺洗光）。
var playerBarSheen = func(t Theme) *sheenBaked {
	if t.ReducedTransparency {
		return nil
	}
	if t.Dark {
		return sheenDarkBaked
	}
	return sheenGlassBaked
}

// playerBarPaint 画原版 `#player .player-controls` 那条 `border-top: 1px` 顶边。
//
// 洗光（`background-image`）已挪进 playerBarMaterial 的材质层（见 cssGlass）：
// CSS 里 background-image 排在 background-color 之上、inset box-shadow 之下，而
// 材质正是画在 inset 内影之前的。
//
// 顶边留在 Draw 里是有原因的（见 TestPlayerBarTopBorderUnderChildren）：Draw 在
// 元素自身的背景 / 材质之后、**所有子元素之前**，而 Absolute 子盒在本元素的
// 流式子元素之后绘制 —— 进度条的时间胶囊（Absolute）向上伸出栏顶 10px，会被
// Absolute 的顶边切在胶囊腰部（用户报「时间文字腰部被一条线分割」）。
//
// topBorder 为透明时不画顶边（mini 的 1px 顶边是单独的子盒，见 miniPlayerBar）。
// before 在顶边之前画（弹幕热力），与顶边共用同一个 Draw。
var playerBarPaint = func(t Theme, b ui.Element, topBorder style.Color, before func(*ui.Painter, ui.Rect)) ui.Element {
	if topBorder.A == 0 && before == nil {
		return b
	}
	return b.Draw(func(p *ui.Painter, r ui.Rect) {
		if before != nil {
			before(p, r)
		}
		if topBorder.A != 0 {
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 1}, topBorder, 0)
		}
	})
}

// playerBarShadowSpec 是播放栏向**上**投到内容区的那道淡影（原版
// `#player .player-controls` 与 `body.mini-mode #player .player-controls`
// box-shadow 的第三层）。原版四个组合各不相同：
//
//	主窗浅色  0 -10px 28px rgba(15,23,42,.05)
//	主窗深色  0 -10px 28px rgba(15,23,42,.045)  （烟熏玻璃 --player-shadow）
//	mini 浅色 0 -10px 22px rgba(15,23,42,.05)   （mini 规则里的兜底值）
//	mini 深色 0 -10px 28px rgba(15,23,42,.045)  （--player-shadow 盖过兜底）
//
// 前两层 inset 高光/暗线由 playerBarShadowInsets 逐值补上（框架玻璃的边缘
// 描光顶不到原版那两条值、也没有下缘暗线），这里只补外投影。此前两层播放栏
// 一律写死 `0 -10px 28px .05`，
// mini 浅色的 22px 与深色时段的 .045 两个差异都丢了。声明成 var 便于测试换桩。
// 减少透明度时原版把第三层换成 `0 -8px 20px rgba(15,23,42,.04)`（更紧、
// 更淡，且与主窗 / mini 无关）。
var playerBarShadowSpec = func(t Theme, mini bool) shadowSpec {
	if t.ReducedTransparency {
		return shadowSpec{0, -8, 20, 0, shadowInk.Alpha(0.04)}
	}
	alpha := float32(0.05)
	if t.Dark {
		alpha = 0.045
	}
	blur := float32(28)
	if mini && !t.Dark {
		blur = 22
	}
	return shadowSpec{0, -10, blur, 0, shadowInk.Alpha(alpha)}
}

// playerBarShadowInsets 是播放栏 box-shadow 的**前两层 inset 内影**（原版
// `#player .player-controls` 与 `body.mini-mode #player .player-controls`
// box-shadow 的前两条 `inset`）。原版四个组合各不相同：
//
//	主窗浅色  inset 0 1px 1px rgba(255,255,255,.88) / inset 0 -1px 1px rgba(15,23,42,.05)
//	主窗深色  inset 0 1px 0 rgba(255,255,255,.24)   / inset 0 -1px 0 rgba(15,23,42,.08)
//	mini 浅色 inset 0 1px 1px var(--glass-highlight)（白 .9） / inset 0 -1px 1px rgba(15,23,42,.04)
//	mini 深色 与主窗深色同（--player-shadow 盖过 mini 兜底）
//
// 高对比（prefers-contrast: more）块**不改** --player-shadow，所以它按上面的
// 时段组合取值；减少透明度块则把整条换成 `inset 0 1px 0 rgba(255,255,255,.72)`
// 单层（原版该块只声明了顶层白、没有下缘暗线）。
//
// 此前只有减少透明度分支画了顶层白（且内联在 playerBarMaterial 里），常态
// 三层播放栏完全没接这两条 —— 框架玻璃的边缘 1px 描光是不论上下缘的折光，
// 顶不到 .88 / .24 / .9 的高光，也**没有**原版那条下缘内暗线。这里按四个
// 组合逐值补上（layers 声明成 var 便于测试换桩：传 nil/黑影即退回「只靠框架
// 描光」做反证）。
var playerBarShadowInsets = func(t Theme, mini bool) []shadowSpec {
	if t.Mode == "dark" {
		return []shadowSpec{{0, 1, 2, 0, style.Hex("#bad8ee").Alpha(.10)}, {0, -1, 1, 0, shadowInk.Alpha(.08)}}
	}
	if t.ReducedTransparency {
		return []shadowSpec{{0, 1, 0, 0, style.Hex("#ffffff").Alpha(0.72)}}
	}
	if t.Dark {
		return []shadowSpec{
			{0, 1, 0, 0, style.Hex("#ffffff").Alpha(0.24)},
			{0, -1, 0, 0, shadowInk.Alpha(0.08)},
		}
	}
	if mini {
		return []shadowSpec{
			{0, 1, 1, 0, style.Hex("#ffffff").Alpha(0.90)},
			{0, -1, 1, 0, shadowInk.Alpha(0.04)},
		}
	}
	return []shadowSpec{
		{0, 1, 1, 0, style.Hex("#ffffff").Alpha(0.88)},
		{0, -1, 1, 0, shadowInk.Alpha(0.05)},
	}
}

// 减少透明度（`@media (prefers-reduced-transparency: reduce)`）下播放栏相关的
// 实色令牌。原版的各条覆写：
//
//	html:root #player .player-controls .player-button::before {
//	    background-color: rgba(248,251,254,.88); background-image: none; }
//	html:root #player .player-controls .player-eq-button[data-active]::before,
//	...sponsor[data-active] / volume[data-open] / speed[data-open]::before {
//	    background-color: #d9eef9; }
//	html:root #player .player-volume-popover,
//	html:root #player .player-speed-popover {
//	    background-color: #e6edf4; background-image: none; }
//	html:root #player .player-speed-option { color: #334155; }
//
// 关键特异度：通用 `.player-button::before` 规则是 (1,3,2)，压过键的基态
// (1,1,1)、深色基态 (1,2,2)、悬停 (1,3,1) 与 `:active` (1,2,1)；四个激活键
// 的 `::before` 另有一条 (1,4,2) 抬成 #d9eef9。所以减少透明度下**所有**
// 键面（含播放键 / 静音键）都是白 .88 实底，只有四个激活键是 #d9eef9，
// 且整条 `background-image` 被撤掉（不再铺 ::before 光泽）。
const (
	// rtButtonFill 是减少透明度下键面 ::before 的实底 rgba(248,251,254,.88)。
	rtButtonFillA    = 0.88
	rtButtonFillHex  = "#f8fbfe"
	rtButtonActive   = "#d9eef9"
	rtPopoverSurface = "#e6edf4"
	rtSpeedOptionInk = "#334155"
)

// rtButtonFill 返回减少透明度下键面实底。active 为真表示该键处于「激活 / 打开」
// （EQ / 恰饭激活、音量 / 倍速弹层打开），走 #d9eef9；否则白 .88。
func rtButtonFill(active bool) style.Color {
	if active {
		return style.Hex(rtButtonActive)
	}
	return style.Hex(rtButtonFillHex).Alpha(rtButtonFillA)
}

// buttonSurface 给按钮上「半透明填充」材质：半透明底 + 1px 玻璃边 +
// inset 顶部高光 + 一点点外投影，状态差异只体现在底色（激活 / 悬停用各自的
// Tint，常态用 --liquid-bg）。
//
// **这不是 Backdrop 真玻璃**：原版这些按钮的 CSS（`#player .player-button`、
// HeroUI Tabs、`.up-follow-btn` …）只有 `background` / `border` / `box-shadow`，
// 没有 `backdrop-filter`——按钮浮在播放栏（那层才是有 blur 的真玻璃）之上。
// 之前用 `glass.Glass{}`（Backdrop 后处理）给每个按钮多算一次 backdrop，
// macOS 上每次按钮一个 render pass + 重读目标，一排按钮就是十几次——
// 与卡片同一个坑（见 renderCard 的注释），也是抽屉每帧 backdrop 数目
// 居高不下的另一半。填充分法与原版一致，观感不变。
func buttonSurface(b ui.Element, active, hovered bool, activeTint, hoverTint style.Color) ui.Element {
	fill := style.Hex("#ffffff").Alpha(0.22) // --liquid-bg
	switch {
	case active && activeTint.A > 0:
		fill = activeTint
	case hovered && hoverTint.A > 0:
		fill = hoverTint
	}
	// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	return b.Style(style.Background(fill), style.BorderWidth(1), style.BorderColor(style.Hex("#ffffff").Alpha(0.55)), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: style.Hex("#ffffff").Alpha(0.55), Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 7, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.045)}))
}

// playerFadeAnim 是原版 `#player .player-button` 的
// `transition: color/background-color/border-color 140ms ease`：底色 / 描边 /
// 墨色此前都是瞬时切换（悬停时键面「啪」地换色），这里按原版补上 140ms
// 过渡。box-shadow 也带 140ms，但 mygo 的阴影没有逐通道动画通道，这轮只补
// 三条色值（内高光/投影随底色当帧切换，过渡期里差一帧级，远小于此前整面
// 跳色）。CSS `ease` = CubicBezier(0.25, 0.1, 0.25, 1)，与 navIconBgAnim 同源
// （时长不同：工具键族是 140ms，不是导航族的 180ms）。
var playerFadeAnim = ui.Animation{
	Duration: 140 * time.Millisecond,
	Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1),
}

// playerFadeColor 返回这颗键这一帧该用的色值（带 140ms ease 过渡）。拆成
// var 便于测试：AnimateColor 在目标变化的那一帧返回**上一帧的颜色**
// （曲线 t=0），直接铺目标色会瞬时跳变——测试可换成「瞬时铺色」的桩做
// 反证。key 在同一颗键内须唯一。
//
// 桌面要求减少动态效果时原版对 `#player .player-button` / 音量弹层 /
// 滑杆拇指写了 `transition: none`（globals.css 的 prefers-reduced-motion
// 块），这里直接铺目标色（当帧到位）。
var playerFadeColor = func(b ui.Element, key string, target style.Color) style.Color {
	if reduceMotion() {
		return target
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	// 通道按元素分开：播放栏一排按钮共用一套通道时，悬停一颗会让别的键
	// 也跟着染，而目标变了又互相顶掉（按钮颜色动画永远不落定）。
	return app10().elAnimColor(b, key, "", target, playerFadeAnim)
}

// playerFadeColorLive 是 playerFadeColor 的 paint-only 版本：返回一个读
// 颜色动画值的函数，交给 style 的颜色属性后，140ms 过渡只重绘不重建整窗。
var playerFadeColorLive = func(b ui.Element, key string, target style.Color) func() style.Color {
	if reduceMotion() {
		return func() style.Color { return target }
	}
	v := app10().elAnimColorLive(b, key, "", target, playerFadeAnim)
	return func() style.Color { return v.Get() }
}

// playerFadeInkLive 是深色时段墨色映射的 paint-only 版本：颜色动画值读出
// 后再过 Theme.text（深色模式把浅色墨换成主题墨）。
func playerFadeInkLive(t Theme, b ui.Element, key string, target style.Color) func() style.Color {
	f := playerFadeColorLive(b, key, target)
	return func() style.Color { return t.text(f()) }
}

// 烟熏玻璃（深色）时段对播放栏按钮的调参，逐值取自原版 globals.css 的
// `html:is([data-time-of-day="midnight"|"predawn"|"dusk"|"evening"|"latenight"])`
// 块。深色块只覆写**基态**：hover 规则特异度 (1,3,0)、:active (1,3,0)、
// [data-active]:hover (1,4,0) 都高过它的 (1,2,1)，所以在深色时段悬停 / 按下
// 仍按浅色值走；只有激活态（EQ / 恰饭 / 音量·倍速展开）原版另给了深色值。
const (
	playerDarkFillA         float32 = 0.085 // .player-button::before 白 .085
	playerDarkBorderA       float32 = 0.15  // border-color 白 .15
	playerDarkInsetA        float32 = 0.22  // inset 0 1px 0 白 .22
	playerDarkShadowA       float32 = 0.05  // 0 2px 7px rgba(15,23,42,.05)
	playerDarkActiveFillA   float32 = 0.16  // [data-active]/[data-open]::before rgba(125,211,252,.16)
	playerDarkActiveBorderA float32 = 0.42  // border-color rgba(125,211,252,.42)
	playerDarkActiveInsetA  float32 = 0.32  // inset 0 1px 0 白 .32
	playerDarkActiveGlowA   float32 = 0.12  // 0 2px 9px rgba(2,132,199,.12)
	playerPlayDarkFillA     float32 = 0.24  // .player-play-button::before rgba(224,242,254,.24)
	playerPlayDarkBorderA   float32 = 0.48  // border-color rgba(224,242,254,.48)
	playerPlayDarkInsetA    float32 = 0.46  // inset 0 1px 1px 白 .46
)

// playerToolKey 标识一排工具键里的哪一颗。颜色函数需要知道键的身份，因为
// 原版 `@media (prefers-contrast: more)` 块里只有 EQ / 恰饭的**激活态**被
// 单独重声明为蓝调（它们的 `[data-active]` 规则 (1,2,0) 输给高对比那条通用
// `.player-button` 规则 (1,3,1)）；音量 / 倍速的 `[data-open]` 没有被重声明，
// 所以高对比下反而跟普通键一样走灰蓝（原版如此，照抄）。
type playerToolKey int

const (
	toolNext playerToolKey = iota
	toolVolume
	toolSpeed
	toolEq
	toolSponsor
	// toolFullScreen 是视频窗控件条的最后那颗全屏键（主窗没有）。它走与
	// 其它工具键完全相同的材质 / 墨色 / 悬停过渡，不另开一套颜色。
	toolFullScreen
)

// hcBlueActive 报告这颗键的激活态在原版高对比块里被单独重声明为蓝调。
func (k playerToolKey) hcBlueActive(active bool) bool {
	return active && (k == toolEq || k == toolSponsor)
}

// 高对比（`prefers-contrast: more`）下 `.player-button` 的描边 / 墨色。原版：
//
//	html:root #player .player-controls .player-button {
//	    border-color: rgba(51, 65, 85, 0.44); color: #1e293b; }
//
// 这条特异度 (1,3,1) 压过通用基态、tool 规则、`[data-playing]`、
// `[data-open]`、悬停、烟熏玻璃基态（都 ≤(1,3,0)/(1,2,1)），所以在高对比下
// 几乎所有 `.player-button`（播放 / 下一集 / 音量 / 倍速 / 均衡 / 恰饭 / 静音）
// 的基态与悬停态都收成这一对值；底 / 内高光 / 投影不受影响（原版这条只写
// border-color 与 color）。**两个例外**：① EQ / 恰饭的激活态被高对比块用
// (1,4,1) 单独重声明为蓝调（见 playerHCActive*）；② 播放键的「播放中悬停」
// 那条 (1,4,0) 也高过这条，仍走浅色悬停的蓝 .40 / #0369a1。
var (
	playerHCBorder = style.Hex("#334155").Alpha(0.44)
	playerHCInk    = style.Hex("#1e293b")
	// 原版另给 EQ / 恰饭的激活态重声明了蓝调 (1,4,1)（否则会被上面那条盖成
	// 灰色）；它同时压过 EQ 激活悬停 (1,4,0)，所以这两颗键激活时悬停与否
	// 都是这一对值。
	playerHCActiveBorder = style.Hex("#0369a1")
	playerHCActiveInk    = style.Hex("#075985")
)

// playerToolSurface 是播放栏工具键（下一集/音量/倍速/均衡/恰饭）的材质，
// 对齐原版那条 tool 专用规则（`#player .player-next-button,
// #player .player-volume-button, #player .player-speed-button,
// #player .player-eq-button`）：这些键的玻璃边比通用 .player-button 更收敛
// （`rgba(148,163,184,.2)` 而不是 `var(--glass-border)` 白 .55），内高光也更淡
// （白 .44），否则一排工具键会亮成一圈白描边。三态颜色由 playerToolFill /
// playerToolBorder / playerToolInset 给出（纯函数，便于测试钉住）。
//
// 深色（烟熏玻璃）时段这条 tool 规则 (1,1,0) 反而输给深色基态 (1,2,1)，
// 所以基态换成「白 .15 边 + slate .84 墨 + 白 .085 底 + 白 .22 内高光」；
// 悬停 / 按下不受影响（特异度更高）。激活态另有一套深色值。
//
// 按下（pressed）时原版 :active 把整条 box-shadow 换成更深的内压
// （`inset 0 1px 3px rgba(15,23,42,.1)`）、底色转 `--liquid-bg-active`（白 .16），
// 描边沿用悬停/激活态（:active 不改 border-color）。
func playerToolSurface(t Theme, key playerToolKey, b ui.Element, active, hovered, pressed bool) ui.Element {
	if pressed {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		return applyInsetShadows(
			b.Style(style.Background(playerPressFillFor(t, active)), style.BorderWidth(1), style.BorderColor(playerToolBorder(t, key, active, hovered))),
			playerPressShadowSpecs())
	}
	// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	b = b.Style(style.Background(playerFadeColorLive(b, "player-tool-bg", playerToolFill(t, active, hovered))), style.BorderWidth(1), style.BorderColor(playerFadeColorLive(b, "player-tool-border", playerToolBorder(t, key, active, hovered))), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: playerToolInset(t, active, hovered), Inset: true}))
	if t.Mode == "dark" {
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		return b.Style(style.Shadow(style.BoxShadow{X: 0, Y: 3, Blur: 10, Spread: 0, Color: shadowInk.Alpha(.12)}))
	}
	if active {
		// 深色激活态原版整条 box-shadow 只有「顶内高光白 .32 + 外蓝 .12」，
		// 没有浅色那条 `inset 0 0 0 1px #bae6fd` 的蓝环。
		if t.Dark && !hovered {
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
			return b.Style(style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 9, Spread: 0, Color: style.Hex("#0284c7").Alpha(playerDarkActiveGlowA)}))
		}
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		return b.Style(style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 1, Color: style.Hex("#bae6fd").Alpha(0.70), Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: style.Hex("#0284c7").Alpha(0.14)}))
	}
	if hovered {
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		return b.Style(style.Shadow(style.BoxShadow{X: 0, Y: 3, Blur: 9, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.06)}))
	}
	// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	return b.Style(style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 7, Spread: 0, Color: style.Hex("#0f172a").Alpha(pick(t.Dark, playerDarkShadowA, 0.045))}))
}

// playerToolFill 是工具键三态的底色：常态 --liquid-bg（白 .22）、悬停白 .34、
// 激活 rgba(186,230,253,.30)（原版 ::before 的 background-color）；深色时段
// 常态收成白 .085、激活转 rgba(125,211,252,.16)，悬停不变（hover 规则更特异）。
func playerToolFill(t Theme, active, hovered bool) style.Color {
	if t.Mode == "dark" {
		if active {
			return t.Blue.Alpha(0.22)
		}
		if hovered {
			return t.GlassHover
		}
		return t.Glass
	}
	if t.ReducedTransparency {
		// 见 rtButtonFill 的说明：减少透明度下所有键面 ::before 都是实底，
		// 四个激活键走 #d9eef9，悬停 / 按下不再改底色（通用规则 (1,3,x)
		// 压过 hover 的 (1,3,1)）。
		return rtButtonFill(active)
	}
	switch {
	case active:
		if t.Dark {
			return style.Hex("#7dd3fc").Alpha(playerDarkActiveFillA)
		}
		return style.Hex("#bae6fd").Alpha(0.30)
	case hovered:
		return style.Hex("#ffffff").Alpha(0.34)
	case t.Dark:
		return style.Hex("#ffffff").Alpha(playerDarkFillA)
	}
	return style.Hex("#ffffff").Alpha(0.22)
}

// playerToolBorder 是工具键三态的描边：常态 slate .2、悬停 slate .32、
// 激活 rgba(2,132,199,.28)；深色时段常态转白 .15、激活转 rgba(125,211,252,.42)。
// 高对比下由高对比块覆写：EQ / 恰饭激活走蓝调 (1,4,1)，其余走
// slate .44 (1,3,1)。
func playerToolBorder(t Theme, key playerToolKey, active, hovered bool) style.Color {
	if t.Mode == "dark" {
		if t.HighContrast {
			return t.GlassBorder
		}
		return pick(active || hovered, t.Blue.Alpha(.32), t.GlassBorder)
	}
	if t.HighContrast {
		if key.hcBlueActive(active) {
			return playerHCActiveBorder
		}
		return playerHCBorder
	}
	switch {
	case active:
		if t.Dark {
			return style.Hex("#7dd3fc").Alpha(playerDarkActiveBorderA)
		}
		return style.Hex("#0284c7").Alpha(0.28)
	case hovered:
		return style.Hex("#94a3b8").Alpha(0.32)
	case t.Dark:
		return style.Hex("#ffffff").Alpha(playerDarkBorderA)
	}
	return style.Hex("#94a3b8").Alpha(0.20)
}

// playerToolInset 是工具键的内高光（原版 tool 规则的白 .44，悬停抬到 .56）；
// 深色常态收成白 .22、深色激活抬到白 .32。
func playerToolInset(t Theme, active, hovered bool) style.Color {
	if t.Mode == "dark" {
		return style.Hex("#bad8ee").Alpha(pick[float32](hovered, .14, .08))
	}
	switch {
	case hovered:
		return style.Hex("#ffffff").Alpha(0.56)
	case t.Dark && active:
		return style.Hex("#ffffff").Alpha(playerDarkActiveInsetA)
	case t.Dark:
		return style.Hex("#ffffff").Alpha(playerDarkInsetA)
	}
	return style.Hex("#ffffff").Alpha(0.44)
}

// playerToolInk 是工具键图标 / 文字的颜色：原版常态 #526174（下一集例外，
// 沿用 .player-button 的 #334155，因为它没被那条 tool 规则覆盖 color），
// 悬停与激活都是 --studio-blue #0284c7，激活且悬停时加深到 #0369a1。
// 深色时段常态换成 Theme.PlayerButton（rgba(51,65,85,.84)，那份令牌此前
// 没有任何使用点），悬停/激活不变（规则更特异）。高对比下由高对比块覆写
// （EQ / 恰饭激活走蓝调，其余走 #1e293b）。
func playerToolInk(t Theme, key playerToolKey, active, hovered bool) style.Color {
	if t.Mode == "dark" {
		return pick(active || hovered, t.Blue, t.Ink)
	}
	if t.HighContrast {
		if key.hcBlueActive(active) {
			return playerHCActiveInk
		}
		return playerHCInk
	}
	switch {
	case active && hovered:
		return style.Hex("#0369a1")
	case active || hovered:
		return style.Hex("#0284c7")
	case t.Dark:
		return t.PlayerButton
	}
	return style.Hex("#526174")
}

// playerButtonInk 是通用 `.player-button` 的墨色（下一集键用；它没被 tool 规则
// 覆盖 color）：常态 #334155、悬停 --studio-blue；深色常态走 Theme.PlayerButton。
// 高对比下统一收成 #1e293b。
func playerButtonInk(t Theme, hovered bool) style.Color {
	if t.Mode == "dark" {
		return pick(hovered, t.Blue, t.Ink)
	}
	if t.HighContrast {
		return playerHCInk
	}
	switch {
	case hovered:
		return style.Hex("#0284c7")
	case t.Dark:
		return t.PlayerButton
	}
	return style.Hex("#334155")
}

// volumeIconFor 返回音量键这一帧的图标。原版 player.tsx 的这颗键（主窗音量、
// mini 音量、弹层静音键都是同一段 JSX）按 `volume > 0` 选图标：有声音是喇叭
// （VolumeNotice），音量 0 或已静音是带叉的静音图标（VolumeMute）。抽出来是为了
// 主窗 / mini / 弹层三处用同一个判据，也方便单测逐值钉住。
func volumeIconFor(muted bool) *ui.SVG {
	return pick(muted, iconMute, iconVolume)
}

// playerMuteSurface 是音量弹层里静音键（原版 `#player .player-volume-mute-button`）
// 的材质。这颗键虽然也叫 `.player-button`，原版却为它另开了一条规则：尺寸 26、
// 圆角 8、描边 slate .2、内高光白 .44（比通用 `:hover`/常态的白 .7 收敛）、
// 墨色 #526174。两处此前踩错：
//
//   - 它**不在**工具键的悬停名单（next / volume / speed / eq）里，所以原版
//     `:hover` 不换面——之前原生版误铺了 GlassHover，静音键一悬停就亮一块；
//   - `[data-active]`（已静音）只改墨色与描边为蓝调（studio-blue / 蓝 .28），
//     **不动底色**：底色始终是 `--liquid-bg` 白 .22（之前用了 Rose 底/墨，整键泛红）。
//
// `:active` 只吃通用 `.player-button:active { transform: scale(.93) }`（缩放由
// volumePopover 里的 playerPressPose 给），不换阴影也不换底——它不在 `:active`
// 改内压/底色的名单里。
// 改写成 var：测试可换成记录参数的桩，无头反证视图真的把这份材质接在静音键上
// （同 topToolInk 的手法）。
//
// 深色时段静音键也是 `.player-button`，基态换成烟熏玻璃（白 .085 底 / 白 .15 边 /
// 白 .22 内高光），而且 `[data-active]` (1,2,0) 输给深色基态 (1,2,1)——原版在
// 深色下已静音也**不转蓝**，只靠图标形状区分。
var playerMuteSurface = func(t Theme, b ui.Element, muted bool) ui.Element {
	if t.Mode == "dark" {
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		return t.darkControl(b, muted, elHovered(b, "playerbar.go:685"))
	}
	// 描边走 playerMuteBorder（它自己处理高对比 / 烟熏玻璃的覆写）。
	border := playerMuteBorder(t, muted)
	if t.ReducedTransparency {
		// 减少透明度下静音键（也在 .player-controls 里）的 ::before 换成实白 .88
		//（通用规则压过它的基态）；它不在四个激活键名单，不走 #d9eef9。
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		return b.Style(style.Background(rtButtonFill(false)), style.BorderWidth(1), style.BorderColor(border), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: style.Hex("#ffffff").Alpha(0.44), Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 7, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.045)}))
	}
	if t.Dark {
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		return b.Style(style.Background(style.Hex("#ffffff").Alpha(playerDarkFillA)), style.BorderWidth(1), style.BorderColor(border), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: style.Hex("#ffffff").Alpha(playerDarkInsetA), Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 7, Spread: 0, Color: style.Hex("#0f172a").Alpha(playerDarkShadowA)}))
	}
	// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	return b.Style(style.Background(style.Hex("#ffffff").Alpha(0.22)), style.BorderWidth(1), style.BorderColor(border), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: style.Hex("#ffffff").Alpha(0.44), Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 7, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.045)}))
}

// playerMuteBorder 是静音键的描边：常态 slate .2、已静音 studio-blue .28；
// 深色常态转白 .15（`[data-active]` 在深色下不生效）。高对比下收成 slate .44
// （高对比通用规则压过 `[data-active]`，所以已静音也不转蓝）。
func playerMuteBorder(t Theme, muted bool) style.Color {
	switch {
	case t.HighContrast:
		return playerHCBorder
	case t.Dark:
		return style.Hex("#ffffff").Alpha(playerDarkBorderA)
	case muted:
		return style.Hex("#0284c7").Alpha(0.28)
	}
	return style.Hex("#94a3b8").Alpha(0.20)
}

// playerMuteInk 是静音键图标的墨色：常态 #526174、已静音 studio-blue；
// 深色常态走 Theme.PlayerButton（已静音不转蓝）。高对比下统一 #1e293b。
func playerMuteInk(t Theme, muted bool) style.Color {
	if t.Mode == "dark" {
		return pick(muted, t.Blue, t.Ink)
	}
	switch {
	case t.HighContrast:
		return playerHCInk
	case t.Dark:
		return t.PlayerButton
	case muted:
		return style.Hex("#0284c7")
	}
	return style.Hex("#526174")
}

// playerButtonPressAnim 是 `#player .player-button` 的按压位移参数（原版
// globals.css）：
//
//	transition: ... transform 120ms cubic-bezier(0.23, 1, 0.32, 1);
//
// 曲线与时长都与 `.nav-icon-btn` 不同（后者 160ms ease），也不是
// pressPose（120ms/EaseOut 的立方缓出）。抽成 var 便于测试逐值钉住。
var playerButtonPressAnim = ui.Animation{
	Duration: 120 * time.Millisecond,
	Ease:     ui.CubicBezier(0.23, 1, 0.32, 1),
}

// playerButtonPressPose 给播放栏按钮（`.player-button`，含迷你窗）算按下位移：
//
//	#player .player-button:active              { transform: scale(0.93) }
//	:active:not(:disabled) 的 play/next/volume/speed/eq 同上（只多一条内压阴影）
//
// 注意两点与 `.nav-icon-btn` 的 pressPose 不同：① 缩放是 **.93**（不是 .94）；
// ② 原版 `#player .player-button:hover` **没有 transform** —— 悬停不上浮，只有
// 按下才缩放。此前播放栏六颗键都错用了 pressPose，悬停凭空上浮 1px、按下缩放
// 也差一档。拆成纯函数便于测试直接钉住。
func playerButtonPressPose(pressed bool) style.Transform {
	if pressed {
		return style.Transform{Scale: 0.93}
	}
	return style.Transform{}
}

// playerPressPose 把播放栏按钮的按压手感落到元素上（120ms + 原版贝塞尔曲线）。
// 与 navIconPose 同形（只读 Pressed/Hovered），但播放栏悬停不上浮。
func playerPressPose(b ui.Element) {
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	animatePose(b, "playerbar.go:786", playerButtonPressPose(elPressed(b, "playerbar.go:786")), playerButtonPressAnim)
}

// playerPressFill 是 `#player .player-button:active::before` 的底色
// `--liquid-bg-active`（白 .16，逐值）。
func playerPressFill() style.Color { return style.Hex("#ffffff").Alpha(0.16) }

// playerPressFillFor 是按下时键面 ::before 的底色。除暂停态的
// `--liquid-bg-active`（白 .16）外，原版在减少透明度下把键面 ::before 整条
// 换成实底（通用规则 (1,3,2) 压过 `:active::before`），所以那里按下不改色：
// 普通键白 .88、激活键 #d9eef9（见 rtButtonFill）。activeKey 为真表示该键在
// 这份偏好下属于「激活 / 打开」名单（EQ / 恰饭 / 音量 / 倍速弹层）。
func playerPressFillFor(t Theme, activeKey bool) style.Color {
	if t.Mode == "dark" {
		return t.GlassActive
	}
	if t.ReducedTransparency {
		return rtButtonFill(activeKey)
	}
	return playerPressFill()
}

// playerPressShadowSpecs 是 `#player .player-button:active` 的那条内压阴影
// `inset 0 1px 3px rgba(15,23,42,.1)`（play/next/volume/speed/eq 逐字相同）。
// 抽成纯函数便于把值钉死（同 pressShadowSpecs）。
func playerPressShadowSpecs() []shadowSpec {
	return []shadowSpec{
		{0, 1, 3, 0, style.Hex("#0f172a").Alpha(0.10)},
	}
}

// playerPlaySurface 是播放/暂停键的材质（原版 .player-play-button[data-playing]
// 与 :not([data-playing]) 两条 + 各自的 hover）。键是 42 正圆，播放中走蓝调、
// 暂停走中性灰蓝；三态颜色由 playerPlayFill / playerPlayBorder / playerPlayInk 给。
//
// 按下（pressed）时原版 :active 把整条 box-shadow 换成更深的内压
// （`inset 0 1px 3px rgba(15,23,42,.1)`）、底色转 `--liquid-bg-active`（白 .16）。
//
// 深色（烟熏玻璃）时段原版另给了一条 `#player .player-play-button` 深色基态
// （(1,2,1)，源序在 `[data-playing]` 的 (1,2,0) 之后）——播放与否在深色下
// **同一个面**（浅蓝填充 #e0f2fe .24 + 浅蓝边 .48 + #0369a1 墨），只有悬停
// （hover 规则 (1,3,0)）仍按浅色值走。
func playerPlaySurface(t Theme, b ui.Element, playing, hovered, pressed bool) ui.Element {
	if pressed {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		return applyInsetShadows(
			b.Style(style.Background(playerPressFillFor(t, false)), style.BorderWidth(1), style.BorderColor(playerPlayBorder(t, playing, hovered))),
			playerPressShadowSpecs())
	}
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	b = b.Style(style.Background(playerPlayFill(t, playing, hovered)), style.BorderWidth(1), style.BorderColor(playerPlayBorder(t, playing, hovered)))
	if t.Mode == "dark" {
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		return b.Style(style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: t.Highlight.Alpha(.6), Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: 3, Blur: 10, Spread: 0, Color: shadowInk.Alpha(.14)}))
	}
	switch {
	case playing && hovered:
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		return b.Style(style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: style.Hex("#ffffff").Alpha(0.88), Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: -2, Blur: 5, Spread: 0, Color: style.Hex("#0284c7").Alpha(0.12), Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 1, Color: style.Hex("#0ea5e9").Alpha(0.06)}), style.Shadow(style.BoxShadow{X: 0, Y: 5, Blur: 14, Spread: 0, Color: style.Hex("#0284c7").Alpha(0.14)}))
	case hovered:
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		return b.Style(style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: style.Hex("#ffffff").Alpha(0.90), Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 16, Spread: 0, Color: style.Hex("#0284c7").Alpha(0.18)}))
	case t.Dark:
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		return b.Style(style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: style.Hex("#ffffff").Alpha(playerPlayDarkInsetA), Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: -1, Blur: 1, Spread: 0, Color: style.Hex("#0284c7").Alpha(0.08), Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.10)}))
	case playing:
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		return b.Style(style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: style.Hex("#ffffff").Alpha(0.82), Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: -2, Blur: 4, Spread: 0, Color: style.Hex("#0284c7").Alpha(0.10), Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: 0, Color: style.Hex("#0284c7").Alpha(0.10)}))
	default:
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		return b.Style(style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: style.Hex("#ffffff").Alpha(0.76), Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: 3, Blur: 10, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.06)}))
	}
}

// playerPlayFill 是播放键三态的底色（原版 ::before 的 background-color）；
// 深色基态（无论是否播放）是 rgba(224,242,254,.24)。
func playerPlayFill(t Theme, playing, hovered bool) style.Color {
	if t.Mode == "dark" {
		return t.Blue.Alpha(pick[float32](hovered, 0.3, 0.18))
	}
	if t.ReducedTransparency {
		// 播放键的 [data-playing] / 悬停 ::before 都被通用规则盖过：
		// 减少透明度下是实白 .88（播放键不在 #d9eef9 的四个激活键名单里）。
		return rtButtonFill(false)
	}
	switch {
	case playing && hovered:
		return style.Hex("#7dd3fc").Alpha(0.22)
	case hovered:
		return style.Hex("#bae6fd").Alpha(0.50)
	case t.Dark:
		return style.Hex("#e0f2fe").Alpha(playerPlayDarkFillA)
	case playing:
		return style.Hex("#7dd3fc").Alpha(0.16)
	}
	return style.Hex("#ffffff").Alpha(0.22)
}

// playerPlayBorder 是播放键三态的描边；深色基态是 rgba(224,242,254,.48)。
// 高对比下通用 `.player-button` 规则 (1,3,1) 压过 `[data-playing]` (1,2,0)
// 与悬停 (1,3,0)，收成 slate .44；唯独「播放中悬停」那条 (1,4,0) 更高，
// 仍走浅色悬停值（见 playerHCBorder 的说明）。
func playerPlayBorder(t Theme, playing, hovered bool) style.Color {
	if t.Mode == "dark" {
		if t.HighContrast {
			return t.GlassBorder
		}
		return pick(playing || hovered, t.Blue.Alpha(.30), t.GlassBorder)
	}
	if t.HighContrast && !(playing && hovered) {
		return playerHCBorder
	}
	switch {
	case playing && hovered:
		return style.Hex("#0284c7").Alpha(0.40)
	case hovered:
		return style.Hex("#0284c7").Alpha(0.28)
	case t.Dark:
		return style.Hex("#e0f2fe").Alpha(playerPlayDarkBorderA)
	case playing:
		return style.Hex("#0284c7").Alpha(0.30)
	}
	return style.Hex("#94a3b8").Alpha(0.22)
}

// playerPlayInk 是播放键图标的颜色（原版播放中 #0369a1、暂停 #475569、
// 暂停悬停转 #0284c7）；深色基态是 #0369a1（与播放中同色）。
// 高对比下统一 #1e293b；播放中悬停例外（(1,4,0) 更高，仍 #0369a1）。
func playerPlayInk(t Theme, playing, hovered bool) style.Color {
	if t.Mode == "dark" {
		return pick(playing || hovered, t.Blue, t.Ink)
	}
	if t.HighContrast && !(playing && hovered) {
		return playerHCInk
	}
	switch {
	case playing:
		return style.Hex("#0369a1")
	case hovered:
		return style.Hex("#0284c7")
	case t.Dark:
		return style.Hex("#0369a1")
	}
	return style.Hex("#475569")
}

// disablePlayerButton 把播放栏按钮设成原版 `.player-button:disabled` 的样子：
// 禁用 + opacity .42（绝对值）。mygo 0.8.0 起用 `DimDisabled(false)` 关掉框架对
// 禁用节点的减半，所以直接写原版的绝对值（见 disabled.go 的总说明）。
func disablePlayerButton(b ui.Element, off bool) ui.Element {
	return setDisabledOpacity(b, off, playerButtonDisabledOpacity)
}

// playerDisabledIconOpacityFor 是 `#player .player-button:disabled svg` 的**额外**
// 压暗（原版 .34）。按钮自身已由 disablePlayerButton 压到 .42，图标再叠一层
// 即 .42×.34≈.14——没有媒体时整排控件应该几乎看不见（倍速键是文字不是 svg，
// 不吃这层，保持 .42）。
var playerDisabledIconOpacityFor = func(off bool) float32 {
	if off {
		return 0.34
	}
	return 1
}

// 播放栏图标尺寸（原版 player.tsx 的 icon-park size 属性）：播放/暂停 24、
// 下一集 18、音量 20、均衡 17、恰饭 17。集中一处便于测试钉住。
//
// 视频窗控件条用的也是这一套（用户 2026-11：「下一首的图标被改了，要和之前
// 一样」—— 上一轮视频窗把图标统一成 16，下一集因此比主窗小一档）。全屏键是
// 视频窗唯一多出来的键，图标取与下一集同档的 18。
const (
	playIconSize       = 24
	nextIconSize       = 18
	volumeIconSize     = 20
	eqIconSize         = 17
	fullScreenIconSize = nextIconSize
)
