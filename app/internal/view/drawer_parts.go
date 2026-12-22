package view

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------------------------------------------------------------- 分集抽屉

// Browse 返回选集抽屉要展示的那条视频（「浏览中」）：优先 BrowseInfo，
// 没有（还没浏览过）就退回 Info（正在播放的那条）——「打开当前视频的选集」
// 是浏览的一种，此时两者本就同一条，回退保证抽屉永远有内容。
func (a *App) Browse() *Info {
	if a.BrowseInfo != nil {
		return a.BrowseInfo
	}
	return a.Info
}

// BrowseTo 记下「浏览中」的视频并打开选集抽屉 —— 原版 handleUrlJump 的
// setVideoInfo(info) + setShowPageList(true)。
//
// 注意它**不碰 a.Info**：主区显示跟的是正在播放的那条（原版 displayVideoInfo），
// 浏览另一条视频不该把主区的标题 / 封面 / 简介换掉。
func (a *App) BrowseTo(info *Info) {
	a.BrowseInfo = info
	a.DrawerBack = partsBackTarget(a.Drawer, Sections)
	a.Drawer = DrawerParts
}

// partsBackTarget 返回「从 drawer 进选集后，返回键该回到哪个抽屉」：
// 只有列表类抽屉（动态 / 热门与推荐 / 收藏 / 历史 / 搜索 / UP 空间 / 合集 /
// 播放列表）才长出返回键 —— 从别处（主区、托盘、调试入口）进来的选集不该有。
//
// 抽成纯函数便于测试直接钉住 issue #37 ① 的判据（哪些抽屉可以回、哪些不能）。
func partsBackTarget(drawer string, sections []Section) string {
	switch drawer {
	case "", DrawerParts, DrawerDanmaku:
		// 已经在选集里（重复进入）、或根本没开抽屉：没有上一层。
		return ""
	case DrawerSearch, DrawerUp, DrawerSeries, DrawerPlaylist:
		return drawer
	}
	// 其余都是分区列表（动态 / 热门与推荐 / 收藏 / 历史）。
	for _, s := range sections {
		if s.Key == drawer {
			return drawer
		}
	}
	return ""
}

// closeDrawer 是「关掉抽屉」的统一入口（关闭键 / Esc / 点遮罩 / 下滑关闭）。
//
// 用户 issue #37 ①：从列表点进选集时，关掉选集应该**回到那个列表**而不是
// 直接落回主区 —— 用户点的是「看这条的选集」，看完想继续从列表里挑下一条。
// 只有没有上层（DrawerBack 为空）时才真的关掉。
func (a *App) closeDrawer() {
	if a.DrawerBack != "" && a.Drawer == DrawerParts {
		a.backToDrawer()
		return
	}
	a.Drawer = ""
	a.DrawerBack = ""
}

// CloseDrawer 是 closeDrawer 的导出版，给装配层（main.go 的 playIndex）用：
// 从选集点一集播放后关面板时，必须走同一条路 —— 从列表进来的要回到列表，
// 并且一定要把 DrawerBack 清掉（残留会让下一次从主区打开选集错误地长出
// 「返回上一层」）。
func (a *App) CloseDrawer() { a.closeDrawer() }

// backToDrawer 是返回键的动作：回到上一层列表抽屉。
//
// **普通已初始化的来源不重拉第一页** —— 这是 issue #37 ① 的关键：滚动位置
// 本来就存在 List.GridScroll / List.Scroll 里，一重拉就会被 ResetScroll 抹掉，
// 用户又得重新滚到刚才那一行。例外是来源已被换账号作废（列表被清空、
// Initialized=false）：这时保留空列表毫无意义，按 NeedsLoad 惰性重载一次。
func (a *App) backToDrawer() {
	if a.DrawerBack == "" {
		a.Drawer = ""
		return
	}
	target := a.DrawerBack
	a.Drawer = target
	a.DrawerBack = ""
	a.ensureListLoaded(target)
}

// partsAddAllTip 是「全部添加」键的工具提示 —— 原版 pageList.tsx 里这个键的
// `title="将全部选集添加到播放列表"`。此前原生版只有可见文字「全部添加」，
// 悬停看不到「加到哪儿」的说明。
const partsAddAllTip = "将全部选集添加到播放列表"

