package view

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var transparencyPresets = []struct {
	Value float64
	Label string
}{{0, "不透明"}, {0.15, "轻透"}, {0.25, "通透"}, {0.40, "轻盈"}}

// Only pointer input snaps; keyboard input remains fine-grained and can leave
// a detent without being pulled back to it on each key press.
func snapTransparency(v float64) float64 {
	v = clampAppearanceTransparency(v)
	for _, preset := range transparencyPresets {
		if math.Abs(v-preset.Value) <= 0.012 {
			return preset.Value
		}
	}
	return v
}

func (t Theme) backgroundOpacity() float32 {
	if t.ReducedTransparency {
		return 1
	}
	return float32(1 - t.Transparency)
}

// Stronger backing on floating controls compensates for a more transparent
// window. Foreground content never inherits the background opacity.
func (t Theme) surface(light style.Color, dark string, minimum float32) style.Color {
	if t.Mode == "dark" {
		light = style.Hex(dark).Alpha(minimum)
	}
	if t.ReducedTransparency {
		light.A = 255
		return light
	}
	a := float32(light.A) / 255
	light.A = uint8(math.Round(float64((a + (1-a)*float32(t.Transparency)*0.75) * 255)))
	return light
}

// darkControl keeps small controls legible without the bright light-theme sheen.
func (t Theme) darkControl(b ui.Element, active, hovered bool) ui.Element {
	fill, border := t.Glass, t.GlassBorder
	if hovered {
		fill = t.GlassHover
	}
	if active {
		fill, border = t.surface(style.Transparent, "#1b4058", .48), t.Blue.Alpha(.6)
	}
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if elPressed(b, "appearance.go:60") {
		fill = t.GlassActive
	}
	// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	return b.Style(style.Background(fill), style.BorderWidth(1), style.BorderColor(border), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: t.Highlight, Inset: true}))
}

// glassPaneVeil 是搜索药丸 / 播放栏这两块**大面积**玻璃保留原版 CSS
// 底色令牌的比例。原版是白 .22 / --player-surface .36；整份照铺时用户仍觉得
// “不够透”，这里只留四成，让背后的渐变与封面真正读得出来。小的控件面
// （按钮、抽屉、弹层）不走这两个值，仍按各自令牌给足对比。
// 深色那一档比浅色**再透一大截**：用户 2026-11-11 反馈「深色模式下搜索栏和
// 底部播放栏影响通透性」，浅色还好。深色底本身够暗，veil 薄一点不会伤可读性，
// 而厚一点就会把背后的渐变整块盖成一块深色板。
// 2026-11-11（三）：用户要求「深色再透一些，各档位下至少再透 40%」→ 按 0.6 倍收；
// （五）：再要求「深色再透一半」→ 再乘 0.5。veil 与洗光始终一起收，所以**每一档
// 窗口透明度**下的实际不透明量都同比减少，不是只改默认档。
//
// 现在深色只有浅色 veil 的 4.5%（.018 vs .40）：深色底本来就暗，再厚的 veil 会把
// 背后的渐变整块盖成一块深色板；可读性靠模糊 + 1px 描光 + 控件自身的填充保证。
const (
	glassPaneVeil     float32 = 0.40
	glassPaneVeilDark float32 = 0.018
)

// glassPaneSheenBase / glassPaneSheenBaseDark 是两块大面板在**零窗口
// 透明度**时也保留的洗光比例。veil 减薄之后，烘焙的白色洗光已经是面上一层
// 最大的不透明层；用户第二轮仍要求“再透些”，所以浅色收到 .72，深色再
// 收到 .05——深色底上的白洗光最显“蒙了一层灰”，必须比浅色更克制。
// 抽屉面板不走这个值（见 glassSheenFade），保持原有玻璃质感。
const (
	glassPaneSheenBase     float32 = 0.72
	glassPaneSheenBaseDark float32 = 0.015
)

