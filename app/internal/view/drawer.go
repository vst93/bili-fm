package view

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 抽屉（原版是 HeroUI 的 Drawer，样式在 globals.css 里被整体覆写）：
//
//	覆盖层  div:has(> [data-slot="wrapper"]) > div:first-child
//	        rgba(15, 23, 42, 0.28)，不模糊
//	面板    [data-slot="wrapper"] > section
//	        底部对齐、上圆角 18、上边框 1px --glass-border、
//	        max-height min(92vh, 100vh - 54px)、投影 0 -16px 50px
//	头部    section > header
//	        高 48、右侧留 44 给绝对定位的关闭键、下边框 1px rgba(100,116,139,0.14)
//
// drawerIn 是抽屉上滑入场 / 遮罩淡入的时长。
const drawerIn = 220 * time.Millisecond

// drawerBlurRadius 是抽屉面板的模糊半径。3.1.2 的原版值是 14px；后来
// 为了柔化背景提到 20px，在 macOS 触摸板快速滚动时每帧重算大半径模糊会
// 明显拖慢抽屉。这里回到 14px，优先保证滚动手感。
const drawerBlurRadius float32 = 14

// cardLiftAnim 是抽屉卡片悬停上浮 / 回落的动画：保留 3.1.2 的 ease 曲线，
// 但用户要求更干脆，时长收到 30ms。其他悬停行为（在播上浮、模糊、阴影）
// 不变。
var cardLiftAnim = ui.Animation{
	Duration: 30 * time.Millisecond,
	Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1),
}

// cardSettleAnim 是进入滚动时把最后悬停那张卡的上浮/悬停底色收回常态的
// 过渡。它比悬停的 30ms 慢，和光晕的 120ms 渐隐同一节奏：滚动第一帧不再
// 把悬停态硬切掉，用户看到的是卡片平滑落回去，而不是「一顿」。
var cardSettleAnim = ui.Animation{
	Duration: 120 * time.Millisecond,
	Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1),
}

// 抽屉列表里几处悬停 / 当前态的色值过渡，逐条取自原版 globals.css：
//
//	评论行 .py-2.px-8.border-b     transition: background-color/border-color
//	                                /box-shadow 140ms ease
//	弹幕小胶囊 .danmaku-message-row 同上 140ms ease
//	弹幕时间标签 .danmaku-time-label background-color/color/box-shadow 140ms ease
//	弹幕分组行 .danmaku-time-group   border-color 150ms ease
//
// 此前这些状态都是瞬时切换（悬停时整行 / 整颗胶囊「啪」地换色）。mygo 的
// 阴影没有逐通道动画通道，box-shadow 仍随底色当帧切换；这里只补色值。
var (
	drawerFadeAnim = ui.Animation{
		Duration: 140 * time.Millisecond,
		Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1),
	}
	danmakuBorderAnim = ui.Animation{
		Duration: 150 * time.Millisecond,
		Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1),
	}
)