// partsAddAllInk 是「全部添加」键的图标 / 文字色。原版 pageList.tsx 里这个键的
// 图标是 `<AddOne fill="#666" size={16}/>`，后面的 span 继承同一文字色。此前原生
// 版用的是抽屉表头通用的 #475569（偏蓝的灰），色相不对；这里对齐 #666666。
// 声明成 var 便于测试逐值钉住（同 partSearchPlaceholderInk）。
var partsAddAllInk = style.Hex("#666666")

// partsHeader 是选集抽屉的表头（原版 pageList.tsx）：「选集(N)」+ 定位当前 +
// 「全部添加」到播放列表。
func (a *App) partsHeader() {
	n := 0
	if bi := a.Browse(); bi != nil {
		n = len(bi.Parts)
	}
	// 原版 pageList 表头：「选集(N)」是 text-sm（14/600，见 header 全局规则）。
	// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#334155"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Textf("选集(%d)", n).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true), style.TextColor(a.Theme.text(style.Hex("#334155"))), style.NoShrink(true))

	if a.Track != nil {
		a.headerButton("parts-locate", "定位到当前播放的位置", iconLocate, 18, style.Hex("#888888"), func() {
			a.locateNow = true
		})
	}
	// 选集搜索（原版 header .part-search）：flex 0 1 180px（不撑满）、
	// 高 32、圆角 8、内边距 0 10、gap 6，内凹底（rgba(15,23,42,.035)）。
	// 悬停 / 聚焦三态见 partSearchPaintFor（原版 :hover / :focus-within）；
	// ::before 的 --glass-sheen-static 与 ::after 的 --liquid-rim 见 partSearchGlass。
	box := ui.Row().Style(style.Width(180), style.MaxWidth(180), style.Shrink(1), style.Height(32), style.Radius(Radius), style.Gap(6), style.Padding(0, 10), style.Align(style.Center))
	// 子元素先建：1.0 里 FocusWithin 由引擎按焦点节点更新，而输入框要靠
	// 稳定 Key 在**本帧构建时**把焦点接回来 —— 在子元素之前读，永远读到
	// 上一帧的假值，聚焦态的蓝边/光环就不亮。
	var icon ui.Element
	box.Children(func() {
		icon = ui.Icon(iconMagnifier).Style(style.Width(15), style.Height(15))
		// field 把输入框与自绘占位文本收在一起，占位文本 Attach 到它的左缘。
		field := ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center))
		field.Children(func() {
			// 原版 input.part-search-input：13px / 500 / #0f172a，且 `outline: none`——
			// 聚焦时只由外层 .part-search:focus-within 给蓝色描边与光环，输入框自己
			// 不再画框架的聚焦环（否则会多出一圈内环）。占位文本见
			// partSearchPlaceholder：框架占位色固定走主题 TextMuted（#94a3b8），
			// 与原版 #475569 / 400 不符，故自己叠一层。
			if a.partSearchSig == nil {
				a.partSearchSig = ui.NewSignal(a.PartSearch).OwnedWrite()
			}
			in := ui.TextInputBase(a.partSearchSig)
			// 稳定 Key：每帧重建的元素要靠它把键盘焦点接回去。
			in.Key("parts-search-input")
			if a.partSearchFocus == nil {
				a.partSearchFocus = ui.NewSignal(false)
			}
			in.OnFocus(func(f bool) { a.partSearchFocus.Set(f) })
			in.OnSubmit(func() {
				a.locatePart(a.partSearchSig.Get())
			}).Style(style.Grow(1), style.FontSize(13), style.FontWeight(500), style.TextColor(a.Theme.text(style.Hex("#0f172a")))).FocusRing(false).
				Label("搜索选集").
				Description("搜索选集，回车跳转")
			// 双向同步（同主搜索框）：应用侧改 a.PartSearch 要写进输入框，
			// 用户输入改信号则 a.PartSearch 跟随。
			if v := a.partSearchSig.Peek(); a.PartSearch != v && a.PartSearch != a.partSearchBound {
				a.partSearchSig.Set(a.PartSearch)
				a.partSearchBound = a.PartSearch
			} else {
				a.partSearchBound = v
				a.PartSearch = v
			}
			if a.PartSearch == "" {
				a.partSearchPlaceholder()
			}
		})
	})
	// 子元素建完再读三态并落样式（见上）。
	focused := box.FocusWithin()
	if a.partSearchFocus != nil && a.partSearchFocus.Peek() {
		focused = true
	}
	hov := app10().softHover(box, "drawer.go:2604")
	paint := partSearchPaintFor(hov.Peek(), focused)
	// 原版 `.part-search` 的 `transition: border-color 0.2s ease, box-shadow 0.2s
	// ease` 与 `::before` 的 `background-color 0.2s ease`：描边 / 填充 / 内影 /
	// 抬起全部走 200ms 曲线过渡，走 style.Dynamic 跟持久动画值——只重绘不重建。
	bgAnim := partSearchFadeLive(box, "ps-bg", paint.BG, partSearchAnim)
	borderAnim := partSearchFadeLive(box, "ps-border", paint.Border, partSearchAnim)
	box.Style(style.Dynamic(func() style.Attr {
		return style.Of(style.Background(bgAnim.Get()), style.BorderWidth(1), style.BorderColor(borderAnim.Get()))
	}))
	// ::before 的两条内影（内凹腔：顶暗底亮）与悬停 / 聚焦抬起、聚焦光环。
	insetTop := shadowSpec{0, 1, 2, 0, paint.InsetTop}
	insetBot := shadowSpec{0, -0.5, 0, 0, paint.InsetBottom}
	liftLG, liftSM := shadowSpec{}, shadowSpec{}
	if paint.Lift {
		liftLG = shadowSpec{0, 8, 24, 0, shadowInk.Alpha(0.07)}
		liftSM = shadowSpec{0, 1, 4, 0, shadowInk.Alpha(0.03)}
	}
	ring := shadowSpec{}
	if paint.Ring.A > 0 {
		ring = shadowSpec{0, 0, 0, 2, paint.Ring}
	}
	psTop := partSearchShadowLive(box, "ps-inset-top", insetTop, partSearchAnim)
	psBot := partSearchShadowLive(box, "ps-inset-bot", insetBot, partSearchAnim)
	psLG := partSearchShadowLive(box, "ps-lift-lg", liftLG, partSearchAnim)
	psSM := partSearchShadowLive(box, "ps-lift-sm", liftSM, partSearchAnim)
	psRing := partSearchShadowLive(box, "ps-ring", ring, partSearchAnim)
	box.Style(style.Dynamic(func() style.Attr {
		shadows := make([]style.BoxShadow, 0, 6)
		add := func(r partSearchShadowLiveSpec, inset bool) {
			shadows = append(shadows, style.BoxShadow{X: r.x.Get(), Y: r.y.Get(), Blur: r.blur.Get(), Spread: r.spread.Get(), Color: r.c.Get(), Inset: inset})
		}
		add(psTop, true)
		add(psBot, true)
		add(psLG, false)
		add(psSM, false)
		add(psRing, false)
		return style.Shadow(shadows[0], shadows[1:]...)
	}))
	iconAnim := partSearchIconLive(icon, "ps-icon", paint.Icon)
	icon.Style(style.TextColor(func() style.Color { return a.Theme.text(iconAnim.Get()) }))
	// 悬停只更新持久动画目标，不重建抽屉正文岛；聚焦仍由 FocusWithin /
	// partSearchFocus 进 key 触发语义重建。
	ui.Watch(func() bool { return hov.Get() }, func(on, _ bool) {
		p := partSearchPaintFor(on, focused)
		partSearchFadeLive(box, "ps-bg", p.BG, partSearchAnim)
		partSearchFadeLive(box, "ps-border", p.Border, partSearchAnim)
		partSearchShadowLive(box, "ps-inset-top", shadowSpec{0, 1, 2, 0, p.InsetTop}, partSearchAnim)
		partSearchShadowLive(box, "ps-inset-bot", shadowSpec{0, -0.5, 0, 0, p.InsetBottom}, partSearchAnim)
		liftLG2, liftSM2 := shadowSpec{}, shadowSpec{}
		if p.Lift {
			liftLG2 = shadowSpec{0, 8, 24, 0, shadowInk.Alpha(0.07)}
			liftSM2 = shadowSpec{0, 1, 4, 0, shadowInk.Alpha(0.03)}
		}
		partSearchShadowLive(box, "ps-lift-lg", liftLG2, partSearchAnim)
		partSearchShadowLive(box, "ps-lift-sm", liftSM2, partSearchAnim)
		ring2 := shadowSpec{}
		if p.Ring.A > 0 {
			ring2 = shadowSpec{0, 0, 0, 2, p.Ring}
		}
		partSearchShadowLive(box, "ps-ring", ring2, partSearchAnim)
		partSearchRimLive(box, p.Rim, partSearchAnim)
		partSearchIconLive(icon, "ps-icon", p.Icon)
	})
	// ::after 的聚光描边做 0.2s 不透明度过渡（常态 .5、聚焦 1），再叠上
	// ::before 的光泽。
	if a.Theme.Mode == "dark" {
		active := box.FocusWithin()
		baseFill, baseBorder := a.Theme.Glass, a.Theme.GlassBorder
		hoverBG := a.Theme.GlassHover
		if active {
			baseFill, baseBorder = a.Theme.surface(style.Transparent, "#1b4058", .48), a.Theme.Blue.Alpha(.6)
			hoverBG = baseFill
		}
		box.Style(style.Background(baseFill), style.BorderWidth(1), style.BorderColor(baseBorder),
			style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: a.Theme.Highlight, Inset: true}),
			style.Hover(style.Background(hoverBG)), style.Pressed(style.Background(a.Theme.GlassActive)))
	} else {
		box = partSearchGlassLive(box, partSearchRimLive(box, paint.Rim, partSearchAnim))
	}

	a.addTargetChip()

	if n > 0 {
		tip := fmt.Sprintf("将全部选集添加到《%s》", a.AddTargetName())
		b := ui.ButtonBase().Key("parts-add-all").Style(style.Height(32), style.Padding(0, 12), style.Radius(Radius), style.Align(style.Center), style.Justify(style.Center)).Label("全部添加").Tooltip(tip)
		a.Theme.headerAction(b, false, Radius)
		b.Children(func() {
			ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(a.Theme.text(partsAddAllInk)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(iconAdd).Style(style.Width(16), style.Height(16), style.TextColor(a.Theme.text(partsAddAllInk)))
				// TODO(mygo 1.0): .TextColor(a.Theme.text(partsAddAllInk)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("全部添加").Style(style.FontSize(12), style.TextColor(a.Theme.text(partsAddAllInk)))
			})
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		b.OnClick(func() {

			if a.Act.AddAllToPlaylist != nil {
				a.Act.AddAllToPlaylist()

			}

		})
	}
}

