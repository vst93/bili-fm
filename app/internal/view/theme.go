package view

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Theme keeps the original time-of-day light palette and layers the user's
// appearance and accessibility preferences over it. Dark describes the player
// material (including the original evening style); Mode selects app appearance.
type Theme struct {
	Period Period
	// Mode is the explicit app appearance; Dark still includes the legacy evening player style.
	Mode         string
	Transparency float64
	// Dark 为真时播放栏使用深色材质；全应用主题以 Mode 为准。
	Dark bool

	// 文字（--studio-ink / muted / faint，时段无关）
	Ink   style.Color
	Muted style.Color
	Faint style.Color

	// 线（--studio-line，时段无关）
	Line style.Color

	// 玻璃（--glass-*，时段无关）
	Glass             style.Color // --glass-bg
	GlassHover        style.Color // --glass-bg-hover
	GlassActive       style.Color // --glass-bg-active
	GlassBorder       style.Color // --glass-border
	GlassBorderBright style.Color // --glass-border-bright（hover 时）
	Highlight         style.Color // --glass-highlight

	// 液态玻璃填充（--liquid-*，时段无关）
	LiquidBg       style.Color // --liquid-bg
	LiquidBgHover  style.Color // --liquid-bg-hover
	LiquidBgActive style.Color // --liquid-bg-active

	// 面板（不透明表面，用于内容区）
	Panel style.Color // --studio-panel
	Soft  style.Color // --studio-soft

	// 强调色（时段无关）
	Blue style.Color // --studio-blue
	Mint style.Color // --studio-mint
	Rose style.Color // --studio-rose

	// 播放栏：只有这一组按时段切（CSS 的 #player 覆盖块）。
	PlayerSurface style.Color
	PlayerBorder  style.Color
	// PlayerEdgeFade 是播放栏上沿那 10px 的淡出色（原版 --player-edge-fade）：
	// 浅色时段是浅蓝 24%，深色时段是灰蓝 11%。用 --player-surface 当淡出色
	// 会得到一条明显的灰带（两者不是一个用处）。
	PlayerEdgeFade style.Color
	PlayerButton   style.Color
	// PlayerTime 是播放栏时间标签的墨色（原版 --player-time-color）：
	// 浅色时段**没有**定义该令牌，落到规则里的兜底 #64748b；烟熏玻璃时段
	// 才覆写成 rgba(51,65,85,.72)。之前视图把深色值硬编码进两处时间文本，
	// 浅色时段的时间比原版暗一档。
	PlayerTime style.Color

	// HighContrast 为真表示桌面要求更高对比（原版 CSS 的
	// `@media (prefers-contrast: more)`，mygo 的 ui.Preferences.HighContrast）。
	// 原版在 globals.css **末尾**有一条 `html:root #player { … }` 覆写块
	//（特异度 1,1,1，压过烟熏玻璃时段那条 1,1,0），只改播放栏的四个令牌。
	// 由 withHighContrast 叠加，**只影响播放栏**。
	HighContrast bool

	// ReducedTransparency 为真表示桌面要求「减少透明度、换成不透明表面」
	//（原版 CSS 的 `@media (prefers-reduced-transparency: reduce)`，对应
	// macOS 的 Reduce Transparency / Windows 关闭透明效果）。它由
	// withReduceTransparency 叠加：把播放栏那层 Liquid Glass 换成原版的
	// 不透明兜底面，并让键面 / 弹层的 `::before` 光泽整条撤掉。**只影响播放栏**。
	ReducedTransparency bool

	// SystemDark / SystemKnown 是桌面外观（Windows 深色模式 / macOS 外观 /
	// Linux 桌面主题）的读数：SystemDark 为真表示桌面此刻是深色，
	// SystemKnown 为假表示还没读到（无头测试、或框架后端未提供）。外观偏好
	// 「system」按它解析；**未知时退回按时间（auto）**，因为「不知道」不该
	// 让界面卡在某一档上。由 App.SetSystemDark 写入，重建路径必须原样带上
	//（见 withPreferences / withHighContrast / withReduceTransparency）。
	SystemDark  bool
	SystemKnown bool

	// 进度条 / 音量条那一对变量（原版 --player-track-border /
	// --player-track-rest）：亮色时段是白 .68 / 白 .32，烟熏玻璃时段收成
	// 白 .28 / 白 .20——轨道在深色玻璃上再铺原来那么亮就会糊成一条白带。
	PlayerTrackBorder style.Color
	PlayerTrackRest   style.Color
}

// appearanceTransparencyMax is intentionally bounded: enough to reveal the
// desktop behind the gradient while leaving the foreground readable.
const appearanceTransparencyMax = 0.40

func clampAppearanceTransparency(v float64) float64 {
	if v != v || v < 0 {
		return 0
	}
	if v > appearanceTransparencyMax {
		return appearanceTransparencyMax
	}
	return v
}

// normalizeAppearance keeps the four user-selectable appearance modes and
// turns empty or unknown stored values into the historical default, light.
func normalizeAppearance(mode string) string {
	switch mode {
	case "auto", "dark", "system":
		return mode
	}
	return "light"
}

// appearanceForPeriod resolves the automatic appearance from the existing
// time-of-day periods: dusk/evening/late night/midnight/predawn paint dark
// (18:00–06:00), dawn through afternoon paint light (06:00–18:00). Sharing
// darkPeriods with the player-bar smoked glass keeps the app and bar in step
// at the same boundaries.
func appearanceForPeriod(p Period) string {
	if darkPeriods[p.Name] {
		return "dark"
	}
	return "light"
}

// resolveAppearance 把用户偏好解析成实际画出来的 light / dark。它是纯函数：
// 输入偏好、桌面深浅（已知与否）与当前时段，输出模式，不读任何全局状态。
//
//   - "light" / "dark"：原样；
//   - "auto"：按时间（18:00–06:00 深色）；
//   - "system"：按桌面深浅；**系统信息未知时退回 auto 的时间表** —— 宁可
//     按老规矩走，也不能让界面停在某一档不动（无头测试、后端不提供读数时
//     都会走到这里）。
func resolveAppearance(mode string, systemKnown, systemDark bool, p Period) string {
	switch normalizeAppearance(mode) {
	case "dark":
		return "dark"
	case "auto":
		return appearanceForPeriod(p)
	case "system":
		if !systemKnown {
			return appearanceForPeriod(p)
		}
		if systemDark {
			return "dark"
		}
		return "light"
	}
	return "light"
}

// withSystem 记下桌面的深浅读数（不改 Mode：重新解析由 withAppearance 做，
// 那里是唯一的解析点）。known 为假时表示还没读到。
func (t Theme) withSystem(known, dark bool) Theme {
	t.SystemKnown, t.SystemDark = known, dark
	return t
}