// drawerFadeColor 把一处色值交给动画层做过渡。拆成 var 便于测试换桩做反证：
// AnimateColor 在目标变化的那一帧返回**上一帧的颜色**（曲线 t=0），直接铺
// 目标色会瞬时跳变。key 在同一元素内须唯一。
//
// 桌面要求减少动态效果时，原版对评论行 / 弹幕胶囊 / 时间标签 / 分组行写了
// `transition: none`（globals.css 的 prefers-reduced-motion 块），所以这里
// 直接铺目标色（当帧到位）。
var drawerFadeColor = func(b ui.Element, key string, target style.Color, a ui.Animation) style.Color {
	if reduceMotion() {
		return target
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	return animColorValue(key, target, a)
}

// drawerFadeColorLive 是 drawerFadeColor 的 paint-only 版本：返回 func() style.Color
// 交给颜色属性，过渡期间只重绘不重建整窗。
var drawerFadeColorLive = func(b ui.Element, key string, target style.Color, a ui.Animation) func() style.Color {
	if reduceMotion() {
		return func() style.Color { return target }
	}
	v := app10().elAnimColorLive(b, key, "", target, a)
	return func() style.Color { return v.Get() }
}

// drawerSnap 是抽屉下滑手势的落点（ui.Draggable 的 Snap）：松手时位置在上半
// 就弹回原位（{}），被甩过中点就落到最底（{Y: h}）等着关闭。用
// ui.Nearest 而不是自己判阈值：它拿的是**带速度投影**后的位置，
// 所以快速下甩即使没拖过中点也能甩下去（原版抽屉没有这个手势，
// 这是原生版补齐的「下滑关闭」）。
func drawerSnap(h float32) func(ui.Point) ui.Point {
	return ui.Nearest(ui.Point{}, ui.Point{Y: h})
}

// drawerDismissed 报告下滑的抽屉是否该关：已经被甩到底（offset 到了 h）
// 且**停稳了**。动画途中不能关，否则抽屉会瞬间消失而不是滑下去；
// 高度退化（窗口比播放栏还矮）时也不关，否则抽屉根本打不开。
func drawerDismissed(offsetY, h float32, transitioning bool) bool {
	return h > 0 && !transitioning && offsetY >= h
}

// drawerFade 是遮罩随下滑的透明度系数：贴底时 1，拖到底时 0。
func drawerFade(offsetY, h float32) float32 {
	if h <= 0 {
		return 1
	}
	return float32(1 - clampF(float64(offsetY), 0, float64(h))/float64(h))
}

// drawerEnterStep 决定抽屉这一帧是不是「入场帧」，并返回要记下的 key 与
// 时间戳（供下一帧算动画进度）。
//
// 难点在**同一帧里的多次 build pass**：点击打开抽屉的那一帧，`Clicked()`
// 会当场置 `rt.consumed`，框架会把整个视图重建第二趟（input.go:895）。
// 第一趟记下入场时间戳，第二趟若按「已经不是新抽屉」处理就会把时间戳清掉，
// 入场动画从中间起跳。`now` 在整帧内不变（context.go 的 c.now 每帧设一次），
// 所以用「与入场时间戳相同」识别同帧后续 pass，保持起始时间不变。
func drawerEnterStep(drawer, openKey string, enterAt, now time.Time) (entering bool, nextKey string, nextAt time.Time) {
	switch {
	case drawer != openKey:
		// 换抽屉 / 首次打开 / 关掉后重开：进入入场。
		return true, drawer, now
	case enterAt.Equal(now):
		// 同一帧的又一次 build pass：仍是入场帧，别把起始时间覆盖掉。
		return true, openKey, enterAt
	}
	return false, openKey, enterAt
}

// drawerExitDone 报告退场是否该收尾：至少隔了一帧（`exitAt` 那一刻设的
// 起始位移已经被显示过，否则同一帧就收尾会让面板没动过），且动画已经走完。
func drawerExitDone(exitAt, now time.Time, moving bool) bool {
	return !exitAt.Equal(now) && !moving
}

// drawerAnimOffset 给出「用布局位移做动画」时面板这一帧的 Y 偏移（DIP，
// 向下为正，0=贴底就位）。
//
// 为什么用布局位移（`Bottom`）而不是 `AnimatePose` 的 transform：mygo 的
// 软件渲染器对任何 `Transform.Set` 的 op 一律走逐像素的 `transformed` 慢路径
// （internal/raster/raster.go:210 的 dispatch：`if op.Transform.Set { r.transformed(op,
// nil, nil) } else { r.fill(op) }`），而抽屉面板连同它的卡片/文字整棵子树都会
// 被 pose 打上 transform，于是整窗重绘变成「逐像素 + archExp/SDRoundRect」。
// 无头实测（1400×900@2x、120 张卡、受控时钟走生产 surfaceFrame，拆 build/layout/
// paint/present）：退场 16 帧 present avg 3877ms（worst 4208ms）；改成纯布局位移
// （transform 保持 identity，走扫描线快路径）后 avg 55–86ms（worst 80–140ms），
// 约 70×。入场也从 avg 599ms 降到 68ms。代价是每帧多一次 build
// （实测 build 0.3ms + layout 0.5–1.5ms，随载荷），远小于省下的绘制。
//
// moving 为假时面板停在终点（入场=0 贴底、退场=h 窗口外）；closing 时从 0
// 滑到 h，入场时从 h 升到 0；未走完时第二个返回值为真，调用方要
// `Context.AnimationFrame()` 请下一帧。返回值向下为正（叠在面板的
// `Bottom(-offset)` 上：正 offset 把面板推离窗口底边、向下移出）。
func drawerAnimOffset(moving, closing bool, start, now time.Time, h float32) (offset float32, animating bool) {
	target, from := float32(0), h // 入场：从窗口下方 h 升到贴底 0
	if closing {
		target, from = h, 0 // 退场：从贴底 0 降到窗口下方 h
	}
	if !moving || start.IsZero() {
		return target, false
	}
	t := float32(0)
	if d := now.Sub(start); d > 0 {
		t = float32(d) / float32(drawerIn)
	}
	if t >= 1 {
		return target, false
	}
	// easeOutCubic：与原版 HeroUI 抽屉的 ease-out 接近。
	e := 1 - (1-t)*(1-t)*(1-t)
	return from + (target-from)*e, true
}

// 同一时刻只有一个抽屉打开（App.Drawer）。
func (a *App) drawer() {
	// 关抽屉时 a.Drawer 被清空，但面板不能瞬间消失：先进入退场（用最后显示
	// 的 key 继续渲染，面板下滑 + 遮罩淡出），停稳后再真正移出视图。
	c := ui.Current()
	if a.Drawer == "" {
		if a.drawerShown == "" {
			a.drawerOpenKey = ""
			a.drawerClosing = false
			return
		}
		if !a.drawerClosing {
			a.drawerClosing, a.drawerExitAt = true, c.Now()
			// 退场一开始就把「已起步的抽屉」清掉：否则同一抽屉关掉后马上重开会被
			// drawerEnterStep 当成「不是新抽屉」而丢掉入场动画。退场进度由
			// drawerExitAt 独立计时（见 drawerAnimOffset），不依赖 pose 状态。
			a.drawerOpenKey = ""
			// 关抽屉只清滚动锚点，不重置跟随开关：用户手动关掉跟随/手动
			// 滚动后，偏好要跨抽屉保留（见 App.PersistFollow）。
			if a.drawerShown == DrawerDanmaku {
				a.danmakuScrollIdx = -1
				a.danmakuScrollPending = false
				a.danmakuVisibleFirst, a.danmakuVisibleLast = -1, -1
				a.danmakuListReady = false
			}
		} else if drawerExitDone(a.drawerExitAt, c.Now(), c.Now().Sub(a.drawerExitAt) < drawerIn) {
			// 退场动画走完：面板已经滑到窗口外，这一帧起真正移出视图。放在构建
			// 之前，省掉最后一帧的整窗重绘。
			a.drawerShown, a.drawerClosing = "", false
			a.drawerOpenKey = ""
			if a.drawerExitTimer != nil {
				a.drawerExitTimer()
				a.drawerExitTimer = nil
			}
			if a.drawerOffset == nil {
				a.drawerOffset = ui.NewSignal(ui.Point{})
			}
			a.drawerOffset.Set(ui.Point{})
			return
		}
	} else {
		a.drawerShown, a.drawerClosing = a.Drawer, false
	}
	// 渲染用的 key：退场时用最后显示的那个。
	key := pick(a.Drawer == "", a.drawerShown, a.Drawer)

	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	winH := c.Size().Get().Height
	// min(92vh, 100vh - 54px)：54 是播放栏高度，抽屉不盖住它。
	h := min(winH*0.92, winH-54)

	// 入场：换抽屉 / 重新打开时记下起始时间，面板从窗口下方（偏移 h）往上滑。
	// 退场时不参与（key 用 drawerShown）。
	if !a.drawerClosing {
		if a.Drawer != a.drawerOpenKey {
			if a.drawerOffset == nil {
				a.drawerOffset = ui.NewSignal(ui.Point{})
			}
			a.drawerOffset.Set(ui.Point{})
		}
		_, a.drawerOpenKey, a.drawerEnterAt =
			drawerEnterStep(a.Drawer, a.drawerOpenKey, a.drawerEnterAt, c.Now())
	}
	// 动画进度用「布局位移」算，不用 transform（见 drawerAnimOffset）：入场从
	// h 升到 0、退场从 0 降到 h；未走完就请下一帧（AnimationFrame 会整视图重建，
	// 这正是重算布局位置所需的）。
	startAt := a.drawerEnterAt
	if a.drawerClosing {
		startAt = a.drawerExitAt
	}
	if a.drawerSlide == nil {
		a.drawerSlide = ui.NewAnimatedDetached(0, ui.Smooth)
	}
	moving := !startAt.IsZero() && c.Now().Sub(startAt) < drawerIn
	// 入退场位移：持久动画值按时间戳起跳（easeOutCubic = ui.EaseOut），
	// 面板 Bottom 与遮罩不透明度用 style.Dynamic 跟随它和拖拽信号，
	// 220ms 过渡期间只布局/重绘，不再逐帧重建整窗。
	if a.drawerAnim == nil {
		a.drawerAnim = ui.NewAnimatedDetached(0, ui.Animation{})
	}
	if a.drawerAnimStart != startAt || a.drawerAnimClosing != a.drawerClosing || a.drawerAnimH != h {
		a.drawerAnimStart, a.drawerAnimClosing, a.drawerAnimH = startAt, a.drawerClosing, h
		cur, _ := drawerAnimOffset(moving, a.drawerClosing, startAt, c.Now(), h)
		target := float32(0)
		if a.drawerClosing {
			target = h
		}
		if moving {
			remaining := startAt.Add(drawerIn).Sub(c.Now())
			if remaining <= 0 {
				a.drawerAnim.Jump(target)
			} else {
				a.drawerAnim.Jump(cur)
				a.drawerAnim.Animate(target, ui.Animation{Duration: remaining, Ease: ui.EaseOut})
			}
		} else {
			a.drawerAnim.Jump(target)
		}
		if a.drawerClosing && a.drawerExitTimer == nil {
			a.drawerExitTimer = c.After(drawerIn+time.Millisecond, func() { a.Update(func() {}) })
		}
	}
	if !a.drawerClosing && a.drawerExitTimer != nil {
		a.drawerExitTimer()
		a.drawerExitTimer = nil
	}
	offset, _ := drawerAnimOffset(moving, a.drawerClosing, startAt, c.Now(), h)
	_ = offset
	overlay := ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill))
	// 遮罩跟着面板位置直接改不透明度：贴底 12%、滑到底 0%。
	overlay.Style(style.Dynamic(func() style.Attr {
		off := a.drawerAnim.Get()
		if a.drawerOffset != nil {
			off += a.drawerOffset.Get().Y
		}
		return style.Background(style.Hex("#0f172a").Alpha(0.12 * drawerFade(off, h)))
	}))
	overlay.Children(func() {
		// One shared blur sits behind the entire drawer. A thin tinted veil,
		// directional sheen and rim provide depth without stacking opaque fills.
		// Cards keep plain fills so scrolling does not add more backdrop passes.
		//
		// 位移走 Bottom（布局）而不是 AnimatePose 的 transform：软件渲染器对带
		// transform 的 op 一律逐像素重绘，整棵抽屉子树（面板 + 卡片 + 文字）都会
		// 中招（见 drawerAnimOffset 的实测）。每帧重建 ≈0.5ms，远小于省下的绘制。
		// 面板的边：原版 `[data-slot="wrapper"] > section` 只有 **border-top**
		// （1px var(--glass-border)），左右 / 下那圈 1px 亮边来自 `::after` 的
		// --liquid-rim 聚光描边（inset:0 / padding 1px / mask exclude，**不占布局**）。
		// 此前原生版用 `Border(1, GlassBorder)` 画满四边：那 1px 是**布局边框**
		// （Border 会占掉元素内部 1px），左右各吃掉 1px ⇒ 抽屉正文比原版窄 2px
		// （既有的残留差异）。改成「上边 1px 布局边 + 全圈 1px 不占布局的聚光
		// 描边」（paintPlayerRim 画的就是 --liquid-rim；面板面积大，走其中的
		// 定向光带分支），正文宽度与原版逐值对齐。
		// TODO(mygo 1.0): .Bottom(-offset) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Bottom(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(h) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .BorderColor(a.Theme.GlassBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .InsetShadow(a.Theme.Highlight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		panel := ui.Column().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Height(h), style.Overflow(style.Clip), style.BorderColor(a.Theme.GlassBorder), style.Shadow(style.BoxShadow{X:

		// `::after`：整圈 1px 聚光描边（原版 inset:0 + padding 1px + mask
		// exclude，不占布局）。::after 没有 opacity 覆写 ⇒ 整圈 1；面板面积大，
		// 走 paintPlayerRim 的定向光带分支。

		0, Y: 1, Blur: 1, Spread: 0, Color: a.Theme.Highlight, Inset: true}, style.BoxShadow{X: 0, Y: -16, Blur: 50, Spread: 0, Color: shadowInk.Alpha(0.08)}), style.BorderWidth(1, 0, 0, 0), style.Radius(18, 18, 0, 0)).Label("内容抽屉").
			Material(cssGlassLayer(drawerBlurRadius, a.Theme.panelFill(), a.Theme.glassSheen(), a.Theme.glassSheenFade())).
			Draw(func(p *ui.Painter, r ui.Rect) {
				paintPlayerRim(p, r, 18, 0.65)
			})

		// v0.4.5 的 Draggable：按住面板空白处（表头、边距——正文的滚动区是
		// 更内层的交互元素，不会抢走手势）往下拖，松手弹回或被甩到底关闭。
		// 偏移叠在布局位移之上。
		// Rigid：向上拖到 0 就停住，不能再被橡胶带拉出负偏移（用户报
		// 「表头可以按住往上拖」）。向下仍然可拖到 h 关闭；Bounds 的
		// 0..h 与原版「只往下滑」一致。
		// 拖拽自己做而不用 ui.Draggable：视图每帧重建，Draggable 的手势状态挂在
		// 元素上，重建后手势就断了（按下与第一次移动之间就换了一棵树）。
		// 面板带 Key：按压按 Key 跨重建收养（fork 的 pressOrphanKey），移动事件
		// 会继续送到新元素上的同一个 handler。
		panel.Style(style.Dynamic(func() style.Attr {
			off := a.drawerAnim.Get()
			if a.drawerOffset != nil {
				off += a.drawerOffset.Get().Y
			}
			return style.Bottom(-off)
		}))
		a.drawerDragPanel(panel, h)
		// 正文按 key 渲染（退场时 a.Drawer 已空，临时摆回最后显示的 key）。
		real := a.Drawer
		a.Drawer = key
		panel.Children(func() {
			a.drawerHeader()
			a.drawerBody()
		})
		// 只有渲染期间没人动过 a.Drawer 时才把临时的 key 摆回原值。
		// 若表头 / 正文的动作改了它（最典型的是点关闭键 a.Drawer = ""，
		// 或点条目跳到别的抽屉），那正是用户的意图——此前无条件
		// `a.Drawer = real` 会把它改回去，关闭键因此点了没反应。
		if a.Drawer == key {
			a.Drawer = real
		}
		// DragOffset 是本帧面板实际显示的偏移（跟手 / 回弹途中都算），
		// 叠在布局位移之上，用它让遮罩跟着下滑变淡。
		// TODO(mygo 1.0): DragOffset is gone: .Draggable(offset, options) writes the offset, a *ui.Signal[ui.Point]
		// drawerOffset 由 openDrawer 建立；直接摆状态跑抽屉（测试）时可能还
		// 没有它。
		var dragOff float32
		if a.drawerSlideBusy && a.drawerSlide != nil {
			dragOff = a.drawerSlide.Peek()
		} else if a.drawerOffset != nil {
			dragOff = a.drawerOffset.Peek().Y
		}
		// TODO(mygo 1.0): .Transitioning() returns a ui.Reader[bool] in 1.0: read it with Get in a binding
		trans := panel.Transitioning()
		// 不在任何过渡里的元素（例如手动摆好状态、直接跑抽屉的测试）拿到的
		// reader 是 nil：当作没有过渡。
		transitioning := trans != nil && trans.Get()
		if !a.drawerClosing && !a.drawerSlideBusy && drawerDismissed(dragOff, h, transitioning) {
			// 拖拽已经把它滑出去了，下一帧走退场收尾（offset 保持，别弹回）。
			a.closeDrawer()
		}
	})
	if a.drawerSlideBusy && a.drawerSlide != nil && a.drawerSlide.Settled() {
		a.drawerSlideBusy = false
		slideY := a.drawerSlide.Peek()
		if a.drawerOffset != nil {
			a.drawerOffset.Set(ui.Point{X: 0, Y: slideY})
		}
		if slideY >= h-0.5 && !a.drawerClosing {
			a.closeDrawer()
		}
	}
	// 松手后的弹簧把位置镜像回 drawerOffset（面板/遮罩都绑它）：Effect 跟着
	// drawerSlide 信号逐帧写回，落定后清 busy 并在需要时走退场——全程不重建
	// 整窗，也不依赖下一帧重建才收尾。
	ui.Effect(func() {
		y := a.drawerSlide.Get()
		if !a.drawerSlideBusy {
			return
		}
		if a.drawerOffset == nil {
			a.drawerOffset = ui.NewSignal(ui.Point{})
		}
		a.drawerOffset.Set(ui.Point{X: 0, Y: y})
		if a.drawerSlide.Settled() {
			a.drawerSlideBusy = false
			if y >= h-0.5 && !a.drawerClosing {
				a.closeDrawer()
			}
			a.Update(func() {})
		}
	})
	// 点覆盖层空白处关闭（面板在它上面，点面板不会关）。退场中不再响应。
	if !a.drawerClosing {
		overlay.OnClick(func() { a.closeDrawer() })
	}
}