// 原版 `input.part-search-input::placeholder`：color #475569、font-weight 400
// （输入框正文是 500）。框架的占位符固定用主题 TextMuted（#94a3b8）并继承元素
// 字重，无法按元素覆写，所以这里不交框架画，自己叠一层同字号文本。声明成变量
// 是为了让测试能替换它做反证（同 partSearchPaintFor）。
var (
	partSearchPlaceholderInk    = style.Hex("#475569")
	partSearchPlaceholderWeight = 400
)

// partSearchPlaceholder 在输入框左缘叠一层原版配色的占位文本：Attach 到输入框
// 所在的 field（不参与布局、不撑高容器），PassThrough 让点击落到输入框上。
func (a *App) partSearchPlaceholder() {
	// TODO(mygo 1.0): .TextColor(a.Theme.text(partSearchPlaceholderInk)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text("搜索选集，回车跳转").Style(style.FontSize(13), style.FontWeight(style.Weight(partSearchPlaceholderWeight)), style.TextColor(a.Theme.text(partSearchPlaceholderInk)), style.SingleLine(true), style.Attach(

		style.AnchorLeft, style.AnchorLeft)).PassThrough(true)

}

// partSearchPaint 是选集搜索框在某一状态下解析好的样式（原版 header
// `.part-search` 的四条规则）。Ring 的零值（A == 0）表示不画外圈光环。
type partSearchPaint struct {
	Border style.Color // 1px 描边
	BG     style.Color // ::before 的填充色（常态内凹底 / 悬停白底 / 聚焦薄白）
	Ring   style.Color // 聚焦时的 2px 外圈光环
	Icon   style.Color // 左侧放大镜
	// Lift 为真时叠一层 --liquid-shadow（原版悬停 / 聚焦都把整个框抬起来）。
	Lift bool
	// Rim 是 ::after 聚光描边的整圈不透明度（原版常态 .5、聚焦 1）。
	Rim float32
	// InsetTop / InsetBottom 是 ::before 的两条内影（顶暗底亮 = 内凹腔）。
	InsetTop, InsetBottom style.Color
}