// glassPaneOpacity 是两块大面板跟随窗口背景透明度的系数。窗口越透，它们
// 也越透，且用平方曲线：前段（0–15%）变化温和，后段（25–40%）明显让出
// 背后的桌面，避免滑块拉满时面板还像一层固定白纱。
//
// 抽屉不跟这条曲线（它的内容更密，仍走线性的 backgroundOpacity）。
func (t Theme) glassPaneOpacity() float32 {
	if t.ReducedTransparency {
		return 1
	}
	b := t.backgroundOpacity()
	return b * b
}

// glassVeil keeps broad panes light: higher window transparency also thins
// their tint, while blur and local control fills preserve content contrast.
func (t Theme) glassVeil(light style.Color, dark string, darkAlpha float32) style.Color {
	if t.Mode == "dark" {
		light = style.Hex(dark).Alpha(darkAlpha)
	}
	if t.ReducedTransparency {
		light.A = 255
		return light
	}
	return light.Alpha(t.backgroundOpacity())
}

// glassSheenFade thins the baked static sheen together with the window
// transparency. The sheen is a fixed bitmap: without this, thinning only the
// veil leaves the white reflection as the largest opaque layer at the top of
// the slider, and the pane stops getting clearer.
func (t Theme) glassSheenFade() float32 {
	if t.ReducedTransparency {
		return 1
	}
	return t.backgroundOpacity()
}

// glassPaneSheenFade is glassSheenFade for the two large panes, which start
// from a thinner base (glassPaneSheenBase) and follow the pane opacity curve
// (glassPaneOpacity) as the window clears. The drawer keeps the full sheen:
// its larger, darker panel needs the glass depth more than these panes need
// to hide the backdrop.
func (t Theme) glassPaneSheenFade() float32 {
	if t.ReducedTransparency {
		return 1
	}
	base := glassPaneSheenBase
	if t.Mode == "dark" {
		base = glassPaneSheenBaseDark
	}
	return base * t.glassPaneOpacity()
}

// glassPaneTint is glassVeil for the two large panes: the original CSS token
// keeps glassPaneVeil of its alpha, then scales with the window transparency
// through glassPaneOpacity. The small controls and the drawer keep glassVeil's
// gentler linear fade.
func (t Theme) glassPaneTint(light style.Color, dark string, darkAlpha float32) style.Color {
	if t.Mode == "dark" {
		light = style.Hex(dark).Alpha(darkAlpha)
	}
	if t.ReducedTransparency {
		light.A = 255
		return light
	}
	return light.Alpha(t.glassPaneOpacity())
}

func (t Theme) panelFill() style.Color {
	return t.glassVeil(drawerPanelFill(), "#142238", .50)
}

func (t Theme) floatingFill() style.Color {
	return t.surface(style.Hex("#f5f8fc").Alpha(0.96), "#18263a", 0.97)
}

func (t Theme) glassSheen() *sheenBaked {
	if t.ReducedTransparency {
		return nil
	}
	if t.Mode == "dark" {
		return sheenDarkBaked
	}
	return sheenGlassBaked
}

func (t Theme) topTool(s topToolStyle, selected, hovered, pressed bool) topToolStyle {
	if t.Mode != "dark" {
		return s
	}
	s.Bg, s.Ink = style.Transparent, t.Muted
	if selected {
		s.Bg, s.Ink, s.Opacity = t.Blue.Alpha(.14), t.Blue, 1
	}
	if hovered || pressed {
		s.Bg, s.Ink, s.Opacity = t.Blue.Alpha(pick[float32](selected, .20, .10)), t.Blue, 1
	}
	if pressed {
		s.Bg = t.GlassActive
	}
	return s
}

