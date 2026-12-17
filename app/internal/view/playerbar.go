package view

import (
	"fmt"
	"image"
	"math"
	"sync"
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
	// 后四列里音量 / 倍速两列的句柄：弹层要挂在它们上面（见 playerBar 末尾）。
	var volumeSlot, speedSlot ui.Element
	playerBarEdge(t)
	// 控件本身来自 playerbar_shared.go：与视频窗控件条是同一份代码，只是这里
	// 的绑定目标是音频引擎（见 appPlayerBind）。热力条也是同一份（playerHeatPainter
	// + paintHeatBackdrop），数据是本窗的热力桶。
	b := a.appPlayerBind()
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
		t.PlayerBorder, playerHeatPainter(b.Heat))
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
			playerTransportItems(b)
			playerTimelineItems(b)
			// 后四列：列宽 34/40/34/40，按钮 32×32（原版 grid 列）。
			// 音量 / 倍速这两列记下句柄：弹层挂在这两列上。
			playerSettingsItems(b, &volumeSlot, &speedSlot)
		})
	})

	// 倍速 / 音量弹层：与视频窗共用同一份弹层实现。
	if a.ShowSpeed {
		playerSpeedPopover(a.Theme, &a.PlayerSettings, &a.ShowSpeed, speedSlot, 0, !b.ShowSpeed)
	}
	if a.ShowVolume {
		playerVolumePopover(a.Theme, &a.PlayerSettings, &a.ShowVolume, volumeSlot,
			&a.wasVolHeld, !b.ShowVolume, func() {
				if a.Act.PersistVolume != nil {
					a.Act.PersistVolume(a.Volume)
				}
			})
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

// ---------------------------------------------------------------- 聚光描边 / 图标压印
//
// 原版每颗 `#player .player-button` 上还有两层此前原生版没画：
//
//	::after  1px 聚光描边（--liquid-rim 的白色 conic-gradient 蒙在 1px 边框上，
//	         光聚在上边、往下渐淡）+ --liquid-chromatic 色散边；
//	svg      filter: drop-shadow(0 1px 0 rgba(255,255,255,.7))（图标下方 1px 的
//	         白色压印；play 键是 drop-shadow(0 1px 1px rgba(255,255,255,.6))
//	         + transform: translateX(.5px)）。
//
// mygo 画不了 conic-gradient，也没有 svg 滤镜，这里各取一个等价近似：描边用
// 「上边最亮、左右次之、下边最淡」四条边带（圆角裁剪收尾）；图标压印用 paintFn
// 在下方 1px 先画一份白图标（paintFn 跑在真图标之前，白色副本被真图标盖住，
// 只从下缘露出约 1px 的白边，正是 drop-shadow 的效果）。

// playerRimOpacity 是聚光描边整圈的不透明度：工具键（下一集/音量/倍速/均衡/
// 恰饭）原版 `::after { opacity: .52 }`；播放键与静音键不吃这条覆写（1.0）；
// 烟熏玻璃（深色）时段原版把所有 `#player .player-button::after` 统一压到 .3
// （那条规则特异度 (1,2,2) 盖过 .52 的 (1,2,1)）。
func playerRimOpacity(dark, tool bool) float32 {
	switch {
	case dark:
		return 0.30
	case tool:
		return 0.52
	}
	return 1.0
}

// playerRimPaint 是一圈聚光描边在各方向的颜色与宽度。
//
// 原版 --liquid-rim 是 conic-gradient：`from 215deg at 30% -5%`，停靠点
// 白 1 → .3@65° → .05@140° → .08@225° → .55@305° → 1@360°。它的最亮点不在
// 正上方（0deg），而是被 215° 的起点与 30% -5% 的圆心推到**左上偏**；正上方落在
// 起点后 145° 的谷底附近（≈.05）。v0.5.5 起框架提供
// `Painter.FillPathConicGradient` + `ui.ConicGradient`（语义与 CSS 的
// `conic-gradient(from A at X% Y%)` 逐值相等，实测偏差 ≤0.005 alpha），于是
// 描边改成真正的 conic 环，不再是「上亮下淡」的四边线性近似
// （那个近似把最亮点放错到正上方、整圈缺了 conic 的定向光）。
//
// `playerRimPaintFor` 保留的是旧的四边线性取值：**已不作为生产画法**，只留给
// 测试做对照与反证（见 TestPlayerRimLinearApproximationPutLightOnTop、
// TestPlayerRimPaintFor）。小控件走整幅 conic 环，大表面走
// `paintPlayerRimDirectional`（同一圈环按几何拆成 8 块、逐块 conic）—— 两条
// 画法逐像素一致，区别只在「几份掩码」。
//
// 色散边（--liquid-chromatic 的暖/冷 0.5px 亚像素）仍按整 1px × 半不透明度近似，
// 画在描边之外（见 paintPlayerChromatic）。
type playerRimPaint struct {
	Top, SideTop, SideBottom, Bottom style.Color
	Width                            float32
}

// playerRimPaintFor 由整圈 opacity 算出「四边线性近似」的描边色（历史口径，
// 已不作为生产画法，保留给测试做对照）。抽成纯函数便于钉值。
func playerRimPaintFor(opacity float32) playerRimPaint {
	return playerRimPaint{
		Top:        style.Hex("#ffffff").Alpha(0.85 * opacity),
		SideTop:    style.Hex("#ffffff").Alpha(0.40 * opacity),
		SideBottom: style.Hex("#ffffff").Alpha(0.10 * opacity),
		Bottom:     style.Hex("#ffffff").Alpha(0.08 * opacity),
		Width:      1,
	}
}

// playerRimConicColorAt 按 CSS conic 的语义采出 --liquid-rim 在某点的颜色：
// `conic-gradient(from A at X% Y%)` 的角度顺时针从正上方起算，所以某点的位置
// `t = ((atan2(dx,-dy) · 180/π − A) / 360) mod 1`，dx/dy 是相对圆心的设备偏移。
// 与框架 `FillPathConicGradient` 同一套语义（见 TestPlayerRimConicDirection 的
// 实测标定）。
func playerRimConicColorAt(r ui.Rect, px, py, opacity float32) style.Color {
	cx := r.X + r.W*playerRimConicCenter.X
	cy := r.Y + r.H*playerRimConicCenter.Y
	dx, dy := px-cx, py-cy
	theta := float32(math.Atan2(float64(dx), float64(-dy))) * 180 / math.Pi
	t := (theta - playerRimConicAngle) / 360
	t -= float32(math.Floor(float64(t)))
	return playerRimConicColorAtT(t, opacity)
}

// playerRimConicColorAtT 是 conic 停靠点在位置 t（0..1，已归一）的插值色。
func playerRimConicColorAtT(t float32, opacity float32) style.Color {
	stops := playerRimConicStops(opacity)
	for i := 0; i+1 < len(stops); i++ {
		a, b := stops[i], stops[i+1]
		if t >= a.At && t <= b.At {
			if b.At <= a.At {
				return b.Color
			}
			k := (t - a.At) / (b.At - a.At)
			// TODO(mygo 1.0): style.Color{…} literals are ignored by style attributes in 1.0 (unexported set flag): use s.RGB, s.RGBA or s.Hex
			return style.Color{
				R: uint8(float32(a.Color.R) + k*(float32(b.Color.R)-float32(a.Color.R))),
				G: uint8(float32(a.Color.G) + k*(float32(b.Color.G)-float32(a.Color.G))),
				B: uint8(float32(a.Color.B) + k*(float32(b.Color.B)-float32(a.Color.B))),
				A: uint8(float32(a.Color.A) + k*(float32(b.Color.A)-float32(a.Color.A))),
			}
		}
	}
	return stops[len(stops)-1].Color
}

// paintPlayerRimDirectional 画大表面（抽屉面板整幅、视频信息栏）的定向光描边。
//
// 原版 --liquid-rim 是**真 conic**（逐像素按角度取值）。大表面此前为了省光栅
// 成本改成「四条 1px 线性渐变带 + 端点色按 12px 步长从 conic 采样」，留下三处
// 用户可感知的偏差（2026-10-23 起挂着、10-29 仍列为残留①）：
//
//  1. **圆角处整段没有描边**：四条直带的并集只覆盖「离横边或竖边 ≤1px」的两条
//     条带，而圆角弧在 45° 方向离两条直带都有 ≈0.29·R 的距离（R=16 时 5.4px）
//     —— 面板圆角上那圈光断了，直边与圆角之间出现两个豁口（反证实测：圆角
//     45° 处的亮度是 0，真 conic 环是 61）。
//  2. **采样误差**：12px 步长线性插值，900 宽顶边的最大 alpha 偏差 0.05 ——
//     顶边在圆心正上方那处「~10% 边长的亮斑 + 紧跟的尖谷」被插值抹圆。
//  3. **>32 停靠点要切段**：段边界又是一次线性近似（框架 `scene.MaxStops=32`）。
//
// 现在的画法不再近似：把 1px 环按**几何**拆成 8 块（4 条直边 + 4 个 90° 环形
// 扇区），每块各喂一次 `FillPathConicGradient`，圆心按「块包围盒的归一坐标」
// 换算回真圆心（见 `playerRimFillPathConic`）。于是：
//
//   - 每个像素仍走 `atan2` + `stopsAt` 的真 conic 取色，**与整幅环逐像素一致**
//     （`TestPlayerRimPathConicMatchesTrueRing` 量整圈最大差 = 0 灰阶）；
//   - 掩码只有「周长 × 1px」那么大，而不是整幅 W×H —— 2560×1400 面板从
//     6.15ms/帧降到 0.30ms/帧（实测表见 `playerRimConicMaxArea`）。
//
// 8 块的拼缝落在整数设备坐标上，两侧像素各归一侧（解析覆盖率），不会出现
// 「叠两层 ⇒ 1-(1-a)(1-b) 变亮」或漏边（实测拼缝处与整幅环同值）。
func paintPlayerRimDirectional(p *ui.Painter, r ui.Rect, radius, opacity float32) {
	if r.W < 2 || r.H < 2 || opacity <= 0 {
		return
	}
	parts := rimRingParts(r, radius, 1)
	if len(parts) == 0 {
		// 半径 < 1px：内圈圆弧退化成一个点，直边与圆角不再共享同一条缝，拆八块
		// 会留细缝。这种圆角在界面上不存在（最小 2px），退回整幅环。
		paintPlayerRimConic(p, r, radius, opacity)
		return
	}
	cx := r.X + r.W*playerRimConicCenter.X
	cy := r.Y + r.H*playerRimConicCenter.Y
	for i := range parts {
		// 拷一份再交给 Painter：缓存里的路径只读，不让 flatten 之外的东西碰到。
		part := parts[i]
		playerRimFillPathConic(p, &part, cx, cy, opacity)
	}
}

// playerRimFillPathConic 用 --liquid-rim 的 conic（圆心在绝对坐标 cx/cy）填充
// 环的一块。
//
// 框架的 `ConicGradient.Center` 是**路径包围盒的归一坐标**
// （`ui/paint.go` 的 `conic`：`op.Rect.X + op.Rect.W*Center.X`），所以要把真圆心
// 换算回块内。归一值跑出 [0,1] 是合法的：1px 高的直边段里圆心的 y 归一值就是
// -0.05H（面板上几百），采样仍是逐像素的 `atan2(px-cx, cy-py)`
// （`internal/raster` 的 `conicT`），与整幅环同一套算术。
func playerRimFillPathConic(p *ui.Painter, path *ui.Path, cx, cy, opacity float32) {
	b := path.Bounds()
	if b.W <= 0 || b.H <= 0 {
		return
	}
	p.FillPathConicGradient(path, ui.ConicGradient{
		Stops:  playerRimConicStops(opacity),
		Center: ui.Point{X: (cx - b.X) / b.W, Y: (cy - b.Y) / b.H},
		Angle:  playerRimConicAngle,
	})
}

// playerRimRingSplitMax 是一块直边的最长长度（DIP）。
//
// 框架 `drawPathPaint` 在掩码宽或高 > 4096 时**静默返回**
// （`ui/path.go`：`if w <= 0 || h <= 0 || w > 4096 || h > 4096 { return }`），
// 于是「一条边一次填」在超宽/超高的表面（4K 全屏、多屏拼接）上会把整条描边
// 丢掉。切成 ≤2048 的块后任何尺寸都画得出来；块与块的掩码形状完全相同（同一个
// 矩形），掩码缓存的 key 命中同一份（key 是形状相对像素网格的哈希，与位置无关）。
const playerRimRingSplitMax = 2048

// playerRimRingParts 把 `playerRimRingPathWidth(r, radius, width)` 那圈环拆成
// 几何上与整圈环**逐像素重合**的若干子路径：4 条直边（各按
// playerRimRingSplitMax 再切）+ 4 个 90° 环形扇区。
//
// 拆点选在**切点**上：直边止于外圈弧的切点（x0+rad … x1-rad），而扇区的两条
// 直边正好是那两条径向线段（内半径 = rad-width 时内圈切点与外圈切点在同一条
// 竖线/横线上）。所以拼起来既无缝、也不重叠。
//
// radius < width 时返回 nil（内圈圆弧退化成一个点，直边与圆角不再共缝 ——
// 见 paintPlayerRimDirectional 的退回分支）。
func playerRimRingParts(r ui.Rect, radius, width float32) []ui.Path {
	if width <= 0 || r.W < 2*width || r.H < 2*width {
		return nil
	}
	rad := min(radius, min(r.W, r.H)/2)
	if rad > 0 && rad < width {
		// 内圈圆弧退化成一个点，直边与圆角不再共缝（见函数注释）。
		return nil
	}
	x0, y0 := r.X, r.Y
	x1, y1 := r.X+r.W, r.Y+r.H
	ix0, iy0 := x0+width, y0+width
	ix1, iy1 := x1-width, y1-width
	radI := rad - width
	const k = 0.5522847498

	parts := make([]ui.Path, 0, 12)
	// 四条直边（横边按 x 切、竖边按 y 切）。
	for _, s := range playerRimSplits(x0+rad, x1-rad) {
		var top, bottom ui.Path
		top.MoveTo(s[0], y0).LineTo(s[1], y0).LineTo(s[1], y0+width).LineTo(s[0], y0+width).Close()
		bottom.MoveTo(s[0], y1).LineTo(s[1], y1).LineTo(s[1], y1-width).LineTo(s[0], y1-width).Close()
		parts = append(parts, top, bottom)
	}
	for _, s := range playerRimSplits(y0+rad, y1-rad) {
		var left, right ui.Path
		left.MoveTo(x0, s[0]).LineTo(x0, s[1]).LineTo(x0+width, s[1]).LineTo(x0+width, s[0]).Close()
		right.MoveTo(x1, s[0]).LineTo(x1, s[1]).LineTo(x1-width, s[1]).LineTo(x1-width, s[0]).Close()
		parts = append(parts, left, right)
	}
	// 四个圆角：外弧**正向**（与整圈环的外圈同向）、内弧**反向**，两端用直线
	// 接到切点上 —— 闭合后正好是那条 90° 环形扇区（不需要挖洞）。
	// 半径 0（直角框）没有圆角可拆：直边已经铺满整条边。
	if rad == 0 {
		return parts
	}
	{
		var p ui.Path // 左上
		p.MoveTo(x0, y0+rad)
		p.CubeTo(x0, y0+rad-rad*k, x0+rad-rad*k, y0, x0+rad, y0)
		p.LineTo(ix0+radI, iy0)
		p.CubeTo(ix0+radI-radI*k, iy0, ix0, iy0+radI-radI*k, ix0, iy0+radI)
		p.Close()
		parts = append(parts, p)
	}
	{
		var p ui.Path // 右上
		p.MoveTo(x1-rad, y0)
		p.CubeTo(x1-rad+rad*k, y0, x1, y0+rad-rad*k, x1, y0+rad)
		p.LineTo(ix1, iy0+radI)
		p.CubeTo(ix1, iy0+radI-radI*k, ix1-radI+radI*k, iy0, ix1-radI, iy0)
		p.Close()
		parts = append(parts, p)
	}
	{
		var p ui.Path // 右下
		p.MoveTo(x1, y1-rad)
		p.CubeTo(x1, y1-rad+rad*k, x1-rad+rad*k, y1, x1-rad, y1)
		p.LineTo(ix1-radI, iy1)
		p.CubeTo(ix1-radI+radI*k, iy1, ix1, iy1-radI+radI*k, ix1, iy1-radI)
		p.Close()
		parts = append(parts, p)
	}
	{
		var p ui.Path // 左下
		p.MoveTo(x0+rad, y1)
		p.CubeTo(x0+rad-rad*k, y1, x0, y1-rad+rad*k, x0, y1-rad)
		p.LineTo(ix0, iy1-radI)
		p.CubeTo(ix0, iy1-radI+radI*k, ix0+radI-radI*k, iy1, ix0+radI, iy1)
		p.Close()
		parts = append(parts, p)
	}
	return parts
}

// playerRimSplits 把 [a, b] 切成若干段，每段不超过 playerRimRingSplitMax，
// 切点吸到该常量的整数倍（于是块边界永远是整数坐标、跨帧稳定）。
func playerRimSplits(a, b float32) [][2]float32 {
	if b <= a {
		return nil
	}
	var out [][2]float32
	for a < b {
		e := min(b, (float32(math.Floor(float64(a/playerRimRingSplitMax)))+1)*playerRimRingSplitMax)
		if e <= a {
			e = b
		}
		out = append(out, [2]float32{a, e})
		a = e
	}
	return out
}

// playerRimDirectionalFn 是定向光带绘制的入口（测试可换桩关掉做反证）。
var playerRimDirectionalFn = paintPlayerRimDirectional

// rimWhite 是 --liquid-rim 的基色（#fff）：描边每帧都要算停靠点，别每次
// 重新解析一遍十六进制串（ui.Hex 内部还有 strconv）。
var rimWhite = style.Hex("#ffffff")

// playerRimConicCenter / playerRimConicAngle 是 --liquid-rim 的圆心与起始角
// （原版 `conic-gradient(from 215deg at 30% -5%)`）。
var (
	playerRimConicCenter         = ui.Point{X: 0.30, Y: -0.05}
	playerRimConicAngle  float32 = 215
)

// playerRimConicStops 返回 --liquid-rim 的 conic 停靠点（原版 globals.css:987）。
// 各点的 alpha 再乘整圈 opacity（原版 ::after 的 `opacity: .52` / 深色时段 `.3`）。
//
// 按 opacity 缓存：同一帧里大表面的一圈环要拆成 12 块，每块都得给渐变一份
// 停靠点切片（gradient 按值持有切片），而 opacity 在同一帧内是同一个值
// （只在抽屉/悬停动画里逐帧变）。不缓存就是每帧几十次六元素切片分配。
func playerRimConicStops(opacity float32) []ui.GradientStop {
	if stops, ok := rimStopsCache.lookup(opacity); ok {
		return stops
	}
	stops := buildPlayerRimConicStops(opacity)
	rimStopsCache.store(opacity, stops)
	return stops
}

// buildPlayerRimConicStops 是停靠点的纯计算（缓存未命中时走它）。
func buildPlayerRimConicStops(opacity float32) []ui.GradientStop {
	clamp := func(a float64) float64 { return min(max(a, 0), 1) }
	a := func(v float64) style.Color {
		return rimWhite.Alpha(float32(clamp(v) * float64(opacity)))
	}
	return []ui.GradientStop{
		{Color: a(1.0), At: 0},
		{Color: a(0.3), At: 65.0 / 360},
		{Color: a(0.05), At: 140.0 / 360},
		{Color: a(0.08), At: 225.0 / 360},
		{Color: a(0.55), At: 305.0 / 360},
		{Color: a(1.0), At: 1},
	}
}

// playerRimRingPath 构造「1px 环」路径：外圈顺时针、内圈逆时针绕行，靠
// non-zero 填充规则挖空 —— 等价于原版 ::after 的 `inset:0` + `padding:1px` +
// `mask-composite:exclude`（只留下边缘那一圈 1px）。
func playerRimRingPath(r ui.Rect, radius float32) ui.Path {
	return playerRimRingPathWidth(r, radius, 1)
}

// playerRimRingPathWidth 同上，环宽可调（色散边/加粗场景备用）。
//
// radius 按 CSS 的 border-radius 规则钳到「短边的一半」：原版大量元素用
// `border-radius: 999px`（胶囊 / 圆形按钮），不钳的话外圈弧的圆心会跑到盒外，
// 两条同向绕行的边界会跨过盒外，掩码出现残边。
//
// ⚠️ 两条同向绕行在 non-zero 规则下**不会**互相抵消（winding 2 在 `Mask` 里
// 仍是 1），内圈必须**真反向**。此前内圈的头三条指令是
// `MoveTo(ix0+rad, iy0)` → `LineTo(ix0, iy0+rad)` → `CubeTo(… → ix0+rad, iy0)`
// —— 起点/终点重合，整条内圈其实与外圈同向（换了个起点而已），于是
// non-zero 下直接把**整个元素**填成 conic 渐变色：每个走 `paintPlayerRimConic`
// 的控件（播放键/工具键、抽屉 tab、搜索框、选集胶囊）都被铺上一层
// 「内部渐变洗色」，而不是原版那条 1px 聚光描边。无头实测（26×26 r6 白填充）：
// 改前中心=255（实心）、改后中心=0（空心环）。
func playerRimRingPathWidth(r ui.Rect, radius, width float32) ui.Path {
	var p ui.Path
	if r.W < 2*width || r.H < 2*width {
		return p
	}
	radius = min(radius, min(r.W, r.H)/2)
	const k = 0.5522847498
	// 外圈：顺时针（y 向下的屏幕坐标里 = 视觉顺时针）。
	{
		x0, y0, x1, y1 := r.X, r.Y, r.X+r.W, r.Y+r.H
		rad := radius
		p.MoveTo(x0+rad, y0)
		p.LineTo(x1-rad, y0)
		p.CubeTo(x1-rad+rad*k, y0, x1, y0+rad-rad*k, x1, y0+rad)
		p.LineTo(x1, y1-rad)
		p.CubeTo(x1, y1-rad+rad*k, x1-rad+rad*k, y1, x1-rad, y1)
		p.LineTo(x0+rad, y1)
		p.CubeTo(x0+rad-rad*k, y1, x0, y1-rad+rad*k, x0, y1-rad)
		p.LineTo(x0, y0+rad)
		p.CubeTo(x0, y0+rad-rad*k, x0+rad-rad*k, y0, x0+rad, y0)
		p.Close()
	}
	// 内圈：矩形内缩 width、半径相应减小，**严格逆时针**（外圈顶点序列的逆序）：
	// 左边下 → 左下弧 → 下边右 → 右下弧 → 右边上 → 右上弧 → 上边左 → 左上弧。
	// 起点取「左边、左上弧之下」（对应外圈起点 (x0+rad, y0) 的逆序顶点 (x0, y0+rad)）。
	{
		x0, y0 := r.X+width, r.Y+width
		x1, y1 := r.X+r.W-width, r.Y+r.H-width
		rad := max(radius-width, 0)
		p.MoveTo(x0, y0+rad)
		p.LineTo(x0, y1-rad)
		p.CubeTo(x0, y1-rad+rad*k, x0+rad-rad*k, y1, x0+rad, y1)
		p.LineTo(x1-rad, y1)
		p.CubeTo(x1-rad+rad*k, y1, x1, y1-rad+rad*k, x1, y1-rad)
		p.LineTo(x1, y0+rad)
		p.CubeTo(x1, y0+rad-rad*k, x1-rad+rad*k, y0, x1-rad, y0)
		p.LineTo(x0+rad, y0)
		p.CubeTo(x0+rad-rad*k, y0, x0, y0+rad-rad*k, x0, y0+rad)
		p.Close()
	}
	return p
}

// rimPathKey 是聚光环路径的几何键：同一元素在同一位置画同一圈环时，路径命令
// 逐字节相同。
type rimPathKey struct {
	r      ui.Rect
	radius float32
	width  float32
}

// rimPathCacheLimit 是每种缓存最多留几圈环。一个界面里同时存在的描边控件是
// 二十来个（播放栏 8 键 + 抽屉面板 + 表头 tab + 搜索药丸 + 卡片角标…），
// 64 条足够覆盖稳态；超出时按 map 的随机顺序扔一条 —— 被扔掉的下一帧重建一次
// 而已，缓存不会无界增长（两条缓存合计常驻上限约 150KB）。
const rimPathCacheLimit = 64

// rimPathCache 缓存聚光环的几何（整圈环 + 拆块后的 8~12 块）。
//
// 为什么值得缓存：`Draw` / `DrawOver` 回调在**每一帧**都跑（唱片旋转这种只
// 重绘、不重建的帧也一样），而一圈环是外圈 + 内圈两条闭合路径（20 条 pathCmd，
// 每条 32 字节），大表面还要拆成 12 块、每块一条路径。无头 profile（800×600、
// 抽屉 300 卡）里 `ui.(*Path).CubeTo` 占总分配量的 22%、`playerRimRingParts`
// 再占 14% —— 它们都是每帧重新 append 出来的。
//
// 只缓存几何、不缓存颜色：conic 停靠点随 opacity 变（抽屉/悬停动画里每帧都
// 不同），尺寸却不变。路径是只读的（`ui.Path.flatten` 不改命令），所以缓存里
// 的副本可以反复画；取用方每次按值拷一份再交给 Painter，不给别人改写命令的
// 机会。
type rimPathCache[T any] struct {
	mu sync.Mutex
	m  map[rimPathKey]T
}

func (c *rimPathCache[T]) lookup(k rimPathKey) (T, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.m[k]
	return v, ok
}

func (c *rimPathCache[T]) store(k rimPathKey, v T) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.m) >= rimPathCacheLimit {
		for old := range c.m {
			delete(c.m, old)
			break
		}
	}
	c.m[k] = v
}