// partSearchPaintFor 解析选集搜索框的三态，逐值对应原版 globals.css：
//
//	常态          边 rgba(71,85,105,.5)   底 rgba(15,23,42,.035)   图标 #475569
//	              内影 dark .08 / white .35，::after opacity .5
//	:hover        边 rgba(71,85,105,.65)  底 --liquid-bg-hover(白 .30) 图标 #475569
//	              叠 --liquid-shadow（抬起）
//	:focus-within 边 rgba(14,165,233,.4)  底 rgba(255,255,255,.05) 图标 #0284c7
//	              内影 dark .04 / white .40，::after opacity 1，叠 --liquid-shadow
//	              外加 0 0 0 2px rgba(14,165,233,.14) 的蓝色光环
//
// 聚焦优先于悬停（原版 focus-within 的两条规则都排在 hover 之后，且同特异度、
// 源序在后 ⇒ 覆盖 hover 的白底）。此前原生版只画了常态度，悬停/聚焦都没有
// 反馈；且悬停底误当「不变」，漏了原版 `:hover::before { background-color:
// var(--liquid-bg-hover) }` 这一档（与 .liquid-glass / .home-searchbar / 表头
// tab 的悬停填充同一档）。
//
// 声明成变量是为了让测试能替换它做反证（同 navHoverHighlight）。
var partSearchPaintFor = func(hovered, focused bool) partSearchPaint {
	p := partSearchPaint{
		Border:      style.Hex("#475569").Alpha(0.50),
		BG:          style.Hex("#0f172a").Alpha(0.035),
		Icon:        style.Hex("#475569"),
		Rim:         0.5,
		InsetTop:    style.Hex("#0f172a").Alpha(0.08),
		InsetBottom: style.Hex("#ffffff").Alpha(0.35),
	}
	if hovered {
		p.Border = style.Hex("#475569").Alpha(0.65)
		// 原版 `.part-search:hover::before { background-color: var(--liquid-bg-hover) }`
		// —— 悬停把内凹底换成 --liquid-bg-hover（白 .30）。
		p.BG = style.Hex("#ffffff").Alpha(0.30)
		p.Lift = true
	}
	if focused {
		p.Border = style.Hex("#0ea5e9").Alpha(0.40)
		p.BG = style.Hex("#ffffff").Alpha(0.05)
		p.Ring = style.Hex("#0ea5e9").Alpha(0.14)
		p.Icon = style.Hex("#0284c7")
		p.Rim = 1
		p.InsetTop = style.Hex("#0f172a").Alpha(0.04)
		p.InsetBottom = style.Hex("#ffffff").Alpha(0.40)
		p.Lift = true
	}
	return p
}

