package view

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// miniWidth / miniHeight 是迷你模式的窗口尺寸，与原版一致（400×155）。
// 原版 Tauri 在 Linux 上禁用迷你模式，因为 webkit2gtk 的无边框窗口无法在运行时
// 调整大小；mygo 的 Linux 后端直接驱动 GTK（gtkWindowResize / 改 default size），
// 运行时 SetSize 正常生效，所以三个平台都能用（入口见 titleBar 的 miniEntryButton）。
const (
	miniWidth  = 400
	miniHeight = 155

	// miniTitleBar 是迷你模式的标题栏高度；整窗 = 24 + 88 + 43 = 155。
	miniTitleBar = 24

	// 迷你模式标题栏的内边距（原版 `body.mini-mode .app-title-bar` 的
	// `padding: 0 10px`）。
	miniTitleBarPadX = 10
	// 迷你模式的两颗窗口键：原版 `body.mini-mode .app-title-bar
	// #wds-handle-group` 把按钮收到 20×20、图标 12、组内 padding 1px 3px
	// （主窗是 30×30 / 14 / px-1）。
	miniWinCtrlSize = 20
	miniWinCtrlIcon = 12
	miniWinCtrlPadX = 3
	miniWinCtrlPadY = 1
	miniInfoH       = 88
	miniPlayerH     = 43
	miniCover       = 64

	// 信息行（原版 #min-video-info：padding 6 12、gap 11、
	// grid-template-columns 64px minmax(0,1fr) 30px）的横向几何。
	miniInfoPadH  = 12
	miniInfoGap   = 11
	miniControlsW = 30

	// miniTitleWidth 是标题列的可用宽度：信息行宽 − 左右内边距 − 封面 −
	// 两处间距 − 窗口控制列。迷你窗定宽 400，所以这是个常数 —— 原版
	// .mini-title 的盒高由内容（折行数）决定，而自绘标题必须在**布局期**就知道
	// 折行数（折行数决定盒高），只能按这个常数预折。
	miniTitleWidth = miniWidth - 2*miniInfoPadH - miniCover - 2*miniInfoGap - miniControlsW

	// 原版 .mini-title：15px / 800 / line-height 1.25 / 两行截断。
	miniTitleSize       = 15
	miniTitleWeight     = 800
	miniTitleLineHeight = 1.25
)

var (
	miniTitleFont = fontOf(miniTitleSize, miniTitleWeight)
	// miniTitlePitch 由 textLineBox 算出（= 1.25 × 15 = 18.75），声明成 var
	// 便于无头测试换桩做反证（同 infoTitlePitch）。
	miniTitlePitch = func() float32 { h, _ := cjkTextLineBox(miniTitleSize, miniTitleLineHeight); return h }()
)