// withAppearance applies the explicit app appearance after the time-of-day
// and accessibility tokens. "auto" resolves against t.Period and "system"
// against the desktop's reading (see resolveAppearance), so callers can pass
// the user preference straight through. Keeping it as a final layer means
// every glass surface gets the same dark/light decision.
func (t Theme) withAppearance(mode string, transparency float64) Theme {
	mode = resolveAppearance(mode, t.SystemKnown, t.SystemDark, t.Period)
	t.Mode = mode
	t.Transparency = clampAppearanceTransparency(transparency)
	if mode == "dark" {
		t.Dark = true
		t.Ink = style.Hex("#e6edf7")
		t.Muted = style.Hex("#b9c5d6")
		t.Faint = style.Hex("#8fa0b8")
		t.Line = style.Hex("#d7e3f2").Alpha(0.20)
		t.Glass = style.Hex("#132033").Alpha(0.28)
		t.GlassHover = style.Hex("#243751").Alpha(0.42)
		t.GlassActive = style.Hex("#0b1422").Alpha(0.22)
		t.GlassBorder = style.Hex("#9bb9d3").Alpha(0.16)
		t.GlassBorderBright = style.Hex("#bad8ee").Alpha(0.30)
		t.Highlight = style.Hex("#ffffff").Alpha(0.18)
		t.LiquidBg = style.Hex("#142238").Alpha(0.26)
		t.LiquidBgHover = style.Hex("#233754").Alpha(0.38)
		t.LiquidBgActive = style.Hex("#0b1422").Alpha(0.22)
		t.Panel = style.Hex("#152238").Alpha(0.92)
		t.Soft = style.Hex("#1d2b41")
		t.Blue = style.Hex("#38bdf8")
		t.Mint = style.Hex("#2dd4bf")
		t.Rose = style.Hex("#fb7185")
		t.PlayerSurface = style.Hex("#101c2d").Alpha(0.36)
		t.PlayerBorder = style.Hex("#9bb9d3").Alpha(0.14)
		t.PlayerEdgeFade = style.Hex("#0b1422").Alpha(0.14)
		t.PlayerButton = style.Hex("#d7e3f2").Alpha(0.76)
		t.PlayerTime = style.Hex("#c5d2e5")
		t.PlayerTrackBorder = style.Hex("#d7e3f2").Alpha(0.34)
		t.PlayerTrackRest = style.Hex("#d7e3f2").Alpha(0.18)
	}
	// Small glass surfaces follow the window transparency; text stays opaque.
	for _, color := range []*style.Color{&t.Glass, &t.GlassHover, &t.GlassActive,
		&t.LiquidBg, &t.LiquidBgHover, &t.LiquidBgActive, &t.Panel, &t.PlayerSurface} {
		if t.ReducedTransparency {
			color.A = 255
		} else if t.Transparency > 0 {
			a := float32(color.A) / 255
			color.A = uint8(a*(1-float32(t.Transparency)*0.5)*255 + 0.5)
		}
	}
	if mode == "dark" && t.HighContrast {
		t.Ink, t.Muted, t.Faint = style.Hex("#ffffff"), style.Hex("#e2e8f0"), style.Hex("#cbd5e1")
		t.GlassBorder, t.PlayerBorder = style.Hex("#d7e3f2").Alpha(.65), style.Hex("#d7e3f2").Alpha(.65)
		t.Line = style.Hex("#d7e3f2").Alpha(.5)
	}

	return t
}

// darkPeriods 是背景较深、播放栏换烟熏玻璃的时段。
var darkPeriods = map[string]bool{
	"midnight":  true,
	"predawn":   true,
	"dusk":      true,
	"evening":   true,
	"latenight": true,
}

// shadowInk 是 CSS 里所有投影用的墨色（rgba(15, 23, 42, ...)）。
var shadowInk = style.Hex("#0f172a")

// 标题栏窗口控制键组的「内凹玻璃托盘」（原版 #wds-handle-group，
// globals.css:1913-1922）：
//
//	background: rgba(255, 255, 255, 0.06);
//	border: 1px solid rgba(255, 255, 255, 0.18); border-top: 0;
//	box-shadow: inset 0 2px 4px rgba(15, 23, 42, 0.08),
//	            inset 0 -1px 0 rgba(255, 255, 255, 0.12);
//
// 注释写明「no top highlight line」：托盘是从窗顶挂下来的一个凹槽（上边无边框、
// 只有下面两个角跟着窗口圆角），不是一颗浮起的玻璃键。此前原生版只对齐了
// 组内几何（gap / px-1），**这层托盘整个没画** —— Windows / Linux 上两颗窗口键
// 就是直接压在标题栏白玻璃上，比原版少一层「压进表面」的深度。
var (
	tbTrayBg     = style.Hex("#ffffff").Alpha(0.06)
	tbTrayBorder = style.Hex("#ffffff").Alpha(0.18)
	tbTrayInk    = shadowInk.Alpha(0.08)
	tbTrayRim    = style.Hex("#ffffff").Alpha(0.12)
)

// trayRadius 是窗口控制键组（原版 `#wds-handle-group`）托盘**下沿**的圆角。
//
// 原版是 `border-radius: 0 0 var(--app-window-radius) var(--app-window-radius)`，
// 而 --app-window-radius 在**内容层**跟着平台走（Windows 8 / Linux 0 / mini 12）。
// 但那是 WebView 的写法：原版 Linux 置 0 是因为窗口由 GTK 装饰、内容层画圆角
// 会与窗口方角错位。原生版不是这个模型 ——
//
//   - Windows：内容铺满整窗，圆角由 DWM 裁（`tuneWindowFrame` 保留 DWM 圆角），
//     托盘下沿必须跟窗圆角对齐；
//   - Linux：窗口是 Frameless 透明窗，GTK 不画装饰（`useCSD` 排除透明窗），
//     内容铺满整窗且**自己就是圆的**（窗口本身方角，但视觉上内容自己负责形状）。
//     用户 2026-11-11 实测「Linux 下主窗这颗托盘的左下/右下角没有圆角，而
//     Windows 下明明有」—— 两平台本就该是同一样式，分叉只应该来自窗口圆角
//     的实际半径，不应该来自「有没有」。
//
// 所以三平台统一给 8（Win11 给无边框窗的默认圆角就是 8；Linux 没有 DWM，
// 8 就是内容层自己的圆角）。**macOS 不画这颗托盘**（走原生红绿灯），不涉及。
//
// 主窗与迷你窗共用这一个值（用户问的「难道还是分别写的一套？」）：窗控按钮组
// 从托盘到两颗键本来就是同一套实现（`titleBarCtrlTray` +
// `windowControlButtonSized`），差异只在尺寸（30/14 与 20/12）。
//
// 声明成变量是为了让测试能换桩（测试进程的 runtime.GOOS 改不了）。
var trayRadius = func() float32 { return 8 }

// ThemeAt 返回某个时刻的视觉令牌。
func ThemeAt(t time.Time) Theme {
	return ThemeFor(PeriodAt(t.Hour()))
}

// ThemeFor 返回某个时段的视觉令牌。
func ThemeFor(p Period) Theme {
	t := Theme{
		Period: p,
		Mode:   "light",

		Ink:   style.Hex("#1e293b"),
		Muted: style.Hex("#475569"),
		Faint: style.Hex("#64748b"),

		Line: style.Hex("#64748b").Alpha(0.22),

		Glass:             style.Hex("#ffffff").Alpha(0.24),
		GlassHover:        style.Hex("#ffffff").Alpha(0.38),
		GlassActive:       style.Hex("#ffffff").Alpha(0.16),
		GlassBorder:       style.Hex("#ffffff").Alpha(0.55),
		GlassBorderBright: style.Hex("#ffffff").Alpha(0.72),
		Highlight:         style.Hex("#ffffff").Alpha(0.90),

		LiquidBg:       style.Hex("#ffffff").Alpha(0.22),
		LiquidBgHover:  style.Hex("#ffffff").Alpha(0.30),
		LiquidBgActive: style.Hex("#ffffff").Alpha(0.16),

		Panel: style.Hex("#ffffff").Alpha(0.88),
		Soft:  style.Hex("#eef2f7"),

		Blue: style.Hex("#0284c7"),
		Mint: style.Hex("#0d9488"),
		Rose: style.Hex("#e11d48"),

		// 浅色时段的播放栏就是 CSS 里 var(--player-*) 的兜底值。
		PlayerSurface:     style.Hex("#f1f8fd").Alpha(0.36),
		PlayerBorder:      style.Hex("#ffffff").Alpha(0.72),
		PlayerEdgeFade:    style.Hex("#bae6fd").Alpha(0.24),
		PlayerButton:      style.Hex("#334155").Alpha(0.72),
		PlayerTime:        style.Hex("#64748b"),
		PlayerTrackBorder: style.Hex("#ffffff").Alpha(0.68),
		PlayerTrackRest:   style.Hex("#ffffff").Alpha(0.32),
	}

	if darkPeriods[p.Name] {
		t.Dark = true
		// 只有 #player 的令牌变深（globals.css 的 smoked glass 块）。
		t.PlayerSurface = style.Hex("#1e293b").Alpha(0.16)
		t.PlayerBorder = style.Hex("#ffffff").Alpha(0.22)
		t.PlayerEdgeFade = style.Hex("#475569").Alpha(0.11)
		t.PlayerButton = style.Hex("#334155").Alpha(0.84)
		t.PlayerTime = style.Hex("#334155").Alpha(0.72)
		t.PlayerTrackBorder = style.Hex("#ffffff").Alpha(0.28)
		t.PlayerTrackRest = style.Hex("#ffffff").Alpha(0.20)
	}
	return t
}

