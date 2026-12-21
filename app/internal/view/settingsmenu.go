package view

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------------------------------------------------------------- 设置菜单
//
// 面板材质 = 玻璃 + `--glass-sheen-static` 洗光（见 settingsMenu 的 Draw），
// 与条目自己的三态底色一起构成原版 #settings-menu 的那块液态玻璃。

// 设置菜单是非 macOS 标题栏里「设置」按钮的下拉（原版 titleBar.tsx 的
// #settings-menu）。原版是一块**手写的液态玻璃面板**，不是系统菜单：
//
//	定位   fixed，top = 设置键 rect.bottom + 4、left = 设置键 rect.left（左对齐）
//	盒子   min-w 120、圆角 8（rounded-lg）、上下内边距 4（py-1）、
//	       1px 玻璃边 + --glass-bg 底 + --glass-sheen-static + blur(20)，
//	       box-shadow = --glass-specular + 0 18px 44px rgba(15,23,42,.1)
//	条目   四个整宽按钮（关于应用 / 快捷键 / 检查更新 / 退出应用，**无分隔线**）：
//	       px-4 py-2（16/8）、text-sm（14）、色 #334155；
//	       悬停 --glass-bg-hover（白 .38）+ inset 0 1px 1px --glass-highlight；
//	       按下 scale(.97) + --glass-bg-active（白 .16）
//
// 原生版此前用的是框架 Element.Menu —— 那是**系统原生弹出菜单**（GTK / Windows
// 的平台菜单），既没有这块玻璃面板的底/描边/投影，条目是系统观感，还多画了一条
// 原版没有的分隔线（退出应用前）。本轮换成照原版手搓的 PopoverBase 面板：
// 面板由框架放进 Overlay（画在最上层），并自带「点外部关 / Esc 关 / 焦点归还」。
const (
	settingsMenuMinW   = 268 // 设置菜单含开关行与弹幕档位按钮后的宽度（原版 120 只够纯文字条目）
	settingsMenuPadY   = 4   // py-1
	settingsMenuRadius = 8   // rounded-lg
	settingsMenuGap    = 4   // 面板距设置键 4px（原版 menuPos.top = rect.bottom + 4）
	settingsItemH      = 36  // py-2 + text-sm 行高
	// settingsMenuHairlineH 是动作条目与开关之间的淡线（1px + 上下 4 的边距）。
	settingsMenuHairlineH = 9
	settingsItemPadX      = 16 // px-4
)

// settingsMenuMaxH 是面板这一帧的高度上限：窗口高减去「标题栏 + 设置键 4px
// 间距 + 上下各 4px 边距」。
//
// 为什么要自己封顶（mygo v0.10.0 #1958 之后仍然要）：
//
//	v0.10.0 起 PopoverBase 的面板**永远不高过窗口剩下的空间**（attachTo 里
//	`h = min(h, roomAlong(...))` 对每个 AttachTo 元素生效，不再只对滚动容器）。
//	那条改动的本意是「放不下就在内部滚」，但**前提是面板自己是个滚动容器**：
//	框架只是把外框裁到窗口里，内容不会跟着滚。设置菜单此前是一个普通 Column
//	—— 实测 800×300 的窗口里面板被裁到 260，最末两项（顺着听）高度为 0，
//	既看不见也点不到，滚轮怎么滚都不动。
//
// 所以面板自己算高度、自己滚：这里给出上限，内容包进 ui.Scroll().Shrink(1)。
// 窗口够高时面板仍是自然高度（上限不生效），几何与原版一致。
func settingsMenuMaxH(windowH float32) float32 {
	top := settingsMenuAnchorBottom + settingsMenuGap + settingsMenuPadY
	return maxFloat32(windowH-top-settingsMenuPadY, settingsItemH)
}

// settingsMenuAnchorBottom 是设置键下缘的估计高度：标题栏内边距 4 + 键高 28
// （原版 .app-title-bar-btn 的 28×28）。面板最多只能到窗口底，从这里开始算。
const settingsMenuAnchorBottom float32 = 32

// settingsItemInk 是菜单条目的文案色（原版 #settings-menu button 的 #334155）。
var settingsItemInk = s.Hex("#334155")