// partSearchAnim 是选集搜索框状态切换的过渡：原版 `.part-search` 的
// `transition: border-color 0.2s ease, box-shadow 0.2s ease` 与 `::before` 的
// `background-color 0.2s ease`（CSS ease = cubic-bezier(0.25,0.1,0.25,1)）。
var partSearchAnim = ui.Animation{
	Duration: 200 * time.Millisecond,
	Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1),
}

// partSearchFade 把框体的一处色值交给动画层做过渡。拆成 var 便于测试换桩 /
// 冻结：AnimateColor 在目标变化的那一帧返回**上一帧的颜色**（曲线 t=0），
// 直接铺目标色会瞬时跳变。key 在同一元素内须唯一。
var partSearchFade = func(b ui.Element, key string, target style.Color) style.Color {
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	return animColorValue(key, target, partSearchAnim)
}

// partSearchInstant 由测试的 freezePartSearchFades 打开：partSearch 的
// paint-only 过渡直接落到目标，供像素对照消除动画相位干扰。
var partSearchInstant bool

var partSearchFadeLive = func(b ui.Element, key string, target style.Color, a ui.Animation) *ui.AnimatedColor {
	v := app10().elAnimColorLive(b, key, "", target, a)
	if partSearchInstant || reduceMotion() {
		v.Jump(target)
	}
	return v
}