// withHighContrast 把桌面的高对比偏好叠在时段令牌之上（原版
// `@media (prefers-contrast: more)` 里的 `html:root #player` 块）：
//
//	html:root #player {
//	    --player-time-color: #334155;
//	    --player-border: rgba(51, 65, 85, 0.52);
//	    --player-track-border: rgba(51, 65, 85, 0.58);
//	    --player-track-rest: rgba(51, 65, 85, 0.3);
//	}
//
// 幂等：状态没变时原样返回；从高对比退回普通时按**时段**重新推导（HC 只
// 覆写播放栏那四个令牌，其余令牌与时段一一对应，所以 ThemeFor(Period) 就是
// 基态）。这条块在 CSS 里排在最末、又是 html:root + #player，所以浅色与
// 烟熏玻璃时段的高对比值完全一样（都覆盖成这一套不透明的 slate）。
func (t Theme) withHighContrast(hc bool) Theme {
	if t.HighContrast == hc {
		return t
	}
	if !hc {
		base := ThemeFor(t.Period)
		if t.ReducedTransparency {
			base = base.withReduceTransparency(true)
		}
		return base.withSystem(t.SystemKnown, t.SystemDark)
	}
	t.HighContrast = true
	t.PlayerTime = style.Hex("#334155")
	t.PlayerBorder = style.Hex("#334155").Alpha(0.52)
	t.PlayerTrackBorder = style.Hex("#334155").Alpha(0.58)
	t.PlayerTrackRest = style.Hex("#334155").Alpha(0.30)
	return t
}

// withReduceTransparency 把桌面的「减少透明度」偏好叠在时段令牌之上（原版
// `@media (prefers-reduced-transparency: reduce)` 里的 `html:root #player` 块）：
//
//	html:root #player {
//	    --player-surface: #e6edf4;
//	    --player-sheen: none;
//	    --player-border: rgba(71, 85, 105, 0.28);
//	    --player-edge-fade: rgba(71, 85, 105, 0.08);
//	    --player-shadow:
//	        inset 0 1px 0 rgba(255, 255, 255, 0.72),
//	        0 -8px 20px rgba(15, 23, 42, 0.04);
//	}
//
// 这几条把播放栏从半透明玻璃换成一块不透明的 #e6edf4 面（`backdrop-filter:
// none`，见 playerBarMaterial），并把向上投影收紧成 8/20（见
// playerBarShadowSpec）。除这四个令牌外，键面填充（rgba(248,251,254,.88) / 激活
// #d9eef9）、弹层不透明底与 `background-image: none` 由渲染层读
// Theme.ReducedTransparency 分支给出。
//
// 幂等；退回普通时按**时段**重新推导、并保留高对比（两块的源序是 reduced-
// transparency 在前、contrast 在后，见 withPreferences）。
func (t Theme) withReduceTransparency(rt bool) Theme {
	if t.ReducedTransparency == rt {
		return t
	}
	if !rt {
		base := ThemeFor(t.Period)
		if t.HighContrast {
			base = base.withHighContrast(true)
		}
		return base.withSystem(t.SystemKnown, t.SystemDark)
	}
	t.ReducedTransparency = true
	t.PlayerSurface = style.Hex("#e6edf4")
	t.PlayerBorder = style.Hex("#475569").Alpha(0.28)
	t.PlayerEdgeFade = style.Hex("#475569").Alpha(0.08)
	return t
}

// withPreferences 从**时段基态**重新推导两个无障碍偏好（减少透明度 + 高对比）。
// 原版两条媒体查询的源序是 `prefers-reduced-transparency` 在前、
// `prefers-contrast` 在后，且都写 `html:root #player`：重叠的令牌（--player-border）
// 由高对比那条胜出。所以这里也先叠减少透明度、再叠高对比。
//
// 每次都从 ThemeFor(Period) 重建，所以调用方不必先单独撤掉某一个偏好，
// 两个布尔一起传就得到该时段下正确的合成主题。
func (t Theme) withPreferences(hc, rt bool) Theme {
	base := ThemeFor(t.Period)
	if rt {
		base = base.withReduceTransparency(true)
	}
	if hc {
		base = base.withHighContrast(true)
	}
	// 桌面深浅读数必须跟着走：漏一条重建路径，「system」就会在偏好重推后
	// 悄悄退回按时间（面板选着 system，主题却不跟系统）。
	return base.withSystem(t.SystemKnown, t.SystemDark).withAppearance(t.Mode, t.Transparency)
}

// CoverPlaceholder 是封面还没加载出来时的底色。
func (t Theme) CoverPlaceholder() style.Color {
	if t.Dark {
		return style.Hex("#ffffff").Alpha(0.08)
	}
	return style.Hex("#0f172a").Alpha(0.08)
}

// drawerPanelFill is the light drawer tint over its shared backdrop blur.
// Theme.panelFill coordinates it with window transparency and dark appearance.
func drawerPanelFill() style.Color {
	return style.Hex("#ffffff").Alpha(0.40)
}

// liquidGlass 给元素套上液态玻璃材质。
//
// 原版是 .liquid-glass：::before 半透明填充 + backdrop-filter 模糊，
// ::after 1px 聚光描边（conic-gradient 遮罩）。原生界面画不了
// backdrop-filter（见 PLAN.md 的取舍），这里用「半透明填充 + 1px 亮边 +
// 两层投影（--liquid-shadow）」近似。
func (t Theme) liquidGlass(e ui.Element) ui.Element {
	// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	return e.Style(style.Background(t.LiquidBg), style.BorderWidth(1), style.BorderColor(t.GlassBorder), style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: 0, Color: shadowInk.Alpha(0.07)}), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 4, Spread: 0, Color: shadowInk.Alpha(0.03)}))
}

// liquidGlassHover 是 hover 态的液态玻璃（背景变亮、描边变亮、投影抬高）。
func (t Theme) liquidGlassHover(e ui.Element) ui.Element {
	// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	return e.Style(style.Background(t.LiquidBgHover), style.BorderWidth(1), style.BorderColor(t.GlassBorderBright), style.Shadow(style.BoxShadow{X: 0, Y: 16, Blur: 38, Spread: 0, Color: shadowInk.Alpha(0.11)}), style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: shadowInk.Alpha(0.04)}))
}