// MiniShell 是迷你模式的界面（原版 body.mini-mode）：
//
//	24px  标题栏（macOS 是原生红绿灯；Windows/Linux 是自绘的最小化 / 关闭）
//	88px  #min-video-info：64px 封面 + 标题/选集 + 右侧窗口控制
//	43px  #player：切曲 / 当前时间 / 进度 / 时长 / 音量
//
// 迷你模式保留原浅色渐变，并跟随全应用的主题与透明度。
func (a *App) MiniShell() {
	// 同 Shell：先记下框架报的隐藏状态（后台轮询据此暂停，见 state.go）。
	c := ui.Current()
	// TODO(mygo 1.0): c.WindowHidden() returns a ui.Reader[bool] in 1.0: read it with Get in a binding to follow it
	a.noteHidden(c.WindowHidden().Get())
	t := a.Theme
	c.SetTheme(t.uiTheme())
	a.drainToasts()
	c.Root().Style(s.Background(s.Transparent))

	// 背景：145° 线性渐变 + 左上偏蓝 / 右下偏绿两条径向光晕
	//（原版 body.mini-mode #root 的三层 background，见 minibg.go）。
	// TODO(mygo 1.0): .Opacity(t.backgroundOpacity()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Opacity(t.backgroundOpacity())).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if t.Mode == "dark" {
			darkBackdropPeriod(t.Period).Fill(ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)))
		} else {
			a.miniBackground()
		}
	})

	ui.Column().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// 标题栏：拖动 + 窗口控件。原版 mini 下 `.app-title-bar > *` 整条淡到
		// opacity 0，只有 `#wds-handle-group`（最小化 / 关闭）被单独恢复成可见
		// （globals.css:4759，mini 里收到 20×20 / 图标 12、组 padding 1px 3px）。
		// 主窗在非 macOS 上是 Frameless，迷你模式同样没有原生 caption——不画
		// 这两颗键的话，迷你窗只剩「切换到窗口模式」，没法直接关窗/最小化。
		// 标题栏那两层 hover-to-reveal 贴边**照旧**：`::before` 顶沿投影 .52 →
		// hover .78、`::after` 白玻璃洗层 0 → hover 1（`transition: opacity .24s`）。
		bar := ui.Row().Style(s.Width(s.Fill), s.Height(miniTitleBar), s.NoShrink(true), s.Padding(0, miniTitleBarPadX), s.Justify(s.End)).DragWindow()
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		_, _, edge, wash := titleBarReveal(elHovered(bar, "mini.go:100") || bar.FocusWithin())
		bar.Children(func() {
			// 两层**无条件**建出来（静息时白玻璃那层 opacity 0、整棵子树不绘制）：
			// mygo 的元素 id 由「父 id + 已在建的子元素个数」决定，少建一个兄弟会让
			// 它后面所有兄弟换 id（悬停/动画状态会跟着丢）—— 同主窗 titleBar 的注释。
			// 两层整棵子树都 PassThrough：它们盖在信息行之上，不能挡拖动与命中。
			titleBarLayer("mini-tb-edge", titleBarEdgeStops, miniTitleBar*1.7, edge)
			titleBarLayer("mini-tb-wash", titleBarWashStops, miniTitleBar*1.4, wash)
			// 窗口控件行（原版 #wds-handle-group 在 mini 里的几何：gap-1 = 4、
			// px-1 py-0.5 → 这里用原版 mini 覆写的 padding 1px 3px）。整行不参与
			// 命中（只有两颗键参与），空白处仍能拖窗。
			// 与主窗同一条判据：无边框窗口必须自绘这两颗键（**不**参考
			// Theme.WindowButtons —— 平铺合成器会返回「没有按钮」，而它们根本
			// 不提供标题栏，跟着不画就是用户 2026-10-17 报告 ③ 的回归）。
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if viewGOOS != "darwin" {
				// 托盘**贴着两颗键收尺寸**（Shrink(0)）：主窗那一排就是这种形态
				//（shell.go 的 wc）。此前这里写的是 `Grow(1).Justify(ui.End)`：
				// 托盘背景跟着整行铺开，几乎占满迷你窗宽度（用户 2026-11-10 报
				// 「缩小 / 关闭键的背景框没有限制住」）。靠外层的
				// `Justify(ui.End)` 把它推到右端即可。
				wc := ui.Row().Style(s.NoShrink(true), s.Gap(tbWinCtrlGap), s.Padding(miniWinCtrlPadY, miniWinCtrlPadX), s.Align(s.Center))
				// 同一层内凹玻璃托盘（原版 #wds-handle-group 在 mini 下只改 padding /
				// 键尺寸，背景与 inset 阴影不变）。高度 = 20 + 2×1 = 22，加上下边框
				// 1px 合计 23（原版内容撑高后同值，在 24px 的迷你标题栏里居中）。
				//
				// 圆角与主窗共用 trayRadius()：两处窗控按钮组是同一套实现，只有
				// 键尺寸不同（20/12 与 30/14）。此前迷你窗写死 0，于是底部是直角
				//（用户 2026-11-11 报「迷你窗两颗键所在的整体布局没有底部圆角」）。
				// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
				wc.Style(s.Height(miniWinCtrlSize + 2*miniWinCtrlPadY))
				titleBarCtrlTray(wc, trayRadius())
				wc.Children(func() {
					a.windowControlButtonSized("mini-min", "最小化", iconMinus, false, miniWinCtrlSize, miniWinCtrlIcon, func() {
						if a.Act.Minimize != nil {
							a.Act.Minimize()
						}
					})
					a.windowControlButtonSized("mini-close", "隐藏窗口", iconClose, true, miniWinCtrlSize, miniWinCtrlIcon, func() {
						if a.Act.HideWindow != nil {
							a.Act.HideWindow()
						}
					})
				})
			}
		})

		// 主体：封面 + 标题 + 选集 + 窗口控制。
		// 整行可拖动窗口（原版 #min-video-info 带 data-tauri-drag-region="deep"）。
		ui.Row().Style(s.Width(s.Fill), s.Height(miniInfoH), s.NoShrink(true), s.Padding(6, miniInfoPadH), s.Gap(miniInfoGap), s.Align(s.Center)).DragWindow().Children(func() {
			// TODO(mygo 1.0): .Background(s.Hex("#ffffff").Alpha(0.58)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(miniCover), s.Height(miniCover), s.NoShrink(true), s.Radius(10), s.Background(s.Hex("#ffffff").Alpha(0.58)), s.Shadow(s.BoxShadow{X:

			// 原版 #min-video-info-cover：box-shadow 0 10px 22px rgba(15,23,42,.16)，
			// 封面浮在迷你窗背景之上。
			0, Y: 10, Blur: 22, Spread: 0, Color: shadowInk.Alpha(0.16)}), s.Overflow(s.Clip)).Children(func() {
				// 封面缺失时退回 logo（原版 cover || "/logo.png"）——用白底那张。
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if bmp := a.coverBitmap(); bmp != nil {
					ui.Image(bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				} else if lg := coverLogoFor(a.Theme); lg != nil {
					ui.Image(lg).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				}
				// 高光（原版 .mini-cover-shine）：左上到右下的白渐变。
				// 必须 Absolute：原版是 position:absolute; inset:0，不参与布局。
				// 否则它作为封面的第二个兄弟参与列布局，把封面挤回自然高度
				// （64 宽的 16:9 封面只剩 ~36 高），下半张就是空的。
				// TODO(mygo 1.0): .LinearGradient(miniCoverShine()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, ui.GradientFill(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), ui.GradientFill(miniCoverShine())).PassThrough(true)
			})

			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(7), s.Justify(s.Center)).Children(func() {
				// 原版 .mini-title：15px / 800 / line-height 1.25 / 两行截断。
				// 行距 1.25 × 15 = 18.75 比框架自然行盒（15px 实测 23）矮，框架
				// 会把行距顶到 23 —— 第二行比原版低 4.25px，单行盒高也多 4.25，
				// 把信息列（Justify Center）整体推偏。与宽窗标题同法自绘逐行落点
				// （断行仍交给框架，见 multilinetext.go）：折行数决定盒高、又只能
				// 在布局期知道，而标题列宽是常数（miniTitleWidth），按它预折。
				title := a.infoTitle()
				lines := wrapTextLines(title, miniTitleFont, miniTitleWidth, 2)
				if len(lines) == 0 {
					lines = []string{title}
				}
				// TODO(mygo 1.0): .Height(float32(len(lines)) * miniTitlePitch) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				tb := ui.Box().Style(s.Width(miniTitleWidth), s.Height(float32(len(lines))*miniTitlePitch)).Label(title)
				tb.Draw(func(p *ui.Painter, r ui.Rect) {
					paintTextLines(p, r, lines, miniTitleFont, miniTitlePitch, t.Ink)
				})
				ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
					// 播放列表模式圆点玫红 + 外圈光晕（原版
					// .mini-status-dot-playlist 的 box-shadow ring）。
					inList := a.PlayingPlaylist != ""
					// 迷你窗的第二行：有分集就显示分集，空态改成播放列表条数。
					// 两种「什么都没有」的旧文案（无选集标题 / 暂无播放内容）
					// 都在占位：浮窗上每一行只有 12px，不能拿来写这种话。
					status := a.partTitle()
					idle := a.idle()
					if idle {
						if n := a.SelectedPlaylistItemCount(); n > 0 {
							status = fmt.Sprintf("播放列表 %d 首", n)
						} else if AnyPlaylistHasItems(a.Playlists) {
							status = "播放列表里有内容"
						} else {
							status = "回到主窗开始搜索"
						}
					}
					if status == "" {
						return // 单 P 视频：没收视价值的分集行，不占高
					}
					var dotInk, dotRing s.Color
					if idle {
						// 空态的中性圆点：不冒充「当前选集」/「播放列表」的来源色。
						dotInk = s.Hex("#94a3b8").Alpha(0.65)
						dotRing = s.Transparent
					} else {
						dotInk, dotRing = miniStatusDot(t, inList)
					}
					// TODO(mygo 1.0): .Background(dotInk) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					dot := ui.Box().Style(s.Width(7), s.Height(7), s.NoShrink(true), s.Margin(0, 0, 0, 5), s.Radius(RadiusPill), s.Background(dotInk))
					if !idle {
						// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
						dot.Style(s.Shadow(s.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 4, Color: dotRing.Alpha(0.12)}))
					}
					// 原版 .mini-part：12px / 650 / #526174 / line-height 1.2。
					// 框架自然行盒（12px ≈ 18）下不去，这一行会高约 3.6px、把
					// 信息列（Justify Center）整体推偏；用显式盒高 + 字形上移
					// 复现（见 linebox.go）。
					mh, msh := textLineBox(12, 1.2)
					// TODO(mygo 1.0): .TextColor(a.Theme.text(s.Hex("#526174"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Height(mh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(msh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(status).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(a.Theme.text(s.Hex("#526174"))), s.SingleLine(true), s.Height(mh), s.Padding(msh, 0, 0, 0))
				})
			})

			ui.Column().Style(s.Width(miniControlsW), s.NoShrink(true), s.Gap(4), s.Align(s.Center)).
				// 原版 .mini-window-controls 是 `role="group" aria-label="窗口控制"`。
				Role(ui.RoleGroup).Label("窗口控制").Children(func() {
				a.miniControl("mini-restore", "切换到窗口模式", iconRestore, false, false,
					a.WindowControlPending, func() {
						if a.Act.SetMini != nil {
							a.Act.SetMini(false)
						}
					})
				a.miniControl("mini-pin", pick(a.Pinned, "取消窗口置顶", "窗口置顶"),
					miniPinIcon(a.Pinned), a.Pinned, true, a.WindowControlPending, func() {
						if a.Act.TogglePin != nil {
							a.Act.TogglePin()
						}
					})
			})
		})

		// 播放栏上沿那 10px 的淡出（原版 `body.mini-mode #player::before`）：
		// 主窗早就用框架 ScrollEdge 画了这一层，mini 一直漏着 —— 栏顶于是是
		// 一条硬切线（1px 亮描边直接切在信息区上）。盒子与主窗同一手法：
		// 「栏高 + 10」的 Absolute 层、Bottom: true（效果自栏向上生），
		// 必须画在播放栏**之前**（在下层），并且 PassThrough 不挡指针。
		playerBarEdgeLayer(miniPlayerH, 10, miniPlayerEdgeFade(t))

		// 播放栏：切曲 / 当前时间 / 进度 / 时长 / 音量。
		volAnchor := a.miniPlayerBar()

		// 音量弹层（迷你窗里也要能弹出来，否则音量键点了没反应）。
		if a.ShowVolume {
			// 原版 mini：158×38、圆角 12，挂在音量列左侧 8px、与栏垂直居中
			//（body.mini-mode #player .player-volume-popover）。
			a.volumePopoverAt(volAnchor, miniVolumePopoverEdgeGap, 158, 38, 12, a.volumePopoverJustOpened())
		} else {
			a.volumePopoverClosed()
		}
		a.toastViewport()
	})
}