// drawerHeaderFillAlpha gives the header a subtle separation above the shared glass.
const drawerHeaderFillAlpha = 0.20

// drawerHeader 是抽屉头部（`[data-slot="wrapper"] > section > header`）：
// 高 48、右侧留 44 给绝对定位的关闭键、下边框 1px rgba(100,116,139,0.14)。
// 表头里放：抽屉自己的 tab（或标题）+ 刷新键。
// drawerDragPanel 给抽屉面板挂头部拖拽：向下拖到一定比例松手关闭，向上
// 被 Rigid 钳在 0（用户确认「向下拖动关闭倒是还可以」）。
func (a *App) drawerDragPanel(panel ui.Element, h float32) {
	panel.Key("drawer-panel")
	panel.OnPointer(func(ev ui.PointerEvent) {
		now := ui.Current().Now()
		switch ev.Kind {
		case ui.PointerPress:
			if a.drawerSlideBusy && a.drawerSlide != nil {
				y := a.drawerSlide.Peek()
				a.drawerSlide.Stop()
				a.drawerSlideBusy = false
				if a.drawerOffset != nil {
					a.drawerOffset.Set(ui.Point{X: 0, Y: y})
				}
			}
			a.drawerDragFrom = ev.Window.Y
			if a.drawerOffset != nil {
				a.drawerDragBase = a.drawerOffset.Peek().Y
			} else {
				a.drawerDragBase = 0
			}
			a.drawerDragLastY, a.drawerDragLastAt = ev.Window.Y, now
			a.drawerDragVel = 0
			a.drawerDragging = true
		case ui.PointerMove:
			if !a.drawerDragging || ev.Button != 0 {
				return
			}
			y := a.drawerDragBase + (ev.Window.Y - a.drawerDragFrom)
			y = min(max(y, 0), h)
			if dt := now.Sub(a.drawerDragLastAt).Seconds(); dt > 0 {
				a.drawerDragVel = (ev.Window.Y - a.drawerDragLastY) / float32(dt)
			}
			a.drawerDragLastY, a.drawerDragLastAt = ev.Window.Y, now
			if a.drawerOffset == nil {
				a.drawerOffset = ui.NewSignal(ui.Point{})
			}
			a.drawerOffset.Set(ui.Point{X: 0, Y: y})
		case ui.PointerRelease, ui.PointerCancel:
			if !a.drawerDragging {
				return
			}
			a.drawerDragging = false
			cur := a.drawerDragBase
			if a.drawerOffset != nil {
				cur = a.drawerOffset.Peek().Y
			}
			// 与 main 的 ui.Draggable{Snap: drawerSnap(h)} 同一条：松手位置按
			// 甩出的速度投影后再取最近落点（0 弹回 / h 甩下去），走 Smooth 弹簧。
			// 与 ui.Draggable 同一条速度判定：松手前静止超过 50ms 视为没甩；
			// 甩出速度封顶 8000 DIP/s。
			vel := a.drawerDragVel
			if now.Sub(a.drawerDragLastAt) > 50*time.Millisecond {
				vel = 0
			}
			if vel > 8000 {
				vel = 8000
			} else if vel < -8000 {
				vel = -8000
			}
			target := a.drawerDragBase
			if ev.Kind == ui.PointerRelease {
				projected := ui.Project(cur, vel)
				target = drawerSnap(h)(ui.Point{X: 0, Y: projected}).Y
			}
			if a.drawerSlide != nil {
				a.drawerSlide.Stop()
				a.drawerSlide.Jump(cur)
				a.drawerSlide.Animate(target, ui.Animation{Spring: ui.SpringOptions{
					Duration: 500 * time.Millisecond,
					Velocity: vel,
				}})
				a.drawerSlideBusy = true
			} else {
				if a.drawerOffset == nil {
					a.drawerOffset = ui.NewSignal(ui.Point{})
				}
				a.drawerOffset.Set(ui.Point{X: 0, Y: target})
				if target >= h-0.5 && !a.drawerClosing {
					a.closeDrawer()
				}
			}
		}
	})
}

func (a *App) drawerHeader() {
	t := a.Theme
	// HeroUI 的 DrawerHeader/DrawerBody 都是 px-6（24），所以表头左边距
	// 与正文一致；右侧 44 给绝对定位的关闭键让位。
	//
	// A light veil keeps the header in the same translucent pane as its content.
	// TODO(mygo 1.0): .Background(t.glassVeil(style.Hex("#ffffff").Alpha(drawerHeaderFillAlpha), "#1c2c42", .24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Height(48), style.NoShrink(true), style.Padding(0, 44, 0, 24), style.Gap(8), style.Align(style.Center), style.Background(t.glassVeil(style.Hex("#ffffff").Alpha(drawerHeaderFillAlpha), "#1c2c42", .24))).
		Children(func() {
			a.drawerTabs()
			// 原版 drawer header 默认类是 flex + px-6 py-4（无 justify / 无弹性占位），
			// 组件又不加 spacer，所以表头内容全部靠左排（刷新键紧跟在 tab 后面，
			// 不是被推到右边）。收藏抽屉例外：横向滚动的收藏夹 tab 自己 flex:1，
			// 把右侧的滚动键与刷新键顶到右边。
			if a.refreshable() {
				// 原版刷新键：20px #333（弹幕抽屉是 18px，见下）。
				refreshSize := float32(20)
				if a.Drawer == DrawerDanmaku {
					refreshSize = 18
				}
				// 刷新键的形态按抽屉分流（原版两种不同的按钮实现，见
				// refreshKeyStateFor）：历史抽屉「图标自转」、弹幕/评论抽屉
				// 「Spinner 替掉图标」，两者的加载期都必须禁用。
				histLoading := a.Drawer == "history" && a.list().Loading
				extraLoading := a.ExtrasLoading
				if a.DanmakuTab == TabSubtitle {
					extraLoading = extraLoading || a.SubtitlesLoading
				}
				st := refreshKeyStateFor(a.Drawer, a.HistTab,
					histLoading, a.DanmakuLoading || extraLoading, a.RepliesLoading)
				a.headerButtonOff("drawer-refresh", st.Label, iconRefresh, refreshSize, style.Hex("#333333"), st.Spin, st.Spinner, func() {
					if a.Act.Reload != nil {
						a.Act.Reload()
					}
				})
			}
			// 原版历史抽屉的顺序是「tab」「刷新」「隐身」，隐身开关在刷新键右边。
			if a.Drawer == "history" && a.HistTab == HistHistory {
				a.incognitoSwitch()
			}
		})
	// 分割线：灰蓝暗线 + 下方 1px 白高光，模拟玻璃截面（原版 header 的
	// border-bottom + box-shadow 两层）。
	ui.Box().Style(style.Width(style.Fill), style.Height(2), style.NoShrink(true)).Children(func() {
		// TODO(mygo 1.0): .Background(style.Hex("#64748b").Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.NoShrink(true), style.Background(style.Hex("#64748b").Alpha(0.14)))
		// TODO(mygo 1.0): .Background(pick(t.Mode == "dark", t.Highlight, style.Hex("#ffffff").Alpha(0.40))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.NoShrink(true), style.Background(pick(t.Mode == "dark", t.Highlight, style.Hex("#ffffff").Alpha(0.40))))
	})

	// 关闭键浮在右上角（原版是绝对定位的 close 按钮）。圆角是 HeroUI 按钮默认的
	// md（8），不是工具键的 6；材质与并排的动作键同一套（headerAction）。
	ui.Box().Style(style.Position(style.Absolute), style.Right(10), style.Top(8)).Children(func() {
		b := ui.ButtonBase().Key("drawer-close").Style(style.Width(32), style.Height(32), style.Radius(8), style.Align(style.Center), style.Justify(style.Center)).
			Label("关闭").Tooltip("关闭")
		t.headerAction(b, false, 8)
		b.Children(func() {
			// TODO(mygo 1.0): .TextColor(t.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconClose).Style(style.Width(14), style.Height(14), style.TextColor(t.Muted))
		})
		b.OnClick(func() {
			a.closeDrawer()
		})
	})
}

