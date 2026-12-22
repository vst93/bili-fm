package view

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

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
// volumePopoverJustOpened / volumePopoverClosed 维护「弹层刚打开」这一帧：
// 只有它跳过 OnPressOutside（打开它的那一下点击落在弹层之外），并从头播
// 入场动画。
func (a *App) volumePopoverJustOpened() bool {
	if a.volPopoverOpen {
		return false
	}
	a.volPopoverOpen = true
	return true
}

func (a *App) volumePopoverClosed() { a.volPopoverOpen = false }

func (a *App) volumePopoverAt(anchor ui.Element, edgeGap, w, h, radius float32, justOpened bool) {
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
		// 视图每帧重建：1.0 的 style.Enter 每帧都会重新入场（停在 opacity 0，
		// 弹层永远看不见 —— 迷你窗点音量键「没有弹出滑轨」的根因）。改成跨帧
		// 动画值驱动入场（同 playerVolumePopover 的做法），只重绘不重建整窗。
		if _, ok := volumePopoverEnter(); ok {
			anim := ui.Animation{Duration: volumePopoverEnterDuration, Ease: ui.CubicBezier(0.23, 1, 0.32, 1)}
			enter := app10().elPoseAnim(panel, "mini-volume-enter", "", 1, anim)
			if justOpened {
				enter.Jump(0)
				enter.Animate(1, anim)
			} else {
				enter.Jump(1)
			}
			panel.Style(style.Origin(1, 0.5), ui.LiveOpacity(enter))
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
				a.ShowVolume = false
			})
		}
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
			// 用户改值立即落进共享设置（含主窗 Act.SetVolume）；拖动期间不重建岛。
			sl.OnChange(func() {
				sb.changed.Set(false)
				v := sb.sig.Peek()
				a.PlayerSettings.SetVolume(v)
				if a.Act.SetVolume != nil {
					a.Act.SetVolume(v)
				}
			})
			sl.OnPress(func(bool) {
				if c := ui.Current(); c != nil {
					c.Post(func() {})
				}
			})
			// 原版 `#player input[type="range"]:focus-visible`，与进度条同一条规则。
			focusOutline(sl, 0, focusStudio)
			held := sb.held.Peek()
			sl.Draw(func(p *ui.Painter, r ui.Rect) {
				paintRangeBar(p, r, rangePaint{
					Frac:    float32(sb.sig.Peek()),
					Hovered: sb.hover.Peek(),
					Held:    sb.held.Peek(),
					Dark:    a.Theme.Dark,
					Colors:  rangeColorsFor(a.Theme),
					Geom:    volumeGeom,
				})
			})
			ui.Effect(func() {
				sb.sig.Get()
				sb.held.Get()
				sb.hover.Get()
				sl.Repaint()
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
	// 用户改值立刻跟手写进 SeekValue；拖动期间迷你岛不重建，滑杆由信号重绘。
	s.OnChange(func() {
		a.SeekValue = sb.sig.Peek()
	})
	s.OnPress(func(bool) {
		if c := ui.Current(); c != nil {
			c.Post(func() {})
		}
	})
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
	// 持久动画值：悬停态读滑杆桥 hover 信号，变化只重绘不重建。
	targetScale := rangeThumbScale(sb.hover.Peek(), held)
	thumbAnim := app10().elPoseAnim(s, "mini-progress-thumb-scale", "", targetScale, thumbScaleAnim)
	if reduceMotion() {
		thumbAnim.Jump(targetScale)
	}
	ui.Watch(func() bool { return sb.hover.Get() }, func(on, _ bool) {
		target := rangeThumbScale(on, sb.held.Peek())
		if reduceMotion() {
			thumbAnim.Jump(target)
		} else {
			thumbAnim.Animate(target, thumbScaleAnim)
		}
	})

	frac := float32(a.SeekValue / hi)
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		sb.w = r.W
		heldNow, changedNow := sb.held.Peek(), sb.changed.Peek()
		fracNow := frac
		if heldNow || changedNow {
			fracNow = float32(clampF(sb.sig.Peek()/hi, 0, 1))
		}
		rp := a.timelinePaint(s, fracNow, heldNow, thumbAnim.Peek(), sb.hover.Peek())
		// 稳态的填充与缓冲读进度信号：引擎心跳只让这条 Effect 重绘进度条。
		if !heldNow && !changedNow {
			rp.Frac = a.ensureProgress().liveFrac()
			rp.Buffered = a.ensureProgress().liveBuffered()
		}
		paintTimeline(p, r, rp)
	})
	ui.Effect(func() {
		thumbAnim.Get()
		sb.sig.Get()
		sb.held.Get()
		sb.hover.Get()
		s.Repaint()
	})
	ui.Effect(func() {
		a.ensureProgress().watch()
		s.Repaint()
	})
	a.seekBubble(s, sb.px, sb.hover, a.Dur, sb.w)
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
func (a *App) seekBubble(s ui.Element, px *ui.Signal[float32], hover *ui.Signal[bool], dur float64, w float32) {
	a.seekBubbleState.draw(s, px, hover, dur, w)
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