// miniPlayerEdgeFade 是迷你播放栏上沿那 10px 淡出的颜色，对应原版
// `body.mini-mode #player::before`：
//
//	background: linear-gradient(to bottom, transparent,
//	    var(--player-edge-fade, rgba(244,248,252,.52)));
//
// 浅色时段**没有**定义 --player-edge-fade，所以 mini 落到规则里的兜底
// rgba(244,248,252,.52)——比主窗那条 rgba(186,230,253,.24) 更白更实（mini
// 的背景是固定的浅色渐变）。五个烟熏玻璃时段把 --player-edge-fade 覆写成
// rgba(71,85,105,.11)，mini 与主窗就都吃这个值。声明成 var 便于测试换桩。
var miniPlayerEdgeFade = func(t Theme) s.Color {
	if t.Dark {
		return t.PlayerEdgeFade
	}
	return s.Hex("#f4f8fc").Alpha(0.52)
}

// miniPlayerBar 是迷你模式的播放栏（原版 body.mini-mode #player）：
// 高 43、内边距 0 10，列宽 59 / 44 / 1fr / 44 / 34，间距 4。
// 返回音量列的句柄：音量弹层挂在它上面当锚点。
func (a *App) miniPlayerBar() ui.Element {
	t := a.Theme
	var volSlot ui.Element
	playerBarPaint(t, applyShadowsIn(
		playerBarMaterial(t,
			ui.Column().Style(s.Width(s.Fill), s.Height(miniPlayerH), s.NoShrink(true))),
		// 原版 body.mini-mode --player-shadow 的前两层 inset（浅色是 mini
		// 专属的白 .9 顶 + 墨 .04 底，深色吃 --player-shadow 那条），
		// 见 playerBarShadowInsets。
		playerBarShadowInsets(t, true),
		// 向上投影与主窗同一套令牌，但 mini 浅色的兜底更紧（22px，
		// 见 playerBarShadowSpec）。
		[]shadowSpec{playerBarShadowSpec(t, true)}), s.Transparent, nil).
		Children(func() {
			// TODO(mygo 1.0): .Background(t.PlayerBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(t.PlayerBorder))
			ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.Padding(0, 10), s.Gap(4), s.Align(s.Center)).Children(func() {
				// 59px：播放 28 + 3 + 下一集 28。
				ui.Row().Style(s.Width(59), s.NoShrink(true), s.Gap(3), s.Align(s.Center)).Children(func() {
					// mini 下按钮一律 28×28 正圆（原版 body.mini-mode .player-button）。
					// 禁用态与文案与主窗同一套（原版 mini 用的是同一个 Player 组件）。
					busy := a.playerBusy()
					tip := playerTip(a.Playing, busy)
					play := ui.ButtonBase().Key("mini-play").Style(s.Width(28), s.Height(28), s.Radius(RadiusPill), s.Align(s.Center), s.Justify(s.Center)).
						Label(tip).Tooltip(tip).Busy(busy != PlayerIdle)
					disablePlayerButton(play, !a.hasSource())
					// 原版 body.mini-mode #player .player-play-button：浅蓝填充
					// #bae6fd .35 + 蓝描边 + 蓝调内外投影，**与是否播放无关**
					//（mini 规则 (1,2,1) 的特异度盖过 [data-playing] 的 (1,2,0)），
					// 只有图标在 play/pause 间切换；悬停时填充/描边略加深
					//（#player .player-play-button:hover 的 (1,3,0) 盖过 mini 基态）。
					// 底色/描边/墨色走与主窗同一条 140ms ease 过渡（原版 mini 的
					// transition 没有覆盖 #player .player-button 的那条）。
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					playFillRaw, playBorderRaw, playInkRaw := miniPlayStyle(t, a.Playing, elHovered(play, "mini.go:326"))
					playFill := playerFadeColorLive(play, "mini-play-bg", playFillRaw)
					playBorder := playerFadeColorLive(play, "mini-play-border", playBorderRaw)
					playInk := playerFadeInkLive(t, play, "mini-play-ink", playInkRaw)
					// 基态三色 + 按下/悬停/深色的 box-shadow（原版 mini 专属规则只改
					// 基态，悬停与按下仍由主窗那几条 (1,3,x) 规则胜出，见 miniPlayShadow）。
					// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					play.Style(s.Background(playFill), s.BorderWidth(1), s.BorderColor(playBorder))
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
					miniPlayShadow(t, play, a.Playing, elHovered(play, "mini.go:337"), elPressed(play, "mini.go:337"))
					playerPressPose(play)
					// mini 也是 .player-button：补聚光描边（播放键 1.0）+ 图标压印。
					// ::before 光泽：浅色走 mini 专属渐变（悬停转主窗 hover 渐变），
					// 深色统一 --player-sheen（见 playerSheenFor）。
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					playerRim(t, play, RadiusPill, false, sheenKindMiniPlay, a.Playing, elHovered(play, "mini.go:343"))
					play.Children(func() {
						if busy != PlayerIdle {
							// 与主窗/视频窗同一颗细圆环，只按 28px 键收到 16/2。
							ringSpinner(t.Blue, miniBusyRingSize, playerBusyRingStroke,
								"mini-play-busy", 0, 0, 0, 0)
							return
						}
						ic := pick(a.Playing, iconPause, iconPlayOne)
						iconInk := playInk
						// TODO(mygo 1.0): .TextColor(a.Theme.text(playInk)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Opacity(playerDisabledIconOpacityFor(!a.hasSource())) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
						icon := ui.Icon(ic).Style(s.Width(16), s.Height(16), s.TextColor(iconInk), s.Opacity(playerDisabledIconOpacityFor(!a.hasSource())), s.Translate(0.5, 0))
						playerIconShadowFn(icon, ic, 0, 1, playerPlayIconShadowInk, iconInk)
					})
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					play.OnClick(func() {

						if a.Act.TogglePlay != nil {
							a.Act.TogglePlay()

						}

					})

					next := ui.ButtonBase().Key("mini-next").Style(s.Width(28), s.Height(28), s.Radius(RadiusPill), s.Align(s.Center), s.Justify(s.Center)).
						Label(nextTip()).Tooltip(nextTip())
					disablePlayerButton(next, !a.canNavigate())
					// 工具键材质与主窗同一套（mini 只把 32→28、圆角改 50%）。
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
					playerToolSurface(t, toolNext, next, false, elHovered(next, "mini.go:370"), elPressed(next, "mini.go:370"))
					playerPressPose(next)
					playerRim(t, next, RadiusPill, true, sheenKindStatic, false, false)
					next.Children(func() {
						// TODO(mygo 1.0): .TextColor(a.Theme.text(playerFadeColor(next, "mini-next-ink", playerButtonInk(t, next.Hovered())))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Opacity(playerDisabledIconOpacityFor(!a.canNavigate())) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						iconInk := playerFadeInkLive(t, next, "mini-next-ink",
							playerButtonInk(t, elHovered(next, "mini.go:378")))
						icon := ui.Icon(iconNext).Style(s.Width(18), s.Height(18), s.TextColor(iconInk), s.Opacity(playerDisabledIconOpacityFor(!a.canNavigate())))
						playerIconShadowFn(icon, iconNext, 0, 1, playerIconShadowInk, iconInk)
					})
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					next.OnClick(func() {

						if a.Act.Next != nil {
							a.Act.Next()

						}

					})
				})

				// mini 的时间标签：9px / 44 列宽（原版 body.mini-mode
				// #player .player-time 只改字号与 padding，字重/颜色沿用主窗）。
				a.timeTextLive(a.ensureProgress().timeLive(), 9, 44)

				// 与主窗同一套 seek 状态机（见 progress）：拖动中停在目标值，
				// 松手发 seek、等引擎追上才恢复跟随——否则滑块弹回旧位置。
				a.miniProgress()

				a.timeTextLive(a.ensureProgress().durLive(), 9, 44)

				// 列宽 34（原版 mini grid 最后一列），按钮本体 28×28 正圆。
				volSlot = ui.Box().Style(s.Width(34), s.NoShrink(true)).Children(func() {
					vol := ui.ButtonBase().Key("mini-volume").Style(s.Width(28), s.Height(28), s.Radius(RadiusPill), s.Align(s.Center), s.Justify(s.Center)).
						Label("音量").Tooltip("音量")
					// 原版 disabled={!src}。
					disablePlayerButton(vol, !a.hasSource())
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
					playerToolSurface(t, toolVolume, vol, false, elHovered(vol, "mini.go:405"), elPressed(vol, "mini.go:405"))
					playerPressPose(vol)
					playerRim(t, vol, RadiusPill, true, sheenKindStatic, false, false)
					vol.Children(func() {
						// 原版 mini 与主窗共用同一个 Player，所以音量键图标同样随音量切换
						// （`volume > 0 ? VolumeNotice : VolumeMute`）—— 音量 0（静音）时
						// mini 的那颗键也该是静音图标。之前这里恒画喇叭。
						ic := volumeIconFor(a.Muted || a.Volume <= 0)
						// TODO(mygo 1.0): .TextColor(a.Theme.text(playerFadeColor(vol, "mini-volume-ink", playerToolInk(t, toolVolume, false, vol.Hovered())))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Opacity(playerDisabledIconOpacityFor(!a.hasSource())) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						iconInk := playerFadeInkLive(t, vol, "mini-volume-ink", playerToolInk(t, toolVolume, false, elHovered(vol, "mini.go:416")))
						icon := ui.Icon(ic).Style(s.Width(18), s.Height(18), s.TextColor(iconInk), s.Opacity(playerDisabledIconOpacityFor(!a.hasSource())))
						playerIconShadowFn(icon, ic, 0, 1, playerPlayIconShadowInk, iconInk)
					})
					// TODO(mygo 1.0): this handler changes a.ShowVolume, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					vol.OnClick(func() {
						a.ShowVolume = !a.ShowVolume
					})
				})
			})
		})
	return volSlot
}

