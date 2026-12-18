package view

import (
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/vst93/bili-fm/app/internal/imagecache"
)

// Shell 画出整个主窗口。
//
// 布局与原版一一对应（globals.css 的尺寸标在注释里）：
//
//	标题栏 36px     .app-title-bar（品牌居中，窗口按钮靠右）
//	主区   1fr      .home-stage（上：搜索药丸；下：封面圆盘 + 视频信息）
//	播放栏 56px     #player（单行）
//	抽屉   覆盖层   [data-slot="wrapper"] > section（底部滑入）
//
// Shell 是主窗口的 Content。
//
// 1.0 迁移桥：视图从「每帧重跑」改成了保留模式（只构建一次），而本应用的整体
// 架构仍是 0.11 的即时模式语义（状态存在 App 字段里、每帧读取、按钮回调改状态
// 后靠下一帧重新构建体现）。这里用 ui.OnFrame 每帧递增一个版本信号，再以
// ui.Dynamic 驱动 shellBody 每帧重建，保持迁移前（0.11）的渲染语义不变；
// 需要 1.0 原生动画的地方（AnimateTo/AnimateColor 等）改用应用级
// *ui.Animated 值，见 App.animFloat 等辅助方法。
func (a *App) Shell() {
	// 唱片跟着进度版本信号转：引擎心跳不再整窗重建（见 progresslive.go），
	// 目标角改由这个 Watch 往前推（视图构建体之外注册一次）。
	a.watchProgressForDisc()
	// 全局快捷键在每帧重建体**之外**注册一次：每帧重挂要新建十来个 shortcut
	// 与清理闭包（实测 ~300 allocs/帧，抽屉滚动时全在热点上）。回调闭包捕获
	// 的是 *App、读的是调用时的字段，注册一次即可（迷你模式共用同一组）。
	a.shortcuts(ui.Current().Root())
	// 卡片矩形快照每窗口注册一次（同 shortcuts）：ui.AfterFrame 在每帧布局
	// 与呈现之后读 Element.Bounds。视图每帧重建时元素句柄下一帧就退休了，
	// 悬停的几何判定（cardHovered）只能读这份布局后的快照。
	a.watchCardBounds()
	PerFrameBodyFor(a, a.shellBody)
}

// shellBody 是主窗口的每帧构建体（原 Shell 的实现，由 Shell 的 Dynamic 驱动）。
func (a *App) shellBody() {
	// 供没有 App 接收者的 Theme 辅助函数取动画通道（见 bridge10.go）。
	bridgeApp = a
	// 先记下框架报的「窗口什么都没显示」（mygo 0.8.0 的 Context.WindowHidden）。
	// **必须在 Background 提前返回之前**：框架的规矩是「视图在隐藏时构建一次、
	// 重新显示时再构建一次，从它第一次问这个状态开始」。在这里问，隐藏/重现
	// 各有一帧构建，后台轮询就能准确地停下来/恢复；放在返回之后就永远不会被问。
	c := ui.Current()
	// TODO(mygo 1.0): c.WindowHidden() returns a ui.Reader[bool] in 1.0: read it with Get in a binding to follow it
	a.noteHidden(c.WindowHidden().Get())
	// 窗口什么都没显示（最小化 / 隐藏到托盘 / 在别的 Space / 被别的窗口盖住）：
	// **整棵树都不建**。框架本来就会把不可见窗口的绘制 hold 住（ui/runtime.go 的
	// next/holdFrame），所以省下的是「建树」这一笔 —— 实测不可见时一帧 1.02ms
	//（可见时 21.97ms），而这 1ms 是纯浪费：画出来的东西没人看。
	//
	// 为什么把 `WindowHidden` 也并进来（用户 2026-11-11 的要求「看不见就别渲染」）：
	// `a.Background` 只在 OnHide/OnMinimize 时置位，而**被别的窗口盖住、切到别的
	// 桌面**这些情况只有框架的 WindowHidden 知道。两者都是「没人看」。
	//
	// 恢复显示时框架会再构建一次（它在第一次问 WindowHidden 的那一帧之后，
	// 每次状态翻转都重建），所以这里提前返回不会让界面停在旧内容上。
	if a.Background || a.WindowHidden {
		return
	}
	// 图片缓存的「常驻」标记按帧登记：先清掉上一帧的，再由本帧的 Retain
	// 重新登记。否则每换一集/换一个 UP 都会永久钉住一张头像 + 一个 key，
	// 长时间播放后缓存 LRU 失效、内存只涨不落（见 imagecache.BeginFrame）。
	// 测试桩不实现该方法时跳过。
	if f, ok := a.Images.(interface{ BeginFrame() }); ok {
		f.BeginFrame()
	}
	// DrawerBack 只在「选集」这一层有意义：一旦当前抽屉不是选集，残留的来源
	// 必须清掉。放在每帧开头统一收口，是因为 drawer 的关闭路径不止一条
	// （关闭键 / Esc / 点遮罩 / 下滑关闭 / 装配层 playIndex / search 清空…），
	// 漏掉任何一条都会让下一次从主区打开选集时错误地长出「返回上一层」，
	// 点了还会跳到那个早就不相关的列表（issue #37 ①）。
	if a.Drawer != DrawerParts {
		a.DrawerBack = ""
	}
	// 卡片句柄表只保留本帧渲染过的卡：换抽屉 / 长列表滚动后旧键不再累积。
	if len(a.cardRects) > len(a.cardRectUsed) {
		for k := range a.cardRects {
			if !a.cardRectUsed[k] {
				delete(a.cardRects, k)
				delete(a.cardBounds, k)
			}
		}
	}
	clear(a.cardRectUsed)
	// 抽屉换了：上一屏的封面位图已经不在界面上，通知主程序主动回收。
	// 只在这里比较、不在后台 goroutine 里轮询界面字段（见 OnDrawerChange）。
	if a.Drawer != a.drawerWatched {
		a.drawerWatched = a.Drawer
		if a.OnDrawerChange != nil {
			a.OnDrawerChange()
		}
	}
	// 桌面的两个无障碍偏好叠在时段令牌之上，源序是 reduced-transparency 在前、
	// contrast 在后（见 withPreferences）。只在状态真的变了的那一帧重推整份主题
	//（withPreferences 幂等），避免每帧无谓地写共享状态。
	hc := c.Preferences().HighContrast
	rt := a.ReducedTransparency()
	if hc != a.Theme.HighContrast || rt != a.Theme.ReducedTransparency {
		a.setTheme(a.refreshAppearance(a.Theme.withPreferences(hc, rt), a.Theme.Transparency))
	}
	if a.Mini {
		a.MiniShell()
		return
	}
	t := a.Theme
	c.SetTheme(t.uiTheme())
	a.drainToasts()
	c.Root().Style(style.Background(style.Transparent))

	// 背景：时段渐变 + 方向光晕 / 时段光罩（#root::before/::after 一块烘图）
	// + 当前封面的氛围光（原版 #root 的 --liquid-backdrop、#root::before /
	// ::after、.app-shell::before / ::after）。
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		a.backdrop()
		a.lightField()
		a.ambient()
	})

	// 前景浮在背景之上。
	ui.Column().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		a.titleBar()
		a.homeStage()
		// 播放栏整条贴底、不占流式布局：原版 #player 是 position: fixed，
		// 主区（homeStage）因此能往下探进它背后。见 homeStage 的高度说明。
		ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0)).Children(func() {
			a.playerBar()
		})
		a.drawer()
		a.modal()
		a.toastViewport()
	})
}