// uiTheme 让输入框、滚动条和 tooltip 跟随当前深浅色主题。
func (t Theme) uiTheme() *ui.Theme {
	th := ui.LightTheme()
	if t.Mode == "dark" {
		th = ui.DarkTheme()
	}
	th.Background = style.Transparent // 背景由 Shell 自己画时段渐变
	// 三平台统一字体（见 font.go）：拉丁用内置 Inter，中文按 PingFang →
	// YaHei → Noto Sans CJK 的顺序回退。写成主题级，所有元素继承。
	th.Font = fontStack
	th.Surface = style.Hex("#ffffff").Alpha(0.80)
	th.SurfaceHover = style.Hex("#ffffff").Alpha(0.92)
	th.SurfacePressed = t.LiquidBgActive
	th.Border = style.Hex("#94a3b8").Alpha(0.35)
	th.Text = style.Hex("#334155") // 原版输入框是 text-slate-700
	th.TextMuted = style.Hex("#94a3b8")
	th.Accent = t.Blue
	th.AccentHover = style.Hex("#0369a1")
	th.AccentPressed = style.Hex("#075985")
	th.AccentText = style.Hex("#ffffff")
	// mygo 0.8.0 起，**非活动窗口**的强调色会像 AppKit 那样淡成灰色
	// （Theme.InactiveAccent，默认给一个灰）。本仓库的强调色几乎全是自绘的
	// （t.Blue 直写在按钮/选中/滑块上），不会跟着灰，于是后台窗口会出现
	// 「框架控件变灰、自绘控件仍蓝」的半灰界面。
	//
	// 这里显式设成 Accent，让**每个窗口**都保持主题蓝，与自绘控件一致：
	// 这是个常驻托盘的浮窗应用，窗口失焦（去浏览器里挑视频）是常态，
	// 淡成灰反而让播放/收藏状态看起来像失效了。
	th.InactiveAccent = th.Accent
	th.Danger = t.Rose
	th.Warning = style.Hex("#d97706")
	th.Success = style.Hex("#16a34a")
	th.Selection = t.Blue.Alpha(0.25)
	th.Focus = t.Blue.Alpha(0.55)
	th.Inverse = t.Ink
	th.InverseText = style.Hex("#ffffff")
	// 原版滚动条：6px 宽、拇指 rgba(100,116,139,.3)。
	//
	// 原版 globals.css 里有**两条**声明：
	//
	//	* { scrollbar-color: rgba(100,116,139,.35) transparent }   ← Firefox 专用
	//	*::-webkit-scrollbar-thumb { background: rgba(100,116,139,.3) }  ← 真正生效
	//
	// Tauri 两端都是 WebView（Windows = WebView2/Chromium，Linux = WebKitGTK），
	// 都走 ::-webkit-scrollbar，所以用户看到的拇指是 .3。此前抄的是 Firefox 那条
	// .35，比原版实际渲染深 5% alpha。
	th.Scrollbar = style.Hex("#64748b").Alpha(0.30)
	th.ScrollbarWidth = 6
	th.Radius = RadiusSmall
	// tooltip 延迟：框架默认 0.6s（浏览器 title 属性的一档）。这是个常驻托盘的
	// 浮窗应用，播放栏与抽屉表头一排排全是图标键（55 处 tooltip），鼠标顺手
	// 划过去想确认「这颗是啥」时要等 0.6s 才显形，实际用起来就是「没有 tooltip」。
	// 收到 0.35s：仍要「停一下」才出（不误触），但不再让人怀疑键没说明。
	th.TooltipDelay = tooltipDelay
	if t.Mode == "dark" {
		th.Surface, th.SurfaceHover, th.SurfacePressed = t.Panel, t.GlassHover, t.GlassActive
		th.Text, th.TextMuted, th.Border = t.Ink, t.Faint, t.Line
		th.AccentHover, th.AccentPressed = style.Hex("#bae6fd"), style.Hex("#38bdf8")
		th.InverseText = style.Hex("#17212e")
		th.Scrollbar = t.Faint.Alpha(0.45)
	}
	return th
}

// tooltipDelay 是图标键的 tooltip 延迟（原版是浏览器的 title 属性，约 1s；
// 原生版取 0.35s，理由见 uiTheme 里的说明）。
const tooltipDelay = 350 * time.Millisecond

// 尺寸常量，取自原版的布局（titleBar 36px、mini 标题栏 24px、
// #video-info 固定 366px 等）。
const (
	TitleBarHeight = 36
	MiniTitleBar   = 24
	PlayerBarPad   = 10
	// titleBarFontWeight 是标题栏文字的字重。原版 `.app-title-bar` 自己声明
	// `font-weight: 500`，品牌 <span class="text-sm"> 与「设置」<button> 都
	// 继承它；原生版此前品牌写 600、设置钮默认 400，同字号下两边墨迹落点差
	// 1~1.5px（CJK 字形对字重更敏感），看上去就是「设置钮往下沉了」。
	// 见 shell.go 的 titleBar / settingsButton。
	titleBarFontWeight = 500
	// tbWinCtrlGap / tbWinCtrlPadX / tbWinCtrlPadY 是标题栏窗口控制键组（原版
	// #wds-handle-group）的间距与内边距：`flex items-center gap-1 px-1 py-0.5`
	// （main:src/components/titleBar.tsx:411）——gap-1 = 4px、px-1 = 4px、
	// py-0.5 = 2px（globals.css:1913 的 `padding: 2px 4px !important` 同值）。
	//
	// 托盘还有一条 1px 边框（上边为 0，见 tbTrayBorder），所以关闭键右缘离窗口
	// 右边 = 栏内边距 16 + 组边框 1 + px-1 4 = **21**（box-sizing: border-box：
	// 边框在组宽之内，把内容整体往左推 1px）。此前只算了 padding，写的是 20。
	tbWinCtrlGap  = 4
	tbWinCtrlPadX = 4
	tbWinCtrlPadY = 2
	// tbWinCtrlSize 是主窗窗口键的边长（原版 `.app-title-bar-btn` 30×30，
	// globals.css:1493；迷你模式收到 20，见 mini.go 的 miniWinCtrlSize）。
	tbWinCtrlSize = 30
	// PlayerBarHeight 是播放栏（#player）的高度。原版 .home-stage 是
	// `height: calc(100% - 56px)`，而 100% 基准 .app-main 会被 flex-grow 撑满
	// 整窗（见 homeStage），所以主区**只**减播放栏高度、不减标题栏 ——
	// 标题栏那 36px 实际由主区探到播放栏底下消化。见 homeStage 的说明。
	PlayerBarHeight = 56
	Radius          = 8
	RadiusSmall     = 6
	RadiusPill      = 999

	// 搜索药丸（.home-searchbar）：max-width 520、高 46、圆角 13、
	// 内边距 4；内腔按钮圆角 = 13 - 7 = 6。
	SearchBarWidth  = 520
	SearchBarHeight = 46
	SearchRadius    = 13
	SearchPadding   = 4
	// 内腔高 36 = 46 - 2(外框边框) - 8(外框 padding)；圆角 = 13 - 5 = 8。
	SearchSlotH = 36
	SearchSlotR = 8
	ToolButton  = 32
	ToolButtonR = 6
	AvatarSize  = 36

	// 搜索键内联 spinner（原版 .search-submit-spinner）：14×14、2px 描边，
	// 复用 dialog-spin 关键帧（0.7s linear infinite）。原生版此前用框架的
	// ui.Spinner（辐条式）且画成 18px，与原版「细环 + 顶弧」的 14px 不对。
	searchSubmitSpinnerSize = 14
	searchSubmitSpinnerRing = 2

	// 原版两组图标按钮（globals.css）：
	//   .video-content-actions .nav-icon-btn  34×34 圆角 8
	//   .video-context-dock .nav-icon-btn     34×34 圆角 7
	// 内容操作行（点赞/投币/收藏/浏览器/视频/弹幕）与工具条（搜索/选集/合集/
	// 播放列表）都比搜索栏里的 .top-tool-btn（32/6）大一圈。
	ContentIcon  = 34
	ContentIconR = 8
	DockIcon     = 34
	DockIconR    = 7

	// titleBarBrandWidth 是标题栏品牌的隐藏断点（原版 titleBar.tsx：windowWidth <= 600
	// 时整个 .title-bar-brand 不显示）。
	titleBarBrandWidth = 600
)

// iconOpticalSize 是内容操作行 / 工具条里图标的**光学尺寸**，逐值对应原版
// globals.css:2556 的一条统一覆写：
//
//	.video-content-actions .nav-icon-btn > svg,
//	.video-context-dock .nav-icon-btn > svg { width: 20px; height: 20px }
//
// JSX 里 source 写的是 18 / 20 两种 size，但 `size` 落到 SVG 的 width/height
// **表现属性**上，而 CSS 里表现属性的优先级最低 —— 原版 DOM 里这两组的 svg
// 实际一律 20px（原版注释：「统一图标光学尺寸：源码里混着 18/20 两种规格，
// 同排看有微妙的参差」）。cd94979 换 icon-park path 时按 JSX 把浏览器 / 视频 /
// 弹幕三枚改成了 18，把这条覆写漏掉了。
//
// 声明成变量便于测试换桩反证接线。
var iconOpticalSize float32 = 20

