package view

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 桌面字幕悬浮窗：显示当前句 + 下一句，右上角的设置键切换到设置页。
// 整个窗口是原生 mygo UI，不是 WebView。
//
// 设置页不是把显示页替换掉：上方保留一块与显示窗等高的实时预览，下方才是
// 颜色 / 字号 / 宽度 / 透明度 / 微调控件，拖动滑块能立即看到效果。预览高度
// 随字号自适应（见 LyricsDisplayHeight），不再是固定 100px。

var iconLyricsGear = icon(`<circle cx="8" cy="8" r="2.2"/><path d="M8 1.8v1.4M8 12.8v1.4M1.8 8h1.4M12.8 8h1.4M3.6 3.6l1 1M11.4 11.4l1 1M12.4 3.6l-1 1M4.6 11.4l-1 1"/>`)

// 桌面字幕的布局常量。显示窗高度和设置页预览高度都由 LyricsDisplayHeight
// 按字号算出来，这里把内边距 / 行间距 / 字号范围集中在一处，避免窗口尺寸和
// 实际绘制各写一份而漂移。
const (
	lyricsPanelPadY        = float32(10)
	lyricsPanelPadX        = float32(8)
	lyricsLineGap          = float32(2)
	lyricsMaxCurrentLines  = 2
	lyricsMinFontSize      = float32(14)
	lyricsMaxFontSize      = float32(30)
	lyricsFallbackFontSize = float32(20)
	lyricsNextFontRatio    = float32(0.65)
	lyricsNextMinFontSize  = float32(11)
)

// LyricsGearInset / LyricsGearSize 是桌面字幕右上角**设置键**的位置与边长：
// 离窗口右上角的内边距 / 键的边长。（名字沿用 LyricsGear*，但它画的是设置图标，
// 不是齿轮 —— 用户 2026-11-11 指出过这一点，界面文案一律叫「设置键」。）
//
// **app 侧的鼠标穿透热区读同一组数**（app/lyrics.go 的 lyricsGearShapeRect）：
// 穿透打开时这块区域仍然接收指针，设置键永远可点（用户 2026-11-11 的要求）。
// 这两处必须同源，别再各写一份魔数。
const (
	LyricsGearInset float32 = 4
	LyricsGearSize  float32 = 26
)

// LyricsCloseGap 是「关闭桌面字幕」快捷键与设置键之间的间距。关闭键与
// 设置键同尺寸，紧挨在设置键左侧；两颗键一起出现在右上角，穿透时的输入
// 区域也必须同时覆盖它们（app/lyrics.go 的 lyricsGearShapeRect 读这里）。
const LyricsCloseGap float32 = 4

// lyricsDragStart 是「按住设置键拖动」的起步阈值（DIP）。与 mygo 内部的
// dragStart（4）同一档：手指/鼠标轻微抖动不该把窗口拖走，超过它才算拖动。
const lyricsDragStart float32 = 4

// lyricsDragExceeded 报告这次按下是否已经算「拖动」（而不是点一下）。
// 抽成纯函数便于单测：设置键既是按钮又是拖动手柄，阈值是两者唯一的分界。
func lyricsDragExceeded(dx, dy float32) bool {
	return dx*dx+dy*dy >= lyricsDragStart*lyricsDragStart
}

// LyricsConfigPanelHeight 是设置面板本身需要的高度（不含预览）。控制器用它
// 算设置窗高度；面板是固定的 9 行控件 + 标题 + 说明，改布局时要一起改。
//
// 逐行算：标题 26 + 9×30（颜色 2 行 / 字号 / 宽度 / 透明度 2 行 / 微调 /
// 鼠标穿透 / 记住微调）+ 9×8 间距 + 说明行 ≈ 420（含 14px 上下内边距），
// 所以 440 留了 ~20px 余量。加行时同步加高，否则最后一行会被窗口裁掉。
const LyricsConfigPanelHeight = 440

// lyricsLayoutFontSize 把配置里的字号夹到实际可用的范围。0 / 未设置时用默认
// 20，与 lyricsPreview 的兜底一致；设置页与控制器都用它，窗口高度才不会和
// 绘制用的字号对不上。
func lyricsLayoutFontSize(v float64) float32 {
	size := float32(v)
	if size < lyricsMinFontSize {
		return lyricsFallbackFontSize
	}
	if size > lyricsMaxFontSize {
		return lyricsMaxFontSize
	}
	return size
}

// lyricsNextFontSize 是下一句的字号：当前句的 65%，但不小于 11。
func lyricsNextFontSize(size float32) float32 {
	next := size * lyricsNextFontRatio
	if next < lyricsNextMinFontSize {
		return lyricsNextMinFontSize
	}
	return next
}