// backdrop 铺窗口背景：原版 `#root` 的 `background: var(--liquid-backdrop)` ——
// 一条 **165° 的多停靠点**线性渐变，整块一次铺满（见 backdrop.go 的说明）。
func (a *App) backdrop() {
	alpha := a.Theme.backgroundOpacity()
	period := a.Theme.Period
	if a.Theme.Mode == "dark" {
		period = darkBackdropPeriod(period)
	}
	// TODO(mygo 1.0): .Opacity(alpha) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	period.Fill(ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.Opacity(alpha)))
}

func darkBackdropPeriod(p Period) Period {
	return Period{Angle: p.Angle, Stops: []gradStop{
		{0, style.Hex("#08111f")}, {0.28, style.Hex("#101d31")},
		{0.55, style.Hex("#17253b")}, {0.78, style.Hex("#0d192b")}, {1, style.Hex("#07101c")},
	}}
}

// titleBar 是标题栏（.app-title-bar）：高 36，品牌居中，右侧依次是
// 「切换到迷你模式」入口、隐身开关，以及（非 macOS）自绘的最小化/关闭键。
//
// 窗口控件：macOS 走原生红绿灯（mygo 的 TitleBarHidden，与旧版的
// decorations + Overlay 一致），`c.TitleBar()` 给出它们占的宽高，两边留出来
// 就不会被压住，同时保持品牌落在窗口正中；Windows / Linux 主窗是 Frameless
// （见 main.go 的 WindowOptions），没有原生 caption，`tb.Right == 0`，下面
// 那个分支画出与原版 `.app-title-bar-btn` 逐值对齐的两颗键。
//
// 与原版的 Linux 差异：原版 Tauri 在 Linux 上不提供迷你模式（webkit2gtk 的
// 无边框窗口改不了尺寸），所以在那里不画迷你入口；mygo 的 Linux 后端直接驱动
// GTK（gtkWindowResize），运行时改尺寸正常，所以三平台都画（见 miniEntryButton）。
func (a *App) titleBar() {
	c := ui.Current()
	t := a.Theme
	// TODO(mygo 1.0): c.TitleBar() returns a ui.Reader[ui.TitleBar] in 1.0: read it with Get in a binding to follow it
	tb := c.TitleBar().Get()
	bar := ui.Row().Style(style.Width(style.Fill), style.Height(TitleBarHeight), style.NoShrink(true), style.Padding(0, 16), style.Align(style.Center)).DragWindow()
	// hover-to-reveal（原版 .app-title-bar 的 :hover / :focus-within）：鼠标落在
	// 标题栏上、或里面的控件拿到焦点，整条才从 .32/.7 亮到 .82/1，并浮出顶沿投影
	// 与一层白玻璃。
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	child, brand, edge, wash := titleBarReveal(elHovered(bar, "shell.go:171") || bar.FocusWithin())
	// 品牌在窄窗隐藏（原版 titleBar.tsx：windowWidth <= 600 时 display:none）。
	// 元素本身仍建出来（只不填子节点）——mygo 的元素 id 由「父 id + 已建子元素
	// 个数」决定，少建一个兄弟会让后面的迷你入口换 id、丢掉悬停/焦点状态。
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w := c.Size().Get().Width
	showBrand := titleBarShowsBrand(w)
	bar.Children(func() {
		// ::before / ::after 是绝对定位的两层贴边渐变，画在子元素之下
		//（原版 z-index 0 < 子元素 1），高度是标题栏的 170% / 140%，往下淡出。
		//
		// 两层都**无条件**建出来（静息时白玻璃那层 opacity 0、整棵子树不绘制）：
		// mygo 的元素 id 由「父 id + 已在建的子元素个数」决定，少建一个兄弟会
		// 让它后面所有兄弟换 id —— 焦点/悬停/动画状态会跟着丢。原版 CSS 里这两层
		// 也是常驻的（只是 opacity 0）。
		titleBarLayer("tb-edge", titleBarEdgeStops, TitleBarHeight*1.7, edge)
		titleBarLayer("tb-wash", titleBarWashStops, TitleBarHeight*1.4, wash)
		mac := viewGOOS == "darwin"
		// 品牌：macOS 居中（红绿灯在左），Windows/Linux 靠左 + 设置在旁
		// （原版 .title-bar-brand 的 isMac 分支）。≤600px 时隐藏（原版如此）。
		//
		// 整块走 .title-bar-brand 的 .7/1，而不是外层子元素的 .32/.82；
		// 设置按钮在品牌里面（原版 DOM 如此），所以也跟着 .7/1。
		brandBox := func(grow, settings bool) {
			box := ui.Row().Style(style.Align(style.Center))
			// `.title-bar-brand` 的不透明度（.70 ↔ 1）跟着 `> *` 那条 transition
			// 一起走 0.24s。
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			box.Style(ui.LiveOpacity(titleBarFadeLive(box, "tb-brand", brand)))
			if grow {
				// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
				box.Style(style.Grow(1))
			} else {
				// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
				box.Style(style.Shrink(0))
			}
			box.Children(func() {
				if !showBrand {
					return
				}
				if Logo != nil {
					ui.Image(Logo).Style(style.Width(24), style.Height(24))
				}
				// 原版 `text-sm`（14px），字重继承 `.app-title-bar { font-weight: 500 }`
				// （品牌 <span> 与「设置」<button> 都在这条规则下，两边同一个 500）。
				// 此前品牌写 600、设置钮默认 400：`#settings-entry` 与品牌同字号却差
				// 两级字重，CJK 字形的墨迹落点被拉低 1~1.5px，摆在同一行里看上去
				// 「设置钮往下沉」（用户报的 Linux 上标题栏没对齐）。两边统一 500。
				// TODO(mygo 1.0): .TextColor(t.Ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("bili-FM").Style(style.FontSize(14), style.FontWeight(style.Weight(titleBarFontWeight)), style.TextColor(t.Ink))
				if settings {
					a.settingsButton()
				}
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if mac {
			// TODO(mygo 1.0): .Width(tb.Left) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(tb.Left), style.NoShrink(true))
			ui.Box().Style(style.Grow(1))
			brandBox(false, false)
			ui.Box().Style(style.Grow(1))
		} else {
			// TODO(mygo 1.0): .Width(tb.Left) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(tb.Left), style.NoShrink(true))
			brandBox(false, true)
			ui.Box().Style(style.Grow(1))
		}
		actions := ui.Row().Style(style.Gap(4), style.NoShrink(true), style.Align(style.Center))
		// `.app-title-bar > *` 的不透明度（.32 ↔ .82）走 0.24s 过渡。
		// 隐身键开启时给本行的静息不透明度加一个下限（见 tbIncognitoRestInk）：
		// 原版 `.app-title-bar > *` 静息只到 .32，而这一行现在**只装隐身键**，
		// .32 会把「开着」的状态压得几乎看不出（用户明确要求状态一眼可见）。
		// 关闭态不设下限——关着的隐身键本就该安静地退到背景里。
		childTarget := child
		if a.Incognito && childTarget < tbIncognitoRestInk {
			childTarget = tbIncognitoRestInk
		}
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		actions.Style(ui.LiveOpacity(titleBarFadeLive(actions, "tb-child", childTarget)))
		actions.Children(func() {
			// 迷你模式入口（原 #switch-window-mode，ZoomInternal 图标）：用户
			// 2026-10-18 要求「看看 Linux 下能不能恢复迷你模式」。原版 Tauri 在
			// Linux 禁用迷你模式，因为 webkit2gtk 的无边框窗口**无法在运行时改尺寸**；
			// mygo 的 Linux 后端是直接驱动 GTK（internal/linux 的 gtkWindowResize /
			// gtkWindowSetDefaultSize），运行时 SetSize 正常生效，所以这个限制在
			// 原生版不存在——三平台都能进迷你模式。
			//
			// 形态对齐原版：30×30、图标 15px、常态透明 + 图标 72%，悬停玻璃底 +
			// 图标转蓝，按下 scale(.94)（`.app-title-bar-btn` 那套）。
			a.miniEntryButton()
			// 隐身模式开关放在这里（右侧动作区，**一切平台、一切窗宽都常驻**）：
			// 它会影响所有列表/播放的云端进度同步，用户明确否掉了「藏在设置菜单/
			// 历史抽屉二级入口」的方案，要求常驻可见、一次点击可达、状态一眼可见。
			// actions 行每帧无条件建出（不像品牌行会在 ≤600px 隐藏），且它就在
			// 原生窗口控件左侧，位置稳定、不易误触。
			a.incognitoToggle()
		})
		// 自绘窗口控件（最小化 / 关闭）：原版 titleBar.tsx 在**非 macOS** 上始终
		// 自绘这两颗键（Tauri 的 decorations:false，前端 .app-title-bar-actions
		// 里的 #wds-handle-group）。主窗在 Windows / Linux 上是 Frameless，
		// `tb.Right` 恒为 0，所以两颗键总会画出来 —— 既修掉了「Wayland 下合成器
		// 不给原生按钮 → 关闭/最小化消失」（用户 2026-10-17 报告 ③），也修掉了
		// 「Windows 的 DWM caption 键样式与原版对不上」（用户 2026-10-18 晚间 ①）。
		// 判据保留 `tb.Right <= 0`：万一某个平台仍有原生控件占位（macOS 以外的
		// 隐藏标题栏窗口），也不重复画。
		//
		// 这里**故意不参考** mygo 0.8.0 的 `Theme.WindowButtons`（桌面自己的标题栏
		// 里有哪些窗口键）：Linux 平铺合成器（Hyprland / Sway）自己装饰窗口、
		// 该 API 会返回「一个键都没有」，但我们的窗口是 `Frameless` —— 合成器
		// 根本不提供标题栏，跟着不画就等于**重新引入**用户 2026-10-17 报告 ③
		// 的回归（「Wayland 下合成器不给原生按钮 → 关闭/最小化消失」）。
		// 无边框窗口必须自绘这两颗键，决定权不在桌面布局上。
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !mac && tb.Right <= 0 {
			// 间距/内边距逐值对齐原版 #wds-handle-group（titleBar.tsx:411）：
			// `flex items-center gap-1 px-1 py-0.5` —— Tailwind gap-1 = 4px、
			// px-1 = 左右各 4px、py-0.5 = 上下各 2px。此前写的是 Gap(1)（1px）
			// 且没有 px-1，两颗键几乎贴在一起、右侧也比原版少 4px。
			wc := ui.Row().Style(style.Gap(tbWinCtrlGap), style.Padding(tbWinCtrlPadY, tbWinCtrlPadX), style.NoShrink(true), style.Align(style.Center))
			// 组高 = 键 30 + py-0.5 4 = 34（下边框 1px 由框架画在高度之外，
			// 合计 35 —— 与原版内容撑高同值）。36px 的栏里居中后上下各留 0.5。
			// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
			wc.Style(style.Height(tbWinCtrlSize + 2*tbWinCtrlPadY))
			titleBarCtrlTray(wc, trayRadius())
			// 与 actions 行同一层探用 titleBarFade 走 0.32 ↔ 0.82 的
			// hover-to-reveal（原版 `.app-title-bar > *`）；按钮自身那层
			// 0.72 ↔ 1 由 titleBarButtonStyle 给（`.app-title-bar-btn`）。
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			wc.Style(ui.LiveOpacity(titleBarFadeLive(wc, "tb-wc", child)))
			wc.Children(func() {
				a.windowControlButton("tb-min", "最小化", iconMinus, false, func() {
					if a.Act.Minimize != nil {
						a.Act.Minimize()
					}
				})
				a.windowControlButton("tb-close", "隐藏窗口", iconClose, true, func() {
					// 原版关闭键调 hide_window（隐藏到托盘），不是退出应用——
					// 与 mygo 的 OnClose（关窗=隐藏到托盘）同一条路径。
					if a.Act.HideWindow != nil {
						a.Act.HideWindow()
					}
				})
			})
		} else {
			// TODO(mygo 1.0): .Width(tb.Right) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(tb.Right), style.NoShrink(true))
		}
	})
}

// titleBarLayer 画 .app-title-bar 的 ::before / ::after 那一层：绝对定位、贴住
// 标题栏左右与顶沿、比标题栏高（原版 170% / 140%），整层乘 opacity 后往下淡出。
//
// 整棵子树（含分带）都要 PassThrough：它们盖在标题栏按钮之上，只要有哪一层
// 参与命中测试，标题栏里按下的就是它（或者它的祖先 —— 带 DragWindow 的那一行），
// 按钮就再也点不到了。
func titleBarLayer(key string, stops []gradStop, height, opacity float32) {
	titleBarLayerFn(key, stops, height, opacity)
}

// titleBarLayerFn 是 titleBarLayer 的实际绘制（测试可换成旧的「4 条带拼法」）。
var titleBarLayerFn = func(key string, stops []gradStop, height, opacity float32) {
	box := ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Height(height)).PassThrough(true)
	// 整层的不透明度走 0.24s 过渡（原版 `transition: opacity 0.24s ease`），
	// 鼠标进出标题栏时白玻璃与顶沿投影是淡入淡出，不是硬切。
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	box.Style(ui.LiveOpacity(titleBarFadeLive(box, key, opacity)))
	// 一条**多停靠点**渐变整块铺满（`ui.LinearGradient.Stops`），不再按 4 条
	// 等高带拼。180° 纯垂直下拼法的误差本来就小（实测最坏 2 灰阶，因为渐变线
	// 与带边垂直，逐带重投影只在带内保留比例），但两处 135° 的同类层误差达
	// **38 灰阶 / 0.68 alpha**（见 dialogSheen / loginSheen），所以统一走真停靠点：
	// 一处写法、一处测试口径，也就不再有「某个角度下才出问题」的暗礁。
	box.Children(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), ui.GradientFill(ui.LinearGradient{Angle: 180, Stops: gradStops(stops)})).PassThrough(true)

	})
}