// navIconKind 区分三族 .nav-icon-btn 的**基础透明度**（原版 globals.css 各写一条）：
//
//	.nav-icon-btn                                opacity .92
//	.video-content-actions .nav-icon-btn         opacity .82
//	.video-context-dock .nav-icon-btn            opacity .78
//
// 内容行 / 工具条的覆盖规则与 `.nav-icon-btn:hover { opacity: 1 }` 同特异度
// （0,2,0）但源序在后，所以这两族的按钮**悬停时也不会回到 1**——是个常量；
// 禁用走 `.nav-icon-btn:disabled { opacity: .3 }`（源序最末、同特异度，赢），
// 由 disableNav 负责。
type navIconKind int

const (
	navIconGeneric navIconKind = iota // 通用 .nav-icon-btn（如合作 UP 主选择键）
	navIconContent                    // .video-content-actions .nav-icon-btn
	navIconDock                       // .video-context-dock .nav-icon-btn
)

// navIconRestOpacityFor 给出某族 `.nav-icon-btn` 的常态度。声明成变量便于测试
// 换成直通（1.0）做反证。
var navIconRestOpacityFor = func(k navIconKind) float32 {
	switch k {
	case navIconContent:
		return 0.82
	case navIconDock:
		return 0.78
	}
	return 0.92
}

// navIconStatValueOpacity 是 `.nav-stat-value`（按钮下方的计数）的透明度。原版
// 数值是 `.nav-icon-btn` 的子元素，随按钮一起吃到 `.video-content-actions
// .nav-icon-btn` 的 .82 与 `:disabled` 的 .34；原生版把数值画在按钮**之外**
// （34×(34+13) 的列里），所以要显式补上同一层。数值自己不是禁用节点，直接
// 给原版的绝对值 .34（按钮那边写的是同一个绝对值，见 disabled.go）。
var navIconStatValueOpacity = func(off bool) float32 {
	if off {
		return navIconDisabledOpacity
	}
	return navIconRestOpacityFor(navIconContent)
}

// titleBarShowsBrand 报告某窗口宽度下标题栏是否显示品牌（logo + bili-FM + 设置）。
func titleBarShowsBrand(width float32) bool { return width > titleBarBrandWidth }

// minF 是 float32 的两值取小。
func minF(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

// titleBarButtonStyle 返回标题栏图标键（.app-title-bar-btn / #switch-window-mode）
// titleBarButtonStyle 返回标题栏图标键 / 迷你窗窗口控制键这一帧的视觉。
// 对应原版 CSS（globals.css）：
//
//	常态  background transparent; color --studio-muted; opacity .72
//	悬停  background-color --glass-bg-hover（白 .38）; color #0284c7; opacity 1
//	激活  （迷你窗图钉 aria-pressed=true）background-color --glass-bg-hover;
//	      color --studio-blue; opacity 1; box-shadow inset 0 1px 1px --glass-highlight
//	按下  background-color --glass-bg-active（白 .16）; transform scale(.94)
//
// 悬停与激活的底色都是白 .38、图标色都是 --studio-blue（#0284c7），所以两者
// 共用一套；激活额外叠内高光（原版 ::after 的 inset 高光）。
// 按下时底色换 --glass-bg-active（白 .16）：原版 `.mini-window-controls button:
// active:not(:disabled)` 用 `!important` 把背景从 hover 的 --glass-bg-hover 覆盖成
// --glass-bg-active，且 `[aria-pressed="true"]` 那条规则带 `:not(:active)` 排除。
func titleBarButtonStyle(t Theme, active, hovered, pressed, disabled bool) (bg, ink style.Color, opacity float32, highlight bool) {
	if disabled {
		return style.Transparent, t.Muted, 0.34, false
	}
	if active || hovered {
		if pressed {
			return t.GlassActive, t.Blue, 1, true
		}
		return t.GlassHover, t.Blue, 1, true
	}
	if pressed {
		return t.GlassActive, t.Muted, 0.72, true
	}
	return style.Transparent, t.Muted, 0.72, false
}

// titleBarBtnPinSpecs 是「置顶」时**直接挂在按钮上**的单层内高光。原版：
//
//	body.mini-mode .mini-window-controls button[aria-pressed="true"]
//	    :not(:hover):not(:active):not(:focus-visible) {
//	    box-shadow: inset 0 1px 1px --glass-highlight;
//	}
//
// 这条 box-shadow 不在按钮的 `transition: color…, opacity…, transform…` 列表里，
// 所以它当帧到位（换目标不淡入淡出）。
func titleBarBtnPinSpecs() hoverHighlight {
	return hoverHighlight{Inset: []shadowSpec{{0, 1, 1, 0, style.Hex("#ffffff").Alpha(0.90)}}}
}

// titleBarBtnAfterSpecs 是 ::after 那层三条阴影：
//
//	.app-title-bar button::after / .mini-window-controls button::after /
//	#switch-window-mode::after {
//	    box-shadow: inset 0 1px 1px --glass-highlight /
//	                inset 0 -1px 1px 墨 .03 / 0 2px 10px 墨 .045;
//	    opacity: 0; transition: opacity 0.18s ease;
//	}
//
// 与 .nav-icon-btn::after 逐字相同，直接复用 navHoverHighlightSpecs，不重抄。
func titleBarBtnAfterSpecs() hoverHighlight { return navHoverHighlightSpecs() }

// titleBarBtnHighlightAnim 是 ::after 的 `transition: opacity 0.18s ease`
// （CSS ease = cubic-bezier(.25,.1,.25,1)）。此前原生版把高光当帧铺上/撤下，
// 鼠标进出标题栏小键时那层内高光是「啪」地硬切，原版是 0.18s 淡入淡出。
var titleBarBtnHighlightAnim = ui.Animation{
	Duration: 180 * time.Millisecond,
	Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1),
}

// titleBarBtnHighlightTarget 是 ::after 这一帧该达到的不透明度：
//
//	.app-title-bar button:hover::after { opacity: 1 }
//	.app-title-bar button:active::after { opacity: 0 }   ← 源里更靠后，按下且悬停时以 0 为准
//
// 其余状态（aria-pressed 的置顶、:focus-visible）都不改 ::after 的 opacity，
// 保持 0（置顶那层高光是直接阴影，见 titleBarBtnPinSpecs）。
func titleBarBtnHighlightTarget(pressed, hovered bool) float32 {
	if hovered && !pressed {
		return 1
	}
	return 0
}

// titleBarBtnHighlightFade 返回 ::after 这一帧的不透明度（带 0.18s 过渡）。
// 声明成 var 便于测试换桩（同 titleBarFade / titleBarBtnFade）。
var titleBarBtnHighlightFade = func(b ui.Element, target float32) float32 {
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	return animValue("tb-btn-hi", target, titleBarBtnHighlightAnim)
}

// titleBarBtnHighlightFadeLive 是 paint-only 版本：持久 *ui.Animated 交给
// style.Dynamic，::after 的 0.18s 淡入淡出只重绘不重建整窗。
var titleBarBtnHighlightFadeLive = func(b ui.Element, target float32) *ui.Animated {
	return app10().titleBarBtnHighlightFadeLive(b, target)
}

func (a *App) titleBarBtnHighlightFadeLive(b ui.Element, target float32) *ui.Animated {
	v := a.elPoseAnim(b, "tb-btn-hi", "", target, titleBarBtnHighlightAnim)
	if reduceMotion() {
		v.Jump(target)
	}
	return v
}

func titleBarBtnHighlightFadeUpdate(ap *App, b ui.Element, target float32) {
	ap.titleBarBtnHighlightFadeLive(b, target)
	titleBarBtnHighlightFadeLive(b, target)
}