// LyricsDisplayHeight 返回某个字号下桌面字幕显示页应有的高度。显示页最多
// 同时画「当前句两行 + 下一句一行」，固定 100px 在大字号时会把第二行裁掉，
// 小字号时又空得难看，所以窗口高度要跟着字号走。
//
// 算式与 lyricsPreview 的布局同源：上下内边距 + 两行当前句 + 行间距 + 一行
// 下一句。自然行盒取框架的字体度量（不同平台可能不同），向上取整避免裁字。
func LyricsDisplayHeight(fontSize float64) int {
	size := lyricsLayoutFontSize(fontSize)
	next := lyricsNextFontSize(size)
	h := 2*lyricsPanelPadY + float32(lyricsMaxCurrentLines)*cjkLineBox(size) +
		lyricsLineGap + cjkLineBox(next)
	if h < 1 {
		return 1
	}
	return int(math.Ceil(float64(h)))
}

func (a *App) LyricsShell() {
	bridgeApp = a
	// 原生 UI 的根也要显式透明，否则窗口虽然 Transparent，根节点仍会铺一层
	// 主题底色 —— 这正是此前“文字周围一圈白色内边距”的来源。
	c := ui.Current()
	c.SetTheme(a.Theme.uiTheme())
	c.Root().Style(style.Background(style.Transparent))
	// 预览高度与真实显示窗高度同源：字号越大，预览和窗口一起长高。
	displayH := float32(LyricsDisplayHeight(a.LyricsFontSize))
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.LyricsConfig {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			// 设置面板默认在预览下方；窗口贴近屏幕底部时由 controller 向上
			// 展开，并把面板画到预览上方，保证面板始终在屏幕内。
			if a.LyricsConfigAbove {
				a.lyricsConfigPanel()
				a.lyricsPreview(displayH, false)
			} else {
				a.lyricsPreview(displayH, false)
				a.lyricsConfigPanel()
			}
		})
		return
	}
	a.lyricsPreview(0, true)
}