func (c *rimPathCache[T]) len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.m)
}

var (
	rimRingPathCache  = &rimPathCache[ui.Path]{m: map[rimPathKey]ui.Path{}}
	rimRingPartsCache = &rimPathCache[[]ui.Path]{m: map[rimPathKey][]ui.Path{}}
)

// rimStopsCache 是 conic 停靠点的小缓存（按整圈 opacity）。上限故意很小：
// 动画里 opacity 逐帧变，缓存只需要盖住「同一帧的几十次调用」。每条 6 个
// 停靠点（≈120 字节），32 条 ≈4KB。
type rimStopsCacheT struct {
	mu sync.Mutex
	m  map[float32][]ui.GradientStop
}

const rimStopsCacheLimit = 32

func (c *rimStopsCacheT) lookup(opacity float32) ([]ui.GradientStop, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	stops, ok := c.m[opacity]
	return stops, ok
}

func (c *rimStopsCacheT) store(opacity float32, stops []ui.GradientStop) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.m) >= rimStopsCacheLimit {
		for old := range c.m {
			delete(c.m, old)
			break
		}
	}
	c.m[opacity] = stops
}

var rimStopsCache = &rimStopsCacheT{m: map[float32][]ui.GradientStop{}}

// rimRingPath 取（或建）一圈 1px 环路径。
func rimRingPath(r ui.Rect, radius, width float32) ui.Path {
	k := rimPathKey{r: r, radius: radius, width: width}
	if p, ok := rimRingPathCache.lookup(k); ok {
		return p
	}
	p := playerRimRingPathWidth(r, radius, width)
	rimRingPathCache.store(k, p)
	return p
}

// rimRingParts 取（或建）拆块后的环路径。返回的切片与缓存共享，只读。
func rimRingParts(r ui.Rect, radius, width float32) []ui.Path {
	k := rimPathKey{r: r, radius: radius, width: width}
	if ps, ok := rimRingPartsCache.lookup(k); ok {
		return ps
	}
	ps := playerRimRingParts(r, radius, width)
	rimRingPartsCache.store(k, ps)
	return ps
}

// paintPlayerRim 画一圈聚光描边：真正的 --liquid-rim conic 环（1px，圆角与元素
// 一致），在 1px 边框之上、图标之下；色散边画在描边之外。
func paintPlayerRim(p *ui.Painter, r ui.Rect, radius, opacity float32) {
	if r.W < 2 || r.H < 2 {
		return
	}
	if p.Theme().Dark {
		paintDarkGlassRim(p, r, radius, opacity)
		return
	}
	// 色散边画在描边之外（clip 之前）：暖边紧贴下缘外、冷边紧贴上缘外。
	// opacity 也要传下去：原版这两条和聚光描边同在 `::after` 上，跟着它的
	// opacity 一起缩放（工具键 .52、搜索框常态 .5、烟熏玻璃时段 .3）。
	paintPlayerChromaticFn(p, r, radius, opacity)
	if opacity <= 0 {
		return
	}
	// 面积闸门：两条画法**逐像素一致**（都是真 conic），区别只在掩码份数与
	// 一次 op 的开销。小控件（按钮 / 胶囊 / tab / 搜索框）面积小，一份整幅环的
	// 掩码最省（1 次 FillPathConicGradient）；**大表面**（抽屉面板整幅、视频
	// 信息栏）改走 `paintPlayerRimDirectional`：同一圈环拆成 8 块，掩码从
	// 「整幅 W×H」降到「周长×1px」——2560×1400 面板实测整幅环 +70ms/帧、
	// 拆块 +0ms（噪声内），见 playerRimConicMaxArea 的表。
	// 为什么不用旧的四边线性近似：它把最亮点放在**正上沿**（白 .85）、圆角处
	// 整段不画，与原版 conic 的左上亮相**反**（见
	// TestPlayerRimLinearApproximationPutLightOnTop、TestPlayerRimPathConicMatchesTrueRing）。
	if r.W*r.H <= playerRimConicMaxArea {
		paintPlayerRimConicFn(p, r, radius, opacity)
		return
	}
	playerRimDirectionalFn(p, r, radius, opacity)
}

// paintPlayerRimConic 用路径 + conic 渐变填充画出 1px 聚光环。
func paintPlayerRimConic(p *ui.Painter, r ui.Rect, radius, opacity float32) {
	path := rimRingPath(r, radius, 1)
	if path.Bounds().W <= 0 || path.Bounds().H <= 0 {
		return
	}
	p.FillPathConicGradient(&path, ui.ConicGradient{
		Stops:  playerRimConicStops(opacity),
		Center: playerRimConicCenter,
		Angle:  playerRimConicAngle,
	})
}