func highlightAttr(h hoverHighlight) style.Attr {
	shadows := make([]style.BoxShadow, 0, len(h.Inset)+len(h.Outer))
	for _, s := range h.Inset {
		shadows = append(shadows, style.BoxShadow{X: s.X, Y: s.Y, Blur: s.Blur, Spread: s.Spread, Color: s.C, Inset: true})
	}
	for _, s := range h.Outer {
		shadows = append(shadows, style.BoxShadow{X: s.X, Y: s.Y, Blur: s.Blur, Spread: s.Spread, Color: s.C})
	}
	if len(shadows) == 0 {
		return style.Of()
	}
	return style.Shadow(shadows[0], shadows[1:]...)
}

// scaleHighlight 把一组阴影的 alpha 统一乘以 op，用来模拟 ::after 整层的
// `opacity`（mygo 没有伪元素层级的不透明度，只能落到每条阴影的 alpha 上）。
func scaleHighlight(h hoverHighlight, op float32) hoverHighlight {
	if op >= 1 {
		return h
	}
	out := hoverHighlight{
		Inset: make([]shadowSpec, len(h.Inset)),
		Outer: make([]shadowSpec, len(h.Outer)),
	}
	for i, s := range h.Inset {
		s.C = s.C.Alpha(op)
		out.Inset[i] = s
	}
	for i, s := range h.Outer {
		s.C = s.C.Alpha(op)
		out.Outer[i] = s
	}
	return out
}

// titleBarBtnHighlight 铺标题栏图标键 / 迷你窗窗口控制键这一帧的高光，分两层：
//
//	置顶且不在悬停/按下/聚焦   按钮上的单层内高光（当帧到位）
//	::after                    三条阴影，整层不透明度走 0.18s 过渡
//
// var 便于无头测试换成 no-op 做反证（同 navPressShadow）。
// titleBarSignals 给标题栏/迷你窗按钮挂静默 hover/press 信号。
func titleBarSignals(b ui.Element) (*ui.Signal[bool], *ui.Signal[bool]) {
	ap := app10()
	return ap.softHover(b, "titlebar-hover"), ap.softPressed(b, "titlebar-press")
}

// titleBarBtnLightLive 让标题栏按钮的左上/居中径向聚光随静默 hover/press 重绘。
func titleBarBtnLightLive(b ui.Element, hov, prs *ui.Signal[bool], radius float32) {
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		pressed, hovered := false, false
		if prs != nil {
			pressed = prs.Peek()
		}
		if hov != nil {
			hovered = hov.Peek()
		}
		l, ok := titleBarBtnLight(pressed, hovered)
		if !ok {
			return
		}
		bmp := l.bitmap()
		p.Clip(r, radius, func() { p.Image(bmp, r, ui.FillBox) })
	})
	ui.Effect(func() {
		if hov != nil {
			hov.Get()
		}
		if prs != nil {
			prs.Get()
		}
		b.Repaint()
	})
}

var titleBarBtnHighlight = func(b ui.Element, active, hovered bool) ui.Element {
	ap := app10()
	hov := ap.softHover(b, "titlebar-hover")
	prs := ap.softPressed(b, "titlebar-press")
	h := hov.Peek()
	if hovered {
		h = true
	}
	p := prs.Peek()
	target := titleBarBtnHighlightTarget(p, h)
	opAnim := titleBarBtnHighlightFadeLive(b, target)
	b.Style(style.Dynamic(func() style.Attr {
		h, p, focus := hov.Get(), prs.Get(), b.FocusVisible()
		if active && !h && !p && !focus {
			return highlightAttr(titleBarBtnPinSpecs())
		}
		op := opAnim.Get()
		if op <= 0 {
			return style.Of()
		}
		return highlightAttr(scaleHighlight(titleBarBtnAfterSpecs(), op))
	}))
	update := func(_, _ bool) {
		h, p := hov.Peek(), prs.Peek()
		titleBarBtnHighlightFadeUpdate(ap, b, titleBarBtnHighlightTarget(p, h))
	}
	ui.Watch(func() bool { return hov.Get() }, update)
	ui.Watch(func() bool { return prs.Get() }, update)
	ui.Watch(func() bool { return b.FocusVisible() }, update)
	return b
}

// tbIncognitoRestInk 是隐身键**开启**时其所在行（标题栏 actions 行）在静息态
// 该有的不透明度下限。
//
// 背景：原版 `.app-title-bar > *` 静息只到 .32、唤出才到 .82（见 titleBarReveal），
// 原生版一字不差照做。但这一行现在**只装常驻隐身键**（迷你入口已删除），于是
// `.32` 唯一的可见后果就是把「隐身开着」的状态压得几乎融进标题栏——无头实测
// 键内最暗像素亮度和：关闭态 592/720、开启态 560/720（只差 32），键内仅 5.6%
// 的像素在两态间可辨。用户明确要求这颗键的状态「一眼可见」，.32 达不到。
//
// 取舍：只对**开启**态加下限（关闭态照旧 .32/退到背景里是多少就是多少），
// 行本身仍走 titleBarFade 的 0.24s 过渡（动效不变，只是静息目标从 .32 抬到
// tbIncognitoRestInk）；唤出态是 .82，本来就高于这个下限，不受影响。
const tbIncognitoRestInk = float32(0.62)

// glassBlurSigma 是 `--glass-blur: blur(20px) saturate(1.45)`（globals.css:959）
// 里的 20，交给 glass.Blur.Radius（它的文档说明这就是 CSS blur() 的那个值，
// 即高斯标准差）。框架的玻璃材质没有 saturate 这一项，其余按原版照抄。
const glassBlurSigma float32 = 20

// paintGlassPanelFill 把 `--glass-bg`（白 .24）铺在面板边框的内缘。
//
// 用在「原版 background 是 --glass-bg、backdrop-filter 是 --glass-blur」的面板
// （toast / 设置下拉 / 合作 UP 主下拉）：它们的材质是 glass.Blur（只模糊、不
// 染色），底色必须自己补 —— 用 glass.Glass{}（Regular）会让面板比原版白一档
// （实测 +21 灰阶，原版白 .24 只值 +6）。inset 1px 是为了不盖住面板自己的
// `1px var(--glass-border)`：Draw 在 background/border 之后跑。
func paintGlassPanelFill(p *ui.Painter, r ui.Rect, radius float32, c style.Color) {
	if c.A == 0 {
		return
	}
	p.Fill(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}, c, max(radius-1, 0))
}

// titleBarReveal 是标题栏的 hover-to-reveal 两态（原版 .app-title-bar 的
// `:hover` / `:focus-within`），返回四层的不透明度：
//
//	child  直接子元素（`.app-title-bar > *`）        常态 .32  → 唤出 .82
//	brand  `.title-bar-brand`                        常态 .70  → 唤出 1
//	edge   `.app-title-bar::before` 顶沿投影         常态 .52  → 唤出 .78
//	wash   `.app-title-bar::after` 白玻璃渐隐        常态 0    → 唤出 1
//
// 原版把标题栏做成「静息时退到背景里、鼠标进来才浮现」：不碰它的时候整条只剩
// 三成不透明度（品牌七成），鼠标落上去、或里面的控件拿到焦点，才亮起并浮出一层
// 白玻璃与顶沿投影。
func titleBarReveal(active bool) (child, brand, edge, wash float32) {
	if active {
		return 0.82, 1, 0.78, 1
	}
	return 0.32, 0.7, 0.52, 0
}

// titleBarRevealAnim 是 hover-to-reveal 的过渡参数：原版 `.app-title-bar::after`
// 与 `.app-title-bar > *`（含品牌）都是 `transition: opacity 0.24s ease`，
// 240ms + CSS 默认缓动曲线。此前原生版把四层的不透明度当帧直接铺上/撤下，
// 鼠标进出标题栏是「啪」地硬切，原版是 0.24s 淡入淡出。
var titleBarRevealAnim = ui.Animation{
	Duration: 240 * time.Millisecond,
	Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1),
}

// titleBarFade 返回标题栏某一层这一帧该用的不透明度（带 0.24s 过渡）。
// 声明成 var 便于测试换桩，统计四层是否都真的走了过渡。
var titleBarFade = func(el ui.Element, key string, target float32) float32 {
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	return animValue(key, target, titleBarRevealAnim)
}