// lyricsPreview 画显示区。height>0 时用于设置页的固定高度预览；否则铺满
// 整个显示窗口。gear 只在显示模式且鼠标进入窗口时出现。
func (a *App) lyricsPreview(height float32, gear bool) {
	c := ui.Current()
	cur, next := a.LyricCurrent, a.LyricNext
	if cur == "" && next == "" {
		cur = "♪"
	}
	bgOpacity := float32(a.LyricsBgOpacity)
	if bgOpacity < 0 {
		bgOpacity = 0
	}
	if bgOpacity > 1 {
		bgOpacity = 1
	}
	textOpacity := float32(a.LyricsTextOpacity)
	if textOpacity < 0 {
		textOpacity = 0
	}
	if textOpacity > 1 {
		textOpacity = 1
	}
	size := lyricsLayoutFontSize(a.LyricsFontSize)
	textColor := style.Hex("#ffffff")
	if len(a.LyricsColor) == 7 && a.LyricsColor[0] == '#' {
		textColor = style.Hex(a.LyricsColor)
	}
	bgColor := style.Hex("#0f172a")
	if len(a.LyricsBgColor) == 7 && a.LyricsBgColor[0] == '#' {
		bgColor = style.Hex(a.LyricsBgColor)
	}
	// 显示模式的根铺满窗口；设置页的预览固定 100px。根可拖动，面板也
	// 可拖动（面板铺满窗口时根本身没有剩余命中区）。
	draw := func(root ui.Element) {
		pp := attachPointer(root, "lyrics-root")
		over := pp.over.Peek()
		root.Children(func() {
			// TODO(mygo 1.0): .Background(bgColor.Alpha(bgOpacity)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			panel := ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(14), style.Background(bgColor.Alpha(bgOpacity)), style.Padding(lyricsPanelPadY, lyricsPanelPadX), style.Align(style.Center), style.Justify(style.Center)).DragWindow()

			// 面板铺满整个窗口，**不画任何描边 / 投影**：
			//
			//   - 外投影：投影只能在窗口矩形内绘制，被裁掉的那一半全落在窗口
			//     内侧 —— 四边各出现一圈由深到浅的暗边，背景透明度调到 0 时尤其
			//     明显（用户报的「最外围还有边框和阴影感」）；
			//   - 描边：曾经在鼠标进入时画一圈选中蓝边（提示窗口位置与可设置
			//     区域），但 Linux 上那圈线会被合成器衬成一圈灰边，看起来像
			//     「未选中的默认边框」。用户 2026-11-11 明确要求**三平台统一、
			//     不要这圈多余的边框**。
			//
			// 窗口本身的系统投影由控制器按背景透明度开关（Windows 上的 DWM 边框
			// 由 flatWindowFrame 关掉），内容层一律不画。
			//
			// 「窗口在哪儿」的提示改由设置键承担：指针进字幕区就浮出设置键。
			panel.Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(lyricsLineGap), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					// TODO(mygo 1.0): .FontSize(size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(textColor.Alpha(textOpacity)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextShadow(lyricsTextShadowInk(textColor, bgOpacity, textOpacity)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, ui.TextShadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(cur).Style(style.FontSize(size), style.FontWeight(700), style.TextColor(textColor.Alpha(textOpacity)), style.TextAlign(style.Center), style.MaxLines(lyricsMaxCurrentLines), ui.TextShadow(0, 1, lyricsTextShadowBlur, lyricsTextShadowInk(textColor, bgOpacity, textOpacity)))
					if next != "" {
						nextSize := lyricsNextFontSize(size)
						// TODO(mygo 1.0): .FontSize(nextSize) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(textColor.Alpha(textOpacity * 0.62)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextShadow(lyricsTextShadowInk(textColor, bgOpacity, textOpacity*0.62)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, ui.TextShadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(next).Style(style.FontSize(nextSize), style.TextColor(textColor.Alpha(textOpacity*0.62)), style.TextAlign(style.Center), style.SingleLine(true), ui.TextShadow(0, 1, lyricsTextShadowBlur, lyricsTextShadowInk(textColor, bgOpacity, textOpacity*0.62)))
					}
				})
				// 设置键：指针在窗内（或指针正压在设置键热区上）时出现。
				//
				// 显示条件三条来源，都是「指针在字幕区」的不同测法：
				//
				//	over          穿透关闭时的真实鼠标事件（三平台都可靠）
				//	LyricsHover   穿透打开时 app 侧的整窗包围盒轮询
				//	LyricsGearHot 同上，但只算设置键那一小块热区
				//
				// 只算热区是不够的：穿透时窗口收不到 motion 事件，`over` 恒为假，
				// 于是鼠标扫过整个字幕区都不会有反应，必须正好摸到键上才显形
				//（用户 2026-11-11 Windows 实测）。`LyricsHover` 把「进入字幕区」
				// 这一层补上，三平台因此行为一致。
				//
				// 拖动中必须继续建出这颗键：指针可能短暂跑到窗外（窗口还没跟上），
				// 那时若把键从树里拿掉，`Dragged()` 就没人读了 —— 拖动会中断、
				// 松手也收不到 End。
				// 穿透时这个窗口收不到 motion 事件，over 不可信：显隐只看 app 侧
				// 轮询的 LyricsHover / LyricsGearHot（TestLyricsGearHiddenUnlessHot）。
				hovered := over && !a.LyricsClickThrough
				if gear && (hovered || a.LyricsHover || a.LyricsGearHot || a.lyricsDragging) {
					ui.Box().Style(style.Position(style.Absolute), style.Right(LyricsGearInset), style.Top(LyricsGearInset)).Children(func() {
						ui.Row().Style(style.Gap(LyricsCloseGap)).Children(func() {
							// 快捷关闭键：紧挨设置键左侧，一点就关闭桌面字幕显示
							// （与菜单里的「桌面字幕」开关同源，落盘并由菜单同步
							// 勾选态），不用再进设置页/主窗菜单。
							closeBtn := ui.ButtonBase().Key("lyrics-close").Style(style.Width(LyricsGearSize), style.Height(LyricsGearSize), style.Radius(7), style.Align(style.Center), style.Justify(style.Center)).
								Label("关闭桌面字幕").Tooltip("关闭桌面字幕")
							closeBtn.Style(style.Background(style.Hex("#ffffff").Alpha(0.18)))
							if elHovered(closeBtn, "lyrics.go:close") || elPressed(closeBtn, "lyrics.go:close") {
								closeBtn.Style(style.Background(style.Hex("#ffffff").Alpha(0.30)))
							}
							closeBtn.Children(func() {
								ui.Icon(iconClose).Style(style.Width(15), style.Height(15), style.TextColor(style.Hex("#ffffff").Alpha(0.9)))
							})
							closeBtn.OnClick(func() {
								if a.Act.ToggleDesktopLyrics != nil {
									a.Act.ToggleDesktopLyrics()
								}
							})
							b := ui.ButtonBase().Key("lyrics-config").Style(style.Width(LyricsGearSize), style.Height(LyricsGearSize), style.Radius(7), style.Align(style.Center), style.Justify(style.Center)).
								Label("桌面字幕设置").Tooltip("桌面字幕设置（可按住拖动整个字幕窗）")
							// 按住拖动 = 拖动整个字幕窗：设置键本身是按钮（可点击进设置页），
							// 拖动由 app 侧在 `Dragged()` 报「移动超过阈值」时调
							// `Window.StartDrag` 交给合成器 —— mygo 的 `DragWindow()`
							// 只在元素**没有**其它交互标志时生效（input.go 的
							// `interactive&^flagDragWindow == 0`），按钮拿不到它。
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							b.Style(style.Background(style.Hex("#ffffff").Alpha(0.18)))
							// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
							// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
							if elHovered(b, "lyrics.go:228") || elPressed(b, "lyrics.go:228") {
								// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
								b.Style(style.Background(style.Hex("#ffffff").Alpha(0.30)))
							}
							b.Children(func() {
								// TODO(mygo 1.0): .TextColor(style.Hex("#ffffff").Alpha(0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Icon(iconLyricsGear).Style(style.Width(15), style.Height(15), style.TextColor(style.Hex("#ffffff").Alpha(0.9)))
							})
							// 按住拖动 = 拖动整个字幕窗。
							//
							// mygo 的 `Dragged()` 报的是**每帧**增量（forgetInput 把
							// dragX 清零），所以**不能**拿它累加位移（上一版就是这么
							// 写的：窗口只动一帧然后就不跟手了）。这里只用它判「越没
							// 越过起步阈值」；真正的位置由 app 按指针的绝对屏幕坐标算
							// （beginLyricsDrag 记偏移、moveLyricsDrag 每帧摆窗口）。
							//
							// 顺序也很关键：拖动判定必须写在 `Clicked()` **之前** ——
							// 松手那一帧两者同时为真，要先把「这次按下是拖动」记下来，
							// 才吞得掉那一次点击（否则拖完窗口还会弹设置页，用户
							// 2026-11-11 明确要求不要）。
							// 指针位置：按下后引擎把移动事件发给**被按住的元素**
							// 的 OnPointer（OnPointerMove 只在悬停时发），所以拖动
							// 期间的位置从这里收；compat 下 OnPointer 是合并的，
							// 按钮自己的点击处理照常。
							pp := attachPointer(b, "lyrics-drag")
							// 拖动生命周期全部在指针事件里当场处理，不等下一帧重建：
							// 视图每帧重建会带来一帧（甚至更多）延迟，拖动时窗口落后于
							// 指针，用户看到的就是「不跟手」。按下 / 移动 / 松手都在
							// OnPointer 里同步调用 Act.Begin/Move/EndLyricsDrag，窗口
							// 在同一个输入事件里就摆到新位置。
							//
							// 起点必须是按下那一刻的坐标（不是上一帧），并且保持到
							// 松手：之前每帧覆盖成上一帧位置，阈值实际按单帧位移算，
							// 慢拖永远不及格、快抖瞬间起拖。
							b.OnPointer(func(ev ui.PointerEvent) {
								switch ev.Kind {
								case ui.PointerPress:
									pp.x.Set(ev.X)
									pp.y.Set(ev.Y)
									a.lyricsDragArmed = true
									a.lyricsDragX, a.lyricsDragY = ev.X, ev.Y
									a.lyricsDragging = false
									a.lyricsDragMoved = false
									a.lyricsDragIdle = 0
									// 窗口坐标的按下点：GDK 原生拖动要 surface 坐标的按下点，
									// app 自己摆窗口时它就是「指针相对窗口左上角」的偏移。
									a.LyricsDragClickX, a.LyricsDragClickY = ev.Window.X, ev.Window.Y
									a.LyricsDragWindowX, a.LyricsDragWindowY = ev.Window.X, ev.Window.Y
									a.LyricsDragPointerSeq++
								case ui.PointerMove:
									pp.x.Set(ev.X)
									pp.y.Set(ev.Y)
									a.LyricsDragWindowX, a.LyricsDragWindowY = ev.Window.X, ev.Window.Y
									a.LyricsDragPointerSeq++
									if !a.lyricsDragArmed {
										break
									}
									dx, dy := ev.X-a.lyricsDragX, ev.Y-a.lyricsDragY
									if !a.lyricsDragging && lyricsDragExceeded(dx, dy) {
										a.lyricsDragging = true
										a.lyricsDragMoved = true
										if a.Act.BeginLyricsDrag != nil {
											a.Act.BeginLyricsDrag()
										}
									}
									if a.lyricsDragging && a.Act.MoveLyricsDrag != nil {
										a.Act.MoveLyricsDrag()
									}
								case ui.PointerRelease, ui.PointerCancel:
									a.lyricsDragArmed = false
									a.LyricsDragWindowX, a.LyricsDragWindowY = ev.Window.X, ev.Window.Y
									a.LyricsDragPointerSeq++
									if a.lyricsDragging {
										a.lyricsDragging = false
										if a.Act.EndLyricsDrag != nil {
											a.Act.EndLyricsDrag()
										}
									}
								}
							})
							held := pp.down.Peek()
							if !held && a.lyricsDragging {
								// 兜底：松手事件没送到（原生拖动 grab 走指针 / 窗口失焦）
								// 时也要收尾，否则拖动闩锁永远挂着、输入区域收不回来。
								a.lyricsDragging = false
								if a.Act.EndLyricsDrag != nil {
									a.Act.EndLyricsDrag()
								}
							}
							// 「这次按下是拖动」的标记只活到松手后的**两帧**：
							//   - mygo 的 click 在 build 之后的 applyInputs 里落，
							//     视图最早在松手那一帧或下一帧读到 `Clicked()`；
							//   - 指针拖到按钮外再松手时**根本不会有 click**，只按
							//     「读到 click 就清标记」会把标记永久留着，于是拖过
							//     一次之后设置键就再也点不开（实测过）。
							// 下一次按下时 OnPointer 会先把标记清零，所以即使这里
							// 少推了一帧也不会卡住点击。
							if !held {
								if a.lyricsDragIdle++; a.lyricsDragIdle >= 2 {
									a.lyricsDragMoved = false
								}
							}
							// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
							b.OnClick(func() {

								if !a.lyricsDragMoved && a.Act.ToggleLyricsConfig != nil {
									a.Act.ToggleLyricsConfig()

								}

							})
						})
					})
				}
			})
		})
	}
	if height > 0 {
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		winW := c.Size().Get().Width
		actual := float32(a.LyricsPixelWidth)
		if actual <= 0 {
			actual = 560
		}
		// 预览必须能表达真实宽度：设置页固定 560 时，按比例缩小整个预览，
		// 而不是把宽度截到 560。这样配置大宽度也能看到完整字幕框。
		scale := float32(1)
		if avail := winW - 8; winW > 8 && actual > avail {
			scale = avail / actual
		}
		outer := ui.Box().Style(style.Width(style.Fill), style.Height(height), style.Overflow(style.Clip))
		outer.Children(func() {
			left := (winW - actual*scale) / 2
			top := (height - height*scale) / 2
			// TODO(mygo 1.0): .Left(left) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Top(top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Width(actual) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): a transform's origin is an attribute in 1.0 (s.Origin(x, y), fractions of the box, its center when not set)
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			root := ui.Box().Style(style.Position(style.Absolute), style.Left(left), style.Top(top), style.Width(actual), style.Height(height), style.Scale(scale), style.Origin(0, 0)).DragWindow()
			draw(root)
		})
		return
	}
	root := ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).DragWindow()
	draw(root)
}