// Search tools share one lighting layer. Dark appearance uses a broad, fading
// blue reflection so hover and selection never introduce a white top edge.
func (t Theme) topToolLighting(b ui.Element, kind topToolKind, selected, interactive bool) {
	ap := app10()
	hov, prs := topToolSignals(b)
	if t.Mode != "dark" {
		b.Draw(func(p *ui.Painter, r ui.Rect) {
			l := btnLightTool
			if prs.Peek() {
				l = btnLightPress
			}
			bmp := l.bitmap()
			p.Clip(r, ToolButtonR, func() { p.Image(bmp, r, ui.FillBox) })
		})
		ui.Effect(func() {
			hov.Get()
			prs.Get()
			b.Repaint()
		})
		if interactive {
			b.Style(style.Dynamic(func() style.Attr {
				if prs.Get() {
					return topToolPressLive()
				}
				if hov.Get() {
					return topToolHoverLive(kind)
				}
				return style.Of()
			}))
		}
		return
	}
	targetFor := func(hovered, pressed bool) float32 {
		target := float32(.025)
		if selected {
			target = .065
		}
		if interactive && hovered {
			target = .10
		}
		if pressed {
			target = .025
		}
		return target
	}
	target := targetFor(hov.Peek(), prs.Peek())
	strengthAnim := ap.elPoseAnim(b, "dark-tool-reflection", "", target, navIconBgAnim)
	if reduceMotion() {
		strengthAnim.Jump(target)
	}
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		strength := strengthAnim.Peek()
		p.FillGradient(r, ui.LinearGradient{Angle: 155, Stops: []ui.GradientStop{
			{At: 0, Color: style.Hex("#a9d9f4").Alpha(strength)},
			{At: .55, Color: style.Transparent},
			{At: 1, Color: style.Transparent},
		}}, ToolButtonR)
	})
	ui.Effect(func() {
		strengthAnim.Get()
		b.Repaint()
	})
	b.Style(style.Dynamic(func() style.Attr {
		if prs.Get() {
			return style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 4, Spread: 0, Color: style.Hex("#020914").Alpha(.18), Inset: true})
		}
		return style.Of()
	}))
	update := func(_, _ bool) {
		target := targetFor(hov.Peek(), prs.Peek())
		ap.elPoseAnim(b, "dark-tool-reflection", "", target, navIconBgAnim)
		if reduceMotion() {
			ap.elPoseAnim(b, "dark-tool-reflection", "", target, navIconBgAnim).Jump(target)
		}
	}
	ui.Watch(func() bool { return hov.Get() }, update)
	ui.Watch(func() bool { return prs.Get() }, update)
}

// navIconLighting 给内容操作行 / 工具条那批 .nav-icon-btn 铺常态的径向聚光。
// 浅色沿用原版白 .38 的左上光；深色换低强度冷色反射（btnLightNavDark），
// 不再在深底上压一块白斑。
func (t Theme) navIconLighting(b ui.Element, radius float32) ui.Element {
	if t.Mode == "dark" {
		btnLightNavDark.draw(b, radius)
		return b
	}
	btnLightNav.draw(b, radius)
	return b
}

// navHoverLive / navPressLive 是 nav 族按钮悬停高光与按下内压的动态属性
// 版本（静默 hover/press 状态下由 style.Dynamic 读取）。
var navHoverLive = func(t Theme) style.Attr {
	if t.Mode != "dark" {
		return highlightAttr(navHoverHighlightSpecs())
	}
	return style.Of(
		style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: t.Highlight, Inset: true}),
		style.Shadow(style.BoxShadow{X: 0, Y: -1, Blur: 1, Spread: 0, Color: style.Hex("#020914").Alpha(.28), Inset: true}),
		style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 10, Spread: 0, Color: style.Hex("#020914").Alpha(.22)}),
	)
}

var navPressLive = func(t Theme) style.Attr {
	if t.Mode != "dark" {
		return insetShadowAttr(pressShadowSpecs())
	}
	return style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 4, Spread: 0, Color: style.Hex("#020914").Alpha(.38), Inset: true})
}

func navLiveShadowAttr(t Theme, hovered, pressed bool) style.Attr {
	if pressed {
		return navPressLive(t)
	}
	if hovered {
		return navHoverLive(t)
	}
	return style.Of()
}