// searchDrawerTitle 是搜索抽屉表头的标题：关键词不为空时带上它（长词截断），
// 否则退回「搜索」。
func searchDrawerTitle(query string) string {
	q := strings.TrimSpace(query)
	if q == "" {
		return "搜索"
	}
	const maxRunes = 10
	r := []rune(q)
	if len(r) > maxRunes {
		q = string(r[:maxRunes]) + "…"
	}
	return "搜索「" + q + "」"
}

// drawerTabs 画抽屉表头左边的部分：列表抽屉是 tab，其余是一个标题。
func (a *App) drawerTabs() {
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch a.Drawer {
	case DrawerSearch:
		// 原版 searchList 表头：「搜索」标题 + 排序 tab。
		// 抽屉会盖住主窗的搜索药丸，标题里带上关键词：翻结果时不用关抽屉
		// 也知道自己在看哪次搜索（浮窗里尤其重要）。
		// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#334155"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(searchDrawerTitle(a.Query)).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true), style.TextColor(a.Theme.text(style.Hex("#334155"))), style.NoShrink(true), style.MaxWidth(220))
		a.tabs("sort", []tabItem{
			{Key: SortTotal, Label: "综合"},
			{Key: SortClick, Label: "最多播放"},
			{Key: SortUpdate, Label: "最新发布"},
		}, a.SortOrder, func(k string) {
			a.SortOrder = k
			a.reload()
		})
	case "popular":
		a.tabs("rec", []tabItem{
			{Key: RecHot, Label: "热门"},
			{Key: RecRecommend, Label: "推荐"},
		}, a.RecTab, func(k string) {
			a.RecTab = k
			a.reload()
		})
	case "history":
		a.tabs("hist", []tabItem{
			{Key: HistHistory, Label: "观看历史"},
			{Key: HistWatchLater, Label: "稍后再看"},
		}, a.HistTab, func(k string) {
			a.HistTab = k
			a.reload()
		})
		// 隐身开关（只在「观看历史」页）由 drawerHeader 在刷新键右边渲染，
		// 顺序与原版一致（tab → 刷新 → 隐身）。
	case "favorite":
		// 原版 collectList 表头文案「收藏列表」（14/600 #334155，字重由 header 的
		// 全局规则统一给出）。
		// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#334155"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("收藏列表").Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true), style.TextColor(a.Theme.text(style.Hex("#334155"))), style.NoShrink(true))
		// 原版表头**不判空**：收藏夹还没回来（或一个都没有）时照样画左右滚动键
		// 与（空的）胶囊容器，空态只出现在正文里（.history-empty-tip）。之前这里
		// 直接换成一行「暂无收藏内容」，既和正文的空态重复，也把两个滚动键藏掉了。
		a.collectScrollBtn("collect-left", "向左滚动", -200)
		ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Grow(1), style.MinWidth(0), style.Height(32)).
			Key("scroll:collect").TrackScroll(a.CollectScroll).Children(func() {
			// 收藏夹胶囊一排也是 HeroUI 的 <Tabs aria-label="收藏夹切换">：
			// 整排是 role=tablist + FocusGroup，每颗胶囊是 role=tab + aria-selected。
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).
				Role(ui.RoleTabList).FocusGroup(ui.Horizontal).Label("收藏夹切换").
				Children(func() {
					var els []ui.Element
					for _, f := range a.Folders {
						els = append(els, a.folderTab(f))
					}
					tabArrowSelect(els, func(i int) { a.selectFolderByIndex(i) })
				})
		})
		a.collectScrollBtn("collect-right", "向右滚动", 200)
	case "feed":
		// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#334155"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("动态列表").Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true), style.TextColor(a.Theme.text(style.Hex("#334155"))), style.NoShrink(true))
	case DrawerUp:
		a.upHeader()
	case DrawerParts:
		// 用户 issue #37 ①：从列表抽屉点进来的选集，表头最前面放一个返回键
		//（回到上一层列表，并保留它离开时的滚动位置）。
		if a.DrawerBack != "" {
			a.headerButton("parts-back", "返回上一层列表", iconLeft, 18, style.Hex("#888888"), func() {
				a.backToDrawer()
			})
		}
		a.partsHeader()
	case DrawerDanmaku:
		a.danmakuTabs()
	case DrawerPlaylist:
		a.playlistTabs()
	case DrawerSeries:
		// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#334155"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(a.seriesLabel()).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true), style.TextColor(a.Theme.text(style.Hex("#334155"))), style.NoShrink(true))
		// 旧版的「播放全部」：把整个合集当队列从第一条开始放。
		// 原版 seriesList 的按钮有二态：列表为空或正在拉取时禁用
		//（isDisabled / isLoading），拉取中画 Spinner 替代播放图标。
		spinner, enabled := seriesPlayAllSpec(a.SeriesPlayAllPending,
			len(a.ListFor(DrawerSeries).Cards) > 0)
		b := ui.ButtonBase().Key("series-play-all").Style(style.Height(32), style.Padding(0, 12), style.Radius(Radius), style.Align(style.Center), style.Justify(style.Center)).Label("播放全部")
		// 禁用键不挂 tooltip：0.11 的禁用元素收不到指针，1.0 里 tooltip 仍会弹，
		// 就成了「禁用键也有悬停反馈」（TestHeaderActionDisabledHasNoFeedback）。
		b.Disabled(!enabled)
		if enabled {
			b.Tooltip("播放合集中的全部视频")
		}
		{
			a.Theme.headerAction(b, false, Radius)
			b.Children(func() {
				ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
					if spinner {
						// 原版 isLoading 时 HeroUI 画 Spinner 替代 <Play />。
						// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#2563eb"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Spinner().Style(style.Width(16), style.Height(16), style.TextColor(a.Theme.text(style.Hex("#2563eb"))))
					} else {
						// 原版 <Play fill="#666" size={16} theme="filled" />：灰色圆盘
						// + 挖白三角（逐色 Image）。
						// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#666666"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Image(iconPlayFilled).Style(style.Width(16), style.Height(16), style.TextColor(a.Theme.text(style.Hex("#666666"))))
					}
					// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#475569"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("播放全部").Style(style.FontSize(12), style.TextColor(a.Theme.text(style.Hex("#475569"))))
				})
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			b.OnClick(func() {

				if enabled && a.Act.SeriesPlayAll != nil {
					a.Act.SeriesPlayAll()

				}

			})
		}
	default:
		// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#334155"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(a.drawerTitle()).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true), style.TextColor(a.Theme.text(style.Hex("#334155"))), style.NoShrink(true))
	}
}

// upHeader 是 UP 空间抽屉的表头（原版 upVideoList.tsx）：
// 「{名字}」的空间 + 关注 / 已关注 + 视频 / 合集 tab。
func (a *App) upHeader() {
	// 原版 upVideoList 表头：「name」的空间（14/600 #334155，见 header 全局规则）
	// + 粉丝数（12 default-500）+ 关注键（min-w 70、图标 14）。
	// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#334155"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Textf("「%s」的空间", a.UpName).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true), style.MaxWidth(200), style.TextColor(a.Theme.text(style.Hex("#334155"))), style.NoShrink(true))
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.UpFans > 0 {
		// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#71717a"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("粉丝 "+fanCount(a.UpFans)).Style(style.FontSize(12), style.SingleLine(true), style.TextColor(a.Theme.text(style.Hex("#71717a"))), style.NoShrink(true))
	}

	label, spinner := upFollowSpec(a.UpFollowPending, a.UpFollowed)
	b := ui.ButtonBase().Key("up-follow").Style(style.MinWidth(70), style.Height(32), style.Padding(0, 12), style.Radius(Radius), style.Align(style.Center), style.Justify(style.Center)).Label(label).Tooltip(label)
	// 原版关注键在「查关注状态 / 关注请求在途」时禁用（isCheckingFollow /
	// isFollowingLoading）：挡住连点，避免 follow 与 unfollow 各发一次。
	b.Disabled(a.UpFollowPending)
	a.Theme.headerAction(b, false, Radius)
	b.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if spinner {
			// 原版 <Spinner size="sm" />：转圈替代图标 + 文案。
			// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#2563eb"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Spinner().Style(style.Width(16), style.Height(16), style.TextColor(a.Theme.text(style.Hex("#2563eb"))))
			return
		}
		ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
			// 原版：关注态是 Close #666 + 默认字色；未关注是 Add + text-primary。
			// TODO(mygo 1.0): .TextColor(a.Theme.text(pick(a.UpFollowed, style.Hex("#666666"), style.Hex("#2563eb")))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(pick(a.UpFollowed, iconFollowed, iconFollow)).Style(style.Width(14), style.Height(14), style.TextColor(a.Theme.text(pick(a.UpFollowed, style.Hex("#666666"), style.Hex("#2563eb")))))
			// TODO(mygo 1.0): .TextColor(a.Theme.text(pick(a.UpFollowed, style.Hex("#3f3f46"), style.Hex("#2563eb")))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(style.FontSize(14), style.TextColor(a.Theme.text(pick(a.UpFollowed, style.Hex("#3f3f46"), style.Hex("#2563eb")))))
		})
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	b.OnClick(func() {

		if !a.UpFollowPending && a.Act.ToggleFollow != nil {
			a.Act.ToggleFollow()

		}

	})

	a.tabs("up", []tabItem{
		{Key: UpTabVideos, Label: "视频"},
		{Key: UpTabSeries, Label: "合集"},
	}, a.UpTab, func(k string) {
		a.UpTab = k
		a.reload()
	})
}