// lyricsTextShadowBlur 是桌面字幕文字投影的模糊半径（DIP）。字幕窗背景
// 透明度可以调到 0（纯文字浮在任意画面上），那时白字压在浅色内容上几乎看不见；
// 一层很淡的深色投影把字形从背景里托起来。
const lyricsTextShadowBlur float32 = 4

// lyricsTextShadowInk 是字幕文字投影的颜色。
//
// 只在**需要**的时候画：
//   - 面板底色够实（bgOpacity ≥ .55）时不需要 —— 字幕本来就有底，再画投影
//     只会让字变糊（这是原版的做法：面板不透明时文字就是纯色）。
//   - 文字颜色本身很深（灰阶 ≤ .5）时不需要 —— 深色字压在浅色画面上已经够
//     清楚，再加深色投影反而糊成一团。
//
// 其余情况（透明/半透明面板 + 浅色字）给深色投影，alpha 随文字透明度与
// 「面板有多透明」一起走：文字越淡、面板越透，投影越实一点才托得住。
func lyricsTextShadowInk(text style.Color, bgOpacity, textOpacity float32) style.Color {
	if bgOpacity >= 0.55 || lyricsTextIsDark(text) || textOpacity <= 0 {
		return style.Transparent
	}
	// 面板越透明、文字越淡 → 投影越实。上限 .55（再重就成了描边）。
	alpha := 0.55 * (1 - bgOpacity) * textOpacity
	if alpha > 0.55 {
		alpha = 0.55
	}
	return style.Hex("#000000").Alpha(alpha)
}