// miniCoverShine 是封面高光层（原版 .mini-cover-shine）的渐变：
//
//	linear-gradient(135deg, rgba(255,255,255,0.28), transparent 42%)
//
// 第二个 stop 停在 **42%**（不是整条对角线）。End 缺省 1 会把高光一直拉到右下角
// ——整张封面蒙上一层白，左上那道高光的落点也偏长。声明成 var 便于无头测试换桩
// 做反证（同 miniPlayerEdgeFade）。
var miniCoverShine = func() ui.LinearGradient {
	return ui.LinearGradient{
		From:  s.Hex("#ffffff").Alpha(0.28),
		To:    s.Transparent,
		Angle: 135,
		End:   0.42,
	}
}

// miniStatusDot 返回迷你窗分集行状态点的（点色, 外圈光晕色），对齐原版
// body.mini-mode 的 .mini-status-dot / .mini-status-dot-playlist：
//
//	非播放列表  background --studio-blue #0284c7  ring rgba(14,165,233,.12)
//	播放列表    background --studio-rose #e11d48  ring rgba(225,29,72,.12)
//
// 两态的光晕色**不同源**：蓝点的 ring 是 sky-500（#0ea5e9）而不是点色
// --studio-blue —— 此前直接拿点色乘 .12 画蓝点光晕，比原版偏深一档。
func miniStatusDot(t Theme, inList bool) (dot, ring s.Color) {
	if inList {
		return t.Rose, t.Rose
	}
	return t.Blue, s.Hex("#0ea5e9")
}