// paintPlayerRimConicFn 是 conic 描边绘制的入口（测试可换桩关掉做反证）。
var paintPlayerRimConicFn = paintPlayerRimConic

// playerRimConicMaxArea 是「整幅环一次填」的面积上限（DIP²）。
//
// 两条画法的**颜色逐像素相同**（都按真 conic 的角度取色），差别只在掩码：
//
//   - 整幅环（`paintPlayerRimConic`）：一条环形路径 ⇒ **一份 W×H 的 α 掩码**，
//     光栅成本与面积成正比，1 次 `FillPathConicGradient`；
//   - 拆块（`paintPlayerRimDirectional`）：同一圈环按几何拆成 8 块（4 直边 +
//     4 圆角扇区）⇒ 掩码只有「周长×1px」，9 次 `FillPathConicGradient`（每次
//     仍是一份小掩码 + 一次 conic 采样）。
//
// 小控件（按钮 / 胶囊 / tab / 搜索框，面积 ≤ 2 万 DIP²，最大也就 200×36=7200）
// 整幅环的掩码本来就只有几千像素，一次 op 比 9 次 op 划算；大表面（抽屉面板
// 整幅、视频信息栏，几十万 DIP²）整幅环的掩码涨到几十万像素，拆块几乎免费。
//
// 实测（无头软渲染，整帧含 1 块背景盒；每帧换 0.25px 偏移 ⇒ 掩码 key 变、
// 缓存不命中，即动画时的最坏情况）：
//
//	1200×800  none 13.67ms  拆块 +1.17ms   整幅环 +15.45ms（13× 拆块）
//	2560×1400 none 38.87ms  拆块 -0.00ms   整幅环 +70.25ms
//
// 即：拆块的成本落在整帧噪声里，整幅环在大面板上每帧多花 ~70ms（4 个刷新周期）。
// 这替代了 2026-10-23…10-29 记的「定向带 1.54ms vs 真 conic 6.15ms、色差 ≤3%」
// 那张表 —— 当时的「定向带」是 12px 采样的线性近似（色差、圆角缺口都在），现在
// 的拆块画法把近似彻底去掉，且仍是两条里便宜的那条。
const playerRimConicMaxArea = 20000

// playerChromaticWarm / Cool 是 --liquid-chromatic 的暖/冷色散边颜色
// （原版 globals.css:996 的 `0 0.5px 0 rgba(255,250,240,.5)` /
// `0 -0.5px 0 rgba(200,220,240,.2)`）。声明成 var 便于测试换桩反证。
//
// 注意 ui.RGBA 的 alpha 是 **0..1 的浮点**（`ui.RGBA(255,250,240,0.5)` →
// A=128），不是 0..255 的字节。此前这里误传了字节值 128 / 51，被
// `alphaByte` 判成 `a >= 1` 一律钳成 **255** —— 两条色散边于是以**满不透明**
// 画出：`p.Fill` 一条 `rgb(200,220,240)` / `rgb(255,250,240)` 的实色 1px 直线，
// 盖在元素边缘上。这正是用户 2026-10-18 ①「很多按钮的上下边有**带颜色的线条**，
// 超出了圆角的范围……抽屉顶部的圆角上方也有一个**直角边的虚线细线**」的根因：
// 原版那两条是 `box-shadow`，只有 .5 / .2 的透明度，肉眼是「紧贴边缘的一线
// 极淡暖/冷色」；画成满不透明就成了一条扎眼的实色描边（还是直角直线）。
// 圆的裁切（见 paintPlayerChromatic）此前已经补上，但色值本身才是主因。
var (
	playerChromaticWarm = func() style.Color { return style.Hex("#fffaf0").Alpha(0.5) } // rgba(255,250,240,.5)
	playerChromaticCool = func() style.Color { return style.Hex("#c8dcf0").Alpha(0.2) } // rgba(200,220,240,.2)
)

// paintPlayerChromatic 画 --liquid-chromatic 的亚像素色散边：一个 0.5px 的暖
// （米白）描边**下偏**、一个 0.5px 的冷（冷蓝）描边**上偏**（原版 ::after 的
// `box-shadow: 0 0.5px 0 warm, 0 -0.5px 0 cool`）。框架的 Fill 吸附到设备像素，
// 画不出半像素；用「整 1px 带 × 半不透明度」近似 —— 观感上是紧贴边缘、比主描边
// 更暗的一线暖/冷色，落在元素外侧（box-shadow 不带 spread、偏移半像素时只在
// 边缘外露出那半条）。裁到 r 的圆角外一圈。
func paintPlayerChromatic(p *ui.Painter, r ui.Rect, radius, opacity float32) {
	if r.W < 2 || r.H < 2 {
		return
	}
	if radius < 0 {
		radius = 0
	}
	// 暖边在下缘外 0.5px、冷边在上缘外 0.5px。原版这两条是 box-shadow：形状
	// 是**元素自己的圆角矩形平移半像素**，只从边缘外露出半条，因此**必然跟着
	// 圆角弯曲**。此前直接画两条横贯整宽的 1px 直线（不裁圆角），在四个圆角处
	// 就成了一条超出圆角范围的直角色线（用户报「上下边的彩色线条超出圆角范围」）。
	//
	// 这里两件事一起做，缺一件都还会留一小截直线：
	//
	//	1. 带只画到两端**切点**（元素底/顶边的平直段就是 [x+radius, x+W-radius]）。
	//	   只裁圆角是不够的：外扩 1px 的圆角矩形在带所在那一行的弧上要到
	//	   x + radius - √(2·radius) 处才交，比切点还要外 ~3px，看起来就是「线
	//	   从圆角里探出一小截」（用户 2026-11-10 报「搜索栏 / 播放键底部多一条
	//	   高光线，还超出两端圆角」；GPU 裁剪是硬边的 Linux/Windows 上尤其明显，
	//	   macOS 的掩码带抗锯齿，同一几何看着才不那么扎眼）。
	//	2. 裁剪改成「只向两端各外 1px、半径不变」：这样带所在的行正是扩出矩形的
	//	   首/末行，两端落在圆心（= 元素的切点）上；就算某个渲染后端把圆角裁剪
	//	   退化成矩形，带本身也已经窄到切点以内。
	x0, x1 := r.X+radius, r.X+r.W-radius
	if x1-x0 < 1 {
		x0, x1 = r.X, r.X+r.W
	}
	// 两条带还要跟着 `::after` 的 opacity 缩放（见 paintPlayerRim 的调用点）：
	// 不缩放就等于把 0.5px 的 box-shadow 按**满不透明**画成一条 1px 白线 ——
	// 工具键本该是 52%、搜索框常态 50%，于是浅色下那条「底部高光线」看着就是
	// 凭空多出来的一条实线（用户 2026-11-10 第二轮反馈）。
	warm := scaleAlpha(playerChromaticWarm(), opacity*chromaticHalfPixel)
	cool := scaleAlpha(playerChromaticCool(), opacity*chromaticHalfPixel)
	p.Clip(ui.Rect{X: r.X, Y: r.Y - 1, W: r.W, H: r.H + 2}, radius, func() {
		p.Fill(ui.Rect{X: x0, Y: r.Y + r.H, W: x1 - x0, H: 1}, warm, 0)
		p.Fill(ui.Rect{X: x0, Y: r.Y - 1, W: x1 - x0, H: 1}, cool, 0)
	})
}

// chromaticHalfPixel 是「框架画不出半像素」的补偿系数。
//
// 原版那两条是 box-shadow 的半像素偏移（`0 0.5px 0` / `0 -0.5px 0`）：露出一条
// **半个像素**高的边，也就是约一半的曝光量。原生版只能画整 1px 带，所以 alpha
// 要乘这个系数 —— 不乘就是按双倍亮度画出去，浅色下就是用户 2026-11-10 两轮都
// 提到的「底部多出来一条很突兀的高光线」。2× 屏上按设备像素看会比原版略淡
// 一点（原版那 0.5px 在 2× 屏正好是一整颗设备像素），但绝不会比原版更亮。
const chromaticHalfPixel = 0.5

// scaleAlpha 把颜色的不透明度按 f（0..1）缩放，用于「同一条令牌跟着宿主
// `::after` 的 opacity 一起淡」的场合（色散边 / 玻璃洗光等）。
func scaleAlpha(c style.Color, f float32) style.Color {
	if f >= 1 {
		return c
	}
	if f < 0 {
		f = 0
	}
	c.A = uint8(float32(c.A)*f + 0.5)
	return c
}

// paintPlayerChromaticFn 是视图取色散边绘制的入口（测试可换桩关掉做反证）。
var paintPlayerChromaticFn = paintPlayerChromatic

// playerRimOpacityFn 是视图取整圈 opacity 的入口（测试可换桩关掉描边做反证）。
var playerRimOpacityFn = playerRimOpacity

// ---------------------------------------------------------------- `::before` 的玻璃光泽
//
// 原版每颗 `#player .player-button::before` 除了纯色 `background-color` 之外，
// 还铺一条 `background-image`。它随（浅色/烟熏玻璃）×（工具键/播放键）×
// （播放态/悬停）×（主窗/迷你窗）切换：
//
//	浅色通用（含暂停的播放键）--glass-sheen-static：
//	  radial-gradient(140% 80% at 22% -5%, rgba(255,255,255,.24), transparent 48%),
//	  linear-gradient(170deg, rgba(255,255,255,.07), rgba(255,255,255,.015) 35%, transparent 60%)
//	烟熏玻璃（深色）          --player-sheen：
//	  radial-gradient(120% 90% at 18% -20%, rgba(255,255,255,.2), transparent 48%),
//	  linear-gradient(170deg, rgba(255,255,255,.055), transparent 56%)
//	主窗播放键（浅色·播放中）  radial(100% 76% at 30% 0%, 白 .78, transparent 58%) +
//	                          linear(145deg, rgba(14,165,233,.06), rgba(125,211,252,.03))
//	  （悬停时抬到白 .86 / 天蓝 .08/.04）
//	迷你窗播放键（浅色）      radial(100% 76% at 30% 0%, 白 .8, transparent 58%) +
//	                          linear(165deg, rgba(14,165,233,.12), rgba(125,211,252,.06))
//
// 此前原生版只在烟熏玻璃时段画了 --player-sheen，浅色键面比原版平一档——本轮
// 把浅色那套也接上，并按层叠把播放键 / 迷你窗的专属渐变一并区分。
//
// mygo 没有径向渐变接口（见 bloom.go），所以整条 background-image 在这里按像素
// 算成一张位图，每条渐变进程内只烘焙一次（渐变按盒比例定义，与按钮尺寸无关，
// 画时拉伸即可）。列表靠前的径向在上层，按 source-over 合成到线性层上。
const (
	// playerSheenSide 是烘焙的边长基准：方形盒与近方盒（短边算出来 ≥
	// sheenMinShort）都烘成 128×128。
	playerSheenSide = 128

	// sheenMinShort 是短边的最低烘焙像素数。sheen 的线性层角度是设备空间
	// 固定值，靠「位图宽高比 == 盒宽高比」才不被拉偏；宽扁盒（选集胶囊 /
	// 搜索框）按 128 长边算出的短边只有 15–20px，拉伸回盒时行采样量化会
	// 在浅色渐变里留下可见的条带（实测峰值预乘差 24）。短边低于这个值时，
	// 按宽高比把长边一起放大，直到短边够采样。
	sheenMinShort = 48

	// sheenMaxLong 是放大后的长边上限：把短边抬到 sheenMinShort 会让极扁
	// 的盒把长边放到几千像素，这里封顶（此时宽高比仍按盒保持），保证缓存
	// 与内存有界。
	sheenMaxLong = 512

	// sheenBakeCacheMax 是**单条** sheen 的位图缓存上限。播放栏本体的宽度
	// 跟着窗口走：拖拽改窗口大小时每 1px 宽度就是一个新尺寸，按宽高比烘的
	// 位图（512×29 约 59KB）不封顶的话一次拖拽能攒下上千张。这里到上限就
	// 整表清空重来 —— 只是缓存，重烘一张（512×29 的逐像素插值）< 0.2ms。
	sheenBakeCacheMax = 64
)

// sheenStop 是线性渐变的一个色停（At 是 0..1 的位置）。
type sheenStop struct {
	At  float32
	Col style.Color
}

// sheenSpec 描述一条 `::before` 的 background-image：一条可选的径向层 + 一条
// 可选的线性层（径向在上）。几何全部相对盒宽/高表示，与 CSS 的百分比写法对应。
// Background 是 ::before 的 background-color（透明则不铺底色）。
type sheenSpec struct {
	Background                style.Color // ::before 的 background-color（ui.Transparent 则不铺）
	Radial                    bool
	RCX, RCY, RRX, RRY, RStop float32
	RCol                      style.Color

	Linear bool
	LAngle float32
	LStops []sheenStop
}

var (
	// 浅色通用（原版 --glass-sheen-static）。
	sheenGlass = sheenSpec{
		Radial: true, RCX: 0.22, RCY: -0.05, RRX: 1.40, RRY: 0.80, RStop: 0.48,
		RCol:   style.Hex("#ffffff").Alpha(0.24),
		Linear: true, LAngle: 170,
		LStops: []sheenStop{
			{At: 0, Col: style.Hex("#ffffff").Alpha(0.07)},
			{At: 0.35, Col: style.Hex("#ffffff").Alpha(0.015)},
			{At: 0.60, Col: style.Transparent},
		},
	}
	// 烟熏玻璃（深色，原版 --player-sheen）。
	sheenDark = sheenSpec{
		Radial: true, RCX: 0.18, RCY: -0.20, RRX: 1.20, RRY: 0.90, RStop: 0.48,
		RCol:   style.Hex("#ffffff").Alpha(0.20),
		Linear: true, LAngle: 170,
		LStops: []sheenStop{
			{At: 0, Col: style.Hex("#ffffff").Alpha(0.055)},
			{At: 0.56, Col: style.Transparent},
		},
	}
	// 主窗播放键·浅色·播放中。
	sheenPlay = sheenSpec{
		Radial: true, RCX: 0.30, RCY: 0, RRX: 1.00, RRY: 0.76, RStop: 0.58,
		RCol:   style.Hex("#ffffff").Alpha(0.78),
		Linear: true, LAngle: 145,
		LStops: []sheenStop{
			{At: 0, Col: style.Hex("#0ea5e9").Alpha(0.06)},
			{At: 1, Col: style.Hex("#7dd3fc").Alpha(0.03)},
		},
	}
	// 主窗播放键·浅色·播放中且悬停（比常态再亮一档）。
	sheenPlayHover = sheenSpec{
		Radial: true, RCX: 0.30, RCY: 0, RRX: 1.00, RRY: 0.76, RStop: 0.58,
		RCol:   style.Hex("#ffffff").Alpha(0.86),
		Linear: true, LAngle: 145,
		LStops: []sheenStop{
			{At: 0, Col: style.Hex("#0ea5e9").Alpha(0.08)},
			{At: 1, Col: style.Hex("#7dd3fc").Alpha(0.04)},
		},
	}
	// 迷你窗播放键·浅色（原版 body.mini-mode 规则）。
	sheenMiniPlay = sheenSpec{
		Background: style.Hex("#bae6fd").Alpha(0.35),
		Radial:     true, RCX: 0.30, RCY: 0, RRX: 1.00, RRY: 0.76, RStop: 0.58,
		RCol:   style.Hex("#ffffff").Alpha(0.80),
		Linear: true, LAngle: 165,
		LStops: []sheenStop{
			{At: 0, Col: style.Hex("#0ea5e9").Alpha(0.12)},
			{At: 1, Col: style.Hex("#7dd3fc").Alpha(0.06)},
		},
	}
)