// settingsItems 是设置菜单的条目，顺序与原版一一对应（原版没有分隔线）。
func settingsItems() []string {
	return []string{"关于应用", "快捷键", "检查更新", "退出应用"}
}

// settingsItemPaint 是 #settings-menu button 的三态取值：
//
//	常态  background transparent、无内高光、scale 1
//	悬停  background --glass-bg-hover（白 .38）+ inset 0 1px 1px --glass-highlight
//	按下  background --glass-bg-active（白 .16）+ scale .97
//	      （内高光仍在：原版 :active 只覆盖 background，不重置 :hover 的 box-shadow）
func settingsItemPaint(t Theme, hovered, pressed bool) (bg s.Color, inset bool, scale float32) {
	scale = 1
	switch {
	case pressed:
		bg, inset, scale = t.GlassActive, true, 0.97
	case hovered:
		bg, inset = t.GlassHover, true
	default:
		bg = s.Transparent
	}
	return bg, inset, scale
}

// settingsMenu 是设置键的下拉面板。用 PopoverBase：框架负责开合、点外部关、
// Esc 关与焦点归还，面板本身由这里照原版上材质。
func (a *App) settingsMenu(anchor ui.Element) {
	c := ui.Current()
	t := a.Theme
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	winH := c.Size().Get().Height
	sb := app10().boolBridge("settings-menu", &a.ShowSettings)
	ui.PopoverBase(anchor, sb.sync(&a.ShowSettings), func(panel ui.Element) {
		// 原版 #settings-menu：min-w 120、圆角 8、py-1、玻璃底 + 白边 + 两层投影。
		// 材质用框架玻璃（与原版同一种液态玻璃，自带边缘聚光），外投影按原版
		// 的 --glass-specular + 0 18px 44px 补上。
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MaxHeight is an attribute now: put s.MaxHeight(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
		// 上缘的间距改由 Placement.Offset 给（面板的 Margin 在 1.0 的弹层布局里
		// 不参与定位）。
		panel.Style(s.MinWidth(settingsMenuMinW), s.MaxHeight(settingsMenuMaxH(winH)), s.Padding(settingsMenuPadY, 0), s.Radius(settingsMenuRadius)).
			// 材质：原版 #settings-menu 是 `background-color: var(--glass-bg)`
			// （白 .24）+ `backdrop-filter: var(--liquid-blur)`（blur 20px）。
			// 用 glass.Blur（只模糊）+ 自铺白 .24 才对得上；此前用 Regular
			// 玻璃（glass.Glass{}）会把面板提亮 —— 实测面板右中比背景亮 +20.9
			// 灰阶，原版白 .24 只值 +6，整块比原版白一档。
			Material(blurLayer(glass.Blur{Radius: glassBlurSigma})).Style(s.BorderWidth(1), s.BorderColor(t.GlassBorder)).
			// 原版 `#settings-menu { background-image: var(--glass-sheen-static)
			// !important }`（globals.css:1928）：在玻璃底之上、条目之下再铺一层
			// 「左上径向热点 + 170° 斜向洗光」。此前只画了玻璃材质，面板顶左比
			// 原版平一档（同为玻璃浮层的抽屉 tab / 搜索框 / 播放栏都已铺这条洗光，
			// 只有设置菜单与合作 UP 主下拉漏着）。
			Draw(func(p *ui.Painter, r ui.Rect) {
				paintGlassPanelFill(p, r, settingsMenuRadius, t.surface(t.Glass, "#18263a", 0.94))
				paintBakedSheen(p, r, settingsMenuRadius, t.glassSheen())
			}).Style(s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: a.Theme.Highlight, Inset: true}), s.Shadow(s.BoxShadow{X: 0, Y: -1, Blur: 1, Spread: 0, Color: s.Hex("#0f172a").Alpha(0.06), Inset: true}), s.Shadow(s.BoxShadow{X: 0, Y: 18, Blur: 44, Spread: 0, Color: s.Hex("#0f172a").Alpha(0.10)}))
		panel.OnScroll(func(ev ui.ScrollEvent) bool {
			if ev.DY != 0 {
				off := a.settingsMenuOff + ev.DY
				viewH := settingsMenuMaxH(winH) - 2*settingsMenuPadY
				vh := a.settingsMenuViewH
				if vh <= 0 {
					vh = viewH
				}
				max := a.settingsMenuContentH - vh
				if off > max {
					off = max
				}
				if off < 0 {
					off = 0
				}
				a.settingsMenuOff = off
			}
			return true
		})
		panel.Children(func() {
			// 内容包进 ui.Scroll().Shrink(1)：面板被窗口高夹住时（矮窗），
			// 剩下的部分在内部滚动，而不是被裁掉（v0.10.0 #1958 只夹外框，
			// 不替你滚 —— 见 settingsMenuMaxH 的说明）。窗口够高时滚动区
			// 就是自然高度，滚动条不出现，几何与原版一致。
			// 滚动区自己也要封顶：面板只是 MaxHeight 的 Column，子元素按自然
			// 高度布局，内容超出时不会自动缩进滚动区（矮窗下滚不动）。
			// 稳定 Key：滚轮的滑动（glide）在每帧重建后靠它认回同一个滚动容器。
			// 内滚由 app 自己做：1.0 的滚轮 glide 在帧首（布局之前）对上一帧
			// 的容器滚动，重建后的容器还没布局、滚动被钳成 0，状态永远停在 0。
			// 这里用一个裁切盒 + 内容偏移：滚轮事件先到 OnScroll（引擎让处理器
			// 先取），偏移写进 App，下一帧按它摆内容。
			viewH := settingsMenuMaxH(winH) - 2*settingsMenuPadY
			ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MaxHeight(viewH), s.Overflow(s.Clip)).Draw(func(p *ui.Painter, r ui.Rect) {
				a.settingsMenuViewH = r.H
			}).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Y(-a.settingsMenuOff)).Draw(func(p *ui.Painter, r ui.Rect) {
					a.settingsMenuContentH = r.H
				}).Children(func() {
					settingsMenuBody(a)
				})
			})
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: settingsMenuGap})
}