// upFollowSpec 给出 UP 空间表头关注键这一帧的文案与是否转圈。
//
// 原版 upVideoList 的按钮：
//
//	isCheckingFollow（关注状态还在查）→ Spinner，禁用
//	isFollowingLoading（关注 / 取关在途）→ isLoading，禁用
//	已关注                              → Close 图标 + 「已关注」
//	否则                                → Add 图标 + 「关注」
//
// pending 为真是前两种：转圈并禁用（文案保持「关注」，让 Find / tooltip 稳定）。
func upFollowSpec(pending, followed bool) (label string, spinner bool) {
	if pending {
		return "关注", true
	}
	return pick(followed, "已关注", "关注"), false
}

// ---------------------------------------------------------- 抽屉内的窄窗响应式
//
// 原版 globals.css 还有两条宽度媒体查询此前没接（上一轮补了主区的 ≤680）：
//
//	@media (max-width: 520px)  历史抽屉的隐身开关 min-width 92→66、文字标签隐藏
//	@media (max-width: 420px)  弹幕分组左列 64→54、gap 10→8、inline 内边距 12→10
//
// 两条断点都是**视口**宽度（媒体查询作用于窗口，不是抽屉面板），所以取
// c.Size() 的宽。抽成纯函数便于单测断点与取值。

const (
	// incognitoNarrowWidth / danmakuNarrowWidth 与 globals.css 的媒体查询阈值一致。
	incognitoNarrowWidth = 520
	danmakuNarrowWidth   = 420

	// danmakuLabelHeight 是 `.danmaku-time-label` 的高度：line-height:1 的
	// 13px 行盒 + 上下 padding 3px。mygo 的行高取字体度量的硬底（13px 字体
	// 的自然行盒约 20px），压不到 13，所以给标签显式 Height 固定胶囊高度；
	// 横向 padding 保留 5px，竖向 padding 去掉（否则文字会在 19px 盒里下坠）。
	danmakuLabelHeight = 19

	// danmakuTotalHeight / danmakuTotalShift 对应 `.danmaku-time-total` 的
	// `font-size:11px; line-height:1.2`（行盒 13.2px）。mygo 的行高硬底是
	// 11px 字体的自然行盒约 17px，压不到 13.2，所以固定元素盒高；原版行盒
	// 比自然行盒矮，字形在上下各溢出约 1.9px（负 half-leading），再把字形
	// 上移同样的量，让「N 条」的落点与原版一致。
	danmakuTotalHeight = 13.2
	danmakuTotalShift  = -1.9

	// danmakuRepeatCountHeight / danmakuRepeatCountShift 对应
	// `.danmaku-repeat-count` 的 `font-size:10px; height:18px; line-height:16px`。
	// 框架自然行盒约 15px（10×1.5），比原版 18px 矮 3px；显式 Height + Translate
	// 把 ×N 胶囊压回原版高度。
	danmakuRepeatCountHeight = 18.0
	danmakuRepeatCountShift  = 1.5
)

// windowWidth 是这一帧的窗口宽度（DIP）——抽屉里的媒体查询断点按视口宽度判定。
func windowWidth() float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w := c.Size().Get().Width
	return w
}

// danmakuGroupMaxHeight 是 `.danmaku-time-group` 的 `max-height: 80dvh`。
// viewportH 是窗口（视口）高度。
func danmakuGroupMaxHeight(viewportH float32) float32 {
	return max(0, 0.8*viewportH)
}

// danmakuMessageListMaxHeight 是 `.danmaku-message-list` 的
// `max-height: calc(80dvh - 20px)`：同一秒里弹幕很多时，消息列不跟着分组
// 无限长高，而是在分组内滚动（原版 overflow-y:auto）。
func danmakuMessageListMaxHeight(viewportH float32) float32 {
	return max(0, 0.8*viewportH-20)
}

// incognitoLayout 给出隐身开关这一帧的 min-width 与是否画「隐身」文字标签
// （原版 .history-incognito-switch / .history-incognito-label 的 ≤520 分支：
// min-width 收到 66，文字 display:none，只剩图标 + 轨道）。
func incognitoLayout(width float32) (minWidth float32, showLabel bool) {
	if width <= incognitoNarrowWidth {
		return 66, false
	}
	return 92, true
}

// danmakuRowLayout 是弹幕分组行（.danmaku-time-group）在某个窗口宽度下的
// 左列宽 / 元素间距 / 左右内边距取值。
type danmakuRowLayout struct {
	Col, Gap, PadInline float32
}

// danmakuRowLayoutFor 按窗口宽度给出弹幕分组行的布局：基线 grid-template-columns
// 64px / gap 10 / padding-inline 12；≤420 时 54 / 8 / 10。
func danmakuRowLayoutFor(width float32) danmakuRowLayout {
	if width <= danmakuNarrowWidth {
		return danmakuRowLayout{Col: 54, Gap: 8, PadInline: 10}
	}
	return danmakuRowLayout{Col: 64, Gap: 10, PadInline: 12}
}

// incognitoTip 是隐身开关的 tooltip（原版 historyList 的 Tooltip content）：
// 开着时提示关掉的后果，关着时提示打开的效果。
func incognitoTip(on bool) string {
	return pick(on,
		"关闭后恢复云端播放记录与进度同步",
		"开启后不读取或上报云端播放记录与进度")
}

// historyRefreshLabel 是历史抽屉刷新键的文案（原版按 tab 切换 aria-label）。
func historyRefreshLabel(tab string) string {
	if tab == HistWatchLater {
		return "刷新稍后再看"
	}
	return "刷新历史记录"
}

// incognitoInk 是隐身开关的墨色（图标 / 文字 / 轨道都用它）：开启时青
// #0e7490，关闭时 #64748b。原版 `.history-incognito-switch[data-active="true"]`
// 把图标与文字都改成青色。
func incognitoInk(on bool) style.Color {
	return pick(on, style.Hex("#0e7490"), style.Hex("#64748b"))
}

// incognitoTrack 画开关右端的小轨道（原版 .history-incognito-track /
// .history-incognito-thumb）：27×16（padding 2、圆角 999、内凹影）、
// 滑块 12，打开时右移 11。抽屉表头与设置菜单里那颗开关共用它。
func incognitoTrack(on bool) {
	// TODO(mygo 1.0): .InsetShadow(style.Hex("#0f172a").Alpha(0.10)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(pick(on, style.Hex("#0891b2"), style.Hex("#64748b").Alpha(0.32))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Width(27), style.Height(16), style.NoShrink(true), style.Radius(RadiusPill), style.Padding(2), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.10), Inset: true}), style.Background(pick(on, style.Hex("#0891b2"), style.Hex("#64748b").Alpha(0.32)))).
		Children(func() {
			ui.Box().Style(style.Width(12), style.Height(12), style.Radius(RadiusPill), style.Background(style.Hex("#ffffff")), style.Margin(0, 0, 0, pick(on, float32(11), float32(0))))
		})
}