// miniPlayStyle 返回迷你窗播放键的（填充, 描边, 图标色）。取自原版
// body.mini-mode #player .player-play-button 及其悬停态：
//
//	基态·暂停/播放中  background rgba(186,230,253,.35); border rgba(2,132,199,.20); color #0284c7
//	悬停·暂停         background rgba(186,230,253,.50); border rgba(2,132,199,.28); color #0284c7
//	悬停·播放中       background rgba(125,211,252,.22); border rgba(2,132,199,.40); color #0369a1
//
// 悬停两条来自 `#player .player-play-button:hover:not(:disabled)` (1,3,0) 与
// `#player .player-play-button[data-playing]:hover:not(:disabled)` (1,4,0)，后者
// 在播放中胜出（此前 mini 悬停恒按「暂停」那套，播放中悬停的颜色偏了）。
// 深色时段的主窗深色基态 (1,2,1) 源序在 mini 基态之后，盖过 mini 基态 —— 深色
// 未悬停换成主窗深色面；悬停规则仍 (1,3,x) 胜出，两时段同值。
func miniPlayStyle(t Theme, playing, hovered bool) (fill, border, ink s.Color) {
	if t.Mode == "dark" {
		return t.GlassHover, t.GlassBorder, t.Blue
	}
	if hovered {
		if playing {
			return s.Hex("#7dd3fc").Alpha(0.22), s.Hex("#0284c7").Alpha(0.40), s.Hex("#0369a1")
		}
		return s.Hex("#bae6fd").Alpha(0.50), s.Hex("#0284c7").Alpha(0.28), s.Hex("#0284c7")
	}
	if t.Dark {
		return s.Hex("#e0f2fe").Alpha(playerPlayDarkFillA),
			s.Hex("#e0f2fe").Alpha(playerPlayDarkBorderA), s.Hex("#0369a1")
	}
	return s.Hex("#bae6fd").Alpha(0.35), s.Hex("#0284c7").Alpha(0.20), s.Hex("#0284c7")
}