// sheenBaked 是一条 sheen 的位图缓存。正方形那张（`bitmap()`）进程内共用一张；
// 非正方形按盒的宽高比另烘一张，`bitmapFor` 里按尺寸缓存。
type sheenBaked struct {
	spec sheenSpec
	once sync.Once
	bmp  *ui.Bitmap

	mu    sync.Mutex
	byBox map[[2]int]*ui.Bitmap
}

func (s *sheenBaked) bitmap() *ui.Bitmap {
	s.once.Do(func() {
		s.bmp = ui.NewBitmap(sheenPixels(s.spec, playerSheenSide, playerSheenSide))
	})
	return s.bmp
}

// sheenBakeSize 按目标盒的宽高比给出烘焙尺寸。基准是长边 128（playerSheenSide）：
// 短边按比例算出来若 ≥ sheenMinShort 就直接用 128×短边；否则按宽高比把长边
// 一起放大到「短边 = sheenMinShort」为止（长边封顶 sheenMaxLong）。两种情况
// 下 w/h 都等于盒的宽高比，把位图拉伸回盒时线性渐变的角度与 CSS 一致。
//
// 为什么必须按宽高比烘：sheen 的径向层按盒的百分比定义（RRX/RRY 是盒宽/盒高的
// 倍数），等比拉伸后与 CSS 完全一致；但线性层的角度（LAngle）是**设备空间**
// 固定值，把一张正方形位图非等比拉到一个宽盒上，线性层的角度就跟着被拉偏了
// （实测 300×36 的胶囊上，预乘通道平均差 ~9.5、峰值 ~48，按比例烘后降到
// ~2.4 / ~24）。
//
// 为什么还要抬短边：宽扁盒按 128 长边算出的短边只有 15–20px（300×36 → 128×15），
// 线性层沿盒高每 2–3 个设备像素才换一次采样，拉伸回盒就是可见的行采样条带。
// 把短边抬到 sheenMinShort（48）后，四条真实盒的峰值预乘差从 24 降到 8。
func sheenBakeSize(boxW, boxH float32) (int, int) {
	if !(boxW > 0) || !(boxH > 0) {
		return playerSheenSide, playerSheenSide
	}
	long, short := boxW, boxH
	vertical := boxH > boxW
	if vertical {
		long, short = boxH, boxW
	}
	lw := float64(playerSheenSide)
	sw := lw * float64(short) / float64(long)
	if sw < float64(sheenMinShort) {
		lw = float64(sheenMinShort) * float64(long) / float64(short)
		if lw > float64(sheenMaxLong) {
			lw = float64(sheenMaxLong)
		}
		sw = lw * float64(short) / float64(long)
	}
	li, si := sheenBakeDim(lw), sheenBakeDim(sw)
	if vertical {
		return si, li
	}
	return li, si
}

// sheenBakeDim 把一个烘焙边长夹到 [1, sheenMaxLong]（四舍五入到整数）。
func sheenBakeDim(v float64) int {
	n := int(math.Round(v))
	if n < 1 {
		n = 1
	}
	if n > sheenMaxLong {
		n = sheenMaxLong
	}
	return n
}

// bitmapFor 返回这条 sheen 铺在 boxW×boxH 的盒上时该用的位图：正方形盒直接用
// 共用那张，其余按宽高比烘一张并缓存（同尺寸只烘一次）。
func (s *sheenBaked) bitmapFor(boxW, boxH float32) *ui.Bitmap {
	w, h := sheenBakeSize(boxW, boxH)
	if w == playerSheenSide && h == playerSheenSide {
		return s.bitmap()
	}
	key := [2]int{w, h}
	s.mu.Lock()
	defer s.mu.Unlock()
	if b, ok := s.byBox[key]; ok {
		return b
	}
	if len(s.byBox) >= sheenBakeCacheMax {
		// 宽高比随窗口尺寸连续变化（播放栏本体），缓存必须封顶：清空重来，
		// 比按 LRU 淘汰简单且够用（同尺寸下一帧只会再烘一次）。
		s.byBox = nil
	}
	b := ui.NewBitmap(sheenPixels(s.spec, w, h))
	if s.byBox == nil {
		s.byBox = make(map[[2]int]*ui.Bitmap)
	}
	s.byBox[key] = b
	return b
}

var (
	sheenGlassBaked     = &sheenBaked{spec: sheenGlass}
	sheenDarkBaked      = &sheenBaked{spec: sheenDark}
	sheenPlayBaked      = &sheenBaked{spec: sheenPlay}
	sheenPlayHoverBaked = &sheenBaked{spec: sheenPlayHover}
	sheenMiniPlayBaked  = &sheenBaked{spec: sheenMiniPlay}
)

// playerSheenBitmap 返回深色 --player-sheen 的位图（历史入口，测试沿用）。
func playerSheenBitmap() *ui.Bitmap { return sheenDarkBaked.bitmap() }

// playerSheenPixels 把深色 --player-sheen 算成一张位图（历史入口，测试沿用）。
func playerSheenPixels(w, h int) *image.NRGBA { return sheenPixels(sheenDark, w, h) }

// premulScaled 把颜色按 alpha 系数 f 缩放后转成预乘 alpha 的 RGBA（各分量 0..1）。
func premulScaled(c style.Color, f float32) (r, g, b, a float32) {
	a = float32(c.A) / 255 * f
	return float32(c.R) / 255 * a, float32(c.G) / 255 * a, float32(c.B) / 255 * a, a
}

// sheenStopsAt 在色停序列上按 CSS 的预乘 alpha 规则插值，返回预乘 RGBA。
func sheenStopsAt(stops []sheenStop, t float32) (r, g, b, a float32) {
	if len(stops) == 0 {
		return 0, 0, 0, 0
	}
	if t <= stops[0].At {
		return premulScaled(stops[0].Col, 1)
	}
	for i := 1; i < len(stops); i++ {
		if t <= stops[i].At {
			span := stops[i].At - stops[i-1].At
			f := float32(0)
			if span > 0 {
				f = (t - stops[i-1].At) / span
			}
			r0, g0, b0, a0 := premulScaled(stops[i-1].Col, 1)
			r1, g1, b1, a1 := premulScaled(stops[i].Col, 1)
			return r0 + (r1-r0)*f, g0 + (g1-g0)*f, b0 + (b1-b0)*f, a0 + (a1-a0)*f
		}
	}
	return premulScaled(stops[len(stops)-1].Col, 1)
}

// sheenPixels 把一条 sheenSpec 算成一张 NRGBA 位图。几何与 CSS 一致：径向是
// 「椭圆尺寸 RRX×RRY、中心 (RCX,RCY)、RStop 处淡到透明」；线性沿 LAngle（与
// mygo 的 LinearGradient 同约定：0° 朝上、90° 向右）按色停插值。径向层在上，
// 按 source-over 合成到线性层上。
func sheenPixels(spec sheenSpec, w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	if w <= 0 || h <= 0 {
		return img
	}
	fw, fh := float32(w), float32(h)
	la := spec.LAngle * math.Pi / 180
	ldx, ldy := float32(math.Sin(float64(la))), float32(-math.Cos(float64(la)))
	lhalf := (abs32(fw*ldx) + abs32(fh*ldy)) / 2
	lx0, ly0 := fw/2-ldx*lhalf, fh/2-ldy*lhalf
	// ::before 的 background-color 底色（原版 sheenMiniPlay 有 rgba(186,230,253,.35)）。
	bgA := float32(spec.Background.A) / 255
	bgR := float32(spec.Background.R) / 255 * bgA
	bgG := float32(spec.Background.G) / 255 * bgA
	bgB := float32(spec.Background.B) / 255 * bgA
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			px, py := float32(x)+0.5, float32(y)+0.5
			// 线性层（底层）。
			var lr, lg, lb, lalpha float32
			if spec.Linear && len(spec.LStops) > 0 {
				lt := float32(0)
				if lhalf > 0 {
					lt = ((px-lx0)*ldx + (py-ly0)*ldy) / (2 * lhalf)
				}
				lr, lg, lb, lalpha = sheenStopsAt(spec.LStops, lt)
			}
			// 径向层（上层）。
			var rr, rg, rb, ralpha float32
			if spec.Radial && spec.RStop > 0 {
				rdx := (px - spec.RCX*fw) / (spec.RRX * fw)
				rdy := (py - spec.RCY*fh) / (spec.RRY * fh)
				rd := float32(math.Hypot(float64(rdx), float64(rdy)))
				if rd < spec.RStop {
					rr, rg, rb, ralpha = premulScaled(spec.RCol, 1-rd/spec.RStop)
				}
			}
			// 径向 over 线性（预乘合成），再 over background-color 底色。
			a := ralpha + lalpha*(1-ralpha)
			i := img.PixOffset(x, y)
			if a > 0 {
				pr := (rr + lr*(1-ralpha)) / a
				pg := (rg + lg*(1-ralpha)) / a
				pb := (rb + lb*(1-ralpha)) / a
				img.Pix[i+0], img.Pix[i+1], img.Pix[i+2] = to8(pr), to8(pg), to8(pb)
			}
			// 合成 over 底色。
			alpha := a + bgA*(1-a)
			if alpha > 0 {
				cr := float32(img.Pix[i+0]) / 255
				cg := float32(img.Pix[i+1]) / 255
				cb := float32(img.Pix[i+2]) / 255
				dr := (cr*a + bgR*(1-a)) / alpha
				dg := (cg*a + bgG*(1-a)) / alpha
				db := (cb*a + bgB*(1-a)) / alpha
				img.Pix[i+0], img.Pix[i+1], img.Pix[i+2] = to8(dr), to8(dg), to8(db)
			} else {
				img.Pix[i+0], img.Pix[i+1], img.Pix[i+2] = to8(bgR), to8(bgG), to8(bgB)
			}
			img.Pix[i+3] = to8(alpha)
		}
	}
	return img
}

// playerSheenKind 区分 `::before` 上该铺哪一条 background-image。
type playerSheenKind int

const (
	sheenKindStatic   playerSheenKind = iota // 工具键 / 静音键 / 暂停的播放键
	sheenKindPlay                            // 主窗播放键
	sheenKindMiniPlay                        // 迷你窗播放键
)

// playerSheenFor 解析某颗按钮这一帧的 `::before` 光泽，对齐原版 background-image
// 在（浅色/深色）×（工具/播放/mini）×（播放态/悬停）之间的层叠结果。
func playerSheenFor(kind playerSheenKind, dark, playing, hovered bool) *sheenBaked {
	// 播放键的 hover 规则（暂停 :hover 1,3,1 / 播放中 [data-playing]:hover 1,4,1）
	// 在浅色与深色下都盖过基态，mini 也一样——悬停时按主窗播放键的 hover 光泽走。
	if kind == sheenKindPlay || kind == sheenKindMiniPlay {
		if hovered {
			if playing {
				return sheenPlayHoverBaked
			}
			return sheenGlassBaked
		}
	}
	if dark {
		// 烟熏玻璃时段 `#player .player-button::before`（1,2,2）统一铺 --player-sheen。
		return sheenDarkBaked
	}
	switch kind {
	case sheenKindMiniPlay:
		// mini 规则 (1,2,2) 盖过 [data-playing] 与 :not([data-playing])，浅色下
		// 与播放态无关，恒用 mini 专属渐变。
		return sheenMiniPlayBaked
	case sheenKindPlay:
		if playing {
			return sheenPlayBaked
		}
	}
	return sheenGlassBaked
}

// playerSheenForTheme 是 playerSheenFor 的视图入口：除时段 / 键族 / 播放态 / 悬停
// 外，还接受「减少透明度」。原版在 `@media (prefers-reduced-transparency: reduce)`
// 下把键面 `::before` 的 `background-image` 整条撤掉（`background-color: …;
// background-image: none`，通用规则 (1,3,2) 盖过所有键自己的光泽），所以那里
// 恒返回 nil——不铺任何 ::before 光泽。拆出来是为了让纯函数 playerSheenFor
// 保持五参、测试不动。
func playerSheenForTheme(t Theme, kind playerSheenKind, playing, hovered bool) *sheenBaked {
	if t.ReducedTransparency {
		return nil
	}
	if t.Mode == "dark" {
		return sheenDarkBaked
	}
	return playerSheenFor(kind, t.Dark, playing, hovered)
}

// playerSheenPaint 是视图画 sheen 的入口（测试可换桩关掉做反证）。
var playerSheenPaint = paintPlayerSheen

// paintPlayerSheen 把 sheen 位图裁到按钮圆角内、拉满整个矩形。
func paintPlayerSheen(p *ui.Painter, r ui.Rect, radius float32, bmp *ui.Bitmap) {
	if r.W < 2 || r.H < 2 || bmp == nil {
		return
	}
	p.Clip(r, radius, func() {
		p.Image(bmp, r, ui.FillBox)
	})
}

// paintBakedSheen 是各组件铺 sheen 的入口：按目标盒的宽高比取位图（bitmapFor）
// 再交给 paintPlayerSheen 画。正方形盒与旧行为逐字节相同，非正方形盒不再把线性
// 层的角度拉偏。
func paintBakedSheen(p *ui.Painter, r ui.Rect, radius float32, baked *sheenBaked) {
	if baked == nil {
		return
	}
	playerSheenPaint(p, r, radius, baked.bitmapFor(r.W, r.H))
}

// playerRim 把 `::before` 的玻璃光泽（按时段/键族/播放态选一条）与 `::after` 的
// 聚光描边接在按钮上，都画在 1px 边框之上、图标之下。radius 必须与按钮自己的
// 圆角一致，否则描边会离边框错位。整圈 opacity 由 playerRimOpacityFn 按
// （dark, tool）给出；sheen 由 playerSheenForTheme 按（时段偏好 + kind + 播放态 +
// 悬停）给出（减少透明度下不铺 ::before 光泽）。
func playerRim(t Theme, b ui.Element, radius float32, tool bool, kind playerSheenKind, playing, hovered bool) ui.Element {
	// 原版 `#player .player-button:focus-visible`（含迷你窗的同一批键）：
	// `outline: 2px solid var(--studio-blue); outline-offset: 2px`。聚光描边
	// 与它互不影响（一个是 ::after、一个是 outline），所以无条件接线。
	b = focusOutline(b, radius, focusStudio)
	opacity := playerRimOpacityFn(t.Dark, tool)
	sheen := playerSheenForTheme(t, kind, playing, hovered)
	if opacity <= 0 && sheen == nil {
		return b
	}
	return b.Draw(func(p *ui.Painter, r ui.Rect) {
		if sheen != nil {
			paintBakedSheen(p, r, radius, sheen)
		}
		if opacity > 0 {
			paintPlayerRim(p, r, radius, opacity)
		}
	})
}