// settingsIconSize 是标题栏设置键里齿轮图标的边长（原版那枚是 14px 的文字，
// 图标取同一视觉重量的一档）。
const settingsIconSize float32 = 16

// settingsIconPadX 是设置键键面的左右内边距：键面 = 16 + 2×6 = 28 宽，与 28 高
// 一起构成方形键面（原版按钮高 28）。
const settingsIconPadX float32 = 6

// settingsIconNudge 是齿轮图标的**光学**上移量（DIP）。
//
// 图标居中在 28 高的键面上，而齿轮图形的墨迹在 48 画布里偏下（外圈 4..44、
// 中心 24 略低于几何中心），直接居中会比左侧品牌名低约 1.5px。品牌名是拉丁
// 文本（内置 Inter，三平台度量一致），所以这个位移可以按它标定 —— 无头实测
// 四档缩放下与品牌墨迹中心的残差 ≤0.5px（此前文字版按本机中文字体钉死位移，
// 换平台就漂，正是用户报的「设置键没对齐」）。
const settingsIconNudge float32 = 0.75

// settingsButton 是标题栏里的「设置」下拉（原版非 macOS 平台的 #settings-entry）：
// 关于应用 / 快捷键 / 检查更新 / 退出应用。它是 .title-bar-brand 的子元素，所以
// 跟着品牌的不透明度走（由外层 brandBox 施加），自己不再设 opacity。
//
// 原版 Tailwind 类：`hover:bg-gray-200 px-2 py-1 rounded transition-colors
// text-sm ml-2` —— px-2/py-1（8/4）、rounded（4px）、text-sm（14px）、ml-2（8px）；
// 悬停底色被 `.app-title-bar button:hover { … !important }` 顶成 --glass-bg-hover。
//
// 下拉面板不是系统菜单，是原版手搓的液态玻璃面板（见 settingsMenu）。
func (a *App) settingsButton() {
	t := a.Theme
	// 键面按图标尺寸收窄：原版那枚是文字「设置」（px-2 撑出宽度）。改用齿轮后
	// 内容只有一枚 16px 图标，左右再各留 8px 就比原版宽出一截，和品牌名的间距
	// 也跟着变大。给一个方形键面（28×28，与原版按钮高度一致）。
	b := ui.ButtonBase().Key("settings").Style(style.Height(28), style.Padding(0, settingsIconPadX), style.Radius(4), style.Margin(0, 0, 0, 8), style.Align(style.Center), style.Justify(style.Center)).Label("设置").Tooltip("设置")
	// 原版 #settings-entry 是 `aria-haspopup="menu" aria-expanded={showMenu}` 的
	// button：无障碍上是一个「打开菜单、当前是否展开」的菜单键。mygo 对应
	// RoleMenuButton + Expanded(a.ShowSettings)（两者都让 Windows 给
	// ExpandCollapsePattern、macOS 读 AXExpanded）。
	b.Role(ui.RoleMenuButton).Expanded(a.ShowSettings)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	target := style.Transparent
	if elHovered(b, "shell.go:388") || a.ShowSettings {
		target = t.GlassHover
	}
	if reduceMotion() {
		b.Style(style.Background(target))
	} else {
		v := app10().elAnimColorLive(b, "tb-btn-bg", "", target, navIconBgAnim)
		b.Style(style.Background(func() style.Color { return v.Get() }))
	}
	// #settings-entry 也是 `.app-title-bar button`，同样有 ::after 那层三条
	// 阴影（悬停 0.18s 淡入 / 移开淡出）。此前原生版只换了底色、漏了这层高光。
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	titleBarBtnHighlight(b, false, elHovered(b, "shell.go:401"))
	// 原版 .app-title-bar button:hover 的左上角径向聚光（.settings-entry 也是
	// .app-title-bar 里的 button，按下换居中光）。
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if l, ok := titleBarBtnLight(elPressed(b, "shell.go:406"), elHovered(b, "shell.go:406")); ok {
		l.draw(b, 4)
	}
	b.Children(func() {
		// 齿轮图标，不再用文字「设置」。
		//
		// 原因（Windows 用户实测「设置键和左边的 logo / 应用名没对齐」）：文字
		// 「设置」是 CJK，主题字体栈里它回退到各平台**自己的中文界面字体**
		// （Windows 是 Microsoft YaHei、macOS 是 PingFang、Linux 是 Noto Sans
		// CJK），而品牌名 bili-FM 是内置 Inter 管的拉丁 —— 两种字体的墨迹在行盒
		// 里的落点天生差 1~2px，靠一个按本机实测钉死的常量（titleBarSettingsNudge）
		// 补，只能保证补它的那台机器对；换平台就是「设置往下沉」或「往上飘」。
		// 图标没有字体，它的盒子就是它的墨迹，三平台逐像素一致。
		//
		// 尺寸 16（IconPark 的 48 画布等比缩放：描边 4 → 1.33px），与品牌名同高
		// 一档；颜色取主题墨色，与文字一致。
		// TODO(mygo 1.0): .TextColor(t.Ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		ui.Icon(iconSetting).Style(style.Width(settingsIconSize), style.Height(settingsIconSize), style.TextColor(t.Ink), style.Translate(0, -settingsIconNudge))
	})
	// 点击开合（原版 toggleMenu）；面板由 PopoverBase 放进 Overlay，画在最上层。
	// TODO(mygo 1.0): this handler changes a.ShowSettings, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		a.ShowSettings = !a.ShowSettings
	})
	a.settingsMenu(b)
}