// settingsMenuBody 是设置菜单的滚动内容：原版四个动作条目，接一条淡线，
// 再接本 fork 的四颗开关（开关行不关闭菜单，方便连续调整）。
func settingsMenuBody(a *App) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		// 动作条目保持原版顺序。
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, label := range settingsItems() {
			label := label
			item := ui.ButtonBase().Key("settings-"+label).
				Style(s.Width(s.Fill), s.Height(settingsItemH), s.Padding(0, settingsItemPadX), s.Justify(s.Start), s.Radius(0)).Label(label)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
			bg, inset, scale := settingsItemPaint(a.Theme, elHovered(item, "settingsmenu.go:157"), elPressed(item, "settingsmenu.go:157"))
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			item.Style(s.Background(bg))
			if inset {
				// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
				item.Style(s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: a.Theme.Highlight, Inset: true}))
			}
			// 按下缩到 .97（原版 #settings-menu button:active scale(.97)）。
			p := s.Transform{}
			if scale != 1 {
				p.Scale = scale
			}
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			animatePose(item, "settingsmenu.go:170", p, ui.Animation{Duration: 100 * time.Millisecond, Ease: ui.EaseOut})
			item.Children(func() {
				// TODO(mygo 1.0): .TextColor(a.Theme.text(settingsItemInk)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(label).Style(s.FontSize(14), s.TextColor(a.Theme.text(settingsItemInk)))
			})
			// TODO(mygo 1.0): this handler changes a.ShowSettings, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			item.OnClick(func() {
				a.ShowSettings = false
				a.chooseSettingsItem(label)
			})
		}
		// TODO(mygo 1.0): .Background(s.Hex("#64748b").Alpha(0.16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Margin(4, 0), s.NoShrink(true), s.Background(s.Hex("#64748b").Alpha(0.16)))
		a.settingsToggle("桌面字幕", a.LyricsEnabled, func() {
			if a.Act.ToggleDesktopLyrics != nil {
				a.Act.ToggleDesktopLyrics()
			}
		})
		// 鼠标穿透：字幕窗盖住下面窗口的鼠标手势时用得上。入口只放在
		// 主窗（穿透后字幕窗只剩设置键可点）。三平台统一走 mygo 的
		// Window.SetInputRegion：窗口只在设置键那一块收点击，其余部分
		// 让给下面的窗口（见 app/lyrics_clickthrough.go）。
		a.settingsToggle("字幕鼠标穿透", a.LyricsClickThrough, func() {
			if a.Act.ToggleLyricsClickThrough != nil {
				a.Act.ToggleLyricsClickThrough()
			}
		})
		a.settingsToggle("弹幕热力", a.HeatOn, func() {
			if a.Act.ToggleHeat != nil {
				a.Act.ToggleHeat()
			}
		})
		// 一句话说明播放栏里的两种图形：底部面积是弹幕密度，进度条
		// 上的短竖线是章节分界，不是第二组热力数据。
		// TODO(mygo 1.0): .TextColor(a.Theme.text(settingsItemInk.Alpha(0.65))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("面积=弹幕密度；短竖线=章节分界").
			Style(s.FontSize(11), s.TextColor(a.Theme.text(settingsItemInk.Alpha(0.65))), s.Padding(0, settingsItemPadX), s.Margin(0, 0, 6, 0))
		// 原生视频播放：视频窗顶栏齿轮里的同名开关是正常路径的入口；这里
		// 再放一颗，是因为原生起播失败、用户选了「切换到 WebView 播放」后
		// 视频窗变成 WebView 页面，没有齿轮面板可以切回原生（用户 2026-12 报）。
		a.settingsToggle("原生视频播放", a.NativeVideo, func() {
			if a.Act.ToggleNativeVideo != nil {
				a.Act.ToggleNativeVideo()
			}
		})
		a.settingsToggle("顺着听", a.RadioOn, func() {
			if a.Act.ToggleRadio != nil {
				a.Act.ToggleRadio()
			}
		})
		// 低内存模式：下次启动改走 CPU 光栅化（省 ~45MB Metal 工作集，帧
		// 时间变差）。渲染后端在首帧前选定，切换后由上层弹重启确认。
		a.settingsToggle("低内存模式", a.LowMemory, func() {
			if a.Act.ToggleLowMemory != nil {
				a.Act.ToggleLowMemory()
			}
		})
		// 弹幕 5 项**不在**这里：它们跟着画面走 —— 视频窗顶栏的齿轮键弹出
		// 内置设置面板（videosettings.go）。主窗菜单只管主窗自己的东西
		// （桌面字幕 / 穿透 / 弹幕热力 / 原生视频播放 / 顺着听 / 低内存模式）；
		// 原生开关留在这里是 WebView 回退后切回原生的兜底入口，macOS 原生菜单同源。
	})
}