// 图标压印的白色不透明度（原版 svg 的 drop-shadow 颜色）。
const (
	playerIconShadowInk     = 0.70 // #player .player-button svg
	playerPlayIconShadowInk = 0.60 // #player .player-play-button svg
)

// playerIconShadowFn 是视图给图标挂压印的入口（测试可换桩做反证）。
var playerIconShadowFn = playerIconShadow

// playerIconShadow 给图标补原版 `filter: drop-shadow(...)` 的白色压印：在真图标
// 画出来之前，先在 (dx, dy) 处画一份白图标（paintFn 跑在图标之前）。白色副本被
// 真图标盖住，只从下缘露出约 1px 的白边。paintFn 在元素自己的 world 变换下绘制，
// 所以图标自身的 Translate（play 键的 translateX(.5px)）会一并作用到副本上，
// dx/dy 只需表达 drop-shadow 的偏移（play 与其余键都是 (0, 1)）。
// playerIconShadow 给图标画一道下移的同形压印（原版 `.player-button svg
// { filter: drop-shadow(0 1px 0 …) }`）。
//
// 注意：1.0 的元素只有一个 Draw，`Icon` 的字形就是画在它自己的 Draw 里；
// 直接 `icon.Draw(fn)` 会把字形**换掉**（只留白色压印）。所以这里合成一个
// Draw：先画白色压印、再画图标本身（ink 为图标墨色，由调用方传入）。
func playerIconShadow(b ui.Element, svg *ui.SVG, dx, dy, opacity float32, ink any) ui.Element {
	if opacity <= 0 || svg == nil {
		return b
	}
	inkFn, dynamic := ink.(func() style.Color)
	if !dynamic {
		c := ink.(style.Color)
		inkFn = func() style.Color { return c }
	}
	b = b.Draw(func(p *ui.Painter, r ui.Rect) {
		shadow := ui.Rect{X: r.X + dx, Y: r.Y + dy, W: r.W, H: r.H}
		shadowInk := style.Hex("#ffffff").Alpha(opacity)
		if p.Theme().Dark {
			shadowInk = style.Hex("#020914").Alpha(opacity * .35)
		}
		p.Icon(svg, shadow, shadowInk)
		p.Icon(svg, r, inkFn())
	})
	if dynamic {
		ui.Effect(func() {
			inkFn()
			b.Repaint()
		})
	}
	return b
}

// transport 是第 1 列（80px）：播放/暂停（42） + 下一集（32）。
// appPlayerBind 把主窗的播放栏绑到音频引擎：传输键走 App 的播放状态与
// Actions，设置类键走与视频窗共享的 PlayerSettings。视频窗那边是
// videochrome.go 的 videoPlayerBind —— 同一组 player*Items，两个绑定。
func (a *App) appPlayerBind() PlayerBarBind {
	a.PlayerSettings.Ensure()
	return PlayerBarBind{
		Theme:     a.Theme,
		Set:       &a.PlayerSettings,
		Playing:   a.Playing,
		Busy:      a.playerBusy(),
		OnPlay:    a.Act.TogglePlay,
		HasSrc:    a.hasSource(),
		Pos:       a.shownPos(),
		Dur:       a.Dur,
		Buffered:  a.Buffered,
		SeekValue: &a.SeekValue,
		OnSeek: func(sec float64) {
			if a.Act.Seek != nil {
				a.Act.Seek(sec)
			}
		},
		OnFrame: a.seekFrame,
		// 热力对齐用的进度条句柄：不绑就取不到轨道矩形（见 playerHeatPainter）。
		TimelineHandle: &a.progressHandle,
		Segments:       a.SponsorSegments,
		Chapters:       a.chapterMarks(),
		NextTip:        nextTip(),
		CanNext:        a.canNavigate(),
		OnNext:         a.Act.Next,
		ShowVolume:     a.ShowVolume,
		ShowSpeed:      a.ShowSpeed,
		OnVolumeKey: func() {
			a.ShowVolume = !a.ShowVolume
			a.ShowSpeed = false
		},
		OnSpeedKey: func() {
			a.ShowSpeed = !a.ShowSpeed
			a.ShowVolume = false
		},
		ShowPos: true, ShowDur: true, ShowNext: true, ShowEQ: true, ShowSponsor: true,
		Bubble: &a.seekBubbleState,
		Heat:   a.heatBarBind(),
	}
}

// seekFrame 是主窗进度条的状态机：拖动中停在目标值、seek 未落地时等、
// 松手后回落（progressPlan）。视频窗的 OnFrame 是直通播放器，两者共用
// playerTimeline 的输入接线，只有这一段不同。
func (a *App) seekFrame(in PlayerTimelineInput) (bool, float64) {
	if in.Held != a.wasHeld {
		a.SeekStableAt = time.Now() // 交接点：按下 / 松手
	}
	seek, next := progressPlan(progressInput{
		held:    in.Held,
		changed: in.Changed,
		cancel:  in.Cancel,
		busy:    a.SeekBusy,
		settle:  time.Since(a.SeekStableAt),
		pos:     a.Pos,
	}, a.SeekValue, a.wasHeld, seekSettle)
	a.SeekValue = next
	a.wasHeld = in.Held
	return seek, next
}

// chapterMarks 是进度条上的章节分界（0 秒那一条不画）。
func (a *App) chapterMarks() []float64 {
	var marks []float64
	for _, ch := range a.Chapters {
		if ch.From > 0 {
			marks = append(marks, ch.From)
		}
	}
	return marks
}

// shownPos 是进度条左侧时间该显示的位置：操作中显示滑块停的值，
// 其余时候显示真实播放位置。
func (a *App) shownPos() float64 {
	if a.wasHeld || a.SeekBusy {
		return a.SeekValue
	}
	return a.Pos
}

// playerTimeWeight 是原版 `#player .player-time` 的字重（600）。时间列要等宽
// 且比正文实一点：普通字重压在浅色玻璃上看着发虚。
const playerTimeWeight = 600

// timeText 是第 2 / 第 4 列（56px）的时间文本。
func (a *App) timeText(sec float64) { a.timeTextAt(sec, 11, 56) }

// timeTextAt 画一个时间标签：原版 .player-time 是 11px / 600 / 居中 /
// color var(--player-time-color)，mini 下字号收成 9px、列宽 44（其余不变）。
// 主窗与迷你窗共用，字重与颜色只有一处。
//
// 居中必须用 TextAlign(Center)，不是 .Center()：后者只是把**盒子**在父级里
// 摆到居中（justify/align），字号栅格里的文字仍然左对齐，于是同一列里的
// “1:05” 贴左、"1:23:45" 也贴左，看上去两端时间没有水平居中——原版靠
// `text-align: center` 让每一行文字在盒内居中。
//
// 行盒：原版 `#player .player-time { line-height: 18px }`（mini 覆写只改
// font-size 9px，行高仍是 18px）。行高比框架的自然行盒（11px≈17）**高**，
// 正是 LineHeight() 能放大的方向（linebox.go 的显式盒高 + 位移是为「压矮」
// 准备的，把字形推到半像素上会摊薄墨迹）；这里直接给行高倍数 18/字号。
func (a *App) timeTextAt(sec float64, size, width float32) {
	playerTimeText(a.Theme, sec, size, width)
}

// playerTimeInk 是 #player .player-time 的墨色，即原版
// `color: var(--player-time-color, #64748b)`：浅色时段该令牌未定义，落到兜底
// #64748b；烟熏玻璃时段定义为 rgba(51,65,85,.72)。拆成 var 便于测试换桩，
// 无头反证视图真的把按时段取的令牌送到两处时间文本（主窗 11px + mini 9px）。
var playerTimeInk = func(t Theme) style.Color { return t.PlayerTime }

// progress 是第 3 列（1fr）的可拖动进度条，上面叠广告段标记。
// seekSettle 是松手/seek 完成后滑块停在目标值、不跟随播放位置的时长。
const seekSettle = 250 * time.Millisecond

// thumbScaleAnim 是滑块 transform 过渡动画参数（原版
// `transition: transform 100ms ease`，globals.css:3277）。
var thumbScaleAnim = ui.Animation{
	Duration: 100 * time.Millisecond,
	Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1), // ease ≈ CSS ease
}

// progressDisabledOpacity 是进度条禁用态的目标 opacity（原版
// `#player input[type="range"]:disabled { opacity: 0.42; }`）。
// mygo 0.8.0 的 `DimDisabled(false)` 关掉框架对禁用节点的减半，这里就是最终值。
const progressDisabledOpacity = 0.42

// sponsorTolerance 是广告段标记与实际媒体时长的允许差（原版同名常量）。
const sponsorTolerance = 2.0

// playerHeatPainter 返回控件条上弹幕热力的绘制回调，交给栏的 Draw（在栏
// 底色之后、全部子元素之前）。主窗与视频窗共用这一份实现：数据（Points /
// On / Dur）来自各自的绑定，绘制只有 paintHeatBackdrop 一处。
//
// 几何只量一次：热力的横向范围是**进度条轨道**，不是整条栏。进度条是外层
// 24px 盒、轨道左右各内缩 timelineInset，且起点在第一列传输键 / 时间之后；
// 热力必须跟它同一段宽度（左右边界对齐），否则就是一条横跨整窗的背景带
// （用户 2026-11 报的「热力被拉成整个播放栏」）。轨道矩形只能从**已布局**
// 的进度条句柄上取（绑定里的 Track）；还没有布局时就不画 —— 退回整条栏宽
// 的那种「兜底」正是那次回归的成因。
func playerHeatPainter(h *PlayerHeatBind) func(*ui.Painter, ui.Rect) {
	if h == nil || !h.On || h.Dur <= 0 || len(h.Points) == 0 || h.Track == nil {
		return nil
	}
	track := ui.Rect{}
	if b := h.Track.Bounds(); b.W > 0 {
		track = rangeTrackRect(b, timelineGeom)
	}
	points, dur, dark := h.Points, h.Dur, h.Dark
	version, seen, painted := h.Version, h.Seen, h.Painted
	return func(p *ui.Painter, r ui.Rect) {
		// 0.7.0 的局部重绘可能漏掉 Draw 里的热力层：数据版本一变就请一次
		// 整窗重绘，确保新热力画出来。版本不变时不做任何额外请求。
		if seen != nil && *seen != version {
			*seen = version
			p.AnimationFrame()
		}
		out := paintHeatBackdrop(p, r, track, points, dur, dark)
		if painted != nil {
			*painted = out
		}
	}
}

// heatBarBind 是主窗这一帧的热力绑定：只在主窗、开关打开、有数据与时长时
// 存在（迷你窗保持干净）。视频窗在 videochrome.go 里用同一份结构体装它自己
// 的进度条句柄与同一份热力数据。
func (a *App) heatBarBind() *PlayerHeatBind {
	if a.Mini || !a.HeatOn || a.Dur <= 0 || len(a.DanmakuHeat) == 0 {
		return nil
	}
	return &PlayerHeatBind{
		On:      true,
		Points:  a.DanmakuHeat,
		Dur:     a.Dur,
		Dark:    a.Theme.Dark,
		Track:   &a.progressHandle,
		Painted: &a.heatTrack,
		Version: a.HeatVersion,
		Seen:    &a.heatPainted,
	}
}

// heatBarTopInset 是热力面积距播放栏顶边的最小留白（DIP）。播放栏高
// 56：留 24 之后，面积最高只到进度条中线附近，不再顶到栏的描边和上方
// 的时间胶囊；它始终是一条贴底的背景带，而不是一张占满整栏的图表。
const heatBarTopInset = float32(24)

// heatEdge 是热力顶部轮廓的折线缓存；StrokePolyline 会立刻把点拷进
// painter 自己的缓冲，所以这条切片可以跨帧复用。
type heatEdge struct{ pts [][2]float32 }

var heatEdgePool = sync.Pool{New: func() any {
	return &heatEdge{pts: make([][2]float32, 0, 256)}
}}

// paintHeatBackdrop 把弹幕热力画成一条贴底的面积带：高度 = 该时刻的
// 弹幕密度，纯色填充 + 1px 顶边。返回值是实际画出的矩形（没有可画的轨道
// 时为零值），调用方拿它做布局几何断言（见 App.heatTrack）。
//
// 只有一个视觉：面积本身。此前面积按热度逐条变亮、再叠一条独立的折线，
// 看起来像「柱状图 + 折线图 + 热力图」三张图；现在面积用同一个 alpha，
// 顶边只是它的轮廓，不再单独画线。章节分界是另一回事，见 paintTimeline
// 的短刻线。
func paintHeatBackdrop(p *ui.Painter, r, track ui.Rect, points []HeatPoint, dur float64, dark bool) ui.Rect {
	if len(points) == 0 || r.H < 12 || dur <= 0 {
		return ui.Rect{}
	}
	// 深色播放栏会把青色面积吃掉；暗模式换成更亮的青，并抬高透明度。
	fillColor := style.Hex("#38bdf8")
	fillBase, fillGain := float32(0.022), float32(0.070)
	if dark {
		fillColor = style.Hex("#67e8f9")
		fillBase, fillGain = 0.045, 0.12
	}
	// 没有轨道矩形（进度条还没布局 / 这一帧没画）就**不画**：从前退回整条
	// 播放栏宽度，就是用户报的「热力被拉成整个播放栏」（进度条搬进共享
	// 控件条时漏了句柄绑定，这里就总是走那条兜底）。
	if track.W <= 0 {
		return ui.Rect{}
	}
	// 轨道夹进播放栏：两者本应重合，窗口缩放动画中间帧也不会画到栏外。
	x0 := max32(track.X, r.X)
	x1 := min32(track.X+track.W, r.X+r.W)
	if x1 <= x0 {
		return ui.Rect{}
	}
	track = ui.Rect{X: x0, Y: r.Y, W: x1 - x0, H: r.H}
	base := r.Y + r.H - 1
	height := r.H - heatBarTopInset - 1
	if height < 2 {
		height = r.H - 2
	}
	const step = float32(2)
	last := track.X + track.W
	// 先采样顶部轮廓：面积和它的顶边共用同一组点，避免两条曲线错位。
	edge := heatEdgePool.Get().(*heatEdge)
	defer heatEdgePool.Put(edge)
	pts := edge.pts[:0]
	pts = append(pts, [2]float32{track.X, base - height*clamp01(heatAt(points, 0))})
	for x := track.X + step; x < last; x += step {
		frac := clampF(float64((x-track.X)/track.W), 0, 1)
		v := clamp01(heatAt(points, frac))
		pts = append(pts, [2]float32{x, base - height*v})
	}
	pts = append(pts, [2]float32{last, base - height*clamp01(heatAt(points, 1))})
	edge.pts = pts

	// 面积用**等宽 2px 竖条**铺满：旧版就是这么画的，0.7.0 的局部重绘/
	// GPU 路径最稳；颜色用同一个 alpha（不再按热度逐条变亮），整块看起来
	// 是一张面积图，而不是一排深浅不一的柱子。高度仍由热度决定。
	fillAlpha := fillBase + fillGain*1.1
	for x := track.X; x < last; x += step {
		frac := clampF(float64((x-track.X)/track.W), 0, 1)
		v := clamp01(heatAt(points, frac))
		h := height * v
		if h <= 0.5 {
			continue
		}
		w := min32(step, last-x)
		p.Fill(ui.Rect{X: x, Y: base - h, W: w, H: h}, fillColor.Alpha(fillAlpha), 0)
	}
	// 顶边只是同一块面积的轮廓（不是第二组数据）。此前把轮廓整个去掉，
	// 面积太淡看起来像没开；保留一条 1px 的顶边让峰形清楚。
	edgeAlpha := float32(0.38)
	if dark {
		edgeAlpha = 0.55
	}
	p.StrokePolyline(pts, 1, fillColor.Alpha(edgeAlpha))
	return track
}

