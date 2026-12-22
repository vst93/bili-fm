package view

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/vst93/bili-fm/app/internal/imagecache"
)

// ---------------------------------------------------------------- 主区响应式

// homeLayout 是主区（.home-stage / .home-now-playing / .home-searchbar）
// 在某个窗口宽度下的布局取值。原版靠 globals.css 的媒体查询切换：
//
//	基线        .home-stage padding 20 28 0；.home-searchbar max-width 520；
//	            .home-now-playing 两栏「304px + 1fr」gap 28 padding 0 8 32；
//	            .cover-shell 292。
//	≤680px      .home-stage padding 12 16 0；.home-searchbar max-width 100%；
//	            .home-now-playing 单列 1fr（align-content:start、gap 12、
//	            padding 16 8 12、overflow-y:auto）；
//	            .cover-shell width min(196px, 56vw)。
//
// 注意搜索药丸的基线是 `width:100%; max-width:520px` —— 它本来就随父宽收窄，
// 原生版此前把宽度写死成 520，窗口窄于 576（520 + 两侧 28）时药丸会溢出窗口。
type homeLayout struct {
	StagePadY   float32 // .home-stage 顶部内边距
	StagePadX   float32 // .home-stage 左右内边距
	SearchWidth float32 // 搜索药丸宽度 = min(max-width, 可用宽)
	Single      bool    // .home-now-playing 是否单列
	CoverShell  float32 // .cover-shell 边长（正方形）
}

// homeNarrowWidth 是主区单列的断点（原版 @media (max-width: 680px)）。
const homeNarrowWidth = 680

// nowPlayingPadX 是 .home-now-playing 的左右内边距（原版基线/窄窗都是 8px，
// 见 globals.css 的 `padding: 0 8px 32px` 与窄窗 `padding: 16px 8px 12px`）。
// 声明成常量供标题列宽预算与内边距共用，避免两处各写一个 8 而漂移。
const nowPlayingPadX float32 = 8

// faceHoverAnim 是主区 UP 主头像悬停放大 / 回落的动画：原版 #video-owner-face 的
// `transition: box-shadow 0.2s ease, transform 0.18s ease`（globals.css:2178），
// 用 CSS `ease` = cubic-bezier(.25,.1,.25,1)。之前用 ui.Snappy 弹簧（约 500ms），
// 悬停放大/回落偏黏。
var faceHoverAnim = ui.Animation{
	Duration: 180 * time.Millisecond,
	Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1),
}

// homeLayoutFor 按窗口宽度算出主区这一帧的布局。抽成纯函数便于单测断点与取值。
func homeLayoutFor(width float32) homeLayout {
	l := homeLayout{StagePadY: 20, StagePadX: 28, CoverShell: 292}
	if width <= homeNarrowWidth {
		l.StagePadY, l.StagePadX = 12, 16
		l.Single = true
		l.CoverShell = minF(196, 0.56*width)
	}
	// .home-searchbar width:100% / max-width（窄窗改 100%，但基线 520 本就封顶）。
	l.SearchWidth = minF(SearchBarWidth, width-2*l.StagePadX)
	return l
}

// ---------------------------------------------------------------- 搜索药丸