// titleBarFadeLive 是 titleBarFade 的 paint-only 版本：返回持久 *ui.Animated
// 交给 ui.LiveOpacity，0.24s 显隐过渡只重绘不重建整窗。
var titleBarFadeLive = func(el ui.Element, key string, target float32) *ui.Animated {
	v := app10().elPoseAnim(el, "tbfade:"+key, "", target, titleBarRevealAnim)
	if reduceMotion() {
		v.Jump(target)
	}
	return v
}

// titleBarFadeUpdate 更新已建立层的持久动画目标（Watch 内用捕获的 app，
// 避免事件回调里 app10() 落到窗口回退 App）；同时经 var 钩子便于测试记录目标。
func titleBarFadeUpdate(ap *App, el ui.Element, key string, target float32) {
	ap.titleBarFadeLive(el, key, target)
	titleBarFadeLive(el, key, target)
}

func (a *App) titleBarFadeLive(el ui.Element, key string, target float32) *ui.Animated {
	v := a.elPoseAnim(el, "tbfade:"+key, "", target, titleBarRevealAnim)
	if reduceMotion() {
		v.Jump(target)
	}
	return v
}

// titleBarBtnFade 把标题栏 / 迷你窗小键的底色、图标色与不透明度交给框架过渡：
//
//	.app-title-bar button, .mini-window-controls button {
//	    transition: color 0.18s ease, background-color 0.18s ease,
//	                opacity 0.16s ease, transform 0.16s ease;
//	}
//
// 与 nav 小键同一组时长（navIconBgAnim / navIconFadeAnim）。reduce 为真时当帧
// 到位——原版那条 `transition: none` 只写在 `.mini-window-controls button` 上
// （迷你窗里的两个键），标题栏里的「设置」「切换到迷你模式」仍走过渡。
// 声明成 var 便于测试换桩，统计「哪几处把 reduce 传成了真」。
var titleBarBtnFade = func(b ui.Element, bg, ink style.Color, opacity float32, reduce bool) (style.Color, style.Color, float32) {
	if reduce {
		return bg, ink, opacity
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	// 通道按元素分开：标题栏/迷你窗里这些键共用一套通道会互相顶掉（置顶键的
	// 蓝色图标会被旁边一颗键的常态墨色盖回去）。
	return app10().elAnimColor(b, "tb-btn-bg", "", bg, navIconBgAnim),
		app10().elAnimColor(b, "tb-btn-ink", "", ink, navIconBgAnim),
		app10().elAnimValue(b, "tb-btn-fade", "", opacity, navIconFadeAnim)
}

// titleBarBtnFadeLive 是 paint-only 版本：底色/墨色返回 func() style.Color，
// 不透明度返回持久 *ui.Animated，交给 style 属性后过渡只重绘。
var titleBarBtnFadeLive = func(b ui.Element, bg, ink style.Color, opacity float32, reduce bool) (func() style.Color, func() style.Color, *ui.Animated) {
	return app10().titleBarBtnFadeLive(b, bg, ink, opacity, reduce)
}

func (a *App) titleBarBtnFadeLive(b ui.Element, bg, ink style.Color, opacity float32, reduce bool) (func() style.Color, func() style.Color, *ui.Animated) {
	bgA := a.elAnimColorLive(b, "tb-btn-bg", "", bg, navIconBgAnim)
	inkA := a.elAnimColorLive(b, "tb-btn-ink", "", ink, navIconBgAnim)
	opA := a.elPoseAnim(b, "tb-btn-fade", "", opacity, navIconFadeAnim)
	if reduce {
		bgA.Jump(bg)
		inkA.Jump(ink)
		opA.Jump(opacity)
	}
	return func() style.Color { return bgA.Get() }, func() style.Color { return inkA.Get() }, opA
}

func titleBarBtnFadeUpdate(ap *App, b ui.Element, bg, ink style.Color, opacity float32, reduce bool) {
	bgA := ap.elAnimColorLive(b, "tb-btn-bg", "", bg, navIconBgAnim)
	inkA := ap.elAnimColorLive(b, "tb-btn-ink", "", ink, navIconBgAnim)
	opA := ap.elPoseAnim(b, "tb-btn-fade", "", opacity, navIconFadeAnim)
	if reduce {
		bgA.Jump(bg)
		inkA.Jump(ink)
		opA.Jump(opacity)
	}
}

// gradStop 是一条多停靠点线性渐变的停靠点（位置 0..1 + 颜色）。原版 CSS 里这类
// 渐变有 4~9 个停靠点；v0.5.5 起 `ui.LinearGradient.Stops` 原生支持（一条渐变
// 最多 32 个停靠点），所以**直接用真停靠点**：转成 `[]ui.GradientStop` 即可，
// 与 CSS 的 `linear-gradient(Adeg, c1 p1%, …)` 逐值等价。
//
// 不要退回「按 n 条等高盒子拼」的旧写法（`gradBands`）：那等于把渐变线当成水平的、
// 逐带重新投影，斜向（135°）渐变的误差实测最坏 **38 灰阶**（见 loginsheen_test.go
// 的 TestLoginSheenMatchesCSS）。`gradBands` 已挪进 `gradbands_test.go`（只剩反证
// 在用），生产代码只留 `gradStops` 与 `gradAt`（按列采样的调用点仍用后者）。
type gradStop struct {
	At float32
	C  style.Color
}

// gradStops 把 []gradStop 转成框架的多停靠点渐变停靠点（CSS 的 `c p%`）。
func gradStops(stops []gradStop) []ui.GradientStop {
	out := make([]ui.GradientStop, len(stops))
	for i, s := range stops {
		out[i] = ui.GradientStop{Color: s.C, At: s.At}
	}
	return out
}

// gradAt 在停靠点之间线性插值采样，与 CSS 的多停靠点线性渐变一致。
func gradAt(stops []gradStop, t float32) style.Color {
	if len(stops) == 0 {
		return style.Transparent
	}
	if t <= stops[0].At {
		return stops[0].C
	}
	last := stops[len(stops)-1]
	if t >= last.At {
		return last.C
	}
	for i := 1; i < len(stops); i++ {
		if t <= stops[i].At {
			a, b := stops[i-1], stops[i]
			if span := b.At - a.At; span > 0 {
				return a.C.Mix(b.C, (t-a.At)/span)
			}
			return b.C
		}
	}
	return last.C
}

// 原版 .app-title-bar::before / ::after 的多停靠点渐变（globals.css）。两层都
// 比标题栏本身高（170% / 140%），往下淡出到全透明；整层的 opacity 由
// titleBarReveal 给。
var (
	titleBarEdgeStops = []gradStop{
		{0, style.Hex("#0f172a").Alpha(0.10)},
		{0.42, style.Hex("#0f172a").Alpha(0.045)},
		{0.72, style.Hex("#0f172a").Alpha(0.012)},
		{1, style.Hex("#0f172a").Alpha(0)},
	}
	titleBarWashStops = []gradStop{
		{0, style.Hex("#ffffff").Alpha(0.35)},
		{0.30, style.Hex("#ffffff").Alpha(0.22)},
		{0.60, style.Hex("#ffffff").Alpha(0.10)},
		{0.85, style.Hex("#ffffff").Alpha(0.02)},
		{1, style.Hex("#ffffff").Alpha(0)},
	}
)

// pressScale 是 .app-title-bar-btn / #switch-window-mode 的按压手感：只有按下
// 缩到 0.94，悬停不上浮（与 .nav-icon-btn 的 pressPose 不同，后者悬停会上浮 1px）。
func pressScale(b ui.Element) {
	b.Style(
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}, Pose: true}),
		style.Pressed(style.Pose(style.Transform{Scale: 0.94})),
	)
}

// pressPose 给按钮加上原版那套按压手感（.nav-icon-btn / .top-tool-btn）：
// 悬停上浮 1px、按下缩到 0.94。用 AnimatePose —— 只重绘不重建视图，
// 比在视图里算值便宜得多，所以这类微动效可以铺开用。
func pressPose(b ui.Element) {
	pressPoseScale(b, 0.94)
}