// paintTimeline 画进度条的轨道、已播进度与滑块。轨道与滑块的画法在
// rangeslider.go（与音量条共用），这里只多出缓冲区与广告段两层。
//
// 原版这套外观是纯 CSS（6px 轨道 + 1px 白边 + 青→蓝渐变填充 + 14px 玻璃
// 滑块），框架默认的 Slider 只有一条素色轨道，所以这里用 SliderBase + 自绘。
//
// 层序与原版的 z-index 一致：外投影 → 缓冲（z-index 0）→ 广告段（z-index 0，
// 在缓冲之上）→ 轨道本体（z-index 1）→ 滑块。缓冲与广告段都**不在**轨道底色
// 之上，而是透过半透明底色显出来（原版就是这么叠的）。
func max32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

// heatAt 在热力桶之间线性插值。
func heatAt(points []HeatPoint, frac float64) float32 {
	if len(points) == 0 {
		return 0
	}
	// HeatPoint.At 是秒，调用方给的 frac 是时间比例；拿不到总时长时
	// 用点索引近似（等价于把最后一个点视为结尾）。
	t := frac * float64(points[len(points)-1].At)
	lo, hi := 0, len(points)-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if float64(points[mid].At) <= t {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo >= len(points)-1 {
		return points[len(points)-1].Value
	}
	a, b := points[lo], points[lo+1]
	span := b.At - a.At
	if span <= 0 {
		return a.Value
	}
	r := float32((t - float64(a.At)) / float64(span))
	return a.Value + (b.Value-a.Value)*r
}

func paintTimeline(p *ui.Painter, r ui.Rect, rp rangePaint) {
	track := rangeTrackRect(r, rp.Geom)
	s := rangeSkinFor(rp.Dark, rp.Hovered)
	if rp.Skin != nil {
		s = *rp.Skin
	}
	paintRangeShadow(p, track, rp.Hovered, s)

	buffered := clamp01(rp.Buffered)
	// 缓冲层最先画：原版这一层 z-index 0，在轨道（z-index 1）之下，
	// 所以是透过 32% 白的轨道底色显出来的青→天蓝，而不是实色。
	if buffered > 0.001 {
		bw := track.W * buffered
		p.FillGradient(ui.Rect{X: track.X, Y: track.Y, W: bw, H: track.H}, ui.LinearGradient{
			From:  rp.bufferedFrom(),
			To:    rp.bufferedTo(),
			Angle: 90,
		}, track.H/2)
		// 缓冲末端的 1px 收尾标记（原版 .player-timeline-buffered::after）。
		p.Fill(ui.Rect{X: track.X + bw - 0.5, Y: track.Y, W: 1, H: track.H},
			rp.bufferedEdge(), 0)
	}
	// 章节分界：轨道顶端的 2px 小刻线。它不是弹幕热力（热力是播放栏
	// 底部那条面积带），画满整个轨道会被误读成另一组柱状数据。
	if rp.Dur > 0 {
		for _, at := range rp.ChapterMarks {
			frac := clampF(at/rp.Dur, 0, 1)
			x := track.X + track.W*float32(frac)
			p.Fill(ui.Rect{X: x, Y: track.Y, W: 1, H: min(2, track.H)},
				style.Hex("#ffffff").Alpha(0.55), 0)
		}
	}
	// 广告段标记：原版这一层是 z-index 0（在轨道 z-index 1 之下，但在缓冲层
	// 之上），所以红色是透过半透明轨道透出来的淡红，而不是压在轨道上的实红。
	if rp.Dur > 0 {
		for _, seg := range rp.Segs {
			if seg.VideoDuration > 0 && abs(seg.VideoDuration-rp.Dur) > sponsorTolerance {
				continue // 分段属于另一版视频，位置对不上，丢掉
			}
			lo := clampF(float64(seg.Start)/rp.Dur, 0, 1)
			hi := clampF(float64(seg.End)/rp.Dur, 0, 1)
			if hi <= lo {
				continue
			}
			x0 := track.X + track.W*float32(lo)
			x1 := track.X + track.W*float32(hi)
			p.Fill(ui.Rect{X: x0, Y: track.Y, W: x1 - x0, H: track.H},
				style.Hex("#f87171").Alpha(0.35), 0)
		}
	}

	paintRangeFill(p, track, rp.Frac, rp.Colors, s)
	if rp.HideIdleThumb && !rp.Hovered && !rp.Held {
		return
	}
	paintRangeThumb(p, rangeThumbX(track, rp.Geom, rp.Frac), r.Y+r.H/2, rp.Hovered, rp.Held, rp.ThumbScale, s)
}

// bufferedFrac 把「已预读的媒体秒数」换算成进度轨道的 0..1 比例。
func bufferedFrac(buffered, dur float64) float32 {
	if dur <= 0 || buffered <= 0 {
		return 0
	}
	return float32(clampF(buffered/dur, 0, 1))
}

// timelinePaint 收集进度条这一帧的绘制输入：悬停 / 拖动态取自框架的指针
// 状态（主窗与迷你窗各有一条进度条，两条共用同一套外观与状态机），
// 缓冲区比例与广告段数据取自 App。thumbScale 由调用方用 AnimateTo 过渡后
// 传入（原版 `transition: transform 100ms ease`）。
func (a *App) timelinePaint(s ui.Element, frac float32, held bool, thumbScale float32) rangePaint {
	var marks []float64
	for _, ch := range a.Chapters {
		if ch.From > 0 {
			marks = append(marks, ch.From)
		}
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	return rangePaint{
		Frac:         frac,
		Buffered:     bufferedFrac(a.Buffered, a.Dur),
		Segs:         a.SponsorSegments,
		Dur:          a.Dur,
		ChapterMarks: marks,
		Hovered:      elHovered(s, "playerbar.go:2517"),
		Held:         held,
		Dark:         a.Theme.Dark,
		Colors:       rangeColorsFor(a.Theme),
		Geom:         timelineGeom,
		ThumbScale:   thumbScale,
	}
}

// playerSlot 是播放栏的定宽列——原版 #player .player-controls 是
// grid-template-columns: 80px 56px 1fr 56px 34px 40px 34px 40px，
// 列宽由列容器决定，**里面按钮一律 32×32**（.player-button）。
// 返回列容器本身：音量 / 倍速弹层要挂在它上面当锚点。
// playerSlot 是控件条里的一列：宽 width、高 height（由键令牌给），build 在
// 其中建键。键居中放在列里，列宽与键宽一致时两键之间就正好是行间距。
func playerSlot(width, height float32, build func()) ui.Element {
	return ui.Box().Style(style.Width(width), style.Height(height), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(build)
}

// volumeButton 是第 5 列（34px）：点开音量弹层。
// sponsorDotColor 把 SponsorBlock 状态映射成状态点颜色。
func sponsorDotColor(status string) style.Color {
	switch status {
	case "loading":
		return style.Hex("#f59e0b")
	case "ok":
		return style.Hex("#22c55e")
	case "error":
		return style.Hex("#ef4444")
	default:
		return style.Hex("#94a3b8")
	}
}

// ---------------------------------------------------------------- 文案
//
// 播放栏控件的 aria-label / title 都按原版（main:src/components/player.tsx）。
// 文案抽成纯函数：既让界面与测试共用同一个事实源，也避免两边各写一份字符串
// 又慢慢漂开（"下一集" / "跳过赞助片段" 就是这么遗留的）。

// playTip 是播放/暂停键的文案（原版 isPlaying ? "暂停" : "播放"）。
func playTip(playing bool) string { return pick(playing, "暂停", "播放") }

// nextTip 是下一集键的文案。原版是「下一个视频」（不是「下一集」）。
func nextTip() string { return "下一个视频" }

// speedTip 是倍速键的文案（原版 `播放速度 ${playbackRate} 倍`）——
// 用**原始数值**（1 → "播放速度 1 倍"），不是 "1.0x" 那个显示标签。
func speedTip(rate float64) string { return fmt.Sprintf("播放速度 %g 倍", rate) }

// eqTip 是均衡键的文案（原版「音量均衡: 开/关」）。
func eqTip(on bool) string { return pick(on, "音量均衡: 开", "音量均衡: 关") }

// sponsorTip 是恰饭跳过键的文案（原版「自动跳过恰饭片段（SponsorBlock）」）。
func sponsorTip() string { return "自动跳过恰饭片段（SponsorBlock）" }

// sponsorStatusLabel 是状态点 tooltip 的前缀（原版 SPONSOR_STATUS_LABEL）。
// Go 内部把「未启用」叫 off（原版叫 disabled），只差这个名字。
func sponsorStatusLabel(status string) string {
	switch status {
	case "loading":
		return "SponsorBlock 查询中…"
	case "ok":
		return "SponsorBlock 已加载"
	case "empty":
		return "SponsorBlock 无片段"
	case "error":
		return "SponsorBlock 查询失败"
	default:
		return "SponsorBlock 未启用"
	}
}

// sponsorStatusTitle 是状态点的 tooltip，复刻原版那串拼接：
// 状态文案 [+ " (N 段)"（仅 ok）] [+ ": 原因"（有原因时）]。
func sponsorStatusTitle(status string, count int, reason string) string {
	s := sponsorStatusLabel(status)
	if status == "ok" {
		s += fmt.Sprintf(" (%d 段)", count)
	}
	if reason != "" {
		s += ": " + reason
	}
	return s
}

// hasSource 报告播放栏是否有可操作的媒体，对应原版播放键/音量/倍速/均衡
// 的 `disabled={!src}`。
//
// 用户 issue #37 ②：「在播放列表中有视频的时候，播放键应该是可操作的状态，
// 而不需要点开播放列表选择视频进行播放」—— 所以除了「当前有曲目」，播放列表
// 里**有条目**也算有源：此时按播放键从列表第一条开始放（见 app 的
// TogglePlay：Current() 为空时走 resumePlaylist）。
func (a *App) hasSource() bool {
	return a.Current() != nil || playlistPlayable(len(a.Playlist), len(a.SeriesPlaylist))
}

// playerBusy 是主窗/迷你窗播放键的忙态。**输出归属优先于音频初始化**：
// 视频窗占着声音时只看 OnState 回传的 VideoBusy，哪怕后台还有一次音频起播
// 没收尾（旧初始化不能把视频已经就绪/暂停的播放键卡在「加载中」）。
// 没有视频时才轮到音频：起播初始化优先于运行中的欠载。
func (a *App) playerBusy() PlayerBusy {
	if a.VideoOpen {
		return a.VideoBusy
	}
	// 视频窗正在开（取地址 + 建窗）：这段时间音频已经让位，只有这一颗键能
	// 说明「点了播放，正在准备」。它必须排在音频之前 —— 此刻 app.Buffering
	// 也可能为真（上一集的收尾），那不代表用户这次点击的状态。
	if a.VideoOpening {
		return PlayerLoading
	}
	if a.Buffering {
		return PlayerLoading
	}
	if a.Waiting && a.Playing {
		return PlayerBuffering
	}
	return PlayerIdle
}

// playlistPlayable 报告「播放列表里有没有可播的东西」：我的列表与合集列表
// 任一非空即可（用户可能停在空的「合集列表」tab 上，而「我的列表」有歌）。
// 抽成纯函数便于测试直接钉住 issue #37 ② 的判据。
func playlistPlayable(userN, seriesN int) bool { return userN > 0 || seriesN > 0 }

// playlistStart 返回「播放键直接起播」应该从哪个列表、第几条开始：当前 tab
// 非空就用它，否则退到另一个非空的列表。两个都空时 ok 为假。
func PlaylistStart(tab, userTab string, userN, seriesN int) (list string, index int, ok bool) {
	// 当前 tab 非空就用它（用户看到的就是这个列表，播它最不意外）。
	if tab == userTab && userN > 0 {
		return userTab, 0, true
	}
	if tab != userTab && seriesN > 0 {
		return tab, 0, true
	}
	// 当前 tab 空：退到另一个非空的列表。
	if userN > 0 {
		return userTab, 0, true
	}
	if seriesN > 0 {
		// 走到这里 tab 一定等于 userTab（另一个分支已覆盖），所以非空的是合集。
		return ListSeries, 0, true
	}
	return "", 0, false
}

// ---------------------------------------------------------------- 弹层

// 弹层右边与锚点列左侧的间距（原版 .player-volume-popover /
// .player-speed-popover 都是 `right: calc(100% + 10px)`，挂在音量 / 倍速
// 的**列容器**上；mini 下是 8px）。
const (
	speedPopoverEdgeGap      = 10
	volumePopoverEdgeGap     = 10
	miniVolumePopoverEdgeGap = 8
)

// playerPopoverVeil 是弹层的 background-color（原版两层的底色）。
//
// 浅色各是各的：音量 `rgba(255,255,255,.34)` + blur(20px)，倍速
// `rgba(255,255,255,.82)` + blur(10px)；五个烟熏玻璃时段都覆写成
// `rgba(71,85,105,.64)`（backdrop-filter 不变）。材质统一走 cssGlass
// （只模糊 + 自己铺底色），不再用 glass.Glass 的 Regular 玻璃 —— 那会把背景
// 提亮、弹层发白（见 cssglass.go）。
func playerPopoverVeil(t Theme, light style.Color) style.Color {
	if t.Mode == "dark" || t.Transparency > 0 {
		return t.surface(light, "#192a40", 0.94)
	}
	if t.Dark {
		return style.Hex("#475569").Alpha(0.64)
	}
	return light
}

// 两层弹层的 backdrop blur 半径（原版：音量 var(--liquid-blur) = 20px，
// 倍速 blur(10px)）。
const (
	volumePopoverBlur = 20
	speedPopoverBlur  = 10
)

// playerPopoverBorder 是音量 / 倍速弹层这一帧的 1px 描边。浅色各用各的玻璃边
// （音量 --glass-border 白 .55、倍速白 .72）；五个烟熏玻璃时段原版把两层弹层的
// `border-color` 都覆写成 rgba(255,255,255,.2)。框架玻璃自带的是**边缘折光**，
// 不是这条 1px 边框 —— 深色下继续沿用浅色边会亮出一圈白描边，所以这里单独覆写。
func playerPopoverBorder(t Theme, light style.Color) style.Color {
	if t.Dark {
		return style.Hex("#ffffff").Alpha(0.20)
	}
	return light
}

// playerPopoverInsets 是音量 / 倍速弹层 box-shadow 的前两层 inset。烟熏玻璃时段
// 原版把弹层的 `--glass-specular` 换成单条 `inset 0 1px 0 rgba(255,255,255,.26)`
// （更淡的顶内高光）。浅色那条 --glass-specular 由框架玻璃的边缘折光近似，这里
// 不再重复。返回 nil 表示这一帧不铺内影。
func playerPopoverInsets(t Theme) []shadowSpec {
	if t.Dark {
		return []shadowSpec{{0, 1, 0, 0, style.Hex("#ffffff").Alpha(0.26)}}
	}
	return nil
}

// playerPopoverLiftSpec 是弹层向下的外投影。浅色近似 `--liquid-shadow-lifted`
// （0 14px 40px 墨 .10）；烟熏玻璃时段原版整条换成 `0 10px 24px rgba(15,23,42,.14)`
// （更紧、更深一档）。声明成函数便于测试逐值钉住。
func playerPopoverLiftSpec(t Theme) shadowSpec {
	if t.Dark {
		return shadowSpec{0, 10, 24, 0, shadowInk.Alpha(0.14)}
	}
	return shadowSpec{0, 14, 40, 0, shadowInk.Alpha(0.10)}
}

// playerPopoverMaterial 给音量 / 倍速弹层上表面。默认是框架 Liquid Glass
// （深色再染 --player-surface 的烟熏色）。减少透明度时原版把两层弹层的
// `backdrop-filter` 整条撤掉并换成不透明底 `background-color: #e6edf4`，所以
// 这里换成一块实底 Box（不再算 backdrop，也不再铺洗光，见
// volumePopoverSheen / speedPopoverSheen）。实底同时补上原版的 1px 描边
// （框架玻璃自带边缘折光，换成实底后由 border 承担）。
//
// 烟熏玻璃时段原版还覆写了 border-color 白 .2（框架玻璃的边缘折光顶不到这条
// 深色描边），所以在玻璃之上再补一条 1px 描边。
//
// 这条描边用**内描环**（`InsetShadow` 的 spread 1）而不是 `.Border`：`.Border`
// 会占布局（contentX = pad + border），而倍速弹层的高度由内容决定（档位 24 +
// 上下 padding 4×2），给它加 1px 边会把面板从 32 撑到 34 —— 原版深浅两时段只
// 换 `border-color`、几何一致，框架玻璃本身也不占布局，所以这里必须同样不占。
// 声明成 var 便于无头测试换桩反证。
var playerPopoverMaterial = func(t Theme, b ui.Element, border style.Color, veil style.Color, blur float32) ui.Element {
	if t.ReducedTransparency {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		return b.Style(style.Background(t.surface(style.Hex(rtPopoverSurface), "#192a40", 1)), style.BorderWidth(1), style.BorderColor(border))
	}
	// 原版两层弹层：backdrop-filter 只模糊，底色是上面那条 backgroundColor。
	// 1px 描边两时段都画（浅色各用各的玻璃边、深色白 .2）；用不占布局的
	// 内描环，倍速弹层高度由内容决定（加 .Border 会从 32 撑到 34）。
	// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// 1px 描环交给 popoverGlass 的 Draw 一起画（1.0 的 Draw 也是单赋值，
	// 这里再挂一个会被洗光那次覆盖；内影则会被 Material 的玻璃盖掉）。
	return b.Material(cssGlassLayer(blur, veil, nil, 1))
}

// 音量 / 倍速弹层的**整面洗光**（原版弹层自己的 `background-image`）。两层弹层
// 都拿框架 `glass.Glass` 当表面，但玻璃自带的是**边缘**折射与 1px 描光，不含这
// 条铺满整面的渐变 —— 原版给弹层铺的洗光此前整个丢了，弹层比原版平一档：
//
//	音量弹层  浅色 `background-image: var(--glass-sheen-static)`；
//	         深色（五个烟熏玻璃时段）被覆写成 `background-image: var(--player-sheen)`。
//	倍速弹层  浅色只有 `background: rgba(255,255,255,.82)`，**没有** background-image；
//	         深色同样被覆写成 `--player-sheen`。
//
// 两条都声明成 var 便于测试换桩反证（返回 nil = 该层这一帧不铺洗光）。
var volumePopoverSheen = func(t Theme) *sheenBaked {
	if t.ReducedTransparency {
		return nil
	}
	if t.Dark {
		return sheenDarkBaked
	}
	return sheenGlassBaked
}

var speedPopoverSheen = func(t Theme) *sheenBaked {
	if t.ReducedTransparency {
		return nil
	}
	if t.Dark {
		return sheenDarkBaked
	}
	return nil
}

// popoverGlass 把一条洗光接在弹层的 `glass.Material` 之上、子控件之下 —— Draw
// 的绘制时机正是「背景之后、子元素之前」，与 CSS 里 `background-image` 排在
// `background-color` 之上、内容之下的层序一致。按弹层圆角裁剪，位图按弹层盒的
// 宽高比烘焙（paintBakedSheen → bitmapFor），线性层角度不被拉偏。
var popoverGlass = func(b ui.Element, radius float32, sheen *sheenBaked) ui.Element {
	if sheen == nil {
		return b
	}
	return b.Draw(func(p *ui.Painter, r ui.Rect) {
		paintBakedSheen(p, r, radius, sheen)
	})
}

// popoverRing 把弹层的 1px 描环与洗光合成**一次** Draw（1.0 的 Draw 是单
// 赋值，分两次挂只留最后一次）。描环画在玻璃之上、子控件之下。
var popoverRing = func(b ui.Element, radius float32, sheen *sheenBaked, border style.Color) ui.Element {
	return b.Draw(func(p *ui.Painter, r ui.Rect) {
		if sheen != nil {
			paintBakedSheen(p, r, radius, sheen)
		}
		// 1px 内描环：Painter.Border 画在盒子边缘、会被元素自身的圆角裁切
		// 吃掉一半，改用四条内缩 1px 的细带（圆角段由左右两条贴边近似）。
		p.Fill(ui.Rect{X: r.X, Y: r.Y + radius, W: 1, H: r.H - 2*radius}, border, 0)
		p.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y + radius, W: 1, H: r.H - 2*radius}, border, 0)
		p.Fill(ui.Rect{X: r.X + radius, Y: r.Y, W: r.W - 2*radius, H: 1}, border, 0)
		p.Fill(ui.Rect{X: r.X + radius, Y: r.Y + r.H - 1, W: r.W - 2*radius, H: 1}, border, 0)
	})
}

// playerSpeedOptionInk 是倍速弹层里档位文字的常态色：浅色 #475569，
// 深色时段 rgba(241,245,249,.78)（激活/悬停仍走 --studio-blue）。
func playerSpeedOptionInk(t Theme) style.Color {
	switch {
	case t.Mode == "dark":
		return t.text(style.Hex("#334155"))
	case t.ReducedTransparency:
		// 原版减少透明度下 `.player-speed-option { color: #334155 }`（实底上的深灰）。
		return style.Hex(rtSpeedOptionInk)
	case t.Transparency > 0:
		// 背景透明度 > 0 时弹层走 Theme.surface（playerPopoverVeil 的第一条
		// 分支）：**浅色外观**拿到的是一块浅底，不能再按烟熏玻璃画浅墨 ——
		// 用户 2026-11-10 报「浅色模式下设置倍速的档位白字看不清」（白字
		// 落在白玻璃上）。深色外观在上面那条已经返回浅墨。
		return style.Hex(rtSpeedOptionInk)
	case t.Dark:
		return style.Hex("#f1f5f9").Alpha(0.78)
	}
	return style.Hex("#475569")
}

// speedPopover 是倍速弹层（原版 .player-speed-popover）：从倍速列
// **左侧横向弹出**的一排档位胶囊（min-width 36、11px/650、圆角 8，
// 白玻璃 0.82 + 14 圆角 + 蓝底 16% 的激活态）。
//
// 位置用 AttachTo 表达「挂在锚点列左侧、与栏垂直居中」（原版 top 50% +
// translateY(-50%)、right calc(100% + 10px)），不再写死窗口坐标。
// 「点弹层外关闭」交给框架的 PressedOutside：它只读这一帧的按下记录
// （原版也是 document 的 pointerdown 判定），不像之前那块全窗捕获层那样
// 参与命中测试 —— 弹层开着时整窗的悬停照常（捕获层会把 hover 全吃掉）。
// 按下锚点（倍速列）不算外部，所以「先开音量再点倍速」不会被当成点外部
// 而关掉刚开的倍速弹层。
// 音量弹层的几何（原版 .player-volume-popover）：184×42 / 圆角 14，内部
// padding 0 10 0 8、gap 8、静音键 26×26；挂在音量列左侧（间距见
// volumePopoverEdgeGap）并与播放栏垂直居中。抽成常量：视图与测试按同一份
// 几何取样，改一处就够。
const (
	// speedPopoverRadius 是倍速弹层圆角（原版 `.player-speed-popover` 的 14）。
	speedPopoverRadius = 14

	volumePopoverW      = 184
	volumePopoverH      = 42
	volumePopoverRadius = 14
	volumePopoverPadL   = 8
	volumePopoverPadR   = 10
	volumePopoverGap    = 8
	volumeMuteSize      = 26

	// volumePopoverEnterScale 是音量弹层入场过渡的起始缩放（原版
	// `.player-volume-popover` 的 `@starting-style { transform: ... scale(.96) }`）。
	volumePopoverEnterScale = 0.96
)

// volumePopoverEnterDuration 是音量弹层入场过渡的时长（原版 `transition` 的
// transform 那条 160ms cubic-bezier(.23,1,.32,1)；opacity 那条是 140ms ease，
// 但框架的 ElementTransition 只给一条曲线，取更显眼的 transform 这条值）。
// 声明成 var 便于测试临时放长，观察入场动画真的在跑。
var volumePopoverEnterDuration = 160 * time.Millisecond

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// volumePopoverEnter 返回音量弹层的入场过渡，对应原版 .player-volume-popover
// 的 `@starting-style`：从右侧中点（transform-origin 100% 50%）缩到 96% 且全透明
// 淡入放大到常态。
//
// 原版 `@media (prefers-reduced-motion: reduce)` 把这条 transition 整个关掉
// （`transition: none`），所以减少动态效果时返回 ok=false —— 弹层直接出现，不淡
// 也不缩。声明成函数便于单测钉住这三条。
func volumePopoverEnter() (*ui.Transition, bool) {
	if reduceMotion() {
		return nil, false
	}
	return &ui.Transition{
		Animation: ui.Animation{Duration: volumePopoverEnterDuration, Ease: ui.CubicBezier(0.23, 1, 0.32, 1)},
		Opacity:   true,
		Pose:      true,
	}, true
}

// volumePopoverAt 是音量弹层（原版 .player-volume-popover：从音量列
// **左侧横向弹出**，184×42 一行：静音钮 + 滑杆）。位置与关闭方式同
// speedPopover：AttachTo 挂列 + PressedOutside 点外部关。
func (a *App) volumePopoverAt(anchor ui.Element, edgeGap, w, h, radius float32) {
	t := a.Theme
	// 原版宽度 184 / 高 42 / padding 0 10 0 8 / 圆角 14；
	// 底 rgba(255,255,255,.34) + 1px 玻璃边 + specular/lifted 阴影。
	// 烟熏玻璃时段原版把 box-shadow 换成 `inset 0 1px 0 白 .26, 0 10px 24px 墨 .14`
	// （见 playerPopoverLiftSpec / playerPopoverInsets）。
	lift := playerPopoverLiftSpec(t)
	// TODO(mygo 1.0): .Shadow(lift.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .AttachTo is not in 1.0: see docs/ui/migration.md
	var panel ui.Element
	// 1.0 的弹层定位不吃 Margin：间距用 Placement.Offset 给。
	ui.AttachTo(anchor, ui.Placement{Side: ui.SideLeft, Align: style.Center, Offset: edgeGap}, func(p ui.Element) {
		panel = p.Style(style.Direction(style.Horizontal), style.Width(w), style.Height(h), style.Padding(0, volumePopoverPadR, 0, volumePopoverPadL), style.Radius(radius), style.Shadow(style.BoxShadow{X: lift.X, Y: lift.Y, Blur: lift.Blur, Spread: lift.Spread, Color: lift.C}), style.Gap(volumePopoverGap), style.Align(style.Center))
		// 表面：默认框架玻璃（深色染烟熏色），减少透明度换成不透明 #e6edf4 实底。
		panel = playerPopoverMaterial(t, panel,
			playerPopoverBorder(t, t.GlassBorder),
			playerPopoverVeil(t, style.Hex("#ffffff").Alpha(0.34)), volumePopoverBlur)
		// 烟熏玻璃时段原版 box-shadow 第一层是 `inset 0 1px 0 白 .26`（浅色那条
		// --glass-specular 由玻璃折光近似），补在玻璃之上。
		panel = applyInsetShadows(panel, playerPopoverInsets(t))
		// 原版音量弹层浅色铺 --glass-sheen-static、深色换成 --player-sheen。
		panel = popoverRing(panel, radius, volumePopoverSheen(t), playerPopoverBorder(t, t.GlassBorder))
		// 入场过渡（原版 .player-volume-popover 的 @starting-style）：
		//
		//	transition: opacity 140ms ease, transform 160ms cubic-bezier(.23,1,.32,1);
		//	@starting-style { opacity: 0; transform: translateY(-50%) scale(.96); }
		//
		// 从「右侧中点、缩到 96%、全透明」淡入放大到常态。原生版此前没有这层，
		// 弹层是硬切出现的（原版倍速弹层确实没有这条 transition，所以只给音量弹层）。
		// 缩放原点 = 原版的 transform-origin: 100% 50%（右中）。
		// TODO(mygo 1.0): a transform's origin is an attribute in 1.0 (s.Origin(x, y), fractions of the box, its center when not set)
		if tr, ok := volumePopoverEnter(); ok {
			panel.Style(style.Origin(1, 0.5), ui.Animate(tr), style.Enter(style.Scale(volumePopoverEnterScale), style.Opacity(0)))
		}
		// TODO(mygo 1.0): this handler changes a.ShowVolume, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		panel.OnPressOutside(func() {
			a.ShowVolume = false
		})
		panel.Children(func() {
			// 静音键：独立的切换（原版 player-volume-mute-button）。
			// 静音态 = 音量 0（原版 `data-active={volume === 0}`，没有独立布尔），
			// 标签 / 材质 / 图标都读同一个判据。
			muted := a.Muted || a.Volume <= 0
			// 原版这颗键是 `aria-pressed={volume === 0}`：屏幕阅读器读出「已按下」
			// 才与标签「取消静音」自洽。mygo 的对应 API 是 Checked（toggle button
			// 角色下读作 pressed），和视觉一样读同一个 muted 判据。
			mute := ui.ButtonBase().Key("volume-mute").Style(style.Width(volumeMuteSize), style.Height(volumeMuteSize), style.Radius(RadiusSmall), style.Align(style.Center), style.Justify(style.Center)).Role(ui.RoleToggleButton).Label(pick(muted, "取消静音", "静音")).
				Tooltip(pick(muted, "取消静音", "静音")).Checked(muted)
			// 原版静音键材质：常态白 .22 底 + slate .2 描边 + 白 .44 内高光（悬停不换面），
			// 已静音只转蓝调墨色/描边（见 playerMuteSurface）。
			playerMuteSurface(a.Theme, mute, muted)
			// 静音键也是 .player-button，原版通用 `:active { transform: scale(.93) }`
			// 对它生效（它不在 :active 改内压/底色的名单里，所以只缩放）。
			playerPressPose(mute)
			// 静音键不在 .52 名单里（继承 .player-button::after 的 1.0）。
			playerRim(a.Theme, mute, RadiusSmall, false, sheenKindStatic, false, false)
			mute.Children(func() {
				ic := volumeIconFor(muted)
				// TODO(mygo 1.0): .TextColor(playerMuteInk(a.Theme, muted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				iconInk := playerMuteInk(a.Theme, muted)
				icon := ui.Icon(ic).Style(style.Width(16), style.Height(16), style.TextColor(iconInk))
				playerIconShadowFn(icon, ic, 0, 1, playerIconShadowInk, iconInk)
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			mute.OnClick(func() {

				if a.Act.ToggleMute != nil {
					a.Act.ToggleMute()

				}

			})

			sb := app10().slider("volume-main")
			if !sb.held.Peek() {
				sb.sig.Set(a.Volume)
			}
			// 音量条就是原版 input.player-volume-slider：轨道/滑块的 CSS 与
			// 进度条逐字相同（同一组 thumb 规则 + 同样的 6px 渐变轨道），
			// 所以这里也用 SliderBase + rangeslider.go 的同一份画法。
			// 之前用的是框架默认滑杆（细轨道 + 实心旋钮），与原版完全不同。
			sl := ui.SliderBase(sb.sig, 0, 1).Style(style.Grow(1), style.Height(timelineH), style.Padding(0, timelineInset, 0, timelineInset)).Label("音量滑块")
			sb.attach(sl)
			// 原版 `#player input[type="range"]:focus-visible`，与进度条同一条规则。
			focusOutline(sl, 0, focusStudio)
			held := sb.held.Peek()
			sl.Draw(func(p *ui.Painter, r ui.Rect) {
				paintRangeBar(p, r, rangePaint{
					Frac:    float32(sb.sig.Peek()),
					Hovered: elHovered(sl, "playerbar.go:2966"),
					Held:    held,
					Dark:    a.Theme.Dark,
					Colors:  rangeColorsFor(a.Theme),
					Geom:    volumeGeom,
				})
			})
			if sb.changed.Peek() {
				sb.changed.Set(false)
				v := sb.sig.Peek()
				// App 的 Volume/Muted 是主窗的真相（每帧同步进 PlayerSettings），
				// 拖动这里直接改它们；PlayerSettings/Act 一并跟随。
				a.Volume = v
				if v > 0 && a.Muted {
					a.Muted = false
				}
				a.PlayerSettings.SetVolume(v)
				if a.Act.SetVolume != nil {
					a.Act.SetVolume(v)
				}
			}
			if a.wasVolHeld && !held && a.Act.PersistVolume != nil {
				a.Act.PersistVolume(a.Volume)
			}
			a.wasVolHeld = held
		})
	})
}

// fmtTime 把秒格式化成 m:ss / h:mm:ss。
func fmtTime(sec float64) string {
	if sec < 0 || sec != sec {
		sec = 0
	}
	s := int(sec)
	h, m, ss := s/3600, (s%3600)/60, s%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, ss)
	}
	return fmt.Sprintf("%d:%02d", m, ss)
}