// lyricsTextIsDark 报告字幕文字颜色是不是深色（感知亮度 ≤ 50%）。
// 用与本仓库其它地方一致的 YIQ 系数（见 lum / lumaSum），不依赖框架内部实现。
func lyricsTextIsDark(c style.Color) bool {
	return (int(c.R)*299+int(c.G)*587+int(c.B)*114)/1000 <= 127
}

// lyricsConfigPanel 是设置页的下半部分，和上方预览同时存在。
func (a *App) lyricsConfigPanel() {
	ui.Box().Style(style.Width(style.Fill), style.Grow(1)).Children(func() {
		// TODO(mygo 1.0): .Background(style.Hex("#0f172a").Alpha(0.94)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(style.Hex("#ffffff").Alpha(0.16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(14), style.Background(style.Hex("#0f172a").Alpha(0.94)), style.BorderWidth(1), style.BorderColor(style.Hex("#ffffff").Alpha(0.16)), style.Padding(14, 18)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Height(26), style.Align(style.Center)).DragWindow().Children(func() {
					ui.Text("桌面字幕设置").Style(style.FontSize(14), style.FontWeight(700), style.TextColor(style.Hex("#ffffff")))
					ui.Box().Style(style.Grow(1))
					reset := ui.ButtonBase().Key("lyrics-config-reset").Style(style.Height(26), style.Padding(0, 8), style.Radius(7), style.Align(style.Center), style.Justify(style.Center)).Label("恢复默认").Tooltip("恢复桌面字幕全部默认值")
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					reset.Style(style.Background(style.Hex("#ffffff").Alpha(0.08)))
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if elHovered(reset, "lyrics.go:367") {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						reset.Style(style.Background(style.Hex("#ffffff").Alpha(0.18)))
					}
					reset.Children(func() {
						// TODO(mygo 1.0): .TextColor(style.Hex("#ffffff").Alpha(0.78)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("恢复默认").Style(style.FontSize(12), style.TextColor(style.Hex("#ffffff").Alpha(0.78)))
					})
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					reset.OnClick(func() {

						if a.Act.ResetLyricsConfig != nil {
							a.Act.ResetLyricsConfig()

						}

					})
					done := ui.ButtonBase().Key("lyrics-config-done").Style(style.Height(26), style.Padding(0, 10), style.Radius(7), style.Align(style.Center), style.Justify(style.Center)).Label("完成").Tooltip("完成")
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					done.Style(style.Background(style.Hex("#ffffff").Alpha(0.12)))
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if elHovered(done, "lyrics.go:383") {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						done.Style(style.Background(style.Hex("#ffffff").Alpha(0.24)))
					}
					done.Children(func() { ui.Text("完成").Style(style.FontSize(12), style.TextColor(style.Hex("#ffffff"))) })
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					done.OnClick(func() {

						if a.Act.ToggleLyricsConfig != nil {
							a.Act.ToggleLyricsConfig()

						}

					})
				})
				a.lyricsColorRow("文字", DefaultLyricsColor, &a.LyricsColor, []string{
					"#ffffff", "#e2e8f0", "#38bdf8", "#facc15", "#fb7185", "#a7f3d0", "#0f172a",
				})
				a.lyricsColorRow("背景", DefaultLyricsBgColor, &a.LyricsBgColor, []string{
					"#0f172a", "#1e293b", "#111827", "#000000", "#ffffff", "#f8fafc", "#1d4ed8",
				})
				a.lyricsSliderRow("字号", fmt.Sprintf("%.0f", DefaultLyricsFontSize),
					&a.LyricsFontSize, 14, 30, 1)
				a.lyricsWidthRow()
				a.lyricsSliderRow("文字透明度", fmt.Sprintf("%.1f", DefaultLyricsTextOpacity),
					&a.LyricsTextOpacity, 0, 1, 0.05)
				a.lyricsSliderRow("背景透明度", fmt.Sprintf("%.2f", DefaultLyricsBgOpacity),
					&a.LyricsBgOpacity, 0, 1, 0.05)
				a.lyricsOffsetRow()
				a.lyricsClickThroughRow()
				a.lyricsRememberRow()
				// TODO(mygo 1.0): .TextColor(style.Hex("#ffffff").Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("正数提前、负数延后；上方预览会实时更新。").Style(style.FontSize(11), style.TextColor(style.Hex("#ffffff").Alpha(0.45)))
			})
		})
	})
}