// navIconHover 是 .nav-icon-btn 悬停时 ::after 的内高光。深色下原版那条
// 白 .90 顶缘会成为一条扎眼的亮线，改成与抽屉表头深色材质一致的
// t.Highlight（白 .18）再加一道暗底缘与暗投影。
func (t Theme) navIconHover(b ui.Element) ui.Element {
	if t.Mode != "dark" {
		return navHoverHighlight(b)
	}
	// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	b.Style(style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: t.Highlight, Inset: true}))
	// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	b.Style(style.Shadow(style.BoxShadow{X: 0, Y: -1, Blur: 1, Spread: 0, Color: style.Hex("#020914").Alpha(.28), Inset: true}))
	// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	b.Style(style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 10, Spread: 0, Color: style.Hex("#020914").Alpha(.22)}))
	return b
}

// navIconPress 是 .nav-icon-btn:active 的内压阴影。浅色照原版墨 .08；
// 深色背景上那条几乎看不见，换成更深的冷墨，按下仍有“压进去”的深度。
func (t Theme) navIconPress(b ui.Element) ui.Element {
	if t.Mode != "dark" {
		return navPressShadow(b)
	}
	// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	return b.Style(style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 4, Spread: 0, Color: style.Hex("#020914").Alpha(.38), Inset: true}))
}

// Existing detailed component palettes keep their light values. In dark mode
// neutral inks and saturated action colors are mapped to their readable peers.
func (t Theme) text(light style.Color) style.Color {
	if t.Mode != "dark" {
		return light
	}
	alpha := float32(light.A) / 255
	switch {
	case int(max(light.R, light.G, light.B))-int(min(light.R, light.G, light.B)) <= 70:
		if light.R < 70 && light.G < 90 && light.B < 120 {
			return t.Ink.Alpha(alpha)
		}
		if light.R < 175 && light.G < 185 && light.B < 200 {
			return t.Muted.Alpha(alpha)
		}
	case int(light.R) > int(light.G)+30 && int(light.B) > int(light.G)+30:
		return style.Hex("#c4b5fd").Alpha(alpha)
	case int(light.B) > int(light.R)+55 && light.B > light.G:
		return t.Blue.Alpha(alpha)
	case int(light.R) > int(light.G)+55 && light.R > light.B:
		return t.Rose.Alpha(alpha)
	case int(light.G) > int(light.R)+55:
		return t.Mint.Alpha(alpha)
	}
	return light
}

var iconAppearance = icon(`<circle cx="8" cy="8" r="6"/><path d="M8 2a6 6 0 0 1 0 12Z" fill="currentColor" stroke="none"/>`)

// appearanceOptions 是外观面板的四档，顺序即按钮顺序。四颗 Grow(1) 平分
// 同一行：切到哪一档，弹层高度都不变（此前只有三档时就钉过这条）。
var appearanceOptions = []struct{ Mode, Label string }{
	{"light", "浅色"},
	{"dark", "深色"},
	{"auto", "自动"},
	{"system", "跟随系统"},
}

func (a *App) appearanceButton() ui.Element {
	t := a.Theme
	b := ui.ButtonBase().Key("cover-appearance").Style(style.Width(28), style.Height(28), style.Radius(RadiusPill), style.Align(style.Center), style.Justify(style.Center)).Label("外观").Tooltip("外观 · 主题与透明度").
		Expanded(a.ShowAppearance)
	hov := app10().softHover(b, "appearance.go:327")
	styleFor := func(on bool) (bg, border, ink style.Color) {
		bg, border, ink = coverToggleStyle(a.ShowAppearance, on)
		if t.Mode == "dark" {
			bg, border, ink = t.Glass, t.GlassBorder, t.Muted
			if on || a.ShowAppearance {
				bg, ink = t.GlassHover, t.Blue
			}
		}
		return bg, border, ink
	}
	bg, border, _ := styleFor(hov.Peek())
	// 与边上的封面开关同一套：底色 200ms 过渡，按下不缩放。此前这颗键
	// 瞬时换底、按下直接 Scale(.97)，既和邻居不一致，缩放还会在亚像素
	// 落点上让图标“往下跳一下”。
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	if reduceMotion() {
		b.Style(style.Background(bg), style.BorderWidth(1), style.BorderColor(border))
	} else {
		bgAnim := app10().elAnimColorLive(b, "cover-appearance-bg", "", bg, coverToggleAnim)
		b.Style(style.Background(func() style.Color { return bgAnim.Get() }), style.BorderWidth(1), style.BorderColor(border))
	}
	ui.Watch(func() bool { return hov.Get() }, func(on, _ bool) {
		nbg, _, _ := styleFor(on)
		app10().elAnimColorLive(b, "cover-appearance-bg", "", nbg, coverToggleAnim)
	})
	focusOutline(b, RadiusPill, focusStudio)
	b.Children(func() {
		ui.Icon(iconAppearance).Style(style.Width(14), style.Height(14), style.Dynamic(func() style.Attr {
			_, _, ink := styleFor(hov.Get())
			return style.TextColor(ink)
		}))
	})
	// TODO(mygo 1.0): this handler changes a.ShowAppearance, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		a.ShowAppearance = !a.ShowAppearance
	})
	return b
}