// searchBar 是居中的液态玻璃搜索药丸（原版 .home-searchbar）：
// max-width 520、高 46、圆角 13、内边距 4、子元素间距 8，
// 内容依次是「输入内腔 + 四个内容入口 + 头像」。
func (a *App) searchBar(l homeLayout) {
	ui.Row().Style(style.Width(style.Fill), style.Height(SearchBarHeight), style.NoShrink(true), style.Justify(style.Center)).Children(func() {
		// 原版 .home-searchbar 自己有 backdrop-filter（blur(20px) saturate(1.45)）
		// + 半透明白底（--liquid-bg 白 .22）。这里用 cssGlass 按这个顺序铺：
		// 只模糊、不染色，再把白底和洗光铺上去（见 cssglass.go）。
		// 原版 .home-searchbar：1px 玻璃边、::before 是 blur(20px)+白 22%、
		// ::after 是 1px 内圈描光（上缘亮、下缘暗），外面两层淡投影；
		// 悬停时描边转亮、投影抬起。
		// 材质是框架玻璃，它自带边缘聚光与描光，所以不再叠 1px 边框/inset 内影
		//（那是原版手搓同一件事的做法，两层描边会显脏）。只保留外层投影。
		// TODO(mygo 1.0): .Width(l.SearchWidth) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		pill := ui.Row().Style(style.Width(l.SearchWidth), style.Height(SearchBarHeight), style.Radius(SearchRadius), style.Padding(SearchPadding), style.Gap(8), style.Align(style.Center)).
			// 原版 .home-searchbar::before：blur(20px) + 白 22% + 静态洗光。
			// 白底只保留玻璃令牌的四成（glassPaneVeil）：用户要求比原版更透，
			// 背后的渐变与封面要能真正读出来；窗口越透它还会平方级继续让出。
			// 不再用 glass.Glass（Regular 会把背景的黑抬到 54%，整块发白、不透）。
			Material(cssGlassLayer(liquidBlurRadius, a.Theme.glassPaneTint(searchPillVeil().Alpha(glassPaneVeil), "#18273b", glassPaneVeilDark), a.Theme.glassSheen(), a.Theme.glassPaneSheenFade())).
			// 原版 ::after 的 conic 描光 + 色散边（玻璃材质只管 ::before 那层）。
			Draw(func(p *ui.Painter, r ui.Rect) {
				paintPlayerRim(p, r, SearchRadius, playerRimOpacity(a.Theme.Dark, false))
			})
		// 原版 box-shadow 走 --liquid-shadow / --liquid-shadow-lifted 二选一
		// （互斥替换，见 searchPillShadows）；悬停交给引擎状态，不重建搜索岛。
		applyShadowsHover(pill, searchPillShadows(false), searchPillShadows(true))
		pill.Children(func() {
			a.searchField()
			a.sectionButtons()
			a.userButton()
		})
	})
}