// lyricsColorRow 是一排颜色预设。选中的色块用蓝色外环 + 勾，白色选中时
// 也不会看不出来。
func (a *App) lyricsColorRow(label, def string, current *string, colors []string) {
	ui.Row().Style(style.Height(30), style.Gap(8), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(style.Hex("#ffffff").Alpha(0.54)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label+" · "+def).Style(style.FontSize(11), style.TextColor(style.Hex("#ffffff").Alpha(0.54)), style.Width(112), style.NoShrink(true))
		for _, col := range colors {
			col := col
			sw := ui.ButtonBase().Key("lyrics-color-"+label+"-"+col).Style(style.Width(24), style.Height(24), style.Radius(6), style.Align(style.Center), style.Justify(style.Center), style.BorderWidth(2), style.BorderColor(style.Transparent)).Label(col).Tooltip(col)
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			sw.Style(style.Background(style.Hex(col)))
			selected := *current == col
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if selected {
				// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
				sw.Style(style.BorderColor(style.Hex("#0ea5e9")))
			} else if elHovered(sw, "lyrics.go:432") {
				// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
				sw.Style(style.BorderColor(style.Hex("#ffffff").Alpha(0.72)))
			}
			sw.Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if selected {
					// 勾用对比色：白底用深色勾，深底用白勾。
					ink := style.Hex("#ffffff")
					if col == "#ffffff" || col == "#f8fafc" || col == "#e2e8f0" || col == "#a7f3d0" {
						ink = style.Hex("#0f172a")
					}
					ui.Icon(iconCheck).Style(style.Width(13), style.Height(13), style.TextColor(ink))
				}
			})
			// TODO(mygo 1.0): this handler changes *current, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			sw.OnClick(func() {
				*current = col
				if a.Act.UpdateLyricsConfig != nil {
					a.Act.UpdateLyricsConfig()
				}
			})
		}
	})
}