// speedLabel 是倍速的显示文案（原版 rate===1/2/3 ? toFixed(1) : rate + "x"）：
// 整数档显示一位小数（1.0x/2.0x/3.0x），非整数档原样（0.5x/0.75x/1.25x/1.5x）。
func speedLabel(v float64) string {
	if v == 1 || v == 2 || v == 3 {
		return fmt.Sprintf("%.1fx", v)
	}
	return fmt.Sprintf("%gx", v)
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// speedOptions 是倍速可选项，与旧版的档位一致。
var speedOptions = []float64{0.5, 0.75, 1.0, 1.25, 1.5, 2.0, 3.0}

// miniProgress 是迷你窗的进度条（与主窗的 progress 共用同一套 seek
// 状态机，只是尺寸更小、没有广告段标记）。Slider 同样每帧只构建一次。
func (a *App) miniProgress() {
	hi := a.Dur
	if hi <= 0 {
		hi = 1
	}
	// 与主窗同一套规则与外观（见 progress / paintTimeline）。
	sb := app10().slider("seek-mini")
	if !sb.held.Peek() {
		sb.sig.Set(a.SeekValue)
	}
	s := ui.SliderBase(sb.sig, 0, hi, ui.SliderOptions{Step: 0.1}).Style(style.Grow(1), style.Height(timelineH), style.Padding(0, timelineInset, 0, timelineInset)).Label("播放进度")
	sb.attach(s)
	// 与主窗 progress 同一条原版规则：`disabled={!src || !duration}`。
	// 只用 Dur <= 0 判，理由同主窗 progress 的注释。
	s.Disabled(a.Dur <= 0)
	// 与主窗一致：进度条不再有右键菜单（原来那条「跳到下一个高能」已按用户
	// 2026-11-10 的要求整条去掉）。
	// mini 的进度条也是 `#player input[type="range"]`（`#player` 在迷你窗里
	// 照样存在），同一条 `:focus-visible` 规则。
	focusOutline(s, 0, focusStudio)
	// 禁用态 opacity 对齐原版（同主窗 progress）。
	if a.Dur <= 0 {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		s.DimDisabled(false).Style(ui.LiveOpacity(progressDisabledOpacity))
	}
	held := sb.held.Peek()
	canceled := sb.canceled.Peek()
	changed := sb.changed.Peek()
	sb.canceled.Set(false)
	sb.changed.Set(false)
	if held || changed {
		a.SeekValue = sb.sig.Peek()
	}
	if held != a.wasHeld {
		a.SeekStableAt = time.Now()
	}
	seek, next := progressPlan(progressInput{
		held:    held,
		changed: changed,
		cancel:  canceled,
		busy:    a.SeekBusy,
		settle:  time.Since(a.SeekStableAt),
		pos:     a.Pos,
	}, a.SeekValue, a.wasHeld, seekSettle)
	if seek && a.Act.Seek != nil {
		a.Act.Seek(a.SeekValue)
	}
	a.SeekValue = next
	sb.sig.Set(next)
	a.wasHeld = held

	// 滑块 scale 过渡（原版 `transition: transform 100ms ease`）走 paint-only
	// 持久动画值：Draw 读 Peek，Effect 变化时 Repaint。
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	targetScale := rangeThumbScale(elHovered(s, "playerbar.go:3069"), held)
	thumbAnim := app10().elPoseAnim(s, "mini-progress-thumb-scale", "", targetScale, thumbScaleAnim)
	if reduceMotion() {
		thumbAnim.Jump(targetScale)
	}

	frac := float32(a.SeekValue / hi)
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		sb.w = r.W
		paintTimeline(p, r, a.timelinePaint(s, frac, held, thumbAnim.Peek()))
	})
	ui.Effect(func() {
		thumbAnim.Get()
		s.Repaint()
	})
	a.seekBubble(s, sb.px.Peek(), a.Dur, sb.w)
}