func (a *App) persistAppearance() {
	if a.Act.PersistAppearance != nil {
		a.Act.PersistAppearance()
	}
}

func (a *App) appearancePopover(anchor ui.Element) {
	t := a.Theme
	wasOpen := a.ShowAppearance
	ab := app10().boolBridge("appearance", &a.ShowAppearance)
	ui.PopoverBase(anchor, ab.sync(&a.ShowAppearance), func(panel ui.Element) {
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Style(style.Width(320), style.Padding(16), style.Gap(12), style.Radius(14), style.Margin(8, 0, 0, 0), style.Background(t.floatingFill()), style.BorderWidth(1), style.BorderColor(t.GlassBorder), style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: 0, Color: shadowInk.Alpha(0.20)})).Label("外观设置").Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(t.Ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("外观").Style(style.FontSize(14), style.FontWeight(600), style.TextColor(t.Ink), style.Grow(1))
				b := ui.ButtonBase().Key("appearance-close").Style(style.Width(24), style.Height(24), style.Radius(6), style.Align(style.Center), style.Justify(style.Center),
					style.Hover(style.Background(t.GlassHover))).Label("关闭外观设置").Tooltip("关闭")
				b.Children(func() {
					// TODO(mygo 1.0): .TextColor(t.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(iconClose).Style(style.Width(14), style.Height(14), style.TextColor(t.Muted))
				})
				// TODO(mygo 1.0): this handler changes a.ShowAppearance, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				b.OnClick(func() {
					a.ShowAppearance = false
				})
			})
			pref := a.AppearancePref()
			ui.Row().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for _, opt := range appearanceOptions {
					mode, label := opt.Mode, opt.Label
					selected := pref == mode
					b := ui.ButtonBase().Key("appearance-"+mode).Style(style.Grow(1), style.Basis(0), style.Height(36), style.Radius(8), style.Align(style.Center), style.Justify(style.Center)).Label(label + "主题").Role(ui.RoleToggleButton).Checked(selected)
					switch mode {
					case "auto":
						b.Tooltip("跟随系统时间自动切换（18:00–06:00 深色，06:00–18:00 浅色）")
					case "system":
						b.Tooltip("跟随系统深色模式")
					}
					// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					b.Style(style.Background(pick(selected, t.Blue.Alpha(0.14), t.Glass)), style.BorderWidth(1), style.BorderColor(pick(selected, t.Blue.Alpha(0.6), t.Line)))
					b.Children(func() {
						// TODO(mygo 1.0): .TextColor(pick(selected, t.Blue, t.Muted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(label).Style(style.FontSize(13), style.TextColor(pick(selected, t.Blue, t.Muted)))
					})
					focusOutline(b, 8, focusStudio)
					b.OnClick(func() {
						a.SetAppearance(mode, a.Theme.Transparency)
						a.persistAppearance()
					})
				}
			})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(t.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("背景透明度").Style(style.FontSize(12), style.TextColor(t.Muted), style.Grow(1))
				// TODO(mygo 1.0): .TextColor(t.Ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%.0f%%", a.Theme.Transparency*100).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(t.Ink))
			})
			a.transparencySlider()
			ui.Row().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for _, preset := range transparencyPresets {
					selected := math.Abs(a.Theme.Transparency-preset.Value) < 0.00001
					// **不再禁用**（用户 2026-11-11：「透明背景的设置无法点击，
					// 也就是无法配置」）：减少透明度是**系统级**偏好，本应用只是
					// 尊重它；用户仍应能把偏好先调好，等系统开关恢复后立即生效。
					// 禁用只能让他「不知道该去哪儿改」，并不能真的改掉那个值。
					b := ui.ButtonBase().Key(fmt.Sprintf("opacity-%g", preset.Value)).Style(style.Grow(1), style.Basis(0), style.Height(42), style.Radius(7), style.Direction(style.Vertical), style.Align(style.Center), style.Justify(style.Center)).Label(fmt.Sprintf("透明度 %.0f%%", preset.Value*100)).
						Role(ui.RoleToggleButton).Checked(selected)
					if selected {
						b.Style(style.Background(t.Blue.Alpha(0.14)))
					} else {
						b.Style(style.Hover(style.Background(t.Blue.Alpha(0.07))))
					}
					b.Children(func() {
						// TODO(mygo 1.0): .TextColor(pick(selected, t.Blue, t.Ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Textf("%.0f%%", preset.Value*100).Style(style.FontSize(12), style.TextColor(pick(selected, t.Blue, t.Ink)))
						// TODO(mygo 1.0): .TextColor(t.Faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(preset.Label).Style(style.FontSize(10), style.TextColor(t.Faint))
					})
					b.OnClick(func() {
						a.SetAppearance(a.AppearancePref(), preset.Value)
						a.persistAppearance()
					})
				}
			})
			hint := "拖动自由调整 · 靠近推荐刻度自动吸附"
			if t.ReducedTransparency {
				// 说清楚两件事：①为什么调了看起来没变；②去哪儿关。
				// 用户 2026-11-11 就是被「调了没反应」弄糊涂的。
				hint = "系统已关闭透明效果，背景暂为实色；到「设置 › 个性化 › 颜色」开启透明效果后，这里的设置就会生效"
			} else if pref == "auto" {
				hint = fmt.Sprintf("自动 · 当前%s（%s）· 拖动调整",
					pick(t.Mode == "dark", "深色", "浅色"),
					pick(t.Mode == "dark", "18:00–06:00", "06:00–18:00"))
			} else if pref == "system" {
				// 说清「跟随系统」到底跟随到了什么：读到了就跟桌面，没读到
				//（后端不提供读数）就说明白「暂按时间」，不让用户以为选错了。
				if t.SystemKnown {
					hint = fmt.Sprintf("跟随系统 · 当前%s（系统外观）· 拖动调整",
						pick(t.Mode == "dark", "深色", "浅色"))
				} else {
					hint = "跟随系统 · 未读到系统外观，暂按时间切换"
				}
			}
			// 这一行始终只有一个固定位置：自动提示替换原有拖动提示，
			// 不再额外加一行，切换自动时弹层高度不会跳。
			// TODO(mygo 1.0): .TextColor(t.Faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(hint).Style(style.FontSize(10), style.TextColor(t.Faint), style.MaxLines(2))
		})
	})
	if wasOpen && !a.ShowAppearance && a.appearanceHeld {
		a.appearanceHeld = false
		a.persistAppearance()
	}
}