// searchField 是药丸左侧的输入内腔（.home-search-input + .search-submit-btn）：
// 白底、圆角 8、内边距 4，右端一个 32×32 的放大镜提交键。
func (a *App) searchField() {
	t := a.Theme
	// 搜索中：原版给输入框与提交键都挂 `disabled={isSearching}`，Enter 与点击
	// 都提前 return（searchForm.tsx 的 handleKeyDown / onClick），挡住连点重复搜。
	searching := a.list().Loading
	// 原版内腔：padding-left 10（文字视觉起点）/ padding-right 1（提交键
	// 离右 1px、离上下 1px，四周等距）；内凹 = 顶部深影 + 底部亮高光。
	// 原版 [data-slot="input-wrapper"]：高 36、左内边距 10、右 1；
	// 1px 边 rgba(100,116,139,.14)、底 rgba(15,23,42,.025)（不是白底，
	// 是很淡的内凹腔）、内影 inset 0 1px 2px rgba(15,23,42,.06) +
	// inset 0 -0.5px 0 白 .3；聚焦时描边转蓝并加一圈 2px 光环。
	// TODO(mygo 1.0): .Background(style.Hex("#0f172a").Alpha(0.025)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(style.Hex("#64748b").Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .InsetShadow(style.Hex("#0f172a").Alpha(0.06)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .InsetShadow(pick[float32](t.Mode == "dark", 1, 0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	slot := ui.Row().Style(style.Grow(1), style.Height(SearchSlotH), style.Radius(SearchSlotR), style.Padding(0, 1, 0, 10), style.Background(style.Hex("#0f172a").Alpha(0.025)), style.BorderWidth(1), style.BorderColor(style.Hex("#64748b").Alpha(0.14)), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.06), Inset: true}, style.BoxShadow{X: 0, Y: -1, Blur: pick[float32](t.Mode == "dark", 1, 0), Spread: 0, Color: pick(t.Mode == "dark", style.Hex("#bad8ee").Alpha(.06), style.Hex("#ffffff").Alpha(0.30)), Inset: true}), style.Align(style.Center))
	if slot.FocusWithin() {
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		slot.Style(style.BorderWidth(1), style.BorderColor(style.Hex("#0ea5e9").Alpha(0.40)), style.Background(style.Hex("#ffffff").Alpha(0.05)), style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 2, Color: style.Hex("#0ea5e9").Alpha(0.14)}))
	}
	var in ui.Element
	slot.Children(func() {
		if a.querySig == nil {
			a.querySig = ui.NewSignal("").OwnedWrite()
		}
		in = ui.TextInputBase(a.querySig).
			Placeholder("B站 / 关键词 / 视频链接").
			OnSubmit(func() {
				if !searching {
					a.runSearch()
				}
			}).Style(style.Grow(1), style.FontSize(14), style.TextColor(a.Theme.text(style.Hex("#334155")))).
			Label("搜索").
			// 用户输入只写字段 + 记录已由输入框定下的值，不触发搜索岛重建；
			// 只有「关键词空/非空」翻转（影响主区工具条的搜索结果入口）或
			// 搜索抽屉开着（表头标题跟 Query）才请一次语义重建。
			OnChange(func() {
				old := a.Query
				v := a.querySig.Peek()
				a.Query, a.queryBound = v, v
				if (strings.TrimSpace(old) == "") != (strings.TrimSpace(v) == "") {
					a.requestRebuild()
				}
			})
		// 双向同步：应用侧改 a.Query（runSearch / 外部设置）要写进输入框；
		// 用户输入改的是信号，a.Query 跟随。用 queryBound 记住上一次由信号
		// 定下的值来区分两者。Peek：不把输入框信号挂成该岛的订阅。
		if v := a.querySig.Peek(); a.Query != v && a.Query != a.queryBound {
			a.querySig.Set(a.Query)
			a.queryBound = a.Query
		} else {
			a.queryBound = v
			a.Query = v
		}
		// 原版 .search-submit-btn：32×32、圆角 6、默认透明 + opacity .82、
		// 图标 #64748b；悬停 opacity 1、图标转 #0284c7、底白 50%、上浮 1px；
		// 按下缩到 .92。底色/图标色 0.18s、不透明度 0.16s 淡入
		// （topToolBgTo / topToolInk / topToolFade），不是瞬时切换。
		submit := ui.ButtonBase().Key("search-submit").Style(style.Width(ToolButton), style.Height(ToolButton), style.Radius(ToolButtonR), style.Align(style.Center), style.Justify(style.Center)).Label("搜索").Tooltip("搜索")
		// 搜索中这颗键在原版是 `disabled`：不响应点击，也吃不到 `:active`（但仍吃
		// `:hover`）。原生版不再借框架的 Disabled（见下面的说明），所以显式把「按下」
		// 这一路在搜索中掐掉。
		ap := app10()
		hov, prs := topToolSignals(submit)
		stateFor := func(h, p bool) topToolStyle {
			pressed := p && !searching
			sub := topToolStyleFor(topToolSubmit, h, pressed)
			return a.Theme.topTool(sub, false, h, pressed)
		}
		sub := stateFor(hov.Peek(), prs.Peek())
		topToolBgTo(submit, sub.Bg)
		topToolFade(submit, sub.Opacity)
		updateAnim := func(_, _ bool) {
			s := stateFor(hov.Peek(), prs.Peek())
			topToolBgUpdate(ap, submit, s.Bg)
			topToolFadeUpdate(ap, submit, s.Opacity)
		}
		ui.Watch(func() bool { return hov.Get() }, updateAnim)
		ui.Watch(func() bool { return prs.Get() }, updateAnim)
		a.Theme.topToolLighting(submit, topToolSubmit, false, !searching)
		topToolPose(submit)
		// 原版 `.search-submit-btn:disabled` **不改**不透明度（只把 ::after 归零），
		// 所以搜索中这颗键仍是常态度 .82、悬停也照样生效——但 mygo 的禁用节点会把
		// 整棵子树再乘 .5（ui/paint.go），.82 会被压到 .41，转圈比原版暗一半，而元
		// 素不透明度封顶 1 最多只能补到 .5，补不回 .82。所以这里不借框架的 Disabled，
		// 改用原版同样语义「自己挡住交互」：下面 Submitted / Clicked 都带 !searching
		//（disable.go 里有这条例外的说明）。
		submit.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if searching {
				// 搜索中：原版 `.search-submit-spinner` 是 14×14、2px 浅蓝整圈 +
				// 深蓝顶弧的圆环（0.7s linear infinite）——不是 mygo 的辐条
				// Spinner，也不是 18px 的对话框尺寸；用共用实现逐值复现。
				ringSpinner(t.Blue, searchSubmitSpinnerSize, searchSubmitSpinnerRing,
					"search-spinner", 0, 0, 0, 0).Label("搜索中")
			} else {
				icon := ui.Icon(iconMagnifier).Style(style.Width(18), style.Height(18))
				topToolInk(icon, sub.Ink)
				updateInk := func(_, _ bool) {
					topToolInkUpdate(ap, icon, stateFor(hov.Peek(), prs.Peek()).Ink)
				}
				ui.Watch(func() bool { return hov.Get() }, updateInk)
				ui.Watch(func() bool { return prs.Get() }, updateInk)
			}
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		submit.OnClick(func() {

			if !searching {
				a.runSearch()

			}

		})
	})
	// 点内腔任意处都聚焦到输入框（原版是 HeroUI Input 自己的行为）。
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	slot.OnClick(func() {

		if in.Valid() {
			// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
			in.Focus()

		}

	})
}