// lyricsWidthRow 直接配置字幕窗宽度占屏幕工作区的比例。此前叫「边距」，
// 实际只是把面板向内缩，用户看起来更像在调宽度；现在改成真正的宽度。
func (a *App) lyricsWidthRow() {
	percent := a.LyricsWidthRatio * 100
	changed := false
	ui.Row().Style(style.Width(style.Fill), style.Height(30), style.Gap(8), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(style.Hex("#ffffff").Alpha(0.54)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("宽度 · "+fmt.Sprintf("%.0f%%", DefaultLyricsWidthRatio*100)).
			Style(style.FontSize(11), style.TextColor(style.Hex("#ffffff").Alpha(0.54)), style.Width(112), style.NoShrink(true))
		_, ch := app10().valueSlider("lyrics-width", &percent, 20, 80, 1)
		if ch {
			changed = true
		}
		// TODO(mygo 1.0): .TextColor(style.Hex("#ffffff").Alpha(0.62)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("%.0f%%", percent).Style(style.FontSize(11), style.TextColor(style.Hex("#ffffff").Alpha(0.62)), style.Width(50), style.NoShrink(true), style.TextAlign(style.Center))
	})
	if changed {
		a.LyricsWidthRatio = percent / 100
		if a.Act.UpdateLyricsConfig != nil {
			a.Act.UpdateLyricsConfig()
		}
	}
}

// lyricsOffsetRow 是桌面字幕整体时间微调：正数让字幕提前，负数延后。
func (a *App) lyricsOffsetRow() {
	changed := false
	ui.Row().Style(style.Width(style.Fill), style.Height(30), style.Gap(8), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(style.Hex("#ffffff").Alpha(0.54)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("微调 · "+lyricsOffsetLabel(DefaultLyricsOffset)).
			Style(style.FontSize(11), style.TextColor(style.Hex("#ffffff").Alpha(0.54)), style.Width(112), style.NoShrink(true))
		_, ch := app10().valueSlider("lyrics-offset", &a.LyricsOffset, -10, 10, 0.1)
		if ch {
			changed = true
		}
		// TODO(mygo 1.0): .TextColor(style.Hex("#ffffff").Alpha(0.62)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(lyricsOffsetLabel(a.LyricsOffset)).Style(style.FontSize(11), style.TextColor(style.Hex("#ffffff").Alpha(0.62)), style.Width(50), style.NoShrink(true), style.TextAlign(style.Center))
	})
	if changed && a.Act.UpdateLyricsConfig != nil {
		a.Act.UpdateLyricsConfig()
	}
}

// lyricsOffsetLabel 把微调值写成 +1.2s / -1.2s / 0.0s。
func lyricsOffsetLabel(v float64) string {
	if v > 0 {
		return fmt.Sprintf("+%.1fs", v)
	}
	if v < 0 {
		return fmt.Sprintf("-%.1fs", -v)
	}
	return "0.0s"
}