// pressPoseScale 同 pressPose，但按下缩放可指定。原版各按钮的 :active 缩放
// 并不统一（.nav-icon-btn / .nav-stat-btn 是 .94，.top-tool-btn /
// .search-submit-btn 是 .92）。
func pressPoseScale(b ui.Element, scale float32) {
	// 悬停上浮、按下缩放的位移手感交给引擎状态与 Pose 过渡：不再 elHovered /
	// elPressed 请岛重建（Pressed 排在 Hover 后，用完整 Pose 覆盖掉上浮）。
	b.Style(
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}, Pose: true}),
		style.Hover(style.Y(-1)),
		style.Pressed(style.Pose(style.Transform{Scale: scale})),
	)
}

// navIconAnim 是 `.nav-icon-btn` 的**自身过渡参数**：
//
//	transition: background-color 0.18s ease, transform 0.16s ease, opacity 0.16s ease
//
// 位移这一路是 160ms、CSS 默认缓动曲线 cubic-bezier(.25,.1,.25,1)。声明成
// var 便于测试逐值钉住（与 pressPose 的 120ms/EaseOut 不同 —— 那是别的按钮族）。
var navIconAnim = ui.Animation{
	Duration: 160 * time.Millisecond,
	Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1),
}

// navIconBgAnim / navIconFadeAnim 是 `.nav-icon-btn` 另外两条过渡：底色 180ms、
// 不透明度 160ms，都是 CSS 默认缓动。此前原生版底色与不透明度都是瞬时切换
// （悬停时底色「啪」地跳出来），这里按原版补上。
var (
	navIconBgAnim = ui.Animation{
		Duration: 180 * time.Millisecond,
		Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1),
	}
	navIconFadeAnim = ui.Animation{
		Duration: 160 * time.Millisecond,
		Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1),
	}
)

// navIconBgColor 返回按钮这一帧该铺的底色（带 `background-color 0.18s ease`
// 过渡）。拆成纯函数便于测试：AnimateColor 在目标变化的那一帧返回**上一帧的
// 颜色**（曲线 t=0），而直接铺目标色会瞬时跳变。
func navIconBgColor(b ui.Element, target style.Color) style.Color {
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	// 通道按元素分开：一排 .nav-icon-btn 共用一个底色通道时，最后构建的
	// 那颗键会把别的键的底色一起顶掉（按下态永远显示不出来）。
	return app10().elAnimColor(b, "nav-icon-bg", "", target, navIconBgAnim)
}

// navIconBgTo 把 `.nav-icon-btn` 的底色过渡落到按钮上。target 是本帧该走的
// 底色（常/悬停/按下由调用方用 pressFeedback 算好）。声明成 var 便于测试换成
// 「直接铺色」的桩做反证。
var navIconBgTo = func(b ui.Element, target style.Color) ui.Element {
	v := app10().navIconBgLive(b, target)
	return b.Style(style.Background(func() style.Color { return v.Get() }))
}

func (a *App) navIconBgLive(b ui.Element, target style.Color) *ui.AnimatedColor {
	v := a.elAnimColorLive(b, "nav-icon-bg", "", target, navIconBgAnim)
	if reduceMotion() {
		v.Jump(target)
	}
	return v
}

func navIconBgUpdate(ap *App, b ui.Element, target style.Color) {
	ap.navIconBgLive(b, target)
}

// navIconFadeValue 返回按钮这一帧该用的不透明度（带 `opacity 0.16s ease`
// 过渡），与底色同理拆出纯函数便于测试。
func navIconFadeValue(b ui.Element, target float32) float32 {
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	return app10().elAnimValue(b, "nav-icon-opacity", "", target, navIconFadeAnim)
}

// navIconFade 是 `.nav-icon-btn` 的不透明度过渡：目标由常态度与是否禁用决定
// （禁用的 .34 是原版绝对值，`DimDisabled(false)` 已关掉框架的减半，见 disabled.go）。
// 必须在 `disableNav` 之后调用，末次写入生效。
var navIconFade = func(b ui.Element, off bool, rest float32) ui.Element {
	target := navIconOpacityTarget(off, rest)
	v := app10().navIconFadeLive(b, target)
	return b.Style(ui.LiveOpacity(v))
}

func (a *App) navIconFadeLive(b ui.Element, target float32) *ui.Animated {
	v := a.elPoseAnim(b, "nav-icon-opacity", "", target, navIconFadeAnim)
	if reduceMotion() {
		v.Jump(target)
	}
	return v
}

func navIconFadeUpdate(ap *App, b ui.Element, off bool, rest float32) {
	ap.navIconFadeLive(b, navIconOpacityTarget(off, rest))
}

// navIconSignals 给 .nav-icon-btn 族挂静默 hover/press 信号（与 navIconPose 共用
// 同一对 key，同一元素上得到同一信号）。
func navIconSignals(b ui.Element) (*ui.Signal[bool], *ui.Signal[bool]) {
	ap := app10()
	return ap.softHover(b, "nav-icon-hover"), ap.softPressed(b, "nav-icon-press")
}

// navIconPoseFor 是 `.nav-icon-btn` 三态位移的**纯函数**（原版 globals.css）：
//
//	.nav-icon-btn:hover          transform: translateY(-1px)
//	.nav-icon-btn:active         transform: scale(.94)
//	.nav-icon-btn:disabled:hover transform: none
//
// 按下优先：原版 `:active` 规则源序在 `:hover` 之后，transform 被整条替换，
// 所以按下**只有缩放、没有上浮**。禁用态的「不上浮」不在这里判 —— mygo 的
// Hovered/Pressed 对禁用元素本就返回 false（等价 `:disabled:hover`），只要
// 调用方在 Disabled 之后（或同帧稍后）调用即可。
func navIconPoseFor(pressed, hovered bool) style.Transform {
	switch {
	case pressed:
		return style.Transform{Scale: 0.94}
	case hovered:
		return style.Transform{Y: -1}
	}
	return style.Transform{}
}

// navIconPose 给三族 `.nav-icon-btn` 补上原版的位移手感（此前原生版只画了
// 底色/透明度，位移一直没画）。声明成 var 便于测试换成 no-op 做反证。
var navIconPose = func(b ui.Element) {
	ap := app10()
	hov := ap.softHover(b, "nav-icon-hover")
	prs := ap.softPressed(b, "nav-icon-press")
	scaleY := func(pressed, hovered bool) (float32, float32) {
		t := navIconPoseFor(pressed, hovered)
		if t.Scale == 0 {
			t.Scale = 1
		}
		return t.Scale, t.Y
	}
	scT, yT := scaleY(prs.Peek(), hov.Peek())
	sc := ap.elPoseAnim(b, "theme.go:1072", "|scale", scT, navIconAnim)
	yy := ap.elPoseAnim(b, "theme.go:1072", "|y", yT, navIconAnim)
	if reduceMotion() {
		sc.Jump(scT)
		yy.Jump(yT)
	}
	b.Style(style.Dynamic(func() style.Attr {
		v, y := sc.Get(), yy.Get()
		if v == 1 && y == 0 {
			return style.Of()
		}
		return style.Pose(style.Transform{Scale: v, Y: y})
	}))
	update := func(_, _ bool) {
		st, yt := scaleY(prs.Peek(), hov.Peek())
		ap.elPoseAnim(b, "theme.go:1072", "|scale", st, navIconAnim)
		ap.elPoseAnim(b, "theme.go:1072", "|y", yt, navIconAnim)
		if reduceMotion() {
			ap.elPoseAnim(b, "theme.go:1072", "|scale", st, navIconAnim).Jump(st)
			ap.elPoseAnim(b, "theme.go:1072", "|y", yt, navIconAnim).Jump(yt)
		}
	}
	ui.Watch(func() bool { return hov.Get() }, update)
	ui.Watch(func() bool { return prs.Get() }, update)
}