// 32 高、图标 + 文字 + 一个小轨道。打开后不读也不写云端进度。
func (a *App) incognitoSwitch() {
	// 原版 .history-incognito-switch：min-width 92、高 32、gap 7、padding 0 8、
	// 圆角 8、1px 边 rgba(100,116,139,.2)、底 rgba(255,255,255,.34)，
	// 内高光 + 淡投影；开启时转青（#0e7490 / 底 rgba(207,250,254,.5)）。
	// ≤520 时原版把 min-width 收到 66 并隐藏文字标签（只剩图标 + 轨道）。
	minW, showLabel := incognitoLayout(windowWidth())
	// 原版这颗键是 `role="switch"` + `aria-checked={isIncognitoMode}`：读屏用户
	// 需要听到开关的「开/关」状态。mygo 对应 RoleSwitch + Checked(on)（两者都读
	// 同一个 a.Incognito，与图标 filled/outline、轨道色、底色同源）。
	// TODO(mygo 1.0): .MinWidth(minW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key("incognito").Style(style.MinWidth(minW), style.Height(32), style.Padding(0, 8), style.Radius(Radius)).Role(ui.RoleSwitch).Label("隐身").Tooltip(incognitoTip(a.Incognito)).
		Checked(a.Incognito)
	// 与表头其它动作键同一套材质与按压 / 焦点环。开启态**不**铺选中底色
	//（用户 2026-10-18 晚间 ②：那块青色底太突兀）—— 状态只由图标墨色
	//（incognitoInk）与图标 filled 表达，三个入口（标题栏 / 设置菜单 / 这里）
	// 同一套视觉。
	a.Theme.headerAction(b, false, Radius)
	ink := incognitoInk(a.Incognito)
	b.Children(func() {
		ui.Row().Style(style.Gap(7), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(a.Theme.text(ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(pick(a.Incognito, iconMaskFilled, iconMask)).Style(style.Width(15), style.Height(15), style.TextColor(a.Theme.text(ink)))
			// .history-incognito-label：12px / 650 / line-height 1；≤520 时不画
			//（原版 display:none，min-width 同步收到 66）。
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if showLabel {
				// TODO(mygo 1.0): .TextColor(a.Theme.text(ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("隐身").Style(style.FontSize(12), style.FontWeight(650), style.TextColor(a.Theme.text(ink)))
			}
			incognitoTrack(a.Incognito)
		})
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	b.OnClick(func() {

		if a.Act.ToggleIncognito != nil {
			a.Act.ToggleIncognito()

		}

	})
}

// seriesLabel 是合集抽屉的标题（旧版显示「名字 (条数)」）。
func (a *App) seriesLabel() string {
	for _, s := range a.SeriesList {
		if s.ID == a.SeriesID {
			return fmt.Sprintf("%s (%d)", s.Title, s.Count)
		}
	}
	if a.SeriesName != "" {
		return a.SeriesName
	}
	return "合集"
}

// seriesPlayAllSpec 给出合集抽屉表头「播放全部」这一帧是否转圈 / 是否可点。
//
// 原版 seriesList 的按钮：
//
//	isDisabled={seriesVideos.length === 0}  列表为空 → 禁用 + 点不动
//	isLoading={isPlayingAll}                 拉取在途 → Spinner（替掉 <Play />）+ 禁用
//
// pending 为真时转圈且禁用；否则列表为空也禁用（原版点空白不会有任何反应，
// 原生版此前会每点一次起一套分页 + 详情请求，且没有反馈）。
func seriesPlayAllSpec(pending, hasVideos bool) (spinner, enabled bool) {
	if pending {
		return true, false
	}
	return false, hasVideos
}

// refreshable 返回这个抽屉的表头有没有刷新键。原版里搜索抽屉（searchList）、
// 选集（pageList）、合集（seriesList）、播放列表（playlist）都没有刷新键，
// 其余列表抽屉有。
func (a *App) refreshable() bool {
	switch a.Drawer {
	case DrawerSearch, DrawerParts, DrawerSeries, DrawerPlaylist:
		return false
	}
	return a.Drawer != ""
}

// reload 按当前抽屉的 tab / 排序重拉第一页（重置和拉取都在装配层做）。
func (a *App) reload() {
	if a.Act.Reload != nil {
		a.Act.Reload()
	}
}

// ---------------------------------------------------------------- 表头 tab

type tabItem struct {
	Key   string
	Label string
	// Icon 是可选的前置图标（原版弹幕/评论 tab 有 14px 图标，其余 tab 纯文字）。
	Icon *ui.SVG
}

// ---------------------------------------------------------------- 表头 tab 材质

// drawerTabInk 是 tab 的文字色：常态 #475569、悬停（未选中）#334155、
// 选中 #0369a1。
func drawerTabInk(active, hovered bool) style.Color {
	switch {
	case active:
		return style.Hex("#0369a1")
	case hovered:
		return style.Hex("#334155")
	}
	return style.Hex("#475569")
}

// drawerTabAnim 是 tab 状态切换的过渡：原版 `[data-slot="tab"]` 的
// `transition: border-color 0.2s ease, box-shadow 0.2s ease, color 0.2s ease`，
// 加上 `::before { transition: background-color 0.2s ease }` 与
// `::after { transition: opacity 0.2s ease }`（CSS ease = cubic-bezier(.25,.1,.25,1)）。
// tab 的状态解析与绘制在 headeraction.go（与表头动作键共用一套）。
var drawerTabAnim = ui.Animation{
	Duration: 200 * time.Millisecond,
	Ease:     ui.CubicBezier(0.25, 0.1, 0.25, 1),
}

// drawerTabGlass 画 tab 的 `::before` 洗光（--glass-sheen-static）与 `::after`
// 的 1px 聚光描边（--liquid-rim）。与 partSearchGlass / partPillGlass 同一套画法：
// 光泽复用播放栏那套烘焙位图（sheenGlassBaked 就是 --glass-sheen-static；mygo 没有
// 径向渐变接口），描边复用播放栏的 --liquid-rim 绘制（paintPlayerRim）—— tab 面积
// 小，走其中的真 conic 分支。
// sheen 走 paintBakedSheen：按 tab 自己的宽高比烘一张，线性层的角度不被拉偏。
// 声明成 var 便于测试换桩做反证。
var drawerTabGlass = func(b ui.Element, rimOpacity float32) ui.Element {
	return b.Draw(func(p *ui.Painter, r ui.Rect) {
		paintBakedSheen(p, r, Radius, sheenGlassBaked)
		if rimOpacity > 0 {
			paintPlayerRim(p, r, Radius, rimOpacity)
		}
	})
}

// drawerTabGlassLive 同 drawerTabGlass，但聚光边不透明度由持久动画值驱动：
// Draw 读 Peek，Effect 在 rim 变化时 Repaint（只重绘，不重建整窗）。
var drawerTabGlassLive = func(b ui.Element, rim *ui.Animated) ui.Element {
	b = b.Draw(func(p *ui.Painter, r ui.Rect) {
		paintBakedSheen(p, r, Radius, sheenGlassBaked)
		if v := rim.Peek(); v > 0 {
			paintPlayerRim(p, r, Radius, v)
		}
	})
	ui.Effect(func() {
		rim.Get()
		b.Repaint()
	})
	return b
}

// tabs 是一排胶囊 tab（原版抽屉表头的 HeroUI Tabs）：
// 高 32、内边距 0 14、圆角 8、字号 13/600；选中态填充更实、文字变蓝。
// 无障碍（原版 <Tabs aria-label=…>）：整排是一个 `role=tablist` 的
// FocusGroup(Horizontal) —— 左右方向键在 tab 间移动焦点，且**移动即选中**
// （HeroUI Tabs 的 arrows 选择语义）；每颗 tab 是 `role=tab`，选中态带
// `aria-selected`。此前整排只是一个裸 Row：读屏看不到「这是一组 tab」、
// 也不知道哪一颗被选中，键盘也只能逐个 Tab。
func (a *App) tabs(group string, items []tabItem, selected string, onSelect func(string)) {
	var els []ui.Element
	list := ui.Row().Style(style.Gap(6), style.NoShrink(true), style.Align(style.Center)).
		Role(ui.RoleTabList).FocusGroup(ui.Horizontal).Label(tabListLabel(group))
	list.Children(func() {
		for _, it := range items {
			els = append(els, a.tab(group, it, it.Key == selected, onSelect))
		}
	})
	// HeroUI <Tabs> 默认 keyboardActivation="automatic"：左右方向键不仅移动
	// 焦点，**移过去即选中**（自动激活）。见 tabArrowSelect。
	tabArrowSelect(els, func(i int) { onSelect(items[i].Key) })
}

// tabArrowSelect 在 role=tablist + FocusGroup 上补 HeroUI <Tabs> 的自动激活：
// 左右方向键把焦点移到相邻 tab 时**一并选中它**（原版 Tabs 默认
// keyboardActivation="automatic"）。框架的 FocusGroup 只做焦点移动（不点），
// 所以这里每个方向键自己找当前聚焦的 tab、把焦点与选中一起挪过去。
//
// 元素级注册会占住方向键、使 groupKey 不再接管焦点，所以这里必须自己调 Focus()。
// els 按显示顺序给出 tab 元素，choose(i) 负责落选中（下标即 els 下标）。
func tabArrowSelect(els []ui.Element, choose func(i int)) {
	if len(els) == 0 {
		return
	}
	step := func(dir int) {
		cur := -1
		for i, el := range els {
			if el.Focused() {
				cur = i
				break
			}
		}
		if cur < 0 {
			return
		}
		n := len(els)
		to := (cur + dir + n) % n
		els[to].Focus()
		choose(to)
	}
	// 方向键注册在**每一颗 tab**上：焦点在哪一颗，按键就在哪一颗被捕获（元素级
	// 注册沿焦点链上浮也会命中），然后自己把焦点与选中挪到相邻那颗。
	for _, el := range els {
		el.OnShortcut(0, ui.KeyRight, func() { step(1) })
		el.OnShortcut(0, ui.KeyLeft, func() { step(-1) })
	}
}

// tabListLabel 是各抽屉 tab 组的 aria-label（原版每个 <Tabs> 都写了：
// 搜索排序 / 热门推荐 / 历史稍后再看 / 视频合集 / 弹幕评论 / 播放列表来源）。
// 未知组回退到通用文案，不至于读屏念空。
func tabListLabel(group string) string {
	switch group {
	case "sort":
		return "搜索结果排序"
	case "rec":
		return "热门/推荐切换"
	case "hist":
		return "历史/稍后再看切换"
	case "up":
		return "视频/合集切换"
	case "dm":
		return "弹幕/评论切换"
	case "playlist":
		return "播放列表来源切换"
	}
	return "选项"
}

func (a *App) tab(group string, it tabItem, active bool, onSelect func(string)) ui.Element {
	// 原版 header 是单行 flex：tab 不参与收缩（globals.css:4055 的
	// `header [data-slot="base"]:has([data-slot="tabList"]) { flex: 0 0 auto }`
	// 与 `[data-slot="tab"] { white-space: nowrap }`）——长标签（如条数变大后的
	// 「我的列表(12345)」）会把 tab 挤窄、文字折行。这里按钮 Shrink(0)、文字
	// SingleLine，宽度随标签内容快速变化，永不换行。
	b := ui.ButtonBase().Key("tab-"+group+"-"+it.Key).Style(style.Height(32), style.Padding(0, 14), style.NoShrink(true), style.Radius(Radius), style.Align(style.Center), style.Justify(style.Center)).Label(it.Label).
		// 原版是 HeroUI 的 [data-slot="tab"]（role=tab + aria-selected）。
		// mygo 对应 RoleTab + Checked（选中态 → AccessChecked，即 aria-selected）。
		// 放进上面的 role=tablist + FocusGroup 里，左右方向键就能来回选。
		Role(ui.RoleTab).Checked(active)
	// 液态玻璃材质（见 headeraction.go 的 headerTab）：1px 玻璃边 + --liquid-bg 底 +
	// ::before 洗光 + ::after 聚光描边；悬停 / 选中 / 按下各自换色抬起。
	// 原版 `header [data-slot="tab"]:active { transform: none !important }`——
	// tab 按下不缩放（与小键 / 导航键不同），所以这里不加按压姿势。
	b = a.Theme.headerTab(b, active)
	// 原版 tab 的文字色带 `transition: color 0.2s ease`：选中 #0369a1，
	// 悬停（未选中）#334155，常态 #475569。
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	inkAnim := headerFadeLive(b, "tab-ink", drawerTabInk(active, elHovered(b, "drawer.go:939")), drawerTabAnim)
	ink := func() style.Color { return a.Theme.text(inkAnim.Get()) }
	b.Children(func() {
		if it.Icon != nil {
			// 原版是 flex items-center gap-1（4px）+ 14px 图标。
			ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
				ui.Icon(it.Icon).Style(style.Width(14), style.Height(14), style.TextColor(ink))
				ui.Text(it.Label).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(ink), style.SingleLine(true))
			})
			return
		}
		ui.Text(it.Label).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(ink), style.SingleLine(true))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	b.OnClick(func() {

		if !active {
			onSelect(it.Key)

		}

	})
	return b
}

// folderTab 是一个收藏夹 tab（原版显示「标题 (条数)」）。
func (a *App) folderTab(f Folder) ui.Element {
	active := f.ID == a.FolderID
	label := fmt.Sprintf("%s (%d)", f.Title, f.Count)
	b := ui.ButtonBase().Key(fmt.Sprintf("folder-%d", f.ID)).Style(style.Height(32), style.Padding(0, 14), style.NoShrink(true), style.Radius(Radius), style.Align(style.Center), style.Justify(style.Center)).Label(label).
		// 同普通 tab：HeroUI 的 [data-slot="tab"] 是 role=tab + aria-selected。
		Role(ui.RoleTab).Checked(active)
	// 收藏夹 tab 也是 HeroUI 的 `[data-slot="tab"]`（只在 .collect-tabs-scroll
	// 里横向滚动），材质与普通 tab 完全一致。
	b = a.Theme.headerTab(b, active)
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(a.Theme.text(headerFade(b, "tab-ink", drawerTabInk(active, b.Hovered()), drawerTabAnim))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		inkAnim := headerFadeLive(b, "tab-ink", drawerTabInk(active, elHovered(b, "drawer.go:974")), drawerTabAnim)
		ui.Text(label).Style(style.FontSize(13), style.FontWeight(style.Bold), style.SingleLine(true), style.MaxWidth(180), style.TextColor(func() style.Color { return a.Theme.text(inkAnim.Get()) }))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	b.OnClick(func() {

		if !active {
			a.FolderID = f.ID
			a.reload()

		}

	})
	return b
}

// selectFolderByIndex 按显示顺序选中第 i 个收藏夹（方向键自动选中用）。
func (a *App) selectFolderByIndex(i int) {
	if i < 0 || i >= len(a.Folders) {
		return
	}
	if a.Folders[i].ID == a.FolderID {
		return
	}
	a.FolderID = a.Folders[i].ID
	a.reload()
}

// headerButton 是抽屉表头的图标按钮（原版是 variant="light" 的小按钮）。
// 原版各按钮的图标尺寸/颜色并不统一：刷新 20px #333、定位/播放模式/清空
// 18px #888，弹幕抽屉的刷新是 18px。材质统一走 Theme.headerAction。
func (a *App) headerButton(key, label string, ic *ui.SVG, size float32, ink style.Color, fn func()) {
	a.headerButtonOff(key, label, ic, size, ink, false, false, fn)
}

// headerButtonOff 同 headerButton，但可置为加载形态。对应原版抽屉表头里
// 两种**不同的**按钮实现：
//
//	spin=true     historyList 的 <Button isDisabled={isRefreshing}> +
//	              <Refresh className="history-refresh-spinning">：
//	              图标 800ms/圈 匀速自转，按钮置灰。
//	spinner=true  danmakuList 的
//	              <Button isLoading={isLoadingDanmaku || isLoadingReply}>：
//	              HeroUI 的 isIconOnly 分支在 isLoading 时**丢掉 children**
//	              只画 <Spinner>，并且 isDisabled = isDisabledProp || isLoading
//	              （所以加载中既转圈又点不动）。
//
// 两种形态都属 HeroUI <Button>：禁用不透明度是框架 token opacity-disabled
// （= .5），不是 `.nav-icon-btn:disabled` 的 .34。框架对禁用节点会再乘 .5，
// 所以这里不写元素不透明度（默认 1 → 绘制 .5）；**不能**沿用 disableNav。
func (a *App) headerButtonOff(key, label string, ic *ui.SVG, size float32, ink style.Color, spin, spinner bool, fn func()) {
	b := ui.ButtonBase().Key(key).Style(style.Width(32), style.Height(32), style.Radius(Radius), style.Align(style.Center), style.Justify(style.Center)).Label(label).Tooltip(label)
	b.Disabled(spin || spinner)
	a.Theme.headerAction(b, false, Radius)
	b.Children(func() {
		if spinner {
			// 原版 Spinner size="sm"（HeroUI button.sm → spinner sm），w-5 h-5。
			// 起个名字给辅助技术（也是无头测试认它的锚点：HeroUI 的 Spinner
			// 同样带 role=status）。
			// TODO(mygo 1.0): .TextColor(a.Theme.text(ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Spinner().Style(style.Width(20), style.Height(20), style.TextColor(a.Theme.text(ink))).Label("加载中")
			return
		}
		// TODO(mygo 1.0): .TextColor(a.Theme.text(ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		icon := ui.Icon(ic).Style(style.Width(size), style.Height(size), style.TextColor(a.Theme.text(ink)))
		if refreshKeySpin(spin, reduceMotion()) {
			spinRefreshIcon(icon, loop("drawer-spin", refreshSpinPeriod, ui.Linear))
		}
	})
	b.OnClick(func() {
		fn()
	})
}

// refreshKeyState 是抽屉表头刷新键这一帧的形态（对应原版两种不同的按钮实现，
// 见 headerButtonOff 的注释）。
type refreshKeyState struct {
	// Label 是文案 / tooltip（各列表抽屉按原版 aria-label，见 refreshLabelFor）。
	Label string
	// Spin 为真时图标自转（历史抽屉 .history-refresh-spinning）。
	Spin bool
	// Spinner 为真时用 Spinner 替掉图标（弹幕/评论抽屉 HeroUI isLoading）。
	Spinner bool
}

// Off 报告刷新键这一帧是否禁用：两种加载形态都禁用（原版 isDisabled /
// isLoading 都会把按钮置为 disabled）。
func (s refreshKeyState) Off() bool { return s.Spin || s.Spinner }

// refreshKeySpin 报告历史抽屉刷新键的图标这一帧是否自转：正在刷新且桌面没有
// 要求减少动态效果。原版 `.history-refresh-spinning` 在
// `@media (prefers-reduced-motion: reduce)` 下是 `animation: none` —— 图标
// 停住但按钮仍保持 disabled（禁用与自转是两件事）。
func refreshKeySpin(spinning, reduce bool) bool {
	return spinning && !reduce
}

// spinRefreshIcon 给历史刷新图标套上自转（进度 0→1 转满一圈）。拆成 var
// 便于测试观察接线：减少动态效果下这一层不该被调到。
var spinRefreshIcon = func(icon ui.Element, phase *ui.Animated) {
	// 旋转交给 LivePose：Loop 只驱动这一个元素的 pose，不重建整棵主窗。
	icon.Style(ui.LivePose(func() style.Transform {
		return style.Transform{Rotate: spinDegrees(true, phase.Get())}
	}))
}

// refreshKeyStateFor 按当前抽屉给出刷新键的形态：
//
//	history    <Button isDisabled={isRefreshing}> + 图标自转；文案随 tab。
//	danmaku    <Button isLoading={isLoadingDanmaku || isLoadingReply}>：
//	           弹幕预取/刷新在途、或评论在途（含滚到底自动翻页）都转圈。
//	其余抽屉    常态（其中动态 / 热门推荐 / 收藏三个列表的文案见 refreshLabelFor）。
func refreshKeyStateFor(drawer, histTab string, histLoading, danmakuLoading, repliesLoading bool) refreshKeyState {
	s := refreshKeyState{Label: refreshLabelFor(drawer, histTab)}
	switch drawer {
	case "history":
		s.Spin = histLoading
	case DrawerDanmaku:
		s.Spinner = danmakuLoading || repliesLoading
	}
	return s
}

// refreshLabelFor 给出刷新键的文案 / 无障碍名（原版每个列表抽屉各自的
// aria-label，见各组件源码）：
//
//	feed      feedList.tsx       aria-label="刷新动态列表"
//	popular   recommendList.tsx  aria-label="刷新当前列表"
//	favorite  collectList.tsx    aria-label="刷新收藏列表"
//	history   historyList.tsx    随 tab：观看历史 / 稍后再看
//	其余      danmaku / up 等原版按钮没有 aria-label，沿用通用的「刷新」。
func refreshLabelFor(drawer, histTab string) string {
	switch drawer {
	case "history":
		return historyRefreshLabel(histTab)
	case "feed":
		return "刷新动态列表"
	case "popular":
		return "刷新当前列表"
	case "favorite":
		return "刷新收藏列表"
	default:
		return "刷新"
	}
}

func (a *App) drawerTitle() string {
	switch a.Drawer {
	case DrawerSearch:
		return "搜索结果"
	case DrawerParts:
		return "选集"
	case DrawerDanmaku:
		return "弹幕"
	}
	if s := a.CurrentSection(); s.Key == a.Drawer {
		return s.Label
	}
	return "列表"
}

// drawerBody 按抽屉类型画内容。
//
// 卡片列表（搜索/分区/动态等）与弹幕列表都用 mygo 的虚拟化 ui.List 自带
// 滚动（只建可见行）；其余内容不多，统一套一层 ui.Scroll。
func (a *App) drawerBody() {
	l := a.ListFor(a.Drawer)
	// 「滚动时锁住上浮」的帧首闸门：默认松开，下面哪个含卡片的滚动容器
	// 在滚，就把它按住（滚动停下当帧自动恢复，见 scrollHold）。
	a.scrollHoldHeld = false
	if a.Drawer == DrawerDanmaku {
		switch a.DanmakuTab {
		case TabDanmaku:
			// 弹幕 tab 自己用虚拟化 ui.List 当滚动容器（见 danmakuBody）。
			a.danmakuBody()
		case TabChapters:
			a.chaptersBody()
		case TabSubtitle:
			a.subtitlesBody()
		default:
			// 评论文本不多但行高不一：repliesBody 自己用虚拟化 ui.List 当滚动容器
			//（见 repliesBody）。
			a.repliesBody()
		}
		return
	}
	// 卡片网格：虚拟化列表自己滚，顺带负责到底翻页。
	if a.usesCardGrid() {
		// 退场时不再翻页（内容马上就看不见了）。
		if a.listBody() && !a.drawerClosing && a.Act.LoadMore != nil {
			first, last := l.Grid.Visible()
			rows := a.gridRows()
			// 离开底部（用户向上滚，last 不再覆盖末行）就重新武装。不能用
			// ScrollState.Scrolling：它只表示 ScrollTo 动画，滚轮/惯性期间
			// 一直是 false。封顶滑窗下总行数不变、last 始终等于 rows-1，
			// 所以闩锁会一直按住，直到用户真的把视口移开底部。
			// 离开底部（用户向上滚）就重新武装。另外列表整屏放得下
			// （first==0 且最后一行已在视野）时也要继续翻页把屏幕填满：
			// 高窗口下第一页可能只有几排，不能因为「还在底部」就停住。
			// 用户向上滚（偏移变小）也要重新武装：封顶滑窗下总行数不变，
			// 「末行是否还可见」在只滚一行时仍为真，光看行号会卡住闩锁。
			y := l.GridScroll.Y()
			// 到底时的钳位（估算最大 → 实测最大）也会让偏移变小，那不是
			// 用户上滚：只有在最大偏移之内变小才算。
			userUp := y < l.lastGridY-0.5 && y < l.GridScroll.MaxY()-1
			if last < rows-1 || (first == 0 && last >= rows-1) || userUp {
				l.autoLoadLatched = false
			}
			l.lastGridY = y
			// canAutoLoadMore 还会拦住「上一次翻页失败 / 在加载中」的情况。
			// 刚上滚的那一帧不翻页：行号仍算「在底部」，但用户已经在离开。
			if !userUp && canAutoLoadMore(l, first, last, rows) && !l.autoLoadLatched {
				l.autoLoadLatched = true
				a.Act.LoadMore()
			}
		}
		return
	}

	// 选集也是三列卡片网格，同样用虚拟化 ui.List（只是不翻页）。
	if a.Drawer == DrawerParts {
		a.partsBody()
		return
	}

	// 播放列表记录行也用虚拟化 ui.List（可能上百条，逐行全建会把上百张
	// 缩略图每帧抢缓存、互相挤出 LRU，用户报「左侧图标不显示」）。
	if a.Drawer == DrawerPlaylist {
		a.playlistBody()
		return
	}

	// 其余抽屉内容不多，统一套一层滚动。
	//
	// 注意 TrackScroll 是双向绑定：容器每帧从这个状态读位置、滚动时写回。
	// 所以必须传**稳定地址**（List 常驻在 map 里），不能按值拷进出 ——
	// 拷贝会让容器每帧被旧位置拽回去，表现为触摸板/滚轮滚不动。
	a.holdScrollBody(l)
	ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.Padding(8, 24)).Key(scrollKey("plain", l)).TrackScroll(l.Scroll).Children(func() {
		switch a.Drawer {
		case DrawerUp:
			// UP 空间有两个 tab：视频是卡片列表（上面已处理），合集是一排胶囊。
			a.seriesListBody()
		}
	})
}

// usesCardGrid 报告当前抽屉是否是三列卡片网格（搜索/分区/UP 视频/合集）。
// 合集列表、播放列表内容少，仍走 ui.Scroll；选集也是三列网格，但单独走
// partsGrid（它用同一个虚拟化 List，只是不翻页）。
func (a *App) usesCardGrid() bool {
	switch a.Drawer {
	case DrawerParts, DrawerPlaylist, DrawerDanmaku:
		return false
	case DrawerUp:
		return a.UpTab != UpTabSeries
	}
	return true
}

// gridRows 是当前卡片网格的行数（每行 gridColsFor 张）。宽度断点见
// cardGridBreakpoint：窄窗两列时行数翻倍，翻页判定必须跟着变。
func (a *App) gridRows() int {
	n := len(a.list().Cards)
	cols := gridColsFor(windowWidth())
	return (n + cols - 1) / cols
}

// seriesListBody 是 UP 空间的「合集」tab（原版 upVideoList.tsx 的合集列表）：
// 一排下拉的合集胶囊，点一个就进那个合集。
func (a *App) seriesListBody() {
	switch {
	case a.list().Loading && len(a.SeriesList) == 0:
		a.emptyState("加载中…")
		return
	case len(a.SeriesList) == 0:
		a.emptyState("暂无合集视频")
		return
	}
	// 原版 UP 空间的合集 tab：纵向排列的卡片（flex flex-col gap-2），
	// 每张卡片 padding 8，标题 14px bold 两行截断 + 「N 个视频」12px default-500。
	ui.Column().Style(style.Gap(8)).Children(func() {
		for _, s := range a.SeriesList {
			a.seriesChip(s)
		}
	})
}

// seriesChip 是一个合集胶囊：封面缩略图 + 「名字 (条数)」。
func (a *App) seriesChip(s Series) {
	t := a.Theme
	active := s.ID == a.SeriesID
	// 原版是抽屉里的 Card（与视频卡片同一套半透明填充），当前合集加 2px 主色边。
	b := ui.ButtonBase().Key(fmt.Sprintf("series-%d", s.ID)).Style(style.Width(style.Fill), style.Padding(8), style.Radius(12), style.Align(style.Start))
	// 与列表卡片同一套半透明填充（不是 Backdrop 真玻璃）+ 当前项 2px 主色边。
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case active:
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(style.Hex("#006FEE").Alpha(0.18)), style.BorderWidth(2), style.BorderColor(style.Hex("#006FEE")))
	case elHovered(b, "drawer.go:1261"):
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(t.GlassHover), style.BorderWidth(1), style.BorderColor(style.Hex("#0369a1").Alpha(0.60)), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 28, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.12)}))
	default:
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(t.Glass), style.BorderWidth(1), style.BorderColor(t.GlassBorder), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 1, Spread: 0, Color: t.Highlight, Inset: true}), style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: 0, Color: style.Hex("#0f172a").Alpha(0.04)}))
	}
	b.Children(func() {
		ui.Column().Style(style.Width(style.Fill)).Children(func() {
			// <b className="line-clamp-2 text-sm">：14px bold、两行截断。
			//
			// Balance（mygo 0.8.0）：合集标题常常是「[合集] 某位 UP 主的所有
			// 翻唱投稿」这种一长串，两行截断时按自然断行会出现「第一行顶满、
			// 第二行只剩两三个字」—— 观感上像标题被裁掉了。balance 让两行长度
			// 接近，读起来完整。
			// TODO(mygo 1.0): .TextColor(t.Ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(s.Title).Style(style.FontSize(14), style.FontWeight(700), style.TextColor(t.Ink), style.MaxLines(2), style.Balance(true))
			// <p className="text-xs text-default-500 mt-1">。
			// TODO(mygo 1.0): .TextColor(a.Theme.text(style.Hex("#71717a"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("%d 个视频", s.Count).Style(style.FontSize(12), style.Margin(4, 0, 0, 0), style.TextColor(a.Theme.text(style.Hex("#71717a"))))
		})
	})
	// TODO(mygo 1.0): this handler changes a.SeriesID, a.SeriesName, a.DrawerBack, a.Drawer, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		a.SeriesID = s.ID
		a.SeriesName = s.Title
		// 换到列表抽屉：选集那一层的来源不再有意义（issue #37 ①）。
		a.DrawerBack = ""
		a.Drawer = DrawerSeries
		if a.Act.SelectSeries != nil {
			a.Act.SelectSeries(s.ID)
		}
	})
}