func (a *App) transparencySlider() {
	t := a.Theme
	value := t.Transparency
	// **不再禁用**（用户 2026-11-11：「透明背景的设置无法点击，也就是无法配置」）。
	// 「减少透明度」是系统级偏好，不是本应用的开关：禁用滑块只能让用户
	// 「调不了也不知道为什么」，而值本来就该能先设好。
	//
	// 调了之后**画面暂时不变**（主题里 backgroundOpacity 仍返回 1），所以滑块
	// 旁边那句提示必须说清「系统已关闭透明效果」+「去哪儿开」。
	asb := app10().slider("appearance-transparency")
	s := ui.SliderBase(asb.sig, 0, appearanceTransparencyMax).Key("appearance-transparency").
		Style(style.Width(style.Fill), style.Height(24), style.Padding(0, 8, 0, 8)).Label("调整背景透明度")
	asb.attach(s)
	held := asb.held.Peek()
	// 先消费本帧的改动再回写：点击是同一次 ClickAt 里按下又松开，held 已经
	// 回落，若先把信号重置回旧值，改动就被吞掉（用户报的「滑块点不动」）。
	if asb.changed.Peek() {
		asb.changed.Set(false)
		value = asb.sig.Peek()
		if held || elPressed(s, "appearance.go:505") || asb.takePtr() {
			value = snapTransparency(value)
		}
		a.SetAppearance(a.AppearancePref(), value)
		if !held {
			a.persistAppearance()
		}
	} else if !held {
		asb.sig.Set(value)
	}
	if a.appearanceHeld && !held {
		a.persistAppearance()
	}
	a.appearanceHeld = held
	focusOutline(s, 6, focusStudio)
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		x, width, y := r.X+8, r.W-16, r.Y+r.H/2
		frac := float32(a.Theme.Transparency / appearanceTransparencyMax)
		p.Fill(ui.Rect{X: x, Y: y - 2, W: width, H: 4}, t.Line, 2)
		// 减少透明度下已设的值照常画（用户能看到自己调到哪儿），但整条轨道
		// 调淡一档并转灰，提示「已生效的仍然是实色」。
		fill := t.Blue
		if t.ReducedTransparency {
			fill = t.Faint
		}
		p.Fill(ui.Rect{X: x, Y: y - 2, W: width * frac, H: 4}, fill, 2)
		for _, preset := range transparencyPresets {
			tickX := x + width*float32(preset.Value/appearanceTransparencyMax)
			p.Fill(ui.Rect{X: tickX - 1, Y: y + 5, W: 2, H: 3}, t.Faint.Alpha(0.6), 1)
		}
		p.Shadow(ui.Rect{X: x + width*frac - 7, Y: y - 7, W: 14, H: 14}, 7, 0, 1, 4, 0, shadowInk.Alpha(0.2))
		p.Fill(ui.Rect{X: x + width*frac - 7, Y: y - 7, W: 14, H: 14}, fill, 7)
		p.Fill(ui.Rect{X: x + width*frac - 3, Y: y - 3, W: 6, H: 6}, style.Hex("#ffffff"), 3)
	})
}