// seekBubbleFadeAnim 是悬停时间气泡的淡入淡出过渡：原版 .player-seek-bubble 的
// `transition: opacity 120ms ease`（globals.css:3182）。声明成 var 便于测试换桩反证。
var seekBubbleFadeAnim = ui.Animation{
	Duration: 120 * time.Millisecond,
	Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1),
}

// .player-seek-bubble 的几何与材质取值（globals.css:3160）。原版这条是
// `padding: 2px 6px; border: 1px solid 白 .72; border-radius: 7px;
// font-size: 10px; line-height: 1.4`（box-sizing: border-box）。
const (
	seekBubbleFont   = 10  // font-size: 10px
	seekBubbleLH     = 1.4 // line-height: 1.4
	seekBubblePadY   = 2   // padding 上下
	seekBubblePadX   = 6   // padding 左右
	seekBubbleBorder = 1   // border 宽度
	seekBubbleRadius = 7   // border-radius
	// 盒高 = 上下 padding 2×2 + 行盒 1.4×10 = 14 + 上下 border 1×2 = 20。
	// 此前写死 18（漏了 `box-sizing` 下 border 也是盒高的一部分），气泡比原版矮 2px。
	seekBubbleH = 2*seekBubblePadY + seekBubbleLH*seekBubbleFont + 2*seekBubbleBorder
)

// seekBubbleTopHighlight 是气泡顶缘的 1px 内高光（原版 box-shadow 的第一层
// `inset 0 1px 1px rgba(255,255,255,.95)`）。此前整条 box-shadow 只画了外投影、
// 漏了这层顶内高光。声明成 var 便于测试换桩反证。
var seekBubbleTopHighlight = func() style.Color { return style.Hex("#ffffff").Alpha(0.95) }

// seekBubbleWidth 按**实测文字宽度**算气泡盒宽：原版 `.player-seek-bubble` 是 auto
// 宽度，`box-sizing: border-box` 下盒宽 = 文字 + 左右 padding 2×6 + 左右 border 1×2。
// 此前用 `len(label)*6.2` 的经验值估算，短标签（如 0:48）偏宽约 4px、长标签
// （1:02:03）偏宽约 7px —— 气泡底比文字宽出一圈。measure 传入实测文字宽。
func seekBubbleWidth(measure func(string) float32, label string) float32 {
	return measure(label) + 2*seekBubblePadX + 2*seekBubbleBorder
}

// seekBubbleMeasure 返回量一段气泡文案宽度的函数。字体必须**显式钉住**
// fontStack：气泡里的 numericText 不设族名，走的是主题的 ui.Theme.Font
// （Shell 里就是 fontStack），而 ui.ShapeText 不传 Font 时取的是框架默认族。
// 两者只在装了 Inter 的机器上恰好同宽——CI 上默认族更窄，量出 25 而实际
// 只占 21，气泡盒比文字宽一圈（TestSeekBubbleWidthMeasured 就是这么红的）。
func seekBubbleMeasure() func(string) float32 {
	attrs := style.Of(style.Font(fontStack), style.FontSize(seekBubbleFont), style.FontWeight(650), style.FontFeatures(tabularNums[0]))
	return func(s string) float32 {
		return ui.ShapeText(s, attrs, 0).Width
	}
}

// seekBubble 是悬停时间气泡（原版 .player-seek-bubble）：指针停在轨道上时，
// 在对应位置的上方 6px 显示那个点的时间。原版只在精确指针下启用（触摸不显示），
// mygo 拿不到指针类型，就一视同仁。
//
// 入场 / 退场走 opacity 过渡（原版 `transition: opacity 120ms ease`）：气泡始终
// 在视图里，over=true 时 opacity 目标 1、否则 0，由 AnimateTo 逐帧逼近。
//
// 文案与位置只在**悬停时**更新（原版 handleTimelineHover 才写 textContent /
// style.left，hideTimelineHover 只翻 data-visible）：移开指针后气泡停在最后
// 悬停的点上原样淡出，不会跟着指针滑走、也不会因为文案清空而缩窄。
func (a *App) seekBubble(s ui.Element, px float32, dur float64, w float32) {
	// 「指针在不在进度条上」以命中链为准（s.Hovered()），而不是
	// PointerPosition 的矩形包含（它的 over 只看矩形）。音量 / 倍速弹层挂在
	// 播放栏右侧、与进度条处在同一水平带，矩形跟进度条重叠：矩形判定会让
	// 在弹层上做选择时也点亮时间胶囊（用户报的「弹窗交互触发下一层进度条的
	// 悬浮逻辑」——正是事件穿透/命中链问题）。Hovered() 读本帧命中链的最上层
	// 元素及其祖先，弹层在上时进度条不在链里，胶囊不会出现；气泡自己是
	// PassThrough，不会把进度条从链里挤掉。
	//
	// PointerPosition 仍要调：它置 flagTrackPointer，框架才会在指针移动时
	// 重画（胶囊要跟着指针走）。
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	over := elHovered(s, "playerbar.go:3152")
	show := over && dur > 0
	span := w - 2*timelineInset
	measure := seekBubbleMeasure()
	if show && span > 0 {
		ratio := clampF(float64((px-timelineInset)/span), 0, 1)
		a.seekBubbleLabel = fmtTime(dur * ratio)
		a.seekBubbleWidth = seekBubbleWidth(measure, a.seekBubbleLabel)
		left := px - a.seekBubbleWidth/2
		if left < 0 {
			left = 0
		}
		if maxLeft := w - a.seekBubbleWidth; left > maxLeft {
			left = maxLeft
		}
		a.seekBubbleLeft = left
	}
	// 气泡宽度按**实测文字宽**算（原版 CSS 是 auto 宽度，靠字体排版决定）。
	label := a.seekBubbleLabel
	bw := a.seekBubbleWidth
	left := a.seekBubbleLeft
	// 文本按原版行盒（line-height 1.4 × 10 = 14）压回并做负 half-leading 位移：
	// 框架的自然行盒是 15（10px 的 ascent+descent），不给显式盒高时文字会溢出
	// 14 的内容盒（气泡盒高 20 − padding 4 − border 2 = 14）。
	th, tsh := textLineBox(seekBubbleFont, seekBubbleLH)
	// 作为进度条的**子元素**挂上去：Absolute 的定位基准是父级的 padding box，
	// 直接建在这里会以「播放栏那一行」为父级，整块位置会偏掉。
	// PassThrough：气泡只是显示，不能把进度条的指针事件吃掉。
	s.Children(func() {
		// TODO(mygo 1.0): .Left(left) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Width(bw) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(style.Hex("#ffffff").Alpha(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(style.Hex("#ffffff").Alpha(0.72)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .InsetShadow(seekBubbleTopHighlight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Shadow(style.Hex("#0f172a").Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		box := ui.Box().Key("seek-bubble").
			Style(style.Position(style.Absolute), style.Left(left), style.Bottom(timelineH+6), style.Width(bw), style.Height(seekBubbleH), style.Align(style.Center), style.Justify(style.Center), style.Padding(seekBubblePadY, seekBubblePadX), style.Radius(seekBubbleRadius), style.Background(style.Hex("#ffffff").Alpha(0.86)), style.BorderWidth(seekBubbleBorder), style.BorderColor(style.Hex("#ffffff").Alpha(0.72)), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: seekBubbleTopHighlight(), Inset: true}, style.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.14)})).PassThrough(true)

		target := float32(0)
		if show {
			target = 1
		}
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		fade := app10().elPoseAnim(box, "seek-bubble-fade", "", target, seekBubbleFadeAnim)
		if reduceMotion() {
			fade.Jump(target)
		}
		box.Style(ui.LiveOpacity(fade))
		if label != "" {
			box.Children(func() {
				numericText(label).Style(style.FontSize(seekBubbleFont), style.FontWeight(650), style.Height(th), style.Translate(0, tsh), style.TextColor(style.Hex("#0f172a")))
			})
		}
	})
}

// clampF 把 v 夹到 [lo, hi]。
func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