// windowControlButton 画出标题栏窗口控制区的一颗键（见 titleBar 的窗口控件分支）。
// close 为真时悬停图标转暖红（原版 `.app-title-bar button.app-title-bar-close:hover`
// 的 #e11d48 + 玫红底）。
func (a *App) windowControlButton(key, label string, ic *ui.SVG, close bool, fn func()) {
	a.windowControlButtonSized(key, label, ic, close, tbWinCtrlSize, 14, fn)
}

// titleBarCtrlTray 给窗口控制键组铺上原版 `#wds-handle-group` 的**内凹玻璃托盘**
// （globals.css:1913-1922，值见 theme.go 的 tbTrayBg / tbTrayBorder / tbTrayInk /
// tbTrayRim）：
//
//	background: rgba(255,255,255,.06);
//	border: 1px solid rgba(255,255,255,.18); border-top: 0;
//	border-radius: 0 0 var(--app-window-radius) var(--app-window-radius);
//	box-shadow: inset 0 2px 4px rgba(15,23,42,.08), inset 0 -1px 0 rgba(255,255,255,.12);
//
// 上边**没有**边框、上面两个角**不**圆：托盘是从窗顶挂下来的凹槽，不是一颗
// 浮起的键。radius 由调用点给（主窗与迷你窗共用 trayRadius() —— 两处本就是
// 同一套窗控按钮组，只有键尺寸不同）。
func titleBarCtrlTray(el ui.Element, radius float32) {
	// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	el.Style(style.Background(tbTrayBg), style.BorderWidth(0, 1, 1, 1), style.BorderColor(tbTrayBorder), style.Radius(0, 0, radius, radius), style.Shadow(
		style.BoxShadow{X: 0, Y: 2, Blur: 4, Spread: 0, Color: tbTrayInk, Inset: true},
		style.BoxShadow{X: 0, Y: -1, Blur: 0, Spread: 0, Color: tbTrayRim, Inset: true}))
}