// miniPlayShadowSpecs 返回迷你窗播放键这一帧该铺的（内影, 外影）。拆成纯函数
// 便于无头测试逐值断言五支取值（同 playerPlaySurface 的分支口径）。
func miniPlayShadowSpecs(t Theme, playing, hovered, pressed bool) (inset, outer []shadowSpec) {
	if t.Mode == "dark" && !pressed {
		return []shadowSpec{{0, 1, 2, 0, t.Highlight.Alpha(.6)}}, []shadowSpec{{0, 3, 10, 0, shadowInk.Alpha(.14)}}
	}
	switch {
	case pressed:
		// 原版 `:active:not(:disabled)`（1,3,0）：box-shadow 换
		// `inset 0 1px 3px 墨 .1`（与主窗播放键同一支）。
		return playerPressShadowSpecs(), nil
	case hovered && playing:
		// [data-playing]:hover（1,4,0）。
		return []shadowSpec{
			{0, 1, 1, 0, s.Hex("#ffffff").Alpha(0.88)},
			{0, -2, 5, 0, s.Hex("#0284c7").Alpha(0.12)},
		}, []shadowSpec{
			{0, 0, 0, 1, s.Hex("#0ea5e9").Alpha(0.06)},
			{0, 5, 14, 0, s.Hex("#0284c7").Alpha(0.14)},
		}
	case hovered:
		// :hover（1,3,0）。
		return []shadowSpec{{0, 1, 1, 0, s.Hex("#ffffff").Alpha(0.90)}},
			[]shadowSpec{{0, 6, 16, 0, s.Hex("#0284c7").Alpha(0.18)}}
	case t.Dark:
		// 深色基态（1,2,1，源序在 mini 之后）。
		return []shadowSpec{
			{0, 1, 1, 0, s.Hex("#ffffff").Alpha(playerPlayDarkInsetA)},
			{0, -1, 1, 0, s.Hex("#0284c7").Alpha(0.08)},
		}, []shadowSpec{{0, 4, 12, 0, s.Hex("#0f172a").Alpha(0.10)}}
	default:
		// mini 浅色基态（原版 body.mini-mode #player .player-play-button）。
		return []shadowSpec{
			{0, 1, 2, 0, s.Hex("#ffffff").Alpha(0.90)},
			{0, -2, 4, 0, s.Hex("#0284c7").Alpha(0.08)},
		}, []shadowSpec{{0, 2, 6, 0, s.Hex("#0284c7").Alpha(0.12)}}
	}
}