// incognitoToggle 是标题栏右侧的常驻「隐身模式」开关（用户 2026-10-17 报告）。
//
// 背景：隐身模式影响 **所有**列表/播放的云端进度读写，此前只在历史抽屉表头
// （原版 `.history-incognito-switch`）和设置下拉底部各有一个入口。用户原话：
// 「隐身模式放设置菜单中太蠢了，一般用户怎么会去点他」，明确要求入口**常驻
// 可见、一次点击可达、状态一眼可见**，不得藏进任何二级菜单。
//
// 选位：标题栏右侧动作区（`actions` 行）。它是全平台、全窗宽都每帧无条件建出的
// 一行（品牌行在 ≤600px 会被隐藏，设置下拉要展开才看得到），且紧邻原生窗口
// 控件，位置固定、一眼可见、一下即点，不用先展开任何菜单。
//
// 形态：复用标题栏小键（`.app-title-bar-btn`）的 30×30 / 圆角 6 / 悬停玻璃底 +
// 聚光 + 三条土阴影 + 按压 scale(.94)，与最小化/关闭键同一套观感；图标换成
// mask（开启）与 eye-off 轮廓（关闭），墨色开启时转主题青（`incognitoInk`），
// 与历史抽屉那颗开关**同一事实源**，状态一眼可辨。
//
// 无障碍：`role="switch"` + `aria-checked`（mygo 的 RoleSwitch + Checked），
// 与另两个入口同语义；tooltip 用 `incognitoTip`（随开关态切换）。
func (a *App) incognitoToggle() {
	t := a.Theme
	b := ui.ButtonBase().Key("tb-incognito").Style(s.Width(30), s.Height(30), s.Radius(RadiusSmall), s.Align(s.Center), s.Justify(s.Center)).Label("隐身模式").Tooltip(incognitoTip(a.Incognito)).
		Role(ui.RoleSwitch).Checked(a.Incognito)
	// 与标题栏小键同一套三态底色/墨色/不透明度（titleBarButtonStyle）。
	//
	// 用户 2026-10-18 晚间 ②：「激活态底色突兀」。此前把 a.Incognito 传给
	// titleBarButtonStyle 的 active 参数，开启后常态就常驻一块 GlassHover 玻璃底；
	// 这里 active 固定 false —— 底色只由 hover / pressed 决定（与相邻的迷你窗键
	// 完全一致），开启状态只改图标墨色（incognitoInk(true)）与图标 filled。
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	bg, ink, opacity, _ := titleBarButtonStyle(t, false, elHovered(b, "settingsmenu.go:249"), elPressed(b, "settingsmenu.go:249"), false)
	// 隐身开启时用主题青（incognitoInk）取代标题栏通用的 --studio-blue，
	// 与历史抽屉/设置菜单两颗开关的墨色一致（同一事实源）。
	if a.Incognito {
		ink = incognitoInk(true)
	}
	bgFn, inkFn, opAnim := titleBarBtnFadeLive(b, bg, ink, opacity, reduceMotion())
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	b.Style(s.Background(bgFn), ui.LiveOpacity(opAnim))
	// 三条土阴影（::after）与悬停聚光（::before）同标题栏小键；active 同样传
	// false，避免开启态常驻一层高光（只保留悬停时的聚光）。
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	titleBarBtnHighlight(b, false, elHovered(b, "settingsmenu.go:262"))
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if l, ok := titleBarBtnLight(elPressed(b, "settingsmenu.go:265"), elHovered(b, "settingsmenu.go:265")); ok {
		l.draw(b, RadiusSmall)
	}
	pressScale(b)
	focusOutline(b, RadiusSmall, focusGlow)
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(a.Theme.text(ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(pick(a.Incognito, iconMaskFilled, iconMask)).Style(s.Width(16), s.Height(16), s.TextColor(func() s.Color { return a.Theme.text(inkFn()) }))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	b.OnClick(func() {

		if a.Act.ToggleIncognito != nil {
			a.Act.ToggleIncognito()

		}

	})
}

// settingsToggle 是设置菜单里的开关行：左侧标签，右侧和隐身开关同款的小轨道。
// 点击整行切换，菜单保持展开，方便连续调三个播放偏好。
func (a *App) settingsToggle(label string, on bool, toggle func()) {
	item := ui.ButtonBase().Key("settings-toggle-"+label).
		Style(s.Width(s.Fill), s.Height(34), s.Padding(0, settingsItemPadX), s.Justify(s.Start), s.Radius(0)).Label("设置：" + label).
		Tooltip("设置：" + label).
		Role(ui.RoleSwitch).Checked(on)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	bg, inset, scale := settingsItemPaint(a.Theme, elHovered(item, "settingsmenu.go:289"), elPressed(item, "settingsmenu.go:289"))
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	item.Style(s.Background(bg))
	if inset {
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		item.Style(s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: a.Theme.Highlight, Inset: true}))
	}
	p := s.Transform{}
	if scale != 1 {
		p.Scale = scale
	}
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	animatePose(item, "settingsmenu.go:301", p, ui.Animation{Duration: 100 * time.Millisecond, Ease: ui.EaseOut})
	item.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			// TODO(mygo 1.0): .TextColor(a.Theme.text(settingsItemInk)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(s.FontSize(13), s.TextColor(a.Theme.text(settingsItemInk)), s.Grow(1))
			incognitoTrack(on)
		})
	})
	item.OnClick(func() {
		toggle()
	})
}

// chooseSettingsItem 执行设置菜单里选中的条目（原版 titleBar.tsx 的
// handleShowAbout / handleShowKeyboardShortcuts / handleCheckUpdate / handleExit）。
func (a *App) chooseSettingsItem(label string) {
	switch label {
	case "关于应用":
		if a.Act.ShowAbout != nil {
			a.Act.ShowAbout()
		}
	case "快捷键":
		if a.Act.ShowShortcuts != nil {
			a.Act.ShowShortcuts()
		}
	case "检查更新":
		if a.Act.CheckUpdate != nil {
			a.Act.CheckUpdate()
		}
	case "退出应用":
		if a.Act.Quit != nil {
			a.Act.Quit()
		}
	}
}