// windowControlButtonSized 是 windowControlButton 的可调尺寸版：迷你模式的
// 标题栏只有 24px 高，原版 `body.mini-mode .app-title-bar #wds-handle-group
// .app-title-bar-btn` 把两颗键收到 20×20、图标 12（主窗是 30×30 / 14）。
// 除了尺寸，其余样式（悬停玻璃底 + 蓝图标、关闭键暖红、按压缩放、::after 三条
// 阴影、左上角聚光、焦点环）与主窗完全同一套。
func (a *App) windowControlButtonSized(key, label string, ic *ui.SVG, close bool, size, iconSize float32, fn func()) {
	t := a.Theme
	b := titleBarIconButton(key, label).Style(style.Width(size), style.Height(size))
	// 两颗键都是非开关的动作键，所以「激活」态传给 false；悬停/按下/聚焦由
	// titleBarButtonStyle + 下面两条覆写处理。
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	bg, ink, opacity, _ := titleBarButtonStyle(t, false, elHovered(b, "shell.go:478"), elPressed(b, "shell.go:478"), false)
	focus := b.FocusVisible()
	if focus {
		ink, opacity = t.Blue, 1
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if !elHovered(b, "shell.go:483") {
			bg = style.Transparent
		}
	}
	// 关闭键暖红悬停（原版特异度 (2,2,1) 且 !important，压过通用的悬停蓝）：
	// 图标 #e11d48、底色 rgba(225,29,72,.10)。
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if close && (elHovered(b, "shell.go:491") || elPressed(b, "shell.go:491")) {
		ink = style.Hex("#e11d48")
		bg = style.Hex("#e11d48").Alpha(0.10)
	}
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	b.Style(style.Background(bg), ui.LiveOpacity(opacity))
	if focus {
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		b.Style(style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: t.Highlight, Inset: true}))
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	titleBarBtnHighlight(b, false, elHovered(b, "shell.go:503"))
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if l, ok := titleBarBtnLight(elPressed(b, "shell.go:506"), elHovered(b, "shell.go:506")); ok {
		l.draw(b, RadiusSmall)
	}
	pressScale(b)
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(ic).Style(style.Width(iconSize), style.Height(iconSize), style.TextColor(ink))
	})
	focusOutline(b, RadiusSmall, focusGlow)
	b.OnClick(func() {
		fn()
	})
}