// miniPlayShadow 把 miniPlayShadowSpecs 的结果铺到按钮上。按下时先把底换成
// --liquid-bg-active（原版 `:active::before` 那条），与主窗 playerPlaySurface 同口径。
func miniPlayShadow(t Theme, b ui.Element, playing, hovered, pressed bool) ui.Element {
	if pressed {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b = b.Style(s.Background(playerPressFillFor(t, false)))
	}
	inset, outer := miniPlayShadowSpecs(t, playing, hovered, pressed)
	return applyShadows(applyInsetShadows(b, inset), outer)
}

// miniPinIcon 返回迷你窗「窗口置顶」键的图标。原版是
// `<Pushpin theme={isPinned ? "filled" : "outline"}>`：置顶时换成 icon-park 的
// **实心**变体（图钉头整块填充 + 实心针杆），未置顶才是描边的图钉。此前原生版
// 两态共用同一枚描边图标，置顶只靠 aria-pressed 的蓝图标 / 白 .38 底区分；
// 形状这层差异一直没画。声明成 var 便于无头测试换桩做反证（同 navIconPose）。
var miniPinIcon = func(pinned bool) *ui.SVG {
	if pinned {
		return iconPinFilled
	}
	return iconPin
}

// miniControl 是迷你模式信息区右侧的窗口控制键：30×30、16px 图标
// （原版 .mini-window-controls 里的 .app-title-bar-btn + size={16}；
// 两颗纵向 gap 4 → 30+4+30 = 64，正好与封面同高）。
//
// toggle 为真时这颗键是保持型开关：原版置顶键有 `aria-pressed={isPinned}`
// （切回窗口模式的键没有），mygo 对应 RoleToggleButton + Checked(active)。
//
// pending 为真（一次窗口操作在途）时这颗键按原版 `button:disabled` 渲染且
// 完全不响应点击：opacity .34、光标默认、没有按压缩放 / 悬停高光 / 聚光 /
// 焦点环，但仍照旧读回 aria-pressed 的按压态。
func (a *App) miniControl(key, label string, ic *ui.SVG, active, toggle, pending bool, fn func()) {
	t := a.Theme
	b := ui.ButtonBase().Key(key).Style(s.Width(30), s.Height(30), s.Radius(RadiusSmall), s.Align(s.Center), s.Justify(s.Center)).Label(label).Tooltip(label)
	// 原版两颗键都带 `disabled={isWindowControlPending}`。用框架的 Disabled 而不是
	// 只在回调里挡：Disabled 才让 Hovered/Pressed/FocusVisible/Clicked 全部返回假
	// ——禁用期间没有按压缩放（`transform: none`）、悬停高光、聚光与焦点环。
	b.Disabled(pending)
	// 原版置顶键是 `aria-pressed={isPinned}` 的 button（无障碍上是 toggle button），
	// 把 isPinned 作为按压态交给读屏；「切换到窗口模式」是动作键，不接。
	if toggle {
		b.Role(ui.RoleToggleButton).Checked(active)
	}
	// 原版 .mini-window-controls button 沿用 .app-title-bar-btn 的通用玻璃规则：
	// 常态透明 + 图标 72%；悬停/激活铺 --glass-bg-hover（白 .38）+ 图标转
	// --studio-blue；激活（aria-pressed=true）再叠内高光。没有边框、没有常驻投影。
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): IsDisabled is gone: a drawing reads p.Disabled(), true while the element or one it is inside is disabled
	bg, ink, opacity, _ := titleBarButtonStyle(t, active, elHovered(b, "mini.go:579"), elPressed(b, "mini.go:579"), pending)
	// 原版 `.mini-window-controls button:disabled { opacity: 0.34 }` 的 .34 是
	// **绝对值**：`DimDisabled(false)` 关掉框架对禁用节点的减半，直接写 .34。
	if pending {
		b.DimDisabled(false)
		opacity = miniControlDisabledOpacity
	}
	// 原版 `:is(.app-title-bar, .mini-window-controls) .app-title-bar-btn:focus-visible`：
	// opacity 1、图标转 --studio-blue，高光换成 `inset 0 1px 1px
	// --glass-highlight` ＋ 2px 蓝环。另：置顶那条 `[aria-pressed=true]:not(…)`
	// 带 `:not(:focus-visible)` —— 聚焦且不悬停时它整条失效，底色回透明。
	focus := b.FocusVisible()
	if focus {
		ink, opacity = t.Blue, 1
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if !elHovered(b, "mini.go:594") {
			bg = s.Transparent
		}
	}
	// `.mini-window-controls button` 的 color/background 0.18s、opacity 0.16s；
	// 桌面要求减少动态效果时原版对它写了 `transition: none`，色值当帧到位。
	bgFn, inkFn, opAnim := titleBarBtnFadeLive(b, bg, ink, opacity, reduceMotion())
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	b.Style(s.Background(bgFn), ui.LiveOpacity(opAnim))
	if focus {
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		b.Style(s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: t.Highlight, Inset: true}))
	}
	// ::after 那层三条阴影：悬停淡入、移开淡出（0.18s），按下归零。每帧都要调，
	// 否则移开鼠标那一帧不透明度会直接跳到 0（没有淡出）。置顶且不在悬停/按下/
	// 聚焦时的单层内高光也在这里铺（当帧到位）。
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	titleBarBtnHighlight(b, active, elHovered(b, "mini.go:612"))
	// 原版 .mini-window-controls button:hover 的左上角径向聚光（按下换居中光）。
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if l, ok := titleBarBtnLight(elPressed(b, "mini.go:616"), elHovered(b, "mini.go:616")); ok {
		l.draw(b, RadiusSmall)
	}
	pressScale(b)
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(a.Theme.text(ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(ic).Style(s.Width(16), s.Height(16), s.TextColor(func() s.Color { return a.Theme.text(inkFn()) }))
	})
	focusOutline(b, RadiusSmall, focusGlow)
	b.OnClick(func() {
		fn()
	})
}

// MiniSize 返回迷你模式的窗口尺寸，供装配层调整窗口用。
func MiniSize() (int, int) { return miniWidth, miniHeight }