// lyricsRememberRow 是「记住微调」开关。默认不记住：未勾选时切换视频会
// 归零；勾选后跨视频、重启应用都保留。
func (a *App) lyricsRememberRow() {
	b := ui.ButtonBase().Key("lyrics-offset-remember").Style(style.Width(style.Fill), style.Height(30), style.Radius(6)).Role(ui.RoleSwitch).Label("记住微调").Tooltip("记住微调").
		Checked(a.LyricsOffsetRemember)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if elHovered(b, "lyrics.go:522") {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(style.Hex("#ffffff").Alpha(0.10)))
	}
	b.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
			// TODO(mygo 1.0): .TextColor(style.Hex("#ffffff").Alpha(0.54)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("记住微调 · 默认关").Style(style.FontSize(11), style.TextColor(style.Hex("#ffffff").Alpha(0.54)), style.Width(112), style.NoShrink(true))
			// TODO(mygo 1.0): .TextColor(style.Hex("#ffffff").Alpha(0.38)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("跨视频和重启保留").Style(style.FontSize(11), style.TextColor(style.Hex("#ffffff").Alpha(0.38)), style.Grow(1))
			incognitoTrack(a.LyricsOffsetRemember)
		})
	})
	// TODO(mygo 1.0): this handler changes a.LyricsOffsetRemember, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		a.LyricsOffsetRemember = !a.LyricsOffsetRemember
		if a.Act.UpdateLyricsConfig != nil {
			a.Act.UpdateLyricsConfig()
		}
	})
}

// lyricsClickThroughRow 是设置页里的「鼠标穿透」开关（用户 2026-11-11 要求
// 「穿透设置在它的设置页面也要有」）。
//
// 行为与主窗设置菜单 / macOS 原生菜单里的那一项同源（同一个
// Act.ToggleLyricsClickThrough）：穿透打开时**设置键仍然可点**（见 app/lyrics.go
// 的 lyricsGearShapeRect 与穿透时的输入区域），所以从字幕窗本身就能把它关掉。
func (a *App) lyricsClickThroughRow() {
	b := ui.ButtonBase().Key("lyrics-click-through").Style(style.Width(style.Fill), style.Height(30), style.Radius(6)).Role(ui.RoleSwitch).Label("鼠标穿透").Tooltip("鼠标穿透").
		Checked(a.LyricsClickThrough)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if elHovered(b, "lyrics.go:554") {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(style.Hex("#ffffff").Alpha(0.10)))
	}
	b.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
			// TODO(mygo 1.0): .TextColor(style.Hex("#ffffff").Alpha(0.54)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("鼠标穿透 · 默认关").Style(style.FontSize(11), style.TextColor(style.Hex("#ffffff").Alpha(0.54)), style.Width(112), style.NoShrink(true))
			// TODO(mygo 1.0): .TextColor(style.Hex("#ffffff").Alpha(0.38)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("打开后字幕窗不吃鼠标，设置键仍可点").Style(style.FontSize(11), style.TextColor(style.Hex("#ffffff").Alpha(0.38)), style.Grow(1))
			incognitoTrack(a.LyricsClickThrough)
		})
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	b.OnClick(func() {

		if a.Act.ToggleLyricsClickThrough != nil {
			a.Act.ToggleLyricsClickThrough()

		}

	})
}

// lyricsSliderRow 是设置页的一行：标签 + 可见的原生 Slider + 当前值。
func (a *App) lyricsSliderRow(label, def string, value *float64, lo, hi, step float64) {
	changed := false
	ui.Row().Style(style.Width(style.Fill), style.Height(30), style.Gap(8), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(style.Hex("#ffffff").Alpha(0.54)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label+" · "+def).Style(style.FontSize(11), style.TextColor(style.Hex("#ffffff").Alpha(0.54)), style.Width(112), style.NoShrink(true))
		// SliderBase 没有外观（只有拖动行为），设置页看起来像不能配置；
		// 用带主题外观的原生 Slider。
		_, ch := app10().valueSlider("lyrics:"+label, value, lo, hi, step)
		if ch {
			changed = true
		}
		// TODO(mygo 1.0): .TextColor(style.Hex("#ffffff").Alpha(0.62)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("%.1f", *value).Style(style.FontSize(11), style.TextColor(style.Hex("#ffffff").Alpha(0.62)), style.Width(42), style.NoShrink(true), style.TextAlign(style.Center))
	})
	if changed && a.Act.UpdateLyricsConfig != nil {
		a.Act.UpdateLyricsConfig()
	}
}

func min32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}