// miniEntryButton 是标题栏右侧的「切换到迷你模式」入口（原 #switch-window-mode）。
//
// 它曾被移除（`53f7cb5`，理由「浮窗应用不需要看似全屏的按钮」），但用户 2026-10-18
// 明确要求恢复 Linux 的迷你模式；且移除后迷你模式**完全无法从界面进入**
// （只剩 `--mini` 启动参数），所以本体恢复。
//
// 形态：30×30、图标 15px（原版 `<ZoomInternal size="15">`）、常态透明 + 图标 72%，
// 悬停玻璃底 + 图标转蓝，按下 scale(.94)。
func (a *App) miniEntryButton() {
	t := a.Theme
	b := titleBarIconButton("switch-mode", "切换到迷你模式")
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	bg, ink, opacity, _ := titleBarButtonStyle(t, false, elHovered(b, "shell.go:533"), elPressed(b, "shell.go:533"), false)
	focus := b.FocusVisible()
	if focus {
		ink, opacity = t.Blue, 1
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if !elHovered(b, "shell.go:538") {
			bg = style.Transparent
		}
	}
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	b.Style(style.Background(bg), ui.LiveOpacity(opacity))
	if focus {
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		b.Style(style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: t.Highlight, Inset: true}))
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	titleBarBtnHighlight(b, false, elHovered(b, "shell.go:550"))
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if l, ok := titleBarBtnLight(elPressed(b, "shell.go:553"), elHovered(b, "shell.go:553")); ok {
		l.draw(b, RadiusSmall)
	}
	pressScale(b)
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconMini).Style(style.Width(15), style.Height(15), style.TextColor(ink))
	})
	focusOutline(b, RadiusSmall, focusGlow)
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	b.OnClick(func() {

		if a.Act.SetMini != nil {
			a.Act.SetMini(true)

		}

	})
}

// titleBarIconButton 是标题栏右侧动作区里图标键的公共壳（尺寸/圆角/无障碍）。
func titleBarIconButton(key, label string) ui.Element {
	return ui.ButtonBase().Key(key).Style(style.Width(30), style.Height(30), style.Radius(RadiusSmall), style.Align(style.Center), style.Justify(style.Center)).
		Label(label).Tooltip(label)
}

// 氛围光的几何与取值（逐值抄 .app-shell::before / ::after）。
const (
	// `.app-shell::before { inset: -8%; transform: scale(1.03); opacity: .31 }`
	ambientInset   = float32(0.08)
	ambientScale   = float32(1.03)
	ambientOpacity = float32(0.31)
	// `.app-shell.texture-basic::before { filter: none; opacity: .35 }`
	// —— 「高级质感」关闭时去掉全窗滤镜，抬一点不透明度补偿观感。
	ambientOpacityBasic = float32(0.35)
	// 封面那层的 `background-size: 178% 156%; background-position: 50% 44%`。
	ambientCoverScaleW = float32(1.78)
	ambientCoverScaleH = float32(1.56)
	ambientCoverPosX   = float32(0.5)
	ambientCoverPosY   = float32(0.44)
	// 两条径向暗角的 `at 50% 46%`（形状尺寸由调用点给：::before 是
	// `ellipse 72% 62%`、::after 是 `ellipse 70% 64%`）。
	ambientVignetteCX = float32(0.5)
	ambientVignetteCY = float32(0.46)
	// ambientVignetteBake 是径向暗角位图的烘焙边长。暗角只有 3 个停靠点、
	// alpha 从 0 缓升到 .14，铺满整窗后每像素差不到 1/255 —— 256²（256KB/张）
	// 已经远超需要，不必用 cardglow 的 384²。
	ambientVignetteBake = 256
)

// 原版 .app-shell::before / ::after 的 background-image 各层，逐值抄录。
//
// 两个 `transparent 0%` 的起点写成**同色零 alpha**而不是 ui.Transparent：CSS 的
// 渐变插值走 premultiplied alpha，`transparent`（= rgba(0,0,0,0)）到
// rgba(241,245,249,.08) 之间颜色保持不变；框架的 Color.Mix 是直通 RGBA，用
// 黑色起点会在中段混出一层灰。
var (
	// ::before 第一层：`linear-gradient(180deg, rgba(255,255,255,.14),
	// rgba(255,255,255,.03) 58%, rgba(255,255,255,.12))`
	ambientBeforeSheenStops = []gradStop{
		{0, style.RGBA(255, 255, 255, 0.14)},
		{0.58, style.RGBA(255, 255, 255, 0.03)},
		{1, style.RGBA(255, 255, 255, 0.12)},
	}
	// ::before 第二层：`radial-gradient(ellipse 72% 62% at 50% 46%,
	// transparent, rgba(241,245,249,.08) 58%, rgba(241,245,249,.24))`
	ambientBeforeVignetteStops = []gradStop{
		{0, style.RGBA(241, 245, 249, 0)},
		{0.58, style.RGBA(241, 245, 249, 0.08)},
		{1, style.RGBA(241, 245, 249, 0.24)},
	}
	// ::after 第一层：`linear-gradient(180deg, rgba(248,251,255,.22),
	// rgba(248,251,255,.07) 34%, rgba(248,251,255,.09) 72%, rgba(248,251,255,.16))`
	ambientAfterSheenStops = []gradStop{
		{0, style.RGBA(248, 251, 255, 0.22)},
		{0.34, style.RGBA(248, 251, 255, 0.07)},
		{0.72, style.RGBA(248, 251, 255, 0.09)},
		{1, style.RGBA(248, 251, 255, 0.16)},
	}
	// ::after 第二层：`radial-gradient(ellipse 70% 64% at 50% 46%,
	// transparent, rgba(248,251,255,.05) 66%, rgba(248,251,255,.14))`
	ambientAfterVignetteStops = []gradStop{
		{0, style.RGBA(248, 251, 255, 0)},
		{0.66, style.RGBA(248, 251, 255, 0.05)},
		{1, style.RGBA(248, 251, 255, 0.14)},
	}
)