// Dark glass reflects light inside its curved edge. An external white fringe
// reads as a bright underline against navy, so this rim fades toward the bottom.
func paintDarkGlassRim(p *ui.Painter, r ui.Rect, radius, opacity float32) {
	if opacity <= 0 {
		return
	}
	strength := min(opacity/.3, float32(1))
	if p.Preferences().HighContrast {
		strength *= 1.6
	}
	ink := style.Hex("#bad8ee")
	stops := []ui.GradientStop{
		{At: 0, Color: ink.Alpha(.22 * strength)},
		{At: .14, Color: ink.Alpha(.12 * strength)},
		{At: .30, Color: ink.Alpha(.04 * strength)},
		{At: .50, Color: ink.Alpha(.015 * strength)},
		{At: .70, Color: ink.Alpha(.04 * strength)},
		{At: .86, Color: ink.Alpha(.12 * strength)},
		{At: 1, Color: ink.Alpha(.22 * strength)},
	}
	paint := func(path ui.Path) {
		b := path.Bounds()
		if b.W <= 0 || b.H <= 0 {
			return
		}
		p.FillPathConicGradient(&path, ui.ConicGradient{
			Stops: stops, Center: ui.Point{X: (r.X + r.W/2 - b.X) / b.W, Y: (r.Y + r.H/2 - b.Y) / b.H},
		})
	}
	if r.W*r.H > playerRimConicMaxArea {
		parts := rimRingParts(r, radius, 1)
		if len(parts) > 0 {
			for _, part := range parts {
				paint(part)
			}
			return
		}
	}
	paint(rimRingPath(r, radius, 1))
}