type partSearchShadowLiveSpec struct {
	x, y, blur, spread *ui.Animated
	c                  *ui.AnimatedColor
}

var partSearchShadowLive = func(b ui.Element, key string, sp shadowSpec, a ui.Animation) partSearchShadowLiveSpec {
	ap := app10()
	x := ap.elPoseAnim(b, key, "-x", sp.X, a)
	y := ap.elPoseAnim(b, key, "-y", sp.Y, a)
	blur := ap.elPoseAnim(b, key, "-blur", sp.Blur, a)
	spread := ap.elPoseAnim(b, key, "-spread", sp.Spread, a)
	c := ap.elAnimColorLive(b, key, "-ink", sp.C, a)
	if partSearchInstant || reduceMotion() {
		x.Jump(sp.X)
		y.Jump(sp.Y)
		blur.Jump(sp.Blur)
		spread.Jump(sp.Spread)
		c.Jump(sp.C)
	}
	return partSearchShadowLiveSpec{x, y, blur, spread, c}
}

var partSearchRimLive = func(b ui.Element, target float32, a ui.Animation) *ui.Animated {
	v := app10().elPoseAnim(b, "ps-rim", "", target, a)
	if partSearchInstant || reduceMotion() {
		v.Jump(target)
	}
	return v
}

var partSearchIconLive = func(b ui.Element, key string, target style.Color) *ui.AnimatedColor {
	v := app10().elAnimColorLive(b, key, "", target, partSearchIconAnim)
	if partSearchInstant || reduceMotion() {
		v.Jump(target)
	}
	return v
}

// partSearchGlassLive 同 partSearchGlass，但聚光边不透明度由持久动画值驱动：
// Draw 读 Peek，Effect 在 rim 变化时 Repaint（只重绘，不重建整窗）。
var partSearchGlassLive = func(b ui.Element, rim *ui.Animated) ui.Element {
	return b.Draw(func(p *ui.Painter, r ui.Rect) {
		paintBakedSheen(p, r, Radius, sheenGlassBaked)
		if v := rim.Peek(); v > 0 {
			paintPlayerRim(p, r, Radius, v)
		}
	})
}

// partSearchShadow 把一个 box-shadow 的四项几何（x/y/blur/spread）与颜色一起
// 交给 0.2s 过渡，返回本帧的解析值。此前认为「mygo 的 Shadow 没有逐通道动画
// 通道、只能当帧切」——其实 AnimateTo / AnimateColor 就是逐通道通道：原版
// `.part-search { transition: border-color 0.2s ease, box-shadow 0.2s ease }`，
// CSS 把 `box-shadow: none` 当成一组「0 长度 + 透明」的影子参与插值，所以常态 →
// 悬停 / 聚焦时几何与颜色都从零起步，而不是当帧抬起。声明成 var 便于测试冻结
// 动画相位（同 partSearchFade）。
var partSearchShadow = func(b ui.Element, key string, s shadowSpec) shadowSpec {
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	return shadowSpec{
		X:      animValue(key+"-x", s.X, partSearchAnim),
		Y:      animValue(key+"-y", s.Y, partSearchAnim),
		Blur:   animValue(key+"-blur", s.Blur, partSearchAnim),
		Spread: animValue(key+"-spread", s.Spread, partSearchAnim),
		C:      animColorValue(key+"-ink", s.C, partSearchAnim),
	}
}

// partSearchShadowInto 把一条过渡中的 box-shadow 画到框体上（只收集不落：
// 1.0 的阴影是单属性，得等所有影子凑齐一次 Style(Shadow) 落上去）。
func partSearchShadowInto(b ui.Element, key string, s shadowSpec) {
	r := partSearchShadow(b, key, s)
	_ = r
}

// partSearchRimOpacity 把 ::after 聚光描边的整圈不透明度做 0.2s 过渡（原版
// `::after { transition: opacity 0.2s ease }`）。
var partSearchRimOpacity = func(b ui.Element, target float32) float32 {
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	return animValue("ps-rim", target, partSearchAnim)
}