// 两条白洗光按整层不透明度预乘好（每帧只换一份现成取值，不再逐停靠点算）。
var (
	ambientBeforeSheen31 = ambientSheenGradient(ambientBeforeSheenStops, ambientOpacity)
	ambientBeforeSheen35 = ambientSheenGradient(ambientBeforeSheenStops, ambientOpacityBasic)
	ambientAfterSheenUI  = ambientSheenGradient(ambientAfterSheenStops, 1)
)

// ambientFadeAnim 是 `.app-shell::before { transition: opacity 0.45s ease }`：
// 「封面背景」/「高级质感」两个开关切换时，整层 ::before 的不透明度渐变到新值。
// CSS 的 `ease` = cubic-bezier(.25,.1,.25,1)。
var ambientFadeAnim = ui.Animation{
	Duration: 450 * time.Millisecond,
	Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1),
}

// 两条径向暗角各烘一张（进程内只烘一次；见 ambientVignetteBake 的尺寸说明）。
var (
	ambientBeforeVignetteBmp = sync.OnceValue(func() *ui.Bitmap {
		return radialGradientBitmapSized(ambientBeforeVignetteStops, ambientVignetteBake)
	})
	ambientAfterVignetteBmp = sync.OnceValue(func() *ui.Bitmap {
		return radialGradientBitmapSized(ambientAfterVignetteStops, ambientVignetteBake)
	})
)

// ambientSheenGradient 把停靠点的 alpha 乘 k（原版 `opacity` 是整层不透明度）。
//
// 逐层乘 alpha 与「整组先合成再乘」在数学上并不完全等价：两层白叠在一起时，
// 底色被多衰减了 (k-k²)·a1·a2（k=.31 时最大约 1.6 灰阶 / 255）。原版两层 alpha
// 都 ≤.24，这个差在实机上不可见，而换取的是「不加离屏合成层」——全窗离屏层
// 正是内存/带宽上最贵的一种画法。
func ambientSheenGradient(stops []gradStop, k float32) ui.LinearGradient {
	out := make([]ui.GradientStop, len(stops))
	for i, s := range stops {
		c := s.C
		c.A = uint8(float32(c.A)*k + 0.5)
		out[i] = ui.GradientStop{Color: c, At: s.At}
	}
	return ui.LinearGradient{Angle: 180, Stops: out}
}

// ambient 是「氛围光」：把当前封面铺满整窗、压到 31% 不透明度，再叠上原版
// .app-shell::before / ::after 的四层白 —— 这是 bili-FM 的视觉签名，所有玻璃
// 都浮在它上面。
//
// 原版还有 saturate(0.78) brightness(1.14) contrast(0.76) 与 filter: blur(20px)。
// 注意原版用的是 **filter**（作用于元素自身）而不是 backdrop-filter，所以原生版
// 没有理由为它留一个全窗 backdrop；这四步现在全部在 imagecache.gradeAmbient
// 里随封面烤进 64px 源图（blur 由「高级质感」开关决定），每帧只画一张图。
//
// 封面没加载好就什么都不画（imagecache 未命中返回 nil），所以切歌时不会先闪
// 一下空白 —— 旧版为此专门做了「先预载、后换源」。
//
// 两个开关的过渡（此前漏了）：原版 `.app-shell::before` 带
// `transition: opacity 0.45s ease`，所以「封面背景」关掉时那层是 0.45s 淡出、
// 「高级质感」关掉时 .31→.35 也是渐变的；原生版此前是 `if !a.Ambient { return }`
// 直接当帧消失，用户点开关会看到整片背景「啪」地跳一下。
//
// 还有一层更隐蔽的差异：`.app-shell.ambient-off::before { opacity: 0 }` 只关
// **::before**，`.app-shell::after`（那一层整窗白洗光 + 径向暗角）在任何开关
// 组合下都照常铺 —— 原生版把 ::after 也一起关掉了，所以「封面背景」关闭后
// 整窗比原版干净一档（少了 ::after 的 .22→.16 白洗光）。现在 ::after 无条件画。
func (a *App) ambient() {
	// 目标不透明度就是 ::before 这一层的 opacity：常态 .31、texture-basic .35、
	// ambient-off 0（globals.css:1605 的组合选择器只为压过 texture-basic 的
	// 特异性，取值仍是 0）。
	target, sheen := ambientOpacity, ambientBeforeSheen31
	if !a.Premium {
		target, sheen = ambientOpacityBasic, ambientBeforeSheen35
	}
	if !a.Ambient {
		target = 0
	}
	box := ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).PassThrough(true)
	// 氛围光不透明度过渡走 paint-only 的持久动画值：DrawOver 读 Peek，
	// Effect 变化时 Repaint，过渡期间只重绘不重建整窗。
	opacityAnim := app10().elPoseAnim(box, "ambient", "", target, ambientFadeAnim)
	if reduceMotion() {
		opacityAnim.Jump(target)
	}
	opacity := opacityAnim.Peek()
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	box.Style(ui.LiveOpacity(a.Theme.backgroundOpacity()))
	if a.Theme.Mode == "dark" {
		opacity *= 0.3
	}
	// 关闭且已淡到 0：::before 什么都不画，也不必为它去拉封面。
	var bmp *ui.Bitmap
	if opacity > ambientVisible {
		// 氛围光要用**调过色**的那份（原版这一层带 saturate/brightness/contrast
		// 滤镜，见 imagecache.Ambient），拿不到就退回原图。
		bmp = a.Images.Ambient(a.coverURL(), imagecache.WidthAmbient, a.Premium)
		if bmp == nil {
			bmp = a.coverBitmap()
		}
		// 过渡途中不透明度不是 .31/.35 这两个定值，洗光要按当前值重新预乘
		// （ambientSheenGradient 就是干这个的）；稳态仍用缓存好的那两份，
		// 每帧不新增分配。
		if opacity != ambientOpacity && opacity != ambientOpacityBasic {
			sheen = ambientSheenGradient(ambientBeforeSheenStops, opacity)
		}
	}
	box.DrawOver(func(p *ui.Painter, box ui.Rect) {
		op := opacityAnim.Peek()
		if a.Theme.Mode == "dark" {
			op *= 0.3
		}
		if bmp != nil && op > ambientVisible {
			sh := sheen
			if op != ambientOpacity && op != ambientOpacityBasic {
				sh = ambientSheenGradient(ambientBeforeSheenStops, op)
			}
			ambientBefore(p, box, bmp, op, sh)
		}
		if a.Theme.Mode != "dark" {
			ambientAfter(p, box)
		}
	})
	ui.Effect(func() {
		opacityAnim.Get()
		box.Repaint()
	})
}