// openSearchDock 重新打开上一次搜索结果。已初始化（含空结果）与在途请求
// 只切抽屉；失败 / 被换账号作废的列表按 NeedsLoad 走一次刷新。搜索提交键
// 仍然每次都显式刷新，不经过这里。
func (a *App) openSearchDock() {
	if strings.TrimSpace(a.Query) == "" {
		return
	}
	a.DrawerBack = ""
	a.Drawer = DrawerSearch
	a.ensureListLoaded(DrawerSearch)
}

func (a *App) runSearch() {
	if a.Query == "" {
		return
	}
	// 粘贴的是 B 站视频链接就直接打开它，不走搜索。
	if strings.Contains(a.Query, "bilibili.com/video/") && a.Act.UrlJump != nil {
		a.Act.UrlJump(a.Query)
		return
	}
	if a.Act.Search == nil {
		return
	}
	a.Drawer = DrawerSearch
	a.Act.Search(a.Query)
}

// sectionButtons 是药丸右侧的四个内容入口（原版 .home-global-actions）：
// 动态 / 热门与推荐 / 收藏 / 历史，点开对应的分区抽屉。
func (a *App) sectionButtons() {
	ui.Row().Style(style.Gap(4), style.NoShrink(true), style.Align(style.Center)).Children(func() {
		a.sectionButton("feed", "动态", iconFeed)
		a.sectionButton("popular", "热门与推荐", iconPopular)
		a.sectionButton("favorite", "收藏", iconFavorite)
		a.sectionButton("history", "历史", iconHistory)
	})
}

func (a *App) sectionButton(key, label string, ic *ui.SVG) {
	b := ui.ButtonBase().Key("nav-"+key).Style(style.Width(ToolButton), style.Height(ToolButton), style.Radius(ToolButtonR), style.Align(style.Center), style.Justify(style.Center)).Label(label).Tooltip(label)
	// 原版 .top-tool-btn：基态透明 + opacity .82 + 图标 #64748b；悬停铺白 .65、
	// 图标转 #0284c7、上浮 1px；按下缩到 .92。底色/图标色 0.18s、不透明度
	// 0.16s 淡入（topToolBgTo / topToolInk / topToolFade），不是瞬时切换。
	ap := app10()
	hov, prs := topToolSignals(b)
	selected := a.Drawer == key
	b.Expanded(selected)
	stateFor := func(h, p bool) topToolStyle {
		s := topToolStyleFor(topToolEntry, h, p)
		return a.Theme.topTool(s, selected, h, p)
	}
	s := stateFor(hov.Peek(), prs.Peek())
	topToolBgTo(b, s.Bg)
	topToolFade(b, s.Opacity)
	updateAnim := func(_, _ bool) {
		s := stateFor(hov.Peek(), prs.Peek())
		topToolBgUpdate(ap, b, s.Bg)
		topToolFadeUpdate(ap, b, s.Opacity)
	}
	ui.Watch(func() bool { return hov.Get() }, updateAnim)
	ui.Watch(func() bool { return prs.Get() }, updateAnim)
	a.Theme.topToolLighting(b, topToolEntry, selected, true)
	topToolPose(b)
	// 图标带自己的 Key：topToolInk 的颜色动画通道按元素区分，否则一排入口键
	// 共用一条通道，悬停一个时其余键的颜色会把目标值顶掉。
	b.Children(func() {
		icon := ui.Icon(ic).Key("nav-ink-"+key).Style(style.Width(18), style.Height(18))
		topToolInk(icon, s.Ink)
		updateInk := func(_, _ bool) {
			topToolInkUpdate(ap, icon, stateFor(hov.Peek(), prs.Peek()).Ink)
		}
		ui.Watch(func() bool { return hov.Get() }, updateInk)
		ui.Watch(func() bool { return prs.Get() }, updateInk)
	})
	// 原版 `.top-tool-btn:focus-visible`：`outline: 2px solid rgba(14,165,233,.45);
	// outline-offset: 2px`。
	focusOutline(b, ToolButtonR, focusSky45)
	b.OnClick(func() {
		a.openSection(key)
	})
}