// partSearchIconAnim 是左侧放大镜换色的过渡：原版 `.part-search-icon` 单写一条
// `transition: color 0.16s ease`，比框体的 0.2s 略快，别并到 partSearchAnim。
var partSearchIconAnim = ui.Animation{
	Duration: 160 * time.Millisecond,
	Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1),
}

// partSearchIconFade 把放大镜的墨色做 160ms 过渡（原版 `.part-search-icon {
// transition: color 0.16s ease }`）。拆成 var 便于测试冻结动画相位。
var partSearchIconFade = func(b ui.Element, key string, target style.Color) style.Color {
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	return animColorValue(key, target, partSearchIconAnim)
}

// partSearchGlass 画 `.part-search::before` 的 --glass-sheen-static 光泽与
// `::after` 的 1px 聚光描边（--liquid-rim）。光泽复用播放栏那套烘焙位图（mygo 没有
// 径向渐变接口；sheenGlassBaked 就是 --glass-sheen-static），描边复用播放栏的
// --liquid-rim 绘制（paintPlayerRim）—— 搜索框面积小，走其中的真 conic 分支。
// sheen 走 paintBakedSheen：搜索框是 200×36 的宽盒，按它的宽高比烘一张，
// 线性层的角度才不会被正方形位图的非等比拉伸带偏。
// 声明成 var 便于测试换桩做反证。
var partSearchGlass = func(b ui.Element, rimOpacity float32) ui.Element {
	return b.Draw(func(p *ui.Painter, r ui.Rect) {
		paintBakedSheen(p, r, Radius, sheenGlassBaked)
		if rimOpacity > 0 {
			paintPlayerRim(p, r, Radius, rimOpacity)
		}
	})
}

// partsBody 是选集抽屉正文：三列卡片网格（虚拟化 ui.List）。
func (a *App) partsBody() {
	bi := a.Browse()
	if bi == nil || len(bi.Parts) == 0 {
		a.scrollBody(a.list(), func() { a.emptyState("没有分集信息") })
		return
	}
	a.partsGrid()
}

// partsGrid 用与 cardGrid 相同的虚拟化 ui.List 画选集三列网格。
//
// 之前 partsBody 是 ui.Column 逐张构建：多 P 视频每帧都会把**全部**分集卡片
// 连同各自的材质重建一遍，而且卡片封面在构建期直接 Bitmap() 抓取（每帧重发
// 一遍屏外请求）。改成 List 后只建可见行，封面也走「可见窗口预取」——与卡片
// 网格同一套（见 prefetchCardCovers / prefetchPartCovers）。
func (a *App) partsGrid() {
	parts := a.Browse().Parts
	l := a.list()
	st := l.Grid
	cols := gridColsFor(windowWidth())
	// 行键取首张分集的 cid：换视频 / 刷新分集时不沿用旧锚点。
	st.key = func(r int) any {
		if i := r * cols; i < len(parts) {
			return parts[i].Cid
		}
		return r
	}
	// 定位（「定位到当前」 / 选集搜索）：屏外的行不构建，不能再靠卡片自己的
	// ScrollIntoView，得把目标**行**交给 ListState，让它布局时滚过去。
	if a.locateNow {
		if row := partsLocateRow(parts, a.Track, a.locatePartIndex, cols); row >= 0 {
			st.ScrollTo(row, style.Start)
		}
	}
	rows := (len(parts) + cols - 1) / cols
	if a.prefetchPartCovers(st, &l.prefetch, parts, cols) {
		a.markFramePending()
	}
	if locked, need := a.holdListScroll(&a.partsHold, st, l.GridScroll, true); locked || need {
		if locked {
			a.scrollHoldHeld = true
		}
		if need {
			a.markFramePending()
		}
	}
	list := listRows(st, rows, func(r int) {
		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Start)).Children(func() {
			start := r * cols
			end := min(start+cols, len(parts))
			for j := start; j < end; j++ {
				a.partCard(j, parts[j])
			}
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for j := end; j < start+cols; j++ {
				ui.Box().Style(style.Grow(1), style.Basis(0))
			}
		})
	})
	list.Style(style.Width(style.Fill), style.Grow(1), style.Gap(8), style.Padding(8, 24)).Key(scrollKey("grid", l)).TrackScroll(l.GridScroll)
	st.apply(list)
	st.observe(list)

	// 定位标志只在这一次构建里生效。
	a.locateNow = false
	a.locatePartIndex = -1
}