// ambientVisible 是「这一层还画不画」的阈值：淡出到 1/255 以下时像素差已经
// 归零，继续画只是白付一次全窗合成。
const ambientVisible = float32(0.002)

// ambientBefore 画 ::before：inset:-8% + scale(1.03) 的盒里三层（自下而上）：
// 封面图 → 径向暗角 → 白洗光，整组乘 opacity。
//
// 此前原生版只画了「封面图（Fill + Cover 裁切）+ 一层 .22→.14 的两停靠点线性
// 渐变」：::before 的两层与 ::after 的径向暗角**整层缺失**，::after 的线性渐变
// 又少了 34% / 72% 两个停靠点（中间本该更透，实际被压白一档，中段约差 20 灰阶）。
func ambientBefore(p *ui.Painter, box ui.Rect, bmp *ui.Bitmap, opacity float32, sheen ui.LinearGradient) {
	w, h := box.W, box.H
	// ::before 的盒：inset -8% 之后整体绕中心 scale(1.03)。
	hw := (w/2 + ambientInset*w) * ambientScale
	hh := (h/2 + ambientInset*h) * ambientScale
	pre := ui.Rect{X: box.X + w/2 - hw, Y: box.Y + h/2 - hh, W: 2 * hw, H: 2 * hh}
	p.Clip(pre, 0, func() {
		// 封面：`background-size: 178% 156%` + `background-position: 50% 44%`
		// （CSS 的定位公式是 offset = (盒 - 图) × 百分比，两轴都是负偏移）。
		// 旧版用 Fill + Fit(Cover) 是「等比放大后裁切」，纵向尺度与横向不同源，
		// 和原版的拉伸不一致（色块落点会偏）。
		iw, ih := pre.W*ambientCoverScaleW, pre.H*ambientCoverScaleH
		p.ImageRegion(bmp, ui.Rect{}, ui.Rect{
			X: pre.X + (pre.W-iw)*ambientCoverPosX,
			Y: pre.Y + (pre.H-ih)*ambientCoverPosY,
			W: iw, H: ih,
		}, ui.ImageOptions{Tint: style.RGBA(255, 255, 255, opacity)})
		paintAmbientVignette(p, pre, ambientBeforeVignetteBmp(), 0.72, 0.62, opacity)
		p.FillGradient(pre, sheen, 0)
	})
}

// ambientAfter 画 ::after：inset:0 的整窗两层（径向暗角 → 白洗光）。
// 原版这一层**没有** ambient-off 规则也没有过渡，任何开关组合下都照常铺。
func ambientAfter(p *ui.Painter, box ui.Rect) {
	paintAmbientVignette(p, box, ambientAfterVignetteBmp(), 0.70, 0.64, 1)
	p.FillGradient(box, ambientAfterSheenUI, 0)
}

// paintAmbientVignette 铺一条 `radial-gradient(ellipse <rx>% <ry>% at 50% 46%, …)`：
// 烘好的单位圆位图按椭圆的包围盒拉伸（ImageRegion 会逐像素双线性插值）。
// CSS 的百分比尺寸就是**半径**相对盒宽 / 盒高，所以半轴直接乘比例。
func paintAmbientVignette(p *ui.Painter, box ui.Rect, bmp *ui.Bitmap, rxPct, ryPct, opacity float32) {
	if bmp == nil || opacity <= 0 {
		return
	}
	cx := box.X + box.W*ambientVignetteCX
	cy := box.Y + box.H*ambientVignetteCY
	rx, ry := box.W*rxPct, box.H*ryPct
	p.ImageRegion(bmp, ui.Rect{}, ui.Rect{X: cx - rx, Y: cy - ry, W: 2 * rx, H: 2 * ry},
		ui.ImageOptions{Tint: style.RGBA(255, 255, 255, opacity)})
}

// homeStage 是标题栏与播放栏之间的主区（.home-stage）：
// 宽窗内边距 20 28 0 28；窄窗（≤680）12 16 0 16
// （原版 @media (max-width: 680px)）。
//
// **高度是「整窗 - 播放栏」，不是「整窗 - 标题栏 - 播放栏」**：原版
// `.app-main { height: calc(100vh - 36px) }` 同时带 flex-grow: 1，作为
// `.app-shell`（h-screen 的 flex 列）唯一子元素会被撑到整窗 —— 100% 于是等于
// 100vh，`.home-stage { height: calc(100% - 56px) }` = 100vh - 56。主区因此在
// 标题栏之下、又往播放栏底下探进标题栏那 36px。播放栏是 `position: fixed`，
// 本来就不占文档流，探进去的部分是主区自己的留白（now-playing 的 32px 底距），
// 不会真的被压住。
//
// 这一点决定右栏整块的落点：视频信息盒 366 固定高、在外层纵向居中，
// 主区高 544（600 窗）时盒顶 = 142，正好是原版截图里 UP 主行的位置；
// 少算标题栏那 36px（主区 508）会把整块顶上去 18px —— 用户实测反馈的
// 「UP 主离搜索框太近、右栏组件位置不对」就是这个。
// 对应地播放栏不再参与流式布局（Shell 把它整条套进贴底的 absolute 盒里）。
func (a *App) homeStage() {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	w, h := sz.Width, sz.Height
	l := homeLayoutFor(w)
	// TODO(mygo 1.0): .Height(h - PlayerBarHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(l.StagePadY) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Height(h-PlayerBarHeight), style.NoShrink(true), style.Padding(l.StagePadY, l.StagePadX, 0, l.StagePadX)).Children(func() {
		a.searchBar(l)
		a.nowPlaying(l)
	})
}