// openSection 打开某个分区的抽屉；只有这个抽屉自己的上下文变了、或首页还
// 没成功加载过才拉第一页。再点一次同一个入口就关掉。
//
// 不能再用全局 a.Section 判断「换了分区」：A → B → A 时全局下标一定变了，
// 但 A 的 List 里已经保留了离开时的卡片、页码与滚动位置，重拉会把它们丢掉。
// 每个固定抽屉只记最后一次上下文（tab / 收藏夹等），不做多份历史。
func (a *App) openSection(key string) {
	if a.Drawer == key {
		a.closeDrawer()
		return
	}
	a.Section = SectionIndex(key)
	// 打开的是**列表**抽屉：没有「上一层」可言，把可能残留的来源清掉
	//（issue #37 ①：DrawerBack 只在选集这一层有意义）。每帧开头的
	// 不变量（Shell）兜底，这里显式清是为了同一帧内就正确。
	a.DrawerBack = ""
	a.Drawer = key
	a.ensureListLoaded(key)
}

// ensureListLoaded 只在列表需要第一页时触发统一刷新入口。普通已初始化
// 列表（同一上下文）保持原样，滚动位置 / 页码 / 卡片都不会被 ResetScroll。
// 播放列表是本地数据，没有网络第一页，不参与。
func (a *App) ensureListLoaded(key string) {
	if key == DrawerPlaylist || a.Act.Reload == nil {
		return
	}
	if a.ListFor(key).NeedsLoad(a.ListContext(key)) {
		a.Act.Reload()
	}
}

// userButton 是药丸最右端的圆形头像（原版 .home-user-button，36px）：
// 点击登录；已登录时显示头像。
func (a *App) userButton() {
	t := a.Theme
	// 圆形头像键：半透明填充 + 白边 + 两态投影（原版 .home-user-avatar 无
	// backdrop-filter，但常态有 0 6px 16px 的墨色投影、悬停上浮并转蓝调投影）。
	// 文案与原版一致：未登录是「登录账号」，已登录是「切换登录账号」（aria-label），
	// title 分别提示「点击登录账号」/「点击登录其他账号」。
	// TODO(mygo 1.0): .Background(style.Hex("#ffffff").Alpha(0.32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(style.Hex("#ffffff").Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key("user").Style(style.Width(AvatarSize), style.Height(AvatarSize), style.Radius(RadiusPill), style.Align(style.Center), style.Justify(style.Center), style.Overflow(style.Clip), style.Background(style.Hex("#ffffff").Alpha(0.32)), style.BorderWidth(1), style.BorderColor(style.Hex("#ffffff").Alpha(0.55))).
		Label(pick(a.LoggedIn, "切换登录账号", "登录账号")).
		Tooltip(pick(a.LoggedIn, "点击登录其他账号", "点击登录账号"))
	if t.Mode == "dark" {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(t.GlassHover), style.BorderWidth(1), style.BorderColor(t.GlassBorder))
	}
	avatarShadow(b)
	avatarLift(b)
	b.Children(func() {
		// 头像一直挂在药丸最右端（抽屉开着时也可见），每帧重申「常驻」，
		// 免得被抽屉里一轮封面抓取挤出 LRU 后重抓（表现为头像不定期闪动）。
		a.Images.Retain(a.Face, imagecache.WidthAvatar)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if bmp := a.Images.Bitmap(a.Face, imagecache.WidthAvatar); bmp != nil {
			ui.Image(bmp).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
		} else if !a.LoggedIn {
			// 未登录：画一枚**描边人形图标**（iconPerson，与界面其它图标同一套
			// 自绘语言）。
			//
			// 此前是手绘的实心剪影（原版 HeroUI Avatar 的 fallback 形状）：头与
			// 肩之间空出 8px、肩部又撞满圆框下缘，用户 2026-11-10 说「剪切之
			// 后更丑」，换成图标。它是**子元素**，所以头像键的 `Clip()` 直接
			// 把他裁进正圆（自己 Draw 的元素不受 Clip 影响，别再画回去）。
			// TODO(mygo 1.0): .TextColor(t.Faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconPerson).Style(style.Width(20), style.Height(20), style.TextColor(t.Faint))
		} else {
			// TODO(mygo 1.0): .TextColor(t.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(avatarInitial(a.UName)).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(t.Muted))
		}
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	b.OnClick(func() {

		if a.Act.Login != nil {
			a.Act.Login()

		}

	})
	// 原版 `.home-user-button:focus-visible`：`outline: 2px solid
	// var(--studio-blue); outline-offset: 3px`。
	focusOutline(b, RadiusPill, focusStudioWide)
}

// avatarInitial 是已登录但头像还没就绪时显示的字（用户名首字）。未登录不
// 走这里：未登录画的是描边人形图标（见 userButton 与 iconPerson），从前
// 未登录 UName 为空会画出一个 "?"。
func avatarInitial(name string) string {
	for _, r := range name {
		return string(r)
	}
	return "?"
}