// partsLocateRow 返回选集定位要滚到的行号：优先选集搜索匹配的分集，
// 否则回退到正在播放的那一集；都没有返回 -1。cols 是当前网格列数
// （见 gridColsFor），窄窗两列时同一分集落在不同的行上。
func partsLocateRow(parts []Part, track *Track, locateIndex, cols int) int {
	if locateIndex >= 0 && locateIndex < len(parts) {
		return locateIndex / cols
	}
	if track != nil {
		for i := range parts {
			if parts[i].Cid == track.Cid {
				return i / cols
			}
		}
	}
	return -1
}

// partCover 返回一张选集卡片的封面地址：分集有自己的首帧图就用它，
// 否则回退到整支视频的封面。
func (a *App) partCover(p Part) string {
	if p.FirstFrame != "" {
		return p.FirstFrame
	}
	if bi := a.Browse(); bi != nil {
		return bi.Pic
	}
	return ""
}

// partCard 是一张选集卡片。
func (a *App) partCard(index int, p Part) {
	active := a.Track != nil && a.Track.Cid == p.Cid
	inList := a.playlistHas(p.Cid)
	cover := a.partCover(p)
	dur := ""
	if p.Duration > 0 {
		dur = fmtTime(float64(p.Duration))
	}
	// 原版选集卡片就是同一个 ListCard，只是 fields 换成
	// [{播放量}, {时长}]、封面叠「正在播放」+「添加到播放列表」。
	spec := cardSpec{
		Key:      fmt.Sprintf("part-%d", p.Cid),
		Cover:    cover,
		Title:    p.Part,
		Duration: dur,
		Active:   active,
		Playing:  active,
		// 封面走「可见窗口预取」（partsGrid 的 prefetchPartCovers），构建只读缓存。
		Lazy: true,
		Fields: [cardFieldsMax]cardField{
			{Kind: fieldViews, Text: statText(a.Browse(), func(i *Info) int64 { return i.View })},
			{Kind: fieldDuration, Text: dur},
		},
		NFields: 2,
		// 定位由 partsGrid 交给 ListState 滚动（屏外的卡片不构建）。
		Cover2: func() {
			// 右上角的添加键（原版 pageList 的 className：absolute top-1
			// right-1 min-w-6 w-6 h-6 rounded-full bg-black/30 border-0）。
			// ✓ / + 表示「是否已在当前添加目标」；切换目标后跟着刷新。
			targetName := a.AddTargetName()
			label := "添加到《" + targetName + "》"
			if inList {
				label = "已在《" + targetName + "》中"
			}
			add := ui.ButtonBase().Key(fmt.Sprintf("part-add-%d", p.Cid)).
				Style(style.Width(partAddSize), style.Height(partAddSize), style.Radius(RadiusPill), style.Align(style.Center), style.Justify(style.Center)).Label(label).Tooltip(label)
			// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Absolute is an attribute now: put s.Position(s.Absolute) in the element's Style, given a signal or a function of the state
			add.Style(style.Position(style.Absolute), style.Right(partAddInset), style.Top(partAddInset))
			// 压在封面上：纯黑半透明填充、无边框（bg-black/30 + border-0）。
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			add.Style(style.Background(partAddFill(false)), style.Hover(style.Background(partAddFill(true))))
			add.Children(func() {
				// TODO(mygo 1.0): .TextColor(a.Theme.text(partAddInk(inList))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(pick(inList, iconCheck, iconAdd)).
					Style(style.Width(partAddIconSize), style.Height(partAddIconSize), style.TextColor(a.Theme.text(partAddInk(inList))))
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			add.OnClick(func() {

				if a.Act.AddToPlaylist != nil {
					a.Act.AddToPlaylist(p)

				}

			})
		},
		OnClick: func() {
			if a.Act.Play != nil {
				a.Act.Play(index)
			}
			// 原版 PageList.handleVideoSelect 在 onVideoSelect 后调
			// handleOpenChange(false) 关面板；视图层只发 Act.Play，关不关由
			// 控制器 playIndex 决定（自动续播/播完切集仍保留面板，见
			// keepDrawerOnPlay），所以这里不能硬写 a.Drawer = ""。
		},
	}
	a.renderCard(spec)
}
